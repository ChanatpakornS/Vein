package rosterimport_test

// QA acceptance tests for VEIN-044 (AC-13 in part): a roster workbook is
// read and matched to staff IDs and shift codes, and every problem is
// reported by line and column. Workbooks are built here with excelize, or
// by rewriting a part of an excelize workbook where excelize cannot write
// the case. Months are worked out from the current year, so no test date
// expires, and no test depends on how long anything takes.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// qaMonth is month of next year.
func qaMonth(month time.Month) roster.Month {
	return roster.Month{Year: time.Now().Year() + 1, Month: month}
}

// qaHeader numbers days days from C1.
func qaHeader(days int) []any {
	h := []any{"Staff ID", "Name"}
	for d := 1; d <= days; d++ {
		h = append(h, d)
	}
	return h
}

// qaPerson is a row for staffID with codes by day.
func qaPerson(staffID any, days map[int]string) []any {
	row := make([]any, 2+31)
	row[0], row[1] = staffID, "someone"
	for d, codes := range days {
		row[1+d] = codes
	}
	return row
}

// qaBook builds a workbook, lets edit fill it, and returns its bytes.
func qaBook(t *testing.T, edit func(f *excelize.File)) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	edit(f)
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// qaRows returns a workbook whose first sheet holds rows from A1 down.
func qaRows(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	return qaBook(t, func(f *excelize.File) { qaSetRows(t, f, rows...) })
}

