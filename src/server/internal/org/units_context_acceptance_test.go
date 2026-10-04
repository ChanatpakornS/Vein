package org_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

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

// c8Edits are an edit of each kind that writes unit X or, for AddUnit, whose
// foreign-key check locks X's key.
var c8Edits = []struct {
	name string
	edit func(ctx context.Context, tx pgx.Tx, f r2Fixture) error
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
	// wait returns once pid waits for holderPID on what hold holds.
	wait func(t *testing.T, pool *pgxpool.Pool, pid, holderPID int32, done <-chan error)
}{
	{"while it waits for the organisation's lock, which another edit holds", func(t *testing.T, holder pgx.Tx, f r2Fixture) {
		if err := org.RenameUnit(context.Background(), holder, f.q.ID, "Q held"); err != nil {
			t.Fatalf("the holder's edit: %v", err)
		}
	}, r2WaitForOrgLock},
	{"while its write waits for the unit's row, which another transaction locks", func(t *testing.T, holder pgx.Tx, f r2Fixture) {
		tag, err := holder.Exec(context.Background(), "SELECT 1 FROM units WHERE id = $1 FOR UPDATE", f.x.ID)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("lock X's row: %v, %v", tag, err)
		}
	}, c8WaitFor},
}

// AC-01, AC-02: every unit edit whose context ends while it waits reports the
// context: context.Canceled when it was cancelled, context.DeadlineExceeded
// when its deadline passed, and never the other, not found, a refusal or a
// database error; nothing of it is stored. A context that ended before the
// call is reported the same way.
func TestAC01AnEditWhoseContextEndsReportsTheContextWhereverItWaits(t *testing.T) {
	pool := testdb.New(t)
	ends := []struct {
		name      string
		timeout   time.Duration // 0: cancelled once the edit waits
		want, not error
	}{
		{"cancelled", 0, context.Canceled, context.DeadlineExceeded},
		{"past its deadline", 1500 * time.Millisecond, context.DeadlineExceeded, context.Canceled},
	}

	for _, e := range c8Edits {
		for _, h := range c8Holds {
			for _, end := range ends {
				t.Run(e.name+", "+end.name+" "+h.name, func(t *testing.T) {
					f := r2NewFixture(t, pool, "Hospital")
					before := unitsOf(t, pool, f.o.ID)
					holder := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
					h.hold(t, holder, f)
					tx := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
					pid, holderPID := backendPID(t, tx), backendPID(t, holder)

					ctx, cancel := context.WithCancel(context.Background())
					if end.timeout > 0 {
						ctx, cancel = context.WithTimeout(context.Background(), end.timeout)
					}
					defer cancel()
					done := make(chan error, 1)
					go func() { done <- e.edit(ctx, tx, f) }()
					h.wait(t, pool, pid, holderPID, done)
					if end.timeout == 0 {
						cancel()
					}
					var err error
					select {
					case err = <-done:
					case <-time.After(30 * time.Second):
						t.Fatal("the edit did not return")
					}

					c8EndedContext(t, err, end.want, end.not)
					_ = tx.Commit(context.Background()) // whatever it returns, the edit left nothing
					if err := holder.Rollback(context.Background()); err != nil {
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

// c8WaitFor returns once backend pid waits for backend holder. It fails the
// test if done delivers first, or if pid has not waited within 30 seconds.
func c8WaitFor(t *testing.T, pool *pgxpool.Pool, pid, holder int32, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case err := <-done:
			t.Fatalf("the edit finished (error %v) before it waited for the other transaction", err)
		default:
		}
		var blocked bool
		if err := pool.QueryRow(context.Background(),
			"SELECT $2::int4 = ANY (pg_blocking_pids($1))", pid, holder,
		).Scan(&blocked); err != nil {
			t.Fatalf("pg_blocking_pids: %v", err)
		}
		if blocked {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the edit never waited for the other transaction")
		}
		time.Sleep(2 * time.Millisecond)
	}
}
