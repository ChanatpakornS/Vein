package org_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance tests for VEIN-007 feedback round 2, judged by AC-01, AC-02
// and AC-58: a write the database refuses undoes only itself and leaves the
// caller's transaction usable; every unit edit takes the organisation's lock
// first, so the edits of one organisation take turns and never deadlock, while
// edits in different organisations never wait for each other; a malformed ID
// is not found without a query, a lock or a quote.

var r2Levels = []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable}

// r2Fixture is an organisation whose root has one child, Case, with children
// X, Y, P, Q and D; D has a child named Y too, dY.
type r2Fixture struct {
	o                    org.Org
	c, x, y, p, q, d, dY org.Unit
}

func r2NewFixture(t *testing.T, pool *pgxpool.Pool, name string) r2Fixture {
	t.Helper()
	f := r2Fixture{o: createOrg(t, pool, name)}
	testdb.InOrg(t, pool, f.o.ID, func(tx pgx.Tx) error {
		f.c = addUnit(t, tx, f.o.RootUnitID, "Case")
		f.x, f.y = addUnit(t, tx, f.c.ID, "X"), addUnit(t, tx, f.c.ID, "Y")
		f.p, f.q = addUnit(t, tx, f.c.ID, "P"), addUnit(t, tx, f.c.ID, "Q")
		f.d = addUnit(t, tx, f.c.ID, "D")
		f.dY = addUnit(t, tx, f.d.ID, "Y")
		return nil
	})
	return f
}

// r2UnitsIn returns every unit tx sees, ordered by ID, as unitsOf does for a
// transaction of its own.
func r2UnitsIn(t *testing.T, tx pgx.Tx) []org.Unit {
	t.Helper()
	rows, err := tx.Query(context.Background(),
		"SELECT id::text, COALESCE(parent_id::text, ''), name, is_trading_boundary FROM units ORDER BY id")
	if err != nil {
		t.Fatalf("units in the transaction: %v", err)
	}
	units, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (org.Unit, error) {
		var u org.Unit
		err := row.Scan(&u.ID, &u.ParentID, &u.Name, &u.Boundary)
		return u, err
	})
	if err != nil {
		t.Fatalf("units in the transaction: %v", err)
	}
	return units
}

