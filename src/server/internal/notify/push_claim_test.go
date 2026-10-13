package notify_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-47 (D4): a push claims at most a batch, whatever plan the database
// picks. On a small table PostgreSQL may run the claim's LIMIT query again
// for each row it updates; each run skips the rows the update has already
// locked, so without the claim evaluated once the batch grew by one. The
// settings below force that plan.
func TestAC47AClaimTakesOneBatchUnderAnyPlan(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	for range notify.Batch + 1 {
		f.tell(t, notice.KindTradeApproved, f.ann)
	}
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		for _, off := range []string{"hashjoin", "mergejoin", "material", "memoize", "hashagg", "sort"} {
			if _, err := tx.Exec(ctx, "SET LOCAL enable_"+off+" = off"); err != nil {
				return err
			}
		}
		ids, err := notify.Claim(ctx, tx, appURL, time.Now().Add(time.Minute))
		if err != nil {
			return err
		}
		if len(ids) != notify.Batch {
			t.Errorf("AC-47: claimed %d notices, want %d", len(ids), notify.Batch)
		}
		var sending int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE push_state = $1",
			notice.PushSending).Scan(&sending); err != nil {
			return err
		}
		if sending != notify.Batch {
			t.Errorf("AC-47: %d notices sending, want %d", sending, notify.Batch)
		}
		return nil
	})
}
