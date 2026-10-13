package people_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: List returns every person with their memberships; a secondary
// membership can be ended, the home one cannot; a person can be
// deactivated and reactivated.
func TestAC05PeopleAreListedAndManaged(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var ann people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if ann, err = people.Create(ctx, tx, f.rn("N002", f.ward5A.ID)); err != nil {
			return err
		}
		if _, err = people.Create(ctx, tx, f.rn("N001", f.ward5B.ID)); err != nil {
			return err
		}
		return people.AddSecondary(ctx, tx, ann.ID, f.ward5B.ID)
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		list, err := people.List(ctx, tx)
		if err != nil {
			return err
		}
		if len(list) != 2 || list[0].StaffID != "N001" || list[0].SecondaryUnitIDs != nil ||
			list[1].ID != ann.ID || list[1].HomeUnitID != f.ward5A.ID || len(list[1].SecondaryUnitIDs) != 1 || !list[1].Active {
			t.Errorf("List = %+v", list)
		}
		return nil
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if err := people.RemoveSecondary(ctx, tx, ann.ID, f.ward5A.ID); !errors.Is(err, people.ErrHomeMembership) {
			t.Errorf("remove the home unit = %v, want ErrHomeMembership", err)
		}
		if err := people.RemoveSecondary(ctx, tx, ann.ID, f.org.RootUnitID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("remove a unit she is not in = %v, want ErrNotFound", err)
		}
		return people.RemoveSecondary(ctx, tx, ann.ID, f.ward5B.ID)
	})
	if got := get(t, pool, f.org.ID, ann.ID); got.SecondaryUnitIDs != nil {
		t.Errorf("after removing Ward 5B: %+v", got)
	}
	for _, c := range []struct {
		active, changed bool
	}{{false, true}, {false, false}, {true, true}} {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			changed, err := people.SetActive(ctx, tx, ann.ID, c.active)
			if err == nil && changed != c.changed {
				t.Errorf("SetActive(%v) changed = %v, want %v", c.active, changed, c.changed)
			}
			return err
		})
		if got := get(t, pool, f.org.ID, ann.ID); got.Active != c.active {
			t.Errorf("active = %v, want %v", got.Active, c.active)
		}
	}
}

// AC-58: another organisation's person reads as missing.
func TestAC58AnotherOrganisationsPersonCannotBeManaged(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f, other := newFixture(t, pool), newFixture(t, pool)
	var theirs people.Person
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		var err error
		theirs, err = people.Create(ctx, tx, other.rn("N001", other.ward5A.ID))
		if err == nil {
			err = people.AddSecondary(ctx, tx, theirs.ID, other.ward5B.ID)
		}
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := people.SetActive(ctx, tx, theirs.ID, false); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("SetActive = %v, want ErrNotFound", err)
		}
		if err := people.RemoveSecondary(ctx, tx, theirs.ID, other.ward5B.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("RemoveSecondary = %v, want ErrNotFound", err)
		}
		list, err := people.List(ctx, tx)
		if err == nil && len(list) != 0 {
			t.Errorf("List = %+v, want none of the other organisation's", list)
		}
		return err
	})
	if got := get(t, pool, other.org.ID, theirs.ID); !got.Active || len(got.SecondaryUnitIDs) != 1 {
		t.Errorf("the other organisation's person = %+v, want them unchanged", got)
	}
}

// AC-13: a unit's members are the people with a membership of it, home or
// secondary, active or not; another organisation's unit has none.
func TestAC13MembersAreTheUnitsHomeAndSecondaryMembers(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f, other := newFixture(t, pool), newFixture(t, pool)
	var ann, ben people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if ann, err = people.Create(ctx, tx, f.rn("N002", f.ward5A.ID)); err != nil {
			return err
		}
		if ben, err = people.Create(ctx, tx, f.rn("N001", f.ward5B.ID)); err != nil {
			return err
		}
		if _, err = people.Create(ctx, tx, f.rn("N003", f.ward5B.ID)); err != nil {
			return err
		}
		if err := people.AddSecondary(ctx, tx, ben.ID, f.ward5A.ID); err != nil {
			return err
		}
		_, err = people.SetActive(ctx, tx, ben.ID, false)
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		members, err := people.Members(ctx, tx, f.ward5A.ID)
		if err != nil {
			return err
		}
		if len(members) != 2 || members[0].ID != ben.ID || members[0].Active || members[1].ID != ann.ID ||
			members[0].HomeUnitID != f.ward5B.ID || len(members[0].SecondaryUnitIDs) != 1 {
			t.Errorf("Members of Ward 5A = %+v, want Ben (secondary, switched off), then Ann", members)
		}
		if theirs, err := people.Members(ctx, tx, other.ward5A.ID); err != nil || len(theirs) != 0 {
			t.Errorf("Members of another organisation's ward = %+v, %v; want none", theirs, err)
		}
		if _, err := people.Members(ctx, tx, "not-a-uuid"); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Members of a malformed ID = %v, want ErrNotFound", err)
		}
		return nil
	})
}

// AC-51: ByIDs returns only the people named, each once, as Get returns
// them; another organisation's person is not among them, and an ID that is
// not a UUID is not found.
func TestAC51ByIDsReadsOnlyThePeopleNamed(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f, other := newFixture(t, pool), newFixture(t, pool)
	var ann, ben people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if ann, err = people.Create(ctx, tx, f.rn("N002", f.ward5A.ID)); err != nil {
			return err
		}
		if ben, err = people.Create(ctx, tx, f.rn("N001", f.ward5B.ID)); err != nil {
			return err
		}
		_, err = people.Create(ctx, tx, f.rn("N003", f.ward5A.ID))
		return err
	})
	var theirs people.Person
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		var err error
		theirs, err = people.Create(ctx, tx, other.rn("N009", other.ward5A.ID))
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		got, err := people.ByIDs(ctx, tx, []string{ann.ID, ben.ID, ann.ID, theirs.ID})
		if err != nil {
			return err
		}
		if len(got) != 2 || got[0].ID != ben.ID || got[1].ID != ann.ID || got[1].HomeUnitID != f.ward5A.ID {
			t.Errorf("ByIDs = %+v, want Ben then Ann only", got)
		}
		if none, err := people.ByIDs(ctx, tx, nil); err != nil || len(none) != 0 {
			t.Errorf("ByIDs of none = %+v, %v; want none", none, err)
		}
		if _, err := people.ByIDs(ctx, tx, []string{ann.ID, "not-a-uuid"}); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("ByIDs of a malformed ID = %v, want ErrNotFound", err)
		}
		return nil
	})
}