// r2Apply returns units with each change applied to the unit of its ID, and
// the added units appended, ordered by ID.
func r2Apply(units []org.Unit, change map[string]func(*org.Unit), added ...org.Unit) []org.Unit {
	out := slices.Clone(units)
	for i := range out {
		if c, ok := change[out[i].ID]; ok {
			c(&out[i])
		}
	}
	out = append(out, added...)
	slices.SortFunc(out, func(a, b org.Unit) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// r2WaitForOrgLock returns once backend pid waits for backend holder on the
// organisation's row. It fails the test if done delivers first, as the edit
// then took no lock the holder had, if pid waits for holder on anything but
// the organisation's row, or if it has not waited within 30 seconds. Like
// testdb.WaitUntilBlockedBy, which it extends with the check of the row, it
// polls under a deadline context, so a poll that cannot get a connection
// fails the test instead of hanging it.
func r2WaitForOrgLock(t *testing.T, pool *pgxpool.Pool, pid, holder int32, done <-chan error) {
	t.Helper()
	const limit = 30 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	for {
		select {
		case err := <-done:
			t.Fatalf("the edit finished (error %v) without waiting for the transaction that holds the organisation's lock", err)
		default:
		}
		var blocked, onOrgs bool
		if err := pool.QueryRow(ctx, `
			SELECT $2::int4 = ANY (pg_blocking_pids($1)),
			       EXISTS (SELECT 1 FROM pg_locks
			               WHERE pid = $1 AND locktype = 'tuple' AND relation = 'orgs'::regclass)`,
			pid, holder,
		).Scan(&blocked, &onOrgs); err != nil {
			if ctx.Err() != nil {
				t.Fatalf("the edit did not wait for the transaction that holds the organisation's lock within %v (polling: %v)", limit, err)
			}
			t.Fatalf("pg_locks: %v", err)
		}
		if blocked {
			if !onOrgs {
				t.Fatal("the edit waits for the other transaction, but not on the organisation's row: it touched a unit before taking the lock")
			}
			return
		}
		select {
		case err := <-done:
			t.Fatalf("the edit finished (error %v) without waiting for the transaction that holds the organisation's lock", err)
		case <-ctx.Done():
			t.Fatalf("the edit did not wait for the transaction that holds the organisation's lock within %v", limit)
		case <-time.After(2 * time.Millisecond):
		}
	}
}

// r2NoDatabaseError reports an error that passes a PostgreSQL error on.
func r2NoDatabaseError(t *testing.T, err error) {
	t.Helper()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		t.Errorf("error %v passes the database's error on (SQLSTATE %s)", err, pgErr.Code)
	}
}

// AC-01, AC-02: each write the database refuses (a duplicate sibling name
// from AddUnit, RenameUnit or MoveUnit; unmarking the root) returns its
// sentinel, at every isolation level, and undoes only itself: every kind of
// edit the transaction made before is still there, inside the transaction and
// once committed; the refusal can repeat; every kind of edit after it runs;
// and the transaction commits with exactly the edits before and after.
func TestAC01RefusedUnitWritesUndoOnlyThemselves(t *testing.T) {
	r2RefusedWritesUndoOnlyThemselves(t, []r2Refusal{
		{"AC-01/AddUnit with a sibling's name, padded", org.ErrDuplicateName, func(ctx context.Context, tx pgx.Tx, f r2Fixture, _ org.Unit) error {
			_, err := org.AddUnit(ctx, tx, f.c.ID, " Y ")
			return err
		}, false},
		{"AC-01/AddUnit with the name of a sibling this transaction added", org.ErrDuplicateName, func(ctx context.Context, tx pgx.Tx, f r2Fixture, added org.Unit) error {
			_, err := org.AddUnit(ctx, tx, added.ParentID, added.Name)
			return err
		}, false},
		{"AC-01/RenameUnit to a sibling's name", org.ErrDuplicateName, func(ctx context.Context, tx pgx.Tx, f r2Fixture, _ org.Unit) error {
			return org.RenameUnit(ctx, tx, f.x.ID, "Y")
		}, false},
		{"AC-01/RenameUnit to the name this transaction gave a sibling", org.ErrDuplicateName, func(ctx context.Context, tx pgx.Tx, f r2Fixture, _ org.Unit) error {
			return org.RenameUnit(ctx, tx, f.y.ID, "P before")
		}, true},
		{"AC-01/MoveUnit under a parent that has a child of its name", org.ErrDuplicateName, func(ctx context.Context, tx pgx.Tx, f r2Fixture, _ org.Unit) error {
			return org.MoveUnit(ctx, tx, f.dY.ID, f.c.ID)
		}, false},
	})
}

// AC-02: see TestAC01RefusedUnitWritesUndoOnlyThemselves.
func TestAC02RefusedRootUnmarkUndoesOnlyItself(t *testing.T) {
	r2RefusedWritesUndoOnlyThemselves(t, []r2Refusal{
		{"AC-02/SetBoundary unmarking the root", org.ErrRootBoundary, func(ctx context.Context, tx pgx.Tx, f r2Fixture, _ org.Unit) error {
			return org.SetBoundary(ctx, tx, f.o.RootUnitID, false)
		}, false},
		{"AC-02/SetBoundary unmarking the root named in upper case", org.ErrRootBoundary, func(ctx context.Context, tx pgx.Tx, f r2Fixture, _ org.Unit) error {
			return org.SetBoundary(ctx, tx, strings.ToUpper(f.o.RootUnitID), false)
		}, false},
	})
}

type r2Refusal struct {
	name string
	want error
	// edit makes the refused edit; added is the unit the transaction added
	// before it.
	edit func(ctx context.Context, tx pgx.Tx, f r2Fixture, added org.Unit) error
	// beforeMoveP runs the refusal while P, renamed "P before", is still
	// Case's child, so before the transaction moves P under Q.
	beforeMoveP bool
}

func r2RefusedWritesUndoOnlyThemselves(t *testing.T, refusals []r2Refusal) {
	pool := testdb.New(t)
	ctx := context.Background()
	for _, r := range refusals {
		for _, iso := range r2Levels {
			t.Run(fmt.Sprintf("%s in a %s transaction undoes only itself", r.name, iso), func(t *testing.T) {
				f := r2NewFixture(t, pool, "Hospital")
				before := unitsOf(t, pool, f.o.ID)
				tx := beginInOrg(t, pool, f.o.ID, iso)

				// One edit of every kind before the refusal; P is renamed
				// while still Case's child, then moved under Q.
				if err := org.RenameUnit(ctx, tx, f.p.ID, "P before"); err != nil {
					t.Fatalf("rename before the refusal: %v", err)
				}
				if err := org.SetBoundary(ctx, tx, f.q.ID, true); err != nil {
					t.Fatalf("mark before the refusal: %v", err)
				}
				if err := org.RenameUnit(ctx, tx, f.p.ID, "P before"); err != nil {
					t.Fatalf("rename to its own name before the refusal: %v", err)
				}
				addedBefore, err := org.AddUnit(ctx, tx, f.x.ID, "Added before")
				if err != nil {
					t.Fatalf("add before the refusal: %v", err)
				}
				moveP := func() {
					if err := org.MoveUnit(ctx, tx, f.p.ID, f.q.ID); err != nil {
						t.Fatalf("move before the refusal: %v", err)
					}
				}
				if !r.beforeMoveP {
					moveP()
				}

				for i := 1; i <= 2; i++ {
					err := r.edit(ctx, tx, f, addedBefore)
					if !errors.Is(err, r.want) {
						t.Fatalf("refusal %d: error = %v, want %v", i, err, r.want)
					}
					r2NoDatabaseError(t, err)
				}
				if r.beforeMoveP {
					moveP()
				}

				prior := r2Apply(before, map[string]func(*org.Unit){
					f.p.ID: func(u *org.Unit) { u.Name, u.ParentID = "P before", f.q.ID },
					f.q.ID: func(u *org.Unit) { u.Boundary = true },
				}, addedBefore)
				if got := r2UnitsIn(t, tx); !slices.Equal(got, prior) {
					t.Errorf("after the refusals, inside the transaction: units = %+v\nwant the edits before it and nothing of it: %+v", got, prior)
				}

				// One edit of every kind after the refusal.
				if err := org.RenameUnit(ctx, tx, f.x.ID, "X after"); err != nil {
					t.Fatalf("rename after the refusal: %v", err)
				}
				if err := org.SetBoundary(ctx, tx, f.y.ID, true); err != nil {
					t.Fatalf("mark after the refusal: %v", err)
				}
				if err := org.MoveUnit(ctx, tx, f.x.ID, f.p.ID); err != nil {
					t.Fatalf("move after the refusal: %v", err)
				}
				addedAfter, err := org.AddUnit(ctx, tx, f.y.ID, "Added after")
				if err != nil {
					t.Fatalf("add after the refusal: %v", err)
				}
				if err := tx.Commit(ctx); err != nil {
					t.Fatalf("commit after the refusal: %v", err)
				}

				want := r2Apply(prior, map[string]func(*org.Unit){
					f.x.ID: func(u *org.Unit) { u.Name, u.ParentID = "X after", f.p.ID },
					f.y.ID: func(u *org.Unit) { u.Boundary = true },
				}, addedAfter)
				if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, want) {
					t.Errorf("stored units = %+v\nwant exactly the edits before and after the refusal: %+v", got, want)
				}
				if tree := qaLoadTree(t, pool, f.o.ID); tree.Root().ID != f.o.RootUnitID || !tree.Root().Boundary {
					t.Errorf("stored root = %+v, want %s, a boundary", tree.Root(), f.o.RootUnitID)
				}
			})
		}
	}
}

