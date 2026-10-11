package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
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
