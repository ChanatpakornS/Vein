package people

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// writeError turns every constraint of persons and memberships that Create or
// AddSecondary can run into into the package's error for it, and passes
// nothing of the database's error on: its detail repeats the row's values,
// such as a staff ID. Most of these constraints back a check made before the
// write, so no test through the database can reach them; this test builds the
// errors.
func TestWriteErrorMapsConstraintsToTheirErrors(t *testing.T) {
	tests := []struct {
		constraint, code string
		want             []error
	}{
		{"persons_staff_id_unique", "23505", []error{ErrDuplicateStaffID}},
		{"persons_staff_id_key_unique", "23505", []error{ErrDuplicateStaffID}},
		{"persons_rank_in_track", "23503", []error{ErrRankNotInTrack}},
		{"persons_track_fk", "23503", []error{db.ErrNotFound}},
		{"memberships_person_fk", "23503", []error{db.ErrNotFound}},
		{"memberships_unit_fk", "23503", []error{db.ErrNotFound}},
		{"memberships_pkey", "23505", []error{ErrAlreadyMember}},
		{"persons_org_id_fkey", "23503", []error{db.ErrNotFound}},
		{"memberships_org_id_fkey", "23503", []error{db.ErrNotFound}},
		{"persons_name_check", "23514", []error{ErrMissingField, ErrEmptyName}},
		{"persons_name_length", "23514", []error{ErrInvalidName}},
		{"persons_staff_id_check", "23514", []error{ErrMissingField}},
		{"persons_staff_id_length", "23514", []error{ErrInvalidStaffID}},
		{"persons_staff_id_one_word", "23514", []error{ErrInvalidStaffID}},
	}
	all := []error{ErrMissingField, ErrEmptyName, ErrInvalidName, ErrInvalidStaffID, ErrDuplicateStaffID,
		ErrRankNotInTrack, ErrAlreadyMember, db.ErrNotFound}
	for _, tt := range tests {
		t.Run(tt.constraint, func(t *testing.T) {
			pgErr := &pgconn.PgError{
				Code: tt.code, ConstraintName: tt.constraint,
				Message: "refused", Detail: "Key (org_id, staff_id)=(o, SECRET-ID) already exists.",
			}
			got := writeError(fmt.Errorf("exec: %w", pgErr))
			for _, want := range all {
				if wanted := contains(tt.want, want); errors.Is(got, want) != wanted {
					t.Errorf("writeError = %v; wraps %v = %v, want %v", got, want, !wanted, wanted)
				}
			}
			var leaked *pgconn.PgError
			if errors.As(got, &leaked) {
				t.Errorf("writeError passes the database's error on: %v", leaked)
			}
		})
	}

	t.Run("any other error is returned as itself", func(t *testing.T) {
		others := []error{
			// Neither Create nor AddSecondary can break these, so they are not
			// mapped.
			&pgconn.PgError{Code: "23505", ConstraintName: "memberships_one_home"},
			&pgconn.PgError{Code: "23514", ConstraintName: "persons_id_immutable"},
			&pgconn.PgError{Code: "23514", ConstraintName: "persons_home_required"},
			&pgconn.PgError{Code: "42501", Message: "new row violates row-level security policy"},
			&pgconn.PgError{Code: "40001", Message: "could not serialize access due to concurrent update"},
			fmt.Errorf("query: %w", context.Canceled),
		}
		for _, err := range others {
			if got := writeError(err); got != err {
				t.Errorf("writeError(%v) = %v, want the error itself", err, got)
			}
		}
	})
}

func contains(errs []error, err error) bool {
	for _, e := range errs {
		if e == err {
			return true
		}
	}
	return false
}
