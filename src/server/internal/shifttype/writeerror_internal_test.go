package shifttype

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// AC-04: a value the table's checks refuse maps to the error the Go checks
// return for it, so a write that slips past them still answers 422.
func TestAC04WriteErrorMapsTheTablesChecks(t *testing.T) {
	for _, c := range []struct {
		constraint string
		want       error
	}{
		{"shift_types_colour_format", ErrInvalidColour},
		{"shift_types_start_check", ErrInvalidStart},
		{"shift_types_length_check", ErrInvalidLength},
		{"shift_types_code_check", ErrInvalidCode},
		{"shift_types_code_length", ErrInvalidCode},
	} {
		t.Run("AC-04/"+c.constraint, func(t *testing.T) {
			err := writeError(&pgconn.PgError{Code: "23514", ConstraintName: c.constraint})
			if !errors.Is(err, c.want) {
				t.Errorf("writeError(%s) = %v, want %v", c.constraint, err, c.want)
			}
		})
	}
}
