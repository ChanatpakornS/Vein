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
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// RemindBefore is how long before a listing's cutoff Vein reminds whoever
// its trade waits on (AC-47).
const RemindBefore = 12 * time.Hour

// ErrNotReminded reports listings RemindDue could not remind about. Each
// was undone on its own, so the reminders it gave about the others stand:
// the caller commits them and reports the error, and the next round tries
// the failed listings again.
var ErrNotReminded = errors.New("trade: some listings could not be reminded about")

// due is the condition a listing l, of shift s in roster ro of
// organisation o, is reminded about on at $1, $2 seconds before its
// cutoff: open or pending, not yet reminded about, of a published roster,
// RemindBefore or less before its cutoff and not yet at it, and waiting on
// someone, as a pending listing always does and an open one does once it
// has an active request.
const due = `
		FROM listings l
		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		JOIN rosters ro ON ro.org_id = s.org_id AND ro.id = s.roster_id AND ro.status = 'published'
		JOIN orgs o ON o.id = l.org_id
		WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL
		  AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) - make_interval(secs => $2) <= $1
		  AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) > $1
		  AND (l.state = 'pending' OR EXISTS (
		      SELECT 1 FROM trade_requests q WHERE q.org_id = l.org_id AND q.listing_id = l.id AND q.state = 'active'))`

// RemindDue reminds whoever each active listing of the organisation tx is
// scoped to waits on, once, when its cutoff is RemindBefore away or less
// at now and not yet reached (AC-47): the holder of an open release with
// an active request, who has to pick; the approvers a pending release is
// routed to, who have to decide; and the approvers an open vacancy with an
// active request is routed to, whose pick is the decision. A listing with
// no request waits on no one. It returns how many listings it reminded
// about.
//
// It locks each due listing's shift and then the listing, skipping a
// listing another transaction holds, which the next round reminds about
// if it is still due, checks again that the listing is due, and records
// the reminder on the listing (reminded_at), so each listing is reminded
// about once. A listing whose reminder would tell no one is not recorded,
// so it is reminded about once someone can be told. Only listings of
// published rosters are reminded about, as only those can be decided.
//
// Each listing is reminded about in a savepoint. One that fails is undone
// on its own and the others go on: the error then wraps ErrNotReminded and
// every listing's error, and the count is of the reminders that stand.
// Any other error leaves tx to be rolled back.
func RemindDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	return remindDue(ctx, tx, now, remind)
}

// remindFunc reminds about one listing, as remind does.
type remindFunc func(ctx context.Context, tx pgx.Tx, tree *org.Tree, holders []rbac.Holder, listingID, shiftID string,
	now time.Time) (bool, error)

// remindDue is RemindDue with one reminding about each listing, so that a
// test can make one fail.
func remindDue(ctx context.Context, tx pgx.Tx, now time.Time, one remindFunc) (int, error) {
	rows, err := tx.Query(ctx, "SELECT l.id::text, s.id::text"+due+" ORDER BY s.starts_at, l.id", now,
		RemindBefore.Seconds())
	if err != nil {
		return 0, fmt.Errorf("remind due: %w", err)
	}
	type candidate struct{ listingID, shiftID string }
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
		var c candidate
		err := row.Scan(&c.listingID, &c.shiftID)
		return c, err
	})
	if err != nil {
		return 0, fmt.Errorf("remind due: %w", err)
	}
	if len(found) == 0 {
		return 0, nil
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return 0, err
	}
	holders, err := rbac.HoldersOf(ctx, tx, rbac.ApproveTrade)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, c := range found {
		var reminded bool
		err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
			var err error
			reminded, err = one(ctx, sp, tree, holders, c.listingID, c.shiftID, now)
			return err
		})
		if err != nil {
			if ctx.Err() != nil {
				// The savepoint could not be rolled back, so tx is lost.
				return n, fmt.Errorf("remind due: listing %s: %w", c.listingID, err)
			}
			errs = append(errs, fmt.Errorf("listing %s: %w", c.listingID, err))
			continue
		}
		if reminded {
			n++
		}
	}
	if len(errs) > 0 {
		return n, fmt.Errorf("%w: %w", ErrNotReminded, errors.Join(errs...))
	}
	return n, nil
}

// remind locks shift shiftID and then its listing listingID, skipping the
// listing if another transaction holds it or it is no longer due at now,
// tells whoever it waits on, and records the reminder at now. It reports
// whether it told anyone; a reminder that tells no one is not recorded.
func remind(ctx context.Context, tx pgx.Tx, tree *org.Tree, holders []rbac.Holder, listingID, shiftID string,
	now time.Time) (bool, error) {
	s, err := roster.LockShift(ctx, tx, shiftID)
	if err != nil {
		return false, fmt.Errorf("remind: lock shift: %w", err)
	}
	l, err := scanListing(tx.QueryRow(ctx, "SELECT "+listingColumns+" FROM listings WHERE id = $3 AND EXISTS (SELECT 1"+
		due+" AND l.id = $3 AND s.id = $4) FOR UPDATE SKIP LOCKED", now, RemindBefore.Seconds(), listingID, shiftID))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("remind: lock listing: %w", err)
	}
	var picked string
	var takers []string
	if err := tx.QueryRow(ctx, `
		SELECT coalesce((SELECT q.requester_id::text FROM trade_requests q WHERE q.id = NULLIF($2, '')::uuid), ''), ARRAY(
		    SELECT q.requester_id::text FROM trade_requests q
		    WHERE q.listing_id = $1 AND q.state = 'active' ORDER BY q.created_at, q.id)`,
		l.ID, l.PickedRequestID).Scan(&picked, &takers); err != nil {
		return false, fmt.Errorf("remind: read requests: %w", err)
	}
	to, err := audience(tree, holders, l, s, picked, takers)
	if err != nil {
		return false, err
	}
	told, err := notice.About(ctx, tx, notice.KindTradeReminder, l.ShiftID, to)
	if err != nil {
		return false, err
	}
	if told == 0 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, "UPDATE listings SET reminded_at = $2 WHERE id = $1", l.ID, now); err != nil {
		return false, fmt.Errorf("remind: %w", err)
	}
	return true, nil
}

// audience returns whom listing l of shift s waits on: for an open
// release its holder, who has to pick; for a pending release, whose
// picked request is picked's, the approvers it is routed to; for an open
// vacancy the approvers each of takers, its active requesters, is routed
// to. A vacancy is never pending (KindVacancy, listings_vacancy_check),
// so any other kind and state is an error.
func audience(tree *org.Tree, holders []rbac.Holder, l Listing, s roster.Shift, picked string, takers []string) ([]string,
	error) {
	switch {
	case l.Kind == KindRelease && l.State == Open:
		return nonEmpty([]string{s.HolderID}), nil
	case l.Kind == KindRelease && l.State == Pending:
		if picked == "" {
			return nil, fmt.Errorf("remind: listing %s: pending with no picked request", l.ID)
		}
		return Route(tree, holders, s.UnitID, s.HolderID, picked)
	case l.Kind == KindVacancy && l.State == Open:
		var to []string
		for _, taker := range takers {
			routed, err := Route(tree, holders, s.UnitID, taker)
			if err != nil {
				return nil, err
			}
			to = append(to, routed...)
		}
		return unique(to), nil
	default:
		return nil, fmt.Errorf("remind: listing %s: unexpected %s %s", l.ID, l.Kind, l.State)
	}
}
