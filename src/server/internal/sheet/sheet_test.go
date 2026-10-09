package sheet_test

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
)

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

// Read keeps the header and the kept columns of every line that is not
// blank, says which lines have more beyond them, and which first cells hold
// no ID as typed.
func TestReadKeepsTheHeaderAndTheColumnsAsked(t *testing.T) {
	header, rows, err := sheet.Read(bytes.NewReader(book(t,
		[]any{"ID", "Name", 1, 2},
		[]any{"N001", "Ann", "ช"},
		[]any{},
		[]any{1.5, nil, nil, "ด", "spill"},
		[]any{nil, nil, nil, nil, "only beyond"},
	)), sheet.Options{Columns: 4, MaxRows: 10, MaxLines: 40})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(header, []string{"ID", "Name", "1", "2"}) {
		t.Errorf("header = %q", header)
	}
	want := []sheet.Row{
		{Line: 2, Cells: []string{"N001", "Ann", "ช"}},
		{Line: 4, Cells: []string{"1.5", "", "", "ด"}, Beyond: true, NotAnID: true},
		{Line: 5, Beyond: true},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v,\nwant %+v", rows, want)
	}
	if rows[0].Cell(3) != "ช" || rows[0].Cell(4) != "" || rows[0].Cell(0) != "" {
		t.Errorf("Cell = %q, %q, %q", rows[0].Cell(3), rows[0].Cell(4), rows[0].Cell(0))
	}
}

// A whole number in column A reads as its digits when the caller asks for
// numeric IDs and its format shows it as a date, a time or a plain amount;
// a format that writes letters or zeros, and every format without the
// option, reads as Excel shows it.
func TestReadTakesAWholeNumberInColumnAAsItsDigits(t *testing.T) {
	text := func(s string) *string { return &s }
	cells := []struct {
		value  any
		style  *excelize.Style
		plain  string // without NumericIDs: "" for a date, "*" for any
		digits string // with NumericIDs
	}{
		{1002, nil, "1002", "1002"},
		{1002, &excelize.Style{NumFmt: 14}, "", "1002"},
		{1002, &excelize.Style{NumFmt: 22}, "", "1002"},
		{1002, &excelize.Style{NumFmt: 3}, "1,002", "1002"},
		{1002, &excelize.Style{NumFmt: 2}, "1002.00", "1002"},
		{1002, &excelize.Style{CustomNumFmt: text("[$-107]d/m/bbbb")}, "*", "1002"},
		{1002, &excelize.Style{CustomNumFmt: text("[h]:mm")}, "*", "1002"},
		{123, &excelize.Style{CustomNumFmt: text("00000")}, "00123", "00123"},
		{7, &excelize.Style{CustomNumFmt: text(`"N"000`)}, "N007", "N007"},
		{1002, &excelize.Style{CustomNumFmt: text("0000-00")}, "0010-02", "0010-02"},
		{1002, &excelize.Style{CustomNumFmt: text(`"day "0`)}, "day 1002", "day 1002"},
		{"1/2/2026", &excelize.Style{NumFmt: 14}, "1/2/2026", "1/2/2026"},
	}
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetCellValue("Sheet1", "A1", "ID"); err != nil {
		t.Fatal(err)
	}
	for i, c := range cells {
		cell := fmt.Sprintf("A%d", i+2)
		if err := f.SetCellValue("Sheet1", cell, c.value); err != nil {
			t.Fatal(err)
		}
		if c.style == nil {
			continue
		}
		s, err := f.NewStyle(c.style)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetCellStyle("Sheet1", cell, cell, s); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	for _, numeric := range []bool{false, true} {
		t.Run(fmt.Sprintf("NumericIDs=%t", numeric), func(t *testing.T) {
			_, rows, err := sheet.Read(bytes.NewReader(b.Bytes()), sheet.Options{Columns: 1, MaxRows: 20, MaxLines: 20, NumericIDs: numeric})
			if err != nil || len(rows) != len(cells) {
				t.Fatalf("Read = %d rows, %v; want %d", len(rows), err, len(cells))
			}
			for i, c := range cells {
				got := rows[i].Cell(1)
				switch {
				case numeric && got != c.digits:
					t.Errorf("A%d = %q, want %q", i+2, got, c.digits)
				case !numeric && c.plain == "" && (got == "" || got == fmt.Sprint(c.value)):
					t.Errorf("A%d = %q, want it as Excel shows a date", i+2, got)
				case !numeric && c.plain != "" && c.plain != "*" && got != c.plain:
					t.Errorf("A%d = %q, want %q", i+2, got, c.plain)
				}
			}
		})
	}
}

// A shared string past the kept columns is something there only when its
// text is not blank: its raw value is an index, never blank.
func TestReadLooksAtTheTextOfSharedStringsPastTheKeptColumns(t *testing.T) {
	_, rows, err := sheet.Read(bytes.NewReader(book(t,
		[]any{"ID", "Name"},
		[]any{"N001", "Ann", "   "},
		[]any{"N002", "Bob", "", "  ", "spill"},
		[]any{"N003", "Cid", " ", "\u00a0"},
		[]any{nil, nil, "only beyond"},
		[]any{nil, nil, "   "},
	)), sheet.Options{Columns: 2, MaxRows: 10, MaxLines: 10})
	if err != nil {
		t.Fatal(err)
	}
	want := []sheet.Row{
		{Line: 2, Cells: []string{"N001", "Ann"}},
		{Line: 3, Cells: []string{"N002", "Bob"}, Beyond: true},
		{Line: 4, Cells: []string{"N003", "Cid"}},
		{Line: 5, Beyond: true},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v,\nwant %+v", rows, want)
	}
}

func TestReadRefusesWhatItCannotTake(t *testing.T) {
	o := sheet.Options{Columns: 2, MaxRows: 2, MaxLines: 5}
	for _, c := range []struct {
		name string
		file []byte
		want error
	}{
		{"not a workbook", []byte("ID,Name\nN001,Ann\n"), sheet.ErrUnreadable},
		{"only a header", book(t, []any{"ID", "Name"}), sheet.ErrNoRows},
		{"more rows than asked", book(t, []any{"ID"}, []any{"a"}, []any{"b"}, []any{"c"}), sheet.ErrTooManyRows},
		{"more lines than looked at", book(t, []any{"ID"}, []any{}, []any{}, []any{}, []any{}, []any{"a"}), sheet.ErrTooManyRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, rows, err := sheet.Read(bytes.NewReader(c.file), o)
			if !errors.Is(err, c.want) {
				t.Errorf("Read = %+v, %v; want %v", rows, err, c.want)
			}
			if err != nil && strings.Contains(err.Error(), "N001") {
				t.Errorf("error %q holds cell text", err)
			}
		})
	}
}
