package rosterimport_test

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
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

// november is a month of 30 days.
var november = roster.Month{Year: 2026, Month: time.November}

// header numbers the days of a month of days days, from C1.
func header(days int) []any {
	h := []any{"Staff ID", "Name"}
	for d := 1; d <= days; d++ {
		h = append(h, d)
	}
	return h
}

// person returns a row for staffID with the codes of days, keyed by day.
func person(staffID any, days map[int]string) []any {
	row := make([]any, 2+31)
	row[0], row[1] = staffID, "someone"
	for d, codes := range days {
		row[1+d] = codes
	}
	return row
}

// book returns an .xlsx file whose first sheet holds rows.
func book(t *testing.T, rows ...[]any) []byte {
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

// read reads file as November's roster.
func read(t *testing.T, file []byte) ([]rosterimport.Row, error) {
	t.Helper()
	f, err := rosterimport.Read(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	return f.For(november)
}

// AC-13: the template's rows are staff IDs and its columns the days of the
// month, numbered in its first row.
func TestAC13ReadTakesOnePersonPerRowAndOneDayPerColumn(t *testing.T) {
	rows, err := read(t, book(t,
		header(30),
		person("N001", map[int]string{1: "ช", 30: "ด"}),
		[]any{},
		person(1002, map[int]string{2: "ช/บ"}),
	))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Line != 2 || rows[0].StaffID != "N001" || rows[0].Days[0] != "ช" || rows[0].Days[29] != "ด" ||
		rows[1].Line != 4 || rows[1].StaffID != "1002" || rows[1].Days[1] != "ช/บ" {
		t.Errorf("rows = %+v", rows)
	}
	for _, c := range []struct {
		name   string
		header []any
		want   rosterimport.HeaderError
	}{
		{"AC-13/days that start in column B", append([]any{"Staff ID"}, header(30)[2:]...), rosterimport.HeaderError{Column: "C", Want: 1}},
		{"AC-13/a day left out", append(header(4), 6), rosterimport.HeaderError{Column: "G", Want: 5}},
		{"AC-13/a 31-day month's template for November", header(31), rosterimport.HeaderError{Column: "AG"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(t, book(t, c.header, person("N001", nil)))
			var he *rosterimport.HeaderError
			if !errors.As(err, &he) || *he != c.want || !errors.Is(err, rosterimport.ErrHeader) {
				t.Errorf("Read = %v, want %+v", err, c.want)
			}
		})
	}
	for _, c := range []struct {
		name string
		file []byte
		want error
	}{
		{"AC-13/a CSV file", []byte("Staff ID,Name,1\nN001,Ann,ช\n"), sheet.ErrUnreadable},
		{"AC-13/only a header", book(t, header(30)), sheet.ErrNoRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := rosterimport.Read(bytes.NewReader(c.file)); !errors.Is(err, c.want) {
				t.Errorf("Read = %v, want %v", err, c.want)
			}
		})
	}
}

// fixture is Hospital → Ward 5A, Ward 5B; Ann and Ben of Nursing at home in
// 5A, Cat at home in 5B and a secondary member of 5A, Dee at home in 5B, and
// Eve, switched off, in 5A.
type fixture struct {
	pl                      roster.Place
	all                     []people.Person
	types                   []shifttype.Type
	ann, ben, cat, dee, eve people.Person
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "ward-5a", ParentID: "hospital", Name: "Ward 5A"},
		{ID: "ward-5b", ParentID: "hospital", Name: "Ward 5B"},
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
	f := fixture{
		pl:  roster.Place{Tree: tree, UnitID: "ward-5a", Month: november, Loc: loc},
		ann: nurse("ann", "N001", "ward-5a"), ben: nurse("ben", "n002", "ward-5a"), cat: nurse("cat", "N003", "ward-5b"),
		dee: nurse("dee", "N004", "ward-5b"), eve: nurse("eve", "N005", "ward-5a"),
		types: []shifttype.Type{
			{ID: "morning", Code: "ช", Start: 8 * 60, Length: 8 * 60, TrackID: "nursing"},
			{ID: "evening", Code: "บ", Start: 16 * 60, Length: 8 * 60, TrackID: "nursing"},
			{ID: "night", Code: "ด", Start: 0, Length: 8 * 60, TrackID: "nursing"},
			{ID: "night-5a", Code: "ด", Start: 20 * 60, Length: 12 * 60, TrackID: "nursing", UnitID: "ward-5a"},
			{ID: "slash", Code: "ช/บ", Start: 8 * 60, Length: 16 * 60, TrackID: "nursing", UnitID: "ward-5b"},
		},
	}
	f.cat.SecondaryUnitIDs = []string{"ward-5a"}
	f.eve.Active = false
	f.all = []people.Person{f.ann, f.ben, f.cat, f.dee, f.eve}
	return f
}

// resolve reads file for November and resolves it at Ward 5A.
func (f fixture) resolve(t *testing.T, file []byte) ([]rosterimport.Wanted, []rosterimport.Problem) {
	t.Helper()
	rows, err := read(t, file)
	if err != nil {
		t.Fatal(err)
	}
	return rosterimport.Resolve(rows, f.all, f.types, f.pl)
}

