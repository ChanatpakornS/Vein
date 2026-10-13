package httpapi

import (
	"bytes"
	"context"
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
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// rosterLine is one person's row of a roster file: their staff ID and
// their codes, by day.
type rosterLine struct {
	staffID string
	days    map[int]string
}

// rosterFile returns an .xlsx roster for a month of days days: a header
// numbering the days from C1, then lines.
func rosterFile(t *testing.T, days int, lines ...rosterLine) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	header := []any{"Staff ID", "Name"}
	for d := 1; d <= days; d++ {
		header = append(header, d)
	}
	all := [][]any{header}
	for _, l := range lines {
		row := make([]any, 2+days)
		row[0], row[1] = l.staffID, "someone"
		for d, codes := range l.days {
			row[1+d] = codes
		}
		all = append(all, row)
	}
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

// importRoster sends file to Ward 5A's roster for the month as c, applied
// or previewed, and returns the result. To apply, it previews the file
// first, and applies it with the plan fingerprint that preview answered.
func (r rostered) importRoster(t *testing.T, c *client, file []byte, apply bool, revision int) rosterImportResultBody {
	t.Helper()
	body := map[string]any{"file": file, "apply": false, "revision": revision}
	preview := decodeBody[rosterImportResultBody](t, c.mustDo(http.MethodPost, r.rosterPath(r.ward.ID)+"/import", body, http.StatusOK))
	if !apply {
		return preview
	}
	body["apply"], body["planFingerprint"] = true, preview.PlanFingerprint
	return decodeBody[rosterImportResultBody](t, c.mustDo(http.MethodPost, r.rosterPath(r.ward.ID)+"/import", body, http.StatusOK))
}

// anyFingerprint is a plan fingerprint for an apply refused before its
// plan is worked out.
const anyFingerprint = "0000"

// AC-13: an import reports unknown staff IDs, unknown codes, overlapping
// shifts and people who are not members of the unit, and saves the valid
// content as a Draft, after a preview that saves nothing.
func TestAC13AnImportSavesTheValidContentAsADraft(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	days := r.month.Days()
	file := rosterFile(t, days,
		rosterLine{"N0001", map[int]string{1: "ช", 2: "ด", 5: "X"}},
		rosterLine{"n0002", map[int]string{1: "ช ด", 6: "ช ช"}},
		rosterLine{"N0003", map[int]string{1: "ช"}},
		rosterLine{"Z9999", map[int]string{1: "ช"}},
	)
	wantProblems := []rosterimport.Problem{
		{Line: 2, Column: "G", Day: 5, Code: "code_unknown"},
		{Line: 3, Column: "H", Day: 6, Code: "shift_overlap"},
		{Line: 4, Column: "A", Code: "not_member"},
		{Line: 5, Column: "A", Code: "staff_id_unknown"},
	}
	before := r.auditCount(t)
	preview := r.importRoster(t, r.manager, file, false, 0)
	if preview.Applied || preview.Status != "none" || preview.Revision != 0 || preview.AddedCount != 5 || len(preview.Added) != 5 ||
		preview.RemovedCount != 0 || preview.Kept != 0 || preview.ProblemCount != 4 || fmt.Sprint(preview.Problems) != fmt.Sprint(wantProblems) {
		t.Fatalf("preview = %+v", preview)
	}
	if got := r.getRoster(t, r.manager); got.Status != "none" {
		t.Fatalf("roster after a preview = %+v, want none", got)
	}
	if n := r.auditCount(t); n != before {
		t.Fatalf("a preview recorded events: %d → %d", before, n)
	}
	t.Run("AC-57/the preview's times are in the organisation's time zone", func(t *testing.T) {
		night := preview.Added[1]
		if night.Date != r.month.Date(2) || night.StartsAt.Format("2006-01-02T15:04Z07:00") != r.month.Date(2)+"T20:00+07:00" {
			t.Errorf("Ann's night = %+v", night)
		}
	})
	applied := r.importRoster(t, r.manager, file, true, preview.Revision)
	if !applied.Applied || applied.Status != "draft" || applied.Revision != 2 || applied.AddedCount != 5 {
		t.Fatalf("applied = %+v", applied)
	}
	draft := r.getRoster(t, r.manager)
	if draft.Status != "draft" || len(draft.Shifts) != 5 {
		t.Fatalf("roster = %+v, want a Draft of five shifts", draft)
	}
	t.Run("AC-15/imported shifts take the holder's rank", func(t *testing.T) {
		for _, s := range draft.Shifts {
			if s.MinRankID != r.track.Ranks[0].ID {
				t.Errorf("shift %+v, want the RN rank", s)
			}
		}
	})
	t.Run("AC-50/the import is audited under the ward", func(t *testing.T) {
		if evs := r.events(t, "roster.created"); len(evs) != 1 || evs[0].ScopeUnitID != r.ward.ID {
			t.Errorf("roster.created = %+v", evs)
		}
		if evs := r.events(t, "shift.created"); len(evs) != 5 || evs[0].ActorPersonID != r.managerID {
			t.Errorf("shift.created = %+v", evs)
		}
		evs := r.events(t, "roster.imported")
		if len(evs) != 1 || evs[0].After["added"] != "5" || evs[0].After["removed"] != "0" || evs[0].After["kept"] != "0" {
			t.Errorf("roster.imported = %+v", evs)
		}
	})
	t.Run("AC-13/the same file again keeps everything and records nothing", func(t *testing.T) {
		before := r.auditCount(t)
		again := r.importRoster(t, r.manager, file, true, applied.Revision)
		if again.Kept != 5 || again.AddedCount != 0 || again.RemovedCount != 0 || again.Revision != applied.Revision {
			t.Errorf("again = %+v", again)
		}
		if n := r.auditCount(t); n != before {
			t.Errorf("audit events %d → %d", before, n)
		}
	})
	t.Run("AC-13/a file applied over a roster changed since its preview is refused", func(t *testing.T) {
		before := r.auditCount(t)
		expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
			map[string]any{"file": file, "apply": true, "revision": 0, "planFingerprint": applied.PlanFingerprint}),
			http.StatusConflict, "roster_stale")
		if n := r.auditCount(t); n != before {
			t.Errorf("audit events %d → %d", before, n)
		}
	})
	t.Run("AC-13/a shift the file no longer names is removed", func(t *testing.T) {
		less := rosterFile(t, days, rosterLine{"N0001", map[int]string{1: "ช", 2: "ด"}}, rosterLine{"N0002", map[int]string{1: "ช ด"}})
		got := r.importRoster(t, r.manager, less, true, applied.Revision)
		if got.Kept != 4 || got.RemovedCount != 1 || got.Removed[0].Date != r.month.Date(6) || got.Removed[0].HolderID != r.cat.ID ||
			got.Revision != applied.Revision+1 {
			t.Errorf("result = %+v", got)
		}
		if evs := r.events(t, "shift.deleted"); len(evs) != 1 {
			t.Errorf("shift.deleted = %+v", evs)
		}
		if evs := r.events(t, "roster.imported"); len(evs) != 2 || evs[1].After["removed"] != "1" || evs[1].After["kept"] != "4" {
			t.Errorf("roster.imported = %+v", evs)
		}
	})
}

