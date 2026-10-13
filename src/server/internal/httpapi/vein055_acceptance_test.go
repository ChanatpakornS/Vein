package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa055Get returns shift id as c sees it, failing unless it answers 200.
func qa055Get(t *testing.T, c *client, id string) veinDetailBody {
	t.Helper()
	return decodeBody[veinDetailBody](t, c.mustDo(http.MethodGet, "/api/v1/shifts/"+id, nil, http.StatusOK))
}

// qa055NotFound fails unless c gets 404 not_found for shift path id.
func qa055NotFound(t *testing.T, c *client, id string) {
	t.Helper()
	expectError(t, c.do(http.MethodGet, "/api/v1/shifts/"+id, nil), http.StatusNotFound, "not_found")
}

// qa055Actions returns the actions of a history, in order.
func qa055Actions(h []historyBody) []string {
	a := []string{}
	for _, e := range h {
		a = append(a, e.Action)
	}
	return a
}

// AC-58 and AC-21: who may open a shift. Plan 5 D1 and D6: a Draft's shift
// opens only to its roster's managers; a published one to its holder, its
// unit's members and whoever holds roster.view or roster.manage at its
// unit; anyone else, another organisation's caller, and a malformed ID get
// 404 not_found.
func TestAC58WhoMayOpenAShift(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	held := r.addShift(t, r.ann, r.morning, 2)
	vacant := r.addShift(t, r.cat, r.morning, 3)
	testdb.InOrg(t, pool, r.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "UPDATE shifts SET holder_id = NULL, rostered_holder_id = NULL WHERE id = $1", vacant.ID)
		return err
	})
	// Vic holds Approver (roster.view) at Surgery, above Ward 5A, but is a
	// member of neither; Nina is a member of the root alone, with no role.
	vic := r.addPerson(t, "V0001", "Vic", r.org.RootUnitID)
	r.assign(t, vic.ID, r.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
	nina := r.addPerson(t, "Q0001", "Nina", r.org.RootUnitID)
	ann, viewer, stranger, dee := r.signedIn(t, r.ann), r.signedIn(t, vic), r.signedIn(t, nina), r.signedIn(t, r.dee)
	viewOnly := map[string]*client{"Staff at Ward 5A": r.staff, "Approver at Surgery": r.approver,
		"custom roster.view at Surgery": r.wardAdmin, "Approver above, not a member": viewer}

	t.Run("AC-58/a Draft's shift: view-only rights give 404", func(t *testing.T) {
		for name, c := range viewOnly {
			for kind, id := range map[string]string{"held": held.ID, "vacancy": vacant.ID} {
				t.Run(name+", "+kind, func(t *testing.T) { qa055NotFound(t, c, id) })
			}
		}
	})
	t.Run("AC-58/a Draft's shift: its holder, not a manager, gets 404", func(t *testing.T) {
		qa055NotFound(t, ann, held.ID)
	})
	t.Run("AC-58/a Draft's shift: a member of its unit without a role gets 404", func(t *testing.T) {
		qa055NotFound(t, r.nobody, held.ID)
	})
	t.Run("AC-58/a Draft's shift opens to its Roster Manager and the Org Admin", func(t *testing.T) {
		if got := qa055Get(t, r.manager, held.ID); got.RosterStatus != "draft" || got.ID != held.ID {
			t.Errorf("manager = %+v", got)
		}
		qa055Get(t, r.admin, held.ID)
	})
	r.publish(t)

	t.Run("AC-58/a published shift: view-only rights give 200", func(t *testing.T) {
		for name, c := range viewOnly {
			t.Run(name, func(t *testing.T) {
				if got := qa055Get(t, c, held.ID); got.RosterStatus != "published" || got.Holder == nil || got.Holder.Name != "Ann" {
					t.Errorf("%s sees %+v", name, got)
				}
			})
		}
	})
	t.Run("AC-58/a published shift: its holder and a member of its unit without a role", func(t *testing.T) {
		qa055Get(t, ann, held.ID)
		qa055Get(t, r.nobody, held.ID)
	})
	t.Run("AC-58/a published shift: a non-member without rights gets 404", func(t *testing.T) {
		qa055NotFound(t, stranger, held.ID)
		qa055NotFound(t, stranger, vacant.ID)
		qa055NotFound(t, dee, held.ID)
	})
	t.Run("AC-21/a vacancy: no holder, status vacancy, to whoever may see its unit's roster", func(t *testing.T) {
		raw := r.nobody.mustDo(http.MethodGet, "/api/v1/shifts/"+vacant.ID, nil, http.StatusOK)
		got := decodeBody[veinDetailBody](t, raw)
		if got.Status != veinVacancy || got.Holder != nil || strings.Contains(string(raw), `"holder":`) {
			t.Errorf("vacancy = %s", raw)
		}
		if got := qa055Get(t, viewer, vacant.ID); got.Status != veinVacancy {
			t.Errorf("viewer sees %+v", got)
		}
		if acts := qa055Actions(got.History); !slices.Equal(acts, []string{"shift.created", "roster.published"}) {
			t.Errorf("vacancy history = %v", acts)
		}
	})
	t.Run("AC-58/a malformed ID is 404 not_found", func(t *testing.T) {
		for _, id := range []string{"nothing", "123", held.ID + "0", strings.TrimSuffix(held.ID, held.ID[len(held.ID)-1:]),
			"00000000-0000-0000-0000-000000000000", "%27%20OR%201%3D1"} {
			qa055NotFound(t, r.admin, id)
		}
	})
	t.Run("AC-58/another organisation's shift ID is 404, both ways", func(t *testing.T) {
		b := setUpRostered(t, newOrgFixture(t, pool, nil))
		theirs := b.addShift(t, b.ann, b.morning, 2)
		b.publish(t)
		for _, c := range []*client{r.admin, r.manager, ann} {
			qa055NotFound(t, c, theirs.ID)
		}
		for _, c := range []*client{b.admin, b.manager, b.signedIn(t, b.ann)} {
			qa055NotFound(t, c, held.ID)
		}
		// B's own still opens to B's admin: the 404 is the organisation's.
		qa055Get(t, b.admin, theirs.ID)
	})
}