func qaSetRows(t *testing.T, f *excelize.File, rows ...[]any) {
	t.Helper()
	for i, r := range rows {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
}

// qaRewrite returns an excelize workbook whose part name holds content.
func qaRewrite(t *testing.T, name, content string) []byte {
	t.Helper()
	base := qaBook(t, func(*excelize.File) {})
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	written := false
	for _, e := range zr.File {
		w, err := zw.Create(e.Name)
		if err != nil {
			t.Fatal(err)
		}
		if e.Name == name {
			written = true
			_, err = io.WriteString(w, content)
		} else {
			var rc io.ReadCloser
			if rc, err = e.Open(); err == nil {
				_, err = io.Copy(w, rc)
				rc.Close()
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if !written {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// qaSheet returns a workbook whose first sheet's <sheetData> is sheetData.
func qaSheet(t *testing.T, sheetData string) []byte {
	t.Helper()
	return qaRewrite(t, "xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+
		sheetData+`</sheetData></worksheet>`)
}

// qaStr is an inline-string cell; s is raw XML text.
func qaStr(ref, s string) string {
	return `<c r="` + ref + `" t="inlineStr"><is><t>` + s + `</t></is></c>`
}

// qaHeaderXML is a raw header row numbering days days from C1.
func qaHeaderXML(days int) string {
	var b strings.Builder
	b.WriteString(`<row r="1">` + qaStr("A1", "Staff ID") + qaStr("B1", "Name"))
	for d := 1; d <= days; d++ {
		col, _ := excelize.ColumnNumberToName(2 + d)
		fmt.Fprintf(&b, `<c r="%s1"><v>%d</v></c>`, col, d)
	}
	b.WriteString(`</row>`)
	return b.String()
}

// qaFixture is Hospital → Ward A, Ward B, with Thai shift codes.
type qaFixture struct {
	tree  *org.Tree
	loc   *time.Location
	all   []people.Person
	types []shifttype.Type
}

func qaNewFixture(t *testing.T) qaFixture {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "โรงพยาบาล"},
		{ID: "ward-a", ParentID: "hospital", Name: "หอผู้ป่วย ก"},
		{ID: "ward-b", ParentID: "hospital", Name: "หอผู้ป่วย ข"},
	})
	if err != nil {
		t.Fatal(err)
	}
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	nurse := func(id, staffID, home string) people.Person {
		return people.Person{ID: id, StaffID: staffID, TrackID: "nursing", RankID: "rn", Active: true, HomeUnitID: home}
	}
	doc := people.Person{ID: "doc", StaffID: "D001", TrackID: "medicine", RankID: "intern", Active: true, HomeUnitID: "ward-a"}
	return qaFixture{
		tree: tree, loc: loc,
		all: []people.Person{
			nurse("ann", "N001", "ward-a"), nurse("bob", "1002", "ward-a"), nurse("cid", "01002", "ward-a"),
			nurse("eve", "999999999999999", "ward-a"), nurse("bee", "B002", "ward-a"), nurse("dee", "N004", "ward-b"),
			nurse("fay", qaSerial(qaToday()), "ward-a"), nurse("gus", "N007", "ward-a"), nurse("hal", "7", "ward-a"), doc,
		},
		types: []shifttype.Type{
			{ID: "morning", Code: "ช", Start: 8 * 60, Length: 8 * 60, TrackID: "nursing"},
			{ID: "evening", Code: "บ", Start: 16 * 60, Length: 8 * 60, TrackID: "nursing"},
			{ID: "night", Code: "ด", Start: 0, Length: 8 * 60, TrackID: "nursing"},
			{ID: "afternoon", Code: "บ่าย", Start: 13 * 60, Length: 4 * 60, TrackID: "nursing"},
			{ID: "long", Code: "ชบ", Start: 8 * 60, Length: 16 * 60, TrackID: "nursing"},
			{ID: "slash", Code: "ช/บ", Start: 8 * 60, Length: 16 * 60, TrackID: "nursing", UnitID: "ward-b"},
			{ID: "opd", Code: "OPD", Start: 9 * 60, Length: 8 * 60, TrackID: "medicine"},
		},
	}
}

// qaToday is today's date at midnight UTC.
func qaToday() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// qaSerial is the Excel serial number of a date after 1 March 1900.
func qaSerial(day time.Time) string {
	return fmt.Sprint(int(day.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24))
}

// resolve reads file as month m's roster of unit and resolves it.
func (f qaFixture) resolve(t *testing.T, file []byte, m roster.Month, unit string) ([]rosterimport.Wanted, []rosterimport.Problem) {
	t.Helper()
	rf, err := rosterimport.Read(bytes.NewReader(file))
	if err != nil {
		t.Fatalf("Read = %v", err)
	}
	rows, err := rf.For(m)
	if err != nil {
		t.Fatalf("For = %v", err)
	}
	return rosterimport.Resolve(rows, f.all, f.types, roster.Place{Tree: f.tree, UnitID: unit, Month: m, Loc: f.loc})
}

// typesByDay returns the type IDs of wanted by day.
func typesByDay(wanted []rosterimport.Wanted) map[int][]string {
	got := map[int][]string{}
	for _, w := range wanted {
		got[w.Day] = append(got[w.Day], w.Shift.TypeID)
	}
	return got
}

// AC-13: a malformed or hostile workbook is refused as unreadable or too
// long, within VEIN-031's bounds, and the error never holds cell text.
func TestAC13QAReadRefusesMalformedAndHostileWorkbooks(t *testing.T) {
	plainZip := func() []byte {
		var b bytes.Buffer
		zw := zip.NewWriter(&b)
		w, _ := zw.Create("readme.txt")
		_, _ = io.WriteString(w, "secret")
		_ = zw.Close()
		return b.Bytes()
	}()
	var locked []byte
	{
		f := excelize.NewFile()
		qaSetRows(t, f, qaHeader(30), qaPerson("secret", map[int]string{1: "ช"}))
		var b bytes.Buffer
		if err := f.Write(&b, excelize.Options{Password: "pw"}); err != nil {
			t.Fatal(err)
		}
		f.Close()
		locked = b.Bytes()
	}
	h := qaHeaderXML(31)
	row := func(cells string) string { return h + `<row r="2">` + qaStr("A2", "N001") + cells + `</row>` }
	long := strings.Repeat("secret", 4*32767/6+1)
	deep := strings.Repeat("<x>", 40) + "secret" + strings.Repeat("</x>", 40)
	staff := func(n int) string {
		var b strings.Builder
		b.WriteString(h)
		for i := 2; i <= n+1; i++ {
			fmt.Fprintf(&b, `<row r="%d">%s</row>`, i, qaStr(fmt.Sprintf("A%d", i), fmt.Sprintf("N%05d", i)))
		}
		return b.String()
	}
	for _, c := range []struct {
		name string
		file []byte
		want error
	}{
		{"AC-13/an empty file", nil, sheet.ErrUnreadable},
		{"AC-13/a CSV file", []byte("Staff ID,Name,1\nsecret,Ann,ช\n"), sheet.ErrUnreadable},
		{"AC-13/an old .xls (OLE2) file", append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 504)...), sheet.ErrUnreadable},
		{"AC-13/a zip that is no workbook", plainZip, sheet.ErrUnreadable},
		{"AC-13/a truncated workbook", qaRows(t, qaHeader(30), qaPerson("secret", map[int]string{1: "ช"}))[:300], sheet.ErrUnreadable},
		{"AC-13/a password-protected workbook", locked, sheet.ErrUnreadable},
		{"AC-13/a workbook with no sheet", qaRewrite(t, "xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?>`+
			`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheets/></workbook>`), sheet.ErrUnreadable},
		{"AC-13/a sheet that unpacks beyond 64 MiB", qaSheet(t, h+strings.Repeat(" ", 64<<20+1)), sheet.ErrUnreadable},
		{"AC-13/shared strings larger than 16 MiB", qaRewrite(t, "xl/sharedStrings.xml", `<?xml version="1.0" encoding="UTF-8"?>`+
			`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>`+
			strings.Repeat("secret", (16<<20)/6+1)+`</t></si></sst>`), sheet.ErrUnreadable},
		{"AC-13/XML nested too deep in a day's cell", qaSheet(t, row(`<c r="C2" t="inlineStr"><is><t>ช</t>`+deep+`</is></c>`)), sheet.ErrUnreadable},
		{"AC-13/XML nested too deep between rows", qaSheet(t, h+deep), sheet.ErrUnreadable},
		{"AC-13/a day's cell longer than Excel allows", qaSheet(t, row(qaStr("C2", long))), sheet.ErrUnreadable},
		{"AC-13/a day's column repeated to get past the column cap", qaSheet(t, row(qaStr("C2", "ช")+qaStr("C2", "secret"))), sheet.ErrUnreadable},
		{"AC-13/a column before the one before it", qaSheet(t, row(qaStr("E2", "ช")+qaStr("D2", "secret"))), sheet.ErrUnreadable},
		{"AC-13/rows out of order", qaSheet(t, h+`<row r="3">`+qaStr("A3", "N001")+`</row><row r="2">`+qaStr("A2", "secret")+`</row>`), sheet.ErrUnreadable},
		{"AC-13/an unknown cell type", qaSheet(t, row(`<c r="C2" t="secret"><v>1</v></c>`)), sheet.ErrUnreadable},
		{"AC-13/a style that is not a number", qaSheet(t, row(`<c r="C2" s="secret"><v>1</v></c>`)), sheet.ErrUnreadable},
		{"AC-13/broken XML in a day's cell", qaSheet(t, row(qaStr("C2", "ช&secret;"))), sheet.ErrUnreadable},
		{"AC-13/a cell outside a row", qaSheet(t, h+qaStr("A2", "secret")), sheet.ErrUnreadable},
		{"AC-13/only a header and blank rows", qaSheet(t, h+`<row r="2"/><row r="3">`+qaStr("C3", " ")+`</row>`), sheet.ErrNoRows},
		{"AC-13/5,001 people", qaSheet(t, staff(5001)), sheet.ErrTooManyRows},
		{"AC-13/a blank row on line 20,001", qaSheet(t, staff(1)+`<row r="20001"/>`), sheet.ErrTooManyRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := rosterimport.Read(bytes.NewReader(c.file))
			if !errors.Is(err, c.want) || f != nil {
				t.Fatalf("Read = %v, %.300v; want %v", f, err, c.want)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Errorf("Read error %.300q holds cell text", err)
			}
		})
	}
	t.Run("AC-13/5,000 people on a sheet whose last line is 20,000 are read", func(t *testing.T) {
		f, err := rosterimport.Read(bytes.NewReader(qaSheet(t, staff(5000)+`<row r="20000"/>`)))
		if err != nil {
			t.Fatal(err)
		}
		rows, err := f.For(qaMonth(time.January))
		if err != nil || len(rows) != 5000 || rows[4999].Line != 5001 {
			t.Errorf("For = %d rows, %v; want 5,000", len(rows), err)
		}
	})
	t.Run("AC-13/a header that does not number the month never quotes its cells", func(t *testing.T) {
		f, err := rosterimport.Read(bytes.NewReader(qaRows(t, []any{"Staff ID", "Name", 1, "secret"}, qaPerson("N001", nil))))
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.For(qaMonth(time.April))
		var he *rosterimport.HeaderError
		if !errors.As(err, &he) || *he != (rosterimport.HeaderError{Column: "D", Want: 2}) || strings.Contains(err.Error(), "secret") {
			t.Errorf("For = %v; want D1 should be 2, without the cell's text", err)
		}
	})
	t.Run("AC-13/only the first sheet is read", func(t *testing.T) {
		file := qaBook(t, func(f *excelize.File) {
			qaSetRows(t, f, qaHeader(30), qaPerson("N001", map[int]string{1: "ช"}))
			if _, err := f.NewSheet("Other"); err != nil {
				t.Fatal(err)
			}
			r := qaPerson("N004", map[int]string{1: "ช"})
			if err := f.SetSheetRow("Other", "A2", &r); err != nil {
				t.Fatal(err)
			}
		})
		wanted, problems := qaNewFixture(t).resolve(t, file, qaMonth(time.April), "ward-a")
		if len(problems) != 0 || len(wanted) != 1 || wanted[0].Shift.HolderID != "ann" {
			t.Errorf("Resolve = %+v, %+v; want Ann's one morning", wanted, problems)
		}
	})
	t.Run("AC-13/cells past the last day's column, up to XFD, leave out their row", func(t *testing.T) {
		file := qaSheet(t, qaHeaderXML(31)+
			`<row r="2">`+qaStr("A2", "N001")+qaStr("C2", "ช")+qaStr("AH2", "ช")+`</row>`+
			`<row r="3">`+qaStr("A3", "B002")+qaStr("C3", "ช")+qaStr("XFD3", "secret")+`</row>`+
			`<row r="4">`+qaStr("A4", "1002")+qaStr("C4", "ช")+`</row>`+
			`<row r="5">`+qaStr("XFD5", "x")+`</row>`)
		wanted, problems := qaNewFixture(t).resolve(t, file, qaMonth(time.January), "ward-a")
		want := []rosterimport.Problem{
			{Line: 2, Column: "", Code: "cell_outside_template"},
			{Line: 3, Column: "", Code: "cell_outside_template"},
			{Line: 5, Column: "A", Code: "staff_id_missing"},
		}
		if !reflect.DeepEqual(problems, want) || len(wanted) != 1 || wanted[0].Shift.HolderID != "bob" {
			t.Errorf("Resolve = %+v,\n%+v;\nwant only Bob's shift and\n%+v", wanted, problems, want)
		}
	})
	t.Run("AC-13/invalid UTF-8 in a code is refused whole or reported on its day", func(t *testing.T) {
		file := qaSheet(t, qaHeaderXML(30)+
			`<row r="2">`+qaStr("A2", "N001")+qaStr("C2", "\xff")+qaStr("D2", "ช")+`</row>`+
			`<row r="3">`+qaStr("A3", "B002")+qaStr("C3", "ช")+`</row>`)
		rf, err := rosterimport.Read(bytes.NewReader(file))
		if errors.Is(err, sheet.ErrUnreadable) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		rows, err := rf.For(qaMonth(time.April))
		if err != nil {
			t.Fatal(err)
		}
		f := qaNewFixture(t)
		m := qaMonth(time.April)
		wanted, problems := rosterimport.Resolve(rows, f.all, f.types, roster.Place{Tree: f.tree, UnitID: "ward-a", Month: m, Loc: f.loc})
		want := []rosterimport.Problem{{Line: 2, Column: "C", Day: 1, Code: "code_unknown"}}
		if !reflect.DeepEqual(problems, want) || len(wanted) != 2 {
			t.Errorf("Resolve = %+v,\n%+v;\nwant Ann's day 2 and Bee's day 1 and\n%+v", wanted, problems, want)
		}
	})
}

