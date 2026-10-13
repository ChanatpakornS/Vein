package testdb_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// helperEnv makes the test binary, run again by the test below, call
// testdb.New and fail, instead of running the test as usual.
const helperEnv = "VEIN_TESTDB_NEW_HELPER"

// Tests of tenant isolation would prove nothing on a pool that row-level
// security does not restrict, so New must refuse one.
func TestNewRefusesAnAppURLThatBypassesRowLevelSecurity(t *testing.T) {
	if os.Getenv(helperEnv) == "1" {
		testdb.New(t) // fails this run of the test
		return
	}
	ownerURL := testdb.Admin(t).Config().ConnString()

	cmd := exec.Command(os.Args[0], "-test.run=^TestNewRefusesAnAppURLThatBypassesRowLevelSecurity$", "-test.count=1")
	cmd.Env = append(os.Environ(), helperEnv+"=1", "VEIN_TEST_APP_URL="+ownerURL)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("testdb.New accepted the schema owner as the app role:\n%s", out)
	}
	if !strings.Contains(string(out), db.ErrRoleBypassesRLS.Error()) {
		t.Errorf("testdb.New failed for another reason, want %q:\n%s", db.ErrRoleBypassesRLS, out)
	}
}

// noDatabaseEnv makes the test binary, run again by the test below, make the
// call it names on a NoDatabaseTx, instead of running the test as usual.
const noDatabaseEnv = "VEIN_TESTDB_NO_DATABASE_CALL"

// A test runs a call on NoDatabaseTx to prove that the call refuses its input
// before the database is reached. That holds only if every way a statement or
// a savepoint reaches the database fails the test, whatever the call does
// with the error it gets.
func TestNoDatabaseTxFailsTheTestWhenItIsReached(t *testing.T) {
	ctx := context.Background()
	calls := map[string]func(tx pgx.Tx) error{
		"Begin": func(tx pgx.Tx) error {
			_, err := tx.Begin(ctx)
			return err
		},
		"Exec": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "SELECT 1")
			return err
		},
		"Query": func(tx pgx.Tx) error {
			_, err := tx.Query(ctx, "SELECT 1")
			return err
		},
		"QueryRow": func(tx pgx.Tx) error {
			var n int
			return tx.QueryRow(ctx, "SELECT 1").Scan(&n)
		},
	}
	if name := os.Getenv(noDatabaseEnv); name != "" {
		// The call fails this run of the test. The error it returns is
		// checked too, so that a caller cannot read it as a refusal.
		if err := calls[name](testdb.NoDatabaseTx(t)); !errors.Is(err, testdb.ErrNoDatabase) {
			t.Errorf("returned error = %v, want ErrNoDatabase", err)
		}
		return
	}

	for name := range calls {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestNoDatabaseTxFailsTheTestWhenItIsReached$", "-test.count=1")
			cmd.Env = append(os.Environ(), noDatabaseEnv+"="+name)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("%s on a NoDatabaseTx passed the test:\n%s", name, out)
			}
			if !strings.Contains(string(out), "reached the database") {
				t.Errorf("%s on a NoDatabaseTx failed the test for another reason:\n%s", name, out)
			}
			if strings.Contains(string(out), "want ErrNoDatabase") {
				t.Errorf("%s on a NoDatabaseTx returned another error than ErrNoDatabase:\n%s", name, out)
			}
		})
	}
}