// AC-01: an edit the database or MoveUnit refuses still holds the
// organisation's lock it took first, also after its write was rolled back to
// the savepoint: an edit of an unrelated unit in another transaction waits on
// the organisation's row until the refused edit's transaction, which goes on
// to a successful edit, commits; then it goes ahead.
func TestAC01ARefusedEditKeepsTheOrganisationLock(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	other := createOrg(t, pool, "Other Hospital")

	refusals := []struct {
		name string
		want error
		edit func(tx pgx.Tx, f r2Fixture) error
	}{
		{"AC-01/AddUnit with a sibling's name", org.ErrDuplicateName, func(tx pgx.Tx, f r2Fixture) error {
			_, err := org.AddUnit(ctx, tx, f.c.ID, "X")
			return err
		}},
		{"AC-01/RenameUnit to a sibling's name", org.ErrDuplicateName, func(tx pgx.Tx, f r2Fixture) error {
			return org.RenameUnit(ctx, tx, f.x.ID, "Y")
		}},
		{"AC-01/MoveUnit under a parent with a child of its name", org.ErrDuplicateName, func(tx pgx.Tx, f r2Fixture) error {
			return org.MoveUnit(ctx, tx, f.dY.ID, f.c.ID)
		}},
		{"AC-02/SetBoundary unmarking the root", org.ErrRootBoundary, func(tx pgx.Tx, f r2Fixture) error {
			return org.SetBoundary(ctx, tx, f.o.RootUnitID, false)
		}},
		{"AC-01/MoveUnit under the unit's own descendant", org.ErrCycle, func(tx pgx.Tx, f r2Fixture) error {
			return org.MoveUnit(ctx, tx, f.d.ID, f.dY.ID)
		}},
		{"AC-01/MoveUnit of the root", org.ErrMoveRoot, func(tx pgx.Tx, f r2Fixture) error {
			return org.MoveUnit(ctx, tx, f.o.RootUnitID, f.c.ID)
		}},
		{"AC-58/RenameUnit of another organisation's root", db.ErrNotFound, func(tx pgx.Tx, f r2Fixture) error {
			return org.RenameUnit(ctx, tx, other.RootUnitID, "Taken")
		}},
	}
	for _, r := range refusals {
		t.Run(r.name+": the refused edit keeps the organisation's lock", func(t *testing.T) {
			f := r2NewFixture(t, pool, "Hospital")
			before := unitsOf(t, pool, f.o.ID)
			first := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
			if err := r.edit(first, f); !errors.Is(err, r.want) {
				t.Fatalf("refused edit: error = %v, want %v", err, r.want)
			}

			second := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
			pid := backendPID(t, second)
			secondCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				err := org.RenameUnit(secondCtx, second, f.q.ID, "Q by second")
				if err == nil {
					err = second.Commit(secondCtx)
				}
				done <- err
			}()
			r2WaitForOrgLock(t, pool, pid, backendPID(t, first), done)

			if err := org.SetBoundary(ctx, first, f.x.ID, true); err != nil {
				t.Fatalf("an edit after the refusal: %v", err)
			}
			if err := first.Commit(ctx); err != nil {
				t.Fatalf("commit after the refusal: %v", err)
			}
			if err := <-done; err != nil {
				t.Fatalf("second transaction's rename: %v, want none once the first ended", err)
			}
			want := r2Apply(before, map[string]func(*org.Unit){
				f.x.ID: func(u *org.Unit) { u.Boundary = true },
				f.q.ID: func(u *org.Unit) { u.Name = "Q by second" },
			})
			if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, want) {
				t.Errorf("stored units = %+v\nwant both transactions' edits and nothing of the refused one: %+v", got, want)
			}
		})
	}
}

