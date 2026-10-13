package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa047Path is the path of unit unitID's roster for month m.
func qa047Path(unitID string, m roster.Month) string {
	return "/api/v1/units/" + unitID + "/rosters/" + m.String()
}

// qa047Template downloads unit unitID's template for month m as c.
func qa047Template(t *testing.T, c *client, unitID string, m roster.Month) templateBody {
	t.Helper()
	return decodeBody[templateBody](t, c.mustDo(http.MethodGet, qa047Path(unitID, m)+"/template", nil, http.StatusOK))
}

// qa047Import previews file for unit unitID's roster of month m as c and,
// when apply, applies it with the preview's plan fingerprint. It returns
// the preview and, when applied, the apply's result.
func qa047Import(t *testing.T, c *client, unitID string, m roster.Month, file []byte, revision int, apply bool) (preview, applied rosterImportResultBody) {
	t.Helper()
	body := map[string]any{"file": file, "apply": false, "revision": revision}
	preview = decodeBody[rosterImportResultBody](t, c.mustDo(http.MethodPost, qa047Path(unitID, m)+"/import", body, http.StatusOK))
	if !apply {
		return preview, applied
	}
	body["apply"], body["planFingerprint"] = true, preview.PlanFingerprint
	applied = decodeBody[rosterImportResultBody](t, c.mustDo(http.MethodPost, qa047Path(unitID, m)+"/import", body, http.StatusOK))
	return preview, applied
}

// qa047Book opens a template file.
func qa047Book(t *testing.T, file []byte) *excelize.File {
	t.Helper()
	book, err := excelize.OpenReader(bytes.NewReader(file))
	if err != nil {
		t.Fatalf("the template is no workbook: %v", err)
	}
	t.Cleanup(func() { book.Close() })
	return book
}

// qa047Rows returns the Roster sheet's data rows by staff ID.
func qa047Rows(t *testing.T, file []byte) (header []string, rows map[string][]string, order []string) {
	t.Helper()
	all, err := qa047Book(t, file).GetRows("Roster")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("the Roster sheet is empty")
	}
	rows = map[string][]string{}
	for _, r := range all[1:] {
		if len(r) == 0 {
			continue
		}
		if _, dup := rows[r[0]]; dup {
			t.Errorf("staff ID %q is two rows", r[0])
		}
		rows[r[0]] = r
		order = append(order, r[0])
	}
	return all[0], rows, order
}

// qa047Cell returns cell i of row, "" beyond its end.
func qa047Cell(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

// qa047Months returns months from start on, one of each length of 28, 29,
// 30 and 31 days, the first of each found.
func qa047Months(start roster.Month) []roster.Month {
	seen := map[int]bool{}
	var out []roster.Month
	for m := start; len(out) < 4; m = m.Next() {
		if !seen[m.Days()] {
			seen[m.Days()] = true
			out = append(out, m)
		}
	}
	return out
}

// AC-13: who may download a unit's template — roster.manage at the unit or
// a unit above it, no one else.
func TestAC13QA047WhoMayDownloadTheTemplate(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	var bay org.Unit
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		bay, err = org.AddUnit(context.Background(), tx, r.ward.ID, "Bay 1")
		return err
	})
	surgeryManager := r.addPerson(t, "R0002", "Sam", r.surgery.ID)
	r.assign(t, surgeryManager.ID, r.surgery.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
	sam := r.signedIn(t, surgeryManager)
	path := qa047Path(r.ward.ID, r.month) + "/template"
	t.Run("AC-13/no session is 401", func(t *testing.T) {
		expectError(t, r.client(t).do(http.MethodGet, path, nil), http.StatusUnauthorized, "no_session")
	})
	for name, c := range map[string]*client{
		"Staff at the ward":   r.staff,
		"no role":             r.nobody,
		"Approver at Surgery": r.approver,
		"roster.view and people.manage but no manage": r.wardAdmin,
	} {
		t.Run("AC-13/"+name+" is 403", func(t *testing.T) {
			expectError(t, c.do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
		})
	}
	t.Run("AC-13/the ward's Roster Manager cannot download the parent unit's", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodGet, qa047Path(r.surgery.ID, r.month)+"/template", nil), http.StatusForbidden, "forbidden")
	})
	before := r.auditCount(t)
	for name, c := range map[string]*client{
		"the ward's Roster Manager": r.manager,
		"Surgery's Roster Manager":  sam,
		"the Org Admin":             r.admin,
	} {
		t.Run("AC-13/"+name+" downloads it", func(t *testing.T) {
			got := qa047Template(t, c, r.ward.ID, r.month)
			if len(got.File) == 0 || got.FileName == "" {
				t.Errorf("template = %q, %d bytes", got.FileName, len(got.File))
			}
		})
	}
	t.Run("AC-13/the ward's Roster Manager downloads a unit below the ward's", func(t *testing.T) {
		got := qa047Template(t, r.manager, bay.ID, r.month)
		if got.FileName != "Bay 1 "+r.month.String()+".xlsx" {
			t.Errorf("fileName = %q", got.FileName)
		}
	})
	t.Run("AC-13/a download changes nothing", func(t *testing.T) {
		if n := r.auditCount(t); n != before {
			t.Errorf("audit events %d → %d after downloads", before, n)
		}
		if got := r.getRoster(t, r.manager); got.Status != "none" {
			t.Errorf("roster after downloads = %+v, want none", got.Status)
		}
	})
}

