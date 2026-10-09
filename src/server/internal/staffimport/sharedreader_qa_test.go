package staffimport_test

// QA regression tests for VEIN-044: the staff import reads through the
// shared sheet reader and keeps its behaviour (AC-05).

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
)

// AC-05: the staff import's errors are the shared reader's, still named as
// the staff list's.
func TestAC05QASharedReaderKeepsTheStaffListsErrors(t *testing.T) {
	if !errors.Is(staffimport.ErrUnreadable, sheet.ErrUnreadable) || !errors.Is(staffimport.ErrNoRows, sheet.ErrNoRows) ||
		!errors.Is(staffimport.ErrTooManyRows, sheet.ErrTooManyRows) {
		t.Error("the staff import's errors are not the shared reader's")
	}
	_, err := staffimport.Read(bytes.NewReader(workbook(t, header)))
	if !errors.Is(err, staffimport.ErrNoRows) || !strings.HasPrefix(err.Error(), "read staff list: ") {
		t.Errorf("Read = %v; want ErrNoRows, as the staff list's", err)
	}
}

// AC-05: a staff ID typed as a number reads as Excel shows it, as it did
// before the reader was shared, when its format writes the ID's letters or
// pads it with zeros.
func TestAC05QASharedReaderKeepsStaffIDsAsExcelShowsThem(t *testing.T) {
	for _, c := range []struct {
		name   string
		value  any
		format string
		want   string
	}{
		{"AC-05/a whole number", 1002, "", "1002"},
		{"AC-05/a whole number padded with zeros", 1002, "00000", "01002"},
		{"AC-05/a whole number whose format writes the ID's letter", 7, `"N"000`, "N007"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := excelize.NewFile()
			defer f.Close()
			for i, r := range [][]any{header, {c.value, "Ann", "Nursing", "RN", "Ward 5B"}} {
				if err := f.SetSheetRow("Sheet1", "A"+string(rune('1'+i)), &r); err != nil {
					t.Fatal(err)
				}
			}
			if c.format != "" {
				s, err := f.NewStyle(&excelize.Style{CustomNumFmt: &c.format})
				if err != nil {
					t.Fatal(err)
				}
				if err := f.SetCellStyle("Sheet1", "A2", "A2", s); err != nil {
					t.Fatal(err)
				}
			}
			var b bytes.Buffer
			if err := f.Write(&b); err != nil {
				t.Fatal(err)
			}
			rows, err := staffimport.Read(bytes.NewReader(b.Bytes()))
			if err != nil || len(rows) != 1 || rows[0].StaffID != c.want || rows[0].StaffIDNotAnID {
				t.Errorf("Read = %+v, %v; want staff ID %q", rows, err, c.want)
			}
		})
	}
}