// r2Kind is one kind of unit edit. by is "first" or "second", the transaction
// making it, and gives each its own value.
type r2Kind struct {
	name string
	add  bool // an AddUnit, which a later edit of the same kind does not undo
	edit func(ctx context.Context, tx pgx.Tx, f r2Fixture, u org.Unit, by string) error
	// shows reports whether units show u edited by by.
	shows func(units []org.Unit, f r2Fixture, u org.Unit, by string) bool
}

func r2Parent(f r2Fixture, by string) string {
	if by == "first" {
		return f.p.ID
	}
	return f.q.ID
}

var r2Kinds = []r2Kind{
	{name: "renames",
		edit: func(ctx context.Context, tx pgx.Tx, _ r2Fixture, u org.Unit, by string) error {
			return org.RenameUnit(ctx, tx, u.ID, u.Name+" by "+by)
		},
		shows: func(units []org.Unit, _ r2Fixture, u org.Unit, by string) bool {
			return slices.ContainsFunc(units, func(s org.Unit) bool { return s.ID == u.ID && s.Name == u.Name+" by "+by })
		}},
	{name: "marks",
		edit: func(ctx context.Context, tx pgx.Tx, _ r2Fixture, u org.Unit, by string) error {
			return org.SetBoundary(ctx, tx, u.ID, by == "first")
		},
		shows: func(units []org.Unit, _ r2Fixture, u org.Unit, by string) bool {
			return slices.ContainsFunc(units, func(s org.Unit) bool { return s.ID == u.ID && s.Boundary == (by == "first") })
		}},
	{name: "moves",
		edit: func(ctx context.Context, tx pgx.Tx, f r2Fixture, u org.Unit, by string) error {
			return org.MoveUnit(ctx, tx, u.ID, r2Parent(f, by))
		},
		shows: func(units []org.Unit, f r2Fixture, u org.Unit, by string) bool {
			return slices.ContainsFunc(units, func(s org.Unit) bool { return s.ID == u.ID && s.ParentID == r2Parent(f, by) })
		}},
	{name: "adds under", add: true,
		edit: func(ctx context.Context, tx pgx.Tx, _ r2Fixture, u org.Unit, by string) error {
			_, err := org.AddUnit(ctx, tx, u.ID, "Added by "+by)
			return err
		},
		shows: func(units []org.Unit, _ r2Fixture, u org.Unit, by string) bool {
			return slices.ContainsFunc(units, func(s org.Unit) bool { return s.ParentID == u.ID && s.Name == "Added by "+by })
		}},
}

