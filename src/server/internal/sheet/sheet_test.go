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

// A whole number in column A reads as its digits when its format shows it
// as a date, and as its format shows it when that is digits only.
func TestReadTakesAWholeNumberInColumnAAsItsDigits(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	for i, r := range [][]any{{"ID"}, {1002}, {123}, {1002}, {"1/2/2026"}} {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	date, err := f.NewStyle(&excelize.Style{NumFmt: 14})
	if err != nil {
		t.Fatal(err)
	}
	padded := "00000"
	zeros, err := f.NewStyle(&excelize.Style{CustomNumFmt: &padded})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		cell  string
		style int
	}{{"A2", date}, {"A3", zeros}, {"A5", date}} {
		if err := f.SetCellStyle("Sheet1", s.cell, s.cell, s.style); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	_, rows, err := sheet.Read(bytes.NewReader(b.Bytes()), sheet.Options{Columns: 1, MaxRows: 10, MaxLines: 10})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.Cell(1))
	}
	if want := []string{"1002", "00123", "1002", "1/2/2026"}; !reflect.DeepEqual(got, want) {
		t.Errorf("column A = %q, want %q", got, want)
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
