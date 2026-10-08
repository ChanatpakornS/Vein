package eligibility_test

import (
	"cmp"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-23 through PostgreSQL for a person with more than one secondary
// membership. Gil's home is Ward 5B; she is also a member of Surgery
// Department and of Ward 3A. Each secondary alone allows a shift that no other
// membership allows, so both stored secondaries must be loaded and evaluated,
// whatever order their random IDs put them in. Medicine Department is reached
// by no membership on its own, although Ward 3A passes its boundary check and
// Surgery Department passes its level check.
func TestAC23EverySecondaryMembershipAgainstPostgres(t *testing.T) {
	pool := testdb.New(t)
	s := storeAC24Org(t, pool)
	gil := s.addRN(t, pool, "Gil", "ward-5b", "surgery", "ward-3a")

	// The story does not order the failures, and Gil's secondaries come back
	// in the order of their random IDs, so both lists are sorted before they
	// are compared.
	sorted := func(fs []eligibility.Failure) []eligibility.Failure {
		fs = slices.Clone(fs)
		slices.SortFunc(fs, func(a, b eligibility.Failure) int {
			return cmp.Or(cmp.Compare(a.UnitID, b.UnitID), cmp.Compare(a.Check, b.Check),
				cmp.Compare(a.Limit, b.Limit), cmp.Compare(a.Actual, b.Actual))
		})
		return fs
	}

	tests := []struct {
		name      string
		shiftUnit string // an AC-24 unit key
		allowed   bool
		failures  []eligibility.Failure // in any order
	}{
		// Ward 5B is too deep; Ward 3A is across the boundary and too deep.
		{"AC-23/the Surgery Department secondary alone reaches Surgery Department", "surgery", true, nil},
		// Ward 5B and Surgery Department are both inside the Surgery boundary.
		{"AC-23/the Ward 3A secondary alone reaches Ward 3A", "ward-3a", true, nil},
		{"AC-23/no membership reaches Medicine Department on its own", "medicine", false, []eligibility.Failure{
			s.boundaryFailure(t, "ward-5b", "surgery", "medicine"),
			s.levelFailure(t, "ward-5b", 2, 1),
			s.boundaryFailure(t, "surgery", "surgery", "medicine"),
			s.levelFailure(t, "ward-3a", 2, 1),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Each case reads the tree and Gil back from the database.
			tree, p := s.load(t, pool, gil)
			got, err := eligibility.Evaluate(tree,
				eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: p.UnitIDs()},
				s.rnShift(t, tree, tt.shiftUnit))
			got.Failures = sorted(got.Failures)
			wantResult(t, got, err, tt.allowed, sorted(tt.failures)...)
		})
	}
}
