package httpapi

// QA acceptance tests for VEIN-029 (edit units and tracks over the API):
// the API parts of AC-01, AC-02, AC-03 and AC-06, plus the audit and
// isolation rules every write follows. Every request here goes over a real
// TCP connection to an httptest.Server, not into the handler directly.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// wire sends requests over the network to a running server, as one browser:
// the host and session cookie of the client it was made from.
type wire struct {
	t       *testing.T
	base    string
	host    string
	cookies []*http.Cookie
}

// overWire starts a real HTTP server for f, closed when the test ends, and
// returns a wire with c's host and cookies; a nil c sends no cookies.
func overWire(t *testing.T, f orgFixture, c *client) *wire {
	t.Helper()
	srv := httptest.NewServer(f.srv)
	t.Cleanup(srv.Close)
	w := &wire{t: t, base: srv.URL, host: f.host}
	if c != nil {
		for _, ck := range c.cookies {
			w.cookies = append(w.cookies, &http.Cookie{Name: ck.Name, Value: ck.Value})
		}
	}
	return w
}

// do sends the request, with body as JSON unless it is nil, and returns the
// status and body.
func (w *wire) do(method, path string, body any) (int, []byte) {
	w.t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			w.t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, w.base+path, r)
	if err != nil {
		w.t.Fatal(err)
	}
	req.Host = w.host
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, ck := range w.cookies {
		req.AddCookie(ck)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		w.t.Fatal(err)
	}
	return resp.StatusCode, b
}

// must sends the request and fails the test unless it gets status.
func (w *wire) must(method, path string, body any, status int) []byte {
	w.t.Helper()
	got, b := w.do(method, path, body)
	if got != status {
		w.t.Fatalf("%s %s = %d %s, want %d", method, path, got, b, status)
	}
	return b
}

// refused sends the request and fails the test unless it is refused with
// status and code.
func (w *wire) refused(method, path string, body any, status int, code string) {
	w.t.Helper()
	got, b := w.do(method, path, body)
	var e errorBody
	if err := json.Unmarshal(b, &e); err != nil || got != status || e.Error.Code != code {
		w.t.Fatalf("%s %s %v = %d %s, want %d %q", method, path, body, got, b, status, code)
	}
}

// units reads the unit tree over w.
func (w *wire) units() []unitBody {
	w.t.Helper()
	return decodeBody[[]unitBody](w.t, w.must(http.MethodGet, "/api/v1/units", nil, http.StatusOK))
}

// tracks reads the tracks over w.
func (w *wire) tracks() []trackBody {
	w.t.Helper()
	return decodeBody[[]trackBody](w.t, w.must(http.MethodGet, "/api/v1/tracks", nil, http.StatusOK))
}

// unitIn returns the unit with id from units, failing the test without one.
func unitIn(t *testing.T, units []unitBody, id string) unitBody {
	t.Helper()
	for _, u := range units {
		if u.ID == id {
			return u
		}
	}
	t.Fatalf("unit %s not in %+v", id, units)
	return unitBody{}
}

// unchanged runs refuse, then fails the test if the organisation's audit
// log, unit tree or tracks changed.
func unchanged(t *testing.T, s staffed, read *wire, refuse func()) {
	t.Helper()
	events, units, tracks := s.auditCount(t), read.units(), read.tracks()
	refuse()
	if n := s.auditCount(t); n != events {
		t.Errorf("a refused write recorded %d audit events", n-events)
	}
	if got := read.units(); !slices.Equal(got, units) {
		t.Errorf("a refused write changed the tree:\n  before %+v\n  after  %+v", units, got)
	}
	if got := read.tracks(); fmt.Sprint(got) != fmt.Sprint(tracks) {
		t.Errorf("a refused write changed the tracks:\n  before %+v\n  after  %+v", tracks, got)
	}
}

// checkTreeShape fails the test unless units is one tree: the root first
// and alone without a parent, and every other unit after its parent.
func checkTreeShape(t *testing.T, units []unitBody, rootID string) {
	t.Helper()
	if len(units) == 0 || units[0].ID != rootID || units[0].ParentID != "" {
		t.Fatalf("units = %+v, want the root %s first, without a parent", units, rootID)
	}
	seen := map[string]bool{rootID: true}
	for _, u := range units[1:] {
		if u.ParentID == "" {
			t.Errorf("unit %+v has no parent but is not the root", u)
		} else if !seen[u.ParentID] {
			t.Errorf("unit %+v is listed before its parent", u)
		}
		if seen[u.ID] {
			t.Errorf("unit %s is listed twice", u.ID)
		}
		seen[u.ID] = true
	}
}

