package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// VEIN-032 QA acceptance tests: POST /api/v1/people/import (AC-05, AC-06).

const qa032ImportPath = "/api/v1/people/import"

// qa032Snapshot is what an import may change in an organisation: its people
// with their memberships, and how many audit events it has.
type qa032Snapshot struct {
	people string
	audit  int
}

// snapshot returns the organisation's people, memberships and audit count.
func (f orgFixture) qa032Snapshot(t *testing.T) qa032Snapshot {
	t.Helper()
	var s qa032Snapshot
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		err := tx.QueryRow(context.Background(), `
			SELECT coalesce(string_agg(p.id::text || p.staff_id || p.name || p.track_id::text || p.rank_id::text ||
			       p.active::text || m.unit_id::text || m.is_home::text, ',' ORDER BY p.id, m.unit_id), '')
			FROM persons p JOIN memberships m ON m.person_id = p.id`).Scan(&s.people)
		if err != nil {
			return err
		}
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM audit_events").Scan(&s.audit)
	})
	return s
}

// qa032PeopleWithKey returns how many of the organisation's people have a
// staff ID equal to staffID ignoring A-Z case.
func (f orgFixture) qa032PeopleWithKey(t *testing.T, staffID string) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM persons WHERE lower(staff_id) = lower($1)", staffID).Scan(&n)
	})
	return n
}

// qa032Memberships returns person id's memberships as unit ID → is home.
func (f orgFixture) qa032Memberships(t *testing.T, id string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), "SELECT unit_id::text, is_home FROM memberships WHERE person_id = $1", id)
		if err != nil {
			return err
		}
		var unit string
		var home bool
		_, err = pgx.ForEachRow(rows, []any{&unit, &home}, func() error { out[unit] = home; return nil })
		return err
	})
	return out
}

func qa032Import(file []byte) map[string]any { return map[string]any{"file": file} }

// AC-05: a list with any problem, anywhere, imports nothing: not its valid
// new people, not its valid changes, and no audit event.
func TestAC05QAAProblemAnywhereImportsNothing(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		_, err := track.Create(context.Background(), tx, "Midwifery", []string{"RM"})
		return err
	})
	valid := [][]any{
		{"N200", "Nok", "Nursing", "RN", "Ward 5A"},
		{"S0001", "Staff Renamed", "Nursing", "Senior RN", "Surgery"},
	}
	for _, c := range []struct {
		name   string
		bad    []any
		column string
		code   string
	}{
		{"AC-05/an unknown rank", []any{"N201", "Noi", "Nursing", "Matron", "Ward 5A"}, "rank", "rank_unknown"},
		{"AC-05/a missing name", []any{"N201", "", "Nursing", "RN", "Ward 5A"}, "name", "name_missing"},
		{"AC-05/a missing staff ID", []any{"", "Noi", "Nursing", "RN", "Ward 5A"}, "staffId", "staff_id_missing"},
		{"AC-05/a staff ID an earlier row has in another case", []any{"n200", "Noi", "Nursing", "RN", "Ward 5A"}, "staffId", "staff_id_repeated"},
		{"AC-05/another organisation's track", []any{"N201", "Noi", "Midwifery", "RM", "Ward 5A"}, "track", "track_unknown"},
		{"AC-05/another organisation's root unit", []any{"N201", "Noi", "Nursing", "RN", other.org.Name}, "homeUnit", "unit_unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := s.qa032Snapshot(t)
			e := expectError(t, s.admin.do(http.MethodPost, qa032ImportPath, qa032Import(staffList(t, append(valid, c.bad)...))),
				http.StatusUnprocessableEntity, "import_invalid")
			problems, _ := e.Params["problems"].([]any)
			if e.Params["count"] != float64(1) || len(problems) != 1 {
				t.Fatalf("params = %+v, want exactly the one problem of line 4", e.Params)
			}
			if p, _ := problems[0].(map[string]any); p["line"] != float64(4) || p["column"] != c.column || p["code"] != c.code {
				t.Errorf("problem = %+v, want line 4, %s, %s", p, c.column, c.code)
			}
			if after := s.qa032Snapshot(t); after != before {
				t.Errorf("a refused list changed the organisation: people or audit (%d → %d events)", before.audit, after.audit)
			}
		})
	}
	t.Run("AC-05/every problem of every row is listed", func(t *testing.T) {
		e := expectError(t, s.admin.do(http.MethodPost, qa032ImportPath, qa032Import(staffList(t,
			[]any{"N300", "", "Pharmacy", "RN", "Ward 9"},
			[]any{"N301", "Ok", "Nursing", "RN", "Ward 5A"},
			[]any{"N300", "Dup", "Nursing", "Matron", "Ward 5A"},
		))), http.StatusUnprocessableEntity, "import_invalid")
		var got []string
		problems, _ := e.Params["problems"].([]any)
		for _, p := range problems {
			m, _ := p.(map[string]any)
			got = append(got, fmt.Sprintf("%v:%v:%v", m["line"], m["column"], m["code"]))
		}
		want := "2:name:name_missing 2:track:track_unknown 2:homeUnit:unit_unknown 4:staffId:staff_id_repeated 4:rank:rank_unknown"
		if strings.Join(got, " ") != want || e.Params["count"] != float64(5) {
			t.Errorf("problems = %v (count %v), want %s", got, e.Params["count"], want)
		}
	})
}

