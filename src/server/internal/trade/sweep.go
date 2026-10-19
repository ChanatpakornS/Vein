package trade

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// SweepEvery is how often the server expires listings whose cutoff has
// been reached (AC-31, AC-56).
const SweepEvery = time.Minute

// sweepLockTimeout bounds how long ExpireDue waits for the organisation's
// lock or a shift's, so a transaction that holds one delays the sweep, and
// everything queued behind the organisation's lock, by no more than this.
const sweepLockTimeout = "2s"

// ErrListingsFailed is wrapped by ExpireDue's error when some due listings
// failed to expire and the rest did: its transaction is to be committed.
var ErrListingsFailed = errors.New("some due listings did not expire")

// ExpireDue expires every listing, open or pending, of the organisation tx
// is scoped to whose shift's trade cutoff has been reached at now (AC-31):
// the holder keeps the shift, live requests are declined as
// listing_expired, each with a request.declined record, and everyone
// involved is told, a vacancy's approvers too, even with no request
// (AC-56). Vein is the actor. It returns how many it expired.
//
// It sets tx's lock_timeout to sweepLockTimeout for the rest of tx, then
// takes the package's lock order: the organisation's lock, then, for each
// due listing, read unlocked, its shift's and then the listing's. It waits
// for the organisation and a shift up to that timeout. It skips, without
// waiting, a listing another transaction holds, which that action settles
// or the next sweep expires, and one that a decision, a cancel or a
// reassignment closed since it was read (ErrAlreadyDecided).
//
// Each listing expires in its own savepoint, so one that fails, as when
// its shift stays held past the timeout, is undone alone and left for the
// next sweep, and ExpireDue carries on with the rest. It then returns the
// count with an error wrapping ErrListingsFailed and every failure; what
// it expired is still in tx, for the caller to commit. Any other error
// means tx is to be rolled back.
func ExpireDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	if _, err := tx.Exec(ctx, "SELECT pg_catalog.set_config('lock_timeout', $1, true)", sweepLockTimeout); err != nil {
		return 0, fmt.Errorf("expire due: set lock timeout: %w", err)
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `
		SELECT `+listingColumns+`
		FROM listings
		WHERE state IN ('open', 'pending') AND shift_id IN (
		    SELECT s.id FROM shifts s, orgs o
		    WHERE o.id = s.org_id AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) <= $1)
		ORDER BY created_at, id`, now)
	if err != nil {
		return 0, fmt.Errorf("expire due: %w", err)
	}
	due, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return 0, fmt.Errorf("expire due: %w", err)
	}
	n := 0
	var errs []error
	for _, peek := range due {
		if ctx.Err() != nil {
			// tx cannot be used once ctx has ended.
			return 0, fmt.Errorf("expire due: %w", ctx.Err())
		}
		var expired bool
		err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
			var err error
			expired, err = expireIfDue(ctx, sp, peek, now)
			return err
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("listing %s: %w", peek.ID, err))
			continue
		}
		if expired {
			n++
		}
	}
	if len(errs) > 0 {
		return n, fmt.Errorf("expire due: %w: %w", ErrListingsFailed, errors.Join(errs...))
	}
	return n, nil
}