// BeginInOrg's transaction is scoped to the organisation, runs at the
// isolation level asked for, and is rolled back when the test ends unless the
// test committed it.
func TestBeginInOrgScopesATransactionTheTestEnds(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t) // sees every organisation
	ctx := context.Background()

	for _, iso := range []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable} {
		committed, open := testdb.NewID(t, pool), testdb.NewID(t, pool)
		var openPID int32 // the backend of the transaction left open
		t.Run(string(iso), func(t *testing.T) {
			for _, c := range []struct {
				orgID  string
				commit bool
			}{{committed, true}, {open, false}} {
				tx := testdb.BeginInOrg(t, pool, c.orgID, iso)
				if !c.commit {
					openPID = testdb.BackendPID(t, tx)
				}
				var orgID, level string
				if err := tx.QueryRow(ctx,
					"SELECT current_setting('app.org_id'), current_setting('transaction_isolation')",
				).Scan(&orgID, &level); err != nil {
					t.Fatal(err)
				}
				if orgID != c.orgID || level != string(iso) {
					t.Errorf("transaction scoped to %q at %q, want %q at %q", orgID, level, c.orgID, iso)
				}
				// Row-level security lets the transaction add only the
				// organisation it is scoped to.
				if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", c.orgID); err != nil {
					t.Fatalf("add the organisation the transaction is scoped to: %v", err)
				}
				if c.commit {
					if err := tx.Commit(ctx); err != nil {
						t.Fatal(err)
					}
				}
			}
		})

		// The subtest has ended, so its cleanups have run.
		for orgID, want := range map[string]bool{committed: true, open: false} {
			var stored bool
			if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM orgs WHERE id = $1)", orgID).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			if stored != want {
				t.Errorf("%s: organisation stored = %v after the test ended, want %v (stored only if committed)", iso, stored, want)
			}
		}
		// An open transaction hides its row from admin too, so the row alone
		// cannot tell a rollback from a transaction left open. The backend
		// can: once the transaction is rolled back it is no longer in one.
		var state *string
		if err := pool.QueryRow(ctx, "SELECT state FROM pg_stat_activity WHERE pid = $1", openPID).Scan(&state); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		if state != nil && strings.HasPrefix(*state, "idle in transaction") {
			t.Errorf("%s: the uncommitted transaction's backend is %q after the test ended, want it rolled back", iso, *state)
		}
	}
}

// helperBeginEnv makes the test binary, run again by the test below, call
// BeginInOrg with the ID it names instead of running the test as usual.
const helperBeginEnv = "VEIN_TESTDB_BEGIN_IN_ORG_ID"

// BeginInOrg refuses, as db.InOrg does, an ID that cannot name an
// organisation, so a test cannot run what it means to scope to one in a
// transaction that no organisation scopes.
func TestBeginInOrgRefusesWhatInOrgRefuses(t *testing.T) {
	if id, ok := os.LookupEnv(helperBeginEnv); ok {
		testdb.BeginInOrg(t, testdb.New(t), id, pgx.ReadCommitted) // fails this run of the test
		t.Log("testdb: BeginInOrg returned")
		return
	}
	for what, id := range map[string]string{
		"empty":        "",
		"the nil UUID": "00000000-0000-0000-0000-000000000000",
		"not a UUID":   "not-a-uuid",
	} {
		t.Run(what, func(t *testing.T) {
			if err := db.InOrg(context.Background(), testdb.New(t), id, func(pgx.Tx) error { return nil }); !errors.Is(err, db.ErrInvalidOrgID) {
				t.Fatalf("premise: db.InOrg(%q) = %v, want ErrInvalidOrgID", id, err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestBeginInOrgRefusesWhatInOrgRefuses$", "-test.count=1", "-test.v")
			cmd.Env = append(os.Environ(), helperBeginEnv+"="+id)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("BeginInOrg(%q) passed the test:\n%s", id, out)
			}
			if !strings.Contains(string(out), db.ErrInvalidOrgID.Error()) {
				t.Errorf("BeginInOrg(%q) failed the test for another reason, want %q:\n%s", id, db.ErrInvalidOrgID, out)
			}
			if strings.Contains(string(out), "testdb: BeginInOrg returned") {
				t.Errorf("BeginInOrg(%q) returned a transaction:\n%s", id, out)
			}
		})
	}
}

// InOrgRolledBack runs fn in a transaction scoped to the organisation, keeps
// nothing fn wrote, and returns fn's error.
func TestInOrgRolledBackKeepsNothing(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t) // sees every organisation
	ctx := context.Background()
	orgID := testdb.NewID(t, pool)

	err := testdb.InOrgRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", orgID)
		return err
	})
	if err != nil {
		t.Errorf("a write that succeeds: error = %v, want none", err)
	}
	var stored bool
	if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM orgs WHERE id = $1)", orgID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored {
		t.Error("the organisation fn added is stored, want it rolled back")
	}

	errRefused := errors.New("test: refused")
	if err := testdb.InOrgRolledBack(t, pool, orgID, func(pgx.Tx) error { return errRefused }); !errors.Is(err, errRefused) {
		t.Errorf("fn failing: error = %v, want fn's error", err)
	}
}