// AC-05: staff IDs match ignoring A-Z case and keep their stored case; the
// same list imported again changes nothing and is not audited again.
func TestAC05QAStaffIDsIgnoreCaseAndReimportIsIdempotent(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	file := staffList(t,
		[]any{"p0001", "Approver Renamed", "Nursing", "Senior RN", "Ward 5A"},
		[]any{"Nx77", "New Nurse", "Nursing", "RN", "Surgery"},
	)
	got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, qa032ImportPath, qa032Import(file), http.StatusOK))
	if got != (importResultBody{Created: 1, Updated: 1}) {
		t.Fatalf("result = %+v, want 1 created, 1 updated", got)
	}
	if n := s.qa032PeopleWithKey(t, "P0001"); n != 1 {
		t.Errorf("people with staff ID P0001 in any case = %d, want 1", n)
	}
	if p := s.personByStaffID(t, "P0001"); p.Name != "Approver Renamed" || p.RankID != s.track.Ranks[1].ID {
		t.Errorf("P0001 = %+v, want renamed, a Senior RN, and still stored as P0001", p)
	}
	if p := s.personByStaffID(t, "Nx77"); p.HomeUnitID != s.surgery.ID {
		t.Errorf("Nx77 = %+v, want created as typed, at home in Surgery", p)
	}

	before := s.qa032Snapshot(t)
	for _, c := range []struct {
		name string
		file []byte
	}{
		{"AC-05/the same list again", file},
		{"AC-05/the same list in other cases", staffList(t,
			[]any{"P0001", "Approver Renamed", "Nursing", "Senior RN", "Ward 5A"},
			[]any{"NX77", "New Nurse", "Nursing", "RN", "Surgery"},
		)},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, qa032ImportPath, qa032Import(c.file), http.StatusOK))
			if got != (importResultBody{Unchanged: 2}) {
				t.Errorf("result = %+v, want 2 unchanged", got)
			}
			if after := s.qa032Snapshot(t); after != before {
				t.Errorf("a re-import changed the organisation: people or audit (%d → %d events)", before.audit, after.audit)
			}
		})
	}
}

// AC-05: each row leaves its person with exactly one home membership, the
// row's unit; a secondary membership of the new home is folded into it, and
// other secondary memberships stay.
func TestAC05QAEachPersonHasExactlyOneHome(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	mover := s.addPerson(t, "M0001", "Mover", s.ward.ID)
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		if err := people.AddSecondary(context.Background(), tx, mover.ID, s.surgery.ID); err != nil {
			return err
		}
		return people.AddSecondary(context.Background(), tx, mover.ID, s.org.RootUnitID)
	})
	s.admin.mustDo(http.MethodPost, qa032ImportPath, qa032Import(staffList(t,
		[]any{"M0001", "Mover", "Nursing", "RN", "Surgery"},
		[]any{"M0002", "Fresh", "Nursing", "RN", s.org.Name + " / Surgery / Ward 5A"},
	)), http.StatusOK)
	if got := s.qa032Memberships(t, mover.ID); len(got) != 2 || !got[s.surgery.ID] || got[s.org.RootUnitID] {
		t.Errorf("M0001's memberships = %v, want home in Surgery and still a member of the root", got)
	}
	fresh := s.personByStaffID(t, "M0002")
	if got := s.qa032Memberships(t, fresh.ID); len(got) != 1 || !got[s.ward.ID] {
		t.Errorf("M0002's memberships = %v, want only home in Ward 5A", got)
	}
}

