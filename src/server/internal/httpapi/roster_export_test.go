package httpapi

import (
	"bytes"
	"net/http"
	"slices"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// exportedRows returns the lines of an export's sheet below its title.
func exportedRows(t *testing.T, b templateBody, sheet string) [][]string {
	t.Helper()
	book, err := excelize.OpenReader(bytes.NewReader(b.File))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	rows, err := book.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	return rows[1:]
}

// AC-51: a Roster Manager exports a published month, each shift with the
// person who holds it after the approved trades.
func TestAC51ARosterManagerExportsThePublishedMonth(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{"requestId": cat.ID}, http.StatusOK)
	path := tr.rosterPath(tr.ward.ID) + "/export"
	t.Run("AC-51/each shift with its holder after the trade", func(t *testing.T) {
		got := decodeBody[templateBody](t, tr.manager.mustDo(http.MethodGet, path+"?lang=en", nil, http.StatusOK))
		if got.FileName != "Ward 5A "+tr.month.String()+".xlsx" {
			t.Errorf("file name = %q", got.FileName)
		}
		rows := exportedRows(t, got, "Roster")
		want := [][]string{
			{"Date", "Code", "Shift", "Starts", "Ends", "Staff ID", "Holder", "Rostered", "Traded"},
			{tr.month.Date(10), "ช", "Morning", "08:00", "16:00", "N0002", "Cat", "Ann", "Yes"},
			{tr.month.Date(12), "ช", "Morning", "08:00", "16:00", "N0002", "Cat", "Cat"},
		}
		if len(rows) != len(want) {
			t.Fatalf("rows = %q", rows)
		}
		for i := range want {
			if !slices.Equal(rows[i], want[i]) {
				t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
			}
		}
	})
	t.Run("AC-51/in the organisation's language unless asked", func(t *testing.T) {
		got := decodeBody[templateBody](t, tr.manager.mustDo(http.MethodGet, path, nil, http.StatusOK))
		if rows := exportedRows(t, got, "ตารางเวร"); len(rows) != 3 || rows[1][6] != "Cat" || rows[1][8] != "ใช่" {
			t.Errorf("rows = %q", rows)
		}
	})
	t.Run("AC-51/someone without roster.manage at the unit is refused", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-51/a month without a roster is not found", func(t *testing.T) {
		next := tr.ward.ID + "/rosters/" + tr.month.Next().String() + "/export"
		expectError(t, tr.manager.do(http.MethodGet, "/api/v1/units/"+next, nil), http.StatusNotFound, "not_found")
	})
}

// AC-51: only a published month is exported.
func TestAC51ADraftIsNotExported(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 3)
	if got := r.getRoster(t, r.manager); got.Status != roster.StatusDraft {
		t.Fatalf("roster status = %q, want draft", got.Status)
	}
	expectError(t, r.manager.do(http.MethodGet, r.rosterPath(r.ward.ID)+"/export", nil), http.StatusConflict, "roster_not_published")
}
