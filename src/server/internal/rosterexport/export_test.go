package rosterexport_test

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterexport"
)

var november = roster.Month{Year: 2026, Month: time.November}

// AC-51: the workbook lists each shift with who holds it now, who the
// roster gave it to, and a vacancy as such.
func TestAC51TheWorkbookListsEachShiftWithItsHolder(t *testing.T) {
	rows := []rosterexport.Row{
		{Date: "2026-11-01", Code: "ช", Label: "Morning", Starts: "08:00", Ends: "16:00", HolderStaffID: "00123", Holder: "Ann", Rostered: "Ann"},
		{Date: "2026-11-02", Code: "ด", Label: "Night", Starts: "20:00", Ends: "08:00", HolderStaffID: "N002", Holder: "Cat", Rostered: "Ann", Traded: true},
		{Date: "2026-11-03", Code: "ช", Label: "Morning", Starts: "08:00", Ends: "16:00"},
		{Date: "2026-11-04", Code: "ช", Label: "Morning", Starts: "08:00", Ends: "16:00", HolderStaffID: "N003", Holder: "=1+1", Rostered: "Dee"},
	}
	for _, tc := range []struct {
		lang, sheet, title string
		want               [][]string
	}{
		{"en", "Roster", "Roster of Ward 5A, 2026-11", [][]string{
			{"Date", "Code", "Shift", "Starts", "Ends", "Staff ID", "Holder", "Rostered", "Traded"},
			{"2026-11-01", "ช", "Morning", "08:00", "16:00", "00123", "Ann", "Ann"},
			{"2026-11-02", "ด", "Night", "20:00", "08:00", "N002", "Cat", "Ann", "Yes"},
			{"2026-11-03", "ช", "Morning", "08:00", "16:00", "", "Vacancy"},
			{"2026-11-04", "ช", "Morning", "08:00", "16:00", "N003", "=1+1", "Dee"},
		}},
		{"th", "ตารางเวร", "ตารางเวร Ward 5A เดือน 2026-11", [][]string{
			{"วันที่", "รหัส", "เวร", "เริ่ม", "สิ้นสุด", "รหัสพนักงาน", "ผู้ถือเวร", "ตามตารางเดิม", "แลกแล้ว"},
			{"2026-11-01", "ช", "Morning", "08:00", "16:00", "00123", "Ann", "Ann"},
			{"2026-11-02", "ด", "Night", "20:00", "08:00", "N002", "Cat", "Ann", "ใช่"},
			{"2026-11-03", "ช", "Morning", "08:00", "16:00", "", "ว่าง"},
			{"2026-11-04", "ช", "Morning", "08:00", "16:00", "N003", "=1+1", "Dee"},
		}},
	} {
		t.Run("AC-51/"+tc.lang, func(t *testing.T) {
			file, err := rosterexport.Workbook(tc.lang, "Ward 5A", november, rows)
			if err != nil {
				t.Fatal(err)
			}
			book, err := excelize.OpenReader(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			got, err := book.GetRows(tc.sheet)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want)+1 || len(got[0]) != 1 || got[0][0] != tc.title {
				t.Fatalf("rows = %q", got)
			}
			for i, want := range tc.want {
				if !slices.Equal(got[i+1], want) {
					t.Errorf("row %d = %q, want %q", i+2, got[i+1], want)
				}
			}
			if f, err := book.GetCellFormula(tc.sheet, "G6"); err != nil || f != "" {
				t.Errorf("G6 formula = %q, %v; want none", f, err)
			}
		})
	}
	t.Run("AC-51/another language is Thai", func(t *testing.T) {
		file, err := rosterexport.Workbook("fr", "Ward 5A", november, nil)
		if err != nil {
			t.Fatal(err)
		}
		book, err := excelize.OpenReader(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		if got := book.GetSheetList(); !slices.Equal(got, []string{"ตารางเวร"}) {
			t.Errorf("sheets = %q", got)
		}
	})
}
