package staffimport_test

// QA acceptance tests for VEIN-031 (AC-05 in part): real .xlsx files are
// read and resolved into people, or every problem is reported with its line
// and column. Files are built here with excelize, or by rewriting the sheet
// XML of an excelize workbook where excelize cannot write the case.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// qaUnzipLimit is the ticket's bound on what reading a file may unpack.
const qaUnzipLimit = 64 << 20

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
	return qaBook(t, func(f *excelize.File) {
		for i, r := range rows {
			if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// qaRawSheet returns an excelize workbook whose first sheet's <sheetData> is
// replaced by sheetData, verbatim.
func qaRawSheet(t *testing.T, sheetData string) []byte {
	t.Helper()
	base := qaBook(t, func(*excelize.File) {})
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
		if e.Name == "xl/worksheets/sheet1.xml" {
			_, err = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
				`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+
				sheetData+`</sheetData></worksheet>`)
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
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// qaStr is an inline-string cell; s is raw XML text.
func qaStr(ref, s string) string {
	return `<c r="` + ref + `" t="inlineStr"><is><t>` + s + `</t></is></c>`
}

// qaRow is a <row> of the given cells.
func qaRow(n int, cells ...string) string {
	return fmt.Sprintf(`<row r="%d">%s</row>`, n, strings.Join(cells, ""))
}

// qaFullRow is a raw row with staff ID, name, track, rank and home unit.
func qaFullRow(n int, id, name, trk, rank, unit string) string {
	return qaRow(n, qaStr(fmt.Sprintf("A%d", n), id), qaStr(fmt.Sprintf("B%d", n), name),
		qaStr(fmt.Sprintf("C%d", n), trk), qaStr(fmt.Sprintf("D%d", n), rank), qaStr(fmt.Sprintf("E%d", n), unit))
}

var qaHeader = []any{"Staff ID", "Name", "Track", "Rank", "Home unit"}

// qaTree is โรงพยาบาลศิริราช (root) → อายุรกรรม → หอผู้ป่วย 5ก;
// root → ศัลยกรรม → หอผู้ป่วย 5ก, Ward 5B, ICU/CCU.
func qaTree(t *testing.T) *org.Tree {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "root", Name: "โรงพยาบาลศิริราช"},
		{ID: "med", ParentID: "root", Name: "อายุรกรรม"},
		{ID: "med-5k", ParentID: "med", Name: "หอผู้ป่วย 5ก"},
		{ID: "sur", ParentID: "root", Name: "ศัลยกรรม"},
		{ID: "sur-5k", ParentID: "sur", Name: "หอผู้ป่วย 5ก"},
		{ID: "sur-5b", ParentID: "sur", Name: "Ward 5B"},
		{ID: "sur-icu", ParentID: "sur", Name: "ICU/CCU"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

var qaTracks = []track.Track{
	{ID: "nurse", Name: "พยาบาล", Ranks: []track.Rank{{ID: "pn", Name: "พยาบาลเทคนิค", Level: 1}, {ID: "rn", Name: "พยาบาลวิชาชีพ", Level: 2}}},
	{ID: "doc", Name: "Medicine", Ranks: []track.Rank{{ID: "intern", Name: "Intern", Level: 1}}},
}

// qaRead reads file and fails the test on an error.
func qaRead(t *testing.T, file []byte) []staffimport.Row {
	t.Helper()
	rows, err := staffimport.Read(bytes.NewReader(file))
	if err != nil {
		t.Fatalf("Read = %v", err)
	}
	return rows
}

func TestAC05QAReadsRealWorkbooks(t *testing.T) {
	t.Run("AC-05/a Thai header is a header", func(t *testing.T) {
		rows := qaRead(t, qaRows(t,
			[]any{"รหัสพนักงาน", "ชื่อ-สกุล", "สายงาน", "ระดับ", "หน่วยงานหลัก"},
			[]any{"N001", "สมศรี ใจดี", "พยาบาล", "พยาบาลวิชาชีพ", "อายุรกรรม / หอผู้ป่วย 5ก"},
		))
		want := []staffimport.Row{{Line: 2, StaffID: "N001", Name: "สมศรี ใจดี", Track: "พยาบาล", Rank: "พยาบาลวิชาชีพ",
			HomeUnit: "อายุรกรรม / หอผู้ป่วย 5ก"}}
		if !reflect.DeepEqual(rows, want) {
			t.Errorf("rows = %+v, want %+v", rows, want)
		}
	})

	t.Run("AC-05/header text in other case and spacing is a header", func(t *testing.T) {
		rows := qaRead(t, qaRows(t,
			[]any{" STAFF ID ", "name", "TRACK", "rank ", "Home Unit"},
			[]any{"N001", "Ann", "Medicine", "Intern", "Ward 5B"},
		))
		if len(rows) != 1 || rows[0].Line != 2 || rows[0].StaffID != "N001" {
			t.Errorf("rows = %+v, want only N001 on line 2", rows)
		}
	})

	t.Run("AC-05/blank and whitespace-only rows are skipped and lines stay sheet lines", func(t *testing.T) {
		rows := qaRead(t, qaRows(t,
			qaHeader,
			[]any{},
			[]any{"N001", "Ann", "Medicine", "Intern", "Ward 5B"},
			[]any{" ", " ", "\t", "​", ""},
			[]any{},
			[]any{"N002", "Bea", "Medicine", "Intern", "Ward 5B"},
		))
		if len(rows) != 2 || rows[0].Line != 3 || rows[1].Line != 6 {
			t.Errorf("rows = %+v, want N001 on line 3 and N002 on line 6", rows)
		}
	})

	t.Run("AC-05/a number in the staff ID column reads as its digits", func(t *testing.T) {
		rows := qaRead(t, qaBook(t, func(f *excelize.File) {
			_ = f.SetSheetRow("Sheet1", "A1", &qaHeader)
			_ = f.SetSheetRow("Sheet1", "A2", &[]any{1002, "Ann", "Medicine", "Intern", "Ward 5B"})
			_ = f.SetSheetRow("Sheet1", "A3", &[]any{int64(3100500123456), "Bea", "Medicine", "Intern", "Ward 5B"})
			_ = f.SetSheetRow("Sheet1", "A4", &[]any{123, "Cat", "Medicine", "Intern", "Ward 5B"})
			style, err := f.NewStyle(&excelize.Style{CustomNumFmt: ptr("00000")})
			if err != nil {
				t.Fatal(err)
			}
			_ = f.SetCellStyle("Sheet1", "A4", "A4", style)
		}))
		got := []string{rows[0].StaffID, rows[1].StaffID, rows[2].StaffID}
		if want := []string{"1002", "3100500123456", "00123"}; !reflect.DeepEqual(got, want) {
			t.Errorf("staff IDs = %q, want %q", got, want)
		}
	})

	t.Run("AC-05/a formula in the staff ID column reads as its saved value", func(t *testing.T) {
		rows := qaRead(t, qaRawSheet(t, qaRow(1, qaStr("A1", "Staff ID"))+
			qaRow(2, `<c r="A2" t="str"><f>"N"&amp;"001"</f><v>N001</v></c>`, qaStr("B2", "Ann"))+
			qaRow(3, `<c r="A3"><f>1000+2</f><v>1002</v></c>`, qaStr("B3", "Bea"))))
		if len(rows) != 2 || rows[0].StaffID != "N001" || rows[1].StaffID != "1002" {
			t.Errorf("rows = %+v, want N001 and 1002", rows)
		}
	})

	t.Run("AC-05/only the first sheet is read when there are several", func(t *testing.T) {
		rows := qaRead(t, qaBook(t, func(f *excelize.File) {
			_ = f.SetSheetRow("Sheet1", "A1", &qaHeader)
			_ = f.SetSheetRow("Sheet1", "A2", &[]any{"N001", "Ann", "Medicine", "Intern", "Ward 5B"})
			for _, s := range []string{"Notes", "Old list"} {
				i, err := f.NewSheet(s)
				if err != nil {
					t.Fatal(err)
				}
				_ = f.SetSheetRow(s, "A1", &qaHeader)
				_ = f.SetSheetRow(s, "A2", &[]any{"X999", "Other", "Medicine", "Intern", "Ward 5B"})
				f.SetActiveSheet(i) // the sheet open in Excel is not the list
			}
		}))
		if len(rows) != 1 || rows[0].StaffID != "N001" {
			t.Errorf("rows = %+v, want only N001 from the first sheet", rows)
		}
	})

	t.Run("AC-05/exactly 5,000 people are accepted", func(t *testing.T) {
		rows := qaRead(t, qaBook(t, func(f *excelize.File) {
			_ = f.SetSheetRow("Sheet1", "A1", &qaHeader)
			for i := range staffimport.MaxRows {
				_ = f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+2), &[]any{fmt.Sprintf("N%05d", i), "Name", "Medicine", "Intern", "Ward 5B"})
			}
			// a blank row after the last person is not a person
			_ = f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", staffimport.MaxRows+3), &[]any{" "})
		}))
		if len(rows) != staffimport.MaxRows || rows[len(rows)-1].Line != staffimport.MaxRows+1 {
			t.Errorf("read %d rows, want %d", len(rows), staffimport.MaxRows)
		}
	})

	t.Run("AC-05/5,001 people with blank rows between are refused", func(t *testing.T) {
		file := qaBook(t, func(f *excelize.File) {
			_ = f.SetSheetRow("Sheet1", "A1", &qaHeader)
			for i := range staffimport.MaxRows + 1 {
				_ = f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", 2*i+2), &[]any{fmt.Sprintf("N%05d", i), "Name", "Medicine", "Intern", "Ward 5B"})
			}
		})
		if _, err := staffimport.Read(bytes.NewReader(file)); !errors.Is(err, staffimport.ErrTooManyRows) {
			t.Errorf("Read = %v, want ErrTooManyRows", err)
		}
	})
}

func ptr[T any](v T) *T { return &v }

func TestAC05QARefusesWhatIsNotAnXlsx(t *testing.T) {
	plainZip := func() []byte {
		var b bytes.Buffer
		zw := zip.NewWriter(&b)
		w, _ := zw.Create("readme.txt")
		_, _ = io.WriteString(w, "not a workbook")
		_ = zw.Close()
		return b.Bytes()
	}()
	for name, file := range map[string][]byte{
		"AC-05/an empty file":             nil,
		"AC-05/a CSV file":                []byte("Staff ID,Name,Track,Rank,Home unit\nN001,Ann,Medicine,Intern,Ward 5B\n"),
		"AC-05/an old .xls (OLE2) file":   append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 504)...),
		"AC-05/a zip that is no workbook": plainZip,
		"AC-05/a truncated workbook":      qaRows(t, qaHeader, []any{"N001", "Ann"})[:300],
	} {
		t.Run(name, func(t *testing.T) {
			rows, err := staffimport.Read(bytes.NewReader(file))
			if !errors.Is(err, staffimport.ErrUnreadable) && !errors.Is(err, staffimport.ErrNoRows) {
				t.Errorf("Read = %+v, %v; want ErrUnreadable (or ErrNoRows)", rows, err)
			}
			if rows != nil {
				t.Errorf("Read returned rows %+v with its error", rows)
			}
		})
	}
}

// qaWithin runs f and fails the test if it does not return within d.
func qaWithin(t *testing.T, d time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("still reading after %v", d)
	}
}

func TestAC05QARefusesZipBombs(t *testing.T) {
	t.Run("AC-05/a sheet that unpacks beyond 64 MiB is unreadable at once", func(t *testing.T) {
		file := qaRawSheet(t, qaRow(1, qaStr("A1", "Staff ID"))+strings.Repeat(" ", qaUnzipLimit+1))
		if len(file) > 1<<20 {
			t.Fatalf("bomb is %d bytes; want a small file", len(file))
		}
		qaWithin(t, 10*time.Second, func() {
			if _, err := staffimport.Read(bytes.NewReader(file)); !errors.Is(err, staffimport.ErrUnreadable) {
				t.Errorf("Read = %v, want ErrUnreadable", err)
			}
		})
	})

	t.Run("AC-05/a sheet of nearly 64 MiB of rows is refused, not hung", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString(qaRow(1, qaStr("A1", "Staff ID")))
		for i := 2; sb.Len() < qaUnzipLimit-(1<<20); i++ {
			sb.WriteString(qaRow(i, qaStr(fmt.Sprintf("A%d", i), "N")))
		}
		file := qaRawSheet(t, sb.String())
		qaWithin(t, 3*time.Minute, func() {
			if _, err := staffimport.Read(bytes.NewReader(file)); !errors.Is(err, staffimport.ErrTooManyRows) {
				t.Errorf("Read = %v, want ErrTooManyRows", err)
			}
		})
	})

	// Each row's one cell sits in the last column, XFD. The sheet unpacks to
	// a few dozen KiB, far inside the unzip limits, so reading it must stay
	// far inside them too.
	t.Run("AC-05/cells in column XFD do not expand reading past the unzip limit", func(t *testing.T) {
		const n = 300
		var sb strings.Builder
		sb.WriteString(qaRow(1, qaStr("A1", "Staff ID")))
		for i := 2; i <= n+1; i++ {
			sb.WriteString(qaRow(i, qaStr(fmt.Sprintf("XFD%d", i), "x")))
		}
		file := qaRawSheet(t, sb.String())
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		qaWithin(t, time.Minute, func() { _, _ = staffimport.Read(bytes.NewReader(file)) })
		runtime.ReadMemStats(&after)
		if alloc := after.TotalAlloc - before.TotalAlloc; alloc > qaUnzipLimit {
			t.Errorf("reading a %d-byte file whose sheet unpacks to %d bytes allocated %d MiB, over the %d MiB unzip limit",
				len(file), sb.Len(), alloc>>20, qaUnzipLimit>>20)
		}
	})
}

// Cell text that is not valid UTF-8 or holds a control character is either
// refused whole or reported on its line; it never drops other rows.
func TestAC05QABadCharactersInCells(t *testing.T) {
	t.Run("AC-05/invalid UTF-8 in a cell does not silently drop the rows after it", func(t *testing.T) {
		file := qaRawSheet(t, qaRow(1, qaStr("A1", "Staff ID"))+
			qaFullRow(2, "N001", "Ann", "Medicine", "Intern", "Ward 5B")+
			qaFullRow(3, "N\xff002", "B\xfea", "Medicine", "Intern", "Ward 5B")+
			qaFullRow(4, "N003", "Cat", "Medicine", "Intern", "Ward 5B"))
		rows, err := staffimport.Read(bytes.NewReader(file))
		if errors.Is(err, staffimport.ErrUnreadable) {
			return // refused whole: acceptable
		}
		if err != nil {
			t.Fatalf("Read = %v", err)
		}
		lines := []int{}
		for _, r := range rows {
			lines = append(lines, r.Line)
		}
		if !reflect.DeepEqual(lines, []int{2, 3, 4}) {
			t.Fatalf("Read returned lines %v and no error; want lines [2 3 4] or ErrUnreadable", lines)
		}
		_, problems := staffimport.Resolve(rows, qaTracks, qaTree(t))
		want := []staffimport.Problem{{Line: 3, Column: staffimport.ColumnStaffID, Code: "staff_id_invalid"},
			{Line: 3, Column: staffimport.ColumnName, Code: "name_invalid"}}
		if !reflect.DeepEqual(problems, want) {
			t.Errorf("problems = %+v, want %+v", problems, want)
		}
	})

	t.Run("AC-05/a control character in a staff ID is reported on its line", func(t *testing.T) {
		rows := qaRead(t, qaRawSheet(t, qaRow(1, qaStr("A1", "Staff ID"))+
			qaFullRow(2, "N_x0001_001", "Ann", "Medicine", "Intern", "Ward 5B")+
			qaFullRow(3, "N\t002", "Bea", "Medicine", "Intern", "Ward 5B")))
		_, problems := staffimport.Resolve(rows, qaTracks, qaTree(t))
		want := []staffimport.Problem{{Line: 2, Column: staffimport.ColumnStaffID, Code: "staff_id_invalid"},
			{Line: 3, Column: staffimport.ColumnStaffID, Code: "staff_id_invalid"}}
		if !reflect.DeepEqual(problems, want) {
			t.Errorf("problems = %+v, want %+v", problems, want)
		}
	})

	t.Run("AC-05/invalid UTF-8 and NUL reaching Resolve are reported per column", func(t *testing.T) {
		got, problems := staffimport.Resolve([]staffimport.Row{
			{Line: 2, StaffID: "N\xff1", Name: "A\x00b", Track: "\xff", Rank: "Intern", HomeUnit: "Ward\xff"},
			{Line: 3, StaffID: "N\x002", Name: "\xfe", Track: "Medicine", Rank: "\xff", HomeUnit: "Ward 5B"},
		}, qaTracks, qaTree(t))
		want := []staffimport.Problem{
			{Line: 2, Column: "staffId", Code: "staff_id_invalid"},
			{Line: 2, Column: "name", Code: "name_invalid"},
			{Line: 2, Column: "track", Code: "track_unknown"},
			{Line: 2, Column: "homeUnit", Code: "unit_unknown"},
			{Line: 3, Column: "staffId", Code: "staff_id_invalid"},
			{Line: 3, Column: "name", Code: "name_invalid"},
			{Line: 3, Column: "rank", Code: "rank_unknown"},
		}
		if len(got) != 0 || !reflect.DeepEqual(problems, want) {
			t.Errorf("Resolve = %+v,\n%+v;\nwant no one and\n%+v", got, problems, want)
		}
	})
}

func TestAC05QAResolvesUnitsTracksAndRanks(t *testing.T) {
	row := func(line int, unit string) staffimport.Row {
		return staffimport.Row{Line: line, StaffID: fmt.Sprintf("N%03d", line), Name: "สมศรี", Track: "พยาบาล",
			Rank: "พยาบาลวิชาชีพ", HomeUnit: unit}
	}
	for _, c := range []struct {
		name, unit, wantID, wantCode string
	}{
		{"AC-05/a unique unit by its Thai name", "อายุรกรรม", "med", ""},
		{"AC-05/a unique unit by name with outer spaces", " Ward 5B ", "sur-5b", ""},
		{"AC-05/a unit by its path from its parent", "อายุรกรรม / หอผู้ป่วย 5ก", "med-5k", ""},
		{"AC-05/a unit by its path without spaces", "ศัลยกรรม/หอผู้ป่วย 5ก", "sur-5k", ""},
		{"AC-05/a unit by its full path from the root", "โรงพยาบาลศิริราช / ศัลยกรรม / Ward 5B", "sur-5b", ""},
		{"AC-05/the root by its name", "โรงพยาบาลศิริราช", "root", ""},
		{"AC-05/a unit whose name has a slash", "ICU/CCU", "sur-icu", ""},
		{"AC-05/a name two units share is ambiguous", "หอผู้ป่วย 5ก", "", "unit_ambiguous"},
		{"AC-05/a name no unit has is unknown", "หอผู้ป่วย 9", "", "unit_unknown"},
		{"AC-05/a path under the wrong parent is unknown", "อายุรกรรม / Ward 5B", "", "unit_unknown"},
		{"AC-05/a path skipping a level is unknown", "โรงพยาบาลศิริราช / หอผู้ป่วย 5ก", "", "unit_unknown"},
		{"AC-05/a name in other case is unknown", "ward 5b", "", "unit_unknown"},
		{"AC-05/an empty home unit is unknown", "", "", "unit_unknown"},
		{"AC-05/a path with an empty part is unknown", "/Ward 5B", "", "unit_unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, problems := staffimport.Resolve([]staffimport.Row{row(7, c.unit)}, qaTracks, qaTree(t))
			if c.wantCode == "" {
				if len(problems) != 0 || len(got) != 1 || got[0].HomeUnitID != c.wantID {
					t.Errorf("Resolve(%q) = %+v, %+v; want home unit %s", c.unit, got, problems, c.wantID)
				}
				return
			}
			want := []staffimport.Problem{{Line: 7, Column: staffimport.ColumnHomeUnit, Code: c.wantCode}}
			if len(got) != 0 || !reflect.DeepEqual(problems, want) {
				t.Errorf("Resolve(%q) = %+v, %+v; want %+v", c.unit, got, problems, want)
			}
		})
	}

	t.Run("AC-05/Thai track and rank resolve, and unknown ones are reported", func(t *testing.T) {
		got, problems := staffimport.Resolve([]staffimport.Row{
			{Line: 2, StaffID: "ก001", Name: "สมศรี ใจดี", Track: " พยาบาล ", Rank: "พยาบาลเทคนิค", HomeUnit: "Ward 5B"},
			{Line: 3, StaffID: "N003", Name: "Ann", Track: "medicine", Rank: "Intern", HomeUnit: "Ward 5B"},
			{Line: 4, StaffID: "N004", Name: "Bea", Track: "Medicine", Rank: "พยาบาลวิชาชีพ", HomeUnit: "Ward 5B"},
			{Line: 5, StaffID: "N005", Name: "Cat", Track: "Medicine", Rank: "", HomeUnit: "Ward 5B"},
			{Line: 6, StaffID: "N006", Name: "Dee", Track: "", Rank: "", HomeUnit: "Ward 5B"},
			{Line: 7, StaffID: "N007", Name: "Eve", Track: "Pharmacy", Rank: "Intern", HomeUnit: "Ward 5B"},
		}, qaTracks, qaTree(t))
		wantPeople := []people.NewPerson{{StaffID: "ก001", Name: "สมศรี ใจดี", TrackID: "nurse", RankID: "pn", HomeUnitID: "sur-5b"}}
		wantProblems := []staffimport.Problem{
			{Line: 3, Column: "track", Code: "track_unknown"},
			{Line: 4, Column: "rank", Code: "rank_unknown"},
			{Line: 5, Column: "rank", Code: "rank_unknown"},
			{Line: 6, Column: "track", Code: "track_unknown"},
			{Line: 7, Column: "track", Code: "track_unknown"},
		}
		if !reflect.DeepEqual(got, wantPeople) || !reflect.DeepEqual(problems, wantProblems) {
			t.Errorf("Resolve = %+v,\n%+v;\nwant %+v and\n%+v", got, problems, wantPeople, wantProblems)
		}
	})
}

func TestAC05QARepeatedStaffIDs(t *testing.T) {
	rows := []staffimport.Row{
		{Line: 2, StaffID: "N001", Name: "Ann"},
		{Line: 3, StaffID: "n001", Name: "Ann 2"},
		{Line: 4, StaffID: " N001 ", Name: "Ann 3"},
		{Line: 5, StaffID: "​n001", Name: "Ann 4"},
		{Line: 6, StaffID: "ก001", Name: "Kor"},
		{Line: 7, StaffID: "ก001", Name: "Kor 2"},
		{Line: 8, StaffID: "É01", Name: "E acute"},
		{Line: 9, StaffID: "é01", Name: "e acute"}, // only A to Z fold
		{Line: 10, StaffID: "N0010", Name: "Not a repeat"},
	}
	for i := range rows {
		rows[i].Track, rows[i].Rank, rows[i].HomeUnit = "Medicine", "Intern", "Ward 5B"
	}
	got, problems := staffimport.Resolve(rows, qaTracks, qaTree(t))
	var ids []string
	for _, p := range got {
		ids = append(ids, p.StaffID)
	}
	if want := []string{"N001", "ก001", "É01", "é01", "N0010"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("people = %q, want %q (the first of each repeated ID, in file order)", ids, want)
	}
	want := []staffimport.Problem{
		{Line: 3, Column: "staffId", Code: "staff_id_repeated"},
		{Line: 4, Column: "staffId", Code: "staff_id_repeated"},
		{Line: 5, Column: "staffId", Code: "staff_id_repeated"},
		{Line: 7, Column: "staffId", Code: "staff_id_repeated"},
	}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems = %+v, want %+v", problems, want)
	}
	// Every kept ID has a key no other kept ID has.
	keys := map[string]bool{}
	for _, id := range ids {
		k := people.StaffIDKey(id)
		if keys[k] {
			t.Errorf("two people share the key %q", k)
		}
		keys[k] = true
	}
}

// From a real file to problems: every problem is reported, with the sheet's
// own line, and none is lost to the first.
func TestAC05QAEveryProblemFromAFile(t *testing.T) {
	t.Run("AC-05/problems on several lines, blank rows and a merged cell", func(t *testing.T) {
		file := qaBook(t, func(f *excelize.File) {
			_ = f.SetSheetRow("Sheet1", "A1", &[]any{"รหัส", "ชื่อ", "สายงาน", "ระดับ", "หน่วยงาน"})
			_ = f.MergeCell("Sheet1", "A1", "A1") // harmless
			_ = f.SetSheetRow("Sheet1", "A2", &[]any{"N001", "สมศรี", "พยาบาล", "พยาบาลวิชาชีพ", "Ward 5B"})
			// line 3 blank
			_ = f.SetSheetRow("Sheet1", "A4", &[]any{"n001", "", "พยาบาล", "Intern", "หอผู้ป่วย 5ก"})
			_ = f.SetSheetRow("Sheet1", "A5", &[]any{"N005", "Ann", "Medicine", "Intern", "ICU"})
			_ = f.SetSheetRow("Sheet1", "A6", &[]any{"N006", "Bea", "Medicine", "Intern", "Ward 5B"})
			_ = f.SetSheetRow("Sheet1", "A7", &[]any{"N007", "Cat", "Medicine", "Intern"})
			_ = f.MergeCell("Sheet1", "E6", "E7") // E7 is empty in the file
			_ = f.SetSheetRow("Sheet1", "A8", &[]any{"", "Dee", "Medicine", "Intern", "Ward 5B"})
			_ = f.SetSheetRow("Sheet1", "A9", &[]any{"", "", "", "", "", "stray note"})
		})
		rows := qaRead(t, file)
		got, problems := staffimport.Resolve(rows, qaTracks, qaTree(t))
		want := []staffimport.Problem{
			{Line: 4, Column: "staffId", Code: "staff_id_repeated"},
			{Line: 4, Column: "name", Code: "name_missing"},
			{Line: 4, Column: "rank", Code: "rank_unknown"},
			{Line: 4, Column: "homeUnit", Code: "unit_ambiguous"},
			{Line: 5, Column: "homeUnit", Code: "unit_unknown"},
			{Line: 7, Column: "homeUnit", Code: "unit_unknown"},
			{Line: 8, Column: "staffId", Code: "staff_id_missing"},
			{Line: 9, Column: "staffId", Code: "staff_id_missing"},
			{Line: 9, Column: "name", Code: "name_missing"},
			{Line: 9, Column: "track", Code: "track_unknown"},
			{Line: 9, Column: "homeUnit", Code: "unit_unknown"},
		}
		if !reflect.DeepEqual(problems, want) {
			t.Errorf("problems =\n%+v\nwant\n%+v", problems, want)
		}
		if len(got) != 2 || got[0].StaffID != "N001" || got[1].StaffID != "N006" {
			t.Errorf("people = %+v, want N001 and N006", got)
		}
	})

	t.Run("AC-05/5,000 bad rows give 5,000 problems, the last on line 5,001", func(t *testing.T) {
		file := qaBook(t, func(f *excelize.File) {
			_ = f.SetSheetRow("Sheet1", "A1", &qaHeader)
			for i := range staffimport.MaxRows {
				_ = f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+2), &[]any{fmt.Sprintf("N%05d", i), "Name", "Medicine", "Intern", "Ward 9"})
			}
		})
		_, problems := staffimport.Resolve(qaRead(t, file), qaTracks, qaTree(t))
		if len(problems) != staffimport.MaxRows || problems[len(problems)-1] !=
			(staffimport.Problem{Line: staffimport.MaxRows + 1, Column: "homeUnit", Code: "unit_unknown"}) {
			t.Errorf("got %d problems, last %+v; want %d, the last on line %d", len(problems), problems[len(problems)-1],
				staffimport.MaxRows, staffimport.MaxRows+1)
		}
	})
}
