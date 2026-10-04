package db_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// savepointTx is a pgx.Tx whose Begin, Commit and Rollback fail as set, and
// which records each call. Its other methods are the nil embedded interface's,
// so InSavepoint calling one panics.
type savepointTx struct {
	pgx.Tx
	beginErr, releaseErr, rollbackErr error
	calls                             *[]string
}

func (f *savepointTx) Begin(context.Context) (pgx.Tx, error) {
	*f.calls = append(*f.calls, "savepoint")
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return &savepointTx{releaseErr: f.releaseErr, rollbackErr: f.rollbackErr, calls: f.calls}, nil
}

func (f *savepointTx) Commit(context.Context) error {
	*f.calls = append(*f.calls, "release")
	return f.releaseErr
}

func (f *savepointTx) Rollback(context.Context) error {
	*f.calls = append(*f.calls, "rollback")
	return f.rollbackErr
}

// InSavepoint releases the savepoint after a write that succeeds, and rolls it
// back after one that fails, returning the write's error. If the savepoint
// cannot be taken, released or rolled back, the error says so, because the
// caller's transaction may then be unusable.
func TestInSavepoint(t *testing.T) {
	errWrite := errors.New("write refused")
	errBegin := errors.New("savepoint failed")
	errRelease := errors.New("release failed")
	errRollback := errors.New("rollback failed")

	tests := []struct {
		name                              string
		beginErr, releaseErr, rollbackErr error
		writeErr                          error
		wantCalls                         []string
		wantErrs                          []error // each must be wrapped by the error
		notErrs                           []error // none may be wrapped by the error
	}{
		{name: "a write that succeeds is released", wantCalls: []string{"savepoint", "write", "release"}},
		{name: "a write that fails is rolled back", writeErr: errWrite,
			wantCalls: []string{"savepoint", "write", "rollback"}, wantErrs: []error{errWrite}},
		{name: "a failed rollback is reported as itself, not as the write's error", writeErr: errWrite, rollbackErr: errRollback,
			wantCalls: []string{"savepoint", "write", "rollback"}, wantErrs: []error{errRollback}, notErrs: []error{errWrite}},
		{name: "no write runs without the savepoint", beginErr: errBegin,
			wantCalls: []string{"savepoint"}, wantErrs: []error{errBegin}},
		{name: "a failed release is reported", releaseErr: errRelease,
			wantCalls: []string{"savepoint", "write", "release"}, wantErrs: []error{errRelease}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			tx := &savepointTx{beginErr: tt.beginErr, releaseErr: tt.releaseErr, rollbackErr: tt.rollbackErr, calls: &calls}
			err := db.InSavepoint(context.Background(), tx, func(sp pgx.Tx) error {
				if sp == pgx.Tx(tx) {
					t.Error("the write runs in the caller's transaction, want the savepoint")
				}
				calls = append(calls, "write")
				return tt.writeErr
			})
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("calls = %v, want %v", calls, tt.wantCalls)
			}
			if len(tt.wantErrs) == 0 && err != nil {
				t.Errorf("error = %v, want none", err)
			}
			for _, want := range tt.wantErrs {
				if !errors.Is(err, want) {
					t.Errorf("error = %v, want it to wrap %v", err, want)
				}
			}
			for _, not := range tt.notErrs {
				if errors.Is(err, not) {
					t.Errorf("error = %v, want it not to wrap %v", err, not)
				}
			}
		})
	}

	// When the savepoint cannot be rolled back, the transaction may be dead,
	// so no error a store's caller branches on may still match: the caller
	// would read a failed transaction as a clean refusal or a missing row.
	// The write's error stays in the message, as text.
	// A context error of the write's is the write's too: the caller's context
	// has not ended, so it is no reason the caller must branch on.
	t.Run("after a failed rollback no error of the write's is matchable", func(t *testing.T) {
		pgErr := &pgconn.PgError{Severity: "ERROR", Code: "23505", ConstraintName: "units_sibling_name_unique", Message: "duplicate key"}
		writeErrs := []error{
			errWrite, names.ErrEmpty, names.ErrInvalid, db.ErrNotFound, pgx.ErrNoRows, pgErr,
			context.Canceled, context.DeadlineExceeded,
		}
		for _, writeErr := range writeErrs {
			var calls []string
			tx := &savepointTx{rollbackErr: errRollback, calls: &calls}
			err := db.InSavepoint(context.Background(), tx, func(pgx.Tx) error {
				return fmt.Errorf("write: %w", writeErr)
			})
			if !errors.Is(err, errRollback) {
				t.Errorf("write error %v: error = %v, want it to wrap the rollback's error", writeErr, err)
			}
			if errors.Is(err, writeErr) {
				t.Errorf("write error %v: error = %v, want the write's error not matchable", writeErr, err)
			}
			var leaked *pgconn.PgError
			if errors.As(err, &leaked) {
				t.Errorf("write error %v: error = %v passes a database error on: %v", writeErr, err, leaked)
			}
			if err != nil && !strings.Contains(err.Error(), writeErr.Error()) {
				t.Errorf("write error %v: error = %q, want the write's error in its text", writeErr, err)
			}
		}
	})

	// When the caller's context has ended, as when it is cancelled while the
	// write waits, pgx closes the connection and the rollback fails. The
	// context's error is what the caller branches on, so it stays matchable
	// next to the rollback's; the write's error still does not.
	t.Run("after a failed rollback the context's error is matchable", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancelExpired()
		pgErr := &pgconn.PgError{Severity: "ERROR", Code: "23505", ConstraintName: "units_sibling_name_unique", Message: "duplicate key"}
		writeErrs := []error{errWrite, names.ErrEmpty, db.ErrNotFound, pgx.ErrNoRows, pgErr}

		for _, c := range []struct {
			name      string
			ctx       context.Context
			want, not error
		}{
			{"cancelled", cancelled, context.Canceled, context.DeadlineExceeded},
			{"past its deadline", expired, context.DeadlineExceeded, context.Canceled},
		} {
			for _, writeErr := range writeErrs {
				var calls []string
				tx := &savepointTx{rollbackErr: errRollback, calls: &calls}
				err := db.InSavepoint(c.ctx, tx, func(pgx.Tx) error {
					return fmt.Errorf("write: %w", writeErr)
				})
				if !slices.Equal(calls, []string{"savepoint", "rollback"}) {
					t.Errorf("%s, write error %v: calls = %v, want the savepoint rolled back", c.name, writeErr, calls)
				}
				if !errors.Is(err, c.want) || errors.Is(err, c.not) {
					t.Errorf("%s, write error %v: error = %v, want it to wrap %v only", c.name, writeErr, err, c.want)
				}
				if !errors.Is(err, errRollback) {
					t.Errorf("%s, write error %v: error = %v, want it to wrap the rollback's error", c.name, writeErr, err)
				}
				if errors.Is(err, writeErr) {
					t.Errorf("%s, write error %v: error = %v, want the write's error not matchable", c.name, writeErr, err)
				}
				var leaked *pgconn.PgError
				if errors.As(err, &leaked) {
					t.Errorf("%s, write error %v: error = %v passes a database error on: %v", c.name, writeErr, err, leaked)
				}
				if err != nil && !strings.Contains(err.Error(), writeErr.Error()) {
					t.Errorf("%s, write error %v: error = %q, want the write's error in its text", c.name, writeErr, err)
				}
			}
		}
	})

	// The rollback succeeded, so the transaction is usable and the write's
	// error is what happened, whatever the context did since.
	t.Run("after a rollback that succeeds the write's error is returned as it is", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		var calls []string
		tx := &savepointTx{calls: &calls}
		err := db.InSavepoint(cancelled, tx, func(pgx.Tx) error { return errWrite })
		if err != errWrite {
			t.Errorf("error = %v, want the write's error itself", err)
		}
	})
}

