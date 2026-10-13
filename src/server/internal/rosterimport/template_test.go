package rosterimport_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
)

// AC-13: the template for a month reads back as the roster it was written
// from, with staff IDs as typed, and lists the codes on a second sheet.
func TestAC13TheTemplateReadsBackAsItsRoster(t *testing.T) {
	for _, m := range []roster.Month{november, {Year: 2027, Month: time.February}, {Year: 2027, Month: time.January}} {
		t.Run("AC-13/"+m.String(), func(t *testing.T) {
			ann := rosterimport.TemplateRow{StaffID: "00123", Name: "Ann"}
			ann.Days[0], ann.Days[m.Days()-1] = []string{"ช"}, []string{"ช", "บ"}
			ids := []string{"00123", "N002", "1e5", "0012-3"}
			file, err := rosterimport.Template(m, []rosterimport.TemplateRow{ann, {StaffID: ids[1], Name: "Ben"},
				{StaffID: ids[2], Name: "Cat"}, {StaffID: ids[3], Name: "Dee"}},
				[]rosterimport.Code{{Code: "ด", Label: "Night", Track: "Nursing", Start: 20 * 60, Length: 12 * 60}})
			if err != nil {
				t.Fatal(err)
			}
			f, err := rosterimport.Read(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			rows, err := f.For(m)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != len(ids) || rows[0].Days[0] != "ช" || rows[0].Days[m.Days()-1] != "ช บ" || rows[1].Days != ([31]string{}) {
				t.Fatalf("rows = %+v", rows)
			}
			for i, id := range ids {
				if rows[i].StaffID != id || rows[i].StaffIDNotAnID || rows[i].Beyond {
					t.Errorf("row %d = %+v, want staff ID %q as typed", i, rows[i], id)
				}
			}
			book, err := excelize.OpenReader(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			if got := book.GetSheetList(); len(got) != 2 || got[0] != "Roster" || got[1] != "Codes" {
				t.Errorf("sheets = %q", got)
			}
			for i := range ids {
				cell := "A" + string(rune('2'+i))
				if typ, err := book.GetCellType("Roster", cell); err != nil || typ == excelize.CellTypeNumber || typ == excelize.CellTypeUnset {
					t.Errorf("%s is of type %v, %v; want text", cell, typ, err)
				}
			}
			codes, err := book.GetRows("Codes")
			if err != nil || len(codes) != 2 || codes[1][0] != "ด" || codes[1][1] != "Night" || codes[1][2] != "Nursing" ||
				codes[1][3] != "20:00" || codes[1][4] != "08:00" {
				t.Errorf("codes = %q, %v", codes, err)
			}
		})
	}
}

// AC-13: a unit with no one to list still gets a template with its header.
func TestAC13ATemplateOfNoOneHasItsHeader(t *testing.T) {
	file, err := rosterimport.Template(november, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	rows, err := book.GetRows("Roster")
	if err != nil || len(rows) != 1 || len(rows[0]) != 2+november.Days() || rows[0][2] != "1" || rows[0][31] != "30" {
		t.Errorf("rows = %q, %v", rows, err)
	}
}

// A typed staff ID stays text: the template's staff ID column is formatted
// as text, so an ID typed into a new row keeps its leading zeros.
func TestTheTemplatesStaffIDColumnIsText(t *testing.T) {
	file, err := rosterimport.Template(november, []rosterimport.TemplateRow{{StaffID: "007", Name: "Bond"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for _, cell := range []string{"A2", "A50"} {
		style, err := book.GetCellStyle("Roster", cell)
		if err != nil {
			t.Fatal(err)
		}
		s, err := book.GetStyle(style)
		if err != nil || s.NumFmt != 49 {
			t.Errorf("%s's style = %+v, %v; want the text format, 49", cell, s, err)
		}
	}
}
