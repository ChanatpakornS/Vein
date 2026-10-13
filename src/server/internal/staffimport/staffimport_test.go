package staffimport_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// workbook returns an .xlsx file whose first sheet holds rows.
func workbook(t *testing.T, rows ...[]any) []byte {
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

var header = []any{"Staff ID", "Name", "Track", "Rank", "Home unit"}

// AC-05: the staff list is read from the first sheet, after its header, one
// person per row, skipping blank rows.
func TestAC05ReadTakesOnePersonPerRow(t *testing.T) {
	rows, err := staffimport.Read(bytes.NewReader(workbook(t,
		header,
		[]any{"N001", "Ann", "Nursing", "RN", "Ward 5A"},
		[]any{},
		[]any{1002, " Bea ", "Nursing", "PN", "Surgery / Ward 5B"},
	)))
	if err != nil {
		t.Fatal(err)
	}
	want := []staffimport.Row{
		{Line: 2, StaffID: "N001", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5A"},
		{Line: 4, StaffID: "1002", Name: " Bea ", Track: "Nursing", Rank: "PN", HomeUnit: "Surgery / Ward 5B"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v, want %+v", rows, want)
	}
}

// AC-05: a file that is not a workbook, lists no one or lists too many is
// refused whole.
func TestAC05ReadRefusesWhatIsNotAStaffList(t *testing.T) {
	many := [][]any{header}
	for i := range staffimport.MaxRows + 1 {
		many = append(many, []any{fmt.Sprintf("N%05d", i), "Name", "Nursing", "RN", "Ward 5A"})
	}
	for _, c := range []struct {
		name string
		file []byte
		want error
	}{
		{"AC-05/not a workbook", []byte("staff id,name\nN001,Ann\n"), staffimport.ErrUnreadable},
		{"AC-05/only a header", workbook(t, header), staffimport.ErrNoRows},
		{"AC-05/more than 5,000 people", workbook(t, many...), staffimport.ErrTooManyRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := staffimport.Read(bytes.NewReader(c.file)); !errors.Is(err, c.want) {
				t.Errorf("Read = %v, want %v", err, c.want)
			}
		})
	}
}

// fixtureTree is Hospital → Surgery → Ward 5A, Ward 5B; Hospital →
// Medicine → Ward 5A.
func fixtureTree(t *testing.T) *org.Tree {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "s-5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "s-5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
		{ID: "m-5a", ParentID: "medicine", Name: "Ward 5A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

var tracks = []track.Track{
	{ID: "nursing", Name: "Nursing", Ranks: []track.Rank{{ID: "pn", Name: "PN", Level: 1}, {ID: "rn", Name: "RN", Level: 2}}},
	{ID: "medicine", Name: "Medicine", Ranks: []track.Rank{{ID: "intern", Name: "Intern", Level: 1}}},
}

// AC-05: each row resolves to a person with one track, one rank of that
// track and one home unit.
func TestAC05ResolveMatchesTracksRanksAndUnits(t *testing.T) {
	got, problems := staffimport.Resolve([]staffimport.Row{
		{Line: 2, StaffID: " N001 ", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 3, StaffID: "N002", Name: "Bea", Track: "Nursing", Rank: "PN", HomeUnit: "Surgery / Ward 5A"},
		{Line: 4, StaffID: "D001", Name: "Dee", Track: "Medicine", Rank: "Intern", HomeUnit: "Hospital/Medicine/Ward 5A"},
	}, tracks, fixtureTree(t))
	want := []people.NewPerson{
		{StaffID: "N001", Name: "Ann", TrackID: "nursing", RankID: "rn", HomeUnitID: "s-5b"},
		{StaffID: "N002", Name: "Bea", TrackID: "nursing", RankID: "pn", HomeUnitID: "s-5a"},
		{StaffID: "D001", Name: "Dee", TrackID: "medicine", RankID: "intern", HomeUnitID: "m-5a"},
	}
	if len(problems) > 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("Resolve = %+v, %+v; want %+v and no problem", got, problems, want)
	}
}

// AC-05: every problem is reported with its line and column, and a row with
// one is left out.
func TestAC05ResolveReportsEveryProblem(t *testing.T) {
	got, problems := staffimport.Resolve([]staffimport.Row{
		{Line: 2, StaffID: "N001", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 3, StaffID: "n001", Name: "Ann again", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 4, StaffID: "", Name: " ", Track: "Pharmacy", Rank: "RN", HomeUnit: "Ward 9"},
		{Line: 5, StaffID: "N 3", Name: strings.Repeat("x", 201), Track: "Medicine", Rank: "RN", HomeUnit: "Ward 5A"},
		{Line: 6, StaffID: "N004", Name: "Dee", Track: "Nursing", Rank: "RN", HomeUnit: "Surgery//Ward 5A"},
	}, tracks, fixtureTree(t))
	want := []staffimport.Problem{
		{Line: 3, Column: "staffId", Code: "staff_id_repeated"},
		{Line: 4, Column: "staffId", Code: "staff_id_missing"},
		{Line: 4, Column: "name", Code: "name_missing"},
		{Line: 4, Column: "track", Code: "track_unknown"},
		{Line: 4, Column: "homeUnit", Code: "unit_unknown"},
		{Line: 5, Column: "staffId", Code: "staff_id_invalid"},
		{Line: 5, Column: "name", Code: "name_invalid"},
		{Line: 5, Column: "rank", Code: "rank_unknown"},
		{Line: 5, Column: "homeUnit", Code: "unit_ambiguous"},
		{Line: 6, Column: "homeUnit", Code: "unit_unknown"},
	}
	if len(got) != 1 || got[0].StaffID != "N001" || !reflect.DeepEqual(problems, want) {
		t.Errorf("Resolve = %+v,\n%+v;\nwant only N001 and\n%+v", got, problems, want)
	}
}

// sheetFile returns an .xlsx file whose first sheet's rows are sheetData,
// written as raw XML, so a test can hold cells excelize would not write.
func sheetFile(t *testing.T, sheetData string) []byte {
	t.Helper()
	return rewritten(t, "xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?>`+
		`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+
		sheetData+`</sheetData></worksheet>`)
}

// rewritten returns an excelize workbook with its part name replaced by
// content.
func rewritten(t *testing.T, name, content string) []byte {
	t.Helper()
	base := workbook(t, header)
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, e := range zr.File {
		w, err := zw.Create(e.Name)
		if err != nil {
			t.Fatal(err)
		}
		if e.Name == name {
			_, err = io.WriteString(w, content)
		} else {
			var rc io.ReadCloser
			if rc, err = e.Open(); err == nil {
				_, err = io.Copy(w, rc)
				_ = rc.Close() // a read-only zip entry
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// oversized returns a workbook with one more part whose zip header says it
// unpacks to 64 MiB; excelize refuses it on that, before unpacking anything.
func oversized(t *testing.T) []byte {
	t.Helper()
	base := workbook(t, header)
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, e := range zr.File {
		if err := zw.Copy(e); err != nil {
			t.Fatal(err)
		}
	}
	w, err := zw.CreateRaw(&zip.FileHeader{Name: "xl/media/big.bin", Method: zip.Store,
		CompressedSize64: 1, UncompressedSize64: 64 << 20})
	if err == nil {
		_, err = w.Write([]byte{0})
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// AC-05: a file that cannot be read is unreadable, and the error keeps why,
// but never the text of a cell.
func TestAC05ReadKeepsWhyAFileIsUnreadable(t *testing.T) {
	errDisk := errors.New("disk on fire")
	locked := func() []byte {
		f := excelize.NewFile()
		defer f.Close()
		var b bytes.Buffer
		if err := f.Write(&b, excelize.Options{Password: "secret"}); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}()
	for _, c := range []struct {
		name  string
		r     io.Reader
		cause func(error) bool
	}{
		{"AC-05/a failing read", iotest.ErrReader(errDisk), func(err error) bool { return errors.Is(err, errDisk) }},
		{"AC-05/a password-protected workbook", bytes.NewReader(locked),
			func(err error) bool { return errors.Is(err, zip.ErrFormat) }},
		{"AC-05/a workbook past the unzip limit", bytes.NewReader(oversized(t)),
			func(err error) bool { return strings.Contains(err.Error(), "unzip size") }},
		{"AC-05/a workbook with no sheet",
			bytes.NewReader(rewritten(t, "xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?>`+
				`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheets/></workbook>`)),
			func(err error) bool { return strings.Contains(err.Error(), "no sheet") }},
		{"AC-05/a sheet whose XML breaks in a cell",
			bytes.NewReader(sheetFile(t, `<row r="2"><c r="A2" t="inlineStr"><is><t>N&secret;</t></is></c></row>`)),
			func(err error) bool {
				return !strings.Contains(err.Error(), "secret") && strings.Contains(err.Error(), "XML")
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows, err := staffimport.Read(c.r)
			if !errors.Is(err, staffimport.ErrUnreadable) || !c.cause(err) || rows != nil {
				t.Errorf("Read = %+v, %v; want ErrUnreadable with its cause", rows, err)
			}
		})
	}
}

