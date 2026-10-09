// Package notice keeps the in-app notices Vein gives a person (AC-14): for
// now, that a roster of one of their units was published. Plan 9 adds the
// other kinds and sends them over LINE as well.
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

// Notice is one notice to one person.
type Notice struct {
	ID   string
	Kind Kind
	// RosterID, UnitID and Month, YYYY-MM, are the roster a roster notice
	// is about.
	RosterID  string
	UnitID    string
	Month     string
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
		       coalesce(to_char(r.month, 'YYYY-MM'), ''), n.created_at, n.read_at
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
		err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.CreatedAt, &read)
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
