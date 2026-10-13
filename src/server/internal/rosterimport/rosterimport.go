// Package rosterimport reads a unit's roster for a month from an Excel file
// and matches it to the organisation's people and shift types (AC-13). It
// reads and checks only; roster.PlanImport and the API decide what to
// write.
//
// The roster is the first sheet of an .xlsx file, as Template writes it.
// Its first row is a header: A1 and B1 are not checked, and from C1 each
// day of the month has its number, from 1 to the month's last day, with
// nothing after it. Each later row is one person: their staff ID in column
// A, their name in column B, which is there for people and not read, and in
// each day's column the codes of their shifts that day, empty for none. Two
// or three shifts on one day are written with spaces, commas or "/" between
// their codes, such as "ช/บ", the full-width "，" and "／" included; a cell
// is first taken whole as one code, so a code that itself holds "/" can be
// used. A staff ID typed as a whole number that Excel shows as a date or
// as an amount, such as 1,002, reads as its digits.
package rosterimport

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// MaxRows is the most people one roster may list: a unit has at most the
// organisation's 5,000 staff (AC-59).
const MaxRows = 5000

// maxLines is the most sheet lines Read looks at, as for a staff list.
const maxLines = 4 * MaxRows

// firstDayColumn is the column of day 1, C; maxDays the most days a month
// has.
const (
	firstDayColumn = 3
	maxDays        = 31
)

// MaxCodesPerDay is the most shifts one cell may name.
const MaxCodesPerDay = 3

// ErrHeader reports a first row that does not number the month's days from
// C1 on; the HeaderError wrapping it names the first column at fault.
var ErrHeader = errors.New("the first row does not number the month's days")

// HeaderError is a header at fault in Column, which should hold Want, the
// day's number, or nothing when Want is 0.
type HeaderError struct {
	Column string
	Want   int
}

func (e *HeaderError) Error() string {
	if e.Want == 0 {
		return fmt.Sprintf("%v: %s1 should be empty", ErrHeader, e.Column)
	}
	return fmt.Sprintf("%v: %s1 should be %d", ErrHeader, e.Column, e.Want)
}

// Unwrap makes a HeaderError match ErrHeader.
func (e *HeaderError) Unwrap() error { return ErrHeader }

// Row is one person's line of the roster, as the file types it.
type Row struct {
	// Line is the row's number in the sheet, from 1 for the header.
	Line    int
	StaffID string
	// StaffIDNotAnID reports a staff ID cell that holds no ID as typed, as
	// in a staff list.
	StaffIDNotAnID bool
	// Days are the cells of days 1 to 31, whatever the month's length.
	Days [maxDays]string
	// Beyond reports something past the 31st day's column.
	Beyond bool
}

// File is a roster workbook as Read reads it, before its header is checked
// against a month.
type File struct {
	header []string
	rows   []Row
}

// Read reads the first sheet of the workbook r. A file that is not a
// workbook, or cannot be read, returns an error wrapping
// sheet.ErrUnreadable; one with no row below the header sheet.ErrNoRows; and
// one of more than MaxRows rows sheet.ErrTooManyRows. It needs no database,
// so the API reads the file before its transaction begins.
func Read(r io.Reader) (*File, error) {
	header, lines, err := sheet.Read(r, sheet.Options{Columns: firstDayColumn - 1 + maxDays, MaxRows: MaxRows, MaxLines: maxLines,
		NumericIDs: true})
	if err != nil {
		return nil, fmt.Errorf("read roster: %w", err)
	}
	f := &File{header: header, rows: make([]Row, 0, len(lines))}
	for _, l := range lines {
		row := Row{Line: l.Line, StaffID: l.Cell(1), StaffIDNotAnID: l.NotAnID, Beyond: l.Beyond}
		for d := range maxDays {
			row.Days[d] = l.Cell(firstDayColumn + d)
		}
		f.rows = append(f.rows, row)
	}
	return f, nil
}

// For returns the people's rows of f as a roster for month m, or a
// *HeaderError if f's header does not number m's days.
func (f *File) For(m roster.Month) ([]Row, error) {
	if err := checkHeader(f.header, m.Days()); err != nil {
		return nil, fmt.Errorf("read roster: %w", err)
	}
	return f.rows, nil
}

// checkHeader returns nil if header numbers days days from column C, with
// nothing after them, or the *HeaderError of the first column at fault.
func checkHeader(header []string, days int) error {
	for d := 1; d <= maxDays; d++ {
		cell := ""
		if i := firstDayColumn - 2 + d; i < len(header) {
			cell = names.Trim(header[i])
		}
		want := ""
		if d <= days {
			want = strconv.Itoa(d)
		}
		if cell != want {
			col, _ := excelize.ColumnNumberToName(firstDayColumn - 1 + d) // in range
			if d > days {
				return &HeaderError{Column: col}
			}
			return &HeaderError{Column: col, Want: d}
		}
	}
	return nil
}

// Problem is why a row, or one day of it, cannot be imported: its line, its
// column (A for the staff ID, a day's column for that day, empty for the
// whole row), the day, and a stable code the app translates.
type Problem struct {
	Line   int    `json:"line"`
	Column string `json:"column"`
	Day    int    `json:"day,omitempty"`
	Code   string `json:"code"`
}

// Wanted is a shift the file asks for, with where it asks for it.
type Wanted struct {
	Shift  roster.NewShift
	Line   int
	Column string
	Day    int
}

// Problem returns a problem of w's cell with code.
func (w Wanted) Problem(code string) Problem {
	return Problem{Line: w.Line, Column: w.Column, Day: w.Day, Code: code}
}

