package httpapi_test

// QA acceptance tests for VEIN-046 (AC-13: a roster import that reports
// every problem by line and column and saves what it previewed; AC-16: a
// re-import after publishing never changes a traded shift or a vacancy),
// black-box through the exported server over real HTTP, with workbooks
// built here.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa046Change is a shift an import adds or removes, as it answers it.
type qa046Change struct {
	Date        string `json:"date"`
	ShiftTypeID string `json:"shiftTypeId"`
	HolderID    string `json:"holderId"`
	StartsAt    string `json:"startsAt"`
	EndsAt      string `json:"endsAt"`
}

// qa046Problem is one problem of an import.
type qa046Problem struct {
	Line   int    `json:"line"`
	Column string `json:"column"`
	Day    int    `json:"day"`
	Code   string `json:"code"`
}

// qa046Conflict is a protected shift an import reports.
type qa046Conflict struct {
	ID       string `json:"id"`
	Date     string `json:"date"`
	HolderID string `json:"holderId"`
	Traded   bool   `json:"traded"`
}

// qa046Result is what POST .../import answers.
type qa046Result struct {
	Applied      bool           `json:"applied"`
	Status       string         `json:"status"`
	Revision     int            `json:"revision"`
	AddedCount   int            `json:"addedCount"`
	RemovedCount int            `json:"removedCount"`
	Kept         int            `json:"kept"`
	Added        []qa046Change  `json:"added"`
	Removed      []qa046Change  `json:"removed"`
	ProblemCount int            `json:"problemCount"`
	Problems     []qa046Problem `json:"problems"`
	// ConflictCount and PlanFingerprint are round 2's.
	ConflictCount   int             `json:"conflictCount"`
	Conflicts       []qa046Conflict `json:"conflicts"`
	PlanFingerprint string          `json:"planFingerprint"`
}

// qa046Line is one person's row of a roster file: the staff ID cell and
// the codes by day.
type qa046Line struct {
	staffID string
	days    map[int]string
}