// AC-13: the same code twice in one cell, such as ช/ช, is one shift and an
// overlap the preview reports; applying it saves the one shift rather than
// refusing the whole file.
func TestAC13ACodeRepeatedInOneCellIsReportedNotRefused(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	file := rosterFile(t, r.month.Days(), rosterLine{"N0001", map[int]string{3: "ช/ช", 4: "ด"}})
	want := rosterimport.Problem{Line: 2, Column: "E", Day: 3, Code: "shift_overlap"}
	preview := r.importRoster(t, r.manager, file, false, 0)
	if preview.AddedCount != 2 || preview.ProblemCount != 1 || preview.Problems[0] != want {
		t.Fatalf("preview = %+v", preview)
	}
	applied := r.importRoster(t, r.manager, file, true, preview.Revision)
	if !applied.Applied || applied.AddedCount != 2 || applied.ProblemCount != 1 || applied.Problems[0] != want {
		t.Fatalf("applied = %+v", applied)
	}
	if got := r.getRoster(t, r.manager); len(got.Shifts) != 2 {
		t.Errorf("roster = %+v, want Ann's morning on day 3 once and her night", got.Shifts)
	}
}

// AC-13: a file that is not a roster for the month imports nothing, and
// only whoever holds roster.manage at the unit may import.
func TestAC13AnImportRefusesAFileThatIsNotTheMonthsRoster(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	days := r.month.Days()
	csv := []byte("Staff ID,Name,1\nN0001,Ann,ช\n")
	file := rosterFile(t, days, rosterLine{"N0001", map[int]string{1: "ช"}})
	for _, c := range []struct {
		name, code string
		file       []byte
	}{
		{"AC-13/a CSV file", "import_unreadable", csv},
		{"AC-13/a header with no one below", "import_empty", rosterFile(t, days)},
		{"AC-13/another month's template", "roster_header_invalid", rosterFile(t, days+1, rosterLine{"N0001", map[int]string{1: "ช"}})},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
				map[string]any{"file": c.file, "apply": true, "revision": 0, "planFingerprint": anyFingerprint}),
				http.StatusUnprocessableEntity, c.code)
		})
	}
	t.Run("AC-13/the header names the column at fault", func(t *testing.T) {
		got := expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
			map[string]any{"file": rosterFile(t, days+1, rosterLine{"N0001", nil}), "apply": false, "revision": 0}),
			http.StatusUnprocessableEntity, "roster_header_invalid")
		if col, _ := excelize.ColumnNumberToName(3 + days); got.Params["column"] != col {
			t.Errorf("params = %v, want column %s", got.Params, col)
		}
	})
	t.Run("AC-13/a month that is not one is refused", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodPost, "/api/v1/units/"+r.ward.ID+"/rosters/2026-13/import",
			map[string]any{"file": file, "apply": false, "revision": 0}), http.StatusUnprocessableEntity, "month_invalid")
	})
	t.Run("AC-13/a body without its fields is a bad request", func(t *testing.T) {
		for _, body := range []map[string]any{
			{"apply": false, "revision": 0},
			{"file": file, "revision": 0},
			{"file": file, "apply": true},
			{"file": nil, "apply": false, "revision": 0},
			{"file": file, "apply": nil, "revision": 0},
			{"file": file, "apply": true, "revision": nil},
			{"file": file, "apply": true, "revision": 0},
			{"file": file, "apply": true, "revision": 0, "planFingerprint": nil},
			{"file": file, "apply": true, "revision": 0, "planFingerprint": ""},
		} {
			expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import", body), http.StatusBadRequest, "bad_request")
		}
	})
	t.Run("AC-13/an upload without a session is refused before it is read", func(t *testing.T) {
		expectError(t, r.client(t).do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
			map[string]any{"file": file, "apply": false, "revision": 0}), http.StatusUnauthorized, "no_session")
	})
	for _, f := range []struct {
		name string
		file []byte
	}{{"a roster", file}, {"a file that is not one", csv}} {
		t.Run("AC-06/a member with no roster.manage cannot import "+f.name, func(t *testing.T) {
			expectError(t, r.staff.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
				map[string]any{"file": f.file, "apply": false, "revision": 0}), http.StatusForbidden, "forbidden")
		})
		t.Run("AC-06/a Roster Manager of the ward cannot import Surgery's, "+f.name, func(t *testing.T) {
			expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.surgery.ID)+"/import",
				map[string]any{"file": f.file, "apply": false, "revision": 0}), http.StatusForbidden, "forbidden")
		})
	}
	if got := r.getRoster(t, r.manager); got.Status != "none" {
		t.Errorf("roster = %+v, want none", got)
	}
}

