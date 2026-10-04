package org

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
)

// unitWriteError turns every constraint of the units table that a unit edit
// can run into into the package's error for it, and passes nothing of the
// database's error on: its detail repeats the row's values, such as the name.
// Most of these constraints are already checked in Go before the write, so no
// test through the database can reach them; this test builds the errors.
func TestUnitWriteErrorMapsConstraintsToTheirErrors(t *testing.T) {
	tests := []struct {
		constraint, code string
		want             error
	}{
		{"units_sibling_name_unique", "23505", ErrDuplicateName},
		{"units_root_is_boundary", "23514", ErrRootBoundary},
		{"units_keep_root", "23514", ErrMoveRoot},
		{"units_not_own_parent", "23514", ErrCycle},
		{"units_parent_fk", "23503", db.ErrNotFound},
		{"units_name_check", "23514", ErrEmptyName},
		{"units_name_length", "23514", ErrInvalidName},
	}
	for _, tt := range tests {
		t.Run(tt.constraint, func(t *testing.T) {
			pgErr := &pgconn.PgError{
				Code: tt.code, ConstraintName: tt.constraint,
				Message: "refused", Detail: "Key (org_id, parent_id, name)=(o, p, Secret Ward) already exists.",
			}
			got := unitWriteError(fmt.Errorf("exec: %w", pgErr))
			if got != tt.want {
				t.Errorf("unitWriteError = %v, want exactly %v", got, tt.want)
			}
			var leaked *pgconn.PgError
			if errors.As(got, &leaked) {
				t.Errorf("unitWriteError passes the database's error on: %v", leaked)
			}
		})
	}

	t.Run("any other error is returned as itself", func(t *testing.T) {
		others := []error{
			// No edit writes units.id, so the trigger that keeps it is not mapped.
			&pgconn.PgError{Code: "23514", ConstraintName: "units_id_immutable"},
			&pgconn.PgError{Code: "23503", ConstraintName: "units_org_id_fkey"},
			&pgconn.PgError{Code: "42501", Message: "new row violates row-level security policy"},
			&pgconn.PgError{Code: "40001", Message: "could not serialize access due to concurrent update"},
			fmt.Errorf("query: %w", context.Canceled),
		}
		for _, err := range others {
			if got := unitWriteError(err); got != err {
				t.Errorf("unitWriteError(%v) = %v, want the error itself", err, got)
			}
		}
	})
}

// savepointTx is a pgx.Tx whose Begin, Commit and Rollback fail as set, and
// which records each call. Its other methods are the nil embedded interface's,
// so inSavepoint calling one panics.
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

// inSavepoint releases the savepoint after a write that succeeds, and rolls it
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
			err := inSavepoint(context.Background(), tx, func(sp pgx.Tx) error {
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
	// so no error the edits branch on may still match: a caller would read a
	// failed transaction as a clean refusal or a missing unit. The write's
	// error stays in the message, as text.
	t.Run("after a failed rollback no error of the write's is matchable", func(t *testing.T) {
		pgErr := &pgconn.PgError{Severity: "ERROR", Code: "23505", ConstraintName: "units_sibling_name_unique", Message: "duplicate key"}
		writeErrs := []error{
			ErrDuplicateName, ErrRootBoundary, ErrMoveRoot, ErrCycle, ErrEmptyName, ErrInvalidName,
			db.ErrNotFound, pgx.ErrNoRows, pgErr,
		}
		for _, writeErr := range writeErrs {
			var calls []string
			tx := &savepointTx{rollbackErr: errRollback, calls: &calls}
			err := inSavepoint(context.Background(), tx, func(pgx.Tx) error {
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
