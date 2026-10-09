// Package sheet reads the first sheet of an .xlsx workbook, such as a staff
// list (AC-05) or a roster (AC-13), as text, the way Excel shows its cells,
// and refuses a file that would cost too much to read. It reads only; the
// importers check what the cells say.
//
// Read never loads the whole sheet: it streams the sheet's XML, keeps the
// columns the caller asks for of a bounded number of lines, and has
// excelize read the cell values of that much alone. Its errors never hold
// cell text.
package sheet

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
)

// unzipLimit bounds what reading a file may unpack, so a small file that
// expands into a huge one is refused.
const unzipLimit = 64 << 20

// maxSharedStrings bounds the workbook's shared strings, which excelize
// decodes whole: 16 MiB is far more than the text of a list of 5,000
// people or a month's roster for them.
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
	// ErrNoRows reports a sheet with nothing below its header.
	ErrNoRows = errors.New("the file lists no one")
	// ErrTooManyRows reports a sheet with more rows than the caller takes,
	// or one longer than such a list can be.
	ErrTooManyRows = errors.New("the file lists too many people")
)

// Options say how much of the sheet Read keeps.
type Options struct {
	// Columns is how many columns, from A, Read keeps.
	Columns int
	// MaxRows is the most rows below the header the sheet may have, blank
	// rows aside.
	MaxRows int
	// MaxLines is the most sheet lines Read looks at, the header and blank
	// rows included; a sheet that goes on past it is refused as too long
	// without reading further.
	MaxLines int
	// NumericIDs has a whole number in column A read as its digits when its
	// number format is a date's or a time's, or one of Excel's own that
	// shows the number with thousands separators or decimals: an ID typed
	// as a number that Excel took for a date or dressed as an amount. A
	// format that writes more, such as "N"000 or 00000, still shows it.
	// Without NumericIDs every cell reads as Excel shows it.
	NumericIDs bool
}

// Row is one line below the header, as Excel shows its cells.
type Row struct {
	// Line is the row's number in the sheet, from 1 for the header.
	Line int
	// Cells are the line's kept columns, from A; trailing blank ones may be
	// left out.
	Cells []string
	// Beyond reports something in a column past the kept ones.
	Beyond bool
	// NotAnID reports a cell in column A that holds no ID as typed: an
	// error value such as #N/A, TRUE or FALSE, a date, or a number that is
	// not a whole number of at most 15 digits, the most Excel keeps exactly.
	// With Options.NumericIDs, a whole number in column A whose number
	// format is a date's, a time's or a plain amount's is an ID, and in
	// Cells as its digits.
	NotAnID bool
}

// Cell returns the row's cell in column col, from 1, or "".
func (r Row) Cell(col int) string {
	if col >= 1 && col <= len(r.Cells) {
		return r.Cells[col-1]
	}
	return ""
}

// Read returns the first line of the first sheet of the workbook r, its
// header, and every later line that is not blank in the kept columns or has
// something beyond them.
func Read(r io.Reader, o Options) (header []string, rows []Row, err error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: unzipLimit})
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 || f.WorkBook == nil || len(f.WorkBook.Sheets.Sheet) == 0 {
		return nil, nil, fmt.Errorf("%w: the workbook has no sheet", ErrUnreadable)
	}
	part, err := sheetPart(f, f.WorkBook.Sheets.Sheet[0].ID)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	data, ok := f.Pkg.Load(part)
	raw, _ := data.([]byte)
	if !ok || raw == nil {
		return nil, nil, fmt.Errorf("%w: the first sheet has no data", ErrUnreadable)
	}
	kept, err := keepColumns(raw, f.CharsetReader, o)
	if err != nil {
		return nil, nil, err
	}
	// excelize reads the cut-down sheet in place of the whole one, so that
	// shared strings, number formats and the like read as Excel shows them.
	f.Pkg.Store(part, kept.xml)
	var shared []byte
	if data, ok := f.Pkg.Load(sharedStringsPart); ok {
		if shared, _ = data.([]byte); len(shared) > maxSharedStrings {
			return nil, nil, fmt.Errorf("%w: the shared strings are larger than a list's can be", ErrUnreadable)
		}
	}
	if len(kept.sharedBeyond) > 0 {
		if err := kept.resolveSharedBeyond(shared, f.CharsetReader); err != nil {
			return nil, nil, err
		}
	}
	dates := dateStyles{f: f, known: map[string]bool{}}
	cells, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if len(cells) > 0 {
		header = cells[0]
	}
	for line := 2; line <= kept.last; line++ {
		var c []string
		if line <= len(cells) {
			c = cells[line-1]
		}
		if blank(c) && !kept.beyond[line] {
			continue
		}
		if len(rows) == o.MaxRows {
			return nil, nil, ErrTooManyRows
		}
		// A whole number in column A that its format shows as a date or
		// an amount is an ID typed as a number, when the caller says so:
		// it reads as its digits.
		if n := kept.number[line]; o.NumericIDs && n != "" && len(c) > 0 && dates.of(kept.style[line]) {
			c[0] = n
		}
		rows = append(rows, Row{Line: line, Cells: c, Beyond: kept.beyond[line], NotAnID: kept.notAnID[line]})
	}
	if len(rows) == 0 {
		return nil, nil, ErrNoRows
	}
	return header, rows, nil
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
	// xml is a sheet of the cells in the kept columns of lines up to last.
	xml []byte
	// last is the last line with a cell.
	last int
	// beyond holds the lines with something in a column past the kept ones.
	beyond map[int]bool
	// notAnID holds the lines whose cell in column A holds no ID as typed.
	notAnID map[int]bool
	// number holds the digits of the whole number in column A, by line,
	// and style that cell's style index.
	number map[int]string
	style  map[int]string
	// sharedBeyond holds, by line, the shared strings' indices of the
	// cells past the kept columns of a line not yet known to have
	// something there: whether they do depends on the strings' text.
	sharedBeyond map[int][]int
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