// AC-13: whoever holds roster.manage nowhere is refused before the
// organisation's lock, so they cannot hold up the writes that wait on it.
func TestAC13AnImportWithoutRosterManageAnywhereTakesNoLock(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	file := rosterFile(t, r.month.Days(), rosterLine{"N0001", map[int]string{1: "ช"}})
	ctx := context.Background()
	holder := testdb.BeginInOrg(t, r.pool, r.org.ID, pgx.ReadCommitted)
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if err := org.LockOrg(ctx, holder); err != nil {
		t.Fatal(err)
	}
	holderPID := testdb.BackendPID(t, holder)
	done := make(chan *http.Response, 1)
	go func() {
		done <- r.staff.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
			map[string]any{"file": file, "apply": true, "revision": 0, "planFingerprint": anyFingerprint})
	}()
	expectError(t, finishedWithoutWaitingOn(t, r.pool, holderPID, done), http.StatusForbidden, "forbidden")
}

// AC-13: an import waits for a roster write that holds the organisation's
// lock, and then, its preview stale, is refused rather than overwrite it.
func TestAC13AnImportWaitsForAnotherRosterWriteAndIsThenStale(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	file := rosterFile(t, r.month.Days(), rosterLine{"N0001", map[int]string{1: "ช"}})
	preview := r.importRoster(t, r.manager, file, false, 0)
	ctx := context.Background()
	holder := testdb.BeginInOrg(t, r.pool, r.org.ID, pgx.ReadCommitted)
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if err := org.LockOrg(ctx, holder); err != nil {
		t.Fatal(err)
	}
	// The other write makes the month's roster while it holds the lock.
	if _, _, err := roster.Ensure(ctx, holder, r.ward.ID, r.month); err != nil {
		t.Fatal(err)
	}
	holderPID := testdb.BackendPID(t, holder)
	resp, done := make(chan *http.Response, 1), make(chan error, 1)
	go func() {
		resp <- r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
			map[string]any{"file": file, "apply": true, "revision": 0, "planFingerprint": preview.PlanFingerprint})
		done <- nil
	}()
	testdb.WaitUntilWaitingOn(t, r.pool, lockWaiter(t, r.pool, holderPID, done), holderPID, done)
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	expectError(t, <-resp, http.StatusConflict, "roster_stale")
	if got := r.getRoster(t, r.manager); got.Status != "draft" || len(got.Shifts) != 0 {
		t.Errorf("roster = %+v, want the other write's empty Draft", got)
	}
}