// AC-05: an import never changes whether a person is active.
func TestAC05QAAnImportNeverChangesActiveState(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	off := s.addPerson(t, "D0001", "Off Duty", s.ward.ID)
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "UPDATE persons SET active = false WHERE id = $1", off.ID)
		return err
	})
	s.admin.mustDo(http.MethodPost, qa032ImportPath, qa032Import(staffList(t,
		[]any{"d0001", "Off Duty Renamed", "Nursing", "Senior RN", "Surgery"},
		[]any{"S0001", "Staff Renamed", "Nursing", "RN", "Ward 5A"},
	)), http.StatusOK)
	if p := s.personByStaffID(t, "D0001"); p.Active || p.Name != "Off Duty Renamed" || p.HomeUnitID != s.surgery.ID {
		t.Errorf("D0001 = %+v, want updated and still inactive", p)
	}
	if p := s.personByStaffID(t, "S0001"); !p.Active || p.Name != "Staff Renamed" {
		t.Errorf("S0001 = %+v, want updated and still active", p)
	}
}

// AC-05 (AC-50): each person an import creates or changes has one audit
// event, by the caller, scoped to the person's new home; a person moved to a
// new home also has the same event scoped to the old home; an unchanged row
// has none.
func TestAC05QAAnImportIsAudited(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	before := s.auditCount(t)
	s.admin.mustDo(http.MethodPost, qa032ImportPath, qa032Import(staffList(t,
		[]any{"E0001", "Eve", "Nursing", "Senior RN", "Surgery"},
		[]any{"S0001", "S0001", "Nursing", "Senior RN", "Surgery"},
		[]any{"A0001", "Admin", "Nursing", "RN", s.org.Name},
	)), http.StatusOK)
	if n := s.auditCount(t) - before; n != 3 {
		t.Errorf("the import wrote %d audit events, want 3", n)
	}
	eve := s.personByStaffID(t, "E0001")
	created := s.events(t, "person.created")
	if len(created) != 1 {
		t.Fatalf("person.created = %+v", created)
	}
	want := map[string]string{"staffId": "E0001", "name": "Eve", "trackId": s.track.ID, "rankId": s.track.Ranks[1].ID, "homeUnitId": s.surgery.ID}
	if c := created[0]; c.ActorPersonID != s.adminID || c.TargetType != "person" || c.TargetID != eve.ID || c.TargetLabel != "Eve" ||
		c.ScopeUnitID != s.surgery.ID || fmt.Sprint(c.After) != fmt.Sprint(want) || c.Before != nil {
		t.Errorf("person.created = %+v, want %v after", c, want)
	}
	staff := s.personByStaffID(t, "S0001")
	updated := s.events(t, "person.updated")
	if len(updated) != 2 {
		t.Fatalf("person.updated = %+v, want two: one scoped to the new home (Surgery), one to the old home (Ward 5A)", updated)
	}
	scopes := map[string]int{}
	for _, u := range updated {
		scopes[u.ScopeUnitID]++
		if u.ActorPersonID != s.adminID || u.TargetType != "person" || u.TargetID != staff.ID || u.TargetLabel != staff.Name ||
			u.Before["homeUnitId"] != s.ward.ID || u.Before["rankId"] != s.track.Ranks[0].ID ||
			u.After["homeUnitId"] != s.surgery.ID || u.After["rankId"] != s.track.Ranks[1].ID {
			t.Errorf("person.updated = %+v", u)
		}
	}
	if scopes[s.surgery.ID] != 1 || scopes[s.ward.ID] != 1 {
		t.Errorf("person.updated scopes = %v, want one under Surgery (%s) and one under Ward 5A (%s)", scopes, s.surgery.ID, s.ward.ID)
	}
}