// AC-05: a staff ID cell that is not text and cannot be read as the ID typed
// is invalid; a whole number reads as its digits.
func TestAC05StaffIDCellsThatAreNotTextAreInvalid(t *testing.T) {
	person := func(line int, idCell string) string {
		n := fmt.Sprint(line)
		return `<row r="` + n + `">` + idCell +
			`<c r="B` + n + `" t="inlineStr"><is><t>Ann</t></is></c>` +
			`<c r="C` + n + `" t="inlineStr"><is><t>Nursing</t></is></c>` +
			`<c r="D` + n + `" t="inlineStr"><is><t>RN</t></is></c>` +
			`<c r="E` + n + `" t="inlineStr"><is><t>Ward 5B</t></is></c></row>`
	}
	rows, err := staffimport.Read(bytes.NewReader(sheetFile(t,
		person(2, `<c r="A2"><v>9007199254740993</v></c>`)+
			person(3, `<c r="A3" t="e"><v>#N/A</v></c>`)+
			person(4, `<c r="A4" t="b"><v>1</v></c>`)+
			person(5, `<c r="A5"><v>1002.5</v></c>`)+
			person(6, `<c r="A6"><v>1002</v></c>`)+
			person(7, `<c r="A7"><v>999999999999999</v></c>`)+
			person(8, `<c r="A8" t="inlineStr"><is><t>#N/A</t></is></c>`))))
	if err != nil {
		t.Fatal(err)
	}
	got, problems := staffimport.Resolve(rows, tracks, fixtureTree(t))
	want := []staffimport.Problem{
		{Line: 2, Column: "staffId", Code: "staff_id_invalid"},
		{Line: 3, Column: "staffId", Code: "staff_id_invalid"},
		{Line: 4, Column: "staffId", Code: "staff_id_invalid"},
		{Line: 5, Column: "staffId", Code: "staff_id_invalid"},
	}
	var ids []string
	for _, p := range got {
		ids = append(ids, p.StaffID)
	}
	if wantIDs := []string{"1002", "999999999999999", "#N/A"}; !reflect.DeepEqual(problems, want) || !reflect.DeepEqual(ids, wantIDs) {
		t.Errorf("Resolve = %q,\n%+v;\nwant %q and\n%+v", ids, problems, wantIDs, want)
	}
}

