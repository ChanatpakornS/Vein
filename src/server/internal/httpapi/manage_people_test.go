package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: an Org Admin lists people, adds and removes secondary memberships,
// and deactivates and reactivates people; each change is audited.
func TestAC05AnOrgAdminManagesPeople(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	list := decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People
	var staffID string
	var staffIDs []string
	for _, p := range list {
		staffIDs = append(staffIDs, p.StaffID)
		if p.StaffID == "S0001" {
			staffID = p.ID
		}
	}
	if !slices.Equal(staffIDs, []string{"A0001", "P0001", "S0001", "W0001", "X0001"}) {
		t.Fatalf("people = %v", staffIDs)
	}
	path := "/api/v1/people/" + staffID
	t.Run("AC-05/add and remove a secondary membership", func(t *testing.T) {
		p := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPost, path+"/memberships",
			map[string]string{"unitId": s.surgery.ID}, http.StatusOK))
		if !slices.Equal(p.SecondaryUnitIDs, []string{s.surgery.ID}) || p.HomeUnitID != s.ward.ID {
			t.Errorf("after adding Surgery: %+v", p)
		}
		expectError(t, s.admin.do(http.MethodPost, path+"/memberships", map[string]string{"unitId": s.surgery.ID}),
			http.StatusConflict, "already_member")
		expectError(t, s.admin.do(http.MethodDelete, path+"/memberships/"+s.ward.ID, nil), http.StatusConflict, "home_membership")
		p = decodeBody[personListBody](t, s.admin.mustDo(http.MethodDelete, path+"/memberships/"+s.surgery.ID, nil, http.StatusOK))
		if len(p.SecondaryUnitIDs) != 0 {
			t.Errorf("after removing Surgery: %+v", p)
		}
	})
	t.Run("AC-05/deactivate ends their sessions and sign-in; reactivate", func(t *testing.T) {
		p := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPut, path+"/active", map[string]bool{"active": false}, http.StatusOK))
		if p.Active {
			t.Errorf("after deactivating: %+v", p)
		}
		expectError(t, s.staff.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
		expectError(t, s.client(t).do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "S0001", "password": testPassword}),
			http.StatusUnauthorized, "invalid_credentials")
		s.admin.mustDo(http.MethodPut, path+"/active", map[string]bool{"active": true}, http.StatusOK)
		s.client(t).mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "S0001", "password": testPassword}, http.StatusOK)
	})
	t.Run("AC-50/every change is audited", func(t *testing.T) {
		for action, n := range map[string]int{"person.membership_added": 1, "person.membership_removed": 1,
			"person.deactivated": 1, "person.reactivated": 1} {
			if got := s.events(t, action); len(got) != n || got[0].TargetID != staffID || got[0].ActorPersonID != s.adminID {
				t.Errorf("%s = %+v", action, got)
			}
		}
		if d := s.events(t, "person.deactivated"); d[0].Before["active"] != "true" || d[0].After["active"] != "false" {
			t.Errorf("person.deactivated = %+v", d)
		}
	})
	t.Run("AC-05/the last Org Admin cannot be deactivated", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPut, "/api/v1/people/"+s.adminID+"/active", map[string]bool{"active": false}),
			http.StatusConflict, "last_org_admin")
	})
}

// AC-06: people.manage at a unit covers the people at home in its subtree,
// and not a person who holds more than the caller.
func TestAC06PeopleAreManagedWithinScope(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	// wardAdmin holds roles.manage and people.manage at Surgery.
	list := decodeBody[peopleBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People
	ids := map[string]string{}
	for _, p := range list {
		ids[p.StaffID] = p.ID
	}
	if _, ok := ids["A0001"]; ok || len(ids) != 4 {
		t.Errorf("wardAdmin sees %v, want the four at home in Ward 5A and not the admin", ids)
	}
	expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/"+ids["S0001"]+"/memberships",
		map[string]string{"unitId": s.org.RootUnitID}), http.StatusForbidden, "forbidden")
	// The approver holds trade.approve at Surgery, which wardAdmin does not.
	expectError(t, s.wardAdmin.do(http.MethodPut, "/api/v1/people/"+ids["P0001"]+"/active",
		map[string]bool{"active": false}), http.StatusForbidden, "forbidden")
	s.wardAdmin.mustDo(http.MethodPut, "/api/v1/people/"+ids["X0001"]+"/active", map[string]bool{"active": false}, http.StatusOK)

	assignments := decodeBody[assignmentsBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK)).Assignments
	all := decodeBody[assignmentsBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK)).Assignments
	if len(all) != 4 || len(assignments) != 3 {
		t.Errorf("assignments: admin sees %d, wardAdmin %d; want 4 and the 3 below Surgery", len(all), len(assignments))
	}
	for _, a := range assignments {
		if a.UnitID == s.org.RootUnitID || a.PersonName == "" || a.StaffID == "" {
			t.Errorf("wardAdmin sees %+v", a)
		}
	}
}