// AC-16: a published roster's re-import is previewed, never changes a
// traded shift, and flags it as a conflict.
func TestAC16AReImportNeverOverwritesATradedShift(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	days := r.month.Days()
	first := r.importRoster(t, r.manager, rosterFile(t, days,
		rosterLine{"N0001", map[int]string{1: "ช", 2: "ช"}},
		rosterLine{"N0002", map[int]string{3: "ช"}},
	), true, 0)
	published := decodeBody[publishedBody](t, r.manager.mustDo(http.MethodPost, "/api/v1/rosters/"+r.getRoster(t, r.manager).ID+"/publish",
		map[string]int{"revision": first.Revision}, http.StatusOK))
	// A trade (Plan 8) gives Ann's first morning to Cat.
	var tradedID string
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `UPDATE shifts SET holder_id = $1, traded_at = now()
			WHERE holder_id = $2 AND shift_date = $3::date RETURNING id::text`, r.cat.ID, r.ann.ID, r.month.Date(1)).Scan(&tradedID)
	})
	// The new file moves Ann's first morning to a night, and gives Cat a
	// morning on the day she now works the traded one.
	file := rosterFile(t, days,
		rosterLine{"N0001", map[int]string{1: "ด", 2: "ช"}},
		rosterLine{"N0002", map[int]string{1: "ช", 3: "ช"}},
	)
	preview := r.importRoster(t, r.manager, file, false, 0)
	if preview.Applied || preview.Status != "published" || preview.Revision != published.Revision || preview.Kept != 2 ||
		preview.AddedCount != 1 || preview.Added[0].HolderID != r.ann.ID || preview.RemovedCount != 0 {
		t.Fatalf("preview = %+v", preview)
	}
	t.Run("AC-16/the traded shift is a conflict, and stays", func(t *testing.T) {
		if preview.ConflictCount != 1 || len(preview.Conflicts) != 1 || preview.Conflicts[0].ID != tradedID || !preview.Conflicts[0].Traded ||
			preview.Conflicts[0].HolderID != r.cat.ID {
			t.Errorf("conflicts = %+v", preview.Conflicts)
		}
	})
	t.Run("AC-13/the taker is busy at the traded shift's time", func(t *testing.T) {
		if preview.ProblemCount != 1 || preview.Problems[0] != (rosterimport.Problem{Line: 3, Column: "C", Day: 1, Code: "shift_overlap"}) {
			t.Errorf("problems = %+v", preview.Problems)
		}
	})
	applied := r.importRoster(t, r.manager, file, true, preview.Revision)
	if !applied.Applied || applied.Status != "published" || applied.Revision != preview.Revision+1 {
		t.Fatalf("applied = %+v", applied)
	}
	got := r.getRoster(t, r.nobody)
	var traded bool
	for _, s := range got.Shifts {
		if s.ID == tradedID {
			traded = s.HolderID == r.cat.ID && s.Traded && s.ShiftTypeID == r.morning.ID
		}
	}
	if !traded || len(got.Shifts) != 4 {
		t.Errorf("roster = %+v, want the traded shift as it was and Ann's new night", got.Shifts)
	}
	t.Run("AC-16/a file without the traded shift's holder still keeps it", func(t *testing.T) {
		empty := rosterFile(t, days, rosterLine{"N0003", nil})
		got := r.importRoster(t, r.manager, empty, true, applied.Revision)
		if got.RemovedCount != 3 || len(got.Conflicts) != 1 || got.Conflicts[0].ID != tradedID {
			t.Errorf("result = %+v", got)
		}
		if after := r.getRoster(t, r.manager); len(after.Shifts) != 1 || after.Shifts[0].ID != tradedID {
			t.Errorf("roster = %+v, want the traded shift alone", after.Shifts)
		}
	})
}