// AC-05: Read looks at 20,000 sheet lines at most, blank ones included, and
// refuses a sheet that goes on past them without reading further.
func TestAC05ReadStopsAtTheLastLineAListCanHave(t *testing.T) {
	person := `<row r="2"><c r="A2" t="inlineStr"><is><t>N001</t></is></c></row>`
	for _, c := range []struct {
		name string
		last int
		want error
	}{
		{"AC-05/a blank row on line 20,000 is read past", 20000, nil},
		{"AC-05/a blank row on line 20,001 is too long a sheet", 20001, staffimport.ErrTooManyRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows, err := staffimport.Read(bytes.NewReader(sheetFile(t, person+fmt.Sprintf(`<row r="%d"/>`, c.last))))
			if !errors.Is(err, c.want) || (c.want == nil && len(rows) != 1) {
				t.Errorf("Read = %+v, %v; want one person or %v", rows, err, c.want)
			}
		})
	}
}

// readUnreadable runs Read on file and fails the test unless it returns
// ErrUnreadable with an error holding want and never the text secret.
func readUnreadable(t *testing.T, file []byte, want string) {
	t.Helper()
	rows, err := staffimport.Read(bytes.NewReader(file))
	if !errors.Is(err, staffimport.ErrUnreadable) || rows != nil {
		t.Fatalf("Read = %d rows, %.200v; want ErrUnreadable", len(rows), err)
	}
	if !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "secret") {
		t.Errorf("Read error = %.200q; want it to say %q and hold no cell text", err, want)
	}
}

