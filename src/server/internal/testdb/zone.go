package testdb

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

// PlantTimeZone stores zone as organisation orgID's time zone, as one
// written before migration 0026, or dropped by a later tz database, would
// be stored (AC-66): as the schema owner, with the trigger that refuses
// such a zone switched off for that one transaction, which needs the owner
// to be a superuser, as compose.yaml's is. The organisation goes back to
// Asia/Bangkok when the test ends.
func PlantTimeZone(t *testing.T, orgID, zone string) {
	t.Helper()
	ctx := context.Background()
	admin := Admin(t)
	set := func(zone string, planted bool) error {
		return pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
			if planted {
				if _, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica"); err != nil {
					return err
				}
			}
			_, err := tx.Exec(ctx, "UPDATE orgs SET time_zone = $2 WHERE id = $1", orgID, zone)
			return err
		})
	}
	if err := set(zone, true); err != nil {
		t.Fatalf("plant time zone %q: %v", zone, err)
	}
	t.Cleanup(func() {
		if err := set("Asia/Bangkok", false); err != nil {
			t.Errorf("restore time zone: %v", err)
		}
	})
}
