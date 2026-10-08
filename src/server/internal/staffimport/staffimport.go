// Package staffimport reads an organisation's staff list from an Excel file
// and matches each row to a track, a rank and a home unit (AC-05). It reads
// and checks only; people.Import writes.
//
// The list is the first sheet of an .xlsx file. Its first row is a header,
// and each later row is one person, in the columns A to E: staff ID, name,
// track, rank and home unit. A home unit is named by its name, or, where
// two units share a name, by its path from any ancestor, separated by "/",
// such as "Surgery / Ward 5A". Blank rows are skipped.
package staffimport

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// MaxRows is the most people one file may list: Vein serves organisations
// of up to 5,000 staff (AC-59).
const MaxRows = 5000

// unzipLimit bounds what reading a file may unpack, so a small file that
// expands into a huge one is refused.
const unzipLimit = 64 << 20

// Errors returned by Read.
var (
	// ErrUnreadable reports a file that is not an .xlsx workbook.
	ErrUnreadable = errors.New("the file is not an Excel workbook (.xlsx)")
	// ErrNoRows reports a file with no person in it.
	ErrNoRows = errors.New("the file lists no one")
	// ErrTooManyRows reports a file with more than MaxRows people.
	ErrTooManyRows = errors.New("the file lists too many people")
)

// Row is one person as the file types them.
type Row struct {
	// Line is the row's number in the sheet, from 1 for the header.
	Line                                 int
	StaffID, Name, Track, Rank, HomeUnit string
}

// Read returns the people the first sheet of the workbook r lists.
func Read(r io.Reader) ([]Row, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: unzipLimit})
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w", ErrUnreadable)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("read staff list: %w", ErrNoRows)
	}
	cells, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w", ErrUnreadable)
	}
	var rows []Row
	for i, c := range cells {
		if i == 0 || blank(c) {
			continue // the header, or an empty row
		}
		if len(rows) == MaxRows {
			return nil, fmt.Errorf("read staff list: %w", ErrTooManyRows)
		}
		rows = append(rows, Row{Line: i + 1, StaffID: cell(c, 0), Name: cell(c, 1), Track: cell(c, 2), Rank: cell(c, 3),
			HomeUnit: cell(c, 4)})
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("read staff list: %w", ErrNoRows)
	}
	return rows, nil
}

func cell(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

func blank(row []string) bool {
	for _, c := range row {
		if names.Trim(c) != "" {
			return false
		}
	}
	return true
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
func Resolve(rows []Row, tracks []track.Track, tree *org.Tree) ([]people.NewPerson, []Problem) {
	byName := make(map[string]track.Track, len(tracks))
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

func rankNamed(t track.Track, name string) (track.Rank, bool) {
	for _, r := range t.Ranks {
		if r.Name == name {
			return r, true
		}
	}
	return track.Rank{}, false
}

// unitsAt returns the units that path names: each unit whose name is the
// path's last part, and whose parent, grandparent and so on are named by the
// parts before it, in order.
func unitsAt(tree *org.Tree, units []org.Unit, path string) []org.Unit {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = names.Trim(p)
		if parts[i] == "" {
			return nil
		}
	}
	var out []org.Unit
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