// AC-01: units are added at any depth, renamed and moved with their subtree
// over the API; the root stays the only unit without a parent, no move makes
// a cycle, and a refused change changes nothing.
func TestAC01UnitTreeOverHTTP(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)
	staff := overWire(t, s.orgFixture, s.staff)

	var chain []unitBody // Level 3 under Ward 5A, Level 4 under it, ... Level 7
	parent := s.ward.ID
	for level := 3; level <= 7; level++ {
		u := decodeBody[unitBody](t, admin.must(http.MethodPost, "/api/v1/units",
			map[string]string{"parentId": parent, "name": fmt.Sprintf("Level %d", level)}, http.StatusCreated))
		if u.ParentID != parent || u.Name != fmt.Sprintf("Level %d", level) || u.Boundary || u.ID == "" {
			t.Fatalf("added %+v, want Level %d under %s, not a boundary", u, level, parent)
		}
		chain = append(chain, u)
		parent = u.ID
	}

	t.Run("AC-01/any depth: one root, every other unit with one parent", func(t *testing.T) {
		units := staff.units()
		checkTreeShape(t, units, s.org.RootUnitID)
		if len(units) != 3+len(chain) {
			t.Errorf("tree has %d units, want %d", len(units), 3+len(chain))
		}
		if got := unitIn(t, units, chain[4].ID); got.ParentID != chain[3].ID {
			t.Errorf("Level 7 = %+v, want under Level 6", got)
		}
	})

	t.Run("AC-01/rename keeps the unit in place", func(t *testing.T) {
		got := decodeBody[unitBody](t, admin.must(http.MethodPatch, "/api/v1/units/"+chain[1].ID,
			map[string]string{"name": "  Step-down  "}, http.StatusOK))
		if got.Name != "Step-down" || got.ParentID != chain[0].ID || got.ID != chain[1].ID {
			t.Errorf("renamed = %+v, want Step-down (cleaned) still under Level 3", got)
		}
		if u := unitIn(t, staff.units(), chain[1].ID); u.Name != "Step-down" {
			t.Errorf("the tree shows %+v after the rename", u)
		}
	})

	t.Run("AC-01/a move carries the whole subtree", func(t *testing.T) {
		got := decodeBody[unitBody](t, admin.must(http.MethodPatch, "/api/v1/units/"+chain[0].ID,
			map[string]string{"parentId": s.org.RootUnitID}, http.StatusOK))
		if got.ParentID != s.org.RootUnitID {
			t.Errorf("moved = %+v, want under the root", got)
		}
		units := staff.units()
		checkTreeShape(t, units, s.org.RootUnitID)
		for i := 1; i < len(chain); i++ {
			if u := unitIn(t, units, chain[i].ID); u.ParentID != chain[i-1].ID {
				t.Errorf("after the move %+v is no longer under %s", u, chain[i-1].ID)
			}
		}
	})

	for _, c := range []struct {
		name, id string
		body     map[string]any
		status   int
		code     string
	}{
		{"AC-01/the root cannot move under a deep unit", s.org.RootUnitID, map[string]any{"parentId": chain[4].ID}, http.StatusConflict, "move_root"},
		{"AC-01/the root cannot move under itself", s.org.RootUnitID, map[string]any{"parentId": s.org.RootUnitID}, http.StatusConflict, "move_root"},
		{"AC-01/a unit cannot move under itself", chain[0].ID, map[string]any{"parentId": chain[0].ID}, http.StatusConflict, "move_cycle"},
		{"AC-01/a unit cannot move under its deepest descendant", chain[0].ID, map[string]any{"parentId": chain[4].ID}, http.StatusConflict, "move_cycle"},
		{"AC-01/a refused move also undoes the rename sent with it", chain[1].ID, map[string]any{"name": "Renamed", "parentId": chain[3].ID}, http.StatusConflict, "move_cycle"},
		{"AC-01/a refused move also undoes the boundary sent with it", chain[1].ID, map[string]any{"boundary": true, "parentId": chain[2].ID}, http.StatusConflict, "move_cycle"},
		{"AC-01/a move to an unknown parent is not found", chain[1].ID, map[string]any{"parentId": "00000000-0000-4000-8000-000000000000"}, http.StatusNotFound, "not_found"},
		{"AC-01/a move to a parent that is not an ID is not found", chain[1].ID, map[string]any{"parentId": "not-a-uuid"}, http.StatusNotFound, "not_found"},
		{"AC-01/an unknown unit is not found", "00000000-0000-4000-8000-000000000000", map[string]any{"name": "X"}, http.StatusNotFound, "not_found"},
		{"AC-01/an unknown field is a bad request", chain[1].ID, map[string]any{"parent": s.org.RootUnitID}, http.StatusBadRequest, "bad_request"},
		{"AC-01/an empty name is refused", chain[1].ID, map[string]any{"name": ""}, http.StatusUnprocessableEntity, "name_required"},
	} {
		t.Run(c.name, func(t *testing.T) {
			unchanged(t, s, staff, func() { admin.refused(http.MethodPatch, "/api/v1/units/"+c.id, c.body, c.status, c.code) })
		})
	}

	t.Run("AC-01/a rename and move together cannot duplicate a name under the new parent", func(t *testing.T) {
		admin.must(http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.surgery.ID, "name": "Twin"}, http.StatusCreated)
		unchanged(t, s, staff, func() {
			admin.refused(http.MethodPatch, "/api/v1/units/"+chain[2].ID,
				map[string]any{"name": "Twin", "parentId": s.surgery.ID}, http.StatusConflict, "unit_name_taken")
		})
	})

	t.Run("AC-01/a move cannot duplicate a name under the new parent", func(t *testing.T) {
		admin.must(http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.surgery.ID, "name": "Level 5"}, http.StatusCreated)
		unchanged(t, s, staff, func() {
			admin.refused(http.MethodPatch, "/api/v1/units/"+chain[2].ID,
				map[string]any{"parentId": s.surgery.ID}, http.StatusConflict, "unit_name_taken")
		})
	})

	t.Run("AC-01/siblings differ in name; cousins may share one", func(t *testing.T) {
		unchanged(t, s, staff, func() {
			admin.refused(http.MethodPost, "/api/v1/units",
				map[string]string{"parentId": s.surgery.ID, "name": "Ward 5A"}, http.StatusConflict, "unit_name_taken")
		})
		admin.must(http.MethodPost, "/api/v1/units",
			map[string]string{"parentId": s.org.RootUnitID, "name": "Ward 5A"}, http.StatusCreated)
	})

	t.Run("AC-01/no second root: a unit needs a parent", func(t *testing.T) {
		for _, body := range []any{
			map[string]any{"name": "Second root"},
			map[string]any{"name": "Second root", "parentId": nil},
			map[string]any{"name": "Second root", "parentId": ""},
		} {
			unchanged(t, s, staff, func() {
				got, b := admin.do(http.MethodPost, "/api/v1/units", body)
				if got < 400 || got >= 500 {
					t.Errorf("POST /units %v = %d %s, want a 4xx refusal", body, got, b)
				}
			})
		}
	})

	t.Run("AC-01/an added unit needs a name", func(t *testing.T) {
		unchanged(t, s, staff, func() {
			admin.refused(http.MethodPost, "/api/v1/units",
				map[string]string{"parentId": s.ward.ID, "name": "   "}, http.StatusUnprocessableEntity, "name_required")
		})
	})

	t.Run("AC-01/the tree is whole after every edit", func(t *testing.T) {
		checkTreeShape(t, staff.units(), s.org.RootUnitID)
	})
}

