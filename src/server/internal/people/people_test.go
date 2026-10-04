package people_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is an organisation with two wards and two tracks.
type fixture struct {
	org               org.Org
	ward5A, ward5B    org.Unit
	nursing, medTrack track.Track
}

func newFixture(t *testing.T, pool *pgxpool.Pool) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if f.ward5A, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		if f.ward5B, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5B"); err != nil {
			return err
		}
		if f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"PN", "RN"}); err != nil {
			return err
		}
		f.medTrack, err = track.Create(ctx, tx, "Medicine", []string{"Intern", "Resident"})
		return err
	})
	return f
}

// rn is a registered nurse, the second rank of Nursing, with a home unit.
func (f fixture) rn(staffID, homeUnitID string) people.NewPerson {
	return people.NewPerson{
		StaffID:    staffID,
		Name:       "Nurse " + staffID,
		TrackID:    f.nursing.ID,
		RankID:     f.nursing.Ranks[1].ID,
		HomeUnitID: homeUnitID,
	}
}

func TestAC05CreateAndGet(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()

	in := f.rn("N001", f.ward5A.ID)
	in.StaffID, in.Name = " N001 ", " Nurse Ann "

	var created people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if created, err = people.Create(ctx, tx, in); err != nil {
			return err
		}
		return people.AddSecondary(ctx, tx, created.ID, f.ward5B.ID)
	})

	// Eligibility compares rank levels, and its lowest rank is at
	// eligibility.LowestRankLevel, so RN, the second rank, is one above it.
	want := people.Person{
		ID:               created.ID,
		StaffID:          "N001",
		Name:             "Nurse Ann",
		TrackID:          f.nursing.ID,
		RankID:           f.nursing.Ranks[1].ID,
		RankLevel:        eligibility.LowestRankLevel + 1,
		Active:           true,
		HomeUnitID:       f.ward5A.ID,
		SecondaryUnitIDs: []string{f.ward5B.ID},
	}
	t.Run("AC-05/Create returns the person with their home unit", func(t *testing.T) {
		wantCreated := want
		wantCreated.SecondaryUnitIDs = nil
		if created.ID == "" || !reflect.DeepEqual(created, wantCreated) {
			t.Errorf("Create =\n%+v\nwant\n%+v", created, wantCreated)
		}
	})
	t.Run("AC-05/Get reads back the committed person with the home unit first", func(t *testing.T) {
		got := get(t, pool, f.org.ID, created.ID)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Get =\n%+v\nwant\n%+v", got, want)
		}
		if ids := got.UnitIDs(); !slices.Equal(ids, []string{f.ward5A.ID, f.ward5B.ID}) {
			t.Errorf("UnitIDs = %v, want home first: %v", ids, []string{f.ward5A.ID, f.ward5B.ID})
		}
	})
}

func TestCreateErrors(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	other := newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		return err
	})

	wrongRank := f.rn("N002", f.ward5A.ID)
	wrongRank.RankID = f.medTrack.Ranks[0].ID
	otherTrack := f.rn("N003", f.ward5A.ID)
	otherTrack.TrackID, otherTrack.RankID = other.nursing.ID, other.nursing.Ranks[0].ID
	noName := f.rn("N004", f.ward5A.ID)
	noName.Name = " "

	tests := []struct {
		name string
		in   people.NewPerson
		want error
	}{
		{"missing name", noName, people.ErrMissingField},
		{"duplicate staff ID", f.rn("N001", f.ward5B.ID), people.ErrDuplicateStaffID},
		{"AC-03/rank from another track", wrongRank, people.ErrRankNotInTrack},
		{"AC-58/track from another organisation", otherTrack, db.ErrNotFound},
		{"AC-58/home unit from another organisation", f.rn("N005", other.ward5A.ID), db.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := createThenCommit(t, pool, f.org.ID, tt.in)
			if !errors.Is(err, tt.want) {
				t.Errorf("Create error = %v, want %v", err, tt.want)
			}
			noDatabaseError(t, err)
		})
	}
	// Each refusal's transaction was committed, so anything a refused Create
	// left in it would be stored.
	if got := staffIDsOf(t, pool, f.org.ID); !slices.Equal(got, []string{"N001"}) {
		t.Errorf("stored staff IDs after the refusals = %v, want only N001", got)
	}
}

