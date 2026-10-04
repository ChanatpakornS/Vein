package eligibility_test

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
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
	ctx := context.Background()
	s := storeAC24Org(t, pool)
	home, surgery, ward3A, medicine := s.unit(t, "ward-5b"), s.unit(t, "surgery"), s.unit(t, "ward-3a"), s.unit(t, "medicine")

	var gilID string
	testdb.InOrg(t, pool, s.id, func(tx pgx.Tx) error {
		p, err := people.Create(ctx, tx, people.NewPerson{
			StaffID: "Gil", Name: "Gil", TrackID: s.nursing.ID, RankID: s.nursing.Ranks[1].ID, HomeUnitID: home,
		})
		if err != nil {
			return err
		}
		gilID = p.ID
		for _, unitID := range []string{surgery, ward3A} {
			if err := people.AddSecondary(ctx, tx, p.ID, unitID); err != nil {
				return err
			}
		}
		return nil
	})

	// evaluate reads the tree and Gil back from the database in a new
	// transaction and checks an RN-minimum Nursing shift in shiftUnit.
	evaluate := func(t *testing.T, shiftUnit string) eligibility.Result {
		t.Helper()
		var tree *org.Tree
		var gil people.Person
		testdb.InOrg(t, pool, s.id, func(tx pgx.Tx) error {
			var err error
			if tree, err = org.LoadTree(ctx, tx); err != nil {
				return err
			}
			gil, err = people.Get(ctx, tx, gilID)
			return err
		})
		got, err := eligibility.Evaluate(tree,
			eligibility.Person{TrackID: gil.TrackID, RankLevel: gil.RankLevel, UnitIDs: gil.UnitIDs()},
			eligibility.Shift{UnitID: shiftUnit, TrackID: s.nursing.ID, MinRankLevel: rnLevel})
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		return got
	}

	// The story does not order the failures, so they are compared as a set.
	sorted := func(fs []eligibility.Failure) []eligibility.Failure {
		fs = slices.Clone(fs)
		slices.SortFunc(fs, func(a, b eligibility.Failure) int {
			return cmp.Or(cmp.Compare(a.UnitID, b.UnitID), cmp.Compare(a.Check, b.Check))
		})
		return fs
	}

	tests := []struct {
		name      string
		shiftUnit string
		failures  []eligibility.Failure // empty when allowed
	}{
		// Ward 5B is too deep; Ward 3A is across the boundary and too deep.
		{"AC-23/the Surgery Department secondary alone reaches Surgery Department", surgery, nil},
		// Ward 5B and Surgery Department are both inside the Surgery boundary.
		{"AC-23/the Ward 3A secondary alone reaches Ward 3A", ward3A, nil},
		{"AC-23/no membership reaches Medicine Department on its own", medicine, []eligibility.Failure{
			boundary(home, surgery, medicine),
			level(home, "2", "1"),
			boundary(surgery, surgery, medicine),
			level(ward3A, "2", "1"),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evaluate(t, tt.shiftUnit)
			if len(tt.failures) == 0 {
				if !got.Allowed || len(got.Failures) != 0 {
					t.Errorf("Result = %+v, want allowed with no failures", got)
				}
				return
			}
			if got.Allowed {
				t.Errorf("Allowed = true, want refused: each membership fails a check on its own")
			}
			if !reflect.DeepEqual(sorted(got.Failures), sorted(tt.failures)) {
				t.Errorf("Failures = %+v, want, in any order, %+v", got.Failures, tt.failures)
			}
		})
	}
}
