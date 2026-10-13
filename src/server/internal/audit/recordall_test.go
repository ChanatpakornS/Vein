package audit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-50: RecordAll writes many events in one statement, in their order, each
// as Record would; refused, it writes none.
func TestAC50RecordAllWritesEveryEventInOrder(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.RecordAll(ctx, tx, audit.Person(ann.ID), []audit.Event{
			{Action: "person.created", TargetType: "person", TargetID: ann.ID, TargetLabel: "One", After: map[string]string{"name": "One"}},
			{Action: "person.updated", TargetType: "person", TargetID: ann.ID, TargetLabel: "Two", ScopeUnitID: o.RootUnitID,
				Before: map[string]string{"name": "One"}, After: map[string]string{"name": "Two"}},
		})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		es := entries(t, tx)
		if len(es) != 2 || es[0].TargetLabel != "One" || es[0].Before != nil || es[1].TargetLabel != "Two" ||
			es[1].Before["name"] != "One" || es[1].After["name"] != "Two" || es[1].ScopeUnitID != o.RootUnitID ||
			es[0].ActorName != ann.Name || !es[0].OccurredAt.Before(es[1].OccurredAt) {
			t.Errorf("events = %+v", es)
		}
		return nil
	})
	_, stranger := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		err := audit.RecordAll(ctx, tx, audit.Person(stranger.ID), []audit.Event{{Action: "person.created", TargetType: "person"}})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("another organisation's actor = %v, want ErrNotFound", err)
		}
		if n := len(entries(t, tx)); n != 2 {
			t.Errorf("events = %d, want the 2 from before", n)
		}
		return nil
	})
}
