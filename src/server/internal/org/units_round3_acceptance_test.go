package org_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance tests for VEIN-007 feedback round 3, judged by AC-01, AC-02
// and AC-58. When the savepoint a refused write ran in cannot be rolled back,
// the caller's transaction may be dead, so the edit reports the failed
// rollback, never the refusal: not a duplicate name, not the root's boundary,
// not a unit that is not found. A write that fails for any other reason is
// reported as itself, never as not found, and undoes only itself.

// r3Refusals are every error an edit's caller may branch on as a clean
// refusal or a missing unit.
var r3Refusals = []error{
	org.ErrDuplicateName, org.ErrRootBoundary, org.ErrMoveRoot, org.ErrCycle,
	org.ErrEmptyName, org.ErrInvalidName, org.ErrUnknownUnit, org.ErrInvalidTree,
	db.ErrNotFound, pgx.ErrNoRows,
}

// r3NotARefusal fails the test if err reads as any refusal or as not found.
func r3NotARefusal(t *testing.T, err error) {
	t.Helper()
	for _, refusal := range r3Refusals {
		if errors.Is(err, refusal) {
			t.Errorf("error = %v reads as %q", err, refusal)
		}
	}
}

var errR3Rollback = errors.New("qa: the savepoint could not be rolled back")

// r3State is shared by an r3Tx and the savepoints it begins.
type r3State struct {
	failRollback bool  // the savepoints cannot be rolled back
	rollbacks    int   // savepoint rollbacks attempted
	fixtureErr   error // the fixture did not do what it says
}

// r3Tx is a real transaction whose savepoints, when failRollback is set,
// cannot be rolled back: the savepoint closes the transaction's connection,
// then runs the real ROLLBACK TO SAVEPOINT, which fails, and the transaction
// is dead, as when the connection drops at that moment. Everything else is
// the real transaction.
type r3Tx struct {
	pgx.Tx
	st *r3State
}

func (tx r3Tx) Begin(ctx context.Context) (pgx.Tx, error) {
	sp, err := tx.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return r3Savepoint{Tx: sp, st: tx.st}, nil
}

type r3Savepoint struct {
	pgx.Tx
	st *r3State
}

func (sp r3Savepoint) Rollback(ctx context.Context) error {
	sp.st.rollbacks++
	if !sp.st.failRollback {
		return sp.Tx.Rollback(ctx)
	}
	if err := sp.Tx.Conn().Close(ctx); err != nil {
		sp.st.fixtureErr = fmt.Errorf("close the connection: %w", err)
	}
	err := sp.Tx.Rollback(ctx)
	if err == nil {
		sp.st.fixtureErr = errors.New("the savepoint rolled back on a closed connection")
		return errR3Rollback
	}
	return fmt.Errorf("%w: %w", errR3Rollback, err)
}

// r3Refusal is a write the database refuses, or one that finds no unit, in
// the savepoint the edit runs it in.
type r3Refusal struct {
	name string
	want error // the edit's error when the savepoint rolls back
	// writeErr is the text of the write's own error, which stays in the
	// message when the savepoint cannot be rolled back.
	writeErr string
	// edit refuses in f's organisation; other is another organisation.
	edit func(ctx context.Context, tx pgx.Tx, f, other r2Fixture, nowhere string) error
}

// AC-01: a duplicate sibling name refused by the database (AddUnit,
// RenameUnit, MoveUnit) is ErrDuplicateName only when the savepoint rolled
// back; when it cannot be, the edit reports the failed rollback.
func TestAC01AFailedSavepointRollbackIsNotReadAsADuplicateName(t *testing.T) {
	dup := org.ErrDuplicateName
	r3RollbackFailures(t, []r3Refusal{
		{"AC-01/AddUnit with a sibling's name", dup, dup.Error(), func(ctx context.Context, tx pgx.Tx, f, _ r2Fixture, _ string) error {
			_, err := org.AddUnit(ctx, tx, f.c.ID, "Y")
			return err
		}},
		{"AC-01/RenameUnit to a sibling's name", dup, dup.Error(), func(ctx context.Context, tx pgx.Tx, f, _ r2Fixture, _ string) error {
			return org.RenameUnit(ctx, tx, f.x.ID, "Y")
		}},
		{"AC-01/MoveUnit under a parent that has a child of its name", dup, dup.Error(), func(ctx context.Context, tx pgx.Tx, f, _ r2Fixture, _ string) error {
			return org.MoveUnit(ctx, tx, f.dY.ID, f.c.ID)
		}},
	})
}

