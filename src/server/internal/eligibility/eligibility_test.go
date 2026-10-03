package eligibility_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

const (
	nursing  = "nursing"
	medicine = "medicine-track"
	rnLevel  = 2
)

// ac24Tree builds the AC-24 tree in memory, using each unit's key as its ID.
func ac24Tree(t *testing.T) *org.Tree {
	t.Helper()
	units := []org.Unit{{ID: "hospital", Name: "Hospital", Boundary: true}}
	for _, u := range ac24Units {
		units = append(units, org.Unit{ID: u.key, ParentID: u.parent, Name: u.name, Boundary: u.boundary})
	}
	tree, err := org.NewTree(units)
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	return tree
}

func rn(units ...string) eligibility.Person {
	return eligibility.Person{TrackID: nursing, RankLevel: rnLevel, UnitIDs: units}
}

func nursingShift(unit string) eligibility.Shift {
	return eligibility.Shift{UnitID: unit, TrackID: nursing, MinRankLevel: rnLevel}
}

func TestAC24ReferenceScenarios(t *testing.T) {
	tree := ac24Tree(t)
	for _, tc := range ac24Cases {
		t.Run(tc.person+" books "+tc.shiftUnit, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, rn(ac24Homes[tc.person]), nursingShift(tc.shiftUnit))
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if got.Allowed != tc.allowed {
				t.Errorf("Allowed = %v, want %v (failures %+v)", got.Allowed, tc.allowed, got.Failures)
			}
		})
	}
}

func TestAC22EvaluateReportsEachFailure(t *testing.T) {
	tree := ac24Tree(t)
	tests := []struct {
		name   string
		person eligibility.Person
		shift  eligibility.Shift
		want   []eligibility.Failure
	}{
		{
			name:   "above the person's level",
			person: rn("ward-5a"),
			shift:  nursingShift("surgery"),
			want:   []eligibility.Failure{{Check: eligibility.CheckLevel, UnitID: "ward-5a", Limit: "2", Actual: "1"}},
		},
		{
			name:   "across a trading boundary",
			person: rn("ward-5b"),
			shift:  nursingShift("ward-3a"),
			want:   []eligibility.Failure{{Check: eligibility.CheckBoundary, UnitID: "ward-5b", Limit: "surgery", Actual: "ward-3a"}},
		},
		{
			name:   "AC-03/another track skips the rank check",
			person: eligibility.Person{TrackID: medicine, RankLevel: 9, UnitIDs: []string{"ward-5a"}},
			shift:  nursingShift("ward-5a"),
			want:   []eligibility.Failure{{Check: eligibility.CheckTrack, Limit: nursing, Actual: medicine}},
		},
		{
			name:   "rank below the minimum",
			person: eligibility.Person{TrackID: nursing, RankLevel: 1, UnitIDs: []string{"ward-5a"}},
			shift:  nursingShift("ward-5a"),
			want:   []eligibility.Failure{{Check: eligibility.CheckRank, Limit: "2", Actual: "1"}},
		},
		{
			name:   "AC-23/every membership's failures when none reaches",
			person: eligibility.Person{TrackID: nursing, RankLevel: 1, UnitIDs: []string{"ward-5a", "ward-3a"}},
			shift:  nursingShift("surgery"),
			want: []eligibility.Failure{
				{Check: eligibility.CheckRank, Limit: "2", Actual: "1"},
				{Check: eligibility.CheckLevel, UnitID: "ward-5a", Limit: "2", Actual: "1"},
				{Check: eligibility.CheckBoundary, UnitID: "ward-3a", Limit: "medicine", Actual: "surgery"},
				{Check: eligibility.CheckLevel, UnitID: "ward-3a", Limit: "2", Actual: "1"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, tt.person, tt.shift)
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if got.Allowed {
				t.Fatal("Allowed = true, want false")
			}
			if !reflect.DeepEqual(got.Failures, tt.want) {
				t.Errorf("Failures =\n%+v\nwant\n%+v", got.Failures, tt.want)
			}
		})
	}
}

func TestAC23SecondaryMembershipAddsScope(t *testing.T) {
	tree := ac24Tree(t)
	cat := rn("ward-5b", "medicine")

	got, err := eligibility.Evaluate(tree, cat, nursingShift("ward-3a"))
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !got.Allowed || len(got.Failures) != 0 {
		t.Errorf("Result = %+v, want allowed with no failures", got)
	}
}