// AC-01: two transactions of one organisation each make two edits, of every
// pair of kinds, on two units X and Y, the second either in the same order of
// units as the first or in the opposite order, at every pair of isolation
// levels. Whatever the first did, the second's first edit waits for the first
// transaction on the organisation's row, before touching a unit; the first
// transaction's further edit then never waits for the second, so neither
// deadlocks (40P01). Once the first commits, the second goes ahead at read
// committed; at repeatable read or serializable it fails with a serialization
// error (40001) and goes ahead when retried. The stored units show both
// transactions' edits, the second's last.
func TestAC01EditsInOneOrganisationTakeTurnsAndNeverDeadlock(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	type step struct {
		kind r2Kind
		unit func(f r2Fixture) org.Unit
	}
	unitX := func(f r2Fixture) org.Unit { return f.x }
	unitY := func(f r2Fixture) org.Unit { return f.y }
	run := func(ctx context.Context, tx pgx.Tx, f r2Fixture, steps []step, by string) error {
		for i, s := range steps {
			if err := s.kind.edit(ctx, tx, f, s.unit(f), by); err != nil {
				return fmt.Errorf("edit %d (%s %s): %w", i+1, s.kind.name, s.unit(f).Name, err)
			}
		}
		return nil
	}

	for _, k1 := range r2Kinds {
		for _, k2 := range r2Kinds {
			for _, sameOrder := range []bool{true, false} {
				firstSteps := []step{{k1, unitX}, {k2, unitY}}
				secondSteps := []step{{k2, unitY}, {k1, unitX}}
				secondDoes := fmt.Sprintf("%s Y then %s X", k2.name, k1.name)
				if sameOrder {
					secondSteps = []step{{k2, unitX}, {k1, unitY}}
					secondDoes = fmt.Sprintf("%s X then %s Y", k2.name, k1.name)
				}
				for _, iso1 := range r2Levels {
					for _, iso2 := range r2Levels {
						name := fmt.Sprintf("AC-01/%s %s X then %s Y; %s %s",
							iso1, k1.name, k2.name, iso2, secondDoes)
						t.Run(name, func(t *testing.T) {
							f := r2NewFixture(t, pool, "Hospital")
							first := beginInOrg(t, pool, f.o.ID, iso1)
							if err := run(ctx, first, f, firstSteps[:1], "first"); err != nil {
								t.Fatalf("first transaction: %v", err)
							}

							second := beginInOrg(t, pool, f.o.ID, iso2)
							pid := backendPID(t, second)
							secondCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
							defer cancel()
							done := make(chan error, 1)
							go func() {
								err := run(secondCtx, second, f, secondSteps, "second")
								if err == nil {
									err = second.Commit(secondCtx)
								}
								done <- err
							}()
							r2WaitForOrgLock(t, pool, pid, backendPID(t, first), done)

							// The first's further edit must not wait for the second,
							// which waits for it; a deadlock would fail one of them
							// with 40P01 after deadlock_timeout.
							firstCtx, cancelFirst := context.WithTimeout(ctx, 10*time.Second)
							defer cancelFirst()
							firstErr := run(firstCtx, first, f, firstSteps[1:], "first")
							if firstErr == nil {
								firstErr = first.Commit(ctx)
							} else {
								// Only ends the transaction, which may be aborted.
								_ = first.Rollback(ctx)
							}
							secondErr := <-done
							if sqlState(firstErr, "40P01") || sqlState(secondErr, "40P01") {
								t.Fatalf("deadlock: first transaction %v; second %v", firstErr, secondErr)
							}
							if firstErr != nil {
								t.Fatalf("first transaction: %v, want none", firstErr)
							}
							switch {
							case iso2 == pgx.ReadCommitted && secondErr != nil:
								t.Fatalf("second transaction: %v, want none", secondErr)
							case iso2 != pgx.ReadCommitted && !sqlState(secondErr, "40001"):
								t.Fatalf("second transaction: %v, want a serialization failure (40001)", secondErr)
							}
							if secondErr != nil {
								retry := beginInOrg(t, pool, f.o.ID, iso2)
								if err := run(ctx, retry, f, secondSteps, "second"); err != nil {
									t.Fatalf("retried second transaction: %v", err)
								}
								if err := retry.Commit(ctx); err != nil {
									t.Fatalf("commit the retried second transaction: %v", err)
								}
							}

							units := unitsOf(t, pool, f.o.ID)
							overwritten := map[string]bool{}
							for _, s := range secondSteps {
								if !s.kind.shows(units, f, s.unit(f), "second") {
									t.Errorf("stored units do not show the second transaction's %s %s: %+v", s.kind.name, s.unit(f).Name, units)
								}
								if !s.kind.add {
									overwritten[s.kind.name+" "+s.unit(f).ID] = true
								}
							}
							for _, s := range firstSteps {
								if !overwritten[s.kind.name+" "+s.unit(f).ID] && !s.kind.shows(units, f, s.unit(f), "first") {
									t.Errorf("stored units do not show the first transaction's %s %s: %+v", s.kind.name, s.unit(f).Name, units)
								}
							}
							if _, err := org.NewTree(units); err != nil {
								t.Errorf("stored units are not one tree: %v", err)
							}
						})
					}
				}
			}
		}
	}
}

