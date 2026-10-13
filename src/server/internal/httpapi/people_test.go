package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// staffList returns an .xlsx staff list: a header, then rows.
func staffList(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	all := append([][]any{{"Staff ID", "Name", "Track", "Rank", "Home unit"}}, rows...)
	for i, r := range all {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// personByStaffID returns the committed person whose staff ID is staffID.
func (f orgFixture) personByStaffID(t *testing.T, staffID string) people.Person {
	t.Helper()
	var p people.Person
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(context.Background(), "SELECT id::text FROM persons WHERE staff_id = $1", staffID).Scan(&id); err != nil {
			return err
		}
		var err error
		p, err = people.Get(context.Background(), tx, id)
		return err
	})
	return p
}

// AC-05: an Org Admin imports a staff list: each row creates or updates one
// person with exactly one home membership, and the result says how many.
func TestAC05AnOrgAdminImportsAStaffList(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	file := staffList(t,
		[]any{"N100", "Nok", "Nursing", "Senior RN", "Ward 5A"},
		[]any{"s0001", "Staff Renamed", "Nursing", "RN", s.org.Name + " / Surgery"},
		[]any{"A0001", "Admin", "Nursing", "RN", s.org.Name},
	)
	got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/import",
		map[string]any{"file": file}, http.StatusOK))
	if got != (importResultBody{Created: 1, Updated: 1, Unchanged: 1}) {
		t.Errorf("result = %+v, want 1 created, 1 updated, 1 unchanged", got)
	}
	nok := s.personByStaffID(t, "N100")
	if nok.Name != "Nok" || nok.RankID != s.track.Ranks[1].ID || nok.HomeUnitID != s.ward.ID {
		t.Errorf("N100 = %+v", nok)
	}
	if staff := s.personByStaffID(t, "S0001"); staff.Name != "Staff Renamed" || staff.HomeUnitID != s.surgery.ID {
		t.Errorf("S0001 = %+v, want renamed and at home in Surgery", staff)
	}
	t.Run("AC-50/every person created or changed is audited", func(t *testing.T) {
		created, updated := s.events(t, "person.created"), s.events(t, "person.updated")
		if len(created) != 1 || created[0].TargetID != nok.ID || created[0].After["staffId"] != "N100" || created[0].ActorPersonID != s.adminID {
			t.Errorf("person.created = %+v", created)
		}
		// S0001 moved from Ward 5A to Surgery: one event for each home.
		if len(updated) != 2 {
			t.Fatalf("person.updated = %+v, want one under each home", updated)
		}
		for _, u := range updated {
			if u.Before["name"] != "S0001" || u.After["name"] != "Staff Renamed" || u.After["homeUnitId"] != s.surgery.ID {
				t.Errorf("person.updated = %+v", u)
			}
		}
	})
	t.Run("AC-05/importing the same list again changes nothing", func(t *testing.T) {
		got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/import",
			map[string]any{"file": file}, http.StatusOK))
		if got != (importResultBody{Unchanged: 3}) {
			t.Errorf("again = %+v, want 3 unchanged", got)
		}
	})
}

// AC-05: a list with a problem imports nothing, and the refusal names every
// problem's line and column.
func TestAC05AListWithProblemsImportsNothing(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	before := s.auditCount(t)
	resp := s.admin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"N100", "Nok", "Nursing", "RN", "Ward 5A"},
		[]any{"N101", "Noi", "Pharmacy", "RN", "Ward 9"},
	)})
	e := expectError(t, resp, http.StatusUnprocessableEntity, "import_invalid")
	problems, _ := e.Params["problems"].([]any)
	if e.Params["count"] != float64(2) || len(problems) != 2 {
		t.Errorf("params = %+v, want the 2 problems of line 3", e.Params)
	}
	if first, _ := problems[0].(map[string]any); first["line"] != float64(3) || first["column"] != "track" || first["code"] != "track_unknown" {
		t.Errorf("first problem = %+v", problems[0])
	}
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		var n int
		err := tx.QueryRow(context.Background(), "SELECT count(*) FROM persons WHERE staff_id = 'N100'").Scan(&n)
		if n != 0 {
			t.Errorf("N100 was imported from a list with a problem")
		}
		return err
	})
	if n := s.auditCount(t); n != before {
		t.Errorf("a refused import wrote %d audit events", n-before)
	}
	for _, c := range []struct {
		name string
		file []byte
		code string
	}{
		{"AC-05/a file that is not a workbook", []byte("N100,Nok"), "import_unreadable"},
		{"AC-05/a list of no one", staffList(t), "import_empty"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": c.file}),
				http.StatusUnprocessableEntity, c.code)
		})
	}
}

// AC-06: people.manage held at a unit lets its holder import the people of
// that unit's subtree, and refuses a list that reaches beyond it.
func TestAC06AnImportIsCheckedAtEveryHomeUnit(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	// wardAdmin holds people.manage at Surgery.
	s.wardAdmin.mustDo(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"N100", "Nok", "Nursing", "RN", "Ward 5A"},
	)}, http.StatusOK)
	expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"N101", "Noi", "Nursing", "RN", "Ward 5A"},
		[]any{"N102", "Nan", "Nursing", "RN", s.org.Name},
	)}), http.StatusForbidden, "forbidden")
	// The admin is at home at the root, outside Surgery: changing them is
	// refused too.
	expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"A0001", "Admin", "Nursing", "RN", "Ward 5A"},
	)}), http.StatusForbidden, "forbidden")
}