// AC-02: unmarking the root, refused by the database, is ErrRootBoundary only
// when the savepoint rolled back.
func TestAC02AFailedSavepointRollbackIsNotReadAsTheRootBoundaryRefusal(t *testing.T) {
	rb := org.ErrRootBoundary
	r3RollbackFailures(t, []r3Refusal{
		{"AC-02/SetBoundary unmarking the root", rb, rb.Error(), func(ctx context.Context, tx pgx.Tx, f, _ r2Fixture, _ string) error {
			return org.SetBoundary(ctx, tx, f.o.RootUnitID, false)
		}},
	})
}

// AC-58: a write that finds no unit, because the unit is another
// organisation's or exists nowhere, is not found only when the savepoint
// rolled back; when it cannot be, the edit reports the failed rollback, not
// not found.
func TestAC58AFailedSavepointRollbackIsNotReadAsNotFound(t *testing.T) {
	nf, noRows := db.ErrNotFound, pgx.ErrNoRows
	r3RollbackFailures(t, []r3Refusal{
		{"AC-58/AddUnit under another organisation's unit", nf, noRows.Error(), func(ctx context.Context, tx pgx.Tx, _, other r2Fixture, _ string) error {
			_, err := org.AddUnit(ctx, tx, other.x.ID, "Bay 1")
			return err
		}},
		{"AC-58/AddUnit under a unit that exists nowhere", nf, noRows.Error(), func(ctx context.Context, tx pgx.Tx, _, _ r2Fixture, nowhere string) error {
			_, err := org.AddUnit(ctx, tx, nowhere, "Bay 1")
			return err
		}},
		{"AC-58/RenameUnit of another organisation's unit", nf, nf.Error(), func(ctx context.Context, tx pgx.Tx, _, other r2Fixture, _ string) error {
			return org.RenameUnit(ctx, tx, other.x.ID, "Taken")
		}},
		{"AC-58/RenameUnit of another organisation's root", nf, nf.Error(), func(ctx context.Context, tx pgx.Tx, _, other r2Fixture, _ string) error {
			return org.RenameUnit(ctx, tx, other.o.RootUnitID, "Taken")
		}},
		{"AC-58/SetBoundary on another organisation's unit", nf, nf.Error(), func(ctx context.Context, tx pgx.Tx, _, other r2Fixture, _ string) error {
			return org.SetBoundary(ctx, tx, other.x.ID, true)
		}},
		{"AC-58/SetBoundary unmarking another organisation's root", nf, nf.Error(), func(ctx context.Context, tx pgx.Tx, _, other r2Fixture, _ string) error {
			return org.SetBoundary(ctx, tx, other.o.RootUnitID, false)
		}},
		{"AC-58/SetBoundary on a unit that exists nowhere", nf, nf.Error(), func(ctx context.Context, tx pgx.Tx, _, _ r2Fixture, nowhere string) error {
			return org.SetBoundary(ctx, tx, nowhere, true)
		}},
	})
}

