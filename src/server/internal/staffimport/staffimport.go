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
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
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

// maxLines is the most sheet lines Read looks at, the header and blank rows
// included: a list of MaxRows people with blank rows among them fits, and a
// sheet that goes on past it is refused as too long without reading further.
const maxLines = 4 * MaxRows

// columns is how many columns a person takes, A to E.
const columns = 5

// unzipLimit bounds what reading a file may unpack, so a small file that
// expands into a huge one is refused.
const unzipLimit = 64 << 20

// maxSharedStrings bounds the workbook's shared strings, which excelize
// decodes whole: 16 MiB is far more than the text of MaxRows people.
const maxSharedStrings = 16 << 20

// maxCellText bounds the text of one cell: Excel holds at most 32,767
// characters in a cell, each at most 4 bytes in UTF-8.
const maxCellText = 4 * 32767

// maxDepth bounds how deeply a sheet's XML may nest; a sheet Excel writes
// nests fewer than ten deep.
const maxDepth = 32

// cellTypes are the values a cell's t attribute may hold.
var cellTypes = map[string]bool{"": true, "n": true, "s": true, "str": true, "inlineStr": true, "b": true, "e": true, "d": true}

// Errors returned by Read.
var (
	// ErrUnreadable reports a file that is not an .xlsx workbook, or one
	// that cannot be read; the error wrapping it says why.
	ErrUnreadable = errors.New("the file is not an Excel workbook (.xlsx)")
	// ErrNoRows reports a file with no person in it.
	ErrNoRows = errors.New("the file lists no one")
	// ErrTooManyRows reports a file with more than MaxRows people, or a
	// first sheet longer than a list of them can be.
	ErrTooManyRows = errors.New("the file lists too many people")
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

// Read returns the people the first sheet of the workbook r lists.
//
// Read never loads the whole sheet: it streams the sheet's XML, keeps the
// columns A to E of at most maxLines lines, and has excelize read the cell
// values of that much alone.
func Read(r io.Reader) ([]Row, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: unzipLimit})
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w: %w", ErrUnreadable, err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 || f.WorkBook == nil || len(f.WorkBook.Sheets.Sheet) == 0 {
		return nil, fmt.Errorf("read staff list: %w: the workbook has no sheet", ErrUnreadable)
	}
	part, err := sheetPart(f, f.WorkBook.Sheets.Sheet[0].ID)
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w: %w", ErrUnreadable, err)
	}
	data, ok := f.Pkg.Load(part)
	raw, _ := data.([]byte)
	if !ok || raw == nil {
		return nil, fmt.Errorf("read staff list: %w: the first sheet has no data", ErrUnreadable)
	}
	kept, err := keepColumns(raw, f.CharsetReader)
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w", err)
	}
	// excelize reads the cut-down sheet in place of the whole one, so that
	// shared strings, number formats and the like read as Excel shows them.
	f.Pkg.Store(part, kept.xml)
	if data, ok := f.Pkg.Load("xl/sharedStrings.xml"); ok {
		if raw, _ := data.([]byte); len(raw) > maxSharedStrings {
			return nil, fmt.Errorf("read staff list: %w: the shared strings are larger than a staff list's can be", ErrUnreadable)
		}
	}
	cells, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w: %w", ErrUnreadable, err)
	}
	var rows []Row
	for line := 2; line <= kept.last; line++ {
		var c []string
		if line <= len(cells) {
			c = cells[line-1]
		}
		if blank(c) && !kept.beyond[line] {
			continue
		}
		if len(rows) == MaxRows {
			return nil, fmt.Errorf("read staff list: %w", ErrTooManyRows)
		}
		rows = append(rows, Row{Line: line, StaffID: cell(c, 0), Name: cell(c, 1), Track: cell(c, 2), Rank: cell(c, 3),
			HomeUnit: cell(c, 4), StaffIDNotAnID: kept.notAnID[line]})
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("read staff list: %w", ErrNoRows)
	}
	return rows, nil
}