// AC-05: an upload that is not a readable staff list, or is too large, is
// refused, and nothing is written.
func TestAC05QAUnreadableAndOversizeUploads(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	var zipped bytes.Buffer
	zw := zip.NewWriter(&zipped)
	w, _ := zw.Create("hello.txt")
	w.Write([]byte("not a workbook"))
	zw.Close()
	good := staffList(t, []any{"N100", "Nok", "Nursing", "RN", "Ward 5A"})
	tooMany := make([][]any, staffimport.MaxRows+1)
	for i := range tooMany {
		tooMany[i] = []any{fmt.Sprintf("N%05d", i), "Nurse", "Nursing", "RN", "Ward 5A"}
	}
	before := s.qa032Snapshot(t)
	for _, c := range []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"AC-05/an empty file", qa032Import([]byte{}), http.StatusUnprocessableEntity, "import_unreadable"},
		{"AC-05/a zip that is not a workbook", qa032Import(zipped.Bytes()), http.StatusUnprocessableEntity, "import_unreadable"},
		{"AC-05/a truncated workbook", qa032Import(good[:len(good)/2]), http.StatusUnprocessableEntity, "import_unreadable"},
		{"AC-05/a header and nothing else", qa032Import(staffList(t)), http.StatusUnprocessableEntity, "import_empty"},
		{"AC-05/more people than a list may hold", qa032Import(staffList(t, tooMany...)), http.StatusUnprocessableEntity, "import_too_large"},
		{"AC-05/a file that is not base64", map[string]any{"file": "not base64!"}, http.StatusBadRequest, "bad_request"},
		{"AC-05/no file", map[string]any{}, http.StatusUnprocessableEntity, "import_unreadable"},
		{"AC-05/an unknown field", map[string]any{"file": good, "dryRun": true}, http.StatusBadRequest, "bad_request"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := expectError(t, s.admin.do(http.MethodPost, qa032ImportPath, c.body), c.status, c.code)
			if c.code == "import_too_large" && e.Params["max"] != float64(staffimport.MaxRows) {
				t.Errorf("params = %+v, want max %d", e.Params, staffimport.MaxRows)
			}
		})
	}
	// Over a real connection: a body one byte over the import's limit is
	// refused, and one just under it is read.
	srv := httptest.NewServer(s.srv)
	defer srv.Close()
	post := func(body []byte) *http.Response {
		req, err := http.NewRequest(http.MethodPost, srv.URL+qa032ImportPath, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = s.host
		req.Header.Set("Content-Type", "application/json")
		for _, ck := range s.admin.cookies {
			req.AddCookie(&http.Cookie{Name: ck.Name, Value: ck.Value})
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}
	padded := func(size int) []byte {
		b, _ := json.Marshal(qa032Import(good))
		return append(b[:len(b)-1], append(bytes.Repeat([]byte(" "), size-len(b)), '}')...)
	}
	t.Run("AC-05/a body one byte over 4 MiB, over HTTP", func(t *testing.T) {
		expectError(t, post(padded(maxImportBytes+1)), http.StatusRequestEntityTooLarge, "payload_too_large")
	})
	if after := s.qa032Snapshot(t); after != before {
		t.Errorf("a refused upload changed the organisation")
	}
	t.Run("AC-05/a body of exactly 4 MiB, over HTTP", func(t *testing.T) {
		resp := post(padded(maxImportBytes))
		if b := readBody(t, resp); resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d %s, want 200", resp.StatusCode, b)
		}
		if p := s.personByStaffID(t, "N100"); p.Name != "Nok" {
			t.Errorf("N100 = %+v", p)
		}
	})
}

// AC-06: importing needs people.manage; without it anywhere the caller is
// refused before the file is judged, and an anonymous caller has no session.
func TestAC06QAAnImportNeedsPeopleManage(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	before := s.qa032Snapshot(t)
	list := staffList(t, []any{"N100", "Nok", "Nursing", "RN", "Ward 5A"})
	for _, c := range []struct {
		name string
		c    *client
	}{{"Staff", s.staff}, {"Approver", s.approver}, {"no role", s.nobody}} {
		t.Run("AC-06/"+c.name+" is refused", func(t *testing.T) {
			expectError(t, c.c.do(http.MethodPost, qa032ImportPath, qa032Import(list)), http.StatusForbidden, "forbidden")
			expectError(t, c.c.do(http.MethodPost, qa032ImportPath, qa032Import([]byte("junk"))), http.StatusForbidden, "forbidden")
		})
	}
	t.Run("AC-06/an anonymous caller is refused", func(t *testing.T) {
		expectError(t, s.client(t).do(http.MethodPost, qa032ImportPath, qa032Import(list)), http.StatusUnauthorized, "no_session")
	})
	if after := s.qa032Snapshot(t); after != before {
		t.Errorf("a refused caller changed the organisation")
	}
}

