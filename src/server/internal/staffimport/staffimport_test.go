package staffimport_test

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// workbook returns an .xlsx file whose first sheet holds rows.
func workbook(t *testing.T, rows ...[]any) []byte {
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

var header = []any{"Staff ID", "Name", "Track", "Rank", "Home unit"}

// AC-05: the staff list is read from the first sheet, after its header, one
// person per row, skipping blank rows.
func TestAC05ReadTakesOnePersonPerRow(t *testing.T) {
	rows, err := staffimport.Read(bytes.NewReader(workbook(t,
		header,
		[]any{"N001", "Ann", "Nursing", "RN", "Ward 5A"},
		[]any{},
		[]any{1002, " Bea ", "Nursing", "PN", "Surgery / Ward 5B"},
	)))
	if err != nil {
		t.Fatal(err)
	}
	want := []staffimport.Row{
		{Line: 2, StaffID: "N001", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5A"},
		{Line: 4, StaffID: "1002", Name: " Bea ", Track: "Nursing", Rank: "PN", HomeUnit: "Surgery / Ward 5B"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v, want %+v", rows, want)
	}
}

// AC-05: a file that is not a workbook, lists no one or lists too many is
// refused whole.
func TestAC05ReadRefusesWhatIsNotAStaffList(t *testing.T) {
	many := [][]any{header}
	for i := range staffimport.MaxRows + 1 {
		many = append(many, []any{fmt.Sprintf("N%05d", i), "Name", "Nursing", "RN", "Ward 5A"})
	}
	for _, c := range []struct {
		name string
		file []byte
		want error
	}{
		{"AC-05/not a workbook", []byte("staff id,name\nN001,Ann\n"), staffimport.ErrUnreadable},
		{"AC-05/only a header", workbook(t, header), staffimport.ErrNoRows},
		{"AC-05/more than 5,000 people", workbook(t, many...), staffimport.ErrTooManyRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := staffimport.Read(bytes.NewReader(c.file)); !errors.Is(err, c.want) {
				t.Errorf("Read = %v, want %v", err, c.want)
			}
		})
	}
}

// fixtureTree is Hospital → Surgery → Ward 5A, Ward 5B; Hospital →
// Medicine → Ward 5A.
func fixtureTree(t *testing.T) *org.Tree {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "s-5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "s-5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
		{ID: "m-5a", ParentID: "medicine", Name: "Ward 5A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

var tracks = []track.Track{
	{ID: "nursing", Name: "Nursing", Ranks: []track.Rank{{ID: "pn", Name: "PN", Level: 1}, {ID: "rn", Name: "RN", Level: 2}}},
	{ID: "medicine", Name: "Medicine", Ranks: []track.Rank{{ID: "intern", Name: "Intern", Level: 1}}},
}

// AC-05: each row resolves to a person with one track, one rank of that
// track and one home unit.
func TestAC05ResolveMatchesTracksRanksAndUnits(t *testing.T) {
	got, problems := staffimport.Resolve([]staffimport.Row{
		{Line: 2, StaffID: " N001 ", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 3, StaffID: "N002", Name: "Bea", Track: "Nursing", Rank: "PN", HomeUnit: "Surgery / Ward 5A"},
		{Line: 4, StaffID: "D001", Name: "Dee", Track: "Medicine", Rank: "Intern", HomeUnit: "Hospital/Medicine/Ward 5A"},
	}, tracks, fixtureTree(t))
	want := []people.NewPerson{
		{StaffID: "N001", Name: "Ann", TrackID: "nursing", RankID: "rn", HomeUnitID: "s-5b"},
		{StaffID: "N002", Name: "Bea", TrackID: "nursing", RankID: "pn", HomeUnitID: "s-5a"},
		{StaffID: "D001", Name: "Dee", TrackID: "medicine", RankID: "intern", HomeUnitID: "m-5a"},
	}
	if len(problems) > 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("Resolve = %+v, %+v; want %+v and no problem", got, problems, want)
	}
}

// AC-05: every problem is reported with its line and column, and a row with
// one is left out.
func TestAC05ResolveReportsEveryProblem(t *testing.T) {
	got, problems := staffimport.Resolve([]staffimport.Row{
		{Line: 2, StaffID: "N001", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 3, StaffID: "n001", Name: "Ann again", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 4, StaffID: "", Name: " ", Track: "Pharmacy", Rank: "RN", HomeUnit: "Ward 9"},
		{Line: 5, StaffID: "N 3", Name: strings.Repeat("x", 201), Track: "Medicine", Rank: "RN", HomeUnit: "Ward 5A"},
		{Line: 6, StaffID: "N004", Name: "Dee", Track: "Nursing", Rank: "RN", HomeUnit: "Surgery//Ward 5A"},
	}, tracks, fixtureTree(t))
	want := []staffimport.Problem{
		{Line: 3, Column: "staffId", Code: "staff_id_repeated"},
		{Line: 4, Column: "staffId", Code: "staff_id_missing"},
		{Line: 4, Column: "name", Code: "name_missing"},
		{Line: 4, Column: "track", Code: "track_unknown"},
		{Line: 4, Column: "homeUnit", Code: "unit_unknown"},
		{Line: 5, Column: "staffId", Code: "staff_id_invalid"},
		{Line: 5, Column: "name", Code: "name_invalid"},
		{Line: 5, Column: "rank", Code: "rank_unknown"},
		{Line: 5, Column: "homeUnit", Code: "unit_ambiguous"},
		{Line: 6, Column: "homeUnit", Code: "unit_unknown"},
	}
	if len(got) != 1 || got[0].StaffID != "N001" || !reflect.DeepEqual(problems, want) {
		t.Errorf("Resolve = %+v,\n%+v;\nwant only N001 and\n%+v", got, problems, want)
	}
}