// AC-13: Thai shift codes match their types exactly, whether written as
// shared or inline strings, around blanks Excel users type, and only for
// the person's track and unit.
func TestAC13QAThaiCodes(t *testing.T) {
	f := qaNewFixture(t)
	m := qaMonth(time.April)
	t.Run("AC-13/Thai codes of the person's track at the unit", func(t *testing.T) {
		wanted, problems := f.resolve(t, qaRows(t, qaHeader(m.Days()), qaPerson("N001", map[int]string{
			1: "ช", 2: "บ่าย", 3: " ด​", 4: "ชบ", 5: "ช/บ", 6: "OPD", 7: "ข", 8: "บ่า", 9: "บา่ย",
		})), m, "ward-a")
		want := map[int][]string{1: {"morning"}, 2: {"afternoon"}, 3: {"night"}, 4: {"long"}, 5: {"morning", "evening"}}
		wantProblems := []rosterimport.Problem{
			{Line: 2, Column: "H", Day: 6, Code: "code_unknown"},
			{Line: 2, Column: "I", Day: 7, Code: "code_unknown"},
			{Line: 2, Column: "J", Day: 8, Code: "code_unknown"},
			{Line: 2, Column: "K", Day: 9, Code: "code_unknown"},
		}
		if got := typesByDay(wanted); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(problems, wantProblems) {
			t.Errorf("Resolve = %v,\n%+v;\nwant %v and\n%+v", got, problems, want, wantProblems)
		}
		for _, w := range wanted {
			if w.Shift.Date != m.Date(w.Day) || w.Line != 2 {
				t.Errorf("shift %+v is not on day %d of %v", w.Shift, w.Day, m)
			}
		}
	})
	t.Run("AC-13/a Thai code holding / is one code where the unit has it", func(t *testing.T) {
		wanted, problems := f.resolve(t, qaRows(t, qaHeader(m.Days()), qaPerson("N004", map[int]string{
			1: "ช/บ", 2: " ช/บ ", 3: "ช/บ/ด", 4: "ช / บ",
		})), m, "ward-b")
		want := map[int][]string{1: {"slash"}, 2: {"slash"}, 3: {"morning", "evening", "night"}, 4: {"morning", "evening"}}
		if got := typesByDay(wanted); len(problems) != 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("Resolve = %v, %+v; want %v", got, problems, want)
		}
	})
	t.Run("AC-13/Thai codes in inline strings", func(t *testing.T) {
		wanted, problems := f.resolve(t, qaSheet(t, qaHeaderXML(m.Days())+
			`<row r="2">`+qaStr("A2", "N001")+qaStr("C2", "ช")+qaStr("D2", "บ่าย")+qaStr("E2", "ช/บ")+`</row>`), m, "ward-a")
		want := map[int][]string{1: {"morning"}, 2: {"afternoon"}, 3: {"morning", "evening"}}
		if got := typesByDay(wanted); len(problems) != 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("Resolve = %v, %+v; want %v", got, problems, want)
		}
	})
	t.Run("AC-13/a nurse's code is unknown to a doctor", func(t *testing.T) {
		wanted, problems := f.resolve(t, qaRows(t, qaHeader(m.Days()), qaPerson("D001", map[int]string{1: "OPD", 2: "ช"})), m, "ward-a")
		want := []rosterimport.Problem{{Line: 2, Column: "D", Day: 2, Code: "code_unknown"}}
		if got := typesByDay(wanted); !reflect.DeepEqual(got, map[int][]string{1: {"opd"}}) || !reflect.DeepEqual(problems, want) {
			t.Errorf("Resolve = %v, %+v; want the OPD shift and %+v", got, problems, want)
		}
	})
}

