package trade_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// listRaw commits a listing of shiftID in state open, listed by personID,
// straight into the table, and returns its ID.
func (f fixture) listRaw(t *testing.T, shiftID, personID string) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2) RETURNING id::text`,
			shiftID, personID).Scan(&id)
	})
	return id
}

// AC-27: a shift has at most one listing that is open or pending; once it
// closes, the shift may be listed again.
func TestAC27AShiftHasOneActiveListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	first := f.listRaw(t, shift, f.ann.ID)

	t.Run("AC-27/a second active listing is refused", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2)`,
				shift, f.ann.ID)
			return err
		})
		if !testdb.Violated(err, "23505", "listings_one_active") {
			t.Errorf("second listing: %v, want listings_one_active", err)
		}
	})
	t.Run("AC-27/the active listing is the shift's", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, ok, err := trade.ActiveFor(ctx, tx, shift)
			if err != nil || !ok || l.ID != first || l.State != trade.Open || l.Kind != trade.KindRelease || l.ListedBy != f.ann.ID {
				t.Errorf("ActiveFor = %+v, %v, %v; want listing %s, open", l, ok, err, first)
			}
			return nil
		})
	})
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE listings SET state = 'cancelled', closed_at = now() WHERE id = $1", first)
		return err
	})
	t.Run("AC-27/a closed listing leaves the shift free to list again", func(t *testing.T) {
		second := f.listRaw(t, shift, f.ann.ID)
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, ok, err := trade.ActiveFor(ctx, tx, shift)
			if err != nil || !ok || l.ID != second {
				t.Errorf("ActiveFor = %+v, %v, %v; want %s", l, ok, err, second)
			}
			old, err := trade.Get(ctx, tx, first)
			if err != nil || old.State != trade.Cancelled || old.ClosedAt.IsZero() {
				t.Errorf("Get(first) = %+v, %v; want it cancelled and closed", old, err)
			}
			return nil
		})
	})
}

// AC-58: another organisation's listings and requests read as missing.
func TestAC58AnotherOrganisationsListingsAreNotFound(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	listing := f.listRaw(t, shift, f.ann.ID)
	var request string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2) RETURNING id::text`,
			listing, f.cat.ID).Scan(&request)
	})
	other, err := org.CreateOrg(context.Background(), f.pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		if _, err := trade.Get(ctx, tx, listing); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Get = %v, want not found", err)
		}
		if _, err := trade.GetRequest(ctx, tx, request); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("GetRequest = %v, want not found", err)
		}
		if _, ok, err := trade.ActiveFor(ctx, tx, shift); ok || err != nil {
			t.Errorf("ActiveFor = %v, %v; want none", ok, err)
		}
		if rs, err := trade.Requests(ctx, tx, listing); len(rs) != 0 || err != nil {
			t.Errorf("Requests = %v, %v; want none", rs, err)
		}
		return nil
	})
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rs, err := trade.Requests(ctx, tx, listing)
		if err != nil || len(rs) != 1 || rs[0].ID != request || rs[0].State != trade.RequestActive || rs[0].RequesterID != f.cat.ID {
			t.Errorf("Requests = %+v, %v; want Cat's active request", rs, err)
		}
		return nil
	})
}