// AC-06: people.manage at a unit covers that unit and its whole subtree; a
// list that reaches outside it, in any one row, imports nothing.
func TestAC06QAAnImportIsCheckedPerHomeUnit(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	var icu org.Unit
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		icu, err = org.AddUnit(context.Background(), tx, s.org.RootUnitID, "ICU")
		return err
	})
	icuNurse := s.addPerson(t, "I0001", "Icu Nurse", icu.ID)
	// wardAdmin holds people.manage at Surgery.
	t.Run("AC-06/the unit itself and below it", func(t *testing.T) {
		got := decodeBody[importResultBody](t, s.wardAdmin.mustDo(http.MethodPost, qa032ImportPath, qa032Import(staffList(t,
			[]any{"N100", "Nok", "Nursing", "RN", "Surgery"},
			[]any{"N101", "Noi", "Nursing", "RN", "Ward 5A"},
			[]any{"S0001", "Staff Moved", "Nursing", "RN", "Surgery"},
		)), http.StatusOK))
		if got != (importResultBody{Created: 2, Updated: 1}) {
			t.Errorf("result = %+v", got)
		}
	})
	for _, c := range []struct {
		name string
		row  []any
	}{
		{"AC-06/a new person at a sibling unit", []any{"N200", "Out", "Nursing", "RN", "ICU"}},
		{"AC-06/a new person at the root", []any{"N200", "Out", "Nursing", "RN", s.org.Name}},
		{"AC-06/moving someone in from outside", []any{"i0001", "Icu Nurse", "Nursing", "RN", "Ward 5A"}},
		{"AC-06/changing someone outside, in place", []any{"I0001", "Icu Renamed", "Nursing", "RN", "ICU"}},
		{"AC-06/moving someone out", []any{"N101", "Noi", "Nursing", "RN", "ICU"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := s.qa032Snapshot(t)
			expectError(t, s.wardAdmin.do(http.MethodPost, qa032ImportPath, qa032Import(staffList(t,
				[]any{"N300", "Inside", "Nursing", "RN", "Ward 5A"},
				[]any{"N100", "Nok Renamed", "Nursing", "RN", "Surgery"},
				c.row,
			))), http.StatusForbidden, "forbidden")
			if after := s.qa032Snapshot(t); after != before {
				t.Errorf("a refused import changed the organisation: people or audit (%d → %d events)", before.audit, after.audit)
			}
		})
	}
	if p := s.personByStaffID(t, "I0001"); p.ID != icuNurse.ID || p.HomeUnitID != icu.ID || p.Name != "Icu Nurse" {
		t.Errorf("I0001 = %+v, want unchanged", p)
	}
	t.Run("AC-06/the Org Admin at the root reaches every unit", func(t *testing.T) {
		got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, qa032ImportPath, qa032Import(staffList(t,
			[]any{"I0001", "Icu Nurse", "Nursing", "RN", "Ward 5A"},
			[]any{"N200", "Root", "Nursing", "RN", s.org.Name},
		)), http.StatusOK))
		if got != (importResultBody{Created: 1, Updated: 1}) {
			t.Errorf("result = %+v", got)
		}
	})
}

// AC-06 (AC-58): an import touches only the caller's organisation: another
// organisation's people, memberships and audit log are left alone, and
// the caller's people.manage does not reach another organisation's host.
func TestAC06QAAnImportStaysInItsOrganisation(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	otherBefore := other.qa032Snapshot(t)
	got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, qa032ImportPath, qa032Import(staffList(t,
		[]any{"s0001", "Mine Renamed", "Nursing", "Senior RN", "Surgery"},
		[]any{"W0001", "W0001", "Nursing", "RN", "Ward 5A"},
	)), http.StatusOK))
	if got != (importResultBody{Updated: 1, Unchanged: 1}) {
		t.Errorf("result = %+v, want the caller's S0001 updated and W0001 unchanged", got)
	}
	if after := other.qa032Snapshot(t); after != otherBefore {
		t.Errorf("an import changed another organisation's people or audit log")
	}
	t.Run("AC-06/a session does not import at another organisation's host", func(t *testing.T) {
		c := *s.admin
		c.host = other.host
		resp := c.do(http.MethodPost, qa032ImportPath, qa032Import(staffList(t, []any{"Z0001", "Intruder", "Nursing", "RN", "Ward 5A"})))
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("status = %d %s, want 401", resp.StatusCode, readBody(t, resp))
		}
		if after := other.qa032Snapshot(t); after != otherBefore {
			t.Errorf("the other organisation changed")
		}
	})
}
