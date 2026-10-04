package db_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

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
	t.Run("after a failed rollback no error of the write's is matchable", func(t *testing.T) {
		pgErr := &pgconn.PgError{Severity: "ERROR", Code: "23505", ConstraintName: "units_sibling_name_unique", Message: "duplicate key"}
		writeErrs := []error{
			errWrite, names.ErrEmpty, names.ErrInvalid, db.ErrNotFound, pgx.ErrNoRows, pgErr,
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
