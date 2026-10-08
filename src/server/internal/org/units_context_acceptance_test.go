package org_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance tests for VEIN-008 feedback round 2, which changed
// db.InSavepoint under the unit edits (AC-01, AC-02, AC-58): an edit whose
// context is cancelled, or passes its deadline, fails with the context's
// error, which the caller can branch on, and never reads as not found or a
// refusal, wherever it waits: for the organisation's lock, which every edit
// takes first, outside its savepoint, or for a unit's row, inside it. Helpers
// start with c8.

// c8Edit is an edit of unit X of f.
type c8Edit func(ctx context.Context, tx pgx.Tx, f r2Fixture) error

// c8Edits are an edit of each kind that writes unit X or, for AddUnit, whose
// foreign-key check locks X's key.
var c8Edits = []struct {
	name string
	edit c8Edit
}{
	{"AC-01/AddUnit under X", func(ctx context.Context, tx pgx.Tx, f r2Fixture) error {
		_, err := org.AddUnit(ctx, tx, f.x.ID, "Bay 1")
		return err
	}},
	{"AC-01/RenameUnit of X", func(ctx context.Context, tx pgx.Tx, f r2Fixture) error {
		return org.RenameUnit(ctx, tx, f.x.ID, "X renamed")
	}},
	{"AC-01/MoveUnit of X", func(ctx context.Context, tx pgx.Tx, f r2Fixture) error {
		return org.MoveUnit(ctx, tx, f.x.ID, f.d.ID)
	}},
	{"AC-02/SetBoundary on X", func(ctx context.Context, tx pgx.Tx, f r2Fixture) error {
		return org.SetBoundary(ctx, tx, f.x.ID, true)
	}},
}

// c8Holds are the two things an edit of unit X can wait for.
var c8Holds = []struct {
	name string
	// hold makes holder hold what the edit waits for.
	hold func(t *testing.T, holder pgx.Tx, f r2Fixture)
	// orgLock is set when the edit must wait for holder on the
	// organisation's row, which c8WaitsOnTheOrgLock checks.
	orgLock bool
}{
	{"for the organisation's lock, which another edit holds", func(t *testing.T, holder pgx.Tx, f r2Fixture) {
		if err := org.RenameUnit(context.Background(), holder, f.q.ID, "Q held"); err != nil {
			t.Fatalf("the holder's edit: %v", err)
		}
	}, true},
	{"in its write, for the unit's row, which another transaction locks", func(t *testing.T, holder pgx.Tx, f r2Fixture) {
		tag, err := holder.Exec(context.Background(), "SELECT 1 FROM units WHERE id = $1 FOR UPDATE", f.x.ID)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("lock X's row: %v, %v", tag, err)
		}
	}, false},
}

// AC-01, AC-02: every unit edit whose context ends while it waits reports the
// context: context.Canceled when it was cancelled, context.DeadlineExceeded
// when its deadline passed, and never the other, not found, a refusal or a
// database error; nothing of it is stored. A context that ended before the
// call is reported the same way.
func TestAC01AnEditWhoseContextEndsReportsTheContextWhereverItWaits(t *testing.T) {
	pool := testdb.New(t)

	for _, e := range c8Edits {
		for _, h := range c8Holds {
			for _, end := range testdb.ContextEnds() {
				t.Run(e.name+", "+end.Name+" "+h.name, func(t *testing.T) {
					f := r2NewFixture(t, pool, "Hospital")
					before := unitsOf(t, pool, f.o.ID)
					holder := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
					h.hold(t, holder, f)
					tx := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)

					// EndContextWhileBlocked checks that the edit waits for the
					// holder, that its error wraps the context's error and not
					// the other one, that the connection is closed, and that no
					// database error is passed on.
					err := testdb.EndContextWhileBlocked(t, pool, holder, tx, end, func(ctx context.Context) error {
						return e.edit(ctx, tx, f)
					})
					r3NotARefusal(t, err)
					_ = tx.Commit(context.Background()) // whatever it returns, the edit left nothing
					if h.orgLock {
						c8WaitsOnTheOrgLock(t, pool, holder, f, e.edit) // ends the holder
					} else if err := holder.Rollback(context.Background()); err != nil {
						t.Fatalf("roll back the holder: %v", err)
					}
					if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, before) {
						t.Errorf("stored units = %+v, want unchanged: %+v", got, before)
					}
				})
			}
		}
	}

	for _, e := range c8Edits {
		for _, c := range []struct {
			name      string
			ctx       func() (context.Context, context.CancelFunc)
			want, not error
		}{
			{"cancelled before the call", func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx, cancel
			}, context.Canceled, context.DeadlineExceeded},
			{"past its deadline before the call", func() (context.Context, context.CancelFunc) {
				return context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			}, context.DeadlineExceeded, context.Canceled},
		} {
			t.Run(e.name+", "+c.name, func(t *testing.T) {
				f := r2NewFixture(t, pool, "Hospital")
				before := unitsOf(t, pool, f.o.ID)
				tx := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
				ctx, cancel := c.ctx()
				defer cancel()
				c8EndedContext(t, e.edit(ctx, tx, f), c.want, c.not)
				_ = tx.Commit(context.Background())
				if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, before) {
					t.Errorf("stored units = %+v, want unchanged: %+v", got, before)
				}
			})
		}
	}
}

// c8EndedContext fails the test unless err wraps want and not not, reads as
// no refusal and not found, and passes no database error on.
func c8EndedContext(t *testing.T, err, want, not error) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want %v", want)
	}
	if !errors.Is(err, want) {
		t.Errorf("error = %v, want it to wrap %v", err, want)
	}
	if errors.Is(err, not) {
		t.Errorf("error = %v wraps %v too", err, not)
	}
	r3NotARefusal(t, err)
	r2NoDatabaseError(t, err)
}

// c8WaitsOnTheOrgLock fails the test unless edit, run while holder still
// holds what it holds, waits for holder on the organisation's row and on
// nothing else (see r2WaitForOrgLock). EndContextWhileBlocked proves only that
// the edit waited for holder, which also holds a unit's row; this proves where
// the same edit waits for the same holder. It runs edit in a transaction of
// its own, then rolls holder back, lets the edit finish and rolls it back.
func c8WaitsOnTheOrgLock(t *testing.T, pool *db.AppPool, holder pgx.Tx, f r2Fixture, edit c8Edit) {
	t.Helper()
	probe := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
	pid, holderPID := backendPID(t, probe), backendPID(t, holder)
	// The deadline ends the edit if it never gets the lock.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- edit(ctx, probe, f) }()
	r2WaitForOrgLock(t, pool, pid, holderPID, done)
	if err := holder.Rollback(context.Background()); err != nil {
		t.Fatalf("roll back the holder: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("the edit once the holder ended: %v, want none", err)
	}
	if err := probe.Rollback(context.Background()); err != nil {
		t.Fatalf("roll back the edit: %v", err)
	}
}
