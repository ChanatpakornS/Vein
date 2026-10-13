package rosterimport

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// TemplateRow is one person's row of a template: who they are, and the
// codes of the shifts the roster gives them, by day from 1.
type TemplateRow struct {
	StaffID string
	Name    string
	Days    [maxDays][]string
}

// Code is a shift code the template lists on its second sheet, for the
// people filling it in. Start and Length are in minutes, as a
// shifttype.Type has them.
type Code struct {
	Code, Label, Track string
	Start, Length      int
}

// textFormat is Excel's built-in number format "@", text.
const textFormat = 49

// Template returns an .xlsx roster for month m that Read reads back as it
// is: its first sheet, Roster, has the header Read expects and one row per
// row of rows, with each day's codes between spaces, and its second sheet,
// Codes, lists codes with their times. Staff IDs are written as text, and
// the staff ID column is formatted as text, so that leading zeros and
// letters stay, in the IDs written and in those typed in later.
func Template(m roster.Month, rows []TemplateRow, codes []Code) ([]byte, error) {
	b, err := writeTemplate(m, rows, codes)
	if err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	return b, nil
}

func writeTemplate(m roster.Month, rows []TemplateRow, codes []Code) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Roster"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: textFormat})
	if err != nil {
		return nil, err
	}
	if err := f.SetColStyle(sheet, "A", text); err != nil {
		return nil, err
	}
	header := []any{"Staff ID", "Name"}
	for d := 1; d <= m.Days(); d++ {
		header = append(header, d)
	}
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		return nil, err
	}
	for i, r := range rows {
		line := []any{r.StaffID, r.Name}
		for d := range m.Days() {
			line = append(line, strings.Join(r.Days[d], " "))
		}
		if err := f.SetSheetRow(sheet, fmt.Sprintf("A%d", i+2), &line); err != nil {
			return nil, err
		}
	}
	last, _ := excelize.ColumnNumberToName(firstDayColumn - 1 + m.Days()) // in range
	if err := f.SetColWidth(sheet, "A", "A", 12); err != nil {
		return nil, err
	}
	if err := f.SetColWidth(sheet, "B", "B", 24); err != nil {
		return nil, err
	}
	if err := f.SetColWidth(sheet, "C", last, 5); err != nil {
		return nil, err
	}
	if err := f.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 2, YSplit: 1, TopLeftCell: "C2", ActivePane: "bottomRight"}); err != nil {
		return nil, err
	}
	const codesSheet = "Codes"
	if _, err := f.NewSheet(codesSheet); err != nil {
		return nil, err
	}
	all := [][]any{{"Code", "Shift", "Track", "Starts", "Ends"}}
	for _, c := range codes {
		all = append(all, []any{c.Code, c.Label, c.Track, shifttype.Clock(c.Start),
			shifttype.Clock((c.Start + c.Length) % shifttype.MinutesPerDay)})
	}
	for i, r := range all {
		if err := f.SetSheetRow(codesSheet, fmt.Sprintf("A%d", i+1), &r); err != nil {
			return nil, err
		}
	}
	if err := f.SetColWidth(codesSheet, "B", "C", 20); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