// AC-02: boundaries are set and cleared over the API and decide the nearest
// boundary at or above each unit; the root is always one.
func TestAC02TradingBoundaryOverHTTP(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)
	staff := overWire(t, s.orgFixture, s.staff)
	team := decodeBody[unitBody](t, admin.must(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))

	nearest := func(t *testing.T, id string) string {
		t.Helper()
		var got string
		testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
			tree, err := org.LoadTree(context.Background(), tx)
			if err != nil {
				return err
			}
			got, err = tree.NearestBoundary(id)
			return err
		})
		return got
	}

	t.Run("AC-02/a new unit is not a boundary, and the root is", func(t *testing.T) {
		units := staff.units()
		if unitIn(t, units, team.ID).Boundary || !unitIn(t, units, s.org.RootUnitID).Boundary {
			t.Errorf("units = %+v, want the root a boundary and Team 1 not", units)
		}
		if got := nearest(t, team.ID); got != s.org.RootUnitID {
			t.Errorf("nearest boundary of Team 1 = %s, want the root", got)
		}
	})

	t.Run("AC-02/marking a unit makes it the nearest boundary of its subtree", func(t *testing.T) {
		got := decodeBody[unitBody](t, admin.must(http.MethodPatch, "/api/v1/units/"+s.surgery.ID,
			map[string]bool{"boundary": true}, http.StatusOK))
		if !got.Boundary || got.Name != "Surgery" || got.ParentID != s.org.RootUnitID {
			t.Errorf("Surgery = %+v, want only its boundary changed", got)
		}
		if !unitIn(t, staff.units(), s.surgery.ID).Boundary {
			t.Error("the tree does not show Surgery as a boundary")
		}
		if got := nearest(t, team.ID); got != s.surgery.ID {
			t.Errorf("nearest boundary of Team 1 = %s, want Surgery", got)
		}
		admin.must(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]bool{"boundary": true}, http.StatusOK)
		if got := nearest(t, team.ID); got != s.ward.ID {
			t.Errorf("nearest boundary of Team 1 = %s, want Ward 5A, the nearer one", got)
		}
	})

	t.Run("AC-02/unmarking a unit hands its subtree to the next boundary up", func(t *testing.T) {
		admin.must(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]bool{"boundary": false}, http.StatusOK)
		if got := nearest(t, team.ID); got != s.surgery.ID {
			t.Errorf("nearest boundary of Team 1 = %s, want Surgery", got)
		}
	})

	t.Run("AC-02/a boundary moves with its unit", func(t *testing.T) {
		got := decodeBody[unitBody](t, admin.must(http.MethodPatch, "/api/v1/units/"+s.ward.ID,
			map[string]any{"parentId": s.org.RootUnitID, "boundary": true}, http.StatusOK))
		if !got.Boundary || got.ParentID != s.org.RootUnitID {
			t.Errorf("Ward 5A = %+v, want a boundary under the root", got)
		}
		if got := nearest(t, team.ID); got != s.ward.ID {
			t.Errorf("nearest boundary of Team 1 = %s, want Ward 5A", got)
		}
	})

	t.Run("AC-02/the root cannot stop being a boundary", func(t *testing.T) {
		for _, body := range []map[string]any{
			{"boundary": false},
			{"boundary": false, "name": "Renamed root"},
		} {
			unchanged(t, s, staff, func() {
				admin.refused(http.MethodPatch, "/api/v1/units/"+s.org.RootUnitID, body, http.StatusConflict, "root_boundary")
			})
		}
		if !unitIn(t, staff.units(), s.org.RootUnitID).Boundary {
			t.Error("the root is no longer a boundary")
		}
	})

	t.Run("AC-02/marking the root again keeps it a boundary", func(t *testing.T) {
		got := decodeBody[unitBody](t, admin.must(http.MethodPatch, "/api/v1/units/"+s.org.RootUnitID,
			map[string]bool{"boundary": true}, http.StatusOK))
		if !got.Boundary || got.ParentID != "" {
			t.Errorf("root = %+v, want a boundary with no parent", got)
		}
	})
}

