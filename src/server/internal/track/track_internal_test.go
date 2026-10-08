package track

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// writeError turns every constraint of tracks and ranks that Create can run
// into into the package's error for it, and passes nothing of the database's
// error on: its detail repeats the row's values, such as a name. Create
// checks most of them in Go before writing, so no test through the database
// reaches them; this test builds the errors.
func TestWriteErrorMapsConstraintsToTheirErrors(t *testing.T) {
	tests := []struct {
		constraint, code string
		want             error
	}{
		{"tracks_name_unique", "23505", ErrDuplicateName},
		{"tracks_name_check", "23514", ErrEmptyName},
		{"tracks_name_length", "23514", ErrInvalidName},
		{"tracks_org_id_fkey", "23503", db.ErrNotFound},
		{"ranks_name_unique", "23505", ErrDuplicateRank},
		{"ranks_name_check", "23514", ErrEmptyName},
		{"ranks_name_length", "23514", ErrInvalidName},
	}
	for _, tt := range tests {
		t.Run(tt.constraint, func(t *testing.T) {
			pgErr := &pgconn.PgError{
				Code: tt.code, ConstraintName: tt.constraint,
				Message: "refused", Detail: "Key (org_id, track_id, name)=(o, t, Secret Rank) already exists.",
			}
			got := writeError(fmt.Errorf("exec: %w", pgErr))
			if !errors.Is(got, tt.want) {
				t.Errorf("writeError = %v, want %v", got, tt.want)
			}
			var leaked *pgconn.PgError
			if errors.As(got, &leaked) {
				t.Errorf("writeError passes the database's error on: %v", leaked)
			}
		})
	}

	// Create cannot reach these: it writes one rank per level, from
	// eligibility.LowestRankLevel upward, into a track it has just written,
	// under an organisation whose row the first write's foreign-key check has
	// locked, with IDs PostgreSQL generates. Should one fire, the failure is
	// reported as itself, never as a refusal.
	t.Run("any other error is returned as itself", func(t *testing.T) {
		others := []error{
			&pgconn.PgError{Code: "23505", ConstraintName: "ranks_level_unique"},
			&pgconn.PgError{Code: "23514", ConstraintName: "ranks_level_check"},
			&pgconn.PgError{Code: "23503", ConstraintName: "ranks_track_fk"},
			&pgconn.PgError{Code: "23503", ConstraintName: "ranks_org_id_fkey"},
			&pgconn.PgError{Code: "23505", ConstraintName: "tracks_pkey"},
			&pgconn.PgError{Code: "23514", ConstraintName: "ranks_track_immutable"},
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