// NewID returns a UUID no other call returned.
func TestNewIDReturnsAFreshUUID(t *testing.T) {
	pool := testdb.New(t)
	a, b := testdb.NewID(t, pool), testdb.NewID(t, pool)
	if a == b || len(a) != 36 || strings.Count(a, "-") != 4 {
		t.Errorf("NewID = %q, then %q; want two different UUIDs", a, b)
	}
}

// WaitUntilBlocked returns once the backend BackendPID names waits for a lock
// another transaction holds, and WaitUntilBlockedBy once it waits for the
// holder it names.
func TestWaitUntilBlockedReturnsOnceTheBackendWaitsForALock(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgID := lockableOrg(t, pool)

	waits := map[string]func(t *testing.T, pid, holderPID int32, done <-chan error){
		"WaitUntilBlocked": func(t *testing.T, pid, _ int32, done <-chan error) {
			testdb.WaitUntilBlocked(t, pool, pid, done)
		},
		"WaitUntilBlockedBy": func(t *testing.T, pid, holderPID int32, done <-chan error) {
			testdb.WaitUntilBlockedBy(t, pool, pid, holderPID, done)
		},
	}
	for name, wait := range waits {
		t.Run(name, func(t *testing.T) {
			holder := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
			if _, err := holder.Exec(ctx, lockOrgRow, orgID); err != nil {
				t.Fatal(err)
			}
			holderPID := testdb.BackendPID(t, holder)
			waiter := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
			pid := testdb.BackendPID(t, waiter)
			done := make(chan error, 1)
			go func() {
				_, err := waiter.Exec(ctx, lockOrgRow, orgID)
				done <- err
			}()
			wait(t, pid, holderPID, done)

			// The waiter waits until the holder ends, so it is still waiting.
			var blockers []int32
			if err := pool.QueryRow(ctx, "SELECT pg_blocking_pids($1)", pid).Scan(&blockers); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(blockers, holderPID) {
				t.Errorf("backend %d waits for %v, want the holder, %d, among them", pid, blockers, holderPID)
			}
			if err := holder.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Errorf("the waiter, once the holder ended: %v", err)
			}
		})
	}
}

// WaitUntilWaitingOn returns once the backend waits for the holder through
// another backend, which WaitUntilBlockedBy would not accept: the holder
// locks the organisation's row; a middle transaction locks the root unit's
// row and waits for the organisation's; the waiter waits for the root unit's.
func TestWaitUntilWaitingOnReturnsOnceTheHolderBlocksTheBackendThroughAnother(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	const lockRootRow = "SELECT 1 FROM units WHERE id = $1 FOR UPDATE"
	holder := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
	if _, err := holder.Exec(ctx, lockOrgRow, o.ID); err != nil {
		t.Fatal(err)
	}
	middle := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
	if _, err := middle.Exec(ctx, lockRootRow, o.RootUnitID); err != nil {
		t.Fatal(err)
	}
	holderPID, middlePID := testdb.BackendPID(t, holder), testdb.BackendPID(t, middle)
	middleDone := make(chan error, 1)
	go func() {
		_, err := middle.Exec(ctx, lockOrgRow, o.ID)
		middleDone <- err
	}()
	testdb.WaitUntilBlockedBy(t, pool, middlePID, holderPID, middleDone)

	waiter := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
	pid := testdb.BackendPID(t, waiter)
	done := make(chan error, 1)
	go func() {
		_, err := waiter.Exec(ctx, lockRootRow, o.RootUnitID)
		done <- err
	}()
	testdb.WaitUntilWaitingOn(t, pool, pid, holderPID, done)

	var blockers []int32
	if err := pool.QueryRow(ctx, "SELECT pg_blocking_pids($1)", pid).Scan(&blockers); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(blockers, holderPID) || !slices.Contains(blockers, middlePID) {
		t.Errorf("backend %d waits for %v, want the middle transaction, %d, and not the holder, %d", pid, blockers, middlePID, holderPID)
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-middleDone; err != nil {
		t.Fatalf("the middle transaction, once the holder ended: %v", err)
	}
	if err := middle.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("the waiter, once the middle transaction ended: %v", err)
	}
}

// waitByEnv makes the test binary, run again by the test below, run the
// WaitUntilBlockedBy case it names instead of the test as usual.
const waitByEnv = "VEIN_TESTDB_WAIT_BY_CASE"