// AC-13 and open question 8: the rows are the unit's active direct
// members, home or secondary, each once, and no one else.
func TestAC13QA047TheRowsAreTheActiveDirectMembers(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	ctx := context.Background()
	var bay org.Unit
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		bay, err = org.AddUnit(ctx, tx, r.ward.ID, "Bay 1")
		return err
	})
	below := r.addPerson(t, "B0001", "Below", bay.ID)
	visitor := r.addPerson(t, "V0001", "Visitor", r.surgery.ID)
	both := r.addPerson(t, "D0001", "Dual", r.ward.ID)
	gone := r.addPerson(t, "G0001", "Gone", r.ward.ID)
	goneVisitor := r.addPerson(t, "G0002", "Gone Visitor", r.surgery.ID)
	thai := r.addPerson(t, "พย001", "สมศรี ใจดี", r.ward.ID)
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		if err := people.AddSecondary(ctx, tx, visitor.ID, r.ward.ID); err != nil {
			return err
		}
		if err := people.AddSecondary(ctx, tx, both.ID, bay.ID); err != nil {
			return err
		}
		if err := people.AddSecondary(ctx, tx, goneVisitor.ID, r.ward.ID); err != nil {
			return err
		}
		if _, err := people.SetActive(ctx, tx, gone.ID, false); err != nil {
			return err
		}
		_, err := people.SetActive(ctx, tx, goneVisitor.ID, false)
		return err
	})

	tmpl := qa047Template(t, r.manager, r.ward.ID, r.month)
	header, rows, order := qa047Rows(t, tmpl.File)
	want := []string{"D0001", "N0001", "N0002", "P0001", "R0001", "S0001", "V0001", "W0001", "X0001", "พย001"}
	got := slices.Sorted(slices.Values(order))
	t.Run("AC-13/exactly the active direct members, each once", func(t *testing.T) {
		if !slices.Equal(got, want) || len(order) != len(want) {
			t.Errorf("rows = %q, want %q", got, want)
		}
	})
	t.Run("AC-13/a member of a unit below, of the unit above, a former member and a former secondary member are no rows", func(t *testing.T) {
		for _, id := range []string{below.StaffID, "N0003", "A0001", "G0001", "G0002"} {
			if _, ok := rows[id]; ok {
				t.Errorf("%s is a row: %q", id, rows[id])
			}
		}
	})
	t.Run("AC-13/the header is staff ID, name and every day of the month", func(t *testing.T) {
		if len(header) != 2+r.month.Days() || header[0] != "Staff ID" || header[1] != "Name" {
			t.Fatalf("header = %q", header)
		}
		for d := 1; d <= r.month.Days(); d++ {
			if header[1+d] != strconv.Itoa(d) {
				t.Errorf("header column %d = %q, want %d", 1+d, header[1+d], d)
			}
		}
	})
	t.Run("AC-13/each row carries its person's name", func(t *testing.T) {
		if qa047Cell(rows["พย001"], 1) != thai.Name || qa047Cell(rows["V0001"], 1) != "Visitor" || qa047Cell(rows["N0001"], 1) != "Ann" {
			t.Errorf("rows = %q", rows)
		}
	})
	t.Run("AC-13/the template of this staff re-imports with no problems", func(t *testing.T) {
		preview, _ := qa047Import(t, r.manager, r.ward.ID, r.month, tmpl.File, 0, false)
		if preview.ProblemCount != 0 || preview.AddedCount != 0 || preview.RemovedCount != 0 {
			t.Errorf("preview = %+v", preview)
		}
	})
}

