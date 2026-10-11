package trade

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// SweepEvery is how often the server expires listings whose cutoff has
// been reached (AC-31, AC-56).
const SweepEvery = time.Minute

// ExpireDue expires every listing, open or pending, of the organisation tx
// is scoped to whose shift's trade cutoff has been reached at now (AC-31):
// the holder keeps the shift, live requests are declined as
// listing_expired, each with a request.declined record, and everyone
// involved is told, a vacancy's approvers too, even with no request
// (AC-56). Vein is the actor. It returns how many it expired.
//
// It takes the package's lock order: the organisation's lock, then, for
// each due listing, read unlocked, its shift's and then the listing's. It
// skips a listing another transaction holds, which that action settles or
// the next sweep expires, and one that a decision, a cancel or a
// reassignment closed since it was read (ErrAlreadyDecided), and carries
// on with the rest. An error from the database ends it: the caller rolls
// tx back.
func ExpireDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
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
	for _, peek := range due {
		expired, err := expireIfDue(ctx, tx, peek, now)
		if err != nil {
			return 0, err
		}
		if expired {
			n++
		}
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

// Sweep expires the due listings of every organisation at now, each in
// its own transaction, so that one organisation's failure leaves the
// others' expiries. It returns how many it expired and every failure.
func Sweep(ctx context.Context, pool *db.AppPool, now time.Time) (int, error) {
	orgs, err := DueOrgs(ctx, pool, now)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, id := range orgs {
		n := 0
		err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
			var err error
			n, err = ExpireDue(ctx, tx, now)
			return err
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("sweep organisation %s: %w", id, err))
			continue
		}
		total += n
	}
	return total, errors.Join(errs...)
}

// StartSweeper sweeps at once and then every interval, with clock's time,
// until ctx ends, logging failures to log. It returns a function that
// waits for the sweeper to stop, so the caller closes pool only after it
// has.
func StartSweeper(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time,
	log *slog.Logger) (wait func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			if n, err := Sweep(ctx, pool, clock()); err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "trade: sweep", "err", err)
			} else if n > 0 {
				log.InfoContext(ctx, "trade: expired listings", "count", n)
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