func r3RollbackFailures(t *testing.T, refusals []r3Refusal) {
	pool := testdb.New(t)
	ctx := context.Background()
	other := r2NewFixture(t, pool, "Other Hospital")
	otherBefore := unitsOf(t, pool, other.o.ID)

	for _, r := range refusals {
		t.Run(r.name+": when the savepoint rolls back, the refusal, and the transaction stays usable", func(t *testing.T) {
			f := r2NewFixture(t, pool, "Hospital")
			before := unitsOf(t, pool, f.o.ID)
			st := &r3State{}
			tx := r3Tx{Tx: beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted), st: st}

			err := r.edit(ctx, tx, f, other, newOrgID(t, pool))
			if !errors.Is(err, r.want) {
				t.Fatalf("error = %v, want %v", err, r.want)
			}
			if st.rollbacks != 1 {
				t.Fatalf("savepoint rollbacks = %d, want 1: the refusal did not come from the write", st.rollbacks)
			}
			r2NoDatabaseError(t, err)
			if err := org.RenameUnit(ctx, tx, f.p.ID, "P after"); err != nil {
				t.Fatalf("an edit after the refusal: %v", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit after the refusal: %v", err)
			}
			want := r2Apply(before, map[string]func(*org.Unit){f.p.ID: func(u *org.Unit) { u.Name = "P after" }})
			if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, want) {
				t.Errorf("stored units = %+v\nwant only the edit after the refusal: %+v", got, want)
			}
		})

		t.Run(r.name+": when the savepoint cannot be rolled back, the failed rollback and not the refusal", func(t *testing.T) {
			f := r2NewFixture(t, pool, "Hospital")
			before := unitsOf(t, pool, f.o.ID)
			st := &r3State{failRollback: true}
			tx := r3Tx{Tx: beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted), st: st}

			err := r.edit(ctx, tx, f, other, newOrgID(t, pool))
			if st.fixtureErr != nil {
				t.Fatalf("fixture: %v", st.fixtureErr)
			}
			if st.rollbacks != 1 {
				t.Fatalf("savepoint rollbacks = %d, want 1: the edit did not reach its write (error %v)", st.rollbacks, err)
			}
			if !errors.Is(err, errR3Rollback) {
				t.Errorf("error = %v, want the failed rollback", err)
			}
			r3NotARefusal(t, err)
			r2NoDatabaseError(t, err)
			if err != nil && !strings.Contains(err.Error(), r.writeErr) {
				t.Errorf("error = %q, want the write's error, %q, in its text", err, r.writeErr)
			}
			// The fixture's transaction is dead, which is why the refusal may
			// not be reported: nothing of it is stored.
			if _, err := tx.Exec(ctx, "SELECT 1"); err == nil {
				t.Fatal("fixture: the transaction still works after its connection closed")
			}
			if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, before) {
				t.Errorf("stored units = %+v, want unchanged: %+v", got, before)
			}
		})
	}
	if got := unitsOf(t, pool, other.o.ID); !slices.Equal(got, otherBefore) {
		t.Errorf("the other organisation's units = %+v, want unchanged: %+v", got, otherBefore)
	}
}

// r3HeldEdits are an edit of each kind whose write needs the row lock of X:
// it writes X, or, for AddUnit, its foreign-key check locks X's key.
var r3HeldEdits = []struct {
	name string
	edit func(ctx context.Context, tx pgx.Tx, f r2Fixture) error
}{
	{"AC-01/AddUnit under a unit another transaction holds", func(ctx context.Context, tx pgx.Tx, f r2Fixture) error {
		_, err := org.AddUnit(ctx, tx, f.x.ID, "Bay 1")
		return err
	}},
	{"AC-01/RenameUnit of a unit another transaction holds", func(ctx context.Context, tx pgx.Tx, f r2Fixture) error {
		return org.RenameUnit(ctx, tx, f.x.ID, "X renamed")
	}},
	{"AC-01/MoveUnit of a unit another transaction holds", func(ctx context.Context, tx pgx.Tx, f r2Fixture) error {
		return org.MoveUnit(ctx, tx, f.x.ID, f.d.ID)
	}},
	{"AC-02/SetBoundary on a unit another transaction holds", func(ctx context.Context, tx pgx.Tx, f r2Fixture) error {
		return org.SetBoundary(ctx, tx, f.x.ID, true)
	}},
}

// r3HoldX starts a transaction that holds X's row lock, and no organisation's
// lock, until the test ends, and returns it.
func r3HoldX(t *testing.T, pool *pgxpool.Pool, f r2Fixture) pgx.Tx {
	t.Helper()
	holder := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
	tag, err := holder.Exec(context.Background(), "SELECT 1 FROM units WHERE id = $1 FOR UPDATE", f.x.ID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("hold X's row lock: %v, %v", tag, err)
	}
	return holder
}