// AC-13: each code becomes a shift of the person's track at the unit, two
// or three to a day where the cell names them, with the holder's rank as the
// minimum rank (AC-15).
func TestAC13ResolveMakesTheShiftsTheFileAsksFor(t *testing.T) {
	f := newFixture(t)
	wanted, problems := f.resolve(t, book(t,
		header(30),
		person("N001", map[int]string{1: "ช", 2: " ช/บ ", 30: "ด"}),
		person("N002", map[int]string{3: "ช, บ"}),
		person("N003", map[int]string{4: "บ"}),
	))
	if len(problems) != 0 {
		t.Fatalf("problems = %+v, want none", problems)
	}
	type got struct {
		holder, date, typeID, column string
		line, day                    int
	}
	var shifts []got
	for _, w := range wanted {
		shifts = append(shifts, got{w.Shift.HolderID, w.Shift.Date, w.Shift.TypeID, w.Column, w.Line, w.Day})
		if w.Shift.MinRankID != "rn" || w.Shift.TrackID != "nursing" {
			t.Errorf("shift %+v: want the holder's rank and the type's track", w.Shift)
		}
	}
	want := []got{
		{"ann", "2026-11-01", "morning", "C", 2, 1},
		{"ann", "2026-11-02", "morning", "D", 2, 2},
		{"ann", "2026-11-02", "evening", "D", 2, 2},
		{"ann", "2026-11-30", "night-5a", "AF", 2, 30},
		{"ben", "2026-11-03", "morning", "E", 3, 3},
		{"ben", "2026-11-03", "evening", "E", 3, 3},
		{"cat", "2026-11-04", "evening", "F", 4, 4},
	}
	if !reflect.DeepEqual(shifts, want) {
		t.Errorf("shifts = %+v,\nwant %+v", shifts, want)
	}
	t.Run("AC-57/the ward's night shift crosses into December", func(t *testing.T) {
		end := wanted[3].Shift.EndsAt.In(f.pl.Loc)
		if end.Month() != time.December || end.Hour() != 8 {
			t.Errorf("night ends %v", end)
		}
	})
	t.Run("AC-13/unit IDs compare in any case, as UUIDs do", func(t *testing.T) {
		g := newFixture(t)
		g.pl.UnitID = "WARD-5A"
		g.cat.HomeUnitID, g.cat.SecondaryUnitIDs = "Ward-5B", []string{"Ward-5A"}
		g.all = []people.Person{g.ann, g.ben, g.cat, g.dee, g.eve}
		wanted, problems := g.resolve(t, book(t,
			header(30),
			person("N003", map[int]string{4: "บ"}),
			person("N004", map[int]string{4: "บ"}),
		))
		want := []rosterimport.Problem{{Line: 3, Column: "A", Code: "not_member"}}
		if len(wanted) != 1 || wanted[0].Shift.HolderID != "cat" || !reflect.DeepEqual(problems, want) {
			t.Errorf("Resolve = %+v, %+v; want Cat's evening and Dee not a member", wanted, problems)
		}
	})
}

// AC-13: unknown staff IDs, unknown codes and people who are not members of
// the unit are reported, with their line and column, and left out.
func TestAC13ResolveReportsEveryProblem(t *testing.T) {
	f := newFixture(t)
	wanted, problems := f.resolve(t, book(t,
		header(30),
		person("N001", map[int]string{1: "ช", 2: "X", 3: "ช บ ด ช"}),
		person("Z999", map[int]string{1: "ช"}),
		person("N004", map[int]string{1: "ช"}),
		person("N005", map[int]string{1: "ช"}),
		person("n001", map[int]string{5: "ช"}),
		person(nil, map[int]string{1: "ช"}),
		person("N002", map[int]string{31: "ช", 4: "ช/บ"}),
		append(person("N003", nil), "spill"),
	))
	want := []rosterimport.Problem{
		{Line: 2, Column: "D", Day: 2, Code: "code_unknown"},
		{Line: 2, Column: "E", Day: 3, Code: "too_many_codes"},
		{Line: 3, Column: "A", Code: "staff_id_unknown"},
		{Line: 4, Column: "A", Code: "not_member"},
		{Line: 5, Column: "A", Code: "holder_inactive"},
		{Line: 6, Column: "A", Code: "staff_id_repeated"},
		{Line: 7, Column: "A", Code: "staff_id_missing"},
		{Line: 8, Column: "AG", Day: 31, Code: "day_outside_month"},
		{Line: 9, Column: "", Code: "cell_outside_template"},
	}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems = %+v,\nwant %+v", problems, want)
	}
	// Ann's first morning and Ben's ช/บ, which at Ward 5A is two codes (the
	// one-code ช/บ is Ward 5B's), are what is left.
	if len(wanted) != 3 || wanted[0].Shift.HolderID != "ann" || wanted[1].Shift.TypeID != "morning" || wanted[2].Shift.TypeID != "evening" {
		t.Errorf("wanted = %+v", wanted)
	}
	t.Run("AC-13/a whole-number staff ID in a date cell reads as its digits", func(t *testing.T) {
		g := newFixture(t)
		g.ann.StaffID = "1002"
		g.all = []people.Person{g.ann}
		f := excelize.NewFile()
		defer f.Close()
		h, p := header(30), person(1002, map[int]string{1: "ช"})
		if err := f.SetSheetRow("Sheet1", "A1", &h); err != nil {
			t.Fatal(err)
		}
		if err := f.SetSheetRow("Sheet1", "A2", &p); err != nil {
			t.Fatal(err)
		}
		date, err := f.NewStyle(&excelize.Style{NumFmt: 14}) // m/d/yy
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetCellStyle("Sheet1", "A2", "A2", date); err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if err := f.Write(&b); err != nil {
			t.Fatal(err)
		}
		wanted, problems := g.resolve(t, b.Bytes())
		if len(problems) != 0 || len(wanted) != 1 || wanted[0].Shift.HolderID != "ann" {
			t.Errorf("Resolve = %+v, %+v; want Ann's morning", wanted, problems)
		}
	})
	t.Run("AC-13/a staff ID cell that is TRUE holds no ID", func(t *testing.T) {
		file := book(t, header(30), person(true, map[int]string{1: "ช"}))
		_, problems := f.resolve(t, file)
		if len(problems) != 1 || problems[0].Code != "staff_id_invalid" {
			t.Errorf("problems = %+v, want staff_id_invalid", problems)
		}
	})
}

