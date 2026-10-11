package trade

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// Queue returns the listings awaiting a decision that are routed to
// approver approverID (AC-18's approvals queue, AC-33, AC-34): each
// pending release whose routing, leaving out its holder and its picked
// requester, reaches them, and each open vacancy with a live request whose
// routing does. Soonest shift first. It reads without locking.
func Queue(ctx context.Context, tx pgx.Tx, approverID string) ([]Listing, error) {
	if err := db.CheckID(approverID); err != nil {
		return nil, fmt.Errorf("queue: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT l.id::text, l.shift_id::text, l.kind, l.listed_by::text, coalesce(l.on_top, 0), coalesce(l.reason, ''), l.state,
		       coalesce(l.picked_request_id::text, ''), l.created_at, l.closed_at,
		       s.unit_id::text, coalesce(s.holder_id::text, ''), coalesce(r.requester_id::text, '')
		FROM listings l
		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		LEFT JOIN trade_requests r ON r.org_id = l.org_id AND r.id = l.picked_request_id
		WHERE l.state = 'pending'
		   OR (l.kind = 'vacancy' AND l.state = 'open' AND EXISTS (
		       SELECT 1 FROM trade_requests q WHERE q.org_id = l.org_id AND q.listing_id = l.id AND q.state = 'active'))
		ORDER BY s.starts_at, l.id`)
	if err != nil {
		return nil, fmt.Errorf("queue: %w", err)
	}
	type due struct {
		l                         Listing
		unitID, holder, requester string
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (due, error) {
		var d due
		var closed *time.Time // an active listing has none
		err := row.Scan(&d.l.ID, &d.l.ShiftID, &d.l.Kind, &d.l.ListedBy, &d.l.OnTop, &d.l.Reason, &d.l.State, &d.l.PickedRequestID,
			&d.l.CreatedAt, &closed, &d.unitID, &d.holder, &d.requester)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("queue: %w", err)
	}
	if len(all) == 0 {
		return nil, nil
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return nil, err
	}
	holders, err := rbac.HoldersOf(ctx, tx, rbac.ApproveTrade)
	if err != nil {
		return nil, err
	}
	var out []Listing
	for _, d := range all {
		to, err := Route(tree, holders, d.unitID, d.holder, d.requester)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(to, func(id string) bool { return strings.EqualFold(id, approverID) }) {
			out = append(out, d.l)
		}
	}
	return out, nil
}
