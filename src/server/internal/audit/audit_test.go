package audit_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// entry is an audit_events row as a test reads it.
type entry struct {
	ActorKind, ActorPersonID, ActorName, Action, TargetType, TargetID, TargetLabel, ScopeUnitID string
	Before, After                                                                               map[string]string
	OccurredAt                                                                                  time.Time
}

func entries(t *testing.T, tx pgx.Tx) []entry {
	t.Helper()
	rows, err := tx.Query(context.Background(), `
		SELECT actor_kind, coalesce(actor_person_id::text, ''), actor_name, action, target_type,
		       coalesce(target_id::text, ''), target_label, coalesce(scope_unit_id::text, ''),
		       coalesce(before, 'null'), coalesce(after, 'null'), occurred_at
		FROM audit_events ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	es, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entry, error) {
		var e entry
		var before, after []byte
		err := row.Scan(&e.ActorKind, &e.ActorPersonID, &e.ActorName, &e.Action, &e.TargetType,
			&e.TargetID, &e.TargetLabel, &e.ScopeUnitID, &before, &after, &e.OccurredAt)
		if err == nil {
			err = errors.Join(json.Unmarshal(before, &e.Before), json.Unmarshal(after, &e.After))
		}
		return e, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return es
}

// newOrgWithPerson returns an organisation and a person in it.
func newOrgWithPerson(t *testing.T, pool *db.AppPool) (org.Org, people.Person) {
	t.Helper()
	ctx := context.Background()
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital", Slug: "audit-" + hex.EncodeToString(b)})
	if err != nil {
		t.Fatal(err)
	}
	var p people.Person
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		p, err = people.Create(ctx, tx, people.NewPerson{StaffID: "A001", Name: "Admin Ann", TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: o.RootUnitID})
		return err
	})
	return o, p
}

// AC-50: an audit event records the actor, action, target, before and after
// values, and time.
func TestAC50RecordWritesTheEvent(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{
			Action: "role.assigned", TargetType: "role_assignment", TargetID: ann.ID, TargetLabel: "Approver at Hospital",
			ScopeUnitID: o.RootUnitID, Before: nil, After: map[string]string{"role": "approver", "unit": "Hospital"},
		})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		// The person is renamed later; the event keeps the name they had.
		_, err := tx.Exec(ctx, "UPDATE persons SET name = 'Ann Renamed' WHERE id = $1", ann.ID)
		return err
	})

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		es := entries(t, tx)
		if len(es) != 1 {
			t.Fatalf("events = %d, want 1", len(es))
		}
		e := es[0]
		t.Run("AC-50/the actor, as named when they acted", func(t *testing.T) {
			if e.ActorKind != "person" || e.ActorPersonID != ann.ID || e.ActorName != "Admin Ann" {
				t.Errorf("actor = %s %s %q, want person %s \"Admin Ann\"", e.ActorKind, e.ActorPersonID, e.ActorName, ann.ID)
			}
		})
		t.Run("AC-50/the action and target", func(t *testing.T) {
			if e.Action != "role.assigned" || e.TargetType != "role_assignment" || e.TargetID != ann.ID ||
				e.TargetLabel != "Approver at Hospital" || e.ScopeUnitID != o.RootUnitID {
				t.Errorf("event = %+v", e)
			}
		})
		t.Run("AC-50/the before and after values", func(t *testing.T) {
			if e.Before != nil || e.After["role"] != "approver" || e.After["unit"] != "Hospital" {
				t.Errorf("before = %v, after = %v", e.Before, e.After)
			}
		})
		t.Run("AC-50/the time", func(t *testing.T) {
			if time.Since(e.OccurredAt) > time.Minute || time.Since(e.OccurredAt) < 0 {
				t.Errorf("occurred at %v, want about now", e.OccurredAt)
			}
		})
		return nil
	})
}

// AC-50: the log is append-only, for the server's role and for the schema
// owner alike.
func TestAC50EventsCannotBeChangedOrDeleted(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{Action: "person.invited", TargetType: "person", TargetID: ann.ID})
	})

	for _, stmt := range []string{
		"UPDATE audit_events SET actor_name = 'someone else'",
		"DELETE FROM audit_events",
		"TRUNCATE audit_events",
	} {
		t.Run("AC-50/the app role cannot run "+stmt, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, stmt)
				return err
			})
			if !testdb.SQLState(err, "42501") {
				t.Errorf("%s = %v, want permission denied (42501)", stmt, err)
			}
		})
		t.Run("AC-50/the schema owner cannot run "+stmt, func(t *testing.T) {
			tx, err := admin.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			_, err = tx.Exec(ctx, stmt)
			if !testdb.Violated(err, "23514", "audit_events_append_only") {
				t.Errorf("%s as the owner = %v, want the audit_events_append_only refusal", stmt, err)
			}
		})
	}
}

func TestRecordRefusals(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	other, stranger := newOrgWithPerson(t, pool)

	tests := []struct {
		name  string
		actor audit.Actor
		ev    audit.Event
		want  error
	}{
		{"AC-58/a person of another organisation as the actor", audit.Person(stranger.ID),
			audit.Event{Action: "role.assigned", TargetType: "role_assignment"}, db.ErrNotFound},
		{"AC-58/a unit of another organisation as the scope", audit.Person(ann.ID),
			audit.Event{Action: "role.assigned", TargetType: "role_assignment", ScopeUnitID: other.RootUnitID}, db.ErrNotFound},
		{"a malformed action", audit.Person(ann.ID), audit.Event{Action: "Assigned", TargetType: "role_assignment"}, audit.ErrInvalidEvent},
		{"an operator without a name", audit.Actor{Kind: audit.ActorOperator}, audit.Event{Action: "org.created", TargetType: "org"}, audit.ErrInvalidEvent},
		{"a person actor with a name of its own", audit.Actor{Kind: audit.ActorPerson, PersonID: ann.ID, Name: "Someone Else"},
			audit.Event{Action: "role.assigned", TargetType: "role_assignment"}, audit.ErrInvalidEvent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				return audit.Record(ctx, tx, tt.actor, tt.ev)
			})
			if !errors.Is(err, tt.want) {
				t.Errorf("Record = %v, want %v", err, tt.want)
			}
			testdb.NoDatabaseError(t, err)
		})
	}
	t.Run("AC-58/a transaction no organisation scopes is named in the refusal", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		err = audit.Record(ctx, tx, audit.Operator, audit.Event{Action: "org.created", TargetType: "org"})
		if !errors.Is(err, db.ErrNotFound) || !strings.Contains(err.Error(), "actor or organisation: ") {
			t.Errorf("Record unscoped = %v, want \"actor or organisation\" wrapping db.ErrNotFound", err)
		}
	})
	t.Run("an operator is recorded by name", func(t *testing.T) {
		testdb.InOrg(t, pool, other.ID, func(tx pgx.Tx) error {
			if err := audit.Record(ctx, tx, audit.Operator, audit.Event{Action: "org.created", TargetType: "org", TargetID: other.ID}); err != nil {
				return err
			}
			es := entries(t, tx)
			if len(es) != 1 || es[0].ActorKind != "operator" || es[0].ActorName != "operator" || es[0].ActorPersonID != "" {
				t.Errorf("events = %+v, want one by the operator", es)
			}
			return nil
		})
	})
}

// AC-50: before and after are flat maps of names to values, so each field is
// chosen by hand; no value at all, nil or empty, stores SQL NULL rather than
// JSON null or {}.
func TestAC50EmptyValuesStoreNull(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)

	for _, tt := range []struct {
		name          string
		before, after map[string]string
		wantBefore    string // the stored JSON, or "" for SQL NULL
		wantAfter     string
	}{
		{"AC-50/nil maps store NULL", nil, nil, "", ""},
		{"AC-50/empty maps store NULL", map[string]string{}, map[string]string{}, "", ""},
		{"AC-50/a value is stored as a JSON object", nil, map[string]string{"role": "approver"}, "", `{"role": "approver"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
				if err := audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{Action: "role.assigned", TargetType: "role_assignment",
					Before: tt.before, After: tt.after}); err != nil {
					return err
				}
				var before, after *string
				if err := tx.QueryRow(ctx, "SELECT before::text, after::text FROM audit_events ORDER BY occurred_at DESC LIMIT 1").
					Scan(&before, &after); err != nil {
					return err
				}
				for _, v := range []struct {
					name string
					got  *string
					want string
				}{{"before", before, tt.wantBefore}, {"after", after, tt.wantAfter}} {
					switch {
					case v.want == "" && v.got != nil:
						t.Errorf("%s = %s, want SQL NULL", v.name, *v.got)
					case v.want != "" && (v.got == nil || *v.got != v.want):
						t.Errorf("%s = %v, want %s", v.name, v.got, v.want)
					}
				}
				return nil
			})
		})
	}
}
