package trade

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// RemindBefore is how long before a listing's cutoff Vein reminds whoever
// its trade waits on (AC-47).
const RemindBefore = 12 * time.Hour

// RemindDue reminds whoever each active listing of the organisation tx is
// scoped to waits on, once, when its cutoff is RemindBefore away or less
// at now and not yet reached (AC-47): the holder of an open release with
// an active request, who has to pick; the approvers a pending release is
// routed to, who have to decide; and the approvers an open vacancy with an
// active request is routed to, whose pick is the decision. A listing with
// no request waits on no one. It returns how many listings it reminded
// about.
//
// It locks each due listing, skipping one another transaction holds,
// which the next round reminds about if it is still due, and records the
// reminder on the listing (reminded_at), so each listing is reminded about
// once. Only listings of published rosters are reminded about, as only
// those can be decided.
func RemindDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT l.id::text FROM listings l
		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		JOIN rosters ro ON ro.org_id = s.org_id AND ro.id = s.roster_id AND ro.status = 'published'
		JOIN orgs o ON o.id = l.org_id
		WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL
		  AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) - make_interval(secs => $2) <= $1
		  AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) > $1
		  AND (l.state = 'pending' OR EXISTS (
		      SELECT 1 FROM trade_requests q WHERE q.org_id = l.org_id AND q.listing_id = l.id AND q.state = 'active'))
		ORDER BY s.starts_at, l.id`, now, RemindBefore.Seconds())
	if err != nil {
		return 0, fmt.Errorf("remind due: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("remind due: %w", err)
	}
	if len(ids) == 0 {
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
	for _, id := range ids {
		reminded, err := remind(ctx, tx, tree, holders, id, now)
		if err != nil {
			return n, err
		}
		if reminded {
			n++
		}
	}
	return n, nil
}

// remind locks listing id, skipping it if another transaction holds it,
// tells whoever it waits on, and records the reminder at now. It reports whether
// it reminded anyone.
func remind(ctx context.Context, tx pgx.Tx, tree *org.Tree, holders []rbac.Holder, id string, now time.Time) (bool, error) {
	l, err := scanListing(tx.QueryRow(ctx, "SELECT "+listingColumns+
		" FROM listings WHERE id = $1 AND state IN ('open', 'pending') AND reminded_at IS NULL FOR UPDATE SKIP LOCKED", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("remind: lock listing: %w", err)
	}
	var unitID, holderID string
	var takers []string
	if err := tx.QueryRow(ctx, `
		SELECT s.unit_id::text, coalesce(s.holder_id::text, ''), ARRAY(
		    SELECT q.requester_id::text FROM trade_requests q
		    WHERE q.org_id = s.org_id AND q.listing_id = $1 AND q.state IN ('active', 'picked') ORDER BY q.created_at, q.id)
		FROM shifts s WHERE s.id = $2`, l.ID, l.ShiftID).Scan(&unitID, &holderID, &takers); err != nil {
		return false, fmt.Errorf("remind: read shift: %w", err)
	}
	var to []string
	switch {
	case l.Kind == KindRelease && l.State == Open:
		to = nonEmpty([]string{holderID})
	case l.Kind == KindRelease && l.State == Pending:
		picked := ""
		if err := tx.QueryRow(ctx, "SELECT requester_id::text FROM trade_requests WHERE id = $1",
			l.PickedRequestID).Scan(&picked); err != nil {
			return false, fmt.Errorf("remind: read pick: %w", err)
		}
		if to, err = Route(tree, holders, unitID, holderID, picked); err != nil {
			return false, err
		}
	default: // an open vacancy: each requester's approvers
		for _, taker := range takers {
			routed, err := Route(tree, holders, unitID, taker)
			if err != nil {
				return false, err
			}
			to = append(to, routed...)
		}
		to = unique(to)
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeReminder, l.ShiftID, to); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, "UPDATE listings SET reminded_at = $2 WHERE id = $1", l.ID, now); err != nil {
		return false, fmt.Errorf("remind: %w", err)
	}
	return len(to) > 0, nil
}