// AC-03: tracks are defined with ordered ranks over the API; every member
// reads them in that order.
func TestAC03TracksAndRanksOverHTTP(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	admin := overWire(t, s.orgFixture, s.admin)
	staff := overWire(t, s.orgFixture, s.staff)

	t.Run("AC-03/ranks keep the order given, lowest first, at levels 1 to n", func(t *testing.T) {
		names := []string{"Intern", "Resident", "Fellow", "Consultant", "Head"}
		got := decodeBody[trackBody](t, admin.must(http.MethodPost, "/api/v1/tracks",
			map[string]any{"name": "Medicine", "ranks": names}, http.StatusCreated))
		if got.Name != "Medicine" || got.ID == "" || len(got.Ranks) != len(names) {
			t.Fatalf("track = %+v", got)
		}
		for i, r := range got.Ranks {
			if r.Name != names[i] || r.Level != i+1 || r.ID == "" {
				t.Errorf("rank %d = %+v, want %s at level %d", i, r, names[i], i+1)
			}
		}
		var listed trackBody
		for _, tr := range staff.tracks() {
			if tr.ID == got.ID {
				listed = tr
			}
		}
		if fmt.Sprint(listed) != fmt.Sprint(got) {
			t.Errorf("a member reads %+v, want %+v", listed, got)
		}
	})

	t.Run("AC-03/one rank is enough", func(t *testing.T) {
		got := decodeBody[trackBody](t, admin.must(http.MethodPost, "/api/v1/tracks",
			map[string]any{"name": "Pharmacy", "ranks": []string{"Pharmacist"}}, http.StatusCreated))
		if len(got.Ranks) != 1 || got.Ranks[0].Level != 1 {
			t.Errorf("track = %+v, want one rank at level 1", got)
		}
	})

	t.Run("AC-03/the tracks are listed by name", func(t *testing.T) {
		var names []string
		for _, tr := range staff.tracks() {
			names = append(names, tr.Name)
		}
		if !sort.StringsAreSorted(names) || len(names) != 3 {
			t.Errorf("tracks = %v, want Medicine, Nursing, Pharmacy", names)
		}
	})

	for _, c := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"AC-03/no ranks field is no ranks", map[string]any{"name": "Radiology"}, http.StatusUnprocessableEntity, "no_ranks"},
		{"AC-03/null ranks is no ranks", map[string]any{"name": "Radiology", "ranks": nil}, http.StatusUnprocessableEntity, "no_ranks"},
		{"AC-03/an empty rank list is no ranks", map[string]any{"name": "Radiology", "ranks": []string{}}, http.StatusUnprocessableEntity, "no_ranks"},
		{"AC-03/a rank repeated once cleaned", map[string]any{"name": "Radiology", "ranks": []string{"Tech", "Senior", " Tech "}}, http.StatusUnprocessableEntity, "rank_name_repeated"},
		{"AC-03/a blank rank", map[string]any{"name": "Radiology", "ranks": []string{"Tech", " "}}, http.StatusUnprocessableEntity, "name_required"},
		{"AC-03/a blank track name", map[string]any{"name": "", "ranks": []string{"Tech"}}, http.StatusUnprocessableEntity, "name_required"},
		{"AC-03/a track name already taken, once cleaned", map[string]any{"name": " Nursing ", "ranks": []string{"RN"}}, http.StatusConflict, "track_name_taken"},
		{"AC-03/ranks that are not names", map[string]any{"name": "Radiology", "ranks": []int{1, 2}}, http.StatusBadRequest, "bad_request"},
	} {
		t.Run(c.name, func(t *testing.T) {
			unchanged(t, s, staff, func() { admin.refused(http.MethodPost, "/api/v1/tracks", c.body, c.status, c.code) })
		})
	}

	t.Run("AC-03/another organisation may use the same track name", func(t *testing.T) {
		other := setUpStaffed(t, newOrgFixture(t, pool, nil))
		overWire(t, other.orgFixture, other.admin).must(http.MethodPost, "/api/v1/tracks",
			map[string]any{"name": "Medicine", "ranks": []string{"Intern"}}, http.StatusCreated)
	})
}