func TestAC05AddSecondaryRejectsAnExistingMembership(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	var p people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if p, err = people.Create(ctx, tx, f.rn("N001", f.ward5A.ID)); err != nil {
			return err
		}
		return people.AddSecondary(ctx, tx, p.ID, f.ward5B.ID)
	})

	for unit, id := range map[string]string{"AC-05/the home unit": f.ward5A.ID, "AC-05/a secondary unit": f.ward5B.ID} {
		t.Run(unit, func(t *testing.T) {
			tx := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
			err := people.AddSecondary(ctx, tx, p.ID, id)
			if !errors.Is(err, people.ErrAlreadyMember) {
				t.Errorf("AddSecondary: error = %v, want ErrAlreadyMember", err)
			}
			noDatabaseError(t, err)
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit after the refusal: %v", err)
			}
		})
	}
	got := get(t, pool, f.org.ID, p.ID)
	if got.HomeUnitID != f.ward5A.ID || !slices.Equal(got.SecondaryUnitIDs, []string{f.ward5B.ID}) {
		t.Errorf("memberships after the refusals: home %s, secondary %v; want home %s, secondary [%s]",
			got.HomeUnitID, got.SecondaryUnitIDs, f.ward5A.ID, f.ward5B.ID)
	}
}

func TestAC58AnotherOrganisationsPersonIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	a, b := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var nurse people.Person
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		var err error
		nurse, err = people.Create(ctx, tx, b.rn("N001", b.ward5A.ID))
		return err
	})

	err := db.InOrg(ctx, pool, a.org.ID, func(tx pgx.Tx) error {
		_, err := people.Get(ctx, tx, nurse.ID)
		return err
	})
	if !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Get of org B's person from org A: error = %v, want ErrNotFound", err)
	}
	unused := testdb.NewID(t, pool)
	errUnused := db.InOrg(ctx, pool, a.org.ID, func(tx pgx.Tx) error {
		_, err := people.Get(ctx, tx, unused)
		return err
	})
	if describeError(err, nurse.ID) != describeError(errUnused, unused) {
		t.Errorf("the errors differ beyond the ID\nanother organisation's person: %v\nunused ID:                     %v", err, errUnused)
	}
}

// get reads person id of organisation orgID in a transaction of its own.
func get(t *testing.T, pool *pgxpool.Pool, orgID, id string) people.Person {
	t.Helper()
	var p people.Person
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Get(context.Background(), tx, id)
		return err
	})
	return p
}

// createThenCommit runs Create in a transaction of organisation orgID and
// commits it whatever Create returned, as a caller that ignores the error
// would, so that anything a refused Create left in the transaction is stored
// for the test to find. No refusal may leave the transaction unusable, so the
// test fails if the commit does. It returns Create's error.
func createThenCommit(t *testing.T, pool *pgxpool.Pool, orgID string, in people.NewPerson) error {
	t.Helper()
	ctx := context.Background()
	tx := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
	_, err := people.Create(ctx, tx, in)
	if commitErr := tx.Commit(ctx); commitErr != nil {
		t.Errorf("commit after Create, which returned %v: %v", err, commitErr)
	}
	return err
}

// staffIDsOf returns the staff IDs of organisation orgID's committed people,
// in order.
func staffIDsOf(t *testing.T, pool *pgxpool.Pool, orgID string) []string {
	t.Helper()
	var ids []string
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), "SELECT staff_id FROM persons ORDER BY staff_id")
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return ids
}

// describeError renders everything err tells its caller, with id replaced by
// a placeholder, so two errors can be compared apart from the ID they name.
func describeError(err error, id string) string {
	if err == nil {
		return "<nil>"
	}
	s := err.Error()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		s = fmt.Sprintf("%s | code=%s severity=%s message=%q detail=%q hint=%q schema=%q table=%q column=%q constraint=%q where=%q",
			s, pgErr.Code, pgErr.Severity, pgErr.Message, pgErr.Detail, pgErr.Hint,
			pgErr.SchemaName, pgErr.TableName, pgErr.ColumnName, pgErr.ConstraintName, pgErr.Where)
	}
	return strings.ReplaceAll(strings.ToLower(s), strings.ToLower(id), "<id>")
}

// noDatabaseError fails the test if err passes a PostgreSQL error on, whose
// detail may repeat a row's values, such as a staff ID.
func noDatabaseError(t *testing.T, err error) {
	t.Helper()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		t.Errorf("error %v passes the database's error on (SQLSTATE %s)", err, pgErr.Code)
	}
}
