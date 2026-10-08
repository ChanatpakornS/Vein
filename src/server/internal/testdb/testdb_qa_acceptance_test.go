package testdb_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA (VEIN-008 round 3): the documented behaviour of the shared helpers that
// testdb's own tests leave unproven. The acceptance tests lean on each one.

// qaWaitEnv makes the test binary, run again by the test below, run the
// WaitUntilBlocked case it names instead of the test as usual.
const qaWaitEnv = "VEIN_TESTDB_QA_WAIT_CASE"

// AC-03: TestAC03ACreateWhoseContextEndsWhileItWaitsReportsTheContext and
// TestCreateOfOneNameInTwoTransactionsStoresOne (track), and the context tests
// of the unit edits (org), prove a call waited for another transaction's lock
// only through WaitUntilBlocked. It must fail the test when the call finishes
// without having waited for a lock, whether it finished before the wait began
// or while WaitUntilBlocked was looking.
func TestAC03WaitUntilBlockedFailsATestWhoseCallDidNotWaitForALock(t *testing.T) {
	calls := map[string]func(tx pgx.Tx, done chan<- error){
		// The call returned before WaitUntilBlocked first looked.
		"AC-03/a call that finished before the wait began": func(_ pgx.Tx, done chan<- error) {
			done <- nil
		},
		// The call is busy for a while, but on a timer, not a lock, and then
		// returns.
		"AC-03/a call that ran without waiting for a lock": func(tx pgx.Tx, done chan<- error) {
			go func() {
				_, err := tx.Exec(context.Background(), "SELECT pg_sleep(0.3)")
				done <- err
			}()
		},
	}
	if name := os.Getenv(qaWaitEnv); name != "" {
		pool := testdb.New(t)
		tx := testdb.BeginInOrg(t, pool, testdb.NewID(t, pool), pgx.ReadCommitted)
		pid := testdb.BackendPID(t, tx)
		done := make(chan error, 1)
		calls[name](tx, done)
		testdb.WaitUntilBlocked(t, pool, pid, done) // fails this run of the test
		t.Log("QA: WaitUntilBlocked returned")
		return
	}

	for name := range calls {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestAC03WaitUntilBlockedFailsATestWhoseCallDidNotWaitForALock$", "-test.count=1", "-test.v")
			cmd.Env = append(os.Environ(), qaWaitEnv+"="+name)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("WaitUntilBlocked passed a test whose call never waited for a lock:\n%s", out)
			}
			if !strings.Contains(string(out), "without waiting for a lock") {
				t.Errorf("WaitUntilBlocked failed the test for another reason, want the call finishing without waiting:\n%s", out)
			}
			if strings.Contains(string(out), "QA: WaitUntilBlocked returned") {
				t.Errorf("WaitUntilBlocked returned, as if the call had waited for a lock:\n%s", out)
			}
		})
	}
}

// AC-01: the unit edits' tests at repeatable read and serializable (org) use
// BeginInOrg for a transaction "whose snapshot predates" an edit another
// transaction commits next. BeginInOrg says its first statement, which scopes
// the transaction, takes that snapshot, so a row committed after BeginInOrg
// returns is hidden at those levels, and seen at read committed.
func TestAC01BeginInOrgTakesItsSnapshotWhenItScopesTheTransaction(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t) // sees every organisation, to tidy up
	ctx := context.Background()

	for _, c := range []struct {
		iso  pgx.TxIsoLevel
		seen bool
	}{
		{pgx.ReadCommitted, true},
		{pgx.RepeatableRead, false},
		{pgx.Serializable, false},
	} {
		t.Run("AC-01/"+string(c.iso), func(t *testing.T) {
			orgID := testdb.NewID(t, pool)
			// Tidying only: the case has passed or failed by then, so an error
			// here proves nothing either way.
			t.Cleanup(func() { _, _ = admin.Exec(ctx, "DELETE FROM orgs WHERE id = $1", orgID) })

			tx := testdb.BeginInOrg(t, pool, orgID, c.iso)
			// Committed by another transaction after BeginInOrg returned, and
			// before tx runs anything else.
			testdb.InOrg(t, pool, orgID, func(other pgx.Tx) error {
				_, err := other.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", orgID)
				return err
			})
			var seen bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM orgs WHERE id = $1)", orgID).Scan(&seen); err != nil {
				t.Fatal(err)
			}
			if seen != c.seen {
				t.Errorf("at %s, the organisation committed after BeginInOrg returned is seen = %v, want %v", c.iso, seen, c.seen)
			}
		})
	}
}

// AC-03: TestCreateRefusesAnInvalidName (track) and the unit name-rule test
// (org) run the call under test on NoDatabaseTx to prove a name is refused
// before the database is reached. Begin, Exec, Query and QueryRow fail the
// test (see testdb_test.go); every other method of the transaction must not
// return at all, so that no other way to the database can pass unnoticed.
func TestAC03NoDatabaseTxLetsNoOtherMethodReturn(t *testing.T) {
	ctx := context.Background()
	// Each call is expected to panic before it returns, so what it would
	// return is discarded.
	others := map[string]func(tx pgx.Tx){
		"Commit":       func(tx pgx.Tx) { _ = tx.Commit(ctx) },
		"Rollback":     func(tx pgx.Tx) { _ = tx.Rollback(ctx) },
		"CopyFrom":     func(tx pgx.Tx) { _, _ = tx.CopyFrom(ctx, pgx.Identifier{"t"}, nil, pgx.CopyFromRows(nil)) },
		"SendBatch":    func(tx pgx.Tx) { _ = tx.SendBatch(ctx, &pgx.Batch{}) },
		"LargeObjects": func(tx pgx.Tx) { _ = tx.LargeObjects() },
		"Prepare":      func(tx pgx.Tx) { _, _ = tx.Prepare(ctx, "q", "SELECT 1") },
		"Conn":         func(tx pgx.Tx) { _ = tx.Conn() },
	}
	for name, call := range others {
		t.Run("AC-03/"+name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("%s on a NoDatabaseTx returned, want it to panic", name)
				}
			}()
			call(testdb.NoDatabaseTx(t))
		})
	}
}