// wholeNumber returns the digits of the whole number a number cell holds,
// or "" if it holds none or is not a number cell.
func (c xmlCell) wholeNumber() string {
	if (c.Type != "" && c.Type != "n") || c.notAnID() {
		return ""
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(c.value()), 64)
	if err != nil {
		return ""
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// notAnID reports whether the cell, as an ID, holds no ID as typed.
func (c xmlCell) notAnID() bool {
	switch c.Type {
	case "s", "str", "inlineStr":
		return false
	case "", "n":
		v := strings.TrimSpace(c.value())
		if v == "" {
			return false // a missing ID, which the importer reports as such
		}
		n, err := strconv.ParseFloat(v, 64)
		return err != nil || n < 0 || n >= 1e15 || n != math.Trunc(n)
	default: // "e" (an error value such as #N/A), "b" or "d"
		return true
	}
}

// keepColumns streams the sheet's XML and keeps what Read looks at. A sheet
// whose XML is broken anywhere up to o.MaxLines is unreadable; one with a
// row past o.MaxLines is too long. Its errors never hold cell text.
func keepColumns(sheet []byte, charset func(string, io.Reader) (io.Reader, error), o Options) (kept, error) {
	k := kept{beyond: map[int]bool{}, notAnID: map[int]bool{}, number: map[int]string{}, style: map[int]string{},
		sharedBeyond: map[int][]int{}}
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
				if next > o.MaxLines {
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
				if col > o.Columns {
					k.markBeyond(line, c, hasValue)
					continue
				}
				if col == 1 && c.notAnID() {
					k.notAnID[line] = true
				}
				if col == 1 {
					if n := c.wholeNumber(); n != "" {
						k.number[line], k.style[line] = n, c.Style
					}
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

func blank(row []string) bool {
	for _, c := range row {
		if names.Trim(c) != "" {
			return false
		}
	}
	return true
}

// sharedStringsPart is the package part of the workbook's shared strings,
// where excelize reads them.
const sharedStringsPart = "xl/sharedStrings.xml"

// markBeyond notes c, a cell of line past the kept columns, whose raw value
// is not blank when hasValue. A shared string's raw value is its index in
// the shared strings, so whether it shows anything waits for their text.
func (k *kept) markBeyond(line int, c xmlCell, hasValue bool) {
	if k.beyond[line] || !hasValue {
		return
	}
	if c.Type != "s" {
		k.beyond[line] = true
		delete(k.sharedBeyond, line)
		return
	}
	i, err := strconv.Atoi(strings.TrimSpace(c.value()))
	if err != nil || i < 0 {
		k.beyond[line] = true // excelize shows the raw value
		delete(k.sharedBeyond, line)
		return
	}
	k.sharedBeyond[line] = append(k.sharedBeyond[line], i)
}

// resolveSharedBeyond marks beyond each line of k.sharedBeyond with a
// shared string past the kept columns that is not blank, or that shared,
// the workbook's shared strings, does not hold.
func (k *kept) resolveSharedBeyond(shared []byte, charset func(string, io.Reader) (io.Reader, error)) error {
	want := map[int]bool{}
	for _, is := range k.sharedBeyond {
		for _, i := range is {
			want[i] = false
		}
	}
	filled, err := sharedFilled(shared, charset, want)
	if err != nil {
		return err
	}
	for line, is := range k.sharedBeyond {
		for _, i := range is {
			if f, ok := filled[i]; !ok || f {
				k.beyond[line] = true
				break
			}
		}
	}
	return nil
}

// sharedFilled returns, for each index of want that the shared strings
// shared hold, whether its text, as excelize reads it, is not blank.
// Its errors never hold cell text.
func sharedFilled(shared []byte, charset func(string, io.Reader) (io.Reader, error), want map[int]bool) (map[int]bool, error) {
	got := map[int]bool{}
	if len(shared) == 0 {
		return got, nil
	}
	d := xml.NewDecoder(bytes.NewReader(shared))
	d.CharsetReader = charset
	var open []string
	var text []byte
	index := -1
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return got, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: the shared strings' XML is broken", ErrUnreadable)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if len(open)+1 > maxDepth {
				return nil, fmt.Errorf("%w: the shared strings' XML is nested too deep", ErrUnreadable)
			}
			open = append(open, el.Name.Local)
			if len(open) == 2 && el.Name.Local == "si" {
				index++
				text = text[:0]
			}
		case xml.EndElement:
			if len(open) == 0 {
				return nil, fmt.Errorf("%w: the shared strings' XML is broken", ErrUnreadable)
			}
			if len(open) == 2 && open[1] == "si" {
				if _, ok := want[index]; ok {
					got[index] = names.Trim(string(text)) != ""
				}
			}
			open = open[:len(open)-1]
		case xml.CharData:
			if len(open) < 2 || open[1] != "si" {
				continue
			}
			if _, ok := want[index]; !ok {
				continue
			}
			switch strings.Join(open[2:], "/") {
			case "t", "r/t":
				if len(text)+len(el) > maxCellText {
					return nil, fmt.Errorf("%w: a cell is longer than Excel allows", ErrUnreadable)
				}
				text = append(text, el...)
			}
		}
	}
}

// dateStyles tells which cell styles of f show a whole number as a date, a
// time or a plain amount, and remembers the answer for each style index.
type dateStyles struct {
	f     *excelize.File
	known map[string]bool
}

// of reports whether the cell style index style, "" for the default,
// shows a whole number as a date, a time or a plain amount.
func (ds dateStyles) of(style string) bool {
	if is, ok := ds.known[style]; ok {
		return is
	}
	is := false
	idx := 0
	if style != "" {
		idx, _ = strconv.Atoi(style) // readCell checked it is 1 to 9 digits
	}
	if s, err := ds.f.GetStyle(idx); err == nil && s != nil {
		if s.CustomNumFmt != nil {
			is = dateFormat(*s.CustomNumFmt)
		} else {
			is = dateFormatID(s.NumFmt) || amountFormatID(s.NumFmt)
		}
	}
	ds.known[style] = is
	return is
}

// dateFormatID reports whether the built-in number format id shows a date
// or a time: Excel's own, and those of its East Asian and Thai versions.
func dateFormatID(id int) bool {
	switch {
	case id >= 14 && id <= 22, id >= 45 && id <= 47, id >= 27 && id <= 36, id >= 50 && id <= 58, id >= 71 && id <= 81:
		return true
	}
	return false
}

// amountFormatID reports whether the built-in number format id shows a
// whole number as its digits with thousands separators or decimals alone:
// 0.00, #,##0, #,##0.00 and their accounting forms without a currency.
func amountFormatID(id int) bool {
	return id >= 2 && id <= 4 || id >= 37 && id <= 40
}

// dateFormat reports whether the number format code shows a positive
// number as a date or a time: whether its first section has a year,
// month, day, hour or second, outside quoted and escaped text, including a
// Thai year (b) and elapsed time ([h]).
func dateFormat(code string) bool {
	rs := []rune(code)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; r {
		case ';':
			return false
		case '"':
			for i++; i < len(rs) && rs[i] != '"'; i++ {
			}
		case '\\', '_', '*':
			i++ // the next character is shown, padded or repeated
		case '[':
			end := i + 1
			for end < len(rs) && rs[end] != ']' {
				end++
			}
			if inner := strings.ToLower(string(rs[i+1 : min(end, len(rs))])); inner != "" && strings.Trim(inner, "hms") == "" {
				return true
			}
			i = end
		default:
			if strings.ContainsRune("yYmMdDhHsSbB", r) {
				return true
			}
		}
	}
	return false
}
