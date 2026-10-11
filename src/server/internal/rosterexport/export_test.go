package rosterexport_test

import (
	"bytes"
	"slices"
	"strconv"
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
		// Thai dates carry the Buddhist-era year (AC-11).
		{"th", "ตารางเวร", "ตารางเวร Ward 5A เดือน พฤศจิกายน 2569", [][]string{
			{"วันที่", "รหัส", "เวร", "เริ่ม", "สิ้นสุด", "รหัสพนักงาน", "ผู้ถือเวร", "ตามตารางเดิม", "แลกแล้ว"},
			{"1 พ.ย. 2569", "ช", "Morning", "08:00", "16:00", "00123", "Ann", "Ann"},
			{"2 พ.ย. 2569", "ด", "Night", "20:00", "08:00", "N002", "Cat", "Ann", "ใช่"},
			{"3 พ.ย. 2569", "ช", "Morning", "08:00", "16:00", "", "ว่าง"},
			{"4 พ.ย. 2569", "ช", "Morning", "08:00", "16:00", "N003", "=1+1", "Dee"},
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

// AC-51: a name that begins as a formula would, with =, +, - or @, is
// written as a string cell in the text format, so neither opening the file
// nor editing the cell in Excel runs it.
func TestAC51ANameThatLooksLikeAFormulaIsText(t *testing.T) {
	names := []string{"=cmd|' /c calc'!A1", "+1", "-1", "@SUM(1)"}
	rows := make([]rosterexport.Row, 0, len(names))
	for _, n := range names {
		rows = append(rows, rosterexport.Row{Date: "2026-11-01", Code: "=1", Label: "+1", Starts: "08:00", Ends: "16:00",
			HolderStaffID: "-1", Holder: n, Rostered: n})
	}
	file, err := rosterexport.Workbook("en", "@Ward", november, rows)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	cells := []string{"A1"}
	for row := 3; row < 3+len(names); row++ {
		for col := 1; col <= 8; col++ {
			cell, err := excelize.CoordinatesToCellName(col, row)
			if err != nil {
				t.Fatal(err)
			}
			cells = append(cells, cell)
		}
	}
	for _, cell := range cells {
		if f, err := book.GetCellFormula("Roster", cell); err != nil || f != "" {
			t.Errorf("AC-51: %s formula = %q, %v; want none", cell, f, err)
		}
		if typ, err := book.GetCellType("Roster", cell); err != nil || typ != excelize.CellTypeSharedString {
			t.Errorf("AC-51: %s type = %v, %v; want a shared string", cell, typ, err)
		}
		id, err := book.GetCellStyle("Roster", cell)
		if err != nil {
			t.Fatal(err)
		}
		style, err := book.GetStyle(id)
		if err != nil || style.NumFmt != 49 {
			t.Errorf("AC-51: %s style %d = %+v, %v; want the text format, 49", cell, id, style, err)
		}
	}
	for i, n := range names {
		if got, err := book.GetCellValue("Roster", "G"+strconv.Itoa(i+3)); err != nil || got != n {
			t.Errorf("AC-51: G%d = %q, %v; want %q", i+3, got, err, n)
		}
	}
}
