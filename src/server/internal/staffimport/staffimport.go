// Package staffimport reads an organisation's staff list from an Excel file
// and matches each row to a track, a rank and a home unit (AC-05). It reads
// and checks only; people.Import writes.
//
// The list is the first sheet of an .xlsx file. Its first row is a header,
// whose wording is not checked, and each later row is one person, in the
// columns A to E: staff ID, name, track, rank and home unit. Blank rows are
// skipped. The staff ID column should be formatted as text: a number in it
// is read as its digits only when it is a whole number of at most 15 digits,
// the most Excel keeps exactly.
//
// A home unit is named by its name, or, where two units share a name, by its
// path from any ancestor, separated by "/", such as "Surgery / Ward 5A". A
// name that itself holds "/", such as "ICU/CCU", is taken as a name first,
// and as a path only when no unit has that name.
package staffimport

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// MaxRows is the most people one file may list: Vein serves organisations
// of up to 5,000 staff (AC-59).
const MaxRows = 5000

// maxLines is the most sheet lines Read looks at, the header and blank rows
// included: a list of MaxRows people with blank rows among them fits, and a
// sheet that goes on past it is refused as too long without reading further.
const maxLines = 4 * MaxRows

// columns is how many columns a person takes, A to E.
const columns = 5

// Errors returned by Read: the sheet package's, which the roster import
// shares.
var (
	// ErrUnreadable reports a file that is not an .xlsx workbook, or one
	// that cannot be read; the error wrapping it says why.
	ErrUnreadable = sheet.ErrUnreadable
	// ErrNoRows reports a file with no person in it.
	ErrNoRows = sheet.ErrNoRows
	// ErrTooManyRows reports a file with more than MaxRows people, or a
	// first sheet longer than a list of them can be.
	ErrTooManyRows = sheet.ErrTooManyRows
)

// Row is one person as the file types them.
type Row struct {
	// Line is the row's number in the sheet, from 1 for the header.
	Line                                 int
	StaffID, Name, Track, Rank, HomeUnit string
	// StaffIDNotAnID reports a staff ID cell that holds no ID as typed: an
	// error value such as #N/A, TRUE or FALSE, a date, or a number that is
	// not a whole number of at most 15 digits. Resolve reports it invalid.
	StaffIDNotAnID bool
}

// Read returns the people the first sheet of the workbook r lists, as
// sheet.Read reads them: every cell as Excel shows it, so a staff ID typed
// as a number reads with the letters or zeros its format writes, and one
// that Excel shows as a date reads as that date.
func Read(r io.Reader) ([]Row, error) {
	_, lines, err := sheet.Read(r, sheet.Options{Columns: columns, MaxRows: MaxRows, MaxLines: maxLines})
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w", err)
	}
	rows := make([]Row, 0, len(lines))
	for _, l := range lines {
		rows = append(rows, Row{Line: l.Line, StaffID: l.Cell(1), Name: l.Cell(2), Track: l.Cell(3), Rank: l.Cell(4),
			HomeUnit: l.Cell(5), StaffIDNotAnID: l.NotAnID})
	}
	return rows, nil
}

// Problem is why one row cannot be imported: its line, the column at fault,
// and a stable code the app translates.
type Problem struct {
	Line   int    `json:"line"`
	Column string `json:"column"`
	Code   string `json:"code"`
}

// The columns a Problem names.
const (
	ColumnStaffID  = "staffId"
	ColumnName     = "name"
	ColumnTrack    = "track"
	ColumnRank     = "rank"
	ColumnHomeUnit = "homeUnit"
)

// Resolve matches each row to the organisation's tracks, ranks and units,
// and returns the people to import, in the file's order. Each row with a
// problem is left out and reported, at most once per column; the caller
// imports nothing unless there are none. A staff ID that an earlier row has,
// compared as people.StaffIDKey compares them, is a problem of the later
// row.
//
// Track names are unique in an organisation, and rank names in a track, so
// a track or rank name matches one at most and needs no ambiguity code; only
// unit names repeat.
func Resolve(rows []Row, tracks []track.Track, tree *org.Tree) ([]people.NewPerson, []Problem) {
	byName := make(map[string]track.Track, len(tracks)) // names are unique
	for _, t := range tracks {
		byName[t.Name] = t
	}
	units := tree.Units()
	seen := make(map[string]bool, len(rows))
	var out []people.NewPerson
	var problems []Problem
	for _, r := range rows {
		var p people.NewPerson
		var bad []Problem
		problem := func(column, code string) { bad = append(bad, Problem{Line: r.Line, Column: column, Code: code}) }

		staffID, err := people.CleanStaffID(r.StaffID)
		switch {
		case r.StaffIDNotAnID:
			problem(ColumnStaffID, "staff_id_invalid")
		case errors.Is(err, people.ErrMissingField):
			problem(ColumnStaffID, "staff_id_missing")
		case err != nil:
			problem(ColumnStaffID, "staff_id_invalid")
		case seen[people.StaffIDKey(staffID)]:
			problem(ColumnStaffID, "staff_id_repeated")
		default:
			seen[people.StaffIDKey(staffID)] = true
			p.StaffID = staffID
		}
		name, err := names.Clean(r.Name)
		switch {
		case errors.Is(err, names.ErrEmpty):
			problem(ColumnName, "name_missing")
		case err != nil:
			problem(ColumnName, "name_invalid")
		default:
			p.Name = name
		}
		if t, ok := byName[names.Trim(r.Track)]; !ok {
			problem(ColumnTrack, "track_unknown")
		} else if rank, ok := rankNamed(t, names.Trim(r.Rank)); !ok {
			problem(ColumnRank, "rank_unknown")
		} else {
			p.TrackID, p.RankID = t.ID, rank.ID
		}
		switch matches := unitsAt(tree, units, r.HomeUnit); len(matches) {
		case 0:
			problem(ColumnHomeUnit, "unit_unknown")
		case 1:
			p.HomeUnitID = matches[0].ID
		default:
			problem(ColumnHomeUnit, "unit_ambiguous")
		}

		if len(bad) > 0 {
			problems = append(problems, bad...)
			continue
		}
		out = append(out, p)
	}
	return out, problems
}

// rankNamed returns t's rank called name; rank names are unique in a track.
func rankNamed(t track.Track, name string) (track.Rank, bool) {
	for _, r := range t.Ranks {
		if r.Name == name {
			return r, true
		}
	}
	return track.Rank{}, false
}

// unitsAt returns the units that cell names. A cell is first a unit's name,
// whole, so that a name holding "/" can be matched; only when no unit has
// that name is it a path: each unit whose name is the path's last part, and
// whose parent, grandparent and so on are named by the parts before it, in
// order.
func unitsAt(tree *org.Tree, units []org.Unit, cell string) []org.Unit {
	var out []org.Unit
	if name := names.Trim(cell); name != "" {
		for _, u := range units {
			if u.Name == name {
				out = append(out, u)
			}
		}
	}
	if len(out) > 0 || !strings.Contains(cell, "/") {
		return out
	}
	parts := strings.Split(cell, "/")
	for i, p := range parts {
		parts[i] = names.Trim(p)
		if parts[i] == "" {
			return nil
		}
	}
	for _, u := range units {
		cur, ok := u, true
		for i := len(parts) - 1; i >= 0; i-- {
			if !ok || cur.Name != parts[i] {
				ok = false
				break
			}
			if i > 0 {
				cur, ok = tree.Unit(cur.ParentID)
			}
		}
		if ok {
			out = append(out, u)
		}
	}
	return out
}