// AC-13 with open question 3: a cell is taken whole, then split on spaces,
// commas or "/" into at most three codes; a cell with a code no type has, or
// more than three, names no shift that day and is reported.
func TestAC13QASplittingCells(t *testing.T) {
	f := qaNewFixture(t)
	m := qaMonth(time.April)
	cases := []struct {
		name  string
		cell  string
		types []string // nil when the day is a problem
		code  string
	}{
		{"AC-13/two codes split on a space", "ช บ", []string{"morning", "evening"}, ""},
		{"AC-13/two codes split on a comma", "ช,บ", []string{"morning", "evening"}, ""},
		{"AC-13/two codes split on a slash", "ช/บ", []string{"morning", "evening"}, ""},
		{"AC-13/three codes split on mixed separators", "ช , บ / ด", []string{"morning", "evening", "night"}, ""},
		{"AC-13/separators repeated", "ช//บ,,", []string{"morning", "evening"}, ""},
		{"AC-13/separators at both ends", "/ช/", []string{"morning"}, ""},
		{"AC-13/codes on two lines of a cell (Alt+Enter)", "ช\nบ", []string{"morning", "evening"}, ""},
		{"AC-13/codes split on a tab", "ช\tบ", []string{"morning", "evening"}, ""},
		{"AC-13/codes split on a no-break space", "ช บ", []string{"morning", "evening"}, ""},
		{"AC-13/one code twice", "ช/ช", []string{"morning", "morning"}, ""},
		{"AC-13/a multi-letter Thai code beside another", "บ่าย ด", []string{"afternoon", "night"}, ""},
		{"AC-13/three codes, the most a day may have", "ช บ ด", []string{"morning", "evening", "night"}, ""},
		{"AC-13/four codes are too many", "ช บ ด ช", nil, "too_many_codes"},
		{"AC-13/five codes are too many", "ช,บ,ด,ช,บ", nil, "too_many_codes"},
		{"AC-13/one unknown code leaves out the whole day", "ช/X", nil, "code_unknown"},
		{"AC-13/a semicolon is not a separator", "ช;บ", nil, "code_unknown"},
		{"AC-13/a cell of a slash alone names no code", "/", nil, "code_unknown"},
		{"AC-13/a cell of separators alone names no code", " , / ", nil, "code_unknown"},
	}
	if len(cases) > m.Days() {
		t.Fatal("more cases than days")
	}
	days := map[int]string{}
	for i, c := range cases {
		days[i+1] = c.cell
	}
	wanted, problems := f.resolve(t, qaRows(t, qaHeader(m.Days()), qaPerson("N001", days)), m, "ward-a")
	got := typesByDay(wanted)
	byDay := map[int]rosterimport.Problem{}
	for _, p := range problems {
		byDay[p.Day] = p
	}
	for i, c := range cases {
		d := i + 1
		t.Run(c.name, func(t *testing.T) {
			col, _ := excelize.ColumnNumberToName(2 + d)
			if !reflect.DeepEqual(got[d], c.types) {
				t.Errorf("cell %q: shifts %v, want %v", c.cell, got[d], c.types)
			}
			p, reported := byDay[d]
			switch {
			case c.code == "" && reported:
				t.Errorf("cell %q: problem %+v, want none", c.cell, p)
			case c.code != "" && p != (rosterimport.Problem{Line: 2, Column: col, Day: d, Code: c.code}):
				t.Errorf("cell %q: problem %+v, want %s in %s2", c.cell, p, c.code, col)
			}
		})
	}
}

