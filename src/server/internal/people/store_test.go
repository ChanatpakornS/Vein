package people_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// refusals are every error a store call may refuse with; an error that is
// not a refusal must match none of them.
var refusals = []error{
	people.ErrMissingField, people.ErrEmptyName, people.ErrInvalidName, people.ErrInvalidStaffID,
	people.ErrDuplicateStaffID, people.ErrRankNotInTrack, people.ErrAlreadyMember, db.ErrNotFound, pgx.ErrNoRows,
}

// notARefusal fails the test if err reads as one of the store's refusals.
func notARefusal(t *testing.T, err error) {
	t.Helper()
	for _, r := range refusals {
		if errors.Is(err, r) {
			t.Errorf("error = %v reads as %q", err, r)
		}
	}
}

// AC-03: Create checks the track, the rank and the home unit in that order,
// whatever order PostgreSQL would check its keys in: a track or rank that is
// not the organisation's is not found, a rank of another of its tracks is not
// in the track, and so is a home unit that is not one of its units.
func TestAC03CreateChecksTheTrackRankAndHomeUnitInOrder(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	unused := testdb.NewID(t, pool)

	cases := []struct {
		name  string
		edit  func(in *people.NewPerson)
		want  error
		names string // what the error names
	}{
		{"AC-03/an unknown track, with any rank and unit", func(in *people.NewPerson) {
			in.TrackID, in.RankID, in.HomeUnitID = unused, unused, unused
		}, db.ErrNotFound, "track"},
		{"AC-03/an unknown track with one of the organisation's ranks", func(in *people.NewPerson) {
			in.TrackID = unused
		}, db.ErrNotFound, "track"},
		{"AC-03/an unknown rank, with an unknown unit", func(in *people.NewPerson) {
			in.RankID, in.HomeUnitID = unused, unused
		}, db.ErrNotFound, "rank"},
		{"AC-03/a rank of another track, with an unknown unit", func(in *people.NewPerson) {
			in.RankID, in.HomeUnitID = f.medTrack.Ranks[1].ID, unused
		}, people.ErrRankNotInTrack, "rank"},
		{"AC-05/an unknown home unit", func(in *people.NewPerson) {
			in.HomeUnitID = unused
		}, db.ErrNotFound, "home unit"},
		{"AC-03/a track's ID in place of the rank's", func(in *people.NewPerson) {
			in.RankID = f.nursing.ID
		}, db.ErrNotFound, "rank"},
		{"AC-05/a track's ID in place of the home unit's", func(in *people.NewPerson) {
			in.HomeUnitID = f.nursing.ID
		}, db.ErrNotFound, "home unit"},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := f.rn(fmt.Sprintf("N%03d", i), f.ward5A.ID)
			c.edit(&in)
			err := createThenCommit(t, pool, f.org.ID, in)
			if !errors.Is(err, c.want) {
				t.Errorf("error = %v, want %v", err, c.want)
			}
			if err != nil && !strings.Contains(err.Error(), c.names+" ") {
				t.Errorf("error = %v, want it to name the %s", err, c.names)
			}
			if c.want == people.ErrRankNotInTrack && errors.Is(err, db.ErrNotFound) {
				t.Errorf("error = %v, want the rank not in the track, not not found", err)
			}
			noDatabaseError(t, err)
		})
	}
	if got := staffIDsOf(t, pool, f.org.ID); len(got) != 0 {
		t.Errorf("stored staff IDs after the refusals = %v, want none", got)
	}
}