// qa046Workbook returns an .xlsx whose first sheet holds rows from A1.
func qa046Workbook(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, r := range rows {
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

// qa046Header is a template header for a month of days days.
func qa046Header(days int) []any {
	h := []any{"Staff ID", "Name"}
	for d := 1; d <= days; d++ {
		h = append(h, d)
	}
	return h
}

// qa046File is a roster template for a month of days days with lines.
func qa046File(t *testing.T, days int, lines ...qa046Line) []byte {
	t.Helper()
	rows := [][]any{qa046Header(days)}
	for _, l := range lines {
		row := make([]any, 2+32) // day 32 is column AH, past the template
		row[0], row[1] = l.staffID, "someone"
		for d, codes := range l.days {
			row[1+d] = codes
		}
		rows = append(rows, row)
	}
	return qa046Workbook(t, rows...)
}

// qa046AnyPrint is a plan fingerprint no preview answered, for applies
// refused before the fingerprint is compared.
const qa046AnyPrint = "qa-not-a-preview"

// qa046Body is an import's JSON body; an apply carries fingerprint.
func qa046Body(file []byte, apply bool, revision int, fingerprint string) string {
	m := map[string]any{"file": base64.StdEncoding.EncodeToString(file), "apply": apply, "revision": revision}
	if apply {
		m["planFingerprint"] = fingerprint
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// qa046Path is the import route of unit unitID's roster for month m.
func qa046Path(unitID string, m roster.Month) string { return rosterURL(unitID, m) + "/import" }

// importAs sends file to unit unitID's roster for month m as token; an
// apply carries a fingerprint no preview answered, so use it only for
// applies refused before the plan is compared.
func (w rosterWorld) importAs(token, unitID string, m roster.Month, file []byte, apply bool, revision int) (*http.Response, string) {
	w.t.Helper()
	return w.do(http.MethodPost, qa046Path(unitID, m), qa046Body(file, apply, revision, qa046AnyPrint), token)
}

// applyAs applies file to unit unitID's roster for month m as token with
// preview's revision and plan fingerprint.
func (w rosterWorld) applyAs(token, unitID string, m roster.Month, file []byte, preview qa046Result) (*http.Response, string) {
	w.t.Helper()
	return w.do(http.MethodPost, qa046Path(unitID, m), qa046Body(file, true, preview.Revision, preview.PlanFingerprint), token)
}

// applyOK applies file to Ward 5A's roster for the month as the manager
// with preview's revision and fingerprint, failing the test unless it
// answers 200.
func (w rosterWorld) applyOK(file []byte, preview qa046Result) qa046Result {
	w.t.Helper()
	resp, body := w.applyAs(w.mgr, w.ward.ID, w.month, file, preview)
	return qa033Decode[qa046Result](w.t, resp, body, http.StatusOK)
}

// importOK previews file in Ward 5A's roster for the month as the manager,
// and with apply, then applies it with that preview's fingerprint at
// revision; it fails the test unless each answers 200.
func (w rosterWorld) importOK(file []byte, apply bool, revision int) qa046Result {
	w.t.Helper()
	resp, body := w.importAs(w.mgr, w.ward.ID, w.month, file, false, revision)
	preview := qa033Decode[qa046Result](w.t, resp, body, http.StatusOK)
	if !apply {
		return preview
	}
	preview.Revision = revision
	return w.applyOK(file, preview)
}

// qa046Error decodes an error answer's code and params.
func qa046Error(t *testing.T, resp *http.Response, body string, status int, code string) map[string]any {
	t.Helper()
	qaWant(t, resp, body, status, code)
	var e struct {
		Error struct {
			Params map[string]any `json:"params"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &e); err != nil {
		t.Fatal(err)
	}
	return e.Error.Params
}

// qa046Instant parses an RFC 3339 time.
func qa046Instant(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

// qa046Key is a shift's date, type, holder and instants, for comparing.
func qa046Key(t *testing.T, date, typeID, holderID, starts, ends string) string {
	t.Helper()
	return strings.ToLower(fmt.Sprintf("%s|%s|%s|%s|%s", date, typeID, holderID,
		qa046Instant(t, starts).UTC().Format(time.RFC3339), qa046Instant(t, ends).UTC().Format(time.RFC3339)))
}

// qa046Server starts a server and a roster world on it.
func qa046Server(t *testing.T) rosterWorld {
	t.Helper()
	pool, url := newRBACServer(t)
	return newRosterWorld(t, newRBACOrg(t, pool, url))
}

// AC-13: what an applied import saves is exactly what its preview showed,
// the preview writes and records nothing, and the problems are the same
// both times.
func TestAC13AnAppliedImportSavesExactlyWhatItsPreviewShowedOverHTTP(t *testing.T) {
	w := qa046Server(t)
	file := qa046File(t, w.month.Days(),
		qa046Line{w.ann.StaffID, map[int]string{1: "M", 2: "N", 4: "M N", 5: "Q", 7: "M M"}},
		qa046Line{w.cat.StaffID, map[int]string{1: "M", 3: "N", 6: "M N E M"}},
		qa046Line{"Q9999", map[int]string{1: "M"}},
		qa046Line{w.med.StaffID, map[int]string{1: "M"}},
		qa046Line{"", map[int]string{2: "M"}},
	)
	wantProblems := []qa046Problem{
		{Line: 2, Column: "G", Day: 5, Code: "code_unknown"},
		{Line: 2, Column: "I", Day: 7, Code: "shift_overlap"},
		{Line: 3, Column: "H", Day: 6, Code: "too_many_codes"},
		{Line: 4, Column: "A", Code: "staff_id_unknown"},
		{Line: 5, Column: "A", Code: "not_member"},
		{Line: 6, Column: "A", Code: "staff_id_missing"},
	}
	before := w.auditCount()
	preview := w.importOK(file, false, 0)
	if preview.Applied || preview.Status != "none" || preview.Revision != 0 || preview.AddedCount != 7 || len(preview.Added) != 7 ||
		preview.Kept != 0 || preview.RemovedCount != 0 || len(preview.Conflicts) != 0 {
		t.Fatalf("preview = %+v", preview)
	}
	t.Run("AC-13/every problem names its line and column", func(t *testing.T) {
		if preview.ProblemCount != len(wantProblems) || !slices.Equal(preview.Problems, wantProblems) {
			t.Errorf("problems = %+v (%d),\nwant %+v", preview.Problems, preview.ProblemCount, wantProblems)
		}
	})
	t.Run("AC-13/a preview writes and records nothing", func(t *testing.T) {
		if got := w.roster(w.mgr, w.ward.ID, w.month); got.Status != "none" || len(got.Shifts) != 0 {
			t.Errorf("roster after a preview = %+v", got)
		}
		if n := w.auditCount(); n != before {
			t.Errorf("audit events %d → %d after a preview", before, n)
		}
	})
	applied := w.applyOK(file, preview)
	if !applied.Applied || applied.Status != "draft" || applied.AddedCount != preview.AddedCount ||
		!slices.Equal(applied.Problems, preview.Problems) || applied.ProblemCount != preview.ProblemCount {
		t.Fatalf("applied = %+v,\npreview %+v", applied, preview)
	}
	saved := w.roster(w.mgr, w.ward.ID, w.month)
	t.Run("AC-13/the Draft holds exactly the previewed shifts", func(t *testing.T) {
		var want, got []string
		for _, a := range preview.Added {
			want = append(want, qa046Key(t, a.Date, a.ShiftTypeID, a.HolderID, a.StartsAt, a.EndsAt))
		}
		for _, s := range saved.Shifts {
			got = append(got, qa046Key(t, s.Date, s.ShiftTypeID, s.HolderID, s.StartsAt, s.EndsAt))
		}
		slices.Sort(want)
		slices.Sort(got)
		if saved.Status != "draft" || saved.Revision != applied.Revision || !slices.Equal(got, want) {
			t.Errorf("roster %s rev %d = %v,\nwant (rev %d) %v", saved.Status, saved.Revision, got, applied.Revision, want)
		}
	})
	t.Run("AC-13/the import is audited: roster.created, one shift.created per shift, one roster.imported", func(t *testing.T) {
		if evs := w.events("roster.created"); len(evs) != 1 || evs[0].TargetID != saved.ID || evs[0].ScopeID != w.ward.ID ||
			evs[0].ActorID != w.mgrID {
			t.Errorf("roster.created = %+v", evs)
		}
		created := w.events("shift.created")
		var ids, want []string
		for _, e := range created {
			if e.ActorID != w.mgrID || e.ScopeID != w.ward.ID || e.TargetType != "shift" {
				t.Errorf("shift.created = %+v", e)
			}
			ids = append(ids, e.TargetID)
		}
		for _, s := range saved.Shifts {
			want = append(want, s.ID)
		}
		slices.Sort(ids)
		slices.Sort(want)
		if !slices.Equal(ids, want) {
			t.Errorf("shift.created targets %v, want the saved shifts %v", ids, want)
		}
		imported := w.events("roster.imported")
		if len(imported) != 1 || imported[0].TargetID != saved.ID || imported[0].ScopeID != w.ward.ID ||
			imported[0].After["added"] != "7" || imported[0].After["removed"] != "0" || imported[0].After["kept"] != "0" {
			t.Errorf("roster.imported = %+v", imported)
		}
		if n := w.auditCount(); n != before+1+7+1 {
			t.Errorf("audit events %d → %d, want %d more", before, n, 9)
		}
	})
}

// AC-13: a header that does not number the month's days is refused with
// the column at fault and what it should hold, and the problems beyond the
// first 200 are counted.
func TestAC13ABadHeaderNamesItsColumnOverHTTP(t *testing.T) {
	w := qa046Server(t)
	days := w.month.Days()
	line := []any{w.ann.StaffID, "Ann", "M"}
	col := func(n int) string { c, _ := excelize.ColumnNumberToName(n); return c }
	wrongDay := qa046Header(days)
	wrongDay[4] = 4 // E1 should be 3
	noFirst := qa046Header(days)
	noFirst[2] = "" // C1 should be 1
	for _, c := range []struct {
		name   string
		header []any
		column string
		want   float64
	}{
		{"AC-13/a day numbered wrong", wrongDay, "E", 3},
		{"AC-13/the first day missing", noFirst, "C", 1},
		{"AC-13/a day too many", qa046Header(days + 1), col(3 + days), 0},
		{"AC-13/a day too few", qa046Header(days - 1), col(2 + days), float64(days)},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, apply := range []bool{false, true} {
				resp, body := w.importAs(w.mgr, w.ward.ID, w.month, qa046Workbook(t, c.header, line), apply, 0)
				p := qa046Error(t, resp, body, http.StatusUnprocessableEntity, "roster_header_invalid")
				if p["column"] != c.column || p["want"] != c.want {
					t.Errorf("params = %v, want column %s want %v", p, c.column, c.want)
				}
			}
		})
	}
	if got := w.roster(w.mgr, w.ward.ID, w.month); got.Status != "none" {
		t.Errorf("roster = %+v, want none", got)
	}
	t.Run("AC-13/201 problems are counted, and the first 200 listed by line and column", func(t *testing.T) {
		lines := make([]qa046Line, 201)
		for i := range lines {
			lines[i] = qa046Line{fmt.Sprintf("Q%04d", i+1), map[int]string{1: "M"}}
		}
		got := w.importOK(qa046File(t, days, lines...), false, 0)
		if got.ProblemCount != 201 || len(got.Problems) != 200 {
			t.Fatalf("problems %d listed of %d, want 200 of 201", len(got.Problems), got.ProblemCount)
		}
		for i, p := range got.Problems {
			if p != (qa046Problem{Line: i + 2, Column: "A", Code: "staff_id_unknown"}) {
				t.Errorf("problem %d = %+v", i, p)
			}
		}
	})
}

// AC-13: a day past a short month's last day is reported in its own
// column.
func TestAC13ADayPastAShortMonthIsReportedByColumnOverHTTP(t *testing.T) {
	w := qa046Server(t)
	short := w.month
	for short.Days() == 31 {
		short = short.Next()
	}
	file := qa046File(t, short.Days(), qa046Line{w.ann.StaffID, map[int]string{1: "M", 31: "M"}})
	resp, body := w.importAs(w.mgr, w.ward.ID, short, file, false, 0)
	got := qa033Decode[qa046Result](t, resp, body, http.StatusOK)
	want := []qa046Problem{{Line: 2, Column: "AG", Day: 31, Code: "day_outside_month"}}
	if got.AddedCount != 1 || !slices.Equal(got.Problems, want) {
		t.Errorf("result = %+v, want one added and %+v", got, want)
	}
}

// AC-13 and AC-58: only a holder of roster.manage at the unit or above it
// may import; anyone else is refused 403 whatever the file, the month or
// the header, so the file's outcome is never told to them.
func TestAC13OnlyARosterManagerOfTheUnitMayImportOverHTTP(t *testing.T) {
	w := qa046Server(t)
	days := w.month.Days()
	good := qa046File(t, days, qa046Line{w.ann.StaffID, map[int]string{1: "M"}})
	_, staff := w.with("Staff", w.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	_, approver := w.with("Approver", w.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
	_, medMgr := w.with("Medicine manager", w.medicine.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
	_, nobody := w.with("Nobody", w.ward.ID, rbac.RoleRef{Builtin: rbac.RuleOverride})
	viewer := w.role("Viewer", rbac.ViewRoster, rbac.Trade, rbac.ApproveTrade, rbac.ManagePeople)
	_, viewerTok := w.with("Viewer", w.org.RootUnitID, rbac.RoleRef{CustomID: viewer})
	files := []struct {
		name string
		file []byte
	}{
		{"a roster", good},
		{"bytes that are not a workbook", []byte("Staff ID,Name,1\nZ0001,Ann,M\n")},
		{"an empty file", []byte{}},
		{"a header alone", qa046File(t, days)},
		{"another month's header", qa046File(t, days+1, qa046Line{w.ann.StaffID, map[int]string{1: "M"}})},
	}
	before := w.auditCount()
	for _, c := range []struct{ name, token string }{
		{"Staff of the ward", staff}, {"an Approver above it", approver}, {"a Roster Manager of Medicine", medMgr},
		{"someone with no roster role", nobody}, {"a holder of every other permission", viewerTok},
	} {
		for _, f := range files {
			t.Run("AC-13/"+c.name+" is refused, sending "+f.name, func(t *testing.T) {
				for _, apply := range []bool{false, true} {
					resp, body := w.importAs(c.token, w.ward.ID, w.month, f.file, apply, 0)
					qaWant(t, resp, body, http.StatusForbidden, "forbidden")
				}
				resp, body := w.do(http.MethodPost, "/api/v1/units/"+w.ward.ID+"/rosters/"+w.month.String()[:4]+"-13/import",
					qa046Body(f.file, false, 0, ""), c.token)
				qaWant(t, resp, body, http.StatusForbidden, "forbidden")
			})
		}
	}
	t.Run("AC-13/a Roster Manager of the ward is refused at Medicine, whatever the file", func(t *testing.T) {
		for _, f := range files {
			resp, body := w.importAs(w.mgr, w.medicine.ID, w.month, f.file, true, 0)
			qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		}
	})
	if n := w.auditCount(); n != before {
		t.Errorf("audit events %d → %d after refused imports", before, n)
	}
	for _, r := range []struct{ unit, token string }{{w.ward.ID, w.mgr}, {w.medicine.ID, medMgr}} {
		if got := w.roster(r.token, r.unit, w.month); got.Status != "none" {
			t.Errorf("roster of %s = %+v, want none", r.unit, got)
		}
	}
	t.Run("AC-13/the refusals the manager gets are the file's own", func(t *testing.T) {
		for _, c := range []struct {
			file []byte
			code string
		}{{files[1].file, "import_unreadable"}, {files[2].file, "import_unreadable"}, {files[3].file, "import_empty"},
			{files[4].file, "roster_header_invalid"}} {
			resp, body := w.importAs(w.mgr, w.ward.ID, w.month, c.file, false, 0)
			qaWant(t, resp, body, http.StatusUnprocessableEntity, c.code)
		}
	})
	t.Run("AC-13/a Roster Manager above the ward, and an Org Admin, may import it", func(t *testing.T) {
		_, surgMgr := w.with("Surgery manager", w.surgery.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
		_, admin := w.with("Admin", w.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		for _, tok := range []string{surgMgr, admin} {
			resp, body := w.importAs(tok, w.ward.ID, w.month, good, false, 0)
			if got := qa033Decode[qa046Result](t, resp, body, http.StatusOK); got.AddedCount != 1 {
				t.Errorf("preview = %+v", got)
			}
		}
		resp, body := w.importAs(surgMgr, w.ward.ID, w.month, good, false, 0)
		preview := qa033Decode[qa046Result](t, resp, body, http.StatusOK)
		resp, body = w.applyAs(surgMgr, w.ward.ID, w.month, good, preview)
		if got := qa033Decode[qa046Result](t, resp, body, http.StatusOK); !got.Applied || got.Status != "draft" {
			t.Errorf("applied = %+v", got)
		}
	})
}

// AC-16: re-importing a published roster leaves a traded shift and a
// vacancy exactly as they are, reports both as conflicts, removes and adds
// the rest, and audits only what it changes.
func TestAC16AReImportAfterPublishLeavesTradedShiftsAndVacanciesAloneOverHTTP(t *testing.T) {
	w := qa046Server(t)
	days := w.month.Days()
	first := w.importOK(qa046File(t, days,
		qa046Line{w.ann.StaffID, map[int]string{1: "M", 2: "M", 5: "N"}},
		qa046Line{w.cat.StaffID, map[int]string{3: "M", 4: "N"}},
	), true, 0)
	rid := w.roster(w.mgr, w.ward.ID, w.month).ID
	published := w.publish(w.mgr, rid, first.Revision)
	// A trade (Plan 8) gives Ann's morning on the 1st to Cat, and Cat's
	// morning on the 3rd becomes a vacancy.
	var tradedID, vacancyID string
	testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		if err := tx.QueryRow(ctx, `UPDATE shifts SET holder_id = $1, traded_at = now()
			WHERE holder_id = $2 AND shift_date = $3::date RETURNING id::text`, w.cat.ID, w.ann.ID, w.month.Date(1)).Scan(&tradedID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE shifts SET holder_id = NULL
			WHERE holder_id = $1 AND shift_date = $2::date RETURNING id::text`, w.cat.ID, w.month.Date(3)).Scan(&vacancyID)
	})
	tradedBefore, vacancyBefore := w.stored(tradedID), w.stored(vacancyID)
	if !tradedBefore.Traded || vacancyBefore.HolderID != "" {
		t.Fatalf("fixture: traded %+v, vacancy %+v", tradedBefore, vacancyBefore)
	}
	// The new file names neither, keeps Ann's 2nd, drops Ann's 5th and
	// Cat's 4th, and adds Ann's 6th.
	file := qa046File(t, days, qa046Line{w.ann.StaffID, map[int]string{2: "M", 6: "M"}}, qa046Line{w.cat.StaffID, nil})
	wantConflicts := []string{tradedID, vacancyID}
	slices.Sort(wantConflicts)
	conflictIDs := func(r qa046Result) []string {
		var ids []string
		for _, c := range r.Conflicts {
			ids = append(ids, c.ID)
		}
		slices.Sort(ids)
		return ids
	}
	before := w.auditCount()
	preview := w.importOK(file, false, published.Revision)
	if preview.Applied || preview.Status != "published" || preview.Revision != published.Revision || preview.Kept != 1 ||
		preview.AddedCount != 1 || preview.RemovedCount != 2 || preview.ProblemCount != 0 {
		t.Fatalf("preview = %+v", preview)
	}
	t.Run("AC-16/the preview flags the traded shift and the vacancy as conflicts", func(t *testing.T) {
		if got := conflictIDs(preview); !slices.Equal(got, wantConflicts) {
			t.Errorf("conflicts = %+v, want %v", preview.Conflicts, wantConflicts)
		}
		for _, c := range preview.Conflicts {
			if c.ID == tradedID && (!c.Traded || c.HolderID != w.cat.ID) || c.ID == vacancyID && c.HolderID != "" {
				t.Errorf("conflict %+v", c)
			}
		}
		for _, r := range preview.Removed {
			if r.Date == w.month.Date(1) || r.Date == w.month.Date(3) {
				t.Errorf("removed %+v, a protected shift", r)
			}
		}
		if n := w.auditCount(); n != before {
			t.Errorf("audit events %d → %d after a preview", before, n)
		}
	})
	applied := w.applyOK(file, preview)
	if !applied.Applied || applied.Status != "published" || applied.Revision != preview.Revision+1 || applied.RemovedCount != 2 ||
		applied.AddedCount != 1 || !slices.Equal(conflictIDs(applied), wantConflicts) {
		t.Fatalf("applied = %+v", applied)
	}
	t.Run("AC-16/the traded shift and the vacancy are untouched", func(t *testing.T) {
		if got := w.stored(tradedID); got != tradedBefore {
			t.Errorf("traded shift = %+v,\nwas %+v", got, tradedBefore)
		}
		if got := w.stored(vacancyID); got != vacancyBefore {
			t.Errorf("vacancy = %+v,\nwas %+v", got, vacancyBefore)
		}
		var traded time.Time
		testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), "SELECT traded_at FROM shifts WHERE id = $1", tradedID).Scan(&traded)
		})
		if traded.IsZero() {
			t.Error("traded_at was cleared")
		}
		r := w.roster(w.mgr, w.ward.ID, w.month)
		var dates []string
		for _, s := range r.Shifts {
			dates = append(dates, s.Date)
		}
		slices.Sort(dates)
		want := []string{w.month.Date(1), w.month.Date(2), w.month.Date(3), w.month.Date(6)}
		if r.Status != "published" || !slices.Equal(dates, want) {
			t.Errorf("roster %s on %v, want published on %v", r.Status, dates, want)
		}
	})
	t.Run("AC-16/only the changed shifts are audited", func(t *testing.T) {
		for _, e := range w.events("shift.deleted") {
			if e.TargetID == tradedID || e.TargetID == vacancyID {
				t.Errorf("shift.deleted for a protected shift: %+v", e)
			}
		}
		if n := len(w.events("shift.deleted")); n != 2 {
			t.Errorf("shift.deleted = %d, want 2", n)
		}
		if n := len(w.events("roster.created")); n != 1 {
			t.Errorf("roster.created = %d, want the first import's only", n)
		}
		imported := w.events("roster.imported")
		if len(imported) != 2 || imported[1].After["added"] != "1" || imported[1].After["removed"] != "2" || imported[1].After["kept"] != "1" {
			t.Errorf("roster.imported = %+v", imported)
		}
		if n := w.auditCount(); n != before+2+1+1 {
			t.Errorf("audit events %d → %d, want 4 more", before, n)
		}
	})
	t.Run("AC-16/a file giving the traded slot to its taker is an overlap, and the vacancy's holder keeps it vacant", func(t *testing.T) {
		r := w.roster(w.mgr, w.ward.ID, w.month)
		again := qa046File(t, days,
			qa046Line{w.ann.StaffID, map[int]string{2: "M", 6: "M"}},
			qa046Line{w.cat.StaffID, map[int]string{1: "M", 3: "M"}},
		)
		got := w.importOK(again, true, r.Revision)
		want := []qa046Problem{{Line: 3, Column: "C", Day: 1, Code: "shift_overlap"}}
		if !slices.Equal(got.Problems, want) || got.RemovedCount != 0 {
			t.Errorf("result = %+v, want problems %+v", got, want)
		}
		if s := w.stored(tradedID); s != tradedBefore {
			t.Errorf("traded shift = %+v", s)
		}
		if s := w.stored(vacancyID); s.HolderID != "" {
			t.Errorf("vacancy = %+v, want still vacant", s)
		}
	})
}