// AC-01: reading the tree or a unit, at any isolation level, does not wait
// for a transaction that holds the organisation's lock after an edit of every
// kind.
func TestAC01ReadsDoNotWaitForAnEditInProgress(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := r2NewFixture(t, pool, "Hospital")
	held := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
	for _, k := range r2Kinds {
		if err := k.edit(ctx, held, f, f.x, "first"); err != nil {
			t.Fatalf("held transaction %s X: %v", k.name, err)
		}
	}
	for _, iso := range r2Levels {
		t.Run(fmt.Sprintf("AC-01/a %s read completes while an edit is in progress", iso), func(t *testing.T) {
			tx := beginInOrg(t, pool, f.o.ID, iso)
			readCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			tree, err := org.LoadTree(readCtx, tx)
			if err != nil {
				t.Fatalf("LoadTree: %v", err)
			}
			if u, ok := tree.Unit(f.x.ID); !ok || u != f.x {
				t.Errorf("X read during the edit = %+v (found %v), want it as committed: %+v", u, ok, f.x)
			}
			if u, err := org.GetUnit(readCtx, tx, f.x.ID); err != nil || u != f.x {
				t.Errorf("GetUnit(X) = %+v, %v; want %+v", u, err, f.x)
			}
		})
	}
	// Only ends the transaction; nothing in it is kept.
	_ = held.Rollback(ctx)
}

