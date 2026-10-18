package pdpa_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// record commits an audit event of action on the fixture's shift, made by
// actorID, with after.
func (f fixture) record(t *testing.T, actorID, action string, after map[string]string) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return audit.Record(context.Background(), tx, audit.Person(actorID), audit.Event{Action: action, TargetType: "shift",
			TargetID: f.shift, TargetLabel: "Ward 5A 2026-11-12", ScopeUnitID: f.ward.ID, After: after})
	})
}

// reasons returns the reason in after of each audit event the person
// personID made, by action.
func (f fixture) reasons(t *testing.T, personID string) map[string]string {
	t.Helper()
	out := map[string]string{}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT action, coalesce(after->>'reason', '') FROM audit_events WHERE actor_person_id = $1`, personID)
		if err != nil {
			return err
		}
		var action, reason string
		_, err = pgx.ForEachRow(rows, []any{&action, &reason}, func() error {
			if reason != "" {
				out[action] = reason
			}
			return nil
		})
		return err
	})
	return out
}

// AC-65: an erasure turns the reason in every audit event of the person's
// that carries their free text into "(erased)", leaves a code Vein wrote
// and other people's reasons, and the audit log refuses every other change,
// the schema owner's included.
func TestAC65ErasureClearsTheReasonsInTheAuditLog(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	for _, e := range []struct{ action, reason string }{
		{"listing.released", "my mother is in hospital"},
		{"listing.approved", "no one else can"},
		{"listing.rejected", "over her hours"},
		{"shift.reassigned", "Ben is sick"},
		{"listing.cancelled", "holder_inactive"},
	} {
		f.record(t, f.ann.ID, e.action, map[string]string{"reason": e.reason})
	}
	f.record(t, f.ben.ID, "listing.released", map[string]string{"reason": "Ben's own reason"})
	other.record(t, other.ann.ID, "listing.released", map[string]string{"reason": "another hospital's"})
	f.deactivate(t, f.ann)
	other.deactivate(t, other.ann)
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		_, err := pdpa.Erase(ctx, tx, audit.Person(other.ben.ID), other.ann.ID)
		return err
	})
	t.Run("AC-65/erase_audit_reasons changes nothing of a person who is not erased", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var n int
			if err := tx.QueryRow(ctx, "SELECT erase_audit_reasons($1)", f.ann.ID).Scan(&n); err != nil || n != 0 {
				t.Errorf("erase_audit_reasons = %d, %v; want 0", n, err)
			}
			return nil
		})
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID)
		return err
	})
	t.Run("AC-65/every reason she wrote in the audit log reads (erased)", func(t *testing.T) {
		want := map[string]string{"listing.released": pdpa.ErasedReason, "listing.approved": pdpa.ErasedReason,
			"listing.rejected": pdpa.ErasedReason, "shift.reassigned": pdpa.ErasedReason, "listing.cancelled": "holder_inactive"}
		got := f.reasons(t, f.ann.ID)
		for action, reason := range want {
			if got[action] != reason {
				t.Errorf("%s reason = %q, want %q", action, got[action], reason)
			}
		}
	})
	t.Run("AC-65/another person's reason stays", func(t *testing.T) {
		if got := f.reasons(t, f.ben.ID)["listing.released"]; got != "Ben's own reason" {
			t.Errorf("Ben's reason = %q", got)
		}
	})
	t.Run("AC-65/erase_audit_reasons reaches no other organisation's events", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var n int
			if err := tx.QueryRow(ctx, "SELECT erase_audit_reasons($1)", other.ann.ID).Scan(&n); err != nil || n != 0 {
				t.Errorf("erase_audit_reasons = %d, %v; want 0", n, err)
			}
			return nil
		})
	})
	t.Run("AC-65/the server still cannot update the audit log", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"(erased)"')
				WHERE actor_person_id = $1`, f.ben.ID)
			return err
		})
		if !testdb.SQLState(err, "42501") {
			t.Errorf("err = %v, want permission denied (42501)", err)
		}
	})
	admin := testdb.Admin(t)
	// Each statement changes events of person $1 alone; the owner sees
	// every organisation's.
	const reason = `UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"(erased)"') WHERE actor_person_id = $1`
	for _, c := range []struct{ name, stmt, person string }{
		{"a reason of hers made anything but (erased)",
			`UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"x"') WHERE actor_person_id = $1 AND action = 'listing.released'`,
			f.ann.ID},
		{"another value of her event changed with the reason",
			`UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"(erased)"'), actor_name = 'x'
			 WHERE actor_person_id = $1 AND action = 'listing.released'`, f.ann.ID},
		{"another key of her event's after changed",
			`UPDATE audit_events SET after = after || '{"state": "x"}' WHERE actor_person_id = $1 AND action = 'listing.released'`,
			f.ann.ID},
		{"a code of hers made (erased)", reason + " AND action = 'listing.cancelled'", f.ann.ID},
		{"the reason of someone not erased made (erased)", reason, f.ben.ID},
		{"her events deleted", `DELETE FROM audit_events WHERE actor_person_id = $1`, f.ann.ID},
	} {
		t.Run("AC-65/the schema owner is refused "+c.name, func(t *testing.T) {
			tx, err := admin.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			tag, err := tx.Exec(ctx, c.stmt, c.person)
			if !testdb.Violated(err, "23514", "audit_events_append_only") {
				t.Errorf("%s = %v (%v), want the audit_events_append_only refusal", c.stmt, tag, err)
			}
		})
	}
}