// AC-13: an apply at a revision other than the roster's, however the
// roster changed since the preview, is refused and writes nothing; one
// that waits on a write holding the lock is refused once it commits.
func TestAC13AStaleImportIsRefusedAndWritesNothingOverHTTP(t *testing.T) {
	w := qa046Server(t)
	days := w.month.Days()
	w.importOK(qa046File(t, days, qa046Line{w.ann.StaffID, map[int]string{1: "M"}}), true, 0)
	file := qa046File(t, days, qa046Line{w.ann.StaffID, map[int]string{1: "M", 2: "M"}}, qa046Line{w.cat.StaffID, map[int]string{2: "M"}})
	stale := func(t *testing.T, revision int, fingerprint string) {
		t.Helper()
		before, r := w.auditCount(), w.roster(w.mgr, w.ward.ID, w.month)
		resp, body := w.do(http.MethodPost, qa046Path(w.ward.ID, w.month), qa046Body(file, true, revision, fingerprint), w.mgr)
		qaWant(t, resp, body, http.StatusConflict, "roster_stale")
		after := w.roster(w.mgr, w.ward.ID, w.month)
		if after.Revision != r.Revision || len(after.Shifts) != len(r.Shifts) || w.auditCount() != before {
			t.Errorf("a stale import changed the roster: %+v → %+v", r, after)
		}
	}
	t.Run("AC-13/a shift edited since the preview", func(t *testing.T) {
		preview := w.importOK(file, false, 0)
		w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(9), w.morning, w.cat.ID))
		stale(t, preview.Revision, preview.PlanFingerprint)
	})
	t.Run("AC-13/the roster published since the preview", func(t *testing.T) {
		preview := w.importOK(file, false, 0)
		w.publish(w.mgr, w.roster(w.mgr, w.ward.ID, w.month).ID, preview.Revision)
		stale(t, preview.Revision, preview.PlanFingerprint)
	})
	t.Run("AC-13/a revision the roster never had", func(t *testing.T) {
		preview := w.importOK(file, false, 0)
		stale(t, preview.Revision+1, preview.PlanFingerprint)
		stale(t, 0, preview.PlanFingerprint)
	})
	t.Run("AC-13/a fingerprint of another plan, at the current revision", func(t *testing.T) {
		other := w.importOK(qa046File(t, days, qa046Line{w.cat.StaffID, map[int]string{9: "M"}}), false, 0)
		preview := w.importOK(file, false, 0)
		if other.PlanFingerprint == preview.PlanFingerprint || preview.PlanFingerprint == "" {
			t.Fatalf("fingerprints %q and %q, want two different ones", other.PlanFingerprint, preview.PlanFingerprint)
		}
		stale(t, preview.Revision, other.PlanFingerprint)
		stale(t, preview.Revision, qa046AnyPrint)
	})
	t.Run("AC-13/an apply without a fingerprint is a bad request", func(t *testing.T) {
		before := w.auditCount()
		_, staff := w.with("Staff", w.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		raw := base64.StdEncoding.EncodeToString(file)
		for _, b := range []string{
			fmt.Sprintf(`{"file":%q,"apply":true,"revision":0}`, raw),
			fmt.Sprintf(`{"file":%q,"apply":true,"revision":0,"planFingerprint":null}`, raw),
			fmt.Sprintf(`{"file":%q,"apply":true,"revision":0,"planFingerprint":""}`, raw),
		} {
			for _, tok := range []string{w.mgr, staff} {
				resp, body := w.do(http.MethodPost, qa046Path(w.ward.ID, w.month), b, tok)
				qaWant(t, resp, body, http.StatusBadRequest, "bad_request")
			}
		}
		if n := w.auditCount(); n != before {
			t.Errorf("audit events %d → %d", before, n)
		}
		resp, body := w.do(http.MethodPost, qa046Path(w.ward.ID, w.month), fmt.Sprintf(`{"file":%q,"apply":false,"revision":0}`, raw), w.mgr)
		qa033Decode[qa046Result](t, resp, body, http.StatusOK)
	})
	t.Run("AC-13/an apply that waits on another roster write is then stale", func(t *testing.T) {
		ctx := context.Background()
		r := w.roster(w.mgr, w.ward.ID, w.month)
		preview := w.importOK(file, false, r.Revision)
		holder := testdb.BeginInOrg(t, w.pool, w.org.ID, pgx.ReadCommitted)
		t.Cleanup(func() { _ = holder.Rollback(ctx) })
		if err := org.LockOrg(ctx, holder); err != nil {
			t.Fatal(err)
		}
		if _, err := roster.Touch(ctx, holder, r.ID, r.Revision); err != nil {
			t.Fatal(err)
		}
		holderPID := testdb.BackendPID(t, holder)
		type answer struct {
			resp *http.Response
			body string
		}
		got, done := make(chan answer, 1), make(chan error, 1)
		before := w.auditCount()
		go func() {
			resp, body := qaDo(t, w.srv, http.MethodPost, w.host, qa046Path(w.ward.ID, w.month), qa046Body(file, true, r.Revision, preview.PlanFingerprint), w.mgr)
			got <- answer{resp, body}
			done <- nil
		}()
		testdb.WaitUntilWaitingOn(t, w.pool, orgLockWaiter(t, w.pool, holderPID, done), holderPID, done)
		if err := holder.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		a := <-got
		qaWant(t, a.resp, a.body, http.StatusConflict, "roster_stale")
		after := w.roster(w.mgr, w.ward.ID, w.month)
		if after.Revision != r.Revision+1 || len(after.Shifts) != len(r.Shifts) || w.auditCount() != before {
			t.Errorf("roster %+v → %+v after a stale import", r, after)
		}
	})
}