// AC-13: a day past the month's last day that names a shift is reported in
// its column and gives no shift; the header must number exactly the month's
// days.
func TestAC13QADatesOutsideTheMonth(t *testing.T) {
	f := qaNewFixture(t)
	feb := qaMonth(time.February)
	last := feb.Days() // 28 or 29
	t.Run("AC-13/February's days past its last are reported, its own days are shifts", func(t *testing.T) {
		days := map[int]string{1: "ช", last: "ด"}
		for d := last + 1; d <= 31; d++ {
			days[d] = "ช"
		}
		days[31] = "X" // an unknown code past the month is still outside it
		wanted, problems := f.resolve(t, qaRows(t, qaHeader(last), qaPerson("N001", days)), feb, "ward-a")
		var want []rosterimport.Problem
		for d := last + 1; d <= 31; d++ {
			col, _ := excelize.ColumnNumberToName(2 + d)
			want = append(want, rosterimport.Problem{Line: 2, Column: col, Day: d, Code: "day_outside_month"})
		}
		if !reflect.DeepEqual(problems, want) {
			t.Errorf("problems = %+v,\nwant %+v", problems, want)
		}
		var dates []string
		for _, w := range wanted {
			dates = append(dates, w.Shift.Date)
		}
		if want := []string{feb.Date(1), feb.Date(last)}; !reflect.DeepEqual(dates, want) {
			t.Errorf("dates = %v, want %v", dates, want)
		}
	})
	t.Run("AC-13/blank cells past the month are not problems", func(t *testing.T) {
		wanted, problems := f.resolve(t, qaRows(t, qaHeader(last), qaPerson("N001", map[int]string{1: "ช", 30: " ", 31: "​"})), feb, "ward-a")
		if len(problems) != 0 || len(wanted) != 1 {
			t.Errorf("Resolve = %+v, %+v; want one shift and no problem", wanted, problems)
		}
	})
	t.Run("AC-13/day 31 of a 30-day month", func(t *testing.T) {
		apr := qaMonth(time.April)
		wanted, problems := f.resolve(t, qaRows(t, qaHeader(30), qaPerson("N001", map[int]string{30: "ช", 31: "ช"})), apr, "ward-a")
		want := []rosterimport.Problem{{Line: 2, Column: "AG", Day: 31, Code: "day_outside_month"}}
		if !reflect.DeepEqual(problems, want) || len(wanted) != 1 || wanted[0].Shift.Date != apr.Date(30) {
			t.Errorf("Resolve = %+v, %+v; want day 30's shift and %+v", wanted, problems, want)
		}
	})
	t.Run("AC-13/day 31 of a 31-day month is a shift", func(t *testing.T) {
		jan := qaMonth(time.January)
		wanted, problems := f.resolve(t, qaRows(t, qaHeader(31), qaPerson("N001", map[int]string{31: "ด"})), jan, "ward-a")
		if len(problems) != 0 || len(wanted) != 1 || wanted[0].Shift.Date != jan.Date(31) || wanted[0].Column != "AG" {
			t.Errorf("Resolve = %+v, %+v; want day 31's night", wanted, problems)
		}
	})
	t.Run("AC-13/one file read for months it does not fit", func(t *testing.T) {
		rf, err := rosterimport.Read(bytes.NewReader(qaRows(t, qaHeader(last), qaPerson("N001", map[int]string{1: "ช"}))))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := rf.For(feb); err != nil {
			t.Errorf("For(%v) = %v", feb, err)
		}
		col, _ := excelize.ColumnNumberToName(3 + last)
		var he *rosterimport.HeaderError
		if _, err := rf.For(qaMonth(time.January)); !errors.As(err, &he) || *he != (rosterimport.HeaderError{Column: col, Want: last + 1}) {
			t.Errorf("For(January) = %v; want %s1 should be %d", err, col, last+1)
		}
		rf, err = rosterimport.Read(bytes.NewReader(qaRows(t, qaHeader(31), qaPerson("N001", nil))))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := rf.For(feb); !errors.As(err, &he) || *he != (rosterimport.HeaderError{Column: col}) || !errors.Is(err, rosterimport.ErrHeader) {
			t.Errorf("For(February) of a 31-day header = %v; want %s1 should be empty", err, col)
		}
	})
}

