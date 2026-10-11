package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Recorded is an event as the log holds it.
type Recorded struct {
	ID string
	At time.Time
	// ActorID is the person who acted; empty when Vein or the system did.
	ActorID string
	// ActorName is the actor's name as it was when the event was recorded.
	ActorName string
	Action    string
	// Before and After are the changed values, empty when the event
	// recorded none.
	Before, After map[string]string
}

// AboutSQL is About's query: $1 is the target type and $2 the target ID.
// Migration 0017's audit_events_target is the index it is planned on; the
// db package's AC-21 case 3 plans this text.
const AboutSQL = `
		SELECT id::text, occurred_at, coalesce(actor_person_id::text, ''), actor_name, action, coalesce(before, '{}'), coalesce(after, '{}')
		FROM audit_events
		WHERE target_type = $1 AND target_id = $2
		ORDER BY occurred_at, id`

// About returns the events about target targetID of type targetType, in
// the organisation tx is scoped to, oldest first: a thing's history, such
// as a shift's on its detail (AC-21). A target ID that is not a UUID has
// none.
func About(ctx context.Context, tx pgx.Tx, targetType, targetID string) ([]Recorded, error) {
	if db.CheckID(targetID) != nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, AboutSQL, targetType, targetID)
	if err != nil {
		return nil, fmt.Errorf("read audit events: %w", err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Recorded, error) {
		var r Recorded
		err := row.Scan(&r.ID, &r.At, &r.ActorID, &r.ActorName, &r.Action, &r.Before, &r.After)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("read audit events: %w", err)
	}
	return events, nil
}
