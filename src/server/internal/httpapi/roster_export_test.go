package httpapi

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/datefmt"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterexport"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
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
		rows := exportedRows(t, got, "ตารางเวร")
		if len(rows) != 3 || rows[1][6] != "Cat" || rows[1][8] != "ใช่" {
			t.Fatalf("rows = %q", rows)
		}
		// AC-11: a Thai file's dates carry the Buddhist-era year.
		if want := datefmt.Date(tr.month.Date(10), "th"); rows[1][0] != want {
			t.Errorf("date = %q, want %q", rows[1][0], want)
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

// AC-51: a shift whose holder or rostered holder is not among the people
// read is an error, never a vacancy or a blank; a vacancy the roster posted
// is one.
func TestAC51ExportRowsNeverHideAHolder(t *testing.T) {
	const (
		typeID = "11111111-1111-4111-8111-111111111111"
		annID  = "22222222-2222-4222-8222-222222222222"
		catID  = "33333333-3333-4333-8333-333333333333"
	)
	types := []shifttype.Type{{ID: typeID, Code: "ช", Label: "Morning"}}
	ann := people.Person{ID: annID, StaffID: "N0001", Name: "Ann"}
	start := time.Date(2026, 11, 3, 1, 0, 0, 0, time.UTC)
	shift := func(holder, rostered string) roster.Shift {
		return roster.Shift{ID: "s1", Date: "2026-11-03", TypeID: typeID, HolderID: holder, RosteredHolderID: rostered,
			StartsAt: start, EndsAt: start.Add(8 * time.Hour)}
	}
	bangkok := time.FixedZone("ICT", 7*60*60)
	t.Run("AC-51/a holder and a vacancy", func(t *testing.T) {
		got, err := exportRows([]roster.Shift{shift(strings.ToUpper(annID), annID), shift("", "")}, types, []people.Person{ann}, bangkok)
		if err != nil {
			t.Fatal(err)
		}
		want := []rosterexport.Row{
			{Date: "2026-11-03", Code: "ช", Label: "Morning", Starts: "08:00", Ends: "16:00", HolderStaffID: "N0001", Holder: "Ann", Rostered: "Ann"},
			{Date: "2026-11-03", Code: "ช", Label: "Morning", Starts: "08:00", Ends: "16:00"},
		}
		if !slices.Equal(got, want) {
			t.Errorf("rows = %+v, want %+v", got, want)
		}
	})
	for _, tc := range []struct{ name, holder, rostered string }{
		{"a holder not read", catID, annID},
		{"a rostered holder not read", annID, catID},
	} {
		t.Run("AC-51/"+tc.name+" is an error", func(t *testing.T) {
			if got, err := exportRows([]roster.Shift{shift(tc.holder, tc.rostered)}, types, []people.Person{ann}, bangkok); err == nil {
				t.Errorf("rows = %+v, want an error", got)
			}
		})
	}
}

// AC-51: ?lang= picks the language when it is one; otherwise the
// organisation's default, which must itself be one.
func TestAC51ExportLanguage(t *testing.T) {
	for _, tc := range []struct {
		asked, def, want string
		fails            bool
	}{
		{"en", "th", "en", false},
		{"", "en", "en", false},
		{"fr", "th", "th", false},
		{"", "fr", "", true},
		{"", "", "", true},
	} {
		got, err := exportLanguage(tc.asked, tc.def)
		if got != tc.want || (err != nil) != tc.fails {
			t.Errorf("exportLanguage(%q, %q) = %q, %v; want %q, fails %v", tc.asked, tc.def, got, err, tc.want, tc.fails)
		}
	}
}
