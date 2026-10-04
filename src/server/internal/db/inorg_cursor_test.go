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
// transaction keeps that organisation's rows after the transaction ends. On a
// pool with one connection, the next InOrg would run on the same session, so
// InOrg refuses to start while such a cursor is open.
func TestAC58InOrgRefusesAConnectionHoldingACursor(t *testing.T) {
	ctx := context.Background()
	cfg := testdb.New(t).Config()
	cfg.MaxConns = 1
	single, err := db.OpenAppConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(single.Close)

	orgA, orgB := testdb.NewID(t, single), testdb.NewID(t, single)
	testdb.InOrg(t, single, orgA, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgA); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DECLARE leak CURSOR WITH HOLD FOR SELECT id::text FROM orgs")
		return err
	})

	// The premise: with no organisation set, the held cursor still hands out
	// organisation A's row, which row-level security now hides.
	var leaked string
	if err := single.QueryRow(ctx, "FETCH NEXT FROM leak").Scan(&leaked); err != nil || leaked != orgA {
		t.Fatalf("premise: FETCH from the held cursor = %q (error %v), want organisation A's row %s", leaked, err, orgA)
	}

	ran := false
	err = db.InOrg(ctx, single, orgB, func(pgx.Tx) error { ran = true; return nil })
	if !errors.Is(err, db.ErrOpenCursor) || ran {
		t.Fatalf("InOrg on a connection holding a cursor = %v (fn ran: %v), want ErrOpenCursor before fn", err, ran)
	}

	if _, err := single.Exec(ctx, "CLOSE leak"); err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, single, orgB, func(pgx.Tx) error { return nil })
}
