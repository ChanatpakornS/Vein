package audit_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa055ID returns the fixed event or target ID ending in n.
func qa055ID(n string) string { return "05500000-0000-4000-8000-000000000" + n }

// qa055Fixture writes, as the schema owner in a transaction the test rolls
// back, the sql-tester's events for audit.About (VEIN-055): in organisation
// A, target T1's shift events out of time order, two tied on occurred_at,
// a roster event with T1's ID and a shift event with no target; in
// organisation B, an event for the same T1 ID and one for target TB. It
// returns the transaction, still the owner's.
func qa055Fixture(t *testing.T, a, b string) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := testdb.Admin(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	t1, tb := qa055ID("101"), qa055ID("102")
	rows := []struct {
		id, org, at, action, targetType string
		target                          *string
		before, after                   *string
	}{
		{qa055ID("003"), a, "2026-11-01 10:10:00+00", "shift.updated", "shift", &t1, qa055Ptr(`{"date":"2026-11-03"}`), qa055Ptr(`{"date":"2026-11-04"}`)},
		{qa055ID("004"), a, "2026-11-01 10:05:00+00", "shift.updated", "shift", &t1, nil, nil},
		{qa055ID("001"), a, "2026-11-01 10:00:00+00", "shift.created", "shift", &t1, nil, qa055Ptr(`{"date":"2026-11-03"}`)},
		{qa055ID("002"), a, "2026-11-01 10:05:00+00", "shift.updated", "shift", &t1, qa055Ptr(`{"minRankId":"x"}`), nil},
		{qa055ID("005"), a, "2026-11-01 10:01:00+00", "roster.published", "roster", &t1, nil, nil},
		{qa055ID("006"), a, "2026-11-01 10:02:00+00", "shift.created", "shift", nil, nil, nil},
		{qa055ID("007"), b, "2026-11-01 10:03:00+00", "shift.deleted", "shift", &t1, nil, nil},
		{qa055ID("008"), b, "2026-11-01 10:04:00+00", "shift.created", "shift", &tb, nil, nil},
	}
	for _, r := range rows {
		if _, err := tx.Exec(ctx, `INSERT INTO audit_events (id, org_id, occurred_at, actor_kind, actor_name, action, target_type, target_id, before, after)
			VALUES ($1, $2, $3, 'system', 'Vein', $4, $5, $6, $7::jsonb, $8::jsonb)`,
			r.id, r.org, r.at, r.action, r.targetType, r.target, r.before, r.after); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE vein_app"); err != nil {
		t.Fatal(err)
	}
	return tx
}

func qa055Ptr(s string) *string { return &s }

// qa055Scope scopes tx to organisation orgID, or to none when it is empty.
func qa055Scope(t *testing.T, tx pgx.Tx, orgID string) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
		t.Fatal(err)
	}
}

func qa055IDs(t *testing.T, tx pgx.Tx, targetType, targetID string) []string {
	t.Helper()
	got, err := audit.About(context.Background(), tx, targetType, targetID)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, e := range got {
		ids = append(ids, e.ID)
	}
	return ids
}

// AC-21 and AC-58: audit.About, the sql-tester's cases 5 to 10 for
// migration 0017 and audit.About, run through the Go function as the
// application role under row-level security.
func TestAC21AC58AboutCases(t *testing.T) {
	pool := testdb.New(t)
	a, _ := newOrgWithPerson(t, pool)
	b, _ := newOrgWithPerson(t, pool)
	tx := qa055Fixture(t, a.ID, b.ID)
	ctx := context.Background()
	t1, tb := qa055ID("101"), qa055ID("102")

	t.Run("AC-58/case 5: the reads run as a role row-level security restricts", func(t *testing.T) {
		var user string
		var bypass bool
		if err := tx.QueryRow(ctx, "SELECT current_user::text, rolbypassrls FROM pg_roles WHERE rolname = current_user").Scan(&user, &bypass); err != nil {
			t.Fatal(err)
		}
		if user != "vein_app" || bypass {
			t.Fatalf("role = %s, bypassrls %v; want vein_app without bypass", user, bypass)
		}
	})
	qa055Scope(t, tx, a.ID)
	t.Run("AC-21/case 6: oldest first, ties by ID, only the target's own events of its type and organisation", func(t *testing.T) {
		want := []string{qa055ID("001"), qa055ID("002"), qa055ID("004"), qa055ID("003")}
		if got := qa055IDs(t, tx, "shift", t1); !slices.Equal(got, want) {
			t.Errorf("About(shift, T1) = %v, want %v", got, want)
		}
	})
	t.Run("AC-21/case 7: a NULL before or after reads as empty, the values as recorded", func(t *testing.T) {
		got, err := audit.About(ctx, tx, "shift", t1)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 4 {
			t.Fatalf("About = %+v", got)
		}
		created, tied, updated := got[0], got[2], got[3]
		if created.Before == nil || len(created.Before) != 0 || created.After["date"] != "2026-11-03" {
			t.Errorf("created = %+v, want before {} and after its date", created)
		}
		if tied.Before == nil || tied.After == nil || len(tied.Before) != 0 || len(tied.After) != 0 {
			t.Errorf("event with NULL before and after = %+v, want both {}", tied)
		}
		if updated.Before["date"] != "2026-11-03" || updated.After["date"] != "2026-11-04" || updated.ActorName != "Vein" {
			t.Errorf("updated = %+v", updated)
		}
	})
	t.Run("AC-58/case 8: as A, B's target reads nothing", func(t *testing.T) {
		if got := qa055IDs(t, tx, "shift", tb); len(got) != 0 {
			t.Errorf("About(shift, TB) as A = %v, want none", got)
		}
	})
	t.Run("AC-21/case 9: an unknown target, or T1 under another type, reads nothing", func(t *testing.T) {
		if got := qa055IDs(t, tx, "shift", qa055ID("199")); len(got) != 0 {
			t.Errorf("unknown = %v", got)
		}
		if got := qa055IDs(t, tx, "unit", t1); len(got) != 0 {
			t.Errorf("unit T1 = %v", got)
		}
	})
	t.Run("AC-21/case 10: the target type discriminates", func(t *testing.T) {
		if got := qa055IDs(t, tx, "roster", t1); !slices.Equal(got, []string{qa055ID("005")}) {
			t.Errorf("About(roster, T1) = %v, want only the roster event", got)
		}
	})
	t.Run("AC-58/case 8: as B, T1 reads only B's event", func(t *testing.T) {
		qa055Scope(t, tx, b.ID)
		if got := qa055IDs(t, tx, "shift", t1); !slices.Equal(got, []string{qa055ID("007")}) {
			t.Errorf("About(shift, T1) as B = %v, want only B's", got)
		}
	})
	t.Run("AC-58/case 8: with no organisation in scope, nothing", func(t *testing.T) {
		qa055Scope(t, tx, "")
		if got := qa055IDs(t, tx, "shift", t1); len(got) != 0 {
			t.Errorf("About unscoped = %v, want none", got)
		}
	})
	t.Run("AC-21/a malformed target ID reads nothing and no error", func(t *testing.T) {
		qa055Scope(t, tx, a.ID)
		for _, id := range []string{"", "nothing", t1 + "x", "' OR 1=1 --"} {
			if got, err := audit.About(ctx, tx, "shift", id); err != nil || len(got) != 0 {
				t.Errorf("About(%q) = %v, %v", id, got, err)
			}
		}
		// The transaction is still usable: no failed query aborted it.
		if got := qa055IDs(t, tx, "shift", t1); len(got) != 4 {
			t.Errorf("after malformed IDs, About(T1) = %v", got)
		}
	})
}
