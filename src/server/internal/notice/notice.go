// Package notice keeps the in-app notices Vein gives a person: that a
// roster of one of their units was published (AC-14), and what happened to
// a trade they are part of (Plan 8). Plan 9 sends them over LINE as well.
package notice

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Kind is what a notice is about.
type Kind string

// KindRosterPublished tells a member of a unit that its roster for a month
// was published.
const KindRosterPublished Kind = "roster.published"

// The kinds of notice about a shift being traded, each naming the shift.
const (
	// KindTradeRequested tells a holder someone requested their shift.
	KindTradeRequested Kind = "trade.requested"
	// KindTradeWithdrawn tells a holder a request was withdrawn (AC-48).
	KindTradeWithdrawn Kind = "trade.withdrawn"
	// KindTradePicked tells the picked requester and the approvers that
	// the holder picked a request (AC-29).
	KindTradePicked Kind = "trade.picked"
	// KindTradeApproved tells the holder and the taker a trade was
	// approved (AC-36).
	KindTradeApproved Kind = "trade.approved"
	// KindTradeRejected tells the taker and the holder an approver
	// rejected the picked request (AC-39).
	KindTradeRejected Kind = "trade.rejected"
	// KindTradeDeclined tells a requester their request was declined: the
	// shift went to someone else, or they are no longer eligible (AC-53).
	KindTradeDeclined Kind = "trade.declined"
	// KindTradeCancelled tells everyone involved a listing was cancelled
	// (AC-17, AC-30, AC-54).
	KindTradeCancelled Kind = "trade.cancelled"
	// KindTradeExpired tells everyone involved a listing reached its
	// cutoff (AC-31, AC-56).
	KindTradeExpired Kind = "trade.expired"
	// KindTradeFYI tells the approvers of a taker's home unit that they
	// took a shift of another unit; they cannot block it (AC-35).
	KindTradeFYI Kind = "trade.fyi"
	// KindShiftReassigned tells the old and new holder, and both home
	// units' approvers, of an emergency reassignment (AC-40).
	KindShiftReassigned Kind = "shift.reassigned"
	// KindShiftFlagged tells a Roster Manager that a rostered shift's
	// holder was deactivated (AC-54).
	KindShiftFlagged Kind = "shift.flagged"
)

// Notice is one notice to one person.
type Notice struct {
	ID   string
	Kind Kind
	// RosterID, UnitID and Month, YYYY-MM, are the roster a roster notice
	// is about.
	RosterID string
	UnitID   string
	Month    string
	// ShiftID is the shift a notice about a trade is about; empty once the
	// shift is deleted.
	ShiftID   string
	CreatedAt time.Time
	// ReadAt is when the person read the notice; zero while it is unread.
	ReadAt time.Time
}

// MaxListed is the most notices List returns, and the most MarkRead's
// callers take at once.
const MaxListed = 50

// RosterPublished tells every active member of roster rosterID's unit,
// home or secondary, that it was published, and returns how many it told.
// A roster that is not the organisation's tells no one.
func RosterPublished(ctx context.Context, tx pgx.Tx, rosterID string) (int, error) {
	if err := db.CheckID(rosterID); err != nil {
		return 0, fmt.Errorf("notify roster published: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO notifications (person_id, kind, roster_id)
		SELECT DISTINCT p.id, $2, r.id
		FROM rosters r
		JOIN memberships m ON m.org_id = r.org_id AND m.unit_id = r.unit_id
		JOIN persons p ON p.org_id = m.org_id AND p.id = m.person_id AND p.active
		WHERE r.id = $1`, rosterID, string(KindRosterPublished))
	if err != nil {
		return 0, fmt.Errorf("notify roster published: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// About tells each active person of personIDs, once, kind about shift
// shiftID, and returns how many it told. A shift or person that is not the
// organisation's tells no one. An ID that is not a UUID returns an error
// wrapping db.ErrNotFound before the database sees it.
func About(ctx context.Context, tx pgx.Tx, kind Kind, shiftID string, personIDs []string) (int, error) {
	if err := db.CheckID(shiftID); err != nil {
		return 0, fmt.Errorf("notify %s: %w", kind, err)
	}
	for _, id := range personIDs {
		if err := db.CheckID(id); err != nil {
			return 0, fmt.Errorf("notify %s: person: %w", kind, err)
		}
	}
	if len(personIDs) == 0 {
		return 0, nil
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO notifications (person_id, kind, shift_id)
		SELECT p.id, $2, s.id
		FROM persons p JOIN shifts s ON s.org_id = p.org_id AND s.id = $1
		WHERE p.id = ANY ($3::uuid[]) AND p.active`, shiftID, string(kind), personIDs)
	if err != nil {
		return 0, fmt.Errorf("notify %s: %w", kind, err)
	}
	return int(tag.RowsAffected()), nil
}

// List returns MaxListed of person personID's notices, unread first, then
// newest first, and how many of all theirs are unread. Listing unread
// notices first means none is out of reach: once the listed ones are
// marked read, the next List shows the older unread ones (AC-10).
func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unread int, err error) {
	if err := db.CheckID(personID); err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT n.id::text, n.kind, coalesce(n.roster_id::text, ''), coalesce(r.unit_id::text, ''),
		       coalesce(to_char(r.month, 'YYYY-MM'), ''), coalesce(n.shift_id::text, ''), n.created_at, n.read_at
		FROM notifications n
		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
		WHERE n.person_id = $1
		ORDER BY n.read_at IS NULL DESC, n.created_at DESC, n.id DESC
		LIMIT $2`, personID, MaxListed)
	if err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notice, error) {
		var n Notice
		var read *time.Time
		err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.ShiftID, &n.CreatedAt, &read)
		if read != nil {
			n.ReadAt = *read
		}
		return n, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE person_id = $1 AND read_at IS NULL",
		personID).Scan(&unread); err != nil {
		return nil, 0, fmt.Errorf("count unread notices: %w", err)
	}
	return list, unread, nil
}

// MarkRead marks those of ids that are person personID's unread notices as
// read, and returns how many it marked. IDs of other people's notices, of
// none, or that are not UUIDs are passed over.
func MarkRead(ctx context.Context, tx pgx.Tx, personID string, ids []string) (int, error) {
	if err := db.CheckID(personID); err != nil {
		return 0, fmt.Errorf("mark notices read: %w", err)
	}
	valid := make([]string, 0, len(ids))
	for _, id := range ids {
		if db.CheckID(id) == nil {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return 0, nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE person_id = $1 AND id = ANY ($2::uuid[]) AND read_at IS NULL`, personID, valid)
	if err != nil {
		return 0, fmt.Errorf("mark notices read: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
