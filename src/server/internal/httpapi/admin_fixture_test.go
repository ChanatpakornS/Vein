package httpapi

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// auditEvent is an audit_events row as the admin tests read it.
type auditEvent struct {
	ActorPersonID, Action, TargetType, TargetID, TargetLabel, ScopeUnitID string
	Before, After                                                         map[string]string
}

// events returns the organisation's audit events with action, oldest
// first.
func (f orgFixture) events(t *testing.T, action string) []auditEvent {
	t.Helper()
	var out []auditEvent
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT coalesce(actor_person_id::text, ''), action, target_type, coalesce(target_id::text, ''),
			       target_label, coalesce(scope_unit_id::text, ''), coalesce(before, 'null'), coalesce(after, 'null')
			FROM audit_events WHERE action = $1 ORDER BY occurred_at`, action)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (auditEvent, error) {
			var e auditEvent
			var before, after []byte
			err := row.Scan(&e.ActorPersonID, &e.Action, &e.TargetType, &e.TargetID, &e.TargetLabel, &e.ScopeUnitID, &before, &after)
			if err == nil {
				e.Before, e.After = decodeBody[map[string]string](t, before), decodeBody[map[string]string](t, after)
			}
			return e, err
		})
		return err
	})
	return out
}

// auditCount returns how many audit events the organisation has.
func (f orgFixture) auditCount(t *testing.T) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM audit_events").Scan(&n)
	})
	return n
}
