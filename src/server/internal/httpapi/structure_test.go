package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-01: an Org Admin adds, renames and moves units at any depth; the root
// is the organisation, and every other unit has exactly one parent.
func TestAC01AnOrgAdminEditsTheUnitTree(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	team := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	sub := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": team.ID, "name": "Sub-team"}, http.StatusCreated))
	if team.ParentID != s.ward.ID || sub.ParentID != team.ID || team.Boundary {
		t.Errorf("added %+v and %+v, want Team 1 under Ward 5A and Sub-team under it, neither a boundary", team, sub)
	}
	t.Run("AC-01/rename", func(t *testing.T) {
		got := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+team.ID,
			map[string]string{"name": "Step-down Team"}, http.StatusOK))
		if got.Name != "Step-down Team" || got.ParentID != s.ward.ID {
			t.Errorf("renamed = %+v", got)
		}
	})
	t.Run("AC-01/move with its subtree", func(t *testing.T) {
		got := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+team.ID,
			map[string]string{"parentId": s.surgery.ID}, http.StatusOK))
		if got.ParentID != s.surgery.ID {
			t.Errorf("moved = %+v, want under Surgery", got)
		}
	})
	t.Run("AC-01/the tree: the root first, every other unit with one parent", func(t *testing.T) {
		units := decodeBody[[]unitBody](t, s.staff.mustDo(http.MethodGet, "/api/v1/units", nil, http.StatusOK))
		if len(units) != 5 || units[0].ID != s.org.RootUnitID || units[0].ParentID != "" || !units[0].Boundary {
			t.Fatalf("units = %+v, want the root first, a boundary with no parent, then 4 more", units)
		}
		parent := map[string]string{}
		for _, u := range units[1:] {
			parent[u.ID] = u.ParentID
		}
		if parent[sub.ID] != team.ID || parent[team.ID] != s.surgery.ID {
			t.Errorf("parents = %v; Sub-team stays under its team, which is under Surgery", parent)
		}
	})
	for _, c := range []struct {
		name, id string
		body     map[string]any
		status   int
		code     string
	}{
		{"AC-01/the root cannot move", s.org.RootUnitID, map[string]any{"parentId": s.ward.ID}, http.StatusConflict, "move_root"},
		{"AC-01/no unit moves under its own subtree", s.surgery.ID, map[string]any{"parentId": s.ward.ID}, http.StatusConflict, "move_cycle"},
		{"AC-01/siblings have different names", team.ID, map[string]any{"name": "Ward 5A"}, http.StatusConflict, "unit_name_taken"},
		{"AC-01/a name needs a visible character", team.ID, map[string]any{"name": " "}, http.StatusUnprocessableEntity, "name_required"},
		{"AC-01/a change names something to change", team.ID, map[string]any{}, http.StatusBadRequest, "bad_request"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := s.auditCount(t)
			expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+c.id, c.body), c.status, c.code)
			if n := s.auditCount(t); n != before {
				t.Errorf("a refused change wrote %d audit events", n-before)
			}
		})
	}
}

// AC-02: an Org Admin marks and unmarks trading boundaries; the root always
// is one.
func TestAC02AnOrgAdminMarksTradingBoundaries(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	got := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+s.surgery.ID,
		map[string]bool{"boundary": true}, http.StatusOK))
	if !got.Boundary {
		t.Errorf("Surgery = %+v, want a boundary", got)
	}
	got = decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+s.surgery.ID,
		map[string]bool{"boundary": false}, http.StatusOK))
	if got.Boundary {
		t.Errorf("Surgery = %+v, want no boundary", got)
	}
	expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+s.org.RootUnitID, map[string]bool{"boundary": false}),
		http.StatusConflict, "root_boundary")
}

// AC-03: an Org Admin defines a track with ordered ranks; any member reads
// the tracks.
func TestAC03AnOrgAdminDefinesATrackWithOrderedRanks(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	med := decodeBody[trackBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/tracks",
		map[string]any{"name": "Medicine", "ranks": []string{"Intern", "Resident", "Consultant"}}, http.StatusCreated))
	var levels []int
	for _, r := range med.Ranks {
		levels = append(levels, r.Level)
	}
	if med.Name != "Medicine" || !slices.Equal(levels, []int{1, 2, 3}) || med.Ranks[2].Name != "Consultant" {
		t.Errorf("track = %+v, want Medicine with Intern, Resident, Consultant at levels 1 to 3", med)
	}
	tracks := decodeBody[[]trackBody](t, s.staff.mustDo(http.MethodGet, "/api/v1/tracks", nil, http.StatusOK))
	if len(tracks) != 2 || tracks[0].Name != "Medicine" || tracks[1].Name != "Nursing" {
		t.Errorf("tracks = %+v, want Medicine and Nursing", tracks)
	}
	for _, c := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"AC-03/a track needs a rank", map[string]any{"name": "Pharmacy", "ranks": []string{}}, http.StatusUnprocessableEntity, "no_ranks"},
		{"AC-03/track names differ", map[string]any{"name": "Nursing", "ranks": []string{"RN"}}, http.StatusConflict, "track_name_taken"},
		{"AC-03/rank names differ within a track", map[string]any{"name": "Pharmacy", "ranks": []string{"PH", "PH"}}, http.StatusUnprocessableEntity, "rank_name_repeated"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, s.admin.do(http.MethodPost, "/api/v1/tracks", c.body), c.status, c.code)
		})
	}
}

// AC-06: org.manage held at a unit lets its holder edit that unit's subtree
// and nothing above it.
func TestAC06OrgManageAppliesToItsSubtree(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	ed := s.addPerson(t, "E0001", "Editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Unit editor", rbac.ManageOrg)})
	c := s.signedIn(t, ed)
	team := decodeBody[unitBody](t, c.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	expectError(t, c.do(http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.org.RootUnitID, "name": "Pharmacy"}),
		http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPatch, "/api/v1/units/"+team.ID, map[string]string{"parentId": s.org.RootUnitID}),
		http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Pharmacy", "ranks": []string{"PH"}}),
		http.StatusForbidden, "forbidden")
}

// AC-50: every unit and track change writes an audit event with the values
// before and after.
func TestAC50UnitAndTrackChangesAreAudited(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	team := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+team.ID, map[string]any{"name": "Team One", "boundary": true}, http.StatusOK)
	s.admin.mustDo(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Medicine", "ranks": []string{"Intern"}}, http.StatusCreated)

	created := s.events(t, "unit.created")
	updated := s.events(t, "unit.updated")
	tracks := s.events(t, "track.created")
	if len(created) != 1 || created[0].ActorPersonID != s.adminID || created[0].TargetID != team.ID ||
		created[0].After["name"] != "Team 1" || created[0].After["parentId"] != s.ward.ID {
		t.Errorf("unit.created = %+v", created)
	}
	if len(updated) != 1 || updated[0].Before["name"] != "Team 1" || updated[0].After["name"] != "Team One" ||
		updated[0].Before["boundary"] != "false" || updated[0].After["boundary"] != "true" {
		t.Errorf("unit.updated = %+v", updated)
	}
	if len(tracks) != 1 || tracks[0].After["ranks"] != `["Intern"]` || tracks[0].ScopeUnitID != s.org.RootUnitID {
		t.Errorf("track.created = %+v", tracks)
	}
}

// AC-58: another organisation's unit reads as missing.
func TestAC58AnotherOrganisationsUnitIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/units", map[string]string{"parentId": other.ward.ID, "name": "X"}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+other.ward.ID, map[string]string{"name": "X"}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]string{"parentId": other.surgery.ID}),
		http.StatusNotFound, "not_found")
}
