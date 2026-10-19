package httpapi_test

// QA acceptance tests for VEIN-033 (AC-05, AC-06, AC-50, AC-58): listing
// people and role assignments, secondary memberships, and deactivating and
// reactivating people, black-box through the exported server over real
// HTTP.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa033Person is a person as GET /api/v1/people answers them.
type qa033Person struct {
	ID               string   `json:"id"`
	StaffID          string   `json:"staffId"`
	Name             string   `json:"name"`
	TrackID          string   `json:"trackId"`
	RankID           string   `json:"rankId"`
	HomeUnitID       string   `json:"homeUnitId"`
	SecondaryUnitIDs []string `json:"secondaryUnitIds"`
	Active           bool     `json:"active"`
}

// qa033Assignment is an assignment as GET /api/v1/role-assignments
// answers it.
type qa033Assignment struct {
	ID       string `json:"id"`
	PersonID string `json:"personId"`
	UnitID   string `json:"unitId"`
	Role     struct {
		Builtin  string `json:"builtin"`
		CustomID string `json:"customId"`
	} `json:"role"`
	StaffID    string `json:"staffId"`
	PersonName string `json:"personName"`
}

// qa033Event is an audit event as these tests read it.
type qa033Event struct {
	Actor, TargetType, TargetID, TargetLabel, Scope string
	Before, After                                   map[string]string
}

// qa033Decode decodes body, failing the test unless resp is status.
func qa033Decode[T any](t *testing.T, resp *http.Response, body string, status int) T {
	t.Helper()
	if resp.StatusCode != status {
		t.Fatalf("response = %d %s, want %d", resp.StatusCode, body, status)
	}
	var v T
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return v
}

// qa033People lists the people token's caller sees.
func (o rbacOrg) qa033People(token string) []qa033Person {
	o.t.Helper()
	resp, body := o.do(http.MethodGet, "/api/v1/people", "", token)
	return qa033Decode[struct{ People []qa033Person }](o.t, resp, body, http.StatusOK).People
}

// qa033Assignments lists the role assignments token's caller sees.
func (o rbacOrg) qa033Assignments(token string) []qa033Assignment {
	o.t.Helper()
	resp, body := o.do(http.MethodGet, "/api/v1/role-assignments", "", token)
	return qa033Decode[struct{ Assignments []qa033Assignment }](o.t, resp, body, http.StatusOK).Assignments
}

// qa033SetActive sends PUT /people/{id}/active.
func (o rbacOrg) qa033SetActive(personID string, active bool, token string) (*http.Response, string) {
	o.t.Helper()
	b := `{"active":false}`
	if active {
		b = `{"active":true}`
	}
	return o.do(http.MethodPut, "/api/v1/people/"+personID+"/active", b, token)
}

// qa033Unit commits a unit under parent.
func (o rbacOrg) qa033Unit(parent, name string) org.Unit {
	o.t.Helper()
	var u org.Unit
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		u, err = org.AddUnit(context.Background(), tx, parent, name)
		return err
	})
	return u
}

// qa033Active reads whether person id is active, from the database.
func (o rbacOrg) qa033Active(id string) bool {
	o.t.Helper()
	var active bool
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT active FROM persons WHERE id = $1", id).Scan(&active)
	})
	return active
}

// qa033Memberships reads person id's memberships, unit to is_home, from the
// database.
func (o rbacOrg) qa033Memberships(id string) map[string]bool {
	o.t.Helper()
	out := map[string]bool{}
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), "SELECT unit_id::text, is_home FROM memberships WHERE person_id = $1", id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u string
			var home bool
			if err := rows.Scan(&u, &home); err != nil {
				return err
			}
			out[u] = home
		}
		return rows.Err()
	})
	return out
}

