package eligibility_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// storedOrg is the AC-24 organisation, stored through the real stores.
type storedOrg struct {
	id      string
	unitIDs map[string]string // AC-24 unit key, or "hospital" for the root → stored unit ID
	nursing track.Track
}

// storeAC24Org stores the AC-24 tree (ac24Units) and a Nursing track in a new
// organisation, and fails the test unless the track's ladder is PN, RN at
// rnLevel, Senior RN, so s.nursing.Ranks[1] is the RN rank.
func storeAC24Org(t *testing.T, pool *db.AppPool) storedOrg {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatalf("create the AC-24 organisation: %v", err)
	}
	s := storedOrg{id: o.ID, unitIDs: map[string]string{"hospital": o.RootUnitID}}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, u := range ac24Units {
			created, err := org.AddUnit(ctx, tx, s.unitIDs[u.parent], u.name)
			if err != nil {
				return fmt.Errorf("add AC-24 unit %s under %s: %w", u.key, u.parent, err)
			}
			if err := org.SetBoundary(ctx, tx, created.ID, u.boundary); err != nil {
				return fmt.Errorf("set the boundary mark of AC-24 unit %s to %t: %w", u.key, u.boundary, err)
			}
			s.unitIDs[u.key] = created.ID
		}
		var err error
		if s.nursing, err = track.Create(ctx, tx, "Nursing", []string{"PN", "RN", "Senior RN"}); err != nil {
			return fmt.Errorf("create the Nursing track: %w", err)
		}
		return nil
	})

	rankNames := make([]string, 0, len(s.nursing.Ranks))
	for _, r := range s.nursing.Ranks {
		rankNames = append(rankNames, r.Name)
	}
	if !slices.Equal(rankNames, []string{"PN", "RN", "Senior RN"}) || s.nursing.Ranks[1].Level != rnLevel {
		t.Fatalf("stored Nursing ranks = %+v, want PN, RN at level %d, Senior RN", s.nursing.Ranks, rnLevel)
	}
	return s
}

// unit returns the stored ID of the AC-24 unit key.
func (s storedOrg) unit(t *testing.T, key string) string {
	t.Helper()
	id, ok := s.unitIDs[key]
	if !ok {
		t.Fatalf("no AC-24 unit %q", key)
	}
	return id
}

// addRN stores an RN with a home unit and any secondary units, given as AC-24
// unit keys, reads them back in the same transaction, and returns the person
// as people.Get must return them.
func (s storedOrg) addRN(t *testing.T, pool *db.AppPool, name, home string, secondary ...string) people.Person {
	t.Helper()
	ctx := context.Background()
	want := people.Person{
		StaffID:    name,
		Name:       name,
		TrackID:    s.nursing.ID,
		RankID:     s.nursing.Ranks[1].ID,
		RankLevel:  rnLevel,
		Active:     true,
		HomeUnitID: s.unit(t, home),
	}
	for _, key := range secondary {
		want.SecondaryUnitIDs = append(want.SecondaryUnitIDs, s.unit(t, key))
	}
	slices.Sort(want.SecondaryUnitIDs) // people.Get orders them by ID
	var got people.Person
	testdb.InOrg(t, pool, s.id, func(tx pgx.Tx) error {
		p, err := people.Create(ctx, tx, people.NewPerson{
			StaffID:    name,
			Name:       name,
			TrackID:    s.nursing.ID,
			RankID:     s.nursing.Ranks[1].ID,
			HomeUnitID: want.HomeUnitID,
		})
		if err != nil {
			return fmt.Errorf("store RN %s with home unit %s: %w", name, home, err)
		}
		for _, key := range secondary { // each key was checked by s.unit above
			if err := people.AddSecondary(ctx, tx, p.ID, s.unitIDs[key]); err != nil {
				return fmt.Errorf("add %s's secondary membership in %s: %w", name, key, err)
			}
		}
		if got, err = people.Get(ctx, tx, p.ID); err != nil {
			return fmt.Errorf("read RN %s back: %w", name, err)
		}
		return nil
	})
	want.ID = got.ID
	if got.ID == "" || !reflect.DeepEqual(got, want) {
		t.Fatalf("stored %s = %+v, want %+v", name, got, want)
	}
	return want
}