// AC-05: Create stores the staff ID and name trimmed, and the longest it
// accepts whole; IDs may come in either case; Get returns what Create did.
func TestAC05CreateStoresWhatItReturns(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	longestName := strings.Repeat("\U0001F600", names.MaxLength)
	longestStaffID := strings.Repeat("\U0001F600", people.MaxStaffIDLength)

	ins := []people.NewPerson{
		{StaffID: "\u00a0N001\t", Name: "\u200b Nurse\u00a0Ann \ufeff", TrackID: strings.ToUpper(f.nursing.ID),
			RankID: strings.ToUpper(f.nursing.Ranks[0].ID), HomeUnitID: strings.ToUpper(f.ward5B.ID)},
		{StaffID: " " + longestStaffID + " ", Name: " " + longestName + " ", TrackID: f.medTrack.ID,
			RankID: f.medTrack.Ranks[1].ID, HomeUnitID: f.org.RootUnitID},
	}
	wants := []people.Person{
		{StaffID: "N001", Name: "Nurse\u00a0Ann", TrackID: f.nursing.ID, RankID: f.nursing.Ranks[0].ID,
			RankLevel: eligibility.LowestRankLevel, Active: true, HomeUnitID: f.ward5B.ID},
		{StaffID: longestStaffID, Name: longestName, TrackID: f.medTrack.ID, RankID: f.medTrack.Ranks[1].ID,
			RankLevel: eligibility.LowestRankLevel + 1, Active: true, HomeUnitID: f.org.RootUnitID},
	}
	var created []people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		for _, in := range ins {
			p, err := people.Create(ctx, tx, in)
			if err != nil {
				return err
			}
			created = append(created, p)
		}
		return nil
	})
	for i, want := range wants {
		t.Run(fmt.Sprintf("AC-05/person %d", i), func(t *testing.T) {
			want.ID = created[i].ID
			if created[i].ID == "" || !reflect.DeepEqual(created[i], want) {
				t.Errorf("Create =\n%+v\nwant\n%+v", created[i], want)
			}
			if got := get(t, pool, f.org.ID, strings.ToUpper(created[i].ID)); !reflect.DeepEqual(got, want) {
				t.Errorf("Get, committed =\n%+v\nwant\n%+v", got, want)
			}
		})
	}
}

// AC-05: Get returns the home unit first and the secondary units by ID,
// whatever order they were added in, and UnitIDs puts them in one new slice.
func TestAC05GetReturnsTheHomeUnitThenTheSecondaryUnitsByID(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()

	var p people.Person
	var secondary []string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var units []org.Unit
		for _, name := range []string{"Ward 6", "Ward 7", "Ward 8", "Ward 9"} {
			u, err := org.AddUnit(ctx, tx, f.ward5B.ID, name)
			if err != nil {
				return err
			}
			units = append(units, u)
		}
		var err error
		if p, err = people.Create(ctx, tx, f.rn("N001", units[2].ID)); err != nil {
			return err
		}
		for _, u := range []org.Unit{units[3], f.ward5A, units[0], units[1]} {
			if err := people.AddSecondary(ctx, tx, p.ID, u.ID); err != nil {
				return err
			}
			secondary = append(secondary, u.ID)
		}
		p.HomeUnitID = units[2].ID
		return nil
	})
	slices.Sort(secondary)

	got := get(t, pool, f.org.ID, p.ID)
	if got.HomeUnitID != p.HomeUnitID || !slices.Equal(got.SecondaryUnitIDs, secondary) {
		t.Errorf("Get: home %s, secondary %v; want home %s, secondary by ID %v", got.HomeUnitID, got.SecondaryUnitIDs, p.HomeUnitID, secondary)
	}
	ids := got.UnitIDs()
	if want := append([]string{p.HomeUnitID}, secondary...); !slices.Equal(ids, want) {
		t.Errorf("UnitIDs = %v, want %v", ids, want)
	}
	ids[1] = "changed"
	if got.SecondaryUnitIDs[0] == "changed" {
		t.Error("UnitIDs shares its slice with SecondaryUnitIDs")
	}
}

func TestUnitIDsOfAPersonWithoutAHomeUnit(t *testing.T) {
	if ids := (people.Person{}).UnitIDs(); len(ids) != 0 {
		t.Errorf("zero Person's UnitIDs = %v, want none", ids)
	}
	if ids := (people.Person{SecondaryUnitIDs: []string{"a"}}).UnitIDs(); !slices.Equal(ids, []string{"a"}) {
		t.Errorf("UnitIDs = %v, want only the secondary unit", ids)
	}
}

