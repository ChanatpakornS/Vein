package httpapi

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/datefmt"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa105Export exports Ward 5A's month as c, with query q, and returns the
// sheet's lines below the title, and the sheet list.
func qa105Export(t *testing.T, r rostered, c *client, q string) (rows [][]string, sheets []string) {
	t.Helper()
	got := decodeBody[templateBody](t, c.mustDo(http.MethodGet, r.rosterPath(r.ward.ID)+"/export"+q, nil, http.StatusOK))
	book, err := excelize.OpenReader(bytes.NewReader(got.File))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	sheets = book.GetSheetList()
	if len(sheets) != 1 {
		t.Fatalf("sheets = %q, want one", sheets)
	}
	all, err := book.GetRows(sheets[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 2 {
		t.Fatalf("rows = %q, want a title and a header", all)
	}
	for row := 1; row <= len(all); row++ {
		for col := 1; col <= 9; col++ {
			cell, _ := excelize.CoordinatesToCellName(col, row)
			if f, err := book.GetCellFormula(sheets[0], cell); err != nil || f != "" {
				t.Errorf("%s formula = %q, %v; want a value", cell, f, err)
			}
		}
	}
	return all[2:], sheets
}

// qa105Line returns the line dated date, failing when there is not exactly one.
func qa105Line(t *testing.T, rows [][]string, date string) []string {
	t.Helper()
	var found [][]string
	for _, r := range rows {
		if len(r) > 0 && r[0] == date {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("lines on %s = %q, want one; all rows %q", date, found, rows)
	}
	return found[0]
}

// qa105Cell returns column i of line, empty when the line is shorter.
func qa105Cell(line []string, i int) string {
	if i < len(line) {
		return line[i]
	}
	return ""
}

// AC-51: only an approved trade changes the holder in the export; a picked
// trade awaiting approval and a rejected one leave the roster's holder.
func TestAC51QA105OnlyAnApprovedTradeChangesTheHolder(t *testing.T) {
	t.Run("AC-51/a trade awaiting approval leaves the holder", func(t *testing.T) {
		tr := setUpTrading(t)
		tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
		rows, _ := qa105Export(t, tr.rostered, tr.manager, "?lang=en")
		line := qa105Line(t, rows, tr.month.Date(10))
		if qa105Cell(line, 5) != "N0001" || qa105Cell(line, 6) != "Ann" || qa105Cell(line, 7) != "Ann" || qa105Cell(line, 8) != "" {
			t.Errorf("line = %q, want Ann holding, not traded", line)
		}
	})
	t.Run("AC-51/a rejected trade leaves the holder", func(t *testing.T) {
		tr := setUpTrading(t)
		l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
		tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject", map[string]string{"requestId": cat.ID}, http.StatusOK)
		rows, _ := qa105Export(t, tr.rostered, tr.manager, "?lang=en")
		line := qa105Line(t, rows, tr.month.Date(10))
		if qa105Cell(line, 5) != "N0001" || qa105Cell(line, 6) != "Ann" || qa105Cell(line, 8) != "" {
			t.Errorf("line = %q, want Ann holding, not traded", line)
		}
	})
}

// AC-51: a chain of approved trades ends with its last taker as holder,
// and the roster's person stays named.
func TestAC51QA105AChainOfTradesEndsWithTheLastTaker(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{"requestId": cat.ID}, http.StatusOK)
	l2, dee := tr.listed(t, tr.catC, tr.annShift.ID, tr.deeC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l2.ID+"/approve", map[string]string{"requestId": dee.ID}, http.StatusOK)
	rows, _ := qa105Export(t, tr.rostered, tr.manager, "?lang=en")
	line := qa105Line(t, rows, tr.month.Date(10))
	if want := []string{tr.month.Date(10), "ช", "Morning", "08:00", "16:00", "N0003", "Dee", "Ann", "Yes"}; !slices.Equal(line, want) {
		t.Errorf("line = %q, want %q", line, want)
	}
}

// AC-51: an emergency reassignment changes the holder in the export, to a
// person at home in another unit.
func TestAC51QA105AReassignmentChangesTheHolder(t *testing.T) {
	tr := setUpTrading(t)
	tr.toCutoff(t)
	paula := tr.signedIn(t, tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver))
	paula.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
		map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}, http.StatusOK)
	manager := tr.signedIn(t, tr.qaManager(t))
	rows, _ := qa105Export(t, tr.rostered, manager, "?lang=en")
	line := qa105Line(t, rows, tr.month.Date(10))
	if want := []string{tr.month.Date(10), "ช", "Morning", "08:00", "16:00", "N0003", "Dee", "Ann", "Yes"}; !slices.Equal(line, want) {
		t.Errorf("line = %q, want %q", line, want)
	}
}