// load reads the tree and person stored back from the database in one
// transaction, and fails the test unless they are the ones stored: every
// AC-24 unit under its stored parent with its name and boundary mark, and the
// person with their track, rank, home unit and secondary units.
func (s storedOrg) load(t *testing.T, pool *db.AppPool, stored people.Person) (*org.Tree, people.Person) {
	t.Helper()
	ctx := context.Background()
	var tree *org.Tree
	var p people.Person
	testdb.InOrg(t, pool, s.id, func(tx pgx.Tx) error {
		var err error
		if tree, err = org.LoadTree(ctx, tx); err != nil {
			return fmt.Errorf("load the AC-24 tree: %w", err)
		}
		if p, err = people.Get(ctx, tx, stored.ID); err != nil {
			return fmt.Errorf("load %s: %w", stored.Name, err)
		}
		return nil
	})

	wantRoot := org.Unit{ID: s.unit(t, "hospital"), Name: "Hospital", Boundary: true}
	if got := tree.Root(); got != wantRoot {
		t.Fatalf("loaded root = %+v, want %+v", got, wantRoot)
	}
	for _, u := range ac24Units {
		want := org.Unit{ID: s.unit(t, u.key), ParentID: s.unit(t, u.parent), Name: u.name, Boundary: u.boundary}
		if got, ok := tree.Unit(want.ID); !ok || got != want {
			t.Fatalf("loaded %s = %+v (found %v), want %+v", u.key, got, ok, want)
		}
	}

	if !reflect.DeepEqual(p, stored) {
		t.Fatalf("loaded person = %+v, want %+v", p, stored)
	}
	wantUnits := append([]string{stored.HomeUnitID}, stored.SecondaryUnitIDs...)
	if got := p.UnitIDs(); !slices.Equal(got, wantUnits) {
		t.Fatalf("loaded person's UnitIDs = %v, want home then secondary units %v", got, wantUnits)
	}
	return tree, p
}

// rnShift is an RN-minimum Nursing shift in the AC-24 unit key, which must be
// a unit of the loaded tree.
func (s storedOrg) rnShift(t *testing.T, tree *org.Tree, key string) eligibility.Shift {
	t.Helper()
	id := s.unit(t, key)
	if _, ok := tree.Unit(id); !ok {
		t.Fatalf("shift unit %s (%s) is not in the loaded tree", key, id)
	}
	return eligibility.Shift{UnitID: id, TrackID: s.nursing.ID, MinRankLevel: rnLevel}
}

// levelFailure is the level check failing for the membership in unit member:
// the shift's unit is at depth actual, above the member's depth limit. In the
// AC-24 tree the hospital is at depth 0, the departments at 1, the wards at 2
// and the Step-down Team at 3.
func (s storedOrg) levelFailure(t *testing.T, member string, limit, actual int) eligibility.Failure {
	t.Helper()
	return eligibility.Failure{
		Check:  eligibility.CheckLevel,
		UnitID: s.unit(t, member),
		Limit:  strconv.Itoa(limit),
		Actual: strconv.Itoa(actual),
	}
}

// boundaryFailure is the boundary check failing for the membership in unit
// member: the shift's unit is outside limit, the member's nearest boundary.
func (s storedOrg) boundaryFailure(t *testing.T, member, limit, shift string) eligibility.Failure {
	t.Helper()
	return eligibility.Failure{
		Check:  eligibility.CheckBoundary,
		UnitID: s.unit(t, member),
		Limit:  s.unit(t, limit),
		Actual: s.unit(t, shift),
	}
}

// assertResult fails the test unless got is allowed with no failures, when
// refusal is empty, or refused with exactly the failures in refusal, in order.
func assertResult(t *testing.T, got eligibility.Result, refusal []eligibility.Failure) {
	t.Helper()
	if len(refusal) == 0 {
		if !got.Allowed || len(got.Failures) != 0 {
			t.Errorf("Result = %+v, want allowed with no failures", got)
		}
		return
	}
	if got.Allowed || !reflect.DeepEqual(got.Failures, refusal) {
		t.Errorf("Result = %+v, want refused with failures %+v", got, refusal)
	}
}