// AC-13: an unknown staff ID is reported on its line in column A and its
// row gives no shift, whatever else it holds; the other rows still do.
func TestAC13QAUnknownStaffIDs(t *testing.T) {
	f := qaNewFixture(t)
	m := qaMonth(time.April)
	file := qaSheet(t, qaHeaderXML(30)+
		`<row r="2">`+qaStr("A2", "N001")+qaStr("C2", "ช")+`</row>`+
		`<row r="4">`+qaStr("A4", "Z999")+qaStr("C4", "ช")+qaStr("D4", "X")+qaStr("AG4", "ช")+`</row>`+
		`<row r="5">`+qaStr("A5", "N0001")+qaStr("C5", "ช")+`</row>`+
		`<row r="9">`+qaStr("A9", " b002 ")+qaStr("C9", "บ")+`</row>`+
		`<row r="10">`+qaStr("A10", "N‌001")+qaStr("C10", "ช")+`</row>`+
		`<row r="11">`+qaStr("A11", "ไม่มี")+qaStr("C11", "ช")+`</row>`+
		`<row r="12">`+qaStr("A12", "N004")+qaStr("C12", "ช")+`</row>`)
	wanted, problems := f.resolve(t, file, m, "ward-a")
	want := []rosterimport.Problem{
		{Line: 4, Column: "A", Code: "staff_id_unknown"},
		{Line: 5, Column: "A", Code: "staff_id_unknown"},
		{Line: 10, Column: "A", Code: "staff_id_invalid"},
		{Line: 11, Column: "A", Code: "staff_id_unknown"},
		{Line: 12, Column: "A", Code: "not_member"},
	}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems = %+v,\nwant %+v", problems, want)
	}
	type got struct {
		holder string
		line   int
	}
	var holders []got
	for _, w := range wanted {
		holders = append(holders, got{w.Shift.HolderID, w.Line})
	}
	if want := []got{{"ann", 2}, {"bee", 9}}; !reflect.DeepEqual(holders, want) {
		t.Errorf("shifts = %+v, want %+v (Bee matched in any case and blanks)", holders, want)
	}
}