// WaitUntilBlockedBy fails the test unless the backend waits for the holder
// it names: when the call finishes without having waited at all, and when it
// waits only for another transaction, which WaitUntilBlocked would accept.
func TestWaitUntilBlockedByFailsUnlessTheBackendWaitsForTheHolder(t *testing.T) {
	ctx := context.Background()
	cases := map[string]func(t *testing.T, pool *db.AppPool, orgID string) (pid, holderPID int32, done <-chan error){
		"a call that does not wait": func(t *testing.T, pool *db.AppPool, orgID string) (int32, int32, <-chan error) {
			holder := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
			waiter := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
			pid, holderPID := testdb.BackendPID(t, waiter), testdb.BackendPID(t, holder)
			done := make(chan error, 1)
			go func() {
				_, err := waiter.Exec(ctx, "SELECT pg_sleep(0.3)")
				done <- err
			}()
			return pid, holderPID, done
		},
		"a call that waits for another transaction": func(t *testing.T, pool *db.AppPool, orgID string) (int32, int32, <-chan error) {
			other := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
			if _, err := other.Exec(ctx, lockOrgRow, orgID); err != nil {
				t.Fatal(err)
			}
			holder := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted) // holds nothing
			waiter := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
			pid, holderPID := testdb.BackendPID(t, waiter), testdb.BackendPID(t, holder)
			done := make(chan error, 1)
			go func() {
				_, err := waiter.Exec(ctx, lockOrgRow, orgID)
				done <- err
			}()
			// The other transaction ends a while after the waiter starts
			// waiting for it, so the call then finishes.
			go func() {
				time.Sleep(300 * time.Millisecond)
				_ = other.Rollback(ctx) // the case fails or passes on done, not on this
			}()
			return pid, holderPID, done
		},
	}
	if name := os.Getenv(waitByEnv); name != "" {
		pool := testdb.New(t)
		pid, holderPID, done := cases[name](t, pool, lockableOrg(t, pool))
		testdb.WaitUntilBlockedBy(t, pool, pid, holderPID, done) // fails this run of the test
		t.Log("testdb: WaitUntilBlockedBy returned")
		return
	}

	for name := range cases {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestWaitUntilBlockedByFailsUnlessTheBackendWaitsForTheHolder$", "-test.count=1", "-test.v")
			cmd.Env = append(os.Environ(), waitByEnv+"="+name)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("WaitUntilBlockedBy passed a test whose call never waited for the holder:\n%s", out)
			}
			// The call itself succeeds; an error would mean it failed, not
			// that it ran without waiting for the holder.
			if !strings.Contains(string(out), "(error <nil>) without waiting for a lock backend") {
				t.Errorf("WaitUntilBlockedBy failed the test for another reason, want the call finishing, without error, before it waited for the holder:\n%s", out)
			}
			if strings.Contains(string(out), "testdb: WaitUntilBlockedBy returned") {
				t.Errorf("WaitUntilBlockedBy returned, as if the call had waited for the holder:\n%s", out)
			}
		})
	}
}

// EndContextWhileBlocked ends the call's context as each ContextEnd says once
// the call waits for the holder: cancelled then, or at a deadline it reaches
// while it waits. It returns the call's error, which wraps the context's.
func TestEndContextWhileBlockedEndsTheContextOnceTheCallWaits(t *testing.T) {
	pool := testdb.New(t)
	orgID := lockableOrg(t, pool)
	ends := testdb.ContextEnds()
	if len(ends) != 2 || ends[0].Timeout != 0 || ends[1].Timeout == 0 {
		t.Fatalf("ContextEnds = %+v, want a cancellation, then a deadline", ends)
	}
	for _, end := range ends {
		t.Run(end.Name, func(t *testing.T) {
			holder := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
			if _, err := holder.Exec(context.Background(), lockOrgRow, orgID); err != nil {
				t.Fatal(err)
			}
			tx := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
			var ended error // the context's error when the call returned
			start := time.Now()
			err := testdb.EndContextWhileBlocked(t, pool, holder, tx, end, func(ctx context.Context) error {
				_, err := tx.Exec(ctx, lockOrgRow, orgID)
				ended = ctx.Err()
				return err
			})
			if !errors.Is(err, end.Err) || errors.Is(err, end.Other) {
				t.Errorf("error = %v, want it to wrap %v only", err, end.Err)
			}
			if !errors.Is(ended, end.Err) {
				t.Errorf("the call's context ended with %v, want %v", ended, end.Err)
			}
			if elapsed := time.Since(start); end.Timeout > 0 && elapsed < end.Timeout {
				t.Errorf("the call returned after %v, before its deadline of %v", elapsed, end.Timeout)
			}
		})
	}
}

