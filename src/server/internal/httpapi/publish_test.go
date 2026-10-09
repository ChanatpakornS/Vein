package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-14: publishing a Draft shows its shifts to the unit's members and
// gives each of them an in-app notice, once.
func TestAC14PublishingShowsTheRosterToMembersAndNotifiesThem(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	morning := r.addShift(t, r.ann, r.morning, 3)
	draft := r.getRoster(t, r.manager)
	publish := "/api/v1/rosters/" + draft.ID + "/publish"
	t.Run("AC-14/a publish from an old view is refused", func(t *testing.T) {
		before := r.auditCount(t)
		expectError(t, r.manager.do(http.MethodPost, publish, map[string]int{"revision": draft.Revision - 1}),
			http.StatusConflict, "roster_stale")
		if got := r.getRoster(t, r.manager); got.Status != "draft" || got.Revision != draft.Revision {
			t.Errorf("roster after a stale publish = %+v, want the Draft as it was", got)
		}
		if after := r.auditCount(t); after != before {
			t.Errorf("audit events %d → %d after a refused publish", before, after)
		}
	})
	t.Run("AC-14/a member with no roster.manage cannot publish", func(t *testing.T) {
		expectError(t, r.staff.do(http.MethodPost, publish, map[string]int{"revision": draft.Revision}), http.StatusForbidden, "forbidden")
	})
	got := decodeBody[publishedBody](t, r.manager.mustDo(http.MethodPost, "/api/v1/rosters/"+strings.ToUpper(draft.ID)+"/publish",
		map[string]int{"revision": draft.Revision}, http.StatusOK))
	if got.Status != "published" || got.Revision != draft.Revision+1 || got.PublishedAt.IsZero() || got.Notified != 7 {
		t.Fatalf("publish = %+v; want published, with the ward's seven active members told", got)
	}
	t.Run("AC-14/members see the published shifts", func(t *testing.T) {
		seen := r.getRoster(t, r.nobody)
		if seen.Status != "published" || seen.CanManage || len(seen.Shifts) != 1 || seen.Shifts[0].ID != morning.ID || seen.PublishedAt == nil {
			t.Errorf("a member's roster = %+v", seen)
		}
	})
	t.Run("AC-14/each member has a notice of the ward's month", func(t *testing.T) {
		for _, c := range []*client{r.staff, r.nobody, r.manager} {
			n := decodeBody[noticesBody](t, c.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
			if n.Unread != 1 || len(n.Notices) != 1 || n.Notices[0].Kind != "roster.published" || n.Notices[0].Read ||
				n.Notices[0].Roster == nil || *n.Notices[0].Roster != (noticeRosterBody{ID: draft.ID, UnitID: r.ward.ID, UnitName: "Ward 5A", Month: r.month.String()}) {
				t.Errorf("notices = %+v", n)
			}
		}
		if n := decodeBody[noticesBody](t, r.signedIn(t, r.dee).mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); n.Unread != 0 || len(n.Notices) != 0 {
			t.Errorf("Dee of Surgery has notices %+v", n)
		}
	})
	t.Run("AC-50/publishing is audited once under the ward", func(t *testing.T) {
		again := decodeBody[publishedBody](t, r.manager.mustDo(http.MethodPost, publish, map[string]int{"revision": 0}, http.StatusOK))
		if again.Notified != 0 || again.Revision != got.Revision || !again.PublishedAt.Equal(got.PublishedAt) {
			t.Errorf("publish again = %+v, want it as it was", again)
		}
		evs := r.events(t, "roster.published")
		if len(evs) != 1 || evs[0].ActorPersonID != r.managerID || evs[0].ScopeUnitID != r.ward.ID || evs[0].TargetID != draft.ID ||
			evs[0].Before["status"] != "draft" || evs[0].After["status"] != "published" || evs[0].After["notified"] != "7" {
			t.Errorf("events = %+v", evs)
		}
		if n := decodeBody[noticesBody](t, r.staff.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); len(n.Notices) != 1 {
			t.Errorf("notices after publishing again = %+v, want one", n)
		}
	})
	t.Run("AC-14/a notice is read once", func(t *testing.T) {
		n := decodeBody[noticesBody](t, r.staff.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
		ids := map[string][]string{"ids": {strings.ToUpper(n.Notices[0].ID)}}
		r.staff.mustDo(http.MethodPost, "/api/v1/notifications/read", ids, http.StatusNoContent)
		r.staff.mustDo(http.MethodPost, "/api/v1/notifications/read", ids, http.StatusNoContent)
		after := decodeBody[noticesBody](t, r.staff.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
		if after.Unread != 0 || !after.Notices[0].Read {
			t.Errorf("notices after reading = %+v", after)
		}
		if other := decodeBody[noticesBody](t, r.nobody.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); other.Unread != 1 {
			t.Errorf("another member's notice was read too: %+v", other)
		}
	})
	t.Run("AC-14/another member's notice is passed over", func(t *testing.T) {
		theirs := decodeBody[noticesBody](t, r.nobody.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
		r.staff.mustDo(http.MethodPost, "/api/v1/notifications/read", map[string][]string{"ids": {theirs.Notices[0].ID}}, http.StatusNoContent)
		if after := decodeBody[noticesBody](t, r.nobody.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); after.Unread != 1 {
			t.Errorf("notices of the member after another read them = %+v", after)
		}
	})
	t.Run("AC-14/more than 50 IDs or a malformed ID is a bad request", func(t *testing.T) {
		n := decodeBody[noticesBody](t, r.nobody.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
		for _, ids := range [][]string{slices.Repeat([]string{n.Notices[0].ID}, 51), {n.Notices[0].ID, "not-a-uuid"}} {
			expectError(t, r.nobody.do(http.MethodPost, "/api/v1/notifications/read", map[string][]string{"ids": ids}),
				http.StatusBadRequest, "bad_request")
		}
		if after := decodeBody[noticesBody](t, r.nobody.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); after.Unread != 1 {
			t.Errorf("notices after a bad request = %+v, want still unread", after)
		}
	})
}

// AC-14: a publish by someone who holds roster.manage nowhere is refused
// before it takes the organisation's lock, so they cannot hold up the
// writes that wait on it.
func TestAC14APublishWithoutRosterManageAnywhereTakesNoLock(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 3)
	draft := r.getRoster(t, r.manager)
	ctx := context.Background()
	holder := testdb.BeginInOrg(t, r.pool, r.org.ID, pgx.ReadCommitted)
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if err := org.LockOrg(ctx, holder); err != nil {
		t.Fatal(err)
	}
	holderPID := testdb.BackendPID(t, holder)
	done := make(chan *http.Response, 1)
	go func() {
		done <- r.staff.do(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision})
	}()
	expectError(t, finishedWithoutWaitingOn(t, r.pool, holderPID, done), http.StatusForbidden, "forbidden")
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if got := r.getRoster(t, r.manager); got.Status != "draft" {
		t.Errorf("roster = %+v, want it still a Draft", got)
	}
}

// AC-14: a Roster Manager of a unit beside Ward 5A cannot publish its
// roster.
func TestAC14ARosterManagerOfAnotherUnitCannotPublish(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 3)
	draft := r.getRoster(t, r.manager)
	var medicine org.Unit
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		medicine, err = org.AddUnit(context.Background(), tx, r.org.RootUnitID, "Medicine")
		return err
	})
	other := r.addPerson(t, "R0002", "Ray", medicine.ID)
	r.assign(t, other.ID, medicine.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
	expectError(t, r.signedIn(t, other).do(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}),
		http.StatusForbidden, "forbidden")
	if got := r.getRoster(t, r.manager); got.Status != "draft" {
		t.Errorf("roster = %+v, want it still a Draft", got)
	}
}