// AC-58: while organisation B's transaction holds B's lock after an edit of
// every kind, every kind of edit in organisation A, at every isolation level,
// completes without waiting, and so does every edit in A naming B's units,
// which reads as not found. An edit in A whose snapshot predates edits
// committed since in B goes ahead at every isolation level: B's edits are no
// reason for a serialization failure in A. A's edits are stored; B's units are
// untouched by A.
func TestAC58EditsInDifferentOrganisationsDoNotWaitForEachOther(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	editsInA := func(t *testing.T, tx pgx.Tx, a, b r2Fixture) {
		t.Helper()
		editCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		for _, k := range r2Kinds {
			if err := k.edit(editCtx, tx, a, a.x, "first"); err != nil {
				t.Errorf("org A %s X: %v, want it done without waiting for org B", k.name, err)
			}
		}
		namingB := map[string]func() error{
			"renames B's unit":       func() error { return org.RenameUnit(editCtx, tx, b.y.ID, "Taken") },
			"marks B's unit":         func() error { return org.SetBoundary(editCtx, tx, b.x.ID, false) },
			"adds under B's unit":    func() error { _, err := org.AddUnit(editCtx, tx, b.x.ID, "Bay"); return err },
			"moves under B's unit":   func() error { return org.MoveUnit(editCtx, tx, a.y.ID, b.p.ID) },
			"moves B's unit":         func() error { return org.MoveUnit(editCtx, tx, b.x.ID, a.q.ID) },
			"unmarks B's root":       func() error { return org.SetBoundary(editCtx, tx, b.o.RootUnitID, false) },
			"renames B's root":       func() error { return org.RenameUnit(editCtx, tx, b.o.RootUnitID, "Taken") },
			"adds under B's root":    func() error { _, err := org.AddUnit(editCtx, tx, b.o.RootUnitID, "Case"); return err },
			"moves B's unit in B":    func() error { return org.MoveUnit(editCtx, tx, b.y.ID, b.q.ID) },
			"moves B's unit under A": func() error { return org.MoveUnit(editCtx, tx, b.y.ID, a.o.RootUnitID) },
		}
		for what, edit := range namingB {
			if err := edit(); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("org A %s: error = %v, want ErrNotFound without waiting for org B", what, err)
			}
		}
	}
	checkStored := func(t *testing.T, a, b r2Fixture, aBefore, bWant []org.Unit) {
		t.Helper()
		got := unitsOf(t, pool, a.o.ID)
		for _, k := range r2Kinds {
			if !k.shows(got, a, a.x, "first") {
				t.Errorf("stored units of org A do not show its %s X: %+v", k.name, got)
			}
		}
		if len(got) != len(aBefore)+1 {
			t.Errorf("org A has %d units, want %d: only its own one added", len(got), len(aBefore)+1)
		}
		if got := unitsOf(t, pool, b.o.ID); !slices.Equal(got, bWant) {
			t.Errorf("units of org B = %+v, want %+v", got, bWant)
		}
	}

	for _, iso := range r2Levels {
		t.Run(fmt.Sprintf("AC-58/every %s edit in org A completes while org B's transaction holds B's lock", iso), func(t *testing.T) {
			a, b := r2NewFixture(t, pool, "Hospital A"), r2NewFixture(t, pool, "Hospital B")
			aBefore, bBefore := unitsOf(t, pool, a.o.ID), unitsOf(t, pool, b.o.ID)
			heldB := beginInOrg(t, pool, b.o.ID, pgx.ReadCommitted)
			for _, k := range r2Kinds {
				if err := k.edit(ctx, heldB, b, b.x, "first"); err != nil {
					t.Fatalf("org B %s X: %v", k.name, err)
				}
			}
			tx := beginInOrg(t, pool, a.o.ID, iso)
			if _, err := org.LoadTree(ctx, tx); err != nil {
				t.Fatal(err)
			}
			editsInA(t, tx, a, b)
			if err := tx.Commit(ctx); err != nil {
				t.Errorf("commit org A while org B holds its lock: %v", err)
			}
			// Only ends the transaction; nothing in it is kept.
			_ = heldB.Rollback(ctx)
			checkStored(t, a, b, aBefore, bBefore)
		})
	}

	for _, iso := range r2Levels {
		t.Run(fmt.Sprintf("AC-58/a %s edit in org A goes ahead after edits committed in org B since its snapshot", iso), func(t *testing.T) {
			a, b := r2NewFixture(t, pool, "Hospital A"), r2NewFixture(t, pool, "Hospital B")
			aBefore := unitsOf(t, pool, a.o.ID)
			tx := beginInOrg(t, pool, a.o.ID, iso)
			if _, err := org.LoadTree(ctx, tx); err != nil {
				t.Fatal(err)
			}
			testdb.InOrg(t, pool, b.o.ID, func(btx pgx.Tx) error {
				for _, k := range r2Kinds {
					if err := k.edit(ctx, btx, b, b.x, "first"); err != nil {
						return fmt.Errorf("org B %s X: %w", k.name, err)
					}
				}
				return nil
			})
			bAfter := unitsOf(t, pool, b.o.ID)
			editsInA(t, tx, a, b)
			if err := tx.Commit(ctx); err != nil {
				t.Errorf("commit org A after org B's commit: %v", err)
			}
			checkStored(t, a, b, aBefore, bAfter)
		})
	}
}