func TestAC23AnyMembershipThatReachesIsEnough(t *testing.T) {
	tree := ac24Tree(t)
	tests := []struct {
		name   string
		person eligibility.Person
		shift  eligibility.Shift
		want   eligibility.Result
	}{
		{
			name:   "home membership reaches, a later one does not",
			person: rn("ward-5b", "ward-3a"),
			shift:  nursingShift("ward-5a"),
			want:   eligibility.Result{Allowed: true},
		},
		{
			name:   "a later membership reaches, the home one does not",
			person: rn("ward-3a", "ward-5b"),
			shift:  nursingShift("ward-5a"),
			want:   eligibility.Result{Allowed: true},
		},
		{
			name:   "AC-03/a reaching membership leaves only the track failure",
			person: eligibility.Person{TrackID: medicine, RankLevel: rnLevel, UnitIDs: []string{"ward-3a", "ward-5a"}},
			shift:  nursingShift("ward-5a"),
			want: eligibility.Result{Failures: []eligibility.Failure{
				{Check: eligibility.CheckTrack, Limit: nursing, Actual: medicine},
			}},
		},
		{
			name:   "the same unit listed twice is reported once",
			person: rn("ward-5a", "ward-5a"),
			shift:  nursingShift("surgery"),
			want: eligibility.Result{Failures: []eligibility.Failure{
				{Check: eligibility.CheckLevel, UnitID: "ward-5a", Limit: "2", Actual: "1"},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, tt.person, tt.shift)
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Result =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

// TestAC22RootIsTheBoundaryWhenNoUnitIsFlagged checks check 1 against a tree
// whose only boundary is the root, stored as one although its flag is unset.
func TestAC22RootIsTheBoundaryWhenNoUnitIsFlagged(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "root", Name: "Clinic"},
		{ID: "a", ParentID: "root", Name: "A"},
		{ID: "a1", ParentID: "a", Name: "A1"},
		{ID: "b", ParentID: "root", Name: "B"},
		{ID: "b1", ParentID: "b", Name: "B1"},
	})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	tests := []struct {
		name      string
		shiftUnit string
		want      eligibility.Result
	}{
		{"a unit in another branch at the same depth", "b1", eligibility.Result{Allowed: true}},
		{"a unit in another branch one level up", "b", eligibility.Result{Failures: []eligibility.Failure{
			{Check: eligibility.CheckLevel, UnitID: "a1", Limit: "2", Actual: "1"},
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, rn("a1"), nursingShift(tt.shiftUnit))
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Result =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestAC22RankAtOrAboveTheMinimum(t *testing.T) {
	tree := ac24Tree(t)
	tests := []struct {
		name      string
		rankLevel int
		want      eligibility.Result
	}{
		{"one below", rnLevel - 1, eligibility.Result{Failures: []eligibility.Failure{
			{Check: eligibility.CheckRank, Limit: "2", Actual: "1"},
		}}},
		{"equal", rnLevel, eligibility.Result{Allowed: true}},
		{"above", rnLevel + 1, eligibility.Result{Allowed: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := eligibility.Person{TrackID: nursing, RankLevel: tt.rankLevel, UnitIDs: []string{"ward-5a"}}
			got, err := eligibility.Evaluate(tree, p, nursingShift("ward-5a"))
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Result =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestEvaluateRejectsInputItCannotJudge(t *testing.T) {
	tree := ac24Tree(t)
	tests := []struct {
		name    string
		tree    *org.Tree
		person  eligibility.Person
		shift   eligibility.Shift
		wantErr error
	}{
		{"nil tree", nil, rn("ward-5a"), nursingShift("ward-5a"), org.ErrUnknownUnit},
		{"empty, non-nil membership list", tree, rn([]string{}...), nursingShift("ward-5a"), eligibility.ErrNoMembership},
		{"blank shift unit", tree, rn("ward-5a"), nursingShift(""), org.ErrUnknownUnit},
		{"blank membership unit", tree, rn(""), nursingShift("ward-5a"), org.ErrUnknownUnit},
		{"unknown membership after one that reaches", tree, rn("ward-5a", "missing"), nursingShift("ward-5a"), org.ErrUnknownUnit},
		{
			"blank tracks on both sides", tree,
			eligibility.Person{RankLevel: rnLevel, UnitIDs: []string{"ward-5a"}},
			eligibility.Shift{UnitID: "ward-5a", MinRankLevel: rnLevel},
			eligibility.ErrNoTrack,
		},
		{
			"blank person track", tree,
			eligibility.Person{RankLevel: rnLevel, UnitIDs: []string{"ward-5a"}},
			nursingShift("ward-5a"),
			eligibility.ErrNoTrack,
		},
		{
			"blank shift track", tree,
			rn("ward-5a"),
			eligibility.Shift{UnitID: "ward-5a", MinRankLevel: rnLevel},
			eligibility.ErrNoTrack,
		},
		{
			"unset person rank", tree,
			eligibility.Person{TrackID: nursing, UnitIDs: []string{"ward-5a"}},
			nursingShift("ward-5a"),
			eligibility.ErrInvalidRank,
		},
		{
			"unset shift minimum rank", tree,
			rn("ward-5a"),
			eligibility.Shift{UnitID: "ward-5a", TrackID: nursing},
			eligibility.ErrInvalidRank,
		},
		{
			"negative shift minimum rank", tree,
			rn("ward-5a"),
			eligibility.Shift{UnitID: "ward-5a", TrackID: nursing, MinRankLevel: -1},
			eligibility.ErrInvalidRank,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tt.tree, tt.person, tt.shift)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, eligibility.Result{}) {
				t.Errorf("Result = %+v, want the zero Result with an error", got)
			}
		})
	}
}

func TestEvaluateErrors(t *testing.T) {
	tree := ac24Tree(t)
	if _, err := eligibility.Evaluate(tree, rn(), nursingShift("ward-5a")); !errors.Is(err, eligibility.ErrNoMembership) {
		t.Errorf("no membership: error = %v, want ErrNoMembership", err)
	}
	if _, err := eligibility.Evaluate(tree, rn("ward-5a"), nursingShift("missing")); !errors.Is(err, org.ErrUnknownUnit) {
		t.Errorf("unknown shift unit: error = %v, want ErrUnknownUnit", err)
	}
	if _, err := eligibility.Evaluate(tree, rn("missing"), nursingShift("ward-5a")); !errors.Is(err, org.ErrUnknownUnit) {
		t.Errorf("unknown membership unit: error = %v, want ErrUnknownUnit", err)
	}
}
