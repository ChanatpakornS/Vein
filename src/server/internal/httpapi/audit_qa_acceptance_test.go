package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qaAuditEvent records a system event at a chosen time, so the viewer's
// time range can be tested at its edges. scope "" is an organisation-wide
// event. It returns the event's ID.
func qaAuditEvent(t *testing.T, f orgFixture, action, scope string, at time.Time) string {
	t.Helper()
	var id string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			INSERT INTO audit_events (occurred_at, actor_kind, actor_name, action, target_type, scope_unit_id)
			VALUES ($1, 'system', 'QA', $2, 'org', NULLIF($3, '')::uuid)
			RETURNING id::text`, at, action, scope).Scan(&id)
	})
	return id
}

// AC-50: who reads which events, over which days, a page at a time; and
// AC-58, that another organisation's events are never read.
func TestAC50AuditViewerQAAcceptance(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil) // clock: 2026-10-04 09:00 UTC
	loc, err := roster.Location(f.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	at := func(y int, m time.Month, d, h, mi, s int) time.Time { return time.Date(y, m, d, h, mi, s, 0, loc) }
	root := f.org.RootUnitID

	qaAuditEvent(t, f, "qa.before_window", f.ward.ID, at(2026, 9, 27, 23, 59, 59))
	qaAuditEvent(t, f, "qa.window_start", f.ward.ID, at(2026, 9, 28, 0, 0, 0))
	qaAuditEvent(t, f, "qa.surgery", f.surgery.ID, at(2026, 10, 2, 12, 0, 0))
	qaAuditEvent(t, f, "qa.org_wide", "", at(2026, 10, 3, 12, 0, 0))
	qaAuditEvent(t, f, "qa.root", root, at(2026, 10, 3, 13, 0, 0))
	qaAuditEvent(t, f, "qa.today", f.ward.ID, at(2026, 10, 4, 10, 0, 0))
	qaAuditEvent(t, f, "qa.after_window", f.ward.ID, at(2026, 10, 5, 0, 0, 0))
	for i := range 51 {
		qaAuditEvent(t, f, "qa_page.event", f.ward.ID, at(2026, 10, 1, 8, 0, i))
	}

	other := newOrgFixture(t, pool, nil)
	otherEvent := qaAuditEvent(t, other, "qa.other_org", other.org.RootUnitID, at(2026, 10, 3, 12, 0, 0))

	admin := f.addPerson(t, "A0001", "Olga", f.ward.ID)
	f.assign(t, admin.ID, root, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	wardApprover := f.addPerson(t, "P0001", "Pim", f.ward.ID)
	f.assign(t, wardApprover.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
	surgeryApprover := f.addPerson(t, "P0002", "Sam", f.ward.ID)
	f.assign(t, surgeryApprover.ID, f.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
	adminC, wardC, surgeryC := f.signedIn(t, admin), f.signedIn(t, wardApprover), f.signedIn(t, surgeryApprover)

	read := func(t *testing.T, c *client, query string) auditEventsBody {
		t.Helper()
		return decodeBody[auditEventsBody](t, c.mustDo(http.MethodGet, "/api/v1/audit-events?"+query, nil, http.StatusOK))
	}
	names := func(b auditEventsBody) []string {
		got := []string{}
		for _, e := range b.Events {
			got = append(got, e.Action)
		}
		return got
	}
	expect := func(t *testing.T, c *client, query string, want ...string) {
		t.Helper()
		if got := names(read(t, c, query)); !slices.Equal(got, want) {
			t.Errorf("GET ?%s = %v, want %v", query, got, want)
		}
	}

	t.Run("AC-50/an Org Admin reads the last 7 days by default, newest first, org-wide events included", func(t *testing.T) {
		expect(t, adminC, "action=qa", "qa.today", "qa.root", "qa.org_wide", "qa.surgery", "qa.window_start")
	})
	t.Run("AC-50/an approver of a ward reads only the ward's events, never org-wide ones", func(t *testing.T) {
		expect(t, wardC, "action=qa", "qa.today", "qa.window_start")
	})
	t.Run("AC-50/an approver of a parent unit reads the units below, not the root's", func(t *testing.T) {
		expect(t, surgeryC, "action=qa", "qa.today", "qa.surgery", "qa.window_start")
	})
	t.Run("AC-50/?unit= below the root leaves out org-wide events", func(t *testing.T) {
		expect(t, adminC, "action=qa&unit="+f.ward.ID, "qa.today", "qa.window_start")
	})
	t.Run("AC-50/?unit= the root keeps org-wide events", func(t *testing.T) {
		expect(t, adminC, "action=qa&unit="+root, "qa.today", "qa.root", "qa.org_wide", "qa.surgery", "qa.window_start")
	})
	t.Run("AC-50/an approver asking for the root is 403", func(t *testing.T) {
		expectError(t, wardC.do(http.MethodGet, "/api/v1/audit-events?unit="+root, nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-50/a one-day range covers the whole day, both ends inclusive", func(t *testing.T) {
		expect(t, adminC, "action=qa&from=2026-09-27&to=2026-09-27", "qa.before_window")
		expect(t, adminC, "action=qa&from=2026-10-05&to=2026-10-05", "qa.after_window")
	})
	t.Run("AC-50/exactly 42 days is accepted", func(t *testing.T) {
		expect(t, adminC, "action=qa&from=2026-08-24&to=2026-10-04",
			"qa.today", "qa.root", "qa.org_wide", "qa.surgery", "qa.window_start", "qa.before_window")
	})
	t.Run("AC-50/43 days is 422 range_invalid", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?from=2026-08-23&to=2026-10-04", nil),
			http.StatusUnprocessableEntity, "range_invalid")
	})
	t.Run("AC-50/a range that ends before it starts is 422 range_invalid", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?from=2026-10-04&to=2026-10-03", nil),
			http.StatusUnprocessableEntity, "range_invalid")
	})
	t.Run("AC-50/an action matches itself or its whole family, not a partial word", func(t *testing.T) {
		expect(t, adminC, "action=qa.today", "qa.today")
		expect(t, adminC, "action=q")
	})
	t.Run("AC-50/a malformed action is 400", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?action=QA", nil), http.StatusBadRequest, "bad_request")
	})
	t.Run("AC-50/50 a page, and more says whether older ones follow", func(t *testing.T) {
		first := read(t, adminC, "action=qa_page")
		if len(first.Events) != 50 || !first.More {
			t.Fatalf("first page = %d events, more %v; want 50, true", len(first.Events), first.More)
		}
		for i := 1; i < len(first.Events); i++ {
			if !first.Events[i].At.Before(first.Events[i-1].At) {
				t.Fatalf("event %d at %v is not older than event %d at %v", i, first.Events[i].At, i-1, first.Events[i-1].At)
			}
		}
		last := read(t, adminC, "action=qa_page&before="+first.Events[49].ID)
		if len(last.Events) != 1 || last.More {
			t.Errorf("last page = %d events, more %v; want 1, false", len(last.Events), last.More)
		}
		exact := read(t, adminC, "action=qa_page&before="+first.Events[0].ID)
		if len(exact.Events) != 50 || exact.More {
			t.Errorf("a page of exactly the remaining 50 = %d events, more %v; want 50, false", len(exact.Events), exact.More)
		}
	})
	t.Run("AC-58/another organisation's events are never read", func(t *testing.T) {
		b := read(t, adminC, "from=2026-09-28&to=2026-10-04")
		for _, e := range b.Events {
			if e.Action == "qa.other_org" || e.ID == otherEvent {
				t.Errorf("read another organisation's event %+v", e)
			}
		}
	})
	t.Run("AC-58/another organisation's unit is not found", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?unit="+other.ward.ID, nil), http.StatusNotFound, "not_found")
	})
	t.Run("AC-58/a page cursor from another organisation reads nothing", func(t *testing.T) {
		if b := read(t, adminC, "before="+otherEvent); len(b.Events) != 0 || b.More {
			t.Errorf("events = %v, more %v; want none", names(b), b.More)
		}
	})
}