// Every refusal leaves the caller's transaction usable: nothing of the
// refused call is stored, what the transaction did before is kept, a call
// after it runs, and the transaction commits with exactly those.
func TestRefusalsLeaveTheTransactionUsable(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var committed people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		committed, err = people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		return err
	})
	unused := testdb.NewID(t, pool)

	tx := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
	before, err := people.Create(ctx, tx, f.rn("N002", f.ward5A.ID))
	if err != nil {
		t.Fatalf("Create before the refusals: %v", err)
	}
	wrongRank := f.rn("N003", f.ward5A.ID)
	wrongRank.RankID = f.medTrack.Ranks[0].ID
	calls := []struct {
		name string
		want error
		call func() error
	}{
		// The database refuses these, in Create's write.
		{"a staff ID another committed person has", people.ErrDuplicateStaffID, func() error {
			_, err := people.Create(ctx, tx, f.rn("N001", f.ward5B.ID))
			return err
		}},
		{"a staff ID this transaction gave a person", people.ErrDuplicateStaffID, func() error {
			_, err := people.Create(ctx, tx, f.rn("N002", f.ward5B.ID))
			return err
		}},
		{"AC-05/a unit the person is already a member of", people.ErrAlreadyMember, func() error {
			return people.AddSecondary(ctx, tx, before.ID, f.ward5A.ID)
		}},
		// The store refuses these itself, in a read before the write.
		{"AC-03/a rank of another track", people.ErrRankNotInTrack, func() error {
			_, err := people.Create(ctx, tx, wrongRank)
			return err
		}},
		{"AC-05/an unknown home unit", db.ErrNotFound, func() error {
			_, err := people.Create(ctx, tx, f.rn("N004", unused))
			return err
		}},
		{"AC-05/an unknown secondary unit", db.ErrNotFound, func() error {
			return people.AddSecondary(ctx, tx, before.ID, unused)
		}},
		{"AC-05/an unknown person", db.ErrNotFound, func() error {
			return people.AddSecondary(ctx, tx, unused, f.ward5B.ID)
		}},
		// And these before the database.
		{"an empty name", people.ErrMissingField, func() error {
			in := f.rn("N005", f.ward5A.ID)
			in.Name = " "
			_, err := people.Create(ctx, tx, in)
			return err
		}},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			err := c.call()
			if !errors.Is(err, c.want) {
				t.Errorf("error = %v, want %v", err, c.want)
			}
			noDatabaseError(t, err)
		})
	}
	if err := people.AddSecondary(ctx, tx, before.ID, f.ward5B.ID); err != nil {
		t.Fatalf("AddSecondary after the refusals: %v", err)
	}
	after, err := people.Create(ctx, tx, f.rn("N006", f.ward5B.ID))
	if err != nil {
		t.Fatalf("Create after the refusals: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit after the refusals: %v", err)
	}

	if got := staffIDsOf(t, pool, f.org.ID); !slices.Equal(got, []string{"N001", "N002", "N006"}) {
		t.Errorf("stored staff IDs = %v, want [N001 N002 N006]", got)
	}
	before.SecondaryUnitIDs = []string{f.ward5B.ID}
	for _, want := range []people.Person{committed, before, after} {
		if got := get(t, pool, f.org.ID, want.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("stored person =\n%+v\nwant\n%+v", got, want)
		}
	}
}

// Only a refusal is a refusal: a failure of the query itself is reported as
// itself, never as not found or a duplicate.
//
// Create and AddSecondary fail inside their savepoint, on a live connection:
// another transaction holds, uncommitted, the row the write would conflict
// with, and the call's transaction gives up waiting for it at its
// lock_timeout (SQLSTATE 55P03). The savepoint is rolled back, so the
// transaction still commits, with what it did before the call and nothing of
// the call. Get writes nothing, and fails on a cancelled context.
func TestStoreReportsQueryFailuresAsThemselves(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var p people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		return err
	})

	writes := []struct {
		name string
		// hold makes holder hold, uncommitted, the row call then waits for.
		hold func(holder pgx.Tx) error
		call func(tx pgx.Tx) error
	}{
		{"Create of a staff ID another transaction is adding", func(holder pgx.Tx) error {
			_, err := people.Create(ctx, holder, f.rn("N002", f.ward5A.ID))
			return err
		}, func(tx pgx.Tx) error {
			_, err := people.Create(ctx, tx, f.rn("N002", f.ward5B.ID))
			return err
		}},
		{"AddSecondary of a membership another transaction is adding", func(holder pgx.Tx) error {
			return people.AddSecondary(ctx, holder, p.ID, f.ward5B.ID)
		}, func(tx pgx.Tx) error {
			return people.AddSecondary(ctx, tx, p.ID, f.ward5B.ID)
		}},
	}
	for i, w := range writes {
		t.Run(w.name, func(t *testing.T) {
			holder := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
			if err := w.hold(holder); err != nil {
				t.Fatalf("the holder: %v", err)
			}
			tx := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
			if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '200ms'"); err != nil {
				t.Fatal(err)
			}
			kept := fmt.Sprintf("K%03d", i) // what tx does before the call
			if _, err := people.Create(ctx, tx, f.rn(kept, f.ward5A.ID)); err != nil {
				t.Fatalf("Create before the call: %v", err)
			}

			err := w.call(tx)
			if !sqlState(err, "55P03") {
				t.Errorf("error = %v, want the lock timeout (SQLSTATE 55P03)", err)
			}
			notARefusal(t, err)
			if tx.Conn().IsClosed() {
				t.Fatal("the connection is closed, want the call to fail on a live one")
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit after the failed call: %v", err)
			}
			if err := holder.Rollback(ctx); err != nil {
				t.Fatalf("roll back the holder: %v", err)
			}

			if got := staffIDsOf(t, pool, f.org.ID); !slices.Contains(got, kept) || slices.Contains(got, "N002") {
				t.Errorf("stored staff IDs = %v, want %s, which the transaction added before the call, and no N002", got, kept)
			}
			if got := get(t, pool, f.org.ID, p.ID); len(got.SecondaryUnitIDs) != 0 {
				t.Errorf("N001's secondary units = %v, want none", got.SecondaryUnitIDs)
			}
		})
	}

	t.Run("Get with a cancelled context", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := people.Get(cancelled, tx, p.ID)
			return err
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want context.Canceled", err)
		}
		notARefusal(t, err)
	})
}