// AC-01, AC-02: a write that fails for a reason other than a refusal, here a
// lock timeout (SQLSTATE 55P03) because another transaction holds the row, is
// reported as itself, not as not found or any refusal, at every isolation
// level, and undoes only itself: the edit the transaction made before is
// kept, an edit after it runs, and the transaction commits with exactly those
// two.
func TestAC01AWriteThatFailsForAnotherReasonUndoesOnlyItself(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	for _, e := range r3HeldEdits {
		for _, iso := range r2Levels {
			t.Run(fmt.Sprintf("%s in a %s transaction", e.name, iso), func(t *testing.T) {
				f := r2NewFixture(t, pool, "Hospital")
				before := unitsOf(t, pool, f.o.ID)
				r3HoldX(t, pool, f)

				tx := beginInOrg(t, pool, f.o.ID, iso)
				if err := org.RenameUnit(ctx, tx, f.p.ID, "P before"); err != nil {
					t.Fatalf("an edit before the failure: %v", err)
				}
				if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '200ms'"); err != nil {
					t.Fatal(err)
				}
				err := e.edit(ctx, tx, f)
				if !sqlState(err, "55P03") {
					t.Fatalf("error = %v, want the lock timeout (55P03)", err)
				}
				r3NotARefusal(t, err)
				if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = 0"); err != nil {
					t.Fatalf("the transaction after the failed write: %v", err)
				}

				prior := r2Apply(before, map[string]func(*org.Unit){f.p.ID: func(u *org.Unit) { u.Name = "P before" }})
				if got := r2UnitsIn(t, tx); !slices.Equal(got, prior) {
					t.Errorf("inside the transaction after the failed write: units = %+v\nwant the edit before and nothing of the failed one: %+v", got, prior)
				}
				if err := org.SetBoundary(ctx, tx, f.q.ID, true); err != nil {
					t.Fatalf("an edit after the failure: %v", err)
				}
				if err := tx.Commit(ctx); err != nil {
					t.Fatalf("commit after the failure: %v", err)
				}
				want := r2Apply(prior, map[string]func(*org.Unit){f.q.ID: func(u *org.Unit) { u.Boundary = true }})
				if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, want) {
					t.Errorf("stored units = %+v\nwant exactly the edits before and after the failure: %+v", got, want)
				}
			})
		}
	}
}

// AC-01, AC-02: an edit whose context is cancelled while its write waits for
// a row lock fails at once. pgx closes the connection, so the savepoint
// cannot be rolled back either: the edit reports a failure, never not found
// or a refusal, and nothing of the transaction is stored.
func TestAC01AnEditCancelledWhileItsWriteWaitsIsNotARefusal(t *testing.T) {
	pool := testdb.New(t)
	cancelled := testdb.ContextEnds()[0]
	if cancelled.Timeout != 0 {
		t.Fatalf("testdb.ContextEnds()[0] = %q, want the context cancelled once the call waits", cancelled.Name)
	}
	for _, e := range r3HeldEdits {
		t.Run(e.name+", "+cancelled.Name, func(t *testing.T) {
			f := r2NewFixture(t, pool, "Hospital")
			before := unitsOf(t, pool, f.o.ID)
			holder := r3HoldX(t, pool, f)

			tx := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
			if err := org.RenameUnit(context.Background(), tx, f.p.ID, "P before"); err != nil {
				t.Fatalf("an edit before the cancelled one: %v", err)
			}
			// EndContextWhileBlocked checks that the edit waits for the holder,
			// that its error wraps context.Canceled, so it is not nil, that the
			// connection is closed, so the savepoint cannot be rolled back, and
			// that no database error is passed on.
			err := testdb.EndContextWhileBlocked(t, pool, holder, tx, cancelled, func(ctx context.Context) error {
				return e.edit(ctx, tx, f)
			})
			r3NotARefusal(t, err)
			if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, before) {
				t.Errorf("stored units = %+v, want unchanged: %+v", got, before)
			}
		})
	}
}
