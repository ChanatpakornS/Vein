package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// Migration 0005 makes units_id_immutable compare with IS DISTINCT FROM, so
// its refusal does not rest on units.id being NOT NULL: a BEFORE row trigger
// runs ahead of the NOT NULL check, and with <> an ID set to NULL would pass
// the trigger and meet only the column's constraint.
func TestUnitsIDImmutableRefusesANullID(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	orgID := createOrg(t, app, "Hospital")
	err := inOrgRolledBack(t, app, orgID, func(tx pgx.Tx) error {
		var root string
		if err := tx.QueryRow(ctx,
			"INSERT INTO units (name, is_trading_boundary) VALUES ('Hospital', true) RETURNING id::text",
		).Scan(&root); err != nil {
			t.Fatalf("premise: insert the root unit: %v", err)
		}
		_, err := tx.Exec(ctx, "UPDATE units SET id = NULL WHERE id = $1", root)
		return err
	})
	if sqlState(err) != stateCheck || !db.ConstraintViolated(err, "units_id_immutable") {
		t.Errorf("set a unit's ID to NULL: error = %v, want a check violation (23514) of units_id_immutable", err)
	}
}
