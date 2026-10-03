package eligibility_test

import (
	"reflect"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// wantResult checks one Evaluate outcome. An allowed result must carry no
// failures; a refused one must carry exactly the failures given, in order.
func wantResult(t *testing.T, got eligibility.Result, err error, allowed bool, failures ...eligibility.Failure) {
	t.Helper()
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Allowed != allowed {
		t.Errorf("Allowed = %v, want %v (failures %+v)", got.Allowed, allowed, got.Failures)
	}
	if allowed {
		if len(got.Failures) != 0 {
			t.Errorf("Failures = %+v, want none when allowed", got.Failures)
		}
		return
	}
	if !reflect.DeepEqual(got.Failures, failures) {
		t.Errorf("Failures =\n%+v\nwant\n%+v", got.Failures, failures)
	}
}

func level(unit, limit, actual string) eligibility.Failure {
	return eligibility.Failure{Check: eligibility.CheckLevel, UnitID: unit, Limit: limit, Actual: actual}
}

func boundary(unit, limit, actual string) eligibility.Failure {
	return eligibility.Failure{Check: eligibility.CheckBoundary, UnitID: unit, Limit: limit, Actual: actual}
}

// AC-24: every row of the story's table, with the reason the story gives for
// each refusal: "above her level" is the level check alone, and "crosses a
// boundary" is the boundary check alone.
func TestAC24RowsWithTheStoryReasons(t *testing.T) {
	tree := ac24Tree(t)
	tests := []struct {
		name, person, shiftUnit string
		allowed                 bool
		failures                []eligibility.Failure
	}{
		{"AC-24/Ann books Ward 5A: allowed", "Ann", "ward-5a", true, nil},
		{"AC-24/Cat books Ward 5A: allowed", "Cat", "ward-5a", true, nil},
		{"AC-24/Dee books Ward 5A: allowed", "Dee", "ward-5a", true, nil},
		{"AC-24/Dee books the team two levels below Surgery: allowed", "Dee", "step-down", true, nil},
		{"AC-24/Ann books Step-down Team: allowed", "Ann", "step-down", true, nil},
		{"AC-24/Ann books Surgery Department: above her level", "Ann", "surgery", false,
			[]eligibility.Failure{level("ward-5a", "2", "1")}},
		{"AC-24/Cat books Ward 3A: crosses a boundary", "Cat", "ward-3a", false,
			[]eligibility.Failure{boundary("ward-5b", "surgery", "ward-3a")}},
		{"AC-24/Dee books Ward 3A: crosses a boundary", "Dee", "ward-3a", false,
			[]eligibility.Failure{boundary("surgery", "surgery", "ward-3a")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, rn(ac24Homes[tt.person]), nursingShift(tt.shiftUnit))
			wantResult(t, got, err, tt.allowed, tt.failures...)
		})
	}
}

// AC-22 check 2 compares depth from the root, not ancestry: a shallower unit
// fails even when it is not above the person's unit, and a deeper or equal
// unit passes even when it is in another branch.
func TestAC22Check2ComparesDepthFromTheRoot(t *testing.T) {
	tree := ac24Tree(t)
	tests := []struct {
		name, member, shiftUnit string
		allowed                 bool
		failures                []eligibility.Failure
	}{
		{"AC-22/same depth in another branch passes", "ward-5b", "ward-5a", true, nil},
		{"AC-22/deeper in another branch passes", "ward-5a", "step-down", true, nil},
		{"AC-22/the person's own unit passes", "step-down", "step-down", true, nil},
		{"AC-22/one level shallower and not an ancestor fails", "step-down", "ward-5a", false,
			[]eligibility.Failure{level("step-down", "3", "2")}},
		{"AC-22/two levels shallower reports both depths", "step-down", "surgery", false,
			[]eligibility.Failure{level("step-down", "3", "1")}},
		{"AC-22/a person at the root reaches a unit two levels down", "hospital", "ward-3a", true, nil},
		{"AC-22/a person at the root reaches the root", "hospital", "hospital", true, nil},
		{"AC-22/the root is above a department member", "surgery", "hospital", false,
			[]eligibility.Failure{boundary("surgery", "surgery", "hospital"), level("surgery", "1", "0")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, rn(tt.member), nursingShift(tt.shiftUnit))
			wantResult(t, got, err, tt.allowed, tt.failures...)
		})
	}
}

