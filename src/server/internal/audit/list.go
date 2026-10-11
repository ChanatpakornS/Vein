package audit

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// MaxListed is the most events List returns at once.
const MaxListed = 100

// ErrInvalidQuery reports a Query List cannot read: an action that is not
// a word or a dotted action, a limit below 1 or over MaxListed, or a time
// range that ends before it starts.
var ErrInvalidQuery = errors.New("invalid audit query")

var actionPrefix = regexp.MustCompile(`^[a-z][a-z_]*(\.[a-z][a-z_]*)*$`)

// Query says which events List reads (AC-50).
type Query struct {
	// Units are the units whose events may be read: an event is read when
	// its scope unit is one of them. Who may read what is the caller's to
	// decide, from the units where the reader holds audit.view.
	Units []string
	// Unscoped also reads the events no unit scopes, which concern the
	// whole organisation; only a reader at the root may see them.
	Unscoped bool
	// From and To bound the events' times: From inclusive, To exclusive.
	From, To time.Time
	// Action, if set, reads only that action, such as listing.approved, or
	// the actions it begins, such as listing.
	Action string
	// Before, if set, is an event ID: List reads the events older than it,
	// the next page.
	Before string
	// Limit is how many events to read, 1 to MaxListed.
	Limit int
}

// Entry is an event as the audit viewer shows it.
type Entry struct {
	Recorded
	ActorKind   ActorKind
	TargetType  string
	TargetID    string
	TargetLabel string
	// UnitID is the event's scope unit; empty for the whole organisation.
	UnitID string
}

// List returns the events of the organisation tx is scoped to that q
// names, newest first (AC-50). A unit or Before that is not an ID is
// ErrInvalidQuery. A Before that names no event q could read, such as
// another organisation's or one outside q's units, reads as no page, the
// same whichever it is.
func List(ctx context.Context, tx pgx.Tx, q Query) ([]Entry, error) {
	if q.Limit < 1 || q.Limit > MaxListed || !q.To.After(q.From) ||
		(q.Action != "" && !actionPrefix.MatchString(q.Action)) {
		return nil, fmt.Errorf("list audit events: %w", ErrInvalidQuery)
	}
	for _, id := range q.Units {
		if db.CheckID(id) != nil {
			return nil, fmt.Errorf("list audit events: unit %q: %w", id, ErrInvalidQuery)
		}
	}
	if q.Before != "" && db.CheckID(q.Before) != nil {
		return nil, fmt.Errorf("list audit events: before: %w", ErrInvalidQuery)
	}
	rows, err := tx.Query(ctx, `
		SELECT e.id::text, e.occurred_at, coalesce(e.actor_person_id::text, ''), e.actor_name, e.action,
		       coalesce(e.before, '{}'), coalesce(e.after, '{}'), e.actor_kind, e.target_type,
		       coalesce(e.target_id::text, ''), e.target_label, coalesce(e.scope_unit_id::text, '')
		FROM audit_events e
		WHERE e.occurred_at >= $1 AND e.occurred_at < $2
		  AND (e.scope_unit_id = ANY ($3::uuid[]) OR ($4 AND e.scope_unit_id IS NULL))
		  AND ($5 = '' OR e.action = $5 OR starts_with(e.action, $5 || '.'))
		  AND (NULLIF($6, '') IS NULL
		       OR (e.occurred_at, e.id) < (SELECT b.occurred_at, b.id FROM audit_events b
		                                   WHERE b.id = NULLIF($6, '')::uuid
		                                     AND (b.scope_unit_id = ANY ($3::uuid[]) OR ($4 AND b.scope_unit_id IS NULL))))
		ORDER BY e.occurred_at DESC, e.id DESC
		LIMIT $7`, q.From, q.To, q.Units, q.Unscoped, q.Action, q.Before, q.Limit)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := row.Scan(&e.ID, &e.At, &e.ActorID, &e.ActorName, &e.Action, &e.Before, &e.After, &e.ActorKind,
			&e.TargetType, &e.TargetID, &e.TargetLabel, &e.UnitID)
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	return entries, nil
}