// AC-13 and AC-58: another organisation's unit cannot be imported into,
// whatever the file, and another organisation's staff IDs are unknown.
func TestAC58AnImportNeverReachesAnotherOrganisationOverHTTP(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	other := newRosterWorld(t, newRBACOrg(t, pool, url))
	var stranger people.Person
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		var err error
		stranger, err = people.Create(context.Background(), tx, people.NewPerson{StaffID: "B7777", Name: "Stranger",
			TrackID: other.track.ID, RankID: other.track.Ranks[0].ID, HomeUnitID: other.ward.ID})
		return err
	})
	days := w.month.Days()
	_, admin := w.with("Admin", w.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	before := other.auditCount()
	for _, f := range []struct {
		name string
		file []byte
	}{
		{"a roster", qa046File(t, days, qa046Line{w.ann.StaffID, map[int]string{1: "M"}})},
		{"bytes that are not a workbook", []byte("junk")},
		{"another month's header", qa046File(t, days+1, qa046Line{w.ann.StaffID, nil})},
	} {
		t.Run("AC-58/their ward is not found, sending "+f.name, func(t *testing.T) {
			for _, tok := range []string{admin, w.mgr} {
				resp, body := w.importAs(tok, other.ward.ID, w.month, f.file, true, 0)
				qaWant(t, resp, body, http.StatusNotFound, "not_found")
			}
		})
	}
	t.Run("AC-58/a session of one organisation is not one at the other's host", func(t *testing.T) {
		resp, body := qaDo(t, url, http.MethodPost, other.host, qa046Path(other.ward.ID, other.month),
			qa046Body(qa046File(t, days, qa046Line{other.ann.StaffID, map[int]string{1: "M"}}), true, 0, qa046AnyPrint), admin)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})
	if got := other.roster(other.mgr, other.ward.ID, other.month); got.Status != "none" {
		t.Errorf("their roster = %+v, want none", got)
	}
	if n := other.auditCount(); n != before {
		t.Errorf("their audit events %d → %d", before, n)
	}
	t.Run("AC-58/their staff ID is unknown here", func(t *testing.T) {
		got := w.importOK(qa046File(t, days, qa046Line{stranger.StaffID, map[int]string{1: "M"}}), false, 0)
		if got.AddedCount != 0 || !slices.Equal(got.Problems, []qa046Problem{{Line: 2, Column: "A", Code: "staff_id_unknown"}}) {
			t.Errorf("result = %+v", got)
		}
	})
}

