package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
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

// AC-06: a structure write is authorised against the tree as it stands once
// the write holds the organisation's lock, so a move another admin commits
// meanwhile cannot carry the write out of the caller's scope.
func TestAC06AStructureWriteIsAuthorisedAgainstTheTreeItWaitedFor(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	medicine := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.org.RootUnitID, "name": "Medicine"}, http.StatusCreated))
	ward5b := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.surgery.ID, "name": "Ward 5B"}, http.StatusCreated))
	team := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	ed := s.addPerson(t, "E0001", "Surgery editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Unit editor", rbac.ManageOrg)})
	editor := s.signedIn(t, ed)

	for _, c := range []struct {
		name         string
		moved        string // the unit another admin moves under Medicine
		method, path string
		body         any
		movedBackTo  string // where the moved unit returns to afterwards
	}{
		{"AC-06/the unit leaves the scope", s.ward.ID, http.MethodPatch, "/api/v1/units/" + s.ward.ID,
			map[string]string{"name": "Ward 5A East"}, s.surgery.ID},
		{"AC-06/the new parent leaves the scope", ward5b.ID, http.MethodPatch, "/api/v1/units/" + team.ID,
			map[string]string{"parentId": ward5b.ID}, s.surgery.ID},
		{"AC-06/the parent of a new unit leaves the scope", s.ward.ID, http.MethodPost, "/api/v1/units",
			map[string]string{"parentId": s.ward.ID, "name": "Team 2"}, s.surgery.ID},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			holder := testdb.BeginInOrg(t, s.pool, s.org.ID, pgx.ReadCommitted)
			t.Cleanup(func() {
				// Ends holder if the test stopped before it committed, then
				// puts the moved unit back for the next case.
				_ = holder.Rollback(ctx)
				testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
					return org.MoveUnit(ctx, tx, c.moved, c.movedBackTo)
				})
			})
			if err := org.MoveUnit(ctx, holder, c.moved, medicine.ID); err != nil {
				t.Fatal(err)
			}
			holderPID := testdb.BackendPID(t, holder)
			before := s.auditCount(t)

			done := make(chan *http.Response, 1)
			go func() { done <- editor.do(c.method, c.path, c.body) }()
			waitUntilAnyBlockedBy(t, s.pool, holderPID, done)
			if err := holder.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			expectError(t, <-done, http.StatusForbidden, "forbidden")
			if n := s.auditCount(t); n != before {
				t.Errorf("a refused write recorded %d audit events", n-before)
			}
		})
	}
	units := decodeBody[[]unitBody](t, s.staff.mustDo(http.MethodGet, "/api/v1/units", nil, http.StatusOK))
	for _, u := range units {
		if u.ID == s.ward.ID && u.Name != "Ward 5A" || u.ID == team.ID && u.ParentID != s.ward.ID || u.Name == "Team 2" {
			t.Errorf("unit %+v changed though every write was refused", u)
		}
	}
}

// waitUntilAnyBlockedBy returns once some backend waits for a lock that
// backend holder holds. It fails the test if done delivers first, or after
// 30 seconds.
func waitUntilAnyBlockedBy(t *testing.T, pool *db.AppPool, holder int32, done <-chan *http.Response) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case resp := <-done:
			t.Fatalf("the request finished (%d %s) without waiting for the lock", resp.StatusCode, readBody(t, resp))
		default:
		}
		var waiting bool
		err := pool.QueryRow(context.Background(),
			"SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1::int4 = ANY (pg_blocking_pids(pid)))", holder).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the request did not wait for the lock within 30 seconds")
}

// AC-01: a rename and a move sent together are one change: the new name
// need only be free under the new parent.
func TestAC01ARenameAndMoveNeedTheNameFreeOnlyUnderTheNewParent(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	x := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "X"}, http.StatusCreated))
	s.admin.mustDo(http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.ward.ID, "name": "Y"}, http.StatusCreated)
	got := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+x.ID,
		map[string]string{"name": "Y", "parentId": s.surgery.ID}, http.StatusOK))
	if got.Name != "Y" || got.ParentID != s.surgery.ID {
		t.Errorf("unit = %+v, want Y under Surgery", got)
	}
}

// AC-06: a move takes a unit out of its old parent too, so it needs
// org.manage there as well as at the unit and the new parent.
func TestAC06AMoveNeedsOrgManageAtTheOldParent(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	medicine := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.org.RootUnitID, "name": "Medicine"}, http.StatusCreated))
	ed := s.addPerson(t, "E0001", "Ward and Medicine editor", s.ward.ID)
	role := customRoleID(t, s, "Unit editor", rbac.ManageOrg)
	s.assign(t, ed.ID, s.ward.ID, rbac.RoleRef{CustomID: role})
	s.assign(t, ed.ID, medicine.ID, rbac.RoleRef{CustomID: role})
	editor := s.signedIn(t, ed)
	before := s.auditCount(t)
	expectError(t, editor.do(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]string{"parentId": medicine.ID}),
		http.StatusForbidden, "forbidden")
	if n := s.auditCount(t); n != before {
		t.Errorf("a refused move recorded %d audit events", n-before)
	}
	t.Run("AC-06/a change that keeps the parent needs no more", func(t *testing.T) {
		editor.mustDo(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]string{"name": "Ward 5A East"}, http.StatusOK)
	})
}

// AC-01: a change that changes nothing answers with the unit and records no
// audit event.
func TestAC01AChangeThatChangesNothingRecordsNoEvent(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	before := s.auditCount(t)
	got := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+s.ward.ID,
		map[string]any{"name": "Ward 5A", "parentId": s.surgery.ID, "boundary": false}, http.StatusOK))
	if got != unitOf(s.ward) {
		t.Errorf("unit = %+v, want %+v", got, unitOf(s.ward))
	}
	if n := s.auditCount(t); n != before {
		t.Errorf("a change of nothing recorded %d audit events", n-before)
	}
}

// AC-01: a field sent as null or a parentId sent empty is a bad request,
// answered before the unit is looked up.
func TestAC01AChangeRefusesNullAndEmptyParentWith400(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	unknown := "00000000-0000-4000-8000-000000000000"
	for _, c := range []struct {
		name string
		id   string
		body map[string]any
	}{
		{"AC-01/a null name", s.ward.ID, map[string]any{"name": nil}},
		{"AC-01/a null parentId", s.ward.ID, map[string]any{"parentId": nil}},
		{"AC-01/a null boundary", s.ward.ID, map[string]any{"boundary": nil}},
		{"AC-01/a null beside a change", s.ward.ID, map[string]any{"name": "Ward 5A East", "boundary": nil}},
		{"AC-01/an empty parentId", s.ward.ID, map[string]any{"parentId": ""}},
		{"AC-01/an empty parentId on an unknown unit", unknown, map[string]any{"parentId": ""}},
		{"AC-01/a null on an unknown unit", unknown, map[string]any{"name": nil}},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := s.auditCount(t)
			expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+c.id, c.body), http.StatusBadRequest, "bad_request")
			if n := s.auditCount(t); n != before {
				t.Errorf("a refused change recorded %d audit events", n-before)
			}
		})
	}
	t.Run("AC-01/a new unit's empty parentId", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/units", map[string]string{"parentId": "", "name": "X"}),
			http.StatusBadRequest, "bad_request")
	})
}