// AC-05: within a row a cell's column must come after the one before it, so
// a row cannot name column A again and again to get past the A to E cap.
func TestAC05ReadRefusesCellsOutOfColumnOrder(t *testing.T) {
	str := func(ref, s string) string {
		return `<c r="` + ref + `" t="inlineStr"><is><t>` + s + `</t></is></c>`
	}
	for _, c := range []struct{ name, row string }{
		{"AC-05/a column repeated", str("A2", "N001") + str("B2", "Ann") + str("B2", "secret")},
		{"AC-05/a column before the one before it", str("C2", "Nursing") + str("A2", "secret")},
		{"AC-05/a column named after an unnamed one", str("A2", "N001") + `<c t="inlineStr"><is><t>Ann</t></is></c>` + str("B2", "secret")},
	} {
		t.Run(c.name, func(t *testing.T) {
			readUnreadable(t, sheetFile(t, `<row r="2">`+c.row+`</row>`), "out of order")
		})
	}
	t.Run("AC-05/columns start again on each row", func(t *testing.T) {
		rows, err := staffimport.Read(bytes.NewReader(sheetFile(t,
			`<row r="2">`+str("A2", "N001")+str("B2", "Ann")+`</row><row r="3">`+str("A3", "N002")+str("B3", "Bea")+`</row>`)))
		if err != nil || len(rows) != 2 {
			t.Errorf("Read = %+v, %v; want two people", rows, err)
		}
	})
}

// AC-05: a cell holds no more than Excel's longest text, and its type and
// style are what a sheet can hold; anything else is unreadable.
func TestAC05ReadRefusesCellsExcelCannotHold(t *testing.T) {
	const longest = 4 * 32767
	long := strings.Repeat("secret", longest/6+1)
	for _, c := range []struct{ name, cell, want string }{
		{"AC-05/a value longer than Excel allows", `<c r="A2"><v>` + long + `</v></c>`, "longer than Excel allows"},
		{"AC-05/an inline string longer than Excel allows",
			`<c r="A2" t="inlineStr"><is><t>` + long + `</t></is></c>`, "longer than Excel allows"},
		{"AC-05/inline runs longer than Excel allows together",
			`<c r="A2" t="inlineStr"><is><r><t>` + long[:longest/2+6] + `</t></r><r><t>` + long[:longest/2+6] + `</t></r></is></c>`,
			"longer than Excel allows"},
		{"AC-05/an unknown cell type", `<c r="A2" t="secret"><v>1</v></c>`, "type"},
		{"AC-05/a style that is not a number", `<c r="A2" s="secret"><v>1</v></c>`, "style"},
		{"AC-05/a style of ten digits", `<c r="A2" s="1234567890"><v>1</v></c>`, "style"},
		{"AC-05/a signed style", `<c r="A2" s="+1"><v>1</v></c>`, "style"},
	} {
		t.Run(c.name, func(t *testing.T) {
			readUnreadable(t, sheetFile(t, `<row r="2">`+c.cell+`</row>`), c.want)
		})
	}
	t.Run("AC-05/a cell of Excel's longest text is read", func(t *testing.T) {
		text := strings.Repeat("x", longest)
		rows, err := staffimport.Read(bytes.NewReader(sheetFile(t,
			`<row r="2"><c r="A2" t="inlineStr" s="0"><is><t>`+text+`</t></is></c></row>`)))
		if err != nil || len(rows) != 1 || rows[0].StaffID != text {
			t.Errorf("Read = %d rows, %v; want the one cell whole", len(rows), err)
		}
	})
}

// AC-05: a sheet nested deeper than any sheet is is unreadable, inside a
// cell or out of one.
func TestAC05ReadRefusesXMLNestedTooDeep(t *testing.T) {
	deep := strings.Repeat("<x>", 40) + "secret" + strings.Repeat("</x>", 40)
	for _, c := range []struct{ name, data string }{
		{"AC-05/in a cell", `<row r="2"><c r="A2" t="inlineStr"><is><t>N001</t>` + deep + `</is></c></row>`},
		{"AC-05/in a row", `<row r="2">` + deep + `</row>`},
		{"AC-05/between rows", `<row r="2"/>` + deep},
	} {
		t.Run(c.name, func(t *testing.T) {
			readUnreadable(t, sheetFile(t, c.data), "nested too deep")
		})
	}
}

// AC-05: a workbook whose shared strings are larger than a staff list's can
// be is unreadable before they are read.
func TestAC05ReadRefusesHugeSharedStrings(t *testing.T) {
	huge := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>` +
		strings.Repeat("secret", (16<<20)/6+1) + `</t></si></sst>`
	readUnreadable(t, rewritten(t, "xl/sharedStrings.xml", huge), "shared strings")
}