// AC-13: a staff ID typed as a number reads as the ID it shows, a whole
// number in any format as its digits, unless its format pads it; a cell that
// holds no ID as typed, such as a fraction, a date with a time or an error,
// is staff_id_invalid.
func TestAC13QAStaffIDCellsThatAreNumbersOrDates(t *testing.T) {
	f := qaNewFixture(t)
	m := qaMonth(time.April)
	ptr := func(s string) *string { return &s }
	styled := func(value any, style *excelize.Style) []byte {
		return qaBook(t, func(x *excelize.File) {
			qaSetRows(t, x, qaHeader(30), qaPerson(value, map[int]string{1: "ช"}))
			if style == nil {
				return
			}
			s, err := x.NewStyle(style)
			if err != nil {
				t.Fatal(err)
			}
			if err := x.SetCellStyle("Sheet1", "A2", "A2", s); err != nil {
				t.Fatal(err)
			}
		})
	}
	raw := func(cell string) []byte {
		return qaSheet(t, qaHeaderXML(30)+`<row r="2">`+cell+qaStr("C2", "ช")+`</row>`)
	}
	today := qaToday()
	for _, c := range []struct {
		name   string
		file   []byte
		holder string // "" when the row is a problem
		code   string
	}{
		{"AC-13/a whole number", styled(1002, nil), "bob", ""},
		{"AC-13/a whole number as text", styled("1002", nil), "bob", ""},
		{"AC-13/a whole number with a thousands separator", styled(1002, &excelize.Style{NumFmt: 3}), "bob", ""},
		{"AC-13/a whole number with two decimals shown", styled(1002, &excelize.Style{NumFmt: 2}), "bob", ""},
		{"AC-13/a whole number in a date format", styled(1002, &excelize.Style{NumFmt: 14}), "bob", ""},
		{"AC-13/a whole number in a long date format", styled(1002, &excelize.Style{NumFmt: 22}), "bob", ""},
		{"AC-13/a whole number padded by its format", styled(1002, &excelize.Style{CustomNumFmt: ptr("00000")}), "cid", ""},
		{"AC-13/a whole number whose format writes the staff ID's letters", styled(7, &excelize.Style{CustomNumFmt: ptr(`"N"000`)}), "gus", ""},
		{"AC-13/the largest whole number Excel keeps exactly", styled(999999999999999, nil), "eve", ""},
		{"AC-13/a date typed as a date reads as its serial number", styled(today, nil), "fay", ""},
		{"AC-13/a formula's saved whole number", raw(`<c r="A2"><f>1000+2</f><v>1002</v></c>`), "bob", ""},
		{"AC-13/a whole number written in exponent form", raw(`<c r="A2"><v>1.002E3</v></c>`), "bob", ""},
		{"AC-13/a number past 15 digits", raw(`<c r="A2"><v>1000000000000000</v></c>`), "", "staff_id_invalid"},
		{"AC-13/a fraction", styled(1002.5, nil), "", "staff_id_invalid"},
		{"AC-13/a negative number", styled(-1002, nil), "", "staff_id_invalid"},
		{"AC-13/a date with a time of day", styled(today.Add(13*time.Hour+30*time.Minute), nil), "", "staff_id_invalid"},
		{"AC-13/an ISO date cell", raw(`<c r="A2" t="d"><v>` + today.Format("2006-01-02") + `</v></c>`), "", "staff_id_invalid"},
		{"AC-13/an error value", raw(`<c r="A2" t="e"><v>#N/A</v></c>`), "", "staff_id_invalid"},
		{"AC-13/TRUE", styled(true, nil), "", "staff_id_invalid"},
		{"AC-13/an empty styled cell", raw(`<c r="A2" s="0"/>`), "", "staff_id_missing"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wanted, problems := f.resolve(t, c.file, m, "ward-a")
			if c.code == "" {
				if len(problems) != 0 || len(wanted) != 1 || wanted[0].Shift.HolderID != c.holder {
					t.Errorf("Resolve = %+v, %+v; want %s's shift", wanted, problems, c.holder)
				}
				return
			}
			want := []rosterimport.Problem{{Line: 2, Column: "A", Code: c.code}}
			if len(wanted) != 0 || !reflect.DeepEqual(problems, want) {
				t.Errorf("Resolve = %+v, %+v; want %+v", wanted, problems, want)
			}
		})
	}
}