// qa033Events returns the organisation's audit events with action, oldest
// first.
func (o rbacOrg) qa033Events(action string) []qa033Event {
	o.t.Helper()
	var out []qa033Event
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT coalesce(actor_person_id::text, ''), target_type, coalesce(target_id::text, ''), target_label,
			       coalesce(scope_unit_id::text, ''), coalesce(before, 'null'), coalesce(after, 'null')
			FROM audit_events WHERE action = $1 ORDER BY occurred_at, id`, action)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e qa033Event
			var before, after []byte
			if err := rows.Scan(&e.Actor, &e.TargetType, &e.TargetID, &e.TargetLabel, &e.Scope, &before, &after); err != nil {
				return err
			}
			if err := json.Unmarshal(before, &e.Before); err != nil {
				return err
			}
			if err := json.Unmarshal(after, &e.After); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out
}

// qa033PasswordSignIn signs p in with the password signIn set, and returns
// the response.
func (o rbacOrg) qa033PasswordSignIn(p people.Person) (*http.Response, string) {
	o.t.Helper()
	return o.do(http.MethodPost, "/api/v1/session", `{"staffId":"`+p.StaffID+`","password":"correct horse 1"}`, "")
}

// qa033SessionOK reports whether token is still a live session.
func (o rbacOrg) qa033SessionOK(token string) bool {
	o.t.Helper()
	resp, body := o.do(http.MethodGet, "/api/v1/session", "", token)
	switch resp.StatusCode {
	case http.StatusOK:
		return true
	case http.StatusUnauthorized:
		if !strings.Contains(body, `"no_session"`) {
			o.t.Errorf("GET /session = 401 %s, want no_session", body)
		}
		return false
	}
	o.t.Fatalf("GET /session = %d %s", resp.StatusCode, body)
	return false
}

func qa033IDs(list []qa033Person) []string {
	var ids []string
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	sort.Strings(ids)
	return ids
}

func qa033Sorted(ids ...string) []string {
	ids = slices.Clone(ids)
	sort.Strings(ids)
	return ids
}

func qa033Find(list []qa033Person, id string) (qa033Person, bool) {
	for _, p := range list {
		if p.ID == id {
			return p, true
		}
	}
	return qa033Person{}, false
}

var qa033OrgAdmin = rbac.RoleRef{Builtin: rbac.OrgAdmin}

// AC-05, AC-06: GET /people lists the people at home where the caller holds
// people.manage, by staff ID, with their home, secondary units and active
// state; a secondary membership in scope does not make a person visible.
func TestAC05QAPeopleAreListedWithinTheCallersScope(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	admin, adminTok := a.with("Admin", a.org.RootUnitID, qa033OrgAdmin)
	peopleRole := a.role("People keeper", rbac.ManagePeople)
	sue, sueTok := a.with("Sue", a.surgery.ID, rbac.RoleRef{CustomID: peopleRole})
	max := a.person("Max", a.medicine.ID)
	a.assign(max.ID, a.medicine.ID, rbac.RoleRef{CustomID: peopleRole})
	maxTok := a.signIn(max)
	sam := a.person("Sam", a.ward.ID)
	a.member(sam.ID, a.medicine.ID)
	mo := a.person("Mo", a.medicine.ID)
	a.member(mo.ID, a.ward.ID)
	rita := a.person("Rita", a.surgery.ID)
	if resp, body := a.qa033SetActive(rita.ID, false, adminTok); resp.StatusCode != http.StatusOK {
		t.Fatalf("deactivate Rita = %d %s", resp.StatusCode, body)
	}

	t.Run("AC-05/an Org Admin sees everyone by staff ID with home, secondary units and active state", func(t *testing.T) {
		list := a.qa033People(adminTok)
		if got, want := qa033IDs(list), qa033Sorted(admin.ID, sue.ID, max.ID, sam.ID, mo.ID, rita.ID); !slices.Equal(got, want) {
			t.Fatalf("people = %v, want %v", got, want)
		}
		if !sort.SliceIsSorted(list, func(i, j int) bool { return list[i].StaffID < list[j].StaffID }) {
			t.Errorf("people are not by staff ID: %+v", list)
		}
		s, _ := qa033Find(list, sam.ID)
		if s.StaffID != sam.StaffID || s.Name != "Sam" || s.TrackID != a.track.ID || s.RankID != a.track.Ranks[0].ID ||
			s.HomeUnitID != a.ward.ID || !slices.Equal(s.SecondaryUnitIDs, []string{a.medicine.ID}) || !s.Active {
			t.Errorf("Sam = %+v", s)
		}
		if r, _ := qa033Find(list, rita.ID); r.Active || r.HomeUnitID != a.surgery.ID {
			t.Errorf("Rita, deactivated = %+v, want listed as inactive", r)
		}
		if m, _ := qa033Find(list, mo.ID); m.HomeUnitID != a.medicine.ID || !slices.Equal(m.SecondaryUnitIDs, []string{a.ward.ID}) {
			t.Errorf("Mo = %+v", m)
		}
	})

	t.Run("AC-05/a person without secondary units lists an empty array, not null", func(t *testing.T) {
		_, body := a.do(http.MethodGet, "/api/v1/people", "", adminTok)
		if strings.Contains(body, `"secondaryUnitIds":null`) {
			t.Errorf("body has a null secondaryUnitIds: %s", body)
		}
	})

	t.Run("AC-06/people.manage at Surgery lists only the people at home in its subtree", func(t *testing.T) {
		got := qa033IDs(a.qa033People(sueTok))
		if want := qa033Sorted(admin.ID, sue.ID, sam.ID, rita.ID); !slices.Equal(got, want) {
			t.Errorf("Sue sees %v, want %v (not Mo, at home in Medicine though a member of Ward 5A)", got, want)
		}
	})

	t.Run("AC-06/people.manage at Medicine lists only the people at home there", func(t *testing.T) {
		got := qa033IDs(a.qa033People(maxTok))
		if want := qa033Sorted(max.ID, mo.ID); !slices.Equal(got, want) {
			t.Errorf("Max sees %v, want %v (not Sam, at home in Ward 5A though a member of Medicine)", got, want)
		}
	})

	t.Run("AC-05/a unit with nobody at home lists an empty array", func(t *testing.T) {
		empty := a.qa033Unit(a.org.RootUnitID, "Empty")
		eve := a.person("Eve", a.ward.ID)
		a.assign(eve.ID, empty.ID, rbac.RoleRef{CustomID: peopleRole})
		resp, body := a.do(http.MethodGet, "/api/v1/people", "", a.signIn(eve))
		if resp.StatusCode != http.StatusOK || strings.TrimSpace(body) != `{"people":[]}` {
			t.Errorf("GET /people = %d %s, want 200 {\"people\":[]}", resp.StatusCode, body)
		}
	})

	t.Run("AC-06/a caller without people.manage anywhere is refused", func(t *testing.T) {
		_, rolesTok := a.with("Rolf", a.org.RootUnitID, rbac.RoleRef{CustomID: a.role("Roles only", rbac.ManageRoles, rbac.ViewRoster)})
		resp, body := a.do(http.MethodGet, "/api/v1/people", "", rolesTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		_, staffTok := a.with("Stan", a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		resp, body = a.do(http.MethodGet, "/api/v1/people", "", staffTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
	})

	t.Run("AC-05/no session is refused", func(t *testing.T) {
		resp, body := a.do(http.MethodGet, "/api/v1/people", "", "")
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})
}

// AC-06: GET /role-assignments lists the assignments at units where the
// caller holds roles.manage, with each person's staff ID and name.
func TestAC06QARoleAssignmentsAreListedWithinTheCallersScope(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	admin, adminTok := a.with("Admin", a.org.RootUnitID, qa033OrgAdmin)
	keeperRole := a.role("Role keeper", rbac.ManageRoles, rbac.ViewRoster, rbac.Trade)
	ken, kenTok := a.with("Ken", a.surgery.ID, rbac.RoleRef{CustomID: keeperRole})
	sam := a.person("Sam", a.ward.ID)
	samWard := a.assign(sam.ID, a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	samSurgery := a.assign(sam.ID, a.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
	mo := a.person("Mo", a.medicine.ID)
	moMedicine := a.assign(mo.ID, a.medicine.ID, rbac.RoleRef{Builtin: rbac.Staff})

	t.Run("AC-06/an Org Admin sees every assignment with its person's staff ID and name", func(t *testing.T) {
		list := a.qa033Assignments(adminTok)
		var n int
		testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), "SELECT count(*) FROM role_assignments").Scan(&n)
		})
		if len(list) != n || n != 5 {
			t.Fatalf("admin sees %d assignments, the organisation has %d, want 5", len(list), n)
		}
		names := map[string]struct{ staffID, name string }{admin.ID: {admin.StaffID, "Admin"}, ken.ID: {ken.StaffID, "Ken"},
			sam.ID: {sam.StaffID, "Sam"}, mo.ID: {mo.StaffID, "Mo"}}
		for _, l := range list {
			if w := names[l.PersonID]; l.StaffID != w.staffID || l.PersonName != w.name {
				t.Errorf("assignment %+v, want staff ID %q and name %q", l, w.staffID, w.name)
			}
		}
		for _, l := range list {
			if l.ID == moMedicine.ID && (l.UnitID != a.medicine.ID || l.Role.Builtin != "staff" || l.Role.CustomID != "") {
				t.Errorf("Mo's assignment = %+v", l)
			}
			if l.PersonID == ken.ID && (l.Role.CustomID != keeperRole || l.Role.Builtin != "") {
				t.Errorf("Ken's custom assignment = %+v", l)
			}
		}
	})

	t.Run("AC-06/roles.manage at Surgery lists the assignments in its subtree only", func(t *testing.T) {
		var got []string
		for _, l := range a.qa033Assignments(kenTok) {
			got = append(got, l.ID)
			if l.UnitID == a.org.RootUnitID || l.UnitID == a.medicine.ID {
				t.Errorf("Ken sees %+v, outside Surgery", l)
			}
		}
		sort.Strings(got)
		// Ken's own assignment is at Surgery.
		var kens string
		for _, l := range a.qa033Assignments(adminTok) {
			if l.PersonID == ken.ID {
				kens = l.ID
			}
		}
		if want := qa033Sorted(samWard.ID, samSurgery.ID, kens); !slices.Equal(got, want) {
			t.Errorf("Ken sees %v, want %v", got, want)
		}
	})

	t.Run("AC-06/roles.manage at a unit with no assignments lists an empty array", func(t *testing.T) {
		empty := a.qa033Unit(a.org.RootUnitID, "Empty")
		eve := a.person("Eve", a.ward.ID)
		a.assign(eve.ID, empty.ID, rbac.RoleRef{CustomID: a.role("Empty keeper", rbac.ManageRoles)})
		resp, body := a.do(http.MethodGet, "/api/v1/role-assignments", "", a.signIn(eve))
		// Eve's own assignment is at Empty, so she sees exactly that one.
		list := qa033Decode[struct{ Assignments []qa033Assignment }](t, resp, body, http.StatusOK).Assignments
		if len(list) != 1 || list[0].PersonID != eve.ID || list[0].UnitID != empty.ID {
			t.Errorf("Eve sees %+v, want only her own assignment at Empty", list)
		}
	})

	t.Run("AC-06/a caller without roles.manage anywhere is refused", func(t *testing.T) {
		_, peopleTok := a.with("Pat", a.org.RootUnitID, rbac.RoleRef{CustomID: a.role("People only", rbac.ManagePeople)})
		resp, body := a.do(http.MethodGet, "/api/v1/role-assignments", "", peopleTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = a.do(http.MethodGet, "/api/v1/role-assignments", "", "")
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})
}

// AC-05: an admin adds and removes secondary units; the home membership
// cannot be removed; each change is audited under the person's home unit;
// people.manage is needed at the person's home and at the unit.
func TestAC05QASecondaryMembershipsAreAddedAndRemoved(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	admin, adminTok := a.with("Admin", a.org.RootUnitID, qa033OrgAdmin)
	_, sueTok := a.with("Sue", a.surgery.ID, rbac.RoleRef{CustomID: a.role("People keeper", rbac.ManagePeople)})
	sam := a.person("Sam", a.ward.ID)
	mo := a.person("Mo", a.medicine.ID)
	path := "/api/v1/people/" + sam.ID + "/memberships"
	unit := func(id string) string { return `{"unitId":"` + id + `"}` }

	t.Run("AC-05/an admin adds a secondary unit", func(t *testing.T) {
		resp, body := a.do(http.MethodPost, path, unit(a.medicine.ID), adminTok)
		p := qa033Decode[qa033Person](t, resp, body, http.StatusOK)
		if p.ID != sam.ID || p.HomeUnitID != a.ward.ID || !slices.Equal(p.SecondaryUnitIDs, []string{a.medicine.ID}) || !p.Active {
			t.Errorf("after adding Medicine: %+v", p)
		}
		if m := a.qa033Memberships(sam.ID); len(m) != 2 || !m[a.ward.ID] || m[a.medicine.ID] {
			t.Errorf("memberships = %v, want home Ward 5A and secondary Medicine", m)
		}
		if l, _ := qa033Find(a.qa033People(adminTok), sam.ID); !slices.Equal(l.SecondaryUnitIDs, []string{a.medicine.ID}) {
			t.Errorf("listed Sam = %+v", l)
		}
	})

	t.Run("AC-05/adding a unit they are already in, home or secondary, is refused and not audited", func(t *testing.T) {
		before := a.auditCount()
		for _, u := range []string{a.medicine.ID, a.ward.ID} {
			resp, body := a.do(http.MethodPost, path, unit(u), adminTok)
			qaWant(t, resp, body, http.StatusConflict, "already_member")
		}
		if n := a.auditCount(); n != before {
			t.Errorf("audit events %d → %d after refusals", before, n)
		}
	})

	t.Run("AC-05/the home membership cannot be removed", func(t *testing.T) {
		before := a.auditCount()
		resp, body := a.do(http.MethodDelete, path+"/"+a.ward.ID, "", adminTok)
		qaWant(t, resp, body, http.StatusConflict, "home_membership")
		if m := a.qa033Memberships(sam.ID); !m[a.ward.ID] {
			t.Errorf("memberships after the refusal = %v, want the home kept", m)
		}
		if n := a.auditCount(); n != before {
			t.Errorf("audit events %d → %d after a refusal", before, n)
		}
	})

	t.Run("AC-05/removing a unit they are not in, or a malformed ID, is not found", func(t *testing.T) {
		for _, target := range []string{path + "/" + a.surgery.ID, path + "/nope", "/api/v1/people/nope/memberships/" + a.medicine.ID} {
			resp, body := a.do(http.MethodDelete, target, "", adminTok)
			qaWant(t, resp, body, http.StatusNotFound, "not_found")
		}
		resp, body := a.do(http.MethodPost, path, unit("nope"), adminTok)
		qaWant(t, resp, body, http.StatusNotFound, "not_found")
	})

	t.Run("AC-06/people.manage is needed at the unit and at the person's home", func(t *testing.T) {
		before := a.auditCount()
		// Sue holds people.manage at Surgery: Sam is at home in Ward 5A below
		// it, Medicine is outside it, and Mo is at home in Medicine.
		resp, body := a.do(http.MethodPost, "/api/v1/people/"+sam.ID+"/memberships", unit(a.org.RootUnitID), sueTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = a.do(http.MethodDelete, path+"/"+a.medicine.ID, "", sueTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = a.do(http.MethodPost, "/api/v1/people/"+mo.ID+"/memberships", unit(a.ward.ID), sueTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		if m := a.qa033Memberships(mo.ID); len(m) != 1 {
			t.Errorf("Mo's memberships after a refusal = %v", m)
		}
		if m := a.qa033Memberships(sam.ID); len(m) != 2 || m[a.medicine.ID] {
			t.Errorf("Sam's memberships after refusals = %v", m)
		}
		if n := a.auditCount(); n != before {
			t.Errorf("audit events %d → %d after refusals", before, n)
		}
		resp, body = a.do(http.MethodPost, path, unit(a.surgery.ID), sueTok)
		if p := qa033Decode[qa033Person](t, resp, body, http.StatusOK); !slices.Contains(p.SecondaryUnitIDs, a.surgery.ID) {
			t.Errorf("after Sue adds Surgery: %+v", p)
		}
		resp, body = a.do(http.MethodDelete, path+"/"+a.surgery.ID, "", sueTok)
		qa033Decode[qa033Person](t, resp, body, http.StatusOK)
	})

	t.Run("AC-05/an admin removes a secondary unit", func(t *testing.T) {
		resp, body := a.do(http.MethodDelete, path+"/"+a.medicine.ID, "", adminTok)
		p := qa033Decode[qa033Person](t, resp, body, http.StatusOK)
		if p.HomeUnitID != a.ward.ID || p.SecondaryUnitIDs == nil || len(p.SecondaryUnitIDs) != 0 {
			t.Errorf("after removing Medicine: %+v", p)
		}
		if m := a.qa033Memberships(sam.ID); len(m) != 1 || !m[a.ward.ID] {
			t.Errorf("memberships = %v, want only the home", m)
		}
	})

	t.Run("AC-05/a unit ID in upper case names the same unit", func(t *testing.T) {
		resp, body := a.do(http.MethodPost, path, unit(strings.ToUpper(a.medicine.ID)), adminTok)
		if p := qa033Decode[qa033Person](t, resp, body, http.StatusOK); !slices.Equal(p.SecondaryUnitIDs, []string{a.medicine.ID}) {
			t.Errorf("after adding MEDICINE: %+v", p)
		}
		resp, body = a.do(http.MethodDelete, path+"/"+strings.ToUpper(a.medicine.ID), "", adminTok)
		qa033Decode[qa033Person](t, resp, body, http.StatusOK)
	})

	t.Run("AC-50/each membership change is audited under the home unit", func(t *testing.T) {
		added, removed := a.qa033Events("person.membership_added"), a.qa033Events("person.membership_removed")
		if len(added) != 3 || len(removed) != 3 {
			t.Fatalf("added %d, removed %d events, want 3 and 3", len(added), len(removed))
		}
		first := added[0]
		if first.Actor != admin.ID || first.TargetType != "person" || first.TargetID != sam.ID || first.TargetLabel != "Sam" ||
			first.Scope != a.ward.ID || first.Before != nil || first.After["unitId"] != a.medicine.ID {
			t.Errorf("first membership_added = %+v", first)
		}
		last := removed[2]
		if last.Actor != admin.ID || last.TargetID != sam.ID || last.Scope != a.ward.ID ||
			last.Before["unitId"] != a.medicine.ID || last.After != nil {
			t.Errorf("last membership_removed = %+v, want the lower-case unit ID", last)
		}
		if added[2].After["unitId"] != a.medicine.ID {
			t.Errorf("upper-case add recorded %+v, want the lower-case unit ID", added[2])
		}
	})
}

// AC-05: deactivating a person ends every session of theirs and their
// sign-in, and no one else's; reactivating lets them sign in again but
// brings no old session back; both are audited once, and a request that
// changes nothing records nothing.
func TestAC05QADeactivatingEndsSessionsAndReactivatingRestoresSignIn(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	admin, adminTok := a.with("Admin", a.org.RootUnitID, qa033OrgAdmin)
	sam, samTok1 := a.with("Sam", a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	resp, body := a.qa033PasswordSignIn(sam)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second sign-in = %d %s", resp.StatusCode, body)
	}
	samTok2 := qaToken(t, resp)
	_, bobTok := a.with("Bob", a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})

	t.Run("AC-05/deactivating ends every session of theirs and only theirs", func(t *testing.T) {
		resp, body := a.qa033SetActive(sam.ID, false, adminTok)
		if p := qa033Decode[qa033Person](t, resp, body, http.StatusOK); p.Active || p.ID != sam.ID {
			t.Errorf("after deactivating: %+v", p)
		}
		if a.qa033Active(sam.ID) {
			t.Errorf("Sam is still active in the database")
		}
		for i, tok := range []string{samTok1, samTok2} {
			if a.qa033SessionOK(tok) {
				t.Errorf("Sam's session %d still works", i+1)
			}
			resp, body := a.do(http.MethodGet, "/api/v1/units", "", tok)
			qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		}
		if !a.qa033SessionOK(bobTok) || !a.qa033SessionOK(adminTok) {
			t.Errorf("another person's session ended")
		}
		resp, body = a.qa033PasswordSignIn(sam)
		qaWant(t, resp, body, http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("AC-50/deactivating again changes nothing and records nothing", func(t *testing.T) {
		before := a.auditCount()
		resp, body := a.qa033SetActive(sam.ID, false, adminTok)
		if p := qa033Decode[qa033Person](t, resp, body, http.StatusOK); p.Active {
			t.Errorf("after deactivating again: %+v", p)
		}
		if n := a.auditCount(); n != before {
			t.Errorf("audit events %d → %d after a no-op", before, n)
		}
	})

	t.Run("AC-05/reactivating lets them sign in again, with no old session back", func(t *testing.T) {
		resp, body := a.qa033SetActive(sam.ID, true, adminTok)
		if p := qa033Decode[qa033Person](t, resp, body, http.StatusOK); !p.Active {
			t.Errorf("after reactivating: %+v", p)
		}
		for i, tok := range []string{samTok1, samTok2} {
			if a.qa033SessionOK(tok) {
				t.Errorf("Sam's old session %d came back", i+1)
			}
		}
		resp, body = a.qa033PasswordSignIn(sam)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("sign-in after reactivating = %d %s", resp.StatusCode, body)
		}
		if !a.qa033SessionOK(qaToken(t, resp)) {
			t.Errorf("the new session does not work")
		}
	})

	t.Run("AC-50/reactivating an active person records nothing", func(t *testing.T) {
		before := a.auditCount()
		resp, body := a.qa033SetActive(sam.ID, true, adminTok)
		qa033Decode[qa033Person](t, resp, body, http.StatusOK)
		if n := a.auditCount(); n != before {
			t.Errorf("audit events %d → %d after a no-op", before, n)
		}
	})

	t.Run("AC-50/one deactivation and one reactivation are audited under the home unit", func(t *testing.T) {
		d, r := a.qa033Events("person.deactivated"), a.qa033Events("person.reactivated")
		if len(d) != 1 || len(r) != 1 {
			t.Fatalf("deactivated %d, reactivated %d events, want 1 and 1", len(d), len(r))
		}
		if e := d[0]; e.Actor != admin.ID || e.TargetType != "person" || e.TargetID != sam.ID || e.TargetLabel != "Sam" ||
			e.Scope != a.ward.ID || e.Before["active"] != "true" || e.After["active"] != "false" {
			t.Errorf("person.deactivated = %+v", e)
		}
		if e := r[0]; e.Actor != admin.ID || e.TargetID != sam.ID || e.Scope != a.ward.ID ||
			e.Before["active"] != "false" || e.After["active"] != "true" {
			t.Errorf("person.reactivated = %+v", e)
		}
	})

	t.Run("AC-05/a body without a boolean active is refused", func(t *testing.T) {
		before := a.auditCount()
		for _, b := range []string{`{}`, `{"active":null}`, `{"active":"false"}`} {
			resp, body := a.do(http.MethodPut, "/api/v1/people/"+sam.ID+"/active", b, adminTok)
			qaWant(t, resp, body, http.StatusBadRequest, "bad_request")
		}
		if !a.qa033Active(sam.ID) || a.auditCount() != before {
			t.Errorf("a refused body changed something")
		}
	})

	t.Run("AC-05/a malformed or unknown person is not found", func(t *testing.T) {
		for _, id := range []string{"nope", "00000000-0000-4000-8000-000000000000"} {
			resp, body := a.qa033SetActive(id, false, adminTok)
			qaWant(t, resp, body, http.StatusNotFound, "not_found")
		}
	})
}

// AC-05: the organisation's last active Org Admin at the root cannot be
// deactivated, not even by themselves; an inactive Org Admin, or one below
// the root, does not count as another.
func TestAC05QATheLastOrgAdminCannotBeDeactivated(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	ann, annTok := a.with("Ann", a.org.RootUnitID, qa033OrgAdmin)
	bea := a.person("Bea", a.ward.ID)
	a.assign(bea.ID, a.org.RootUnitID, qa033OrgAdmin)
	cy := a.person("Cy", a.ward.ID)
	a.assign(cy.ID, a.surgery.ID, qa033OrgAdmin)

	refused := func(t *testing.T) {
		t.Helper()
		before := a.auditCount()
		resp, body := a.qa033SetActive(ann.ID, false, annTok)
		qaWant(t, resp, body, http.StatusConflict, "last_org_admin")
		if !a.qa033Active(ann.ID) || !a.qa033SessionOK(annTok) || a.auditCount() != before {
			t.Errorf("a refused deactivation changed something")
		}
	}

	t.Run("AC-05/another active Org Admin at the root may be deactivated", func(t *testing.T) {
		resp, body := a.qa033SetActive(bea.ID, false, annTok)
		qa033Decode[qa033Person](t, resp, body, http.StatusOK)
	})
	t.Run("AC-05/the last active one cannot deactivate themselves; inactive Bea and Cy below the root do not count", refused)
	t.Run("AC-06/an Org Admin below the root does not cover the one at the root", func(t *testing.T) {
		// Cy holds Org Admin at Surgery, above Ann's home Ward 5A, but nothing
		// at the root, where Ann holds Org Admin.
		before := a.auditCount()
		resp, body := a.qa033SetActive(ann.ID, false, a.signIn(cy))
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		if !a.qa033Active(ann.ID) || a.auditCount() != before {
			t.Errorf("a refused deactivation changed something")
		}
	})
	t.Run("AC-05/once another is active again, the former last one may leave", func(t *testing.T) {
		resp, body := a.qa033SetActive(bea.ID, true, annTok)
		qa033Decode[qa033Person](t, resp, body, http.StatusOK)
		resp, body = a.qa033SetActive(ann.ID, false, annTok)
		qa033Decode[qa033Person](t, resp, body, http.StatusOK)
		if a.qa033SessionOK(annTok) {
			t.Errorf("Ann's own session survived her deactivation")
		}
	})
}

// AC-05: two Org Admins deactivating each other at the same moment leave
// the organisation with one.
func TestAC05QAConcurrentDeactivationsKeepAnOrgAdmin(t *testing.T) {
	pool, url := newRBACServer(t)
	for round := 0; round < 4; round++ {
		a := newRBACOrg(t, pool, url)
		x, xTok := a.with("Xavi", a.org.RootUnitID, qa033OrgAdmin)
		y, yTok := a.with("Yara", a.org.RootUnitID, qa033OrgAdmin)
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i, c := range []struct{ target, token string }{{y.ID, xTok}, {x.ID, yTok}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp, _ := a.qa033SetActive(c.target, false, c.token)
				codes[i] = resp.StatusCode
			}()
		}
		wg.Wait()
		ok := 0
		for _, c := range codes {
			if c == http.StatusOK {
				ok++
			} else if c != http.StatusConflict && c != http.StatusUnauthorized {
				t.Errorf("round %d: a deactivation answered %d", round, c)
			}
		}
		if ok != 1 || !a.qa033Active(x.ID) && !a.qa033Active(y.ID) {
			t.Errorf("round %d: codes %v, active %v %v; want exactly one deactivation and one Org Admin left",
				round, codes, a.qa033Active(x.ID), a.qa033Active(y.ID))
		}
	}
}

// AC-06: deactivating and reactivating need people.manage at the person's
// home and, as an invite does, every permission of each of their roles at
// its unit; reactivating is measured on the roles they get back.
func TestAC06QADeactivatingAndReactivatingNeedCover(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	_, adminTok := a.with("Admin", a.org.RootUnitID, qa033OrgAdmin)
	keeper := a.role("Ward keeper", rbac.ManagePeople, rbac.ViewRoster, rbac.Trade)
	_, mgrTok := a.with("Meg", a.surgery.ID, rbac.RoleRef{CustomID: keeper})
	staffer, stafferTok := a.with("Sam", a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	peer, _ := a.with("Pia", a.surgery.ID, rbac.RoleRef{CustomID: keeper})
	approver, approverTok := a.with("Ava", a.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
	elsewhere, elsewhereTok := a.with("Eli", a.medicine.ID, rbac.RoleRef{Builtin: rbac.Staff})
	outsider := a.person("Ola", a.medicine.ID)

	refusedDeactivation := func(t *testing.T, id, token string) {
		t.Helper()
		before := a.auditCount()
		resp, body := a.qa033SetActive(id, false, mgrTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		if !a.qa033Active(id) || a.auditCount() != before {
			t.Errorf("a refused deactivation changed something")
		}
		if token != "" && !a.qa033SessionOK(token) {
			t.Errorf("a refused deactivation ended the session")
		}
	}

	t.Run("AC-06/a person holding more than the caller at their unit cannot be deactivated", func(t *testing.T) {
		refusedDeactivation(t, approver.ID, approverTok)
	})
	t.Run("AC-06/cover is per unit: a role held outside the caller's subtree is not covered", func(t *testing.T) {
		refusedDeactivation(t, elsewhere.ID, elsewhereTok)
	})
	t.Run("AC-06/a person at home outside the caller's subtree cannot be deactivated", func(t *testing.T) {
		refusedDeactivation(t, outsider.ID, "")
	})
	t.Run("AC-06/a covered person is deactivated and reactivated", func(t *testing.T) {
		for _, active := range []bool{false, true} {
			resp, body := a.qa033SetActive(staffer.ID, active, mgrTok)
			if p := qa033Decode[qa033Person](t, resp, body, http.StatusOK); p.Active != active {
				t.Errorf("set active %v = %+v", active, p)
			}
		}
		if a.qa033SessionOK(stafferTok) {
			t.Errorf("Sam's session survived")
		}
	})
	t.Run("AC-06/a peer holding exactly the caller's permissions there is covered", func(t *testing.T) {
		resp, body := a.qa033SetActive(peer.ID, false, mgrTok)
		qa033Decode[qa033Person](t, resp, body, http.StatusOK)
	})
	t.Run("AC-06/a person who would get back more than the caller holds cannot be reactivated", func(t *testing.T) {
		resp, body := a.qa033SetActive(approver.ID, false, adminTok)
		qa033Decode[qa033Person](t, resp, body, http.StatusOK)
		before := a.auditCount()
		resp, body = a.qa033SetActive(approver.ID, true, mgrTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		if a.qa033Active(approver.ID) || a.auditCount() != before || len(a.qa033Events("person.reactivated")) != 1 {
			// The one reactivation is Sam's.
			t.Errorf("a refused reactivation changed something")
		}
		resp, body = a.qa033SetActive(approver.ID, true, adminTok)
		if p := qa033Decode[qa033Person](t, resp, body, http.StatusOK); !p.Active {
			t.Errorf("after the admin reactivates: %+v", p)
		}
	})
	t.Run("AC-06/a caller without people.manage at the home is refused", func(t *testing.T) {
		// Ari holds Approver at Ward 5A, which has no people.manage.
		_, ariTok := a.with("Ari", a.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
		resp, body := a.qa033SetActive(staffer.ID, false, ariTok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
	})
}

// AC-58: another organisation's people, units and assignments read as
// missing to every people route, and are left as they were.
func TestAC58QAPeopleManagementStaysInItsOrganisation(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	b := newRBACOrg(t, pool, url)
	_, adminTok := a.with("Admin", a.org.RootUnitID, qa033OrgAdmin)
	sam := a.person("Sam", a.ward.ID)
	_, bAdminTok := b.with("Bo", b.org.RootUnitID, qa033OrgAdmin)
	olga := b.person("Olga", b.ward.ID)
	b.member(olga.ID, b.medicine.ID)
	olgaStaff := b.assign(olga.ID, b.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	aBefore, bBefore := a.auditCount(), b.auditCount()

	t.Run("AC-58/another organisation's person and units are not found", func(t *testing.T) {
		for _, c := range []struct{ method, path, body string }{
			{http.MethodPut, "/api/v1/people/" + olga.ID + "/active", `{"active":false}`},
			{http.MethodPost, "/api/v1/people/" + olga.ID + "/memberships", `{"unitId":"` + a.medicine.ID + `"}`},
			{http.MethodDelete, "/api/v1/people/" + olga.ID + "/memberships/" + b.medicine.ID, ""},
			{http.MethodPost, "/api/v1/people/" + sam.ID + "/memberships", `{"unitId":"` + b.medicine.ID + `"}`},
			{http.MethodDelete, "/api/v1/people/" + sam.ID + "/memberships/" + b.medicine.ID, ""},
		} {
			resp, body := a.do(c.method, c.path, c.body, adminTok)
			if resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `"not_found"`) {
				t.Errorf("%s %s = %d %s, want 404 not_found", c.method, c.path, resp.StatusCode, body)
			}
		}
	})

	t.Run("AC-58/the lists show none of another organisation's people or assignments", func(t *testing.T) {
		for _, p := range a.qa033People(adminTok) {
			if p.ID == olga.ID {
				t.Errorf("the people list shows Olga")
			}
		}
		for _, l := range a.qa033Assignments(adminTok) {
			if l.PersonID == olga.ID || l.ID == olgaStaff.ID {
				t.Errorf("the assignment list shows Olga's %+v", l)
			}
		}
		for _, p := range b.qa033People(bAdminTok) {
			if p.ID == sam.ID {
				t.Errorf("the other organisation's list shows Sam")
			}
		}
	})

	t.Run("AC-58/a session of one organisation does not reach another's people", func(t *testing.T) {
		resp, body := b.do(http.MethodGet, "/api/v1/people", "", adminTok)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		resp, body = b.qa033SetActive(olga.ID, false, adminTok)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})

	t.Run("AC-58/nothing changed in either organisation", func(t *testing.T) {
		if !b.qa033Active(olga.ID) {
			t.Errorf("Olga was deactivated")
		}
		if m := b.qa033Memberships(olga.ID); len(m) != 2 || !m[b.ward.ID] || m[b.medicine.ID] {
			t.Errorf("Olga's memberships = %v", m)
		}
		if m := a.qa033Memberships(sam.ID); len(m) != 1 {
			t.Errorf("Sam's memberships = %v", m)
		}
		if a.auditCount() != aBefore || b.auditCount() != bBefore {
			t.Errorf("audit events changed: %d → %d, %d → %d", aBefore, a.auditCount(), bBefore, b.auditCount())
		}
	})
}