// AC-58: another organisation's person and unit read as missing.
func TestAC58AnotherOrganisationsPeopleAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	olga := other.addPerson(t, "O0001", "Olga", other.ward.ID)
	mine := s.addPerson(t, "M0001", "Mia", s.ward.ID)
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/people/"+olga.ID+"/active", map[string]bool{"active": false}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/"+olga.ID+"/memberships", map[string]string{"unitId": s.surgery.ID}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/"+mine.ID+"/memberships", map[string]string{"unitId": other.surgery.ID}),
		http.StatusNotFound, "not_found")
	for _, p := range decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People {
		if p.ID == olga.ID {
			t.Errorf("the list shows the other organisation's Olga")
		}
	}
}

// AC-06: reactivating a person needs the same cover as deactivating them,
// measured on the roles they get back, so nobody restores a person who
// holds more than they do.
func TestAC06ReactivatingNeedsCoverOfTheRolesTheyGetBack(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	var approverID string
	for _, p := range decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People {
		if p.StaffID == "P0001" {
			approverID = p.ID
		}
	}
	path := "/api/v1/people/" + approverID + "/active"
	s.admin.mustDo(http.MethodPut, path, map[string]bool{"active": false}, http.StatusOK)
	// The approver holds trade.approve at Surgery, which wardAdmin does not.
	expectError(t, s.wardAdmin.do(http.MethodPut, path, map[string]bool{"active": true}), http.StatusForbidden, "forbidden")
	if got := s.events(t, "person.reactivated"); len(got) != 0 {
		t.Errorf("a refused reactivation was audited: %+v", got)
	}
	p := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPut, path, map[string]bool{"active": true}, http.StatusOK))
	if !p.Active {
		t.Errorf("after the admin reactivates: %+v", p)
	}
}

// AC-50: a change that changes nothing is not audited, and a body without
// active is refused.
func TestAC05SettingTheActiveStateAgainIsNotAudited(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	mia := s.addPerson(t, "M0001", "Mia", s.ward.ID)
	path := "/api/v1/people/" + mia.ID + "/active"
	t.Run("AC-50/reactivating an active person records nothing", func(t *testing.T) {
		p := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPut, path, map[string]bool{"active": true}, http.StatusOK))
		if !p.Active || p.ID != mia.ID || !slices.Equal(p.SecondaryUnitIDs, []string{}) {
			t.Errorf("person = %+v", p)
		}
		if got := s.events(t, "person.reactivated"); len(got) != 0 {
			t.Errorf("person.reactivated = %+v, want none", got)
		}
	})
	t.Run("AC-50/deactivating twice records once, under the home unit", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, path, map[string]bool{"active": false}, http.StatusOK)
		s.admin.mustDo(http.MethodPut, path, map[string]bool{"active": false}, http.StatusOK)
		if got := s.events(t, "person.deactivated"); len(got) != 1 || got[0].ScopeUnitID != s.ward.ID {
			t.Errorf("person.deactivated = %+v, want one under Ward 5A", got)
		}
	})
	t.Run("AC-05/a body without active is refused", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPut, path, map[string]any{}), http.StatusBadRequest, "bad_request")
	})
}

// AC-05: a deactivation request ends the person's sessions even when they
// are already inactive, as when a sign-in raced an earlier deactivation, so
// a later reactivation brings no session back; the no-op is not audited.
func TestAC05DeactivatingAnInactivePersonStillEndsTheirSessions(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	var staffID string
	for _, p := range decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People {
		if p.StaffID == "S0001" {
			staffID = p.ID
		}
	}
	// Deactivated with the staff member's session left behind.
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		_, err := people.SetActive(context.Background(), tx, staffID, false)
		return err
	})
	path := "/api/v1/people/" + staffID + "/active"
	if p := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPut, path, map[string]bool{"active": false}, http.StatusOK)); p.Active {
		t.Errorf("after deactivating: %+v", p)
	}
	if got := s.events(t, "person.deactivated"); len(got) != 0 {
		t.Errorf("person.deactivated = %+v, want none for a no-op", got)
	}
	s.admin.mustDo(http.MethodPut, path, map[string]bool{"active": true}, http.StatusOK)
	expectError(t, s.staff.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
}

// AC-06: reactivating a person who is already active changes nothing, so it
// answers 200 even for a caller who does not cover their roles.
func TestAC06ReactivatingAnActivePersonIsANoOp(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	var approverID string
	for _, p := range decodeBody[peopleBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People {
		if p.StaffID == "P0001" {
			approverID = p.ID
		}
	}
	p := decodeBody[personListBody](t, s.wardAdmin.mustDo(http.MethodPut, "/api/v1/people/"+approverID+"/active",
		map[string]bool{"active": true}, http.StatusOK))
	if !p.Active {
		t.Errorf("person = %+v", p)
	}
	if got := s.events(t, "person.reactivated"); len(got) != 0 {
		t.Errorf("person.reactivated = %+v, want none", got)
	}
}