// AC-06: a structure write needs org.manage at the parent (add), at the unit
// (change) and at the new parent too (move); a track needs it at the root.
// Reads are open to every signed-in member.
func TestAC06StructureWritesNeedOrgManageAtTheirScope(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)
	staff := overWire(t, s.orgFixture, s.staff)
	medicine := decodeBody[unitBody](t, admin.must(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.org.RootUnitID, "name": "Medicine"}, http.StatusCreated))
	ward5b := decodeBody[unitBody](t, admin.must(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.surgery.ID, "name": "Ward 5B"}, http.StatusCreated))

	ed := s.addPerson(t, "E0001", "Surgery editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Structure editor", rbac.ManageOrg)})
	editor := overWire(t, s.orgFixture, s.signedIn(t, ed))
	wardEd := s.addPerson(t, "E0002", "Ward editor", s.ward.ID)
	s.assign(t, wardEd.ID, s.ward.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Ward structure editor", rbac.ManageOrg)})
	wardEditor := overWire(t, s.orgFixture, s.signedIn(t, wardEd))

	for _, c := range []struct {
		name         string
		who          *wire
		method, path string
		body         any
	}{
		{"AC-06/add under a parent outside the scope", editor, http.MethodPost, "/api/v1/units", map[string]string{"parentId": medicine.ID, "name": "X"}},
		{"AC-06/add under the root, above the scope", editor, http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.org.RootUnitID, "name": "X"}},
		{"AC-06/rename the root, above the scope", editor, http.MethodPatch, "/api/v1/units/" + s.org.RootUnitID, map[string]string{"name": "X"}},
		{"AC-06/rename a unit outside the scope", editor, http.MethodPatch, "/api/v1/units/" + medicine.ID, map[string]string{"name": "X"}},
		{"AC-06/mark a unit outside the scope", editor, http.MethodPatch, "/api/v1/units/" + medicine.ID, map[string]bool{"boundary": true}},
		{"AC-06/move a unit outside the scope into it", editor, http.MethodPatch, "/api/v1/units/" + medicine.ID, map[string]string{"parentId": s.ward.ID}},
		{"AC-06/move a unit in the scope out of it", editor, http.MethodPatch, "/api/v1/units/" + s.ward.ID, map[string]string{"parentId": medicine.ID}},
		{"AC-06/move the scope's own unit up", editor, http.MethodPatch, "/api/v1/units/" + s.surgery.ID, map[string]string{"parentId": medicine.ID}},
		{"AC-06/a track needs org.manage at the root", editor, http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Radiology", "ranks": []string{"Tech"}}},
		{"AC-06/a holder lower down cannot change the unit above", wardEditor, http.MethodPatch, "/api/v1/units/" + s.surgery.ID, map[string]bool{"boundary": true}},
		{"AC-06/a holder lower down cannot add a sibling", wardEditor, http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.surgery.ID, "name": "X"}},
		{"AC-06/other permissions are not org.manage", overWire(t, s.orgFixture, s.wardAdmin), http.MethodPatch, "/api/v1/units/" + s.ward.ID, map[string]string{"name": "X"}},
		{"AC-06/staff cannot add a unit", staff, http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.ward.ID, "name": "X"}},
		{"AC-06/staff cannot change a unit", staff, http.MethodPatch, "/api/v1/units/" + s.ward.ID, map[string]string{"name": "X"}},
		{"AC-06/staff cannot add a track", staff, http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Radiology", "ranks": []string{"Tech"}}},
		{"AC-06/no role cannot add a unit", overWire(t, s.orgFixture, s.nobody), http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.ward.ID, "name": "X"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			unchanged(t, s, staff, func() { c.who.refused(c.method, c.path, c.body, http.StatusForbidden, "forbidden") })
		})
	}

	t.Run("AC-06/org.manage at a unit covers the unit and its subtree", func(t *testing.T) {
		editor.must(http.MethodPatch, "/api/v1/units/"+s.surgery.ID, map[string]any{"name": "Surgical", "boundary": true}, http.StatusOK)
		team := decodeBody[unitBody](t, editor.must(http.MethodPost, "/api/v1/units",
			map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
		editor.must(http.MethodPatch, "/api/v1/units/"+team.ID, map[string]string{"parentId": ward5b.ID}, http.StatusOK)
		editor.must(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]string{"parentId": ward5b.ID}, http.StatusOK)
		wardEditor.must(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]string{"name": "Ward 5A East"}, http.StatusOK)
	})

	t.Run("AC-06/every member reads the units and tracks", func(t *testing.T) {
		for _, c := range []*client{s.staff, s.nobody, s.approver} {
			w := overWire(t, s.orgFixture, c)
			if len(w.units()) == 0 || len(w.tracks()) == 0 {
				t.Error("a member reads no units or no tracks")
			}
		}
	})

	t.Run("AC-06/anyone not signed in reads nothing", func(t *testing.T) {
		anon := overWire(t, s.orgFixture, nil)
		for _, path := range []string{"/api/v1/units", "/api/v1/tracks"} {
			anon.refused(http.MethodGet, path, nil, http.StatusUnauthorized, "no_session")
		}
		unchanged(t, s, staff, func() {
			anon.refused(http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.ward.ID, "name": "X"}, http.StatusUnauthorized, "no_session")
			anon.refused(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]string{"name": "X"}, http.StatusUnauthorized, "no_session")
			anon.refused(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "X", "ranks": []string{"Y"}}, http.StatusUnauthorized, "no_session")
		})
	})
}