// AC-58: another organisation's roster cannot be published.
func TestAC58AnotherOrganisationsRosterCannotBePublished(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	other.addShift(t, other.ann, other.morning, 2)
	theirs := other.getRoster(t, other.manager)
	expectError(t, r.admin.do(http.MethodPost, "/api/v1/rosters/"+theirs.ID+"/publish", map[string]int{"revision": theirs.Revision}),
		http.StatusNotFound, "not_found")
	expectError(t, r.admin.do(http.MethodPost, "/api/v1/rosters/not-a-uuid/publish", map[string]int{"revision": 1}),
		http.StatusNotFound, "not_found")
	if got := other.getRoster(t, other.manager); got.Status != "draft" {
		t.Errorf("their roster = %+v, want it still a Draft", got)
	}
	if n := decodeBody[noticesBody](t, other.staff.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); len(n.Notices) != 0 {
		t.Errorf("their member's notices = %+v, want none", n)
	}
}

// AC-14: a publish must name the revision its caller saw, and a read must
// name the notices; a body without them is a bad request, and changes
// nothing. An empty list of notices is not missing.
func TestAC14APublishOrReadWithoutItsFieldIsABadRequest(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 3)
	draft := r.getRoster(t, r.manager)
	publish := "/api/v1/rosters/" + draft.ID + "/publish"
	before := r.auditCount(t)
	for _, body := range []map[string]any{{}, {"revision": nil}} {
		expectError(t, r.manager.do(http.MethodPost, publish, body), http.StatusBadRequest, "bad_request")
	}
	if got := r.getRoster(t, r.manager); got.Status != "draft" || got.Revision != draft.Revision {
		t.Errorf("roster after a publish without a revision = %+v, want the Draft as it was", got)
	}
	if after := r.auditCount(t); after != before {
		t.Errorf("audit events %d → %d after a refused publish", before, after)
	}
	r.manager.mustDo(http.MethodPost, publish, map[string]int{"revision": draft.Revision}, http.StatusOK)
	t.Run("AC-14/a read without ids is a bad request", func(t *testing.T) {
		for _, body := range []map[string]any{{}, {"ids": nil}} {
			expectError(t, r.staff.do(http.MethodPost, "/api/v1/notifications/read", body), http.StatusBadRequest, "bad_request")
		}
		if n := decodeBody[noticesBody](t, r.staff.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); n.Unread != 1 {
			t.Errorf("notices after a bad request = %+v, want still unread", n)
		}
	})
	t.Run("AC-14/a read of no notices is fine", func(t *testing.T) {
		r.staff.mustDo(http.MethodPost, "/api/v1/notifications/read", map[string][]string{"ids": {}}, http.StatusNoContent)
	})
}

// AC-57: the time a roster was published, and a notice's time, are in the
// organisation's time zone, as getRoster's publishedAt is.
func TestAC57PublishedAtAndNoticeTimesAreInTheOrganisationsTimeZone(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 3)
	draft := r.getRoster(t, r.manager)
	publish := "/api/v1/rosters/" + draft.ID + "/publish"
	for _, name := range []string{"first", "again"} {
		got := decodeBody[map[string]any](t, r.manager.mustDo(http.MethodPost, publish, map[string]int{"revision": draft.Revision}, http.StatusOK))
		if at, _ := got["publishedAt"].(string); !strings.HasSuffix(at, "+07:00") {
			t.Errorf("%s publish: publishedAt %q, want it in Asia/Bangkok (+07:00)", name, at)
		}
	}
	got := decodeBody[map[string]any](t, r.staff.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
	notices, _ := got["notices"].([]any)
	if len(notices) != 1 {
		t.Fatalf("notices = %+v, want one", got)
	}
	n, _ := notices[0].(map[string]any)
	if at, _ := n["createdAt"].(string); !strings.HasSuffix(at, "+07:00") {
		t.Errorf("notice createdAt %q, want it in Asia/Bangkok (+07:00)", at)
	}
}