// sheetPart returns the name of the package part that holds the sheet whose
// relationship ID is id, as excelize resolves it.
func sheetPart(f *excelize.File, id string) (string, error) {
	type rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	read := func(name string) (rels, error) {
		var rs rels
		data, _ := f.Pkg.Load(name)
		raw, _ := data.([]byte)
		if err := xml.Unmarshal(raw, &rs); err != nil {
			return rs, fmt.Errorf("the relationships in %s are broken", name)
		}
		return rs, nil
	}
	root, err := read("_rels/.rels")
	if err != nil {
		return "", err
	}
	book := ""
	for _, r := range root.Rel {
		if strings.HasSuffix(r.Type, "/officeDocument") {
			book = strings.TrimPrefix(r.Target, "/")
			break
		}
	}
	dir := path.Dir(book)
	bookRels, err := read(strings.TrimPrefix(path.Join(dir, "_rels", path.Base(book)+".rels"), "/"))
	if err != nil {
		return "", err
	}
	for _, r := range bookRels.Rel {
		if r.ID != id {
			continue
		}
		if strings.HasPrefix(r.Target, "/") {
			return strings.TrimPrefix(path.Clean(r.Target), "/"), nil
		}
		return strings.TrimPrefix(path.Join(dir, r.Target), "/"), nil
	}
	return "", errors.New("the first sheet has no part")
}

// kept is the part of a sheet Read looks at.
type kept struct {
	// xml is a sheet of the cells in columns A to E of lines up to last.
	xml []byte
	// last is the last line with a cell.
	last int
	// beyond holds the lines with something in a column past E.
	beyond map[int]bool
	// notAnID holds the lines whose staff ID cell holds no ID as typed.
	notAnID map[int]bool
}

// xmlCell is a sheet cell as its XML holds it.
type xmlCell struct {
	Ref, Style, Type string
	// hasValue reports whether the cell has a <v>, and v is its text.
	hasValue bool
	v        []byte
	// text is the cell's inline string: its <is><t> and <is><r><t>, in order.
	text []byte
}

// value is the cell's raw value: its inline string, or its <v>.
func (c xmlCell) value() string {
	if c.Type == "inlineStr" {
		return string(c.text)
	}
	return string(c.v)
}

// notAnID reports whether the cell, as a staff ID, holds no ID as typed.
func (c xmlCell) notAnID() bool {
	switch c.Type {
	case "s", "str", "inlineStr":
		return false
	case "", "n":
		v := strings.TrimSpace(c.value())
		if v == "" {
			return false // a missing staff ID, which Resolve reports as such
		}
		n, err := strconv.ParseFloat(v, 64)
		return err != nil || n < 0 || n >= 1e15 || n != math.Trunc(n)
	default: // "e" (an error value such as #N/A), "b" or "d"
		return true
	}
}

// keepColumns streams the sheet's XML and keeps what Read looks at. A sheet
// whose XML is broken anywhere up to maxLines is unreadable; one with a row
// past maxLines is too long. Its errors never hold cell text.
func keepColumns(sheet []byte, charset func(string, io.Reader) (io.Reader, error)) (kept, error) {
	k := kept{beyond: map[int]bool{}, notAnID: map[int]bool{}}
	d := xml.NewDecoder(bytes.NewReader(sheet))
	d.CharsetReader = charset
	var out bytes.Buffer
	out.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	broken := func(err error) error {
		var syntax *xml.SyntaxError
		if errors.As(err, &syntax) {
			return fmt.Errorf("%w: the sheet's XML is broken on its line %d", ErrUnreadable, syntax.Line)
		}
		return fmt.Errorf("%w: the sheet's XML is broken", ErrUnreadable)
	}
	tooDeep := fmt.Errorf("%w: the sheet's XML is nested too deep", ErrUnreadable)
	line, col, depth := 0, 0, 0
	inRow := false
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return kept{}, broken(err)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if depth++; depth > maxDepth {
				return kept{}, tooDeep
			}
			switch el.Name.Local {
			case "row":
				next := line + 1
				if r := attr(el, "r"); r != "" {
					if next, err = strconv.Atoi(r); err != nil || next <= line {
						return kept{}, fmt.Errorf("%w: the sheet's rows are out of order", ErrUnreadable)
					}
				}
				if next > maxLines {
					return kept{}, ErrTooManyRows
				}
				if inRow {
					out.WriteString(`</row>`)
				}
				line, col, inRow = next, 0, true
				fmt.Fprintf(&out, `<row r="%d">`, line)
			case "c":
				if !inRow {
					return kept{}, fmt.Errorf("%w: the sheet has a cell outside a row", ErrUnreadable)
				}
				c, err := readCell(d, el, depth)
				if err != nil {
					return kept{}, err
				}
				depth-- // readCell read the cell's end
				next := col + 1
				if c.Ref != "" {
					if next, _, err = excelize.CellNameToCoordinates(c.Ref); err != nil {
						return kept{}, fmt.Errorf("%w: the sheet has a cell with a bad reference", ErrUnreadable)
					}
				}
				// Each cell's column comes after the one before it, so a row
				// holds each column once at most.
				if next <= col {
					return kept{}, fmt.Errorf("%w: the sheet's cells are out of order", ErrUnreadable)
				}
				col = next
				hasValue := names.Trim(c.value()) != ""
				if hasValue {
					k.last = max(k.last, line)
				}
				if col > columns {
					k.beyond[line] = k.beyond[line] || hasValue
					continue
				}
				if col == 1 && c.notAnID() {
					k.notAnID[line] = true
				}
				writeCell(&out, c, col, line)
			}
		case xml.EndElement:
			depth--
			if el.Name.Local == "sheetData" {
				if inRow {
					out.WriteString(`</row>`)
				}
				out.WriteString(`</sheetData></worksheet>`)
				k.xml = out.Bytes()
				return k, nil
			}
		}
	}
	return kept{}, fmt.Errorf("%w: the sheet has no rows", ErrUnreadable)
}

