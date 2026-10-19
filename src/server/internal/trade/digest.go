package trade

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// digestDays is how many days ahead, today included, a digest looks: the
// listing views' range (decision D15).
const digestDays = 42

// digestSettle is how long before the transaction's start a listing must
// have been created to be in a digest: a listing whose transaction began
// earlier but had not committed when the digest looked is then in the
// next one, never in none.
const digestSettle = time.Minute

// ErrNotDigested reports subscriptions DigestDue could not give a digest
// to. Each was undone on its own, so the digests it gave the others stand:
// the caller commits them and reports the error. A failed subscription's
// day is spent but its window kept, so it is not retried at every tick,
// and what it would have listed comes in its next digest.
var ErrNotDigested = errors.New("trade: some digests could not be given")

// ZoneError is DigestDue's error for an organisation whose stored time
// zone, Zone, cannot be loaded (AC-66): it gave no digest, and spent the
// day (notice.SpendDigestDay), which the caller commits. It comes once per
// spent day: a call that finds the day already spent returns no error, so
// the notifier warns about the organisation once a day however often it
// meets it.
type ZoneError struct {
	Zone string
	Err  error
}

func (e *ZoneError) Error() string {
	return fmt.Sprintf("time zone %q cannot be loaded: %v", e.Zone, e.Err)
}

func (e *ZoneError) Unwrap() error { return e.Err }

// digestWindow is what every digest of one DigestDue looks at: the local
// day, from today to last, both YYYY-MM-DD, the instant until which a
// listing must have been created, and now, at which the rules run.
type digestWindow struct {
	today, last string
	until, now  time.Time
}

// DigestDue gives each person of the organisation tx is scoped to whose
// digest is due at now their daily digest (AC-49): one notice listing the
// open listings and vacancies they can book, as Open for me shows them
// with nothing failing at Block and no request of theirs yet, that were
// listed since their last digest, or since they opted in. A person with
// nothing new, who is inactive, or who may not trade, gets none that day.
// The time and the day are local, in the organisation's time zone. It
// returns how many digests it gave.
//
// Each due subscription is locked until tx ends, skipping one another
// transaction holds, and records the day and the instant its digest looked
// up to, whether or not it gave one, so a person gets one digest a day,
// never the same listing twice, and a subscription is due once a day. That
// instant is the database's clock, which stamps the listings, less
// digestSettle.
//
// Each person's digest is given in a savepoint. One that fails is undone
// on its own and the others go on. Its day is then recorded, with the
// window it would have covered left where it was, so a subscription that
// keeps failing is tried once a day, not at every tick, and its listings
// roll into its next digest. The error then wraps ErrNotDigested and every
// person's error, and the count is of the digests that stand. An
// organisation whose time zone cannot be loaded gives none; the call that
// spends its day in tx, to be committed, returns a *ZoneError, and any
// later call that day returns 0, nil. Any other error leaves tx to be
// rolled back.
func DigestDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	return digestDue(ctx, tx, now, digest)
}

// digestFunc gives one due subscription its digest, as digest does.
type digestFunc func(ctx context.Context, tx pgx.Tx, w digestWindow, d notice.DueDigest) (bool, error)

// digestDue is DigestDue with one giving each digest, so that a test can
// make one fail.
func digestDue(ctx context.Context, tx pgx.Tx, now time.Time, one digestFunc) (int, error) {
	o, err := org.Get(ctx, tx)
	if err != nil {
		return 0, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		// The local time is unknown, so no digest is due; the day is spent
		// and the error returned only by the call that spends it, so that
		// the notifier warns once a day however often it meets the
		// organisation (AC-66).
		spent, serr := notice.SpendDigestDay(ctx, tx, now)
		if serr != nil {
			return 0, errors.Join(err, serr)
		}
		if spent == 0 {
			return 0, nil
		}
		return 0, &ZoneError{Zone: o.TimeZone, Err: err}
	}
	local := now.In(loc)
	w := digestWindow{today: local.Format(time.DateOnly), last: local.AddDate(0, 0, digestDays-1).Format(time.DateOnly),
		now: now}
	due, err := notice.LockDueDigests(ctx, tx, w.today, local.Format("15:04"))
	if err != nil {
		return 0, err
	}
	if len(due) == 0 {
		return 0, nil
	}
	if err := tx.QueryRow(ctx, "SELECT now() - make_interval(secs => $1)", digestSettle.Seconds()).Scan(&w.until); err != nil {
		return 0, fmt.Errorf("digest due: %w", err)
	}
	n := 0
	var errs []error
	for _, d := range due {
		var given bool
		err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
			var err error
			given, err = one(ctx, sp, w, d)
			return err
		})
		if err != nil {
			if ctx.Err() != nil {
				// The savepoint could not be rolled back, so tx is lost.
				return n, fmt.Errorf("digest due: person %s: %w", d.PersonID, err)
			}
			if serr := notice.DigestSent(ctx, tx, d.PersonID, w.today, d.Since); serr != nil {
				return n, fmt.Errorf("digest due: person %s: %w", d.PersonID, errors.Join(err, serr))
			}
			errs = append(errs, fmt.Errorf("person %s: %w", d.PersonID, err))
			continue
		}
		if given {
			n++
		}
	}
	if len(errs) > 0 {
		return n, fmt.Errorf("%w: %w", ErrNotDigested, errors.Join(errs...))
	}
	return n, nil
}

// digest gives due subscription d its digest of window w, if it lists
// anything, and records its day either way. It reports whether it gave
// one.
func digest(ctx context.Context, tx pgx.Tx, w digestWindow, d notice.DueDigest) (bool, error) {
	ids, err := digestOf(ctx, tx, d, w)
	if err != nil {
		return false, err
	}
	given, err := notice.Digest(ctx, tx, d.PersonID, ids)
	if err != nil {
		return false, err
	}
	if err := notice.DigestSent(ctx, tx, d.PersonID, w.today, w.until); err != nil {
		return false, err
	}
	return given, nil
}

// digestOf returns the shifts of the listings due digest d lists, soonest
// first: those of w's days that its person can request at w.now and that
// were listed after d.Since, up to w.until. An inactive person, or one who
// may not trade, has none.
func digestOf(ctx context.Context, tx pgx.Tx, d notice.DueDigest, w digestWindow) ([]string, error) {
	me, err := people.Get(ctx, tx, d.PersonID)
	if err != nil {
		return nil, err
	}
	if !me.Active {
		return nil, nil
	}
	grants, err := rbac.GrantsOf(ctx, tx, d.PersonID)
	if err != nil {
		return nil, err
	}
	if !grants.Anywhere(rbac.Trade) {
		return nil, nil
	}
	offered, err := OpenFor(ctx, tx, d.PersonID, w.today, w.last, w.now)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, o := range offered {
		if o.CanRequest() && o.Listing.CreatedAt.After(d.Since) && !o.Listing.CreatedAt.After(w.until) {
			ids = append(ids, o.Listing.ShiftID)
		}
	}
	return ids, nil
}