// AC-13: the Codes sheet lists the codes usable at the unit — the
// organisation's, the unit's and those of units above it — with their
// label, track and times, and no other unit's or organisation's.
func TestAC13QA047TheCodesSheetListsTheCodesUsableAtTheUnit(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	ctx := context.Background()
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		bay, err := org.AddUnit(ctx, tx, r.ward.ID, "Bay 1")
		if err != nil {
			return err
		}
		ward5B, err := org.AddUnit(ctx, tx, r.surgery.ID, "Ward 5B")
		if err != nil {
			return err
		}
		for _, f := range []shifttype.Fields{
			{Code: "บ", Label: "Surgery evening", Start: 16 * 60, Length: 8 * 60, Colour: "#ff8800", TrackID: r.track.ID, UnitID: r.surgery.ID},
			{Code: "ว", Label: "Ward long day", Start: 7*60 + 30, Length: 12 * 60, Colour: "#00ffff", TrackID: r.track.ID, UnitID: r.ward.ID},
			{Code: "ก", Label: "Bay only", Start: 9 * 60, Length: 4 * 60, Colour: "#ff00ff", TrackID: r.track.ID, UnitID: bay.ID},
			{Code: "ฉ", Label: "Ward 5B only", Start: 9 * 60, Length: 4 * 60, Colour: "#ff0000", TrackID: r.track.ID, UnitID: ward5B.ID},
		} {
			if _, err := shifttype.Create(ctx, tx, f); err != nil {
				return err
			}
		}
		return nil
	})
	testdb.InOrg(t, other.pool, other.org.ID, func(tx pgx.Tx) error {
		_, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ข", Label: "Theirs", Start: 6 * 60, Length: 6 * 60,
			Colour: "#123456", TrackID: other.track.ID})
		return err
	})
	tmpl := qa047Template(t, r.manager, r.ward.ID, r.month)
	book := qa047Book(t, tmpl.File)
	if sheets := book.GetSheetList(); !slices.Contains(sheets, "Codes") || len(sheets) == 0 || sheets[0] != "Roster" {
		t.Fatalf("sheets = %q, want Roster first and Codes", sheets)
	}
	all, err := book.GetRows("Codes")
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string][]string{}
	var codes []string
	for _, row := range all[1:] {
		byCode[row[0]] = row
		codes = append(codes, row[0])
	}
	slices.Sort(codes)
	t.Run("AC-13/the organisation's, Surgery's and the ward's codes, and no other", func(t *testing.T) {
		if want := []string{"ช", "ด", "บ", "ว"}; !slices.Equal(codes, want) {
			t.Errorf("codes = %q, want %q (not Bay 1's ก, Ward 5B's ฉ or the other organisation's ข)", codes, want)
		}
	})
	t.Run("AC-13/each code with its label, track and times", func(t *testing.T) {
		if got := all[0]; len(got) < 5 || got[0] != "Code" {
			t.Errorf("Codes header = %q", got)
		}
		for code, want := range map[string][]string{
			"ช": {"ช", "Morning", "Nursing", "08:00", "16:00"},
			"ด": {"ด", "Night", "Nursing", "20:00", "08:00"},
			"ว": {"ว", "Ward long day", "Nursing", "07:30", "19:30"},
		} {
			if got := byCode[code]; !slices.Equal(got, want) {
				t.Errorf("code %s = %q, want %q", code, got, want)
			}
		}
	})
	t.Run("AC-13/a unit below the ward sees the ward's codes and its own", func(t *testing.T) {
		var bayID string
		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT id::text FROM units WHERE name = 'Bay 1'`).Scan(&bayID)
		})
		rows, err := qa047Book(t, qa047Template(t, r.manager, bayID, r.month).File).GetRows("Codes")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range rows[1:] {
			got = append(got, row[0])
		}
		slices.Sort(got)
		if want := []string{"ก", "ช", "ด", "บ", "ว"}; !slices.Equal(got, want) {
			t.Errorf("Bay 1's codes = %q, want %q", got, want)
		}
	})
}

// AC-13: a template downloaded and imported unchanged previews with no
// problems and no changes, and applies with its plan fingerprint as no
// change — in months of 28 to 31 days, with staff IDs with leading zeros
// and letters and Thai codes, of home and secondary members.
func TestAC13QA047AnUnchangedTemplateRoundTrips(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	ctx := context.Background()
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		if _, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "บ", Label: "Evening", Start: 16 * 60, Length: 8 * 60,
			Colour: "#ff8800", TrackID: r.track.ID, UnitID: r.surgery.ID}); err != nil {
			return err
		}
		_, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "บด", Label: "Ward twilight", Start: 12 * 60, Length: 4 * 60,
			Colour: "#00ffff", TrackID: r.track.ID, UnitID: r.ward.ID})
		return err
	})
	ids := []string{"00123", "0012-3", "1E5", "AB12c", "007", "พย001"}
	for _, id := range ids {
		r.addPerson(t, id, "Person "+id, r.ward.ID)
	}
	visitor := r.addPerson(t, "000V9", "Visitor", r.surgery.ID)
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		return people.AddSecondary(ctx, tx, visitor.ID, r.ward.ID)
	})
	months := qa047Months(r.month)
	var lengths []int
	for _, m := range months {
		lengths = append(lengths, m.Days())
	}
	if slices.Sort(lengths); !slices.Equal(lengths, []int{28, 29, 30, 31}) {
		t.Fatalf("months found = %v", lengths)
	}
	for _, m := range months {
		t.Run("AC-13/a month of "+strconv.Itoa(m.Days())+" days", func(t *testing.T) {
			last := m.Days()
			lines := []rosterLine{
				{"00123", map[int]string{1: "ช", last: "ช ด"}},
				{"0012-3", map[int]string{2: "ด", 28: "บ"}},
				{"1E5", map[int]string{3: "บด", last - 1: "ช"}},
				{"AB12c", map[int]string{4: "ช บ"}},
				{"007", map[int]string{last: "บ"}},
				{"พย001", map[int]string{5: "ด", 27: "ช"}},
				{"000V9", map[int]string{6: "ช", 26: "บด"}},
			}
			wantShifts := 0
			for _, l := range lines {
				for _, codes := range l.days {
					wantShifts += len(bytes.Fields([]byte(codes)))
				}
			}
			_, first := qa047Import(t, r.manager, r.ward.ID, m, rosterFile(t, last, lines...), 0, true)
			if !first.Applied || first.ProblemCount != 0 || first.AddedCount != wantShifts {
				t.Fatalf("the first import = %+v, want %d shifts added, no problems", first, wantShifts)
			}
			tmpl := qa047Template(t, r.manager, r.ward.ID, m)
			if tmpl.FileName != "Ward 5A "+m.String()+".xlsx" {
				t.Errorf("fileName = %q", tmpl.FileName)
			}
			header, rows, _ := qa047Rows(t, tmpl.File)
			if len(header) != 2+last || header[len(header)-1] != strconv.Itoa(last) {
				t.Errorf("header = %q, want days 1 to %d", header, last)
			}
			for _, l := range lines {
				row, ok := rows[l.staffID]
				if !ok {
					t.Errorf("no row for %q", l.staffID)
					continue
				}
				for d := 1; d <= last; d++ {
					got := bytes.Fields([]byte(qa047Cell(row, 1+d)))
					want := bytes.Fields([]byte(l.days[d]))
					if !slices.EqualFunc(got, want, bytes.Equal) && !sameCodes(got, want) {
						t.Errorf("%s day %d = %q, want %q", l.staffID, d, qa047Cell(row, 1+d), l.days[d])
					}
				}
			}
			preview, applied := qa047Import(t, r.manager, r.ward.ID, m, tmpl.File, first.Revision, true)
			if preview.ProblemCount != 0 || preview.AddedCount != 0 || preview.RemovedCount != 0 || preview.ConflictCount != 0 ||
				preview.Kept != wantShifts || preview.PlanFingerprint == "" {
				t.Errorf("the unchanged template's preview = %+v, want %d kept and nothing else", preview, wantShifts)
			}
			if !applied.Applied || applied.ProblemCount != 0 || applied.AddedCount != 0 || applied.RemovedCount != 0 || applied.Kept != wantShifts {
				t.Errorf("the unchanged template applied = %+v", applied)
			}
			again, _ := qa047Import(t, r.manager, r.ward.ID, m, qa047Template(t, r.manager, r.ward.ID, m).File, applied.Revision, false)
			if again.ProblemCount != 0 || again.AddedCount != 0 || again.RemovedCount != 0 || again.Kept != wantShifts {
				t.Errorf("the next template's preview = %+v", again)
			}
		})
	}
}

// sameCodes reports whether two cells hold the same codes in any order.
func sameCodes(a, b [][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := make([]string, len(a)), make([]string, len(b))
	for i := range a {
		x[i], y[i] = string(a[i]), string(b[i])
	}
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// AC-13 and AC-58: another organisation's units read as missing, and its
// people, codes and shifts are not in a template.
func TestAC13QA047AnotherOrganisationsDataIsNotInTheTemplate(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	ctx := context.Background()
	other.addPerson(t, "Q0001", "Theirs", other.ward.ID)
	testdb.InOrg(t, other.pool, other.org.ID, func(tx pgx.Tx) error {
		_, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ข", Label: "Theirs", Start: 6 * 60, Length: 6 * 60,
			Colour: "#123456", TrackID: other.track.ID})
		return err
	})
	_, theirs := qa047Import(t, other.manager, other.ward.ID, other.month,
		rosterFile(t, other.month.Days(), rosterLine{"N0001", map[int]string{1: "ช", 2: "ข"}}, rosterLine{"Q0001", map[int]string{3: "ด"}}), 0, true)
	if !theirs.Applied || theirs.AddedCount != 3 {
		t.Fatalf("their import = %+v", theirs)
	}
	t.Run("AC-58/their unit is not found by our Org Admin or Roster Manager", func(t *testing.T) {
		expectError(t, r.admin.do(http.MethodGet, qa047Path(other.ward.ID, r.month)+"/template", nil), http.StatusNotFound, "not_found")
		expectError(t, r.manager.do(http.MethodGet, qa047Path(other.ward.ID, r.month)+"/template", nil), http.StatusNotFound, "not_found")
	})
	t.Run("AC-58/our unit is not found by their Org Admin", func(t *testing.T) {
		expectError(t, other.admin.do(http.MethodGet, qa047Path(r.ward.ID, r.month)+"/template", nil), http.StatusNotFound, "not_found")
	})
	tmpl := qa047Template(t, r.manager, r.ward.ID, r.month)
	_, rows, _ := qa047Rows(t, tmpl.File)
	t.Run("AC-58/their people are no rows and their shifts no codes", func(t *testing.T) {
		if _, ok := rows["Q0001"]; ok {
			t.Errorf("their Q0001 is a row")
		}
		for id, row := range rows {
			for d := 2; d < len(row); d++ {
				if row[d] != "" {
					t.Errorf("%s day %d = %q, want empty: our month has no roster", id, d-1, row[d])
				}
			}
		}
	})
	t.Run("AC-58/their codes are not on the Codes sheet", func(t *testing.T) {
		codes, err := qa047Book(t, tmpl.File).GetRows("Codes")
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range codes[1:] {
			if row[0] == "ข" {
				t.Errorf("their code ข is listed: %q", row)
			}
		}
	})
}

// AC-13: the file name is the unit's name and the month, .xlsx, with any
// character a file name cannot hold replaced.
func TestAC13QA047TheTemplatesFileName(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	var odd org.Unit
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		odd, err = org.AddUnit(context.Background(), tx, r.surgery.ID, `หอ 5/ข: "ICU"`)
		return err
	})
	later := r.month.Next().Next()
	for name, c := range map[string]struct {
		unit string
		m    roster.Month
		want string
	}{
		"AC-13/the ward and the month":                     {r.ward.ID, r.month, "Ward 5A " + r.month.String() + ".xlsx"},
		"AC-13/another month names that month":             {r.ward.ID, later, "Ward 5A " + later.String() + ".xlsx"},
		"AC-13/a Thai name with / : and quotes is cleaned": {odd.ID, r.month, `หอ 5-ข- -ICU- ` + r.month.String() + ".xlsx"},
	} {
		t.Run(name, func(t *testing.T) {
			got := qa047Template(t, r.admin, c.unit, c.m)
			if got.FileName != c.want {
				t.Errorf("fileName = %q, want %q", got.FileName, c.want)
			}
			qa047Book(t, got.File)
		})
	}
}
