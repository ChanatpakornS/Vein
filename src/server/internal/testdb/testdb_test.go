package testdb_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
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
		t.Run(string(iso), func(t *testing.T) {
			for _, c := range []struct {
				orgID  string
				commit bool
			}{{committed, true}, {open, false}} {
				tx := testdb.BeginInOrg(t, pool, c.orgID, iso)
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
// another transaction holds.
func TestWaitUntilBlockedReturnsOnceTheBackendWaitsForALock(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgID := testdb.NewID(t, pool)
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", orgID)
		return err
	})
	lock := "SELECT 1 FROM orgs WHERE id = $1 FOR UPDATE"

	holder := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
	if _, err := holder.Exec(ctx, lock, orgID); err != nil {
		t.Fatal(err)
	}
	waiter := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
	pid := testdb.BackendPID(t, waiter)
	done := make(chan error, 1)
	go func() {
		_, err := waiter.Exec(ctx, lock, orgID)
		done <- err
	}()
	testdb.WaitUntilBlocked(t, pool, pid, done)

	// The waiter waits until the holder ends, so it is still waiting.
	var blockers []int32
	if err := pool.QueryRow(ctx, "SELECT pg_blocking_pids($1)", pid).Scan(&blockers); err != nil {
		t.Fatal(err)
	}
	if holderPID := testdb.BackendPID(t, holder); !slices.Contains(blockers, holderPID) {
		t.Errorf("backend %d waits for %v, want the holder, %d, among them", pid, blockers, holderPID)
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("the waiter, once the holder ended: %v", err)
	}
}