// Against PostgreSQL: a write whose context ends while it waits for a lock
// fails, and pgx closes the connection, so the savepoint cannot be rolled
// back. The error matches the context's error, which the caller branches on,
// and not the write's, here one that would read as a refusal.
func TestInSavepointReportsAContextThatEndsWhileTheWriteWaits(t *testing.T) {
	pool := testdb.New(t)
	errRefused := errors.New("test: the write's own error")
	id := newOrgID(t, pool)
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
		return err
	})

	for _, c := range []struct {
		name      string
		timeout   time.Duration // 0: cancelled once the write waits
		want, not error
	}{
		{"cancelled", 0, context.Canceled, context.DeadlineExceeded},
		{"past its deadline", 2 * time.Second, context.DeadlineExceeded, context.Canceled},
	} {
		t.Run(c.name, func(t *testing.T) {
			holder := beginInOrg(t, pool, id)
			if _, err := holder.Exec(context.Background(), "SELECT 1 FROM orgs WHERE id = $1 FOR UPDATE", id); err != nil {
				t.Fatalf("lock the organisation's row: %v", err)
			}
			tx := beginInOrg(t, pool, id)
			pid := backendPID(t, tx)

			ctx, cancel := context.WithCancel(context.Background())
			if c.timeout > 0 {
				ctx, cancel = context.WithTimeout(context.Background(), c.timeout)
			}
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
					if _, err := sp.Exec(ctx, "UPDATE orgs SET name = 'Inside' WHERE id = $1", id); err != nil {
						// Only the text of the database's error is kept, so
						// any context error that matches is InSavepoint's.
						return fmt.Errorf("%w (%v)", errRefused, err)
					}
					return nil
				})
			}()
			waitForLock(t, pool, pid, done)
			if c.timeout == 0 {
				cancel()
			}

			var err error
			select {
			case err = <-done:
			case <-time.After(30 * time.Second):
				t.Fatal("the write did not return")
			}
			if !tx.Conn().IsClosed() {
				t.Fatalf("error = %v, but the connection is open: the savepoint could be rolled back, so this is not the case under test", err)
			}
			if !errors.Is(err, c.want) || errors.Is(err, c.not) {
				t.Errorf("error = %v, want it to wrap %v only", err, c.want)
			}
			if errors.Is(err, errRefused) {
				t.Errorf("error = %v, want the write's error not matchable", err)
			}
			var leaked *pgconn.PgError
			if errors.As(err, &leaked) {
				t.Errorf("error = %v passes a database error on: %v", err, leaked)
			}
		})
	}
}