// readCell reads the cell that start opens, at depth, through its end. A
// cell whose text is longer than Excel allows, whose type or style no sheet
// holds, or whose XML is broken or nested too deep is unreadable. Its errors
// never hold cell text.
func readCell(d *xml.Decoder, start xml.StartElement, depth int) (xmlCell, error) {
	c := xmlCell{Ref: attr(start, "r"), Style: attr(start, "s"), Type: attr(start, "t")}
	if !cellTypes[c.Type] {
		return xmlCell{}, fmt.Errorf("%w: the sheet has a cell of an unknown type", ErrUnreadable)
	}
	if c.Style != "" && !styleIndex(c.Style) {
		return xmlCell{}, fmt.Errorf("%w: the sheet has a cell with a bad style", ErrUnreadable)
	}
	var open []string // the elements open inside the cell
	size := 0
	for {
		tok, err := d.Token()
		if err != nil {
			var syntax *xml.SyntaxError
			if errors.As(err, &syntax) {
				return xmlCell{}, fmt.Errorf("%w: the sheet's XML is broken on its line %d", ErrUnreadable, syntax.Line)
			}
			return xmlCell{}, fmt.Errorf("%w: the sheet's XML is broken", ErrUnreadable)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if depth+len(open)+1 > maxDepth {
				return xmlCell{}, fmt.Errorf("%w: the sheet's XML is nested too deep", ErrUnreadable)
			}
			open = append(open, el.Name.Local)
			if len(open) == 1 && el.Name.Local == "v" {
				c.hasValue = true
			}
		case xml.EndElement:
			if len(open) == 0 {
				return c, nil
			}
			open = open[:len(open)-1]
		case xml.CharData:
			var to *[]byte
			switch strings.Join(open, "/") {
			case "v":
				to = &c.v
			case "is/t", "is/r/t":
				to = &c.text
			default:
				continue
			}
			if size += len(el); size > maxCellText {
				return xmlCell{}, fmt.Errorf("%w: a cell is longer than Excel allows", ErrUnreadable)
			}
			*to = append(*to, el...)
		}
	}
}

// styleIndex reports whether s is a cell's style index: 1 to 9 ASCII digits.
func styleIndex(s string) bool {
	if len(s) == 0 || len(s) > 9 {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// writeCell writes c, at column col of line, as a cell excelize reads the
// same way. A formula is left out: excelize reads its saved value.
func writeCell(out *bytes.Buffer, c xmlCell, col, line int) {
	ref, _ := excelize.CoordinatesToCellName(col, line) // col and line are in range
	fmt.Fprintf(out, `<c r="%s"`, ref)
	if c.Style != "" {
		out.WriteString(` s="`)
		_ = xml.EscapeText(out, []byte(c.Style)) // a bytes.Buffer does not fail
		out.WriteString(`"`)
	}
	if c.Type == "inlineStr" {
		out.WriteString(` t="inlineStr"><is><t xml:space="preserve">`)
		_ = xml.EscapeText(out, c.text)
		out.WriteString(`</t></is></c>`)
		return
	}
	if c.Type != "" {
		out.WriteString(` t="`)
		_ = xml.EscapeText(out, []byte(c.Type))
		out.WriteString(`"`)
	}
	out.WriteString(`>`)
	if c.hasValue {
		out.WriteString(`<v>`)
		_ = xml.EscapeText(out, c.v)
		out.WriteString(`</v>`)
	}
	out.WriteString(`</c>`)
}

func attr(el xml.StartElement, name string) string {
	for _, a := range el.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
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
