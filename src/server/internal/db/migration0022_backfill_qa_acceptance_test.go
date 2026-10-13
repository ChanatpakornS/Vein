package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC61Migration0022CountsFromTheLastDeactivation applies 0022, by the
// migrator, to a database migrated to 0021 that already holds inactive
// people, as a deployment meets it. AC-61 anonymises deactivated staff a year
// after their deactivation and no sooner, so a person inactive before 0022
// counts from their last person.deactivated event in their own organisation,
// or from the migration when the log has none.
func TestAC61Migration0022CountsFromTheLastDeactivation(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	pool, _ := scratchDatabase(t, admin, parseURL(t, admin.Config().ConnString()))
	if err := db.MigrateFS(ctx, pool, migrationsUpTo(t, "0021_notice_delivery")); err != nil {
		t.Fatalf("migrate to 0021: %v", err)
	}
	const (
		orgA = "a0220000-0000-4000-8000-00000000e001"
		orgB = "b0220000-0000-4000-8000-00000000e001"
	)
	id := func(o, n string) string { return o[:8] + "-0000-4000-8000-0000000000" + n }
	active := id(orgA, "01")    // active: no date
	twice := id(orgA, "02")     // deactivated twice, reactivated between
	noEvent := id(orgA, "03")   // inactive, the log has no deactivation
	otherOrgs := id(orgB, "04") // inactive in B; only A's log names their ID
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, o := range []string{orgA, orgB} {
		p := o[:8]
		exec("INSERT INTO orgs (id, name) VALUES ($1, 'QA 0022 '||$2)", o, p)
		exec("INSERT INTO units (id, org_id, name, is_trading_boundary) VALUES ($1, $2, 'Root', true)", p+"-0000-4000-8000-00000000e101", o)
		exec("INSERT INTO tracks (id, org_id, name) VALUES ($1, $2, 'Nursing')", p+"-0000-4000-8000-00000000e201", o)
		exec("INSERT INTO ranks (id, org_id, track_id, name, level) VALUES ($1, $2, $3, 'RN', 1)", p+"-0000-4000-8000-00000000e301", o, p+"-0000-4000-8000-00000000e201")
	}
	for _, p := range []struct {
		org, id string
		active  bool
	}{{orgA, active, true}, {orgA, twice, false}, {orgA, noEvent, false}, {orgB, otherOrgs, false}} {
		o := p.org[:8]
		exec("SELECT set_config('app.org_id', $1, true)", p.org)
		exec("INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id, active) VALUES ($1, $2, $3, 'P', $4, $5, $6)",
			p.id, p.org, "S"+p.id[len(p.id)-2:], o+"-0000-4000-8000-00000000e201", o+"-0000-4000-8000-00000000e301", p.active)
		exec("INSERT INTO memberships (org_id, person_id, unit_id, is_home) VALUES ($1, $2, $3, true)", p.org, p.id, o+"-0000-4000-8000-00000000e101")
		exec("SET CONSTRAINTS ALL IMMEDIATE")
		exec("SET CONSTRAINTS ALL DEFERRED")
		exec("SELECT set_config('app.org_id', '', true)")
	}
	event := func(org, action, target, at string) {
		exec(`INSERT INTO audit_events (org_id, occurred_at, actor_kind, actor_name, action, target_type, target_id)
			VALUES ($1, $2::timestamptz, 'system', 'Vein', $3, 'person', $4)`, org, at, action, target)
	}
	event(orgA, "person.deactivated", twice, "2025-01-01 00:00+00")
	event(orgA, "person.reactivated", twice, "2025-03-01 00:00+00")
	event(orgA, "person.deactivated", twice, "2025-06-01 00:00+00")
	event(orgA, "person.created", noEvent, "2020-01-01 00:00+00")
	// A's log naming B's person's ID is not B's person's deactivation.
	event(orgA, "person.deactivated", otherOrgs, "2020-01-01 00:00+00")
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	before := time.Now()
	if err := db.MigrateFS(ctx, pool, db.Migrations); err != nil {
		t.Fatalf("migrate to the head: %v", err)
	}
	after := time.Now()
	at := func(t *testing.T, person string) *time.Time {
		t.Helper()
		var d *time.Time
		if err := pool.QueryRow(ctx, "SELECT deactivated_at FROM persons WHERE id = $1", person).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	// The migration's now() is its transaction's start; allow the clocks a second.
	isMigrationTime := func(d *time.Time) bool {
		return d != nil && !d.Before(before.Add(-time.Second)) && !d.After(after.Add(time.Second))
	}
	t.Run("AC-61/an active person has no deactivation date", func(t *testing.T) {
		if d := at(t, active); d != nil {
			t.Errorf("deactivated_at = %v, want NULL", d)
		}
	})
	t.Run("AC-61/an inactive person counts from their last person.deactivated event", func(t *testing.T) {
		want := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
		if d := at(t, twice); d == nil || !d.Equal(want) {
			t.Errorf("deactivated_at = %v, want %v", d, want)
		}
	})
	t.Run("AC-61/an inactive person with no deactivation in the log counts from the migration", func(t *testing.T) {
		if d := at(t, noEvent); !isMigrationTime(d) {
			t.Errorf("deactivated_at = %v, want between %v and %v", d, before, after)
		}
	})
	t.Run("AC-61/another organisation's log does not date a person", func(t *testing.T) {
		if d := at(t, otherOrgs); !isMigrationTime(d) {
			t.Errorf("deactivated_at = %v, want the migration's time, not A's 2020 event", d)
		}
	})
	t.Run("AC-61/a year on, only the organisation of the one deactivated in 2025 is due", func(t *testing.T) {
		var due []string
		if err := pool.QueryRow(ctx, "SELECT orgs_with_lapsed_people(now() - interval '1 year')::text[]").Scan(&due); err != nil {
			t.Fatal(err)
		}
		if len(due) != 1 || due[0] != orgA {
			t.Errorf("due = %v, want [%s] (B's person was dated from the migration)", due, orgA)
		}
	})
	t.Run("AC-61/the audit log is unchanged by the migration", func(t *testing.T) {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE org_id IN ($1, $2)", orgA, orgB).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 5 {
			t.Errorf("audit events = %d, want the 5 written before", n)
		}
	})
}