// AC-58: another organisation's unit cannot be imported into.
func TestAC58AnotherOrganisationsRosterCannotBeImported(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	file := rosterFile(t, r.month.Days(), rosterLine{"N0001", map[int]string{1: "ช"}})
	expectError(t, r.admin.do(http.MethodPost, r.rosterPath(other.ward.ID)+"/import",
		map[string]any{"file": file, "apply": true, "revision": 0, "planFingerprint": anyFingerprint}), http.StatusNotFound, "not_found")
	if got := other.getRoster(t, other.manager); got.Status != "none" {
		t.Errorf("their roster = %+v, want none", got)
	}
}

// AC-13: a row or a cell with a problem is left out, not read as empty, so
// the roster's shifts it covers stay as they are.
func TestAC13AProblemRowOrCellLeavesTheRostersShiftsAlone(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	days := r.month.Days()
	first := r.importRoster(t, r.manager, rosterFile(t, days,
		rosterLine{"N0001", map[int]string{1: "ช", 2: "ช"}},
		rosterLine{"N0002", map[int]string{1: "ช", 2: "ช"}},
	), true, 0)
	// Cat is switched off since, so her row is left out whole.
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE persons SET active = false WHERE id = $1`, r.cat.ID)
		return err
	})
	file := rosterFile(t, days,
		rosterLine{"N0001", map[int]string{1: "X", 2: "ช"}},
		rosterLine{"N0002", map[int]string{1: "ช"}},
	)
	wantProblems := []rosterimport.Problem{
		{Line: 2, Column: "C", Day: 1, Code: "code_unknown"},
		{Line: 3, Column: "A", Code: "holder_inactive"},
	}
	before := r.auditCount(t)
	got := r.importRoster(t, r.manager, file, true, first.Revision)
	if !got.Applied || got.RemovedCount != 0 || got.AddedCount != 0 || got.Kept != 1 || fmt.Sprint(got.Problems) != fmt.Sprint(wantProblems) {
		t.Errorf("result = %+v", got)
	}
	if after := r.getRoster(t, r.manager); len(after.Shifts) != 4 || after.Revision != first.Revision {
		t.Errorf("roster = %+v, want its four shifts as they were", after)
	}
	if n := r.auditCount(t); n != before {
		t.Errorf("audit events %d → %d", before, n)
	}
}

// AC-13: an apply saves exactly what its preview showed. When the plan,
// worked out again, is not the previewed one, because of a change that
// leaves the roster's revision as it was, the apply is refused and writes
// nothing; a new preview shows the new plan, and applying that saves it.
func TestAC13AnApplyWhosePlanChangedSinceItsPreviewIsRefused(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	file := rosterFile(t, r.month.Days(), rosterLine{"N0001", map[int]string{5: "ช", 6: "ช"}})
	path := r.rosterPath(r.ward.ID) + "/import"
	preview := r.importRoster(t, r.manager, file, false, 0)
	if preview.AddedCount != 2 || preview.ProblemCount != 0 || preview.PlanFingerprint == "" {
		t.Fatalf("preview = %+v", preview)
	}
	t.Run("AC-13/the same plan has the same fingerprint", func(t *testing.T) {
		if again := r.importRoster(t, r.manager, file, false, 0); again.PlanFingerprint != preview.PlanFingerprint {
			t.Errorf("fingerprint %q, then %q", preview.PlanFingerprint, again.PlanFingerprint)
		}
	})
	// Ann is given a morning on the 5th in Surgery's roster, which leaves
	// Ward 5A's revision as it was.
	ctx := context.Background()
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		loc, err := roster.Location(r.org.TimeZone)
		if err != nil {
			return err
		}
		start, err := time.ParseInLocation(time.DateOnly+" 15:04", r.month.Date(5)+" 09:00", loc)
		if err != nil {
			return err
		}
		sr, _, err := roster.Ensure(ctx, tx, r.surgery.ID, r.month)
		if err != nil {
			return err
		}
		_, err = roster.Add(ctx, tx, sr, []roster.NewShift{{Date: r.month.Date(5), TypeID: r.morning.ID, TrackID: r.track.ID,
			MinRankID: r.track.Ranks[0].ID, HolderID: r.ann.ID, StartsAt: start, EndsAt: start.Add(8 * time.Hour)}})
		return err
	})
	before := r.auditCount(t)
	expectError(t, r.manager.do(http.MethodPost, path,
		map[string]any{"file": file, "apply": true, "revision": preview.Revision, "planFingerprint": preview.PlanFingerprint}),
		http.StatusConflict, "roster_stale")
	if got := r.getRoster(t, r.manager); got.Status != "none" {
		t.Errorf("roster = %+v, want none", got)
	}
	if n := r.auditCount(t); n != before {
		t.Errorf("audit events %d → %d", before, n)
	}
	t.Run("AC-13/a new preview shows the overlap, and applying it saves what it showed", func(t *testing.T) {
		again := r.importRoster(t, r.manager, file, false, 0)
		want := []rosterimport.Problem{{Line: 2, Column: "G", Day: 5, Code: "shift_overlap"}}
		if again.AddedCount != 1 || fmt.Sprint(again.Problems) != fmt.Sprint(want) || again.PlanFingerprint == preview.PlanFingerprint {
			t.Fatalf("preview = %+v", again)
		}
		applied := decodeBody[rosterImportResultBody](t, r.manager.mustDo(http.MethodPost, path,
			map[string]any{"file": file, "apply": true, "revision": again.Revision, "planFingerprint": again.PlanFingerprint}, http.StatusOK))
		if !applied.Applied || applied.AddedCount != 1 || applied.PlanFingerprint != again.PlanFingerprint {
			t.Errorf("applied = %+v", applied)
		}
		if got := r.getRoster(t, r.manager); len(got.Shifts) != 1 || got.Shifts[0].Date != r.month.Date(6) {
			t.Errorf("roster = %+v, want Ann's 6th alone", got.Shifts)
		}
	})
}

// template returns Ward 5A's roster template for the month as c gets it.
func (r rostered) template(t *testing.T, c *client) templateBody {
	t.Helper()
	return decodeBody[templateBody](t, c.mustDo(http.MethodGet, r.rosterPath(r.ward.ID)+"/template", nil, http.StatusOK))
}

// templateSheet returns the rows of sheet name of a template file.
func templateSheet(t *testing.T, file []byte, name string) [][]string {
	t.Helper()
	book, err := excelize.OpenReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	rows, err := book.GetRows(name)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// AC-13: the template lists the ward's active members, by staff ID as
// typed, with the roster's codes, and comes back as the roster it was
// written from: a traded shift under the person the roster gave it to
// (AC-16), and the shifts of a former member removed, since they are no
// row of it (open question 8).
func TestAC13TheTemplateComesBackAsTheRoster(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	ctx := context.Background()
	zed := r.addPerson(t, "00123", "Zed", r.ward.ID)
	r.addPerson(t, "AB12c", "Yan", r.ward.ID)
	eve := r.addPerson(t, "E0001", "Eve", r.ward.ID)
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		if _, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "บ", Label: "Evening", Start: 16 * 60, Length: 8 * 60,
			Colour: "#ff8800", TrackID: r.track.ID, UnitID: r.surgery.ID}); err != nil {
			return err
		}
		medicine, err := org.AddUnit(ctx, tx, r.org.RootUnitID, "Medicine")
		if err != nil {
			return err
		}
		_, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ม", Label: "Medicine morning", Start: 7 * 60, Length: 8 * 60,
			Colour: "#00ff00", TrackID: r.track.ID, UnitID: medicine.ID})
		return err
	})
	empty := r.template(t, r.manager)
	if empty.FileName != "Ward 5A "+r.month.String()+".xlsx" {
		t.Errorf("fileName = %q", empty.FileName)
	}
	t.Run("AC-13/an empty month's template lists the ward's active members and nothing to import", func(t *testing.T) {
		got := r.importRoster(t, r.manager, empty.File, false, 0)
		if got.AddedCount != 0 || got.RemovedCount != 0 || got.ProblemCount != 0 {
			t.Errorf("preview = %+v", got)
		}
		rows := templateSheet(t, empty.File, "Roster")
		var ids []string
		for _, row := range rows[1:] {
			ids = append(ids, row[0])
		}
		slices.Sort(ids)
		want := []string{"00123", "AB12c", "E0001", "N0001", "N0002", "P0001", "R0001", "S0001", "W0001", "X0001"}
		if len(rows[0]) != 2+r.month.Days() || !slices.Equal(ids, want) {
			t.Errorf("rows = %q; want a header and the ward's ten members", rows)
		}
	})
	t.Run("AC-13/the codes sheet lists the codes that apply at the ward", func(t *testing.T) {
		var codes []string
		for _, row := range templateSheet(t, empty.File, "Codes")[1:] {
			codes = append(codes, row[0])
		}
		slices.Sort(codes)
		if !slices.Equal(codes, []string{"ช", "ด", "บ"}) {
			t.Errorf("codes = %q, want ช, ด and Surgery's บ, not Medicine's ม", codes)
		}
	})
	first := r.importRoster(t, r.manager, rosterFile(t, r.month.Days(),
		rosterLine{"N0001", map[int]string{1: "ช", 2: "ช ด"}},
		rosterLine{"N0002", map[int]string{3: "ด"}},
		rosterLine{"00123", map[int]string{4: "ช", 8: "บ"}},
		rosterLine{"AB12c", map[int]string{5: "ด", 7: "ช"}},
		rosterLine{"E0001", map[int]string{6: "ช"}},
	), true, 0)
	if !first.Applied || first.AddedCount != 9 || first.ProblemCount != 0 {
		t.Fatalf("first import = %+v", first)
	}
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE shifts SET holder_id = $1, traded_at = now()
			WHERE holder_id = $2 AND shift_date = $3::date`, r.cat.ID, r.ann.ID, r.month.Date(1)); err != nil {
			return err
		}
		_, err := people.SetActive(ctx, tx, eve.ID, false)
		return err
	})
	tmpl := r.template(t, r.manager)
	got := r.importRoster(t, r.manager, tmpl.File, false, first.Revision)
	if got.Kept != 8 || got.AddedCount != 0 || got.ProblemCount != 0 || got.ConflictCount != 0 || got.Revision != first.Revision ||
		got.RemovedCount != 1 || got.Removed[0].HolderID != eve.ID || got.Removed[0].Date != r.month.Date(6) {
		t.Errorf("the template imported again = %+v, want everything kept but the former member's shift", got)
	}
	t.Run("AC-13/staff IDs are text cells as typed", func(t *testing.T) {
		book, err := excelize.OpenReader(bytes.NewReader(tmpl.File))
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		rows, err := book.GetRows("Roster")
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for i, row := range rows[1:] {
			if row[0] != "00123" && row[0] != "AB12c" {
				continue
			}
			found++
			cell := fmt.Sprintf("A%d", i+2)
			if typ, err := book.GetCellType("Roster", cell); err != nil || typ == excelize.CellTypeNumber || typ == excelize.CellTypeUnset {
				t.Errorf("%s (%s) is of type %v, %v; want text", cell, row[0], typ, err)
			}
			if row[0] == zed.StaffID && (row[2+3] != "ช" || row[2+7] != "บ") {
				t.Errorf("Zed's row = %q", row)
			}
		}
		if found != 2 {
			t.Errorf("rows = %q, want 00123 and AB12c", rows)
		}
		for _, row := range rows[1:] {
			if row[0] == "E0001" {
				t.Errorf("the former member Eve is a row: %q", row)
			}
		}
	})
	t.Run("AC-13/the template applied unchanged removes the former member's shift alone", func(t *testing.T) {
		applied := r.importRoster(t, r.manager, tmpl.File, true, first.Revision)
		if !applied.Applied || applied.Kept != 8 || applied.RemovedCount != 1 || applied.AddedCount != 0 {
			t.Errorf("applied = %+v", applied)
		}
		again := r.importRoster(t, r.manager, r.template(t, r.manager).File, false, applied.Revision)
		if again.Kept != 8 || again.AddedCount != 0 || again.RemovedCount != 0 || again.ProblemCount != 0 {
			t.Errorf("the next template = %+v, want everything kept", again)
		}
	})
}