// endContextEnv makes the test binary, run again by the test below, run the
// EndContextWhileBlocked case it names instead of the test as usual.
const endContextEnv = "VEIN_TESTDB_END_CONTEXT_CASE"

// EndContextWhileBlocked fails the test when what it runs is not the case
// under test, a call whose context ends while it waits for the holder: when
// the call does not wait for the holder, when the connection outlives the
// context, so a savepoint could still be rolled back, and when the call's
// error does not report the context's.
func TestEndContextWhileBlockedFailsATestThatIsNotTheCaseUnderTest(t *testing.T) {
	cases := map[string]struct {
		call func(ctx context.Context, tx pgx.Tx, orgID string) error
		want string // in the failed test's output
	}{
		"a call that does not wait": {func(context.Context, pgx.Tx, string) error {
			return nil
		}, "(error <nil>) without waiting for a lock backend"},
		"a call whose connection outlives its context": {func(ctx context.Context, tx pgx.Tx, orgID string) error {
			waited := make(chan error, 1)
			go func() {
				_, err := tx.Exec(context.Background(), lockOrgRow, orgID)
				waited <- err
			}()
			select {
			case <-ctx.Done():
				return fmt.Errorf("gave up: %w", ctx.Err())
			case err := <-waited:
				return err
			}
		}, "the connection is open"},
		"a call whose error hides the context's": {func(ctx context.Context, tx pgx.Tx, orgID string) error {
			if _, err := tx.Exec(ctx, lockOrgRow, orgID); err != nil {
				return errors.New("refused")
			}
			return nil
		}, "want it to wrap context canceled"},
	}
	if name := os.Getenv(endContextEnv); name != "" {
		pool := testdb.New(t)
		orgID := lockableOrg(t, pool)
		holder := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
		if _, err := holder.Exec(context.Background(), lockOrgRow, orgID); err != nil {
			t.Fatal(err)
		}
		tx := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
		testdb.EndContextWhileBlocked(t, pool, holder, tx, testdb.ContextEnds()[0], func(ctx context.Context) error {
			return cases[name].call(ctx, tx, orgID)
		}) // fails this run of the test
		return
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestEndContextWhileBlockedFailsATestThatIsNotTheCaseUnderTest$", "-test.count=1")
			cmd.Env = append(os.Environ(), endContextEnv+"="+name)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("EndContextWhileBlocked passed the test:\n%s", out)
			}
			if !strings.Contains(string(out), c.want) {
				t.Errorf("EndContextWhileBlocked failed the test for another reason, want %q:\n%s", c.want, out)
			}
		})
	}
}

// lockOrgRow locks the row of the organisation $1 names.
const lockOrgRow = "SELECT 1 FROM orgs WHERE id = $1 FOR UPDATE"

// lockableOrg creates an organisation, whose row transactions can lock, and
// returns its ID.
func lockableOrg(t *testing.T, pool *db.AppPool) string {
	t.Helper()
	o, err := org.CreateOrg(context.Background(), pool, "Hospital")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	return o.ID
}

// Scratch gives a test a migrated database of its own, as the schema owner,
// so a test that changes the schema locks none of the shared database's
// tables; the database is dropped when the test ends.
func TestScratchIsAMigratedDatabaseDroppedAtTheEnd(t *testing.T) {
	ctx := context.Background()
	var name string
	t.Run("a migrated database of its own", func(t *testing.T) {
		pool := testdb.Scratch(t)
		if err := pool.QueryRow(ctx, "SELECT current_database()").Scan(&name); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(name, "vein_scratch_") {
			t.Errorf("database = %q, want a vein_scratch_ database", name)
		}
		var applied, want int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&applied); err != nil {
			t.Fatal(err)
		}
		if err := testdb.Admin(t).QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&want); err != nil {
			t.Fatal(err)
		}
		if applied != want || applied == 0 {
			t.Errorf("%d migrations applied, want %d", applied, want)
		}
	})
	var left bool
	if err := testdb.Admin(t).QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left {
		t.Errorf("scratch database %s left after its test", name)
	}
}
