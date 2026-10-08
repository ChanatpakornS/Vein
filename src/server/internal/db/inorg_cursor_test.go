package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): a cursor declared WITH HOLD in one organisation's
// transaction keeps that organisation's rows after the transaction ends. An
// AppPool destroys a connection released with one (see
// TestAC58ThePoolDestroysAConnectionLeftWithSessionState). Should such a
// connection reach InOrg anyway, InOrg refuses to scope a transaction on it,
// and closes the cursor, so the connection is clean for the next caller.
//
// Each pool here has one connection and no release check, so the cursor
// stays on the connection InOrg gets.
func TestAC58InOrgRefusesAndClosesACursorHeldOnItsConnection(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	tests := []struct {
		name string
		hide string // run before the cursor is declared, in the same transaction
	}{
		{name: "AC-58/a cursor declared WITH HOLD"},
		// The session's temporary schema comes first on a search_path that
		// names it first, even before pg_catalog.
		{name: "AC-58/a cursor declared WITH HOLD behind a temporary view named pg_cursors",
			hide: `SET search_path = pg_temp, pg_catalog, public;
				CREATE TEMP VIEW pg_cursors AS SELECT false AS is_holdable WHERE false;`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := app.Config()
			cfg.MaxConns = 1
			single, err := db.OpenAppConfigWithoutReleaseCheck(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer single.Close()

			// Only organisation A gets a row, which the test deletes.
			orgA, orgB := testdb.NewID(t, single), testdb.NewID(t, single)
			deleteOrgWhenDone(t, admin, orgA)
			var leftPID int32
			testdb.InOrg(t, single, orgA, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, "INSERT INTO public.orgs (id, name) VALUES ($1, 'A')", orgA); err != nil {
					return err
				}
				leftPID = testdb.BackendPID(t, tx)
				if tc.hide != "" {
					if _, err := tx.Exec(ctx, tc.hide); err != nil {
						return err
					}
				}
				_, err := tx.Exec(ctx, "DECLARE leak CURSOR WITH HOLD FOR SELECT id::text FROM public.orgs")
				return err
			})

			// The premise: with no organisation set, the held cursor still
			// hands out organisation A's row, which row-level security now
			// hides.
			var leaked string
			if err := single.QueryRow(ctx, "FETCH NEXT FROM leak").Scan(&leaked); err != nil || leaked != orgA {
				t.Fatalf("premise: FETCH from the held cursor = %q (error %v), want organisation A's row %s", leaked, err, orgA)
			}

			ran := false
			err = db.InOrg(ctx, single, orgB, func(pgx.Tx) error { ran = true; return nil })
			if !errors.Is(err, db.ErrOpenCursor) || ran {
				t.Fatalf("InOrg on a connection holding a cursor = %v (fn ran: %v), want ErrOpenCursor before fn", err, ran)
			}

			var pid int32
			var cursors int
			if err := single.QueryRow(ctx,
				"SELECT pg_backend_pid(), (SELECT count(*) FROM pg_catalog.pg_cursors WHERE is_holdable)::int",
			).Scan(&pid, &cursors); err != nil {
				t.Fatal(err)
			}
			if pid != leftPID {
				t.Fatalf("premise: the pool's connection is now backend %d, want %d, the one the cursor was left on", pid, leftPID)
			}
			if cursors != 0 {
				t.Errorf("after InOrg refused it, the connection holds %d cursor(s) declared WITH HOLD; want them closed", cursors)
			}
			// No one closed the cursor but InOrg, and the next InOrg runs.
			testdb.InOrg(t, single, orgB, func(pgx.Tx) error { return nil })
		})
	}
}