// Resolve matches each row to a person of all, the organisation's people,
// by staff ID as people.StaffIDKey compares them, and each code to the
// shift type of that person's track that shifttype.Match finds at pl's
// unit, among types. It returns the shifts the file asks for, in its order,
// and the problems of the rows and days it leaves out, by line, then day:
//   - a row with no staff ID, one that holds no ID, one repeated from an
//     earlier row, one no person has, a person who is switched off and one
//     who is not a member of pl's unit (AC-13) leave out the whole row;
//   - a row with something past the last day's column, too;
//   - a day past the month's last day that names a shift, a code no type
//     matches (AC-13), a cell of separators alone, which names no code, and
//     a cell of more than MaxCodesPerDay codes leave out that day.
//
// Unit IDs compare in any case, as UUIDs do and as roster.Build compares
// them. Overlapping shifts are roster.PlanImport's to find, with the
// person's shifts in other rosters.
func Resolve(rows []Row, all []people.Person, types []shifttype.Type, pl roster.Place) ([]Wanted, []Problem) {
	wanted, problems, _ := ResolveWithHolds(rows, all, types, pl)
	return wanted, problems
}

// ResolveWithHolds is Resolve, and also returns the holds of the rows and
// days it leaves out that name a person, in the order of their problems: a
// row's holds its person's whole month, and a day's that person's shifts
// on the day. An import leaves the shifts they hold as they are, so that a
// row or cell with a problem is left out rather than read as empty (AC-13).
// A row whose staff ID names no one, and a day past the month's last, hold
// nothing.
func ResolveWithHolds(rows []Row, all []people.Person, types []shifttype.Type, pl roster.Place) ([]Wanted, []Problem, []roster.Hold) {
	byKey := make(map[string]people.Person, len(all))
	for _, p := range all {
		byKey[people.StaffIDKey(p.StaffID)] = p
	}
	member := func(unitID string) bool { return strings.EqualFold(unitID, pl.UnitID) }
	seen := make(map[string]bool, len(rows))
	var wanted []Wanted
	var problems []Problem
	var holds []roster.Hold
	for _, r := range rows {
		rowProblem := func(column, code string) {
			problems = append(problems, Problem{Line: r.Line, Column: column, Code: code})
		}
		staffID, err := people.CleanStaffID(r.StaffID)
		key := people.StaffIDKey(staffID)
		p, found := byKey[key]
		switch {
		case r.StaffIDNotAnID:
			rowProblem("A", "staff_id_invalid")
			continue
		case errors.Is(err, people.ErrMissingField):
			rowProblem("A", "staff_id_missing")
			continue
		case err != nil:
			rowProblem("A", "staff_id_invalid")
			continue
		case seen[key]:
			rowProblem("A", "staff_id_repeated")
			if found {
				holds = append(holds, roster.Hold{HolderID: p.ID})
			}
			continue
		case !found:
			seen[key] = true
			rowProblem("A", "staff_id_unknown")
			continue
		}
		seen[key] = true
		column, code := "A", ""
		switch {
		case !p.Active:
			code = "holder_inactive"
		case !member(p.HomeUnitID) && !slices.ContainsFunc(p.SecondaryUnitIDs, member):
			code = "not_member"
		case r.Beyond:
			column, code = "", "cell_outside_template"
		}
		if code != "" {
			rowProblem(column, code)
			holds = append(holds, roster.Hold{HolderID: p.ID})
			continue
		}
		for d := 1; d <= maxDays; d++ {
			cell := names.Trim(r.Days[d-1])
			if cell == "" {
				continue
			}
			col, _ := excelize.ColumnNumberToName(firstDayColumn - 1 + d) // in range
			problem := Problem{Line: r.Line, Column: col, Day: d}
			if d > pl.Month.Days() {
				problem.Code = "day_outside_month"
				problems = append(problems, problem)
				continue
			}
			day, code := resolveDay(cell, p, types, pl, d)
			if code != "" {
				problem.Code = code
				problems = append(problems, problem)
				holds = append(holds, roster.Hold{HolderID: p.ID, Date: pl.Month.Date(d)})
				continue
			}
			for _, s := range day {
				wanted = append(wanted, Wanted{Shift: s, Line: r.Line, Column: col, Day: d})
			}
		}
	}
	return wanted, problems, holds
}

// resolveDay returns the shifts cell names for person p on day d, or the
// code of its problem.
func resolveDay(cell string, p people.Person, types []shifttype.Type, pl roster.Place, d int) ([]roster.NewShift, string) {
	match := func(code string) (shifttype.Type, bool) {
		st, ok, err := shifttype.Match(pl.Tree, types, code, p.TrackID, pl.UnitID)
		return st, ok && err == nil
	}
	codes := []string{cell}
	if _, whole := match(cell); !whole {
		codes = strings.FieldsFunc(cell, separator)
	}
	if len(codes) == 0 {
		return nil, "code_unknown" // separators alone
	}
	if len(codes) > MaxCodesPerDay {
		return nil, "too_many_codes"
	}
	day := make([]roster.NewShift, 0, len(codes))
	for _, code := range codes {
		st, ok := match(code)
		if !ok {
			return nil, "code_unknown"
		}
		s, err := roster.Build(pl, pl.Month.Date(d), st, p, "")
		if err != nil {
			return nil, "code_unknown"
		}
		day = append(day, s)
	}
	return day, ""
}

// separator reports whether r separates the codes of a cell: a comma, a
// "/", either of them full-width, or a space of any kind.
func separator(r rune) bool {
	return r == ',' || r == '/' || r == '，' || r == '／' || names.Trim(string(r)) == ""
}