// AC-58: a unit ID that is not a UUID in canonical form, whatever it hides
// (a real UUID padded, braced, without hyphens, with SQL after it), is not
// found by every unit edit and GetUnit: without a query, so without waiting
// for a transaction that holds the organisation's lock and without taking
// that lock; without passing a database error on; and without repeating any
// part of the ID. The caller's transaction stays usable and commits.
func TestAC58MalformedUnitIDsAreNotFoundWithoutAQueryALockOrAQuote(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := r2NewFixture(t, pool, "Hospital")
	hidden := f.y.ID // a real unit's ID, hidden in each malformed one
	ids := []string{
		" " + hidden,
		hidden + "\n",
		"\t" + hidden + " ",
		"{" + hidden + "}",
		"urn:uuid:" + hidden,
		strings.ReplaceAll(hidden, "-", ""),
		hidden[:8] + hidden[9:13] + "-" + hidden[13:],
		hidden + "'; DROP TABLE units; --",
		"'; DROP TABLE units; --",
		"\x00" + hidden,
		hidden + "ก",
		strings.ToUpper(hidden)[:35] + "G",
		hidden + hidden,
		"\xff\xfe" + hidden,
		strings.Repeat("A", 100_000),
	}
	edits := map[string]func(ctx context.Context, tx pgx.Tx, id string) error{
		"AddUnit under it": func(ctx context.Context, tx pgx.Tx, id string) error {
			_, err := org.AddUnit(ctx, tx, id, "Bay 1")
			return err
		},
		"RenameUnit":        func(ctx context.Context, tx pgx.Tx, id string) error { return org.RenameUnit(ctx, tx, id, "Renamed") },
		"MoveUnit of it":    func(ctx context.Context, tx pgx.Tx, id string) error { return org.MoveUnit(ctx, tx, id, f.q.ID) },
		"MoveUnit under it": func(ctx context.Context, tx pgx.Tx, id string) error { return org.MoveUnit(ctx, tx, f.x.ID, id) },
		"SetBoundary":       func(ctx context.Context, tx pgx.Tx, id string) error { return org.SetBoundary(ctx, tx, id, true) },
		"GetUnit": func(ctx context.Context, tx pgx.Tx, id string) error {
			_, err := org.GetUnit(ctx, tx, id)
			return err
		},
	}
	// quotes reports a 12-byte run of id, or id trimmed, found in msg.
	quotes := func(msg, id string) string {
		q := strconv.Quote(id)
		for _, s := range []string{strings.TrimSpace(id), q[1 : len(q)-1], hidden, strings.ToUpper(hidden)} {
			if s != "" && strings.Contains(msg, s) {
				return s
			}
		}
		seen := map[string]bool{}
		for i := 0; i+12 <= len(id); i++ {
			if w := id[i : i+12]; !seen[w] {
				seen[w] = true
				if strings.Contains(msg, w) {
					return w
				}
			}
		}
		return ""
	}
	// refuseAll runs every edit with every malformed ID in tx, each with a
	// short timeout, so an edit that waits for a lock fails.
	refuseAll := func(t *testing.T, tx pgx.Tx) {
		t.Helper()
		for name, edit := range edits {
			for _, id := range ids {
				callCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				err := edit(callCtx, tx, id)
				cancel()
				if !errors.Is(err, db.ErrNotFound) {
					t.Errorf("%s(%.40q): error = %v, want ErrNotFound at once", name, id, err)
					continue
				}
				r2NoDatabaseError(t, err)
				if s := quotes(err.Error(), id); s != "" {
					t.Errorf("%s(%.40q): error %.120q repeats %.40q of the ID", name, id, err.Error(), s)
				}
			}
		}
	}

	t.Run("AC-58/malformed IDs are not found at once while another transaction holds the organisation's lock", func(t *testing.T) {
		held := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
		if err := org.RenameUnit(ctx, held, f.p.ID, "P held"); err != nil {
			t.Fatal(err)
		}
		tx := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
		refuseAll(t, tx)
		if u, err := org.GetUnit(ctx, tx, f.y.ID); err != nil || u != f.y {
			t.Errorf("after the malformed IDs: GetUnit(Y) = %+v, %v; want %+v, the transaction usable", u, err, f.y)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Errorf("commit after the malformed IDs: %v", err)
		}
		// Only ends the transaction; nothing in it is kept.
		_ = held.Rollback(ctx)
	})

	t.Run("AC-58/a transaction refused malformed IDs holds no lock an edit elsewhere waits for", func(t *testing.T) {
		before := unitsOf(t, pool, f.o.ID)
		refused := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
		refuseAll(t, refused)
		other := beginInOrg(t, pool, f.o.ID, pgx.ReadCommitted)
		editCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := org.RenameUnit(editCtx, other, f.y.ID, "Y renamed"); err != nil {
			t.Fatalf("an edit while the refused transaction is open: %v, want none without waiting", err)
		}
		if err := other.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := refused.Commit(ctx); err != nil {
			t.Errorf("commit the refused transaction: %v", err)
		}
		want := r2Apply(before, map[string]func(*org.Unit){f.y.ID: func(u *org.Unit) { u.Name = "Y renamed" }})
		if got := unitsOf(t, pool, f.o.ID); !slices.Equal(got, want) {
			t.Errorf("stored units = %+v, want only the rename: %+v", got, want)
		}
	})
}