// AC-21 (decision D5): a shift's history is its own events and its
// roster's publishing; another shift's events, the roster's creation and
// its import, and another roster's publishing are not in it. A change of
// holder names both holders.
func TestAC21AShiftsHistoryIsItsOwn(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	file := rosterFile(t, r.month.Days(),
		rosterLine{"N0001", map[int]string{2: "ช"}},
		rosterLine{"N0002", map[int]string{3: "ช", 5: "ช"}},
	)
	applied := r.importRoster(t, r.manager, file, true, 0)
	var annID string
	for _, s := range r.getRoster(t, r.manager).Shifts {
		if strings.EqualFold(s.HolderID, r.ann.ID) {
			annID = s.ID
		}
	}
	if annID == "" || !applied.Applied {
		t.Fatalf("import = %+v", applied)
	}
	// The import again, unchanged, keeps Ann's shift and records another
	// roster.imported.
	r.importRoster(t, r.manager, file, true, r.getRoster(t, r.manager).Revision)
	// Ann's shift goes to Cat and back: the history names both.
	for _, p := range []string{r.cat.ID, r.ann.ID} {
		r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+annID,
			map[string]string{"date": r.month.Date(2), "shiftTypeId": r.morning.ID, "holderId": p}, http.StatusOK)
	}
	r.publish(t)
	// Next month's roster of the same ward is published too.
	next := "/api/v1/units/" + r.ward.ID + "/rosters/" + r.month.Next().String()
	r.manager.mustDo(http.MethodPost, next+"/shifts",
		map[string]string{"date": r.month.Next().Date(2), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID}, http.StatusCreated)
	nb := decodeBody[rosterBody](t, r.manager.mustDo(http.MethodGet, next, nil, http.StatusOK))
	r.manager.mustDo(http.MethodPost, "/api/v1/rosters/"+nb.ID+"/publish", map[string]int{"revision": nb.Revision}, http.StatusOK)

	got := qa055Get(t, r.signedIn(t, r.ann), annID).History
	t.Run("AC-21/only the shift's own events and its roster's one publishing", func(t *testing.T) {
		want := []string{"shift.created", "shift.updated", "shift.updated", "roster.published"}
		if acts := qa055Actions(got); !slices.Equal(acts, want) {
			t.Errorf("history = %v, want %v", acts, want)
		}
	})
	t.Run("AC-21/a change of holder names both holders", func(t *testing.T) {
		if len(got) < 3 {
			t.Fatalf("history = %+v", got)
		}
		if c := got[1].Changes; len(c) != 1 || c[0] != (changeBody{Field: "holder", From: "Ann", To: "Cat"}) {
			t.Errorf("to Cat = %+v", c)
		}
		if c := got[2].Changes; len(c) != 1 || c[0] != (changeBody{Field: "holder", From: "Cat", To: "Ann"}) {
			t.Errorf("back to Ann = %+v", c)
		}
	})
	t.Run("AC-21/oldest first", func(t *testing.T) {
		for i := 1; i < len(got); i++ {
			if got[i].At.Before(got[i-1].At) {
				t.Errorf("event %d at %v before event %d at %v", i, got[i].At, i-1, got[i-1].At)
			}
		}
	})
}

// AC-21 (decision D9): a shift's times and its history's times are given
// in the organisation's zone, whatever it is, and the body names it.
func TestAC21AShiftsTimesAreInTheOrganisationsZone(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	if _, err := testdb.Admin(t).Exec(context.Background(), "UPDATE orgs SET time_zone = 'Asia/Tokyo' WHERE id = $1", f.org.ID); err != nil {
		t.Fatal(err)
	}
	r := setUpRostered(t, f)
	morning := r.addShift(t, r.ann, r.morning, 2)
	night := r.addShift(t, r.ann, r.night, 3)
	r.publish(t)
	ann := r.signedIn(t, r.ann)

	t.Run("AC-21/a morning starts and ends at its wall times in Tokyo", func(t *testing.T) {
		got := qa055Get(t, ann, morning.ID)
		if got.TimeZone != "Asia/Tokyo" || got.StartsAt.Format(time.RFC3339) != r.month.Date(2)+"T08:00:00+09:00" ||
			got.EndsAt.Format(time.RFC3339) != r.month.Date(2)+"T16:00:00+09:00" {
			t.Errorf("detail = %s, %s to %s", got.TimeZone, got.StartsAt.Format(time.RFC3339), got.EndsAt.Format(time.RFC3339))
		}
		for _, h := range got.History {
			if h.At.Format("-07:00") != "+09:00" {
				t.Errorf("event %s at %s, want Tokyo's offset", h.Action, h.At.Format(time.RFC3339))
			}
		}
	})
	t.Run("AC-21/a night ends the next morning, on its start date", func(t *testing.T) {
		got := qa055Get(t, ann, night.ID)
		if got.Date != r.month.Date(3) || got.StartsAt.Format(time.RFC3339) != r.month.Date(3)+"T20:00:00+09:00" ||
			got.EndsAt.Format(time.RFC3339) != r.month.Date(4)+"T08:00:00+09:00" {
			t.Errorf("night = %s %s to %s", got.Date, got.StartsAt.Format(time.RFC3339), got.EndsAt.Format(time.RFC3339))
		}
	})
}