// AC-51: an unfilled vacancy reads Vacancy with no staff ID and no
// rostered person; a filled one names its holder.
func TestAC51QA105AVacancyReadsAsSuch(t *testing.T) {
	tr := setUpTrading(t)
	tr.vacancy(t, 20)
	filled := tr.vacancy(t, 21)
	req := requestOn(t, tr.catC, filled.ID)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+filled.ID+"/approve", map[string]string{"requestId": req.ID}, http.StatusOK)
	t.Run("AC-51/in English", func(t *testing.T) {
		rows, _ := qa105Export(t, tr.rostered, tr.manager, "?lang=en")
		open := qa105Line(t, rows, tr.month.Date(20))
		if qa105Cell(open, 5) != "" || qa105Cell(open, 6) != "Vacancy" || qa105Cell(open, 7) != "" {
			t.Errorf("open vacancy = %q, want Vacancy, no staff ID, no rostered person", open)
		}
		done := qa105Line(t, rows, tr.month.Date(21))
		if qa105Cell(done, 5) != "N0002" || qa105Cell(done, 6) != "Cat" {
			t.Errorf("filled vacancy = %q, want Cat", done)
		}
	})
	t.Run("AC-51/in Thai", func(t *testing.T) {
		rows, _ := qa105Export(t, tr.rostered, tr.manager, "?lang=th")
		date := datefmt.Date(tr.month.Date(20), "th")
		// AC-11: the Thai file's date carries the Buddhist-era year, not
		// the Gregorian one.
		if be, ce := fmt.Sprint(tr.month.Year+543), fmt.Sprint(tr.month.Year); !strings.HasSuffix(date, " "+be) || strings.Contains(date, ce) {
			t.Errorf("Thai date = %q, want the Buddhist-era year %s", date, be)
		}
		if open := qa105Line(t, rows, date); qa105Cell(open, 6) != "ว่าง" {
			t.Errorf("open vacancy = %q, want ว่าง", open)
		}
	})
}

// AC-51: lines run by date and start, one per shift, including two on one
// day; a name that looks like a formula stays a value.
func TestAC51QA105EveryShiftOnceInOrder(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	eve := r.addPerson(t, "N0009", "=1+1", r.ward.ID)
	r.addShift(t, r.cat, r.night, 3)
	r.addShift(t, r.ann, r.morning, 3)
	r.addShift(t, eve, r.morning, 1)
	r.publish(t)
	rows, _ := qa105Export(t, r, r.manager, "?lang=en")
	want := [][]string{
		{r.month.Date(1), "ช", "Morning", "08:00", "16:00", "N0009", "=1+1", "=1+1"},
		{r.month.Date(3), "ช", "Morning", "08:00", "16:00", "N0001", "Ann", "Ann"},
		{r.month.Date(3), "ด", "Night", "20:00", "08:00", "N0002", "Cat", "Cat"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %q, want %q", rows, want)
	}
	for i := range want {
		if !slices.Equal(rows[i], want[i]) {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

// AC-51: without ?lang= the file is in the organisation's default language,
// whichever it is; ?lang= overrides it.
func TestAC51QA105TheOrganisationsLanguageIsTheDefault(t *testing.T) {
	tr := setUpTrading(t)
	tr.admin.mustDo(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 24, "defaultLanguage": "en"}, http.StatusOK)
	t.Run("AC-51/English by default", func(t *testing.T) {
		rows, sheets := qa105Export(t, tr.rostered, tr.manager, "")
		if !slices.Equal(sheets, []string{"Roster"}) || qa105Line(t, rows, tr.month.Date(10))[6] != "Ann" {
			t.Errorf("sheets = %q, rows = %q", sheets, rows)
		}
	})
	t.Run("AC-51/Thai when asked", func(t *testing.T) {
		if _, sheets := qa105Export(t, tr.rostered, tr.manager, "?lang=th"); !slices.Equal(sheets, []string{"ตารางเวร"}) {
			t.Errorf("sheets = %q", sheets)
		}
	})
	t.Run("AC-51/an unknown language falls back to the default", func(t *testing.T) {
		if _, sheets := qa105Export(t, tr.rostered, tr.manager, "?lang=fr"); !slices.Equal(sheets, []string{"Roster"}) {
			t.Errorf("sheets = %q", sheets)
		}
	})
}

// AC-51 and AC-58: a month that is not a month is refused, and another
// organisation's published month is not found.
func TestAC51QA105BoundariesOfTheRoute(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	other.addShift(t, other.ann, other.morning, 2)
	other.publish(t)
	t.Run("AC-51/a month that is not YYYY-MM is invalid", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodGet, "/api/v1/units/"+r.ward.ID+"/rosters/2026-13/export", nil),
			http.StatusUnprocessableEntity, "month_invalid")
	})
	t.Run("AC-58/their unit is not found by our Roster Manager or Org Admin", func(t *testing.T) {
		path := other.rosterPath(other.ward.ID) + "/export"
		expectError(t, r.manager.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
		expectError(t, r.admin.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
	})
	t.Run("AC-58/a unit id that is not a uuid is not found", func(t *testing.T) {
		expectError(t, r.admin.do(http.MethodGet, "/api/v1/units/not-a-uuid/rosters/"+r.month.String()+"/export", nil),
			http.StatusNotFound, "not_found")
	})
	t.Run("AC-51/their export still works for them", func(t *testing.T) {
		rows, _ := qa105Export(t, other, other.manager, "?lang=en")
		if len(rows) != 1 || qa105Cell(rows[0], 6) != "Ann" {
			t.Errorf("rows = %q", rows)
		}
	})
}