// AC-06 and AC-58: another organisation's units and tracks are never listed,
// and its units read as missing to any caller, privileged or not.
func TestAC06AnotherOrganisationsStructureIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	otherAdmin := overWire(t, other.orgFixture, other.admin)
	otherTrack := decodeBody[trackBody](t, otherAdmin.must(http.MethodPost, "/api/v1/tracks",
		map[string]any{"name": "Secret", "ranks": []string{"Hidden"}}, http.StatusCreated))
	otherUnit := decodeBody[unitBody](t, otherAdmin.must(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": other.ward.ID, "name": "Secret team"}, http.StatusCreated))
	admin := overWire(t, s.orgFixture, s.admin)
	staff := overWire(t, s.orgFixture, s.staff)
	otherBefore := otherAdmin.units()
	otherEvents := other.auditCount(t)

	t.Run("AC-06/the lists hold only the organisation's own", func(t *testing.T) {
		theirs := map[string]bool{otherTrack.ID: true, other.track.ID: true}
		for _, u := range otherBefore {
			theirs[u.ID] = true
		}
		for _, u := range staff.units() {
			if theirs[u.ID] {
				t.Errorf("unit %+v of another organisation is listed", u)
			}
		}
		for _, tr := range staff.tracks() {
			if theirs[tr.ID] || tr.Name == "Secret" {
				t.Errorf("track %+v of another organisation is listed", tr)
			}
		}
	})

	for _, c := range []struct {
		name         string
		who          *wire
		method, path string
		body         any
	}{
		{"AC-06/admin renames their unit", admin, http.MethodPatch, "/api/v1/units/" + otherUnit.ID, map[string]string{"name": "Mine"}},
		{"AC-06/admin marks their unit", admin, http.MethodPatch, "/api/v1/units/" + other.surgery.ID, map[string]bool{"boundary": true}},
		{"AC-06/admin moves their unit into ours", admin, http.MethodPatch, "/api/v1/units/" + other.ward.ID, map[string]string{"parentId": s.ward.ID}},
		{"AC-06/admin moves their root", admin, http.MethodPatch, "/api/v1/units/" + other.org.RootUnitID, map[string]string{"parentId": s.ward.ID}},
		{"AC-06/admin adds under their unit", admin, http.MethodPost, "/api/v1/units", map[string]string{"parentId": other.ward.ID, "name": "Mine"}},
		{"AC-06/staff renames their unit", staff, http.MethodPatch, "/api/v1/units/" + otherUnit.ID, map[string]string{"name": "Mine"}},
		{"AC-06/staff adds under their unit", staff, http.MethodPost, "/api/v1/units", map[string]string{"parentId": other.ward.ID, "name": "Mine"}},
	} {
		t.Run(c.name+": not found", func(t *testing.T) {
			unchanged(t, s, staff, func() { c.who.refused(c.method, c.path, c.body, http.StatusNotFound, "not_found") })
		})
	}

	t.Run("AC-06/the other organisation is untouched", func(t *testing.T) {
		if got := otherAdmin.units(); !slices.Equal(got, otherBefore) {
			t.Errorf("the other tree changed:\n  before %+v\n  after  %+v", otherBefore, got)
		}
		if n := other.auditCount(t); n != otherEvents {
			t.Errorf("the other organisation has %d new audit events", n-otherEvents)
		}
	})
}

var camelCaseKey = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)