// AC-58: a staff ID another organisation uses creates a person of the
// caller's organisation and leaves the other's alone.
func TestAC58AnImportStaysInItsOrganisation(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	olga := other.addPerson(t, "O0001", "Olga", other.ward.ID)
	got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"O0001", "Someone Else", "Nursing", "RN", "Ward 5A"},
	)}, http.StatusOK))
	if got.Created != 1 {
		t.Errorf("result = %+v, want O0001 created in the caller's organisation", got)
	}
	if o := other.personByStaffID(t, "O0001"); o.ID != olga.ID || o.Name != "Olga" {
		t.Errorf("the other organisation's O0001 = %+v, want Olga unchanged", o)
	}
}

// AC-05: an organisation of 5,000 staff imports its list in one request,
// whose body is larger than other routes take; a body over the import's
// limit is refused.
func TestAC05AListOf5000PeopleImportsInOneRequest(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	rows := make([][]any, 5000)
	for i := range rows {
		rows[i] = []any{fmt.Sprintf("N%04d", i), fmt.Sprintf("Nurse %d", i), "Nursing", "RN", "Ward 5A"}
	}
	file := staffList(t, rows...)
	if len(file)*4/3 <= maxBodyBytes {
		t.Fatalf("premise: the list is %d bytes, which other routes would take too", len(file))
	}
	got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/import",
		map[string]any{"file": file}, http.StatusOK))
	if got.Created != 5000 {
		t.Errorf("result = %+v, want 5,000 created", got)
	}
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": make([]byte, maxImportBytes)}),
		http.StatusRequestEntityTooLarge, "payload_too_large")
}

// AC-06: moving a person out of the caller's scope needs people.manage at
// the new home too.
func TestAC06AnImportIsCheckedAtANewHomeUnit(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	// S0001 is at home in Ward 5A, inside the ward admin's Surgery.
	before := s.auditCount(t)
	expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"S0001", "S0001", "Nursing", "RN", s.org.Name},
	)}), http.StatusForbidden, "forbidden")
	if p := s.personByStaffID(t, "S0001"); p.HomeUnitID != s.ward.ID {
		t.Errorf("S0001 = %+v, want still at home in Ward 5A", p)
	}
	if n := s.auditCount(t); n != before {
		t.Errorf("a refused import wrote %d audit events", n-before)
	}
}

// AC-05: a list with more problems than the answer holds says how many
// there were and lists the first maxProblems, in the file's order.
func TestAC05AnImportAnswersTheFirstProblems(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	rows := make([][]any, maxProblems+50)
	for i := range rows {
		rows[i] = []any{fmt.Sprintf("N%04d", i), "Nok", "Pharmacy", "RN", "Ward 5A"}
	}
	e := expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t, rows...)}),
		http.StatusUnprocessableEntity, "import_invalid")
	problems, _ := e.Params["problems"].([]any)
	if e.Params["count"] != float64(maxProblems+50) || len(problems) != maxProblems {
		t.Fatalf("count = %v, %d problems; want %d and %d", e.Params["count"], len(problems), maxProblems+50, maxProblems)
	}
	if last, _ := problems[maxProblems-1].(map[string]any); last["line"] != float64(maxProblems+1) {
		t.Errorf("last problem = %+v, want line %d", last, maxProblems+1)
	}
}

// AC-05 and AC-50: a person an import moves is audited under their new home
// unit and their old one, so both subtrees see the move; a person changed
// in place is audited once, and one left as they are, not at all.
func TestAC05AMoveIsAuditedUnderBothHomeUnits(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	s.admin.mustDo(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"S0001", "S0001", "Nursing", "RN", "Surgery"},
		[]any{"P0001", "Approver Renamed", "Nursing", "RN", "Ward 5A"},
		[]any{"X0001", "X0001", "Nursing", "RN", "Ward 5A"},
	)}, http.StatusOK)
	moved, renamed := s.personByStaffID(t, "S0001"), s.personByStaffID(t, "P0001")
	scopes := map[string][]string{}
	for _, u := range s.events(t, "person.updated") {
		scopes[u.TargetID] = append(scopes[u.TargetID], u.ScopeUnitID)
		if u.TargetID == moved.ID && (u.Before["homeUnitId"] != s.ward.ID || u.After["homeUnitId"] != s.surgery.ID) {
			t.Errorf("AC-05/the move's event = %+v", u)
		}
	}
	t.Run("AC-05/a move is audited under the new and the old home", func(t *testing.T) {
		got := scopes[moved.ID]
		slices.Sort(got)
		want := []string{s.surgery.ID, s.ward.ID}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("S0001's events are scoped to %v, want %v", got, want)
		}
	})
	t.Run("AC-05/a change in place is audited once", func(t *testing.T) {
		if got := scopes[renamed.ID]; !slices.Equal(got, []string{s.ward.ID}) {
			t.Errorf("P0001's events are scoped to %v, want only Ward 5A", got)
		}
	})
	t.Run("AC-05/an unchanged person is not audited", func(t *testing.T) {
		if got := scopes[s.personByStaffID(t, "X0001").ID]; len(got) != 0 {
			t.Errorf("X0001 has events scoped to %v", got)
		}
	})
}