// AC-05: a Create or AddSecondary whose context ends while its write waits
// for another transaction fails with the context's error, which the caller
// can branch on, and never reads as a refusal or not found. pgx closes the
// connection, so the savepoint cannot be rolled back and the transaction is
// over; nothing of it is stored.
func TestAC05ACallWhoseContextEndsWhileItWaitsReportsTheContext(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	var p people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		return err
	})

	calls := []struct {
		name string
		// hold makes holder hold, uncommitted, what call then waits on.
		hold func(holder pgx.Tx) error
		call func(ctx context.Context, tx pgx.Tx) error
	}{
		{"AC-05/Create of a staff ID another transaction is adding", func(holder pgx.Tx) error {
			_, err := people.Create(ctx, holder, f.rn("N002", f.ward5A.ID))
			return err
		}, func(ctx context.Context, tx pgx.Tx) error {
			_, err := people.Create(ctx, tx, f.rn("N002", f.ward5B.ID))
			return err
		}},
		{"AC-05/AddSecondary of a membership another transaction is adding", func(holder pgx.Tx) error {
			return people.AddSecondary(ctx, holder, p.ID, f.ward5B.ID)
		}, func(ctx context.Context, tx pgx.Tx) error {
			return people.AddSecondary(ctx, tx, p.ID, f.ward5B.ID)
		}},
	}
	for _, c := range calls {
		for _, end := range testdb.ContextEnds() {
			t.Run(c.name+", "+end.Name, func(t *testing.T) {
				holder := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
				if err := c.hold(holder); err != nil {
					t.Fatalf("the holder: %v", err)
				}
				tx := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
				err := testdb.EndContextWhileBlocked(t, pool, holder, tx, end, func(ctx context.Context) error {
					return c.call(ctx, tx)
				})
				notARefusal(t, err)
				if err := holder.Rollback(ctx); err != nil {
					t.Fatalf("roll back the holder: %v", err)
				}
				if got := staffIDsOf(t, pool, f.org.ID); !slices.Equal(got, []string{"N001"}) {
					t.Errorf("stored staff IDs = %v, want only N001", got)
				}
				if got := get(t, pool, f.org.ID, p.ID); len(got.SecondaryUnitIDs) != 0 {
					t.Errorf("N001's secondary units = %v, want none", got.SecondaryUnitIDs)
				}
			})
		}
	}
}

// Two transactions creating a person with one staff ID in one organisation:
// the second waits for the first, and once the first commits it is refused
// with ErrDuplicateStaffID, keeps its transaction, and can go on.
func TestAC05CreateOfOneStaffIDInTwoTransactionsStoresOne(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)

	first := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
	if _, err := people.Create(ctx, first, f.rn("N001", f.ward5A.ID)); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	second := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
	pid, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
	done := make(chan error, 1)
	go func() {
		_, err := people.Create(ctx, second, f.rn("N001", f.ward5B.ID))
		done <- err
	}()
	testdb.WaitUntilBlockedBy(t, pool, pid, firstPID, done)
	if err := first.Commit(ctx); err != nil {
		t.Fatalf("commit the first: %v", err)
	}

	var err error
	select {
	case err = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the second Create did not return")
	}
	if !errors.Is(err, people.ErrDuplicateStaffID) {
		t.Errorf("second Create: error = %v, want ErrDuplicateStaffID", err)
	}
	noDatabaseError(t, err)
	if _, err := people.Create(ctx, second, f.rn("N002", f.ward5B.ID)); err != nil {
		t.Fatalf("a Create after the refusal: %v", err)
	}
	if err := second.Commit(ctx); err != nil {
		t.Fatalf("commit the second: %v", err)
	}
	if got := staffIDsOf(t, pool, f.org.ID); !slices.Equal(got, []string{"N001", "N002"}) {
		t.Errorf("stored staff IDs = %v, want [N001 N002]", got)
	}
}