// TestAC24AgainstPostgres checks every AC-24 reference scenario against the
// stored organisation, loaded back from PostgreSQL for each scenario.
func TestAC24AgainstPostgres(t *testing.T) {
	if len(ac24Cases) != 8 {
		t.Fatalf("ac24Cases has %d scenarios, want the story's 8", len(ac24Cases))
	}
	pool := testdb.New(t)
	s := storeAC24Org(t, pool)
	stored := make(map[string]people.Person, len(ac24Homes))
	for name, home := range ac24Homes {
		stored[name] = s.addRN(t, pool, name, home)
	}

	// The failures behind each refusal, with the story's reasons: "above her
	// level" is the level check alone, "crosses a boundary" the boundary check
	// alone.
	type scenario struct{ person, shiftUnit string }
	refusals := map[scenario][]eligibility.Failure{
		{"Ann", "surgery"}: {s.levelFailure(t, "ward-5a", 2, 1)},
		{"Cat", "ward-3a"}: {s.boundaryFailure(t, "ward-5b", "surgery", "ward-3a")},
		{"Dee", "ward-3a"}: {s.boundaryFailure(t, "surgery", "surgery", "ward-3a")},
	}

	for _, tc := range ac24Cases {
		t.Run("AC-24/"+tc.person+" books "+tc.shiftUnit, func(t *testing.T) {
			var refusal []eligibility.Failure
			if !tc.allowed {
				refusal = refusals[scenario{tc.person, tc.shiftUnit}]
				if len(refusal) == 0 {
					t.Fatalf("no failures given for the refused case %s books %s", tc.person, tc.shiftUnit)
				}
			}
			person, ok := stored[tc.person]
			if !ok {
				t.Fatalf("%s was not stored", tc.person)
			}
			tree, p := s.load(t, pool, person)
			got, err := eligibility.Evaluate(tree,
				eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: p.UnitIDs()},
				s.rnShift(t, tree, tc.shiftUnit))
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			assertResult(t, got, refusal)
		})
	}
}

// TestAC23SecondaryMembershipAgainstPostgres checks that a stored secondary
// membership is evaluated on its own: it reaches a unit that the person's
// home unit cannot, and it does not lend the home membership its scope.
func TestAC23SecondaryMembershipAgainstPostgres(t *testing.T) {
	pool := testdb.New(t)
	s := storeAC24Org(t, pool)
	cat := s.addRN(t, pool, "Cat", "ward-5b")
	eve := s.addRN(t, pool, "Eve", "ward-5b", "medicine")

	every := people.Person.UnitIDs
	homeOnly := func(p people.Person) []string { return []string{p.HomeUnitID} }
	secondaryOnly := func(p people.Person) []string { return p.SecondaryUnitIDs }
	homeCrossesToWard3A := s.boundaryFailure(t, "ward-5b", "surgery", "ward-3a")
	tests := []struct {
		name      string
		person    people.Person
		members   func(people.Person) []string // the loaded person's memberships to evaluate
		shiftUnit string
		refusal   []eligibility.Failure // empty when allowed
	}{
		{"home in Ward 5B alone cannot book Ward 3A",
			cat, every, "ward-3a", []eligibility.Failure{homeCrossesToWard3A}},
		{"a secondary membership in Medicine can book Ward 3A",
			eve, every, "ward-3a", nil},
		{"the same person's home membership on its own cannot book Ward 3A",
			eve, homeOnly, "ward-3a", []eligibility.Failure{homeCrossesToWard3A}},
		{"the same person's secondary membership on its own can book Ward 3A",
			eve, secondaryOnly, "ward-3a", nil},
		// Ward 5B is inside Surgery's boundary but too deep; Medicine is at
		// the right depth but across the boundary. Neither passes both checks
		// on its own, so having a secondary membership is not enough.
		{"neither membership reaches Surgery Department on its own",
			eve, every, "surgery", []eligibility.Failure{
				s.levelFailure(t, "ward-5b", 2, 1),
				s.boundaryFailure(t, "medicine", "medicine", "surgery"),
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, p := s.load(t, pool, tt.person)
			got, err := eligibility.Evaluate(tree,
				eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: tt.members(p)},
				s.rnShift(t, tree, tt.shiftUnit))
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			assertResult(t, got, tt.refusal)
		})
	}
}
