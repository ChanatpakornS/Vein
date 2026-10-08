package audit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// AC-50: an event is written in the transaction of its change, so the two
// commit or roll back together.
func TestAC50EventCommitsAndRollsBackWithItsChange(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	t.Run("AC-50/a rolled-back change leaves no event", func(t *testing.T) {
		o, ann := newOrgWithPerson(t, pool)
		err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			tr, err := track.Create(ctx, tx, "Midwifery", []string{"RM"})
			if err != nil {
				return err
			}
			return audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{
				Action: "track.created", TargetType: "track", TargetID: tr.ID, TargetLabel: "Midwifery"})
		})
		if err != nil {
			t.Fatal(err)
		}
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			if es := entries(t, tx); len(es) != 0 {
				t.Errorf("events after rollback = %+v, want none", es)
			}
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM tracks WHERE name = 'Midwifery'").Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("tracks named Midwifery = %d, want 0", n)
			}
			return nil
		})
	})

	t.Run("AC-50/a committed change keeps its event", func(t *testing.T) {
		o, ann := newOrgWithPerson(t, pool)
		var trackID string
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			tr, err := track.Create(ctx, tx, "Midwifery", []string{"RM"})
			if err != nil {
				return err
			}
			trackID = tr.ID
			return audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{
				Action: "track.created", TargetType: "track", TargetID: tr.ID, TargetLabel: "Midwifery"})
		})
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			es := entries(t, tx)
			if len(es) != 1 || es[0].Action != "track.created" || es[0].TargetID != trackID || es[0].TargetLabel != "Midwifery" {
				t.Errorf("events = %+v, want the track.created event for %s", es, trackID)
			}
			return nil
		})
	})

	t.Run("AC-50/a refused event leaves the transaction usable for the change and its event", func(t *testing.T) {
		o, ann := newOrgWithPerson(t, pool)
		_, stranger := newOrgWithPerson(t, pool)
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			err := audit.Record(ctx, tx, audit.Person(stranger.ID), audit.Event{Action: "track.created", TargetType: "track"})
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Record by another organisation's person = %v, want db.ErrNotFound", err)
			}
			tr, err := track.Create(ctx, tx, "Midwifery", []string{"RM"})
			if err != nil {
				return err
			}
			return audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{
				Action: "track.created", TargetType: "track", TargetID: tr.ID, TargetLabel: "Midwifery"})
		})
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			if es := entries(t, tx); len(es) != 1 || es[0].ActorPersonID != ann.ID {
				t.Errorf("events = %+v, want one, by %s", es, ann.ID)
			}
			return nil
		})
	})
}

// AC-50: the time of each event keeps the order in which one transaction
// recorded them.
func TestAC50EventsInOneTransactionKeepTheirOrder(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	actions := []string{"first.event", "second.event", "third.event"}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, a := range actions {
			if err := audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{Action: a, TargetType: "person", TargetID: ann.ID}); err != nil {
				return err
			}
		}
		return nil
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		es := entries(t, tx)
		if len(es) != len(actions) {
			t.Fatalf("events = %d, want %d", len(es), len(actions))
		}
		for i, e := range es {
			if e.Action != actions[i] {
				t.Errorf("event %d = %s, want %s", i, e.Action, actions[i])
			}
			if i > 0 && !e.OccurredAt.After(es[i-1].OccurredAt) {
				t.Errorf("event %d at %v, not after event %d at %v", i, e.OccurredAt, i-1, es[i-1].OccurredAt)
			}
		}
		return nil
	})
}

// AC-50: a change Vein makes itself records the system as the actor, by name.
func TestAC50SystemActorIsRecordedByName(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, _ := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Actor{Kind: audit.ActorSystem, Name: "listing expiry"},
			audit.Event{Action: "listing.expired", TargetType: "listing", TargetLabel: "Night shift 3 Oct"})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		es := entries(t, tx)
		if len(es) != 1 || es[0].ActorKind != "system" || es[0].ActorName != "listing expiry" || es[0].ActorPersonID != "" ||
			es[0].TargetLabel != "Night shift 3 Oct" {
			t.Errorf("events = %+v, want one by the system named \"listing expiry\"", es)
		}
		return nil
	})
}

// AC-50, decision A5: a person the log names cannot be deleted, by the app
// role or the schema owner, so the event's reference stays valid; PDPA
// deletion anonymises the row instead.
func TestAC50APersonTheLogNamesCannotBeDeleted(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{Action: "person.invited", TargetType: "person", TargetID: ann.ID})
	})

	t.Run("AC-50/the app role cannot delete the actor", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "DELETE FROM persons WHERE id = $1", ann.ID)
			return err
		})
		if !testdb.Violated(err, "23503", "audit_events_actor_fk") {
			t.Errorf("DELETE of the actor = %v, want the audit_events_actor_fk refusal", err)
		}
	})
	t.Run("AC-50/the schema owner cannot delete the actor", func(t *testing.T) {
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, "DELETE FROM persons WHERE org_id = $1 AND id = $2", o.ID, ann.ID)
		if !testdb.Violated(err, "23503", "audit_events_actor_fk") {
			t.Errorf("DELETE of the actor as the owner = %v, want the audit_events_actor_fk refusal", err)
		}
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if es := entries(t, tx); len(es) != 1 || es[0].ActorPersonID != ann.ID || es[0].ActorName != "Admin Ann" {
			t.Errorf("events = %+v, want the one event, intact", es)
		}
		return nil
	})
}

// AC-58: one organisation's audit events are not found from another, and
// cannot be written into another.
func TestAC58AuditEventsOfAnotherOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, _ := newOrgWithPerson(t, pool)
	b, ben := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(ben.ID), audit.Event{Action: "person.invited", TargetType: "person", TargetID: ben.ID})
	})
	var bEvent string
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT id::text FROM audit_events").Scan(&bEvent)
	})

	t.Run("AC-58/another organisation's event is not found", func(t *testing.T) {
		testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
			if es := entries(t, tx); len(es) != 0 {
				t.Errorf("organisation A sees events %+v, want none", es)
			}
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE id = $1 OR org_id = $2", bEvent, b.ID).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("organisation A finds %d of B's events, want 0", n)
			}
			return nil
		})
	})
	t.Run("AC-58/an event cannot be written into another organisation", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, a.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO audit_events (org_id, actor_kind, actor_name, action, target_type)
				VALUES ($1, 'system', 'forged', 'org.created', 'org')`, b.ID)
			return err
		})
		if !testdb.RowLevelSecurityRefused(err) {
			t.Errorf("insert into B from A = %v, want the row-level security refusal", err)
		}
	})
	t.Run("AC-58/a transaction no organisation scopes records nothing", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		err = audit.Record(ctx, tx, audit.Operator, audit.Event{Action: "org.created", TargetType: "org"})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Record unscoped = %v, want db.ErrNotFound", err)
		}
		testdb.NoDatabaseError(t, err)
	})
}