// AC-01, AC-02, AC-03 (AC-50): each structure write records one audit event,
// by the caller, with flat camelCase values before and after.
func TestAC01StructureChangesAreAuditedFlat(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)

	start := s.auditCount(t)
	team := decodeBody[unitBody](t, admin.must(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	admin.must(http.MethodPatch, "/api/v1/units/"+team.ID, map[string]string{"parentId": s.surgery.ID}, http.StatusOK)
	admin.must(http.MethodPatch, "/api/v1/units/"+team.ID, map[string]any{"name": "Team One", "boundary": true}, http.StatusOK)
	tr := decodeBody[trackBody](t, admin.must(http.MethodPost, "/api/v1/tracks",
		map[string]any{"name": "Medicine", "ranks": []string{"Intern", "Resident"}}, http.StatusCreated))
	if n := s.auditCount(t) - start; n != 4 {
		t.Errorf("4 writes recorded %d audit events, want 4", n)
	}

	created, updated, tracks := s.events(t, "unit.created"), s.events(t, "unit.updated"), s.events(t, "track.created")
	all := append(append(append([]auditEvent{}, created...), updated...), tracks...)
	for _, e := range all {
		if e.ActorPersonID != s.adminID {
			t.Errorf("%s by %q, want the admin", e.Action, e.ActorPersonID)
		}
		for _, m := range []map[string]string{e.Before, e.After} {
			for k := range m {
				if !camelCaseKey.MatchString(k) {
					t.Errorf("%s has value key %q, want camelCase", e.Action, k)
				}
			}
		}
	}

	t.Run("AC-01/an added unit records its values after", func(t *testing.T) {
		if len(created) != 1 {
			t.Fatalf("unit.created = %+v", created)
		}
		e := created[0]
		want := map[string]string{"name": "Team 1", "parentId": s.ward.ID, "boundary": "false"}
		if e.TargetType != "unit" || e.TargetID != team.ID || e.TargetLabel != "Team 1" || e.Before != nil || fmt.Sprint(e.After) != fmt.Sprint(want) {
			t.Errorf("unit.created = %+v, want after %v", e, want)
		}
	})

	t.Run("AC-01/a move records the parent before and after", func(t *testing.T) {
		if len(updated) != 2 {
			t.Fatalf("unit.updated = %+v", updated)
		}
		e := updated[0]
		if e.TargetID != team.ID || e.Before["parentId"] != s.ward.ID || e.After["parentId"] != s.surgery.ID {
			t.Errorf("move event = %+v, want parentId %s → %s", e, s.ward.ID, s.surgery.ID)
		}
	})

	t.Run("AC-02/a rename and mark record both changes", func(t *testing.T) {
		if len(updated) != 2 {
			t.Fatalf("unit.updated = %+v", updated)
		}
		e := updated[1]
		if e.TargetLabel != "Team One" || e.Before["name"] != "Team 1" || e.After["name"] != "Team One" ||
			e.Before["boundary"] != "false" || e.After["boundary"] != "true" {
			t.Errorf("rename+mark event = %+v", e)
		}
	})

	t.Run("AC-03/a track records its name and ranks in order", func(t *testing.T) {
		if len(tracks) != 1 {
			t.Fatalf("track.created = %+v", tracks)
		}
		e := tracks[0]
		if e.TargetType != "track" || e.TargetID != tr.ID || e.TargetLabel != "Medicine" ||
			e.After["name"] != "Medicine" || e.After["ranks"] != `["Intern","Resident"]` {
			t.Errorf("track.created = %+v", e)
		}
	})
}

// AC-01 and AC-03: the units and tracks the API returns carry exactly the
// fields openapi.json documents, with every required one present.
func TestAC01StructureResponsesMatchTheContract(t *testing.T) {
	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string                   `json:"required"`
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, schema string, obj map[string]json.RawMessage) {
		t.Helper()
		sc, ok := doc.Components.Schemas[schema]
		if !ok {
			t.Fatalf("openapi.json has no schema %s", schema)
		}
		for k := range obj {
			if _, ok := sc.Properties[k]; !ok {
				t.Errorf("%s has field %q the contract does not document", schema, k)
			}
		}
		for _, k := range sc.Required {
			if _, ok := obj[k]; !ok {
				t.Errorf("%s lacks required field %q: %v", schema, k, obj)
			}
		}
	}

	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)

	t.Run("AC-01/units", func(t *testing.T) {
		created := decodeBody[map[string]json.RawMessage](t, admin.must(http.MethodPost, "/api/v1/units",
			map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
		check(t, "Unit", created)
		var id string
		_ = json.Unmarshal(created["id"], &id)
		check(t, "Unit", decodeBody[map[string]json.RawMessage](t, admin.must(http.MethodPatch, "/api/v1/units/"+id,
			map[string]string{"name": "Team One"}, http.StatusOK)))
		for _, u := range decodeBody[[]map[string]json.RawMessage](t, admin.must(http.MethodGet, "/api/v1/units", nil, http.StatusOK)) {
			check(t, "Unit", u)
			var uid string
			_ = json.Unmarshal(u["id"], &uid)
			if _, has := u["parentId"]; has == (uid == s.org.RootUnitID) {
				t.Errorf("unit %v: parentId should be absent for the root only", u)
			}
		}
	})

	t.Run("AC-03/tracks", func(t *testing.T) {
		checkTrack := func(t *testing.T, tr map[string]json.RawMessage) {
			check(t, "Track", tr)
			var ranks []map[string]json.RawMessage
			if err := json.Unmarshal(tr["ranks"], &ranks); err != nil || len(ranks) == 0 {
				t.Errorf("track %v: ranks %s", tr, tr["ranks"])
			}
			for _, r := range ranks {
				check(t, "Rank", r)
			}
		}
		checkTrack(t, decodeBody[map[string]json.RawMessage](t, admin.must(http.MethodPost, "/api/v1/tracks",
			map[string]any{"name": "Medicine", "ranks": []string{"Intern", "Resident"}}, http.StatusCreated)))
		for _, tr := range decodeBody[[]map[string]json.RawMessage](t, admin.must(http.MethodGet, "/api/v1/tracks", nil, http.StatusOK)) {
			checkTrack(t, tr)
		}
	})
}
