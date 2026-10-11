package audit_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-21: a thing's history is the events about it, oldest first, each with
// its actor's name and its values; other things' events are not in it, nor
// another organisation's (AC-58).
func TestAC21AboutReadsAThingsEvents(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	other, bob := newOrgWithPerson(t, pool)
	target, elsewhere := ann.ID, o.RootUnitID
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.RecordAll(ctx, tx, audit.Person(ann.ID), []audit.Event{
			{Action: "shift.created", TargetType: "shift", TargetID: target, After: map[string]string{"date": "2026-11-02"}},
			{Action: "shift.created", TargetType: "shift", TargetID: elsewhere},
			{Action: "shift.updated", TargetType: "shift", TargetID: target, Before: map[string]string{"date": "2026-11-02"},
				After: map[string]string{"date": "2026-11-04"}},
			{Action: "person.updated", TargetType: "person", TargetID: target},
		})
	})
	testdb.InOrg(t, pool, other.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(bob.ID), audit.Event{Action: "shift.deleted", TargetType: "shift", TargetID: target})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		got, err := audit.About(ctx, tx, "shift", target)
		if err != nil {
			return err
		}
		if len(got) != 2 || got[0].Action != "shift.created" || got[1].Action != "shift.updated" {
			t.Fatalf("About = %+v, want the shift's created, then updated", got)
		}
		if got[0].ActorName != "Admin Ann" || got[0].After["date"] != "2026-11-02" || len(got[0].Before) != 0 ||
			got[1].Before["date"] != "2026-11-02" || got[1].After["date"] != "2026-11-04" || got[1].At.Before(got[0].At) {
			t.Errorf("About = %+v", got)
		}
		if got, err := audit.About(ctx, tx, "shift", "not-an-id"); err != nil || len(got) != 0 {
			t.Errorf("About a malformed ID = %+v, %v; want none", got, err)
		}
		return nil
	})
}

// AC-21: a history names who acted by ID, so a view can tell a person
// their own words; an event by the operator names no one.
func TestAC21AboutNamesTheActor(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{Action: "shift.created", TargetType: "shift",
			TargetID: ann.ID}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Operator, audit.Event{Action: "shift.updated", TargetType: "shift", TargetID: ann.ID})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		got, err := audit.About(ctx, tx, "shift", ann.ID)
		if err != nil {
			return err
		}
		if len(got) != 2 || got[0].ActorID != ann.ID || got[1].ActorID != "" {
			t.Errorf("About = %+v, want Ann's ID, then none", got)
		}
		return nil
	})
}