// AC-13: a cell of separators alone names no code and is reported; the
// full-width comma and slash split codes as their ASCII forms do; and text
// of spaces alone past the last day's column is nothing there.
func TestAC13ResolveReadsSeparatorsAndBlankSpill(t *testing.T) {
	f := newFixture(t)
	wanted, problems := f.resolve(t, book(t,
		header(30),
		person("N001", map[int]string{1: "/", 2: " , / ", 3: "ช，บ", 4: "ช／บ", 5: "ช ／ บ"}),
		append(person("N002", map[int]string{1: "ช"}), "   "),
	))
	want := []rosterimport.Problem{
		{Line: 2, Column: "C", Day: 1, Code: "code_unknown"},
		{Line: 2, Column: "D", Day: 2, Code: "code_unknown"},
	}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems = %+v,\nwant %+v", problems, want)
	}
	type got struct {
		holder, typeID string
		day            int
	}
	var shifts []got
	for _, w := range wanted {
		shifts = append(shifts, got{w.Shift.HolderID, w.Shift.TypeID, w.Day})
	}
	wantShifts := []got{
		{"ann", "morning", 3}, {"ann", "evening", 3},
		{"ann", "morning", 4}, {"ann", "evening", 4},
		{"ann", "morning", 5}, {"ann", "evening", 5},
		{"ben", "morning", 1},
	}
	if !reflect.DeepEqual(shifts, wantShifts) {
		t.Errorf("shifts = %+v,\nwant %+v", shifts, wantShifts)
	}
}

// AC-13: the rows and cells left out for a problem that name a person hold
// that person's shifts, the whole month's or the cell's day, so an import
// leaves them as they are rather than read the row or cell as empty.
func TestAC13ResolveWithHoldsHoldsWhatAProblemLeavesOut(t *testing.T) {
	f := newFixture(t)
	rows, err := read(t, book(t,
		header(30),
		person("N001", map[int]string{1: "ช", 2: "X", 3: "ช บ ด ช"}),
		person("Z999", map[int]string{1: "ช"}),
		person("N004", map[int]string{1: "ช"}),
		person("N005", map[int]string{1: "ช"}),
		person("n001", map[int]string{5: "ช"}),
		person(nil, map[int]string{1: "ช"}),
		person("N002", map[int]string{31: "ช", 4: "ช/บ"}),
		append(person("N003", nil), "spill"),
	))
	if err != nil {
		t.Fatal(err)
	}
	wanted, problems, holds := rosterimport.ResolveWithHolds(rows, f.all, f.types, f.pl)
	plainWanted, plainProblems := rosterimport.Resolve(rows, f.all, f.types, f.pl)
	if !reflect.DeepEqual(wanted, plainWanted) || !reflect.DeepEqual(problems, plainProblems) {
		t.Errorf("ResolveWithHolds = %+v, %+v; want Resolve's", wanted, problems)
	}
	// The unknown and missing staff IDs name no one, and day 31 is not a
	// day of November, so they hold nothing.
	want := []roster.Hold{
		{HolderID: "ann", Date: "2026-11-02"},
		{HolderID: "ann", Date: "2026-11-03"},
		{HolderID: "dee"},
		{HolderID: "eve"},
		{HolderID: "ann"},
		{HolderID: "cat"},
	}
	if !reflect.DeepEqual(holds, want) {
		t.Errorf("holds = %+v,\nwant %+v", holds, want)
	}
}