// AC-22 check 1 uses the person's nearest boundary at or above their unit.
// Here Ward 5B is a boundary inside the Surgery boundary.
func TestAC22Check1UsesTheNearestBoundary(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital", Boundary: true},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery Department", Boundary: true},
		{ID: "ward-5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "team-5a", ParentID: "ward-5a", Name: "Team 5A"},
		{ID: "ward-5b", ParentID: "surgery", Name: "Ward 5B", Boundary: true},
		{ID: "step-down", ParentID: "ward-5b", Name: "Step-down Team"},
	})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	tests := []struct {
		name, member, shiftUnit string
		allowed                 bool
		failures                []eligibility.Failure
	}{
		{"AC-22/a member of an inner boundary stays inside it", "ward-5b", "ward-5a", false,
			[]eligibility.Failure{boundary("ward-5b", "ward-5b", "ward-5a")}},
		{"AC-22/a member below an inner boundary uses it", "step-down", "team-5a", false,
			[]eligibility.Failure{boundary("step-down", "ward-5b", "team-5a")}},
		{"AC-22/the boundary unit itself is inside", "step-down", "step-down", true, nil},
		{"AC-22/a member of the outer boundary reaches a ward", "ward-5a", "team-5a", true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, rn(tt.member), nursingShift(tt.shiftUnit))
			wantResult(t, got, err, tt.allowed, tt.failures...)
		})
	}
}

// AC-22: when several checks fail, every one is reported with its limit and
// actual value.
func TestAC22EveryFailingCheckIsReported(t *testing.T) {
	tree := ac24Tree(t)
	t.Run("AC-22/rank, boundary and level together", func(t *testing.T) {
		p := eligibility.Person{TrackID: nursing, RankLevel: 1, UnitIDs: []string{"step-down"}}
		got, err := eligibility.Evaluate(tree, p, nursingShift("medicine"))
		wantResult(t, got, err, false,
			eligibility.Failure{Check: eligibility.CheckRank, Limit: "2", Actual: "1"},
			boundary("step-down", "surgery", "medicine"),
			level("step-down", "3", "1"),
		)
	})
	t.Run("AC-22/track and boundary together", func(t *testing.T) {
		p := eligibility.Person{TrackID: medicine, RankLevel: rnLevel, UnitIDs: []string{"ward-5b"}}
		got, err := eligibility.Evaluate(tree, p, nursingShift("ward-3a"))
		wantResult(t, got, err, false,
			eligibility.Failure{Check: eligibility.CheckTrack, Limit: nursing, Actual: medicine},
			boundary("ward-5b", "surgery", "ward-3a"),
		)
	})
}

// AC-03: ranks compare only within one track, so another track's rank is
// never compared with the shift's minimum, whether it is lower, equal or
// higher.
func TestAC03RanksCompareOnlyWithinOneTrack(t *testing.T) {
	tree := ac24Tree(t)
	trackOnly := eligibility.Failure{Check: eligibility.CheckTrack, Limit: nursing, Actual: medicine}
	for _, tt := range []struct {
		name      string
		rankLevel int
	}{
		{"AC-03/another track with a lower rank level", rnLevel - 1},
		{"AC-03/another track with the same rank level", rnLevel},
		{"AC-03/another track with a higher rank level", rnLevel + 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := eligibility.Person{TrackID: medicine, RankLevel: tt.rankLevel, UnitIDs: []string{"ward-5a"}}
			got, err := eligibility.Evaluate(tree, p, nursingShift("ward-5a"))
			wantResult(t, got, err, false, trackOnly)
		})
	}
}

// AC-23: a membership allows only when it passes checks 1 and 2 by itself. A
// boundary pass from one membership and a level pass from another do not add
// up to an allowed result.
func TestAC23EachMembershipOnItsOwn(t *testing.T) {
	tree := ac24Tree(t)
	tests := []struct {
		name      string
		members   []string
		shiftUnit string
		allowed   bool
		failures  []eligibility.Failure
	}{
		{"AC-23/inside one boundary but too deep, right depth in another boundary",
			[]string{"ward-5a", "medicine"}, "surgery", false,
			[]eligibility.Failure{level("ward-5a", "2", "1"), boundary("medicine", "medicine", "surgery")}},
		{"AC-23/the same split with home and secondary swapped",
			[]string{"surgery", "ward-3a"}, "medicine", false,
			[]eligibility.Failure{boundary("surgery", "surgery", "medicine"), level("ward-3a", "2", "1")}},
		{"AC-23/a secondary membership reaches a level the home one cannot",
			[]string{"ward-5a", "surgery"}, "surgery", true, nil},
		{"AC-23/the third membership reaches and the others' failures are dropped",
			[]string{"ward-3a", "step-down", "surgery"}, "surgery", true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, rn(tt.members...), nursingShift(tt.shiftUnit))
			wantResult(t, got, err, tt.allowed, tt.failures...)
		})
	}
}