// AC-58: when the savepoint a refused write ran in cannot be rolled back, the
// transaction may be dead, so the store reports the failed rollback, never
// the refusal or not found. Here it is dead: it cannot commit.
func TestAC58AFailedSavepointRollbackIsNotReadAsARefusal(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var p people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		return err
	})
	ghost := testdb.NewID(t, pool) // no organisation has this ID

	cases := []struct {
		name     string
		orgID    string
		call     func(tx pgx.Tx) error
		writeErr error // the write's own error, kept in the message as text
	}{
		{"AC-58/Create of a staff ID in use", f.org.ID, func(tx pgx.Tx) error {
			_, err := people.Create(ctx, tx, f.rn("N001", f.ward5B.ID))
			return err
		}, people.ErrDuplicateStaffID},
		{"AC-58/Create in an organisation that does not exist", ghost, func(tx pgx.Tx) error {
			_, err := people.Create(ctx, tx, f.rn("N002", f.ward5B.ID))
			return err
		}, db.ErrNotFound},
		{"AC-58/AddSecondary of a unit the person is in", f.org.ID, func(tx pgx.Tx) error {
			return people.AddSecondary(ctx, tx, p.ID, f.ward5A.ID)
		}, people.ErrAlreadyMember},
		{"AC-58/AddSecondary in an organisation that does not exist", ghost, func(tx pgx.Tx) error {
			return people.AddSecondary(ctx, tx, p.ID, f.ward5A.ID)
		}, db.ErrNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := &rollbackState{}
			tx := deadRollbackTx{Tx: testdb.BeginInOrg(t, pool, c.orgID, pgx.ReadCommitted), st: st}
			err := c.call(tx)
			if st.fixtureErr != nil {
				t.Fatalf("fixture: %v", st.fixtureErr)
			}
			if st.rollbacks != 1 {
				t.Fatalf("savepoint rollbacks = %d, want 1: the call did not reach its write (error %v)", st.rollbacks, err)
			}
			if !errors.Is(err, errRollback) {
				t.Errorf("error = %v, want the failed rollback", err)
			}
			notARefusal(t, err)
			noDatabaseError(t, err)
			if err != nil && !strings.Contains(err.Error(), c.writeErr.Error()) {
				t.Errorf("error = %q, want the write's error, %q, in its text", err, c.writeErr)
			}
			if err := tx.Commit(ctx); err == nil {
				t.Error("the transaction committed after its savepoint could not be rolled back, want it over")
			}
		})
	}
}

var errRollback = errors.New("test: the savepoint could not be rolled back")

// rollbackState is shared by a deadRollbackTx and the savepoints it begins.
type rollbackState struct {
	rollbacks  int   // savepoint rollbacks attempted
	fixtureErr error // the fixture did not do what it says
}

// deadRollbackTx is a real transaction whose savepoints cannot be rolled
// back: the savepoint closes the transaction's connection, then runs the real
// ROLLBACK TO SAVEPOINT, which fails, as when the connection drops at that
// moment. Everything else is the real transaction.
type deadRollbackTx struct {
	pgx.Tx
	st *rollbackState
}

func (tx deadRollbackTx) Begin(ctx context.Context) (pgx.Tx, error) {
	sp, err := tx.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return deadRollbackSavepoint{Tx: sp, st: tx.st}, nil
}

type deadRollbackSavepoint struct {
	pgx.Tx
	st *rollbackState
}

func (sp deadRollbackSavepoint) Rollback(ctx context.Context) error {
	sp.st.rollbacks++
	if err := sp.Tx.Conn().Close(ctx); err != nil {
		sp.st.fixtureErr = fmt.Errorf("close the connection: %w", err)
	}
	err := sp.Tx.Rollback(ctx)
	if err == nil {
		sp.st.fixtureErr = errors.New("the savepoint rolled back on a closed connection")
		return errRollback
	}
	return fmt.Errorf("%w: %w", errRollback, err)
}