// beginInOrg starts a transaction scoped to orgID, as InOrg does, and rolls it
// back when the test ends unless it was committed.
func beginInOrg(t *testing.T, pool *pgxpool.Pool, orgID string) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// After a commit, or on a closed connection, this does nothing.
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
		t.Fatal(err)
	}
	return tx
}

// backendPID returns the PostgreSQL backend process ID of tx's connection.
func backendPID(t *testing.T, tx pgx.Tx) int32 {
	t.Helper()
	var pid int32
	if err := tx.QueryRow(context.Background(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

// waitForLock returns once backend pid waits for a lock. It fails the test if
// done delivers first, or if pid has not waited within 30 seconds.
func waitForLock(t *testing.T, pool *pgxpool.Pool, pid int32, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case err := <-done:
			t.Fatalf("the write finished (error %v) without waiting for a lock", err)
		default:
		}
		var waiting bool
		if err := pool.QueryRow(context.Background(),
			"SELECT coalesce(wait_event_type = 'Lock', false) FROM pg_stat_activity WHERE pid = $1", pid,
		).Scan(&waiting); err != nil {
			t.Fatalf("pg_stat_activity: %v", err)
		}
		if waiting {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the write never waited for a lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Against PostgreSQL: a write the database refuses undoes only itself, and
// the transaction goes on with everything done in it before.
func TestInSavepointKeepsTheTransactionUsable(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	id := newOrgID(t, pool)
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Before')", id); err != nil {
			return err
		}
		err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
			if _, err := sp.Exec(ctx, "UPDATE orgs SET name = 'Inside' WHERE id = $1", id); err != nil {
				return err
			}
			_, err := sp.Exec(ctx, "UPDATE orgs SET name = ' ' WHERE id = $1", id)
			return err
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Errorf("refused write: error = %v, want the check violation (23514)", err)
		}
		if _, err := tx.Exec(ctx, "UPDATE orgs SET name = name || ' and after' WHERE id = $1", id); err != nil {
			t.Fatalf("a statement after the refusal: %v", err)
		}
		return nil
	})
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, "SELECT name FROM orgs WHERE id = $1", id).Scan(&name); err != nil {
			return err
		}
		if name != "Before and after" {
			t.Errorf("stored name = %q, want %q: the refused savepoint undone, the rest kept", name, "Before and after")
		}
		return nil
	})
}
