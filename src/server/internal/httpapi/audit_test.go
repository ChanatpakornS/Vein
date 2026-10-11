package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-50: the audit viewer shows who did what, when, before and after,
// override reasons among them, of the units where the reader holds
// audit.view; the whole organisation's events only to someone who holds
// it at the root.
func TestAC50TheAuditViewerShowsTheEventsInScope(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	admin := f.addPerson(t, "A0001", "Olga", f.ward.ID)
	f.assign(t, admin.ID, f.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	approver := f.addPerson(t, "P0001", "Pim", f.ward.ID)
	f.assign(t, approver.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
	staff := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return audit.RecordAll(context.Background(), tx, audit.Person(admin.ID), []audit.Event{
			{Action: "org.settings_changed", TargetType: "org", TargetID: f.org.ID, ScopeUnitID: f.org.RootUnitID},
			{Action: "shift.updated", TargetType: "shift", TargetLabel: "Surgery 2026-11-10", ScopeUnitID: f.surgery.ID},
			{Action: "listing.approved", TargetType: "shift", TargetLabel: "Ward 5A 2026-11-10", ScopeUnitID: f.ward.ID,
				Before: map[string]string{"holder": "Ann"}, After: map[string]string{"holder": "Cat", "override": "true", "reason": "short-staffed"}},
		})
	})
	loc, err := roster.Location(f.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().In(loc)
	span := "from=" + today.AddDate(0, 0, -1).Format(time.DateOnly) + "&to=" + today.AddDate(0, 0, 1).Format(time.DateOnly)
	read := func(t *testing.T, c *client, query string) auditEventsBody {
		t.Helper()
		return decodeBody[auditEventsBody](t, c.mustDo(http.MethodGet, "/api/v1/audit-events?"+span+query, nil, http.StatusOK))
	}
	ours := func(b auditEventsBody) []string {
		var got []string
		for _, e := range b.Events {
			if e.Actor.Name == "Olga" {
				got = append(got, e.Action)
			}
		}
		return got
	}
	adminC, approverC := f.signedIn(t, admin), f.signedIn(t, approver)
	t.Run("AC-50/an Org Admin reads every unit's events and the organisation's", func(t *testing.T) {
		got := ours(read(t, adminC, ""))
		want := []string{"listing.approved", "shift.updated", "org.settings_changed"}
		if !slices.Equal(got, want) {
			t.Errorf("actions = %v, want %v", got, want)
		}
	})
	t.Run("AC-50/an approver of the ward reads the ward's events only", func(t *testing.T) {
		b := read(t, approverC, "")
		if got := ours(b); !slices.Equal(got, []string{"listing.approved"}) {
			t.Fatalf("actions = %v, want [listing.approved]", got)
		}
		var e auditEventBody
		for _, x := range b.Events {
			if x.Action == "listing.approved" {
				e = x
			}
		}
		if e.Actor.Kind != audit.ActorPerson || e.UnitID != f.ward.ID || e.UnitName != "Ward 5A" ||
			e.Target.Label != "Ward 5A 2026-11-10" || e.Before["holder"] != "Ann" ||
			e.After["override"] != "true" || e.After["reason"] != "short-staffed" {
			t.Errorf("event = %+v", e)
		}
	})
	t.Run("AC-50/?unit= narrows to a unit and the units below", func(t *testing.T) {
		if got := ours(read(t, adminC, "&unit="+f.surgery.ID)); !slices.Equal(got, []string{"listing.approved", "shift.updated"}) {
			t.Errorf("actions = %v", got)
		}
	})
	t.Run("AC-50/?action= picks an action family", func(t *testing.T) {
		if got := ours(read(t, adminC, "&action=listing")); !slices.Equal(got, []string{"listing.approved"}) {
			t.Errorf("actions = %v", got)
		}
	})
	t.Run("AC-50/a page at a time", func(t *testing.T) {
		all := read(t, adminC, "")
		var mine []auditEventBody
		for _, e := range all.Events {
			if e.Actor.Name == "Olga" {
				mine = append(mine, e)
			}
		}
		if len(mine) != 3 {
			t.Fatalf("events = %d, want 3", len(mine))
		}
		if got := ours(read(t, adminC, "&before="+mine[0].ID)); !slices.Equal(got, []string{"shift.updated", "org.settings_changed"}) {
			t.Errorf("after the first, actions = %v", got)
		}
	})
	t.Run("AC-50/outside the reader's scope is 403", func(t *testing.T) {
		expectError(t, approverC.do(http.MethodGet, "/api/v1/audit-events?unit="+f.surgery.ID, nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-50/staff without audit.view are refused", func(t *testing.T) {
		expectError(t, f.signedIn(t, staff).do(http.MethodGet, "/api/v1/audit-events", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-50/a range over 42 days is 422", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?from=2026-01-01&to=2026-03-31", nil),
			http.StatusUnprocessableEntity, "range_invalid")
	})
	t.Run("AC-50/a malformed page cursor is 400", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?before=nope", nil), http.StatusBadRequest, "bad_request")
	})
}

// devAuditEvent records a system event at a chosen time; scope "" is an
// organisation-wide event. It returns the event's ID.
func devAuditEvent(t *testing.T, f orgFixture, action, scope string, at time.Time) string {
	t.Helper()
	var id string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			INSERT INTO audit_events (occurred_at, actor_kind, actor_name, action, target_type, scope_unit_id)
			VALUES ($1, 'system', 'Dev', $2, 'org', NULLIF($3, '')::uuid)
			RETURNING id::text`, at, action, scope).Scan(&id)
	})
	return id
}

// AC-50: a missing end of the range defaults on its own, a unit ID reads
// the same in either case, a page cursor outside the reader's scope reads
// nothing, and a unit's events stay readable after it moves, since a unit
// that has events cannot be deleted.
func TestAC50TheAuditViewerEdges(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil) // clock: 2026-10-04 09:00 UTC
	loc, err := roster.Location(f.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	at := func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, loc) }
	var ward9 org.Unit
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		ward9, err = org.AddUnit(context.Background(), tx, f.surgery.ID, "Ward 9")
		return err
	})
	devAuditEvent(t, f, "dev.before", f.ward.ID, at(9, 24, 23))
	devAuditEvent(t, f, "dev.from", f.ward.ID, at(9, 25, 0))
	devAuditEvent(t, f, "dev.to", f.ward.ID, at(10, 1, 12))
	devAuditEvent(t, f, "dev.after_to", f.ward.ID, at(10, 2, 12))
	orgWide := devAuditEvent(t, f, "dev.org_wide", "", at(10, 3, 12))
	devAuditEvent(t, f, "dev.today", f.ward.ID, at(10, 4, 8))
	devAuditEvent(t, f, "moved.event", ward9.ID, at(10, 3, 13))

	admin := f.addPerson(t, "A0001", "Olga", f.ward.ID)
	f.assign(t, admin.ID, f.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	approver := f.addPerson(t, "P0001", "Pim", f.ward.ID)
	f.assign(t, approver.ID, f.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
	adminC, approverC := f.signedIn(t, admin), f.signedIn(t, approver)
	read := func(t *testing.T, c *client, query string) auditEventsBody {
		t.Helper()
		return decodeBody[auditEventsBody](t, c.mustDo(http.MethodGet, "/api/v1/audit-events?"+query, nil, http.StatusOK))
	}
	expect := func(t *testing.T, c *client, query string, want ...string) {
		t.Helper()
		var got []string
		for _, e := range read(t, c, query).Events {
			got = append(got, e.Action)
		}
		if !slices.Equal(got, want) {
			t.Errorf("GET ?%s = %v, want %v", query, got, want)
		}
	}
	t.Run("AC-50/?to= alone reads the 7 days that end then", func(t *testing.T) {
		expect(t, adminC, "action=dev&to=2026-10-01", "dev.to", "dev.from")
	})
	t.Run("AC-50/?from= alone reads up to today", func(t *testing.T) {
		expect(t, adminC, "action=dev&from=2026-10-01", "dev.today", "dev.org_wide", "dev.after_to", "dev.to")
	})
	t.Run("AC-50/?from= alone after today is 422 range_invalid", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?from=2026-10-05", nil),
			http.StatusUnprocessableEntity, "range_invalid")
	})
	t.Run("AC-50/?unit= reads the same in upper case", func(t *testing.T) {
		q := "action=dev&from=2026-10-03&to=2026-10-04&unit="
		expect(t, adminC, q+strings.ToUpper(f.org.RootUnitID), "dev.today", "dev.org_wide")
		expect(t, adminC, q+strings.ToUpper(f.ward.ID), "dev.today")
	})
	t.Run("AC-50/a page cursor outside the reader's scope reads nothing", func(t *testing.T) {
		if b := read(t, approverC, "from=2026-09-28&to=2026-10-04&before="+orgWide); len(b.Events) != 0 || b.More {
			t.Errorf("events = %+v, more %v; want none", b.Events, b.More)
		}
		// The same cursor, in scope, pages on.
		expect(t, adminC, "action=dev&from=2026-09-28&to=2026-10-04&before="+orgWide, "dev.after_to", "dev.to")
	})
	t.Run("AC-50/a unit's events stay readable after it moves", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			return org.MoveUnit(context.Background(), tx, ward9.ID, f.org.RootUnitID)
		})
		b := read(t, adminC, "action=moved&from=2026-10-03&to=2026-10-03")
		if len(b.Events) != 1 || b.Events[0].UnitID != ward9.ID || b.Events[0].UnitName != "Ward 9" {
			t.Errorf("events = %+v, want Ward 9's event", b.Events)
		}
	})
	t.Run("AC-50/a unit that has events cannot be deleted, so the tree holds every event's unit", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), "DELETE FROM units WHERE id = $1", ward9.ID)
			return err
		})
		if !db.ConstraintViolated(err, "audit_events_scope_unit_fk") {
			t.Errorf("delete Ward 9 = %v, want audit_events_scope_unit_fk", err)
		}
	})
}
