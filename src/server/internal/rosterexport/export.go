// Package rosterexport writes a published month's roster as an Excel
// workbook (AC-51): one line per shift, with the person who holds it after
// every approved trade and reassignment, and the person the roster gave it
// to. It writes only; the API reads the roster and decides who may export
// it.
package rosterexport

import (
	"errors"
	"fmt"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/datefmt"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// ErrNotPublished reports a roster that is still a Draft: only a published
// month is exported.
var ErrNotPublished = errors.New("only a published roster is exported")

// Row is one shift of the export.
type Row struct {
	// Date is the local date the shift starts on, YYYY-MM-DD.
	Date string
	// Code and Label are the shift type's.
	Code, Label string
	// Starts and Ends are the local times, HH:MM.
	Starts, Ends string
	// HolderStaffID and Holder are who holds the shift now; both empty for
	// a vacancy.
	HolderStaffID, Holder string
	// Rostered is the name of the person the roster gave the shift to;
	// empty for a vacancy the roster posted.
	Rostered string
	// Traded reports that a trade or reassignment changed the holder.
	Traded bool
}

// words are the workbook's texts in one language.
type words struct {
	lang                                                                        string
	sheet                                                                       string
	date, code, shift, starts, ends, staffID, holder, rostered, traded, vacancy string
	yes                                                                         string
	title                                                                       string // unit, month
}

var languages = map[string]words{
	"th": {lang: "th", sheet: "ตารางเวร", date: "วันที่", code: "รหัส", shift: "เวร", starts: "เริ่ม", ends: "สิ้นสุด",
		staffID: "รหัสพนักงาน", holder: "ผู้ถือเวร", rostered: "ตามตารางเดิม", traded: "แลกแล้ว",
		vacancy: "ว่าง", yes: "ใช่", title: "ตารางเวร %s เดือน %s"},
	"en": {lang: "en", sheet: "Roster", date: "Date", code: "Code", shift: "Shift", starts: "Starts", ends: "Ends",
		staffID: "Staff ID", holder: "Holder", rostered: "Rostered", traded: "Traded",
		vacancy: "Vacancy", yes: "Yes", title: "Roster of %s, %s"},
}

// month writes m in w's language: Thai with the Buddhist-era year, English
// as YYYY-MM.
func (w words) month(m roster.Month) string {
	if w.lang == "th" {
		return datefmt.Month(m.String(), w.lang)
	}
	return m.String()
}

// day writes date, YYYY-MM-DD, in w's language: Thai with the
// Buddhist-era year, English as it is.
func (w words) day(date string) string {
	if w.lang == "th" {
		return datefmt.Date(date, w.lang)
	}
	return date
}

// textFormat is Excel's built-in number format "@", text.
const textFormat = 49

// Workbook returns an .xlsx of unit unitName's roster for month m in
// language lang, th or en, any other language as th: a title line, a
// header, and rows in their order. In Thai the month and dates carry the
// Buddhist-era year (AC-11), such as 1 พ.ย. 2569; in English they stay ISO,
// such as 2026-11-01, which sorts as text. A vacancy's holder reads as the
// language's word for it. Every cell is written as text or a plain value,
// never as a formula, whatever a name begins with.
func Workbook(lang, unitName string, m roster.Month, rows []Row) ([]byte, error) {
	w, ok := languages[lang]
	if !ok {
		w = languages["th"]
	}
	b, err := write(w, unitName, m, rows)
	if err != nil {
		return nil, fmt.Errorf("write roster export: %w", err)
	}
	return b, nil
}

func write(w words, unitName string, m roster.Month, rows []Row) (out []byte, err error) {
	f := excelize.NewFile()
	defer func() {
		// Close releases the file's temporary parts; an error there is
		// reported, not dropped.
		if cerr := f.Close(); cerr != nil && err == nil {
			out, err = nil, fmt.Errorf("close: %w", cerr)
		}
	}()
	if err := f.SetSheetName("Sheet1", w.sheet); err != nil {
		return nil, err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: textFormat})
	if err != nil {
		return nil, err
	}
	if err := f.SetColStyle(w.sheet, "A:I", text); err != nil {
		return nil, err
	}
	if err := f.SetCellStr(w.sheet, "A1", fmt.Sprintf(w.title, unitName, w.month(m))); err != nil {
		return nil, err
	}
	header := []any{w.date, w.code, w.shift, w.starts, w.ends, w.staffID, w.holder, w.rostered, w.traded}
	if err := f.SetSheetRow(w.sheet, "A2", &header); err != nil {
		return nil, err
	}
	for i, r := range rows {
		holder, rostered, traded := r.Holder, r.Rostered, ""
		if r.Holder == "" {
			holder = w.vacancy
		}
		if r.Traded {
			traded = w.yes
		}
		line := []any{w.day(r.Date), r.Code, r.Label, r.Starts, r.Ends, r.HolderStaffID, holder, rostered, traded}
		if err := f.SetSheetRow(w.sheet, fmt.Sprintf("A%d", i+3), &line); err != nil {
			return nil, err
		}
	}
	for col, width := range map[string]float64{"A": 12, "B": 6, "C": 16, "D": 8, "E": 8, "F": 12, "G": 24, "H": 24, "I": 8} {
		if err := f.SetColWidth(w.sheet, col, col, width); err != nil {
			return nil, err
		}
	}
	if err := f.SetPanes(w.sheet, &excelize.Panes{Freeze: true, YSplit: 2, TopLeftCell: "A3", ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