// expireIfDue expires listing peek, read unlocked, if, with its shift and
// then it locked, it is still active and its cutoff has been reached at
// now. It reports whether it did. A listing another transaction holds, or
// that someone closed first (ErrAlreadyDecided), is skipped.
func expireIfDue(ctx context.Context, tx pgx.Tx, peek Listing, now time.Time) (bool, error) {
	// A listing's shift never changes, so the unlocked read names the
	// shift to lock first.
	s, err := roster.LockShift(ctx, tx, peek.ShiftID)
	if err != nil {
		return false, err
	}
	if err := beforeCutoff(ctx, tx, s, now); err == nil {
		return false, nil
	} else if !errors.Is(err, ErrCutoffPassed) {
		return false, err
	}
	l, err := scanListing(tx.QueryRow(ctx, "SELECT "+listingColumns+" FROM listings WHERE id = $1 FOR UPDATE SKIP LOCKED",
		peek.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("expire due: lock listing: %w", err)
	}
	err = expireFor(ctx, tx, vein, l, s, now)
	if errors.Is(err, ErrAlreadyDecided) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// DueOrgs returns the organisations with a listing due to expire at now,
// through orgs_with_due_listings (migration 0020), which row-level
// security does not hide them from.
func DueOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	var ids []string
	if err := pool.QueryRow(ctx, "SELECT public.orgs_with_due_listings($1)::text[]", now).Scan(&ids); err != nil {
		return nil, fmt.Errorf("due organisations: %w", err)
	}
	return ids, nil
}

// Sweep expires the due listings of every organisation that DueOrgs finds
// at now, as SweepOrgs does.
func Sweep(ctx context.Context, pool *db.AppPool, now time.Time) (int, error) {
	orgs, err := DueOrgs(ctx, pool, now)
	if err != nil {
		return 0, err
	}
	return SweepOrgs(ctx, pool, now, orgs)
}

// SweepOrgs expires the due listings of each organisation in orgs at now,
// each in its own transaction, so that one organisation's failure leaves
// the others' expiries. It stops before the next organisation once ctx
// ends. It returns how many it expired and every failure. An organisation
// whose stored time zone cannot be loaded has its listings expired all the
// same, as the cutoff is an instant, and is logged as a warning naming it
// and the zone (AC-66).
func SweepOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (int, error) {
	total := 0
	var errs []error
	for _, id := range orgs {
		if ctx.Err() != nil {
			break
		}
		n := 0
		var failed error
		var zone string
		var unloadable bool
		err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
			o, err := org.Get(ctx, tx)
			if err != nil {
				return err
			}
			if _, err := roster.Location(o.TimeZone); err != nil {
				zone, unloadable = o.TimeZone, true
			}
			n, err = ExpireDue(ctx, tx, now)
			if errors.Is(err, ErrListingsFailed) {
				// The rest expired: commit them.
				failed, err = err, nil
			}
			return err
		})
		if unloadable {
			logging.Warn(ctx, "trade: sweep: time zone cannot be loaded", logging.Org(id), logging.TimeZone(zone))
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("sweep organisation %s: %w", id, err))
			continue
		}
		total += n
		if failed != nil {
			errs = append(errs, fmt.Errorf("sweep organisation %s: %w", id, failed))
		}
	}
	return total, errors.Join(errs...)
}

// OrgLister returns the organisations to sweep at now.
type OrgLister func(ctx context.Context, now time.Time) ([]string, error)

// StartSweeper sweeps the organisations due lists at once and then every
// interval, with clock's time, until ctx ends. It logs to log how many
// listings each sweep expired, if any, and its failures, a panic among
// them, and carries on. A nil due lists every organisation DueOrgs finds. It returns a function
// that waits for the sweeper to stop, so the caller closes pool only after
// it has.
func StartSweeper(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time,
	due OrgLister, log *slog.Logger) (wait func()) {
	ctx = logging.WithLogger(ctx, log)
	if due == nil {
		due = func(ctx context.Context, now time.Time) ([]string, error) { return DueOrgs(ctx, pool, now) }
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			n, err := sweepOnce(ctx, pool, clock(), due)
			if n > 0 {
				logging.Info(ctx, "trade: expired listings", logging.Count(n))
			}
			if err != nil && ctx.Err() == nil {
				logging.Error(ctx, "trade: sweep", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return func() { <-done }
}

// sweepOnce sweeps the organisations due lists at now. It returns a panic
// in the sweep as an error, since nothing above the sweeper's goroutine
// would recover it and the process would end.
func sweepOnce(ctx context.Context, pool *db.AppPool, now time.Time, due OrgLister) (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			n, err = 0, fmt.Errorf("sweep panicked: %v", r)
		}
	}()
	orgs, err := due(ctx, now)
	if err != nil {
		return 0, err
	}
	return SweepOrgs(ctx, pool, now, orgs)
}
