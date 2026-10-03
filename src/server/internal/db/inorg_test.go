package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestInOrgRejectsAnInvalidOrganisationID(t *testing.T) {
	pool := testdb.New(t)
	const valid = "0f8fad5b-d9cb-469f-a165-70867728950e"
	tests := []struct {
		name  string
		orgID string
	}{
		{"empty", ""},
		{"blank", "   "},
		{"not a UUID", "not-a-uuid"},
		{"SQL text", "x' OR '1'='1"},
		{"padded with spaces", " " + valid + " "},
		{"without hyphens", strings.ReplaceAll(valid, "-", "")},
		{"in braces", "{" + valid + "}"},
		{"hyphen out of place", "0f8fad5bd-9cb-469f-a165-70867728950e"},
		{"non-hex digit", "0f8fad5b-d9cb-469f-a165-70867728950g"},
		{"too long", valid + "0"},
		{"the nil UUID", "00000000-0000-0000-0000-000000000000"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ran := false
			err := db.InOrg(context.Background(), pool, tc.orgID, func(pgx.Tx) error {
				ran = true
				return nil
			})
			if ran {
				t.Error("fn ran without a valid organisation")
			}
			if !errors.Is(err, db.ErrInvalidOrgID) {
				t.Errorf("error = %v, want ErrInvalidOrgID", err)
			}
			// The ID may be any caller-supplied text, so the error must not echo it.
			if strings.TrimSpace(tc.orgID) != "" && err != nil && strings.Contains(err.Error(), strings.TrimSpace(tc.orgID)) {
				t.Errorf("error %q echoes the organisation ID", err)
			}
		})
	}
}

func TestInOrgAcceptsAnUpperCaseUUID(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	id := newOrgID(t, pool)
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
		return err
	})

	testdb.InOrg(t, pool, strings.ToUpper(id), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id::text FROM orgs")
		if err != nil {
			return err
		}
		visible, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(visible) != 1 || visible[0] != id {
			t.Errorf("visible orgs = %v, want only %s", visible, id)
		}
		return nil
	})
}

func TestInOrgRollsBackWhenFnFails(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	id := newOrgID(t, pool)
	errFn := errors.New("fn failed")

	err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id); err != nil {
			return err
		}
		return errFn
	})
	if !errors.Is(err, errFn) {
		t.Errorf("error = %v, want fn's error", err)
	}
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM orgs").Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("orgs after a failed fn = %d, want 0 (rolled back)", n)
		}
		return nil
	})
}

// AC-58: the pool hands the same connection to the next caller, so the
// organisation InOrg sets must end with its transaction, whether it commits
// or rolls back.
func TestAC58InOrgScopeEndsWithTheTransaction(t *testing.T) {
	ctx := context.Background()
	cfg := testdb.New(t).Config()
	cfg.MaxConns = 1 // every call below gets the same connection
	single, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(single.Close)

	id := newOrgID(t, single)
	testdb.InOrg(t, single, id, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
		return err
	})

	tests := []struct {
		name  string
		fnErr error
	}{
		{"AC-58/after a commit the reused connection sees no tenant row", nil},
		{"AC-58/after a rollback the reused connection sees no tenant row", errors.New("roll back")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var insidePID int32
			err := db.InOrg(ctx, single, id, func(tx pgx.Tx) error {
				var n int
				if err := tx.QueryRow(ctx, "SELECT pg_backend_pid(), count(*) FROM orgs").Scan(&insidePID, &n); err != nil {
					return err
				}
				if n != 1 {
					t.Errorf("orgs visible inside InOrg = %d, want 1", n)
				}
				return tc.fnErr
			})
			if !errors.Is(err, tc.fnErr) {
				t.Fatalf("InOrg error = %v, want %v", err, tc.fnErr)
			}

			var outsidePID int32
			var n int
			var current *string
			if err := single.QueryRow(ctx,
				"SELECT pg_backend_pid(), count(*), current_org_id()::text FROM orgs",
			).Scan(&outsidePID, &n, &current); err != nil {
				t.Fatal(err)
			}
			if outsidePID != insidePID {
				t.Fatalf("connection not reused (pid %d, then %d), so this test proves nothing", insidePID, outsidePID)
			}
			if n != 0 || current != nil {
				t.Errorf("after InOrg: orgs visible = %d, current_org_id = %v; want 0 and NULL", n, current)
			}
		})
	}
}