// AC-13: the template needs roster.manage at the unit, a month written
// YYYY-MM, and a unit of the organisation.
func TestAC13TheTemplateIsTheRosterManagers(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	expectError(t, r.staff.do(http.MethodGet, r.rosterPath(r.ward.ID)+"/template", nil), http.StatusForbidden, "forbidden")
	expectError(t, r.manager.do(http.MethodGet, r.rosterPath(r.surgery.ID)+"/template", nil), http.StatusForbidden, "forbidden")
	expectError(t, r.manager.do(http.MethodGet, "/api/v1/units/"+r.ward.ID+"/rosters/2026-13/template", nil),
		http.StatusUnprocessableEntity, "month_invalid")
	expectError(t, r.manager.do(http.MethodGet, "/api/v1/units/00000000-0000-4000-8000-000000000000/rosters/"+r.month.String()+"/template", nil),
		http.StatusNotFound, "not_found")
	upper := decodeBody[templateBody](t, r.manager.mustDo(http.MethodGet,
		"/api/v1/units/"+strings.ToUpper(r.ward.ID)+"/rosters/"+r.month.String()+"/template", nil, http.StatusOK))
	if upper.FileName != "Ward 5A "+r.month.String()+".xlsx" || len(upper.File) == 0 {
		t.Errorf("template by an upper-case unit ID = %q, %d bytes", upper.FileName, len(upper.File))
	}
}

