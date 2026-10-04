package org

import (
	"context"
	"errors"
	"fmt"
	"testing"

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