// AC-13: the upload is bounded at 4 MiB of body and 5,000 people, and a
// caller with no session is refused 401 before the body is read.
func TestAC13AnImportUploadIsBoundedOverHTTP(t *testing.T) {
	w := qa046Server(t)
	days := w.month.Days()
	good := qa046File(t, days, qa046Line{w.ann.StaffID, map[int]string{1: "M"}})
	const limit = 4 << 20
	padded := func(size int) string {
		b := qa046Body(good, false, 0, "")
		return b[:len(b)-1] + strings.Repeat(" ", size-len(b)) + "}"
	}
	t.Run("AC-13/a body of exactly 4 MiB is read", func(t *testing.T) {
		resp, body := w.do(http.MethodPost, qa046Path(w.ward.ID, w.month), padded(limit), w.mgr)
		if got := qa033Decode[qa046Result](t, resp, body, http.StatusOK); got.AddedCount != 1 {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("AC-13/a body one byte over 4 MiB is too large", func(t *testing.T) {
		resp, body := w.do(http.MethodPost, qa046Path(w.ward.ID, w.month), padded(limit+1), w.mgr)
		qaWant(t, resp, body, http.StatusRequestEntityTooLarge, "payload_too_large")
	})
	t.Run("AC-13/no session is refused 401, even with an oversize or unreadable body", func(t *testing.T) {
		for _, b := range []string{padded(limit + 1), qa046Body(good, true, 0, qa046AnyPrint), qa046Body([]byte("junk"), false, 0, ""), "{not json"} {
			resp, body := w.do(http.MethodPost, qa046Path(w.ward.ID, w.month), b, "")
			qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		}
	})
	t.Run("AC-13/5,001 people are too many, and 5,000 are read", func(t *testing.T) {
		lines := make([]qa046Line, 5001)
		for i := range lines {
			lines[i] = qa046Line{staffID: fmt.Sprintf("Q%05d", i+1)}
		}
		resp, body := w.importAs(w.mgr, w.ward.ID, w.month, qa046File(t, days, lines...), false, 0)
		if p := qa046Error(t, resp, body, http.StatusUnprocessableEntity, "import_too_large"); p["max"] != float64(5000) {
			t.Errorf("params = %v, want max 5000", p)
		}
		_, staff := w.with("Staff", w.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		resp, body = w.importAs(staff, w.ward.ID, w.month, qa046File(t, days, lines...), false, 0)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = w.importAs(w.mgr, w.ward.ID, w.month, qa046File(t, days, lines[:5000]...), false, 0)
		if got := qa033Decode[qa046Result](t, resp, body, http.StatusOK); got.ProblemCount != 5000 || len(got.Problems) != 200 {
			t.Errorf("result: %d problems, %d listed", got.ProblemCount, len(got.Problems))
		}
	})
	t.Run("AC-13/the first 500 added shifts are listed and all are counted", func(t *testing.T) {
		lines := []qa046Line{}
		for i := range 18 {
			p := w.person(fmt.Sprintf("Bulk %d", i), w.ward.ID)
			all := map[int]string{}
			for d := 1; d <= days; d++ {
				all[d] = "M"
			}
			lines = append(lines, qa046Line{p.StaffID, all})
		}
		got := w.importOK(qa046File(t, days, lines...), false, 0)
		if got.AddedCount != 18*days || len(got.Added) != 500 || got.ProblemCount != 0 {
			t.Errorf("added %d listed of %d, want 500 of %d", len(got.Added), got.AddedCount, 18*days)
		}
	})
}

// AC-13: a holder's shift written in another unit's roster between the
// preview and the apply leaves the ward's revision as it was but changes
// the plan, so the apply is refused stale and writes nothing (Round 1
// decision); a fresh preview shows the overlap, and that plan applies.
func TestAC13AnApplyWhosePlanChangedElsewhereSinceThePreviewIsStaleOverHTTP(t *testing.T) {
	w := qa046Server(t)
	w.member(w.ann.ID, w.medicine.ID)
	_, medMgr := w.with("Medicine manager", w.medicine.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
	file := qa046File(t, w.month.Days(), qa046Line{w.ann.StaffID, map[int]string{5: "M", 6: "M"}})
	preview := w.importOK(file, false, 0)
	if preview.AddedCount != 2 || preview.ProblemCount != 0 {
		t.Fatalf("preview = %+v", preview)
	}
	w.add(medMgr, w.medicine.ID, w.month, shiftJSON(w.month.Date(5), w.early, w.ann.ID))
	before := w.auditCount()
	resp, body := w.applyAs(w.mgr, w.ward.ID, w.month, file, preview)
	qaWant(t, resp, body, http.StatusConflict, "roster_stale")
	if got := w.roster(w.mgr, w.ward.ID, w.month); got.Status != "none" || len(got.Shifts) != 0 {
		t.Errorf("roster after a stale apply = %+v, want none", got)
	}
	if n := w.auditCount(); n != before {
		t.Errorf("audit events %d → %d after a stale apply", before, n)
	}
	fresh := w.importOK(file, false, 0)
	want := []qa046Problem{{Line: 2, Column: "G", Day: 5, Code: "shift_overlap"}}
	if fresh.AddedCount != 1 || !slices.Equal(fresh.Problems, want) || fresh.PlanFingerprint == preview.PlanFingerprint {
		t.Fatalf("fresh preview = %+v, want one added and %+v", fresh, want)
	}
	applied := w.applyOK(file, fresh)
	if !applied.Applied || applied.AddedCount != 1 || !slices.Equal(applied.Problems, want) ||
		applied.PlanFingerprint != fresh.PlanFingerprint {
		t.Errorf("applied = %+v", applied)
	}
	if got := w.roster(w.mgr, w.ward.ID, w.month); len(got.Shifts) != 1 || got.Shifts[0].Date != w.month.Date(6) {
		t.Errorf("roster = %+v, want Ann's 6th alone", got.Shifts)
	}
}

// AC-13 and AC-16: on a re-import after publishing, a row or cell with a
// problem is left out, not read as empty: a cell's problem leaves its
// person's shifts that day as they are, and a row's their whole month.
func TestAC16AProblemRowOrCellLeavesTheShiftsItCoversOverHTTP(t *testing.T) {
	w := qa046Server(t)
	days := w.month.Days()
	eve := w.person("Eve", w.ward.ID)
	first := w.importOK(qa046File(t, days,
		qa046Line{w.ann.StaffID, map[int]string{1: "M", 2: "M", 5: "N"}},
		qa046Line{w.cat.StaffID, map[int]string{3: "M", 4: "N"}},
		qa046Line{eve.StaffID, map[int]string{7: "M", 8: "M"}},
	), true, 0)
	w.publish(w.mgr, w.roster(w.mgr, w.ward.ID, w.month).ID, first.Revision)
	testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		_, err := people.SetActive(context.Background(), tx, w.cat.ID, false)
		return err
	})
	byDate := func() map[string][]string {
		out := map[string][]string{}
		for _, s := range w.roster(w.mgr, w.ward.ID, w.month).Shifts {
			out[s.HolderID] = append(out[s.HolderID], s.Date+" "+s.ID)
		}
		for _, v := range out {
			slices.Sort(v)
		}
		return out
	}
	was := byDate()
	if len(was[w.cat.ID]) != 2 {
		t.Fatalf("Cat's shifts after switching her off = %v, want both", was[w.cat.ID])
	}
	// Ann's 2nd has an unknown code and her 5th is no longer named; Cat is
	// switched off; Eve's row writes past the template and names her 7th
	// only.
	file := qa046File(t, days,
		qa046Line{w.ann.StaffID, map[int]string{1: "M", 2: "Q"}},
		qa046Line{w.cat.StaffID, nil},
		qa046Line{eve.StaffID, map[int]string{7: "M", 32: "X"}},
	)
	wantProblems := []qa046Problem{
		{Line: 2, Column: "D", Day: 2, Code: "code_unknown"},
		{Line: 3, Column: "A", Code: "holder_inactive"},
		{Line: 4, Column: "", Code: "cell_outside_template"},
	}
	preview := w.importOK(file, false, 0)
	if preview.Status != "published" || preview.Kept != 1 || preview.AddedCount != 0 || preview.RemovedCount != 1 ||
		preview.Removed[0].Date != w.month.Date(5) || preview.Removed[0].HolderID != w.ann.ID || !slices.Equal(preview.Problems, wantProblems) {
		t.Fatalf("preview = %+v", preview)
	}
	before := w.auditCount()
	applied := w.applyOK(file, preview)
	if !applied.Applied || applied.RemovedCount != 1 || applied.AddedCount != 0 {
		t.Fatalf("applied = %+v", applied)
	}
	now := byDate()
	t.Run("AC-13/a problem cell keeps its person's shift that day", func(t *testing.T) {
		if want := was[w.ann.ID][:2]; !slices.Equal(now[w.ann.ID], want) {
			t.Errorf("Ann's shifts = %v, want her 1st and 2nd %v", now[w.ann.ID], want)
		}
	})
	t.Run("AC-13/a problem row keeps its person's whole month", func(t *testing.T) {
		if !slices.Equal(now[w.cat.ID], was[w.cat.ID]) {
			t.Errorf("Cat's shifts = %v, want %v", now[w.cat.ID], was[w.cat.ID])
		}
		if !slices.Equal(now[eve.ID], was[eve.ID]) {
			t.Errorf("Eve's shifts = %v, want %v", now[eve.ID], was[eve.ID])
		}
	})
	t.Run("AC-13/only the removed shift is audited", func(t *testing.T) {
		deleted := w.events("shift.deleted")
		if len(deleted) != 1 || !strings.HasSuffix(was[w.ann.ID][2], deleted[0].TargetID) {
			t.Errorf("shift.deleted = %+v, want Ann's 5th %s", deleted, was[w.ann.ID][2])
		}
		if n := w.auditCount(); n != before+2 {
			t.Errorf("audit events %d → %d, want 2 more", before, n)
		}
	})
}