// A template's file name holds no character a file name cannot.
func TestTemplateFileNameDropsWhatAFileNameCannotHold(t *testing.T) {
	m := roster.Month{Year: 2026, Month: time.November}
	for name, want := range map[string]string{
		"Ward 5A":          "Ward 5A 2026-11.xlsx",
		`ICU: A/B\C*?"<>|`: "ICU- A-B-C------ 2026-11.xlsx",
		"หอผู้ป่วย\t5ก\n":  "หอผู้ป่วย-5ก- 2026-11.xlsx",
		"":                 "2026-11.xlsx",
	} {
		if got := templateFileName(name, m); got != want {
			t.Errorf("templateFileName(%q) = %q, want %q", name, got, want)
		}
	}
}

// AC-16: the removals of people who are no longer members of the unit come
// first, so that the cut to maxChanges never hides them behind members'.
func TestAC16TheRemovalsOfFormerMembersComeFirstBeforeTheCut(t *testing.T) {
	const unitID = "00000000-0000-4000-8000-0000000000aa"
	member := people.Person{ID: "00000000-0000-4000-8000-000000000001", HomeUnitID: unitID}
	secondary := people.Person{ID: "00000000-0000-4000-8000-000000000002", HomeUnitID: "00000000-0000-4000-8000-0000000000bb",
		SecondaryUnitIDs: []string{strings.ToUpper(unitID)}}
	former := people.Person{ID: "00000000-0000-4000-8000-000000000003", HomeUnitID: "00000000-0000-4000-8000-0000000000bb"}
	all := []people.Person{member, secondary, former}
	shiftOf := func(id, holderID string) roster.Shift { return roster.Shift{ID: id, HolderID: holderID} }
	ids := func(shifts []roster.Shift) []string {
		out := make([]string, len(shifts))
		for i, s := range shifts {
			out[i] = s.ID
		}
		return out
	}
	t.Run("AC-16/former members' removals first, each group in its order", func(t *testing.T) {
		remove := []roster.Shift{shiftOf("m1", member.ID), shiftOf("f1", strings.ToUpper(former.ID)), shiftOf("s1", secondary.ID),
			shiftOf("u1", "00000000-0000-4000-8000-000000000009"), shiftOf("f2", former.ID)}
		got := removalsListed(remove, all, unitID)
		if want := []string{"f1", "f2", "m1", "s1", "u1"}; !slices.Equal(ids(got), want) {
			t.Errorf("listed = %v, want %v", ids(got), want)
		}
		if want := []string{"m1", "f1", "s1", "u1", "f2"}; !slices.Equal(ids(remove), want) {
			t.Errorf("remove = %v, want it unchanged, %v", ids(remove), want)
		}
	})
	t.Run("AC-16/the cut keeps a former member's removal from past the cap", func(t *testing.T) {
		remove := make([]roster.Shift, 0, maxChanges+1)
		for i := range maxChanges {
			remove = append(remove, shiftOf(fmt.Sprintf("m%d", i), member.ID))
		}
		remove = append(remove, shiftOf("f", former.ID))
		got := removalsListed(remove, all, unitID)
		if len(got) != maxChanges || got[0].ID != "f" || got[maxChanges-1].ID != fmt.Sprintf("m%d", maxChanges-2) {
			t.Errorf("listed %d, first %+v, last %+v", len(got), got[0], got[len(got)-1])
		}
	})
	t.Run("AC-16/nothing to remove lists nothing", func(t *testing.T) {
		if got := removalsListed(nil, all, unitID); len(got) != 0 {
			t.Errorf("listed = %+v", got)
		}
	})
}
