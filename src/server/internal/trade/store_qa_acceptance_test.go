package trade_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-58: an ID that names nothing, or is no UUID at all, reads as missing,
// the same as another organisation's row; none of them is a database error.
func TestAC58QAUnknownAndMalformedIDsAreNotFound(t *testing.T) {
	f := newFixture(t)
	unknown := testdb.NewID(t, testdb.Admin(t))
	for _, c := range []struct{ name, id string }{
		{"an unknown id", unknown},
		{"a malformed id", "not-a-uuid"},
		{"an empty id", ""},
		{"the nil UUID", "00000000-0000-0000-0000-000000000000"},
		{"an injection attempt", "' OR 1=1 --"},
	} {
		t.Run("AC-58/"+c.name+" is not found", func(t *testing.T) {
			f.in(t, func(ctx context.Context, tx pgx.Tx) error {
				if _, err := trade.Get(ctx, tx, c.id); !errors.Is(err, db.ErrNotFound) {
					t.Errorf("Get(%q) = %v, want db.ErrNotFound", c.id, err)
				}
				if _, err := trade.GetRequest(ctx, tx, c.id); !errors.Is(err, db.ErrNotFound) {
					t.Errorf("GetRequest(%q) = %v, want db.ErrNotFound", c.id, err)
				}
				l, ok, err := trade.ActiveFor(ctx, tx, c.id)
				if c.id == unknown {
					if ok || err != nil {
						t.Errorf("ActiveFor(%q) = %+v, %v, %v; want none and no error", c.id, l, ok, err)
					}
				} else if ok || !errors.Is(err, db.ErrNotFound) {
					t.Errorf("ActiveFor(%q) = %v, %v; want db.ErrNotFound", c.id, ok, err)
				}
				rs, err := trade.Requests(ctx, tx, c.id)
				if c.id == unknown {
					if len(rs) != 0 || err != nil {
						t.Errorf("Requests(%q) = %v, %v; want none and no error", c.id, rs, err)
					}
				} else if len(rs) != 0 || !errors.Is(err, db.ErrNotFound) {
					t.Errorf("Requests(%q) = %v, %v; want db.ErrNotFound", c.id, rs, err)
				}
				return nil
			})
		})
	}
}

// AC-27: a pending listing is the shift's active one too, and blocks a
// second listing; a shift never listed has none. The reads return every
// field as stored.
func TestAC27QAPendingListingIsTheActiveOne(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 11)
	unlisted := f.shift(t, f.ward, f.ann, f.morning, 12)
	var listing, picked, withdrawn string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by, on_top, reason)
			VALUES ($1, 'release', $2, 300, 'family') RETURNING id::text`, shift, f.ann.ID).Scan(&listing); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO trade_requests (listing_id, requester_id, state, reason, closed_at)
			VALUES ($1, $2, 'withdrawn', 'changed my mind', now()) RETURNING id::text`, listing, f.dee.ID).Scan(&withdrawn); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO trade_requests (listing_id, requester_id, state, created_at)
			VALUES ($1, $2, 'picked', now() + interval '1 second') RETURNING id::text`, listing, f.cat.ID).Scan(&picked); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE listings SET state = 'pending', picked_request_id = $1 WHERE id = $2", picked, listing)
		return err
	})

	t.Run("AC-27/ActiveFor finds the pending listing with its fields", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, ok, err := trade.ActiveFor(ctx, tx, shift)
			if err != nil || !ok {
				t.Fatalf("ActiveFor = %v, %v; want the pending listing", ok, err)
			}
			if l.ID != listing || l.ShiftID != shift || l.Kind != trade.KindRelease || l.ListedBy != f.ann.ID ||
				l.OnTop != 300 || l.Reason != "family" || l.State != trade.Pending || l.PickedRequestID != picked ||
				l.CreatedAt.IsZero() || !l.ClosedAt.IsZero() {
				t.Errorf("ActiveFor = %+v; want %s pending, on top 300, reason family, picked %s, not closed", l, listing, picked)
			}
			return nil
		})
	})
	t.Run("AC-27/a listing beside the pending one is refused", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'vacancy', $2)`,
				shift, f.pat.ID)
			return err
		})
		if !testdb.Violated(err, "23505", "listings_one_active") {
			t.Errorf("second listing: %v, want listings_one_active", err)
		}
	})
	t.Run("AC-27/a shift never listed has no active listing", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			if l, ok, err := trade.ActiveFor(ctx, tx, unlisted); ok || err != nil {
				t.Errorf("ActiveFor = %+v, %v, %v; want none", l, ok, err)
			}
			return nil
		})
	})
	t.Run("AC-28/Requests lists every request oldest first, closed ones too", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			rs, err := trade.Requests(ctx, tx, listing)
			if err != nil || len(rs) != 2 {
				t.Fatalf("Requests = %+v, %v; want 2", rs, err)
			}
			w, p := rs[0], rs[1]
			if w.ID != withdrawn || w.ListingID != listing || w.RequesterID != f.dee.ID || w.State != trade.RequestWithdrawn ||
				w.Reason != "changed my mind" || w.ClosedAt.IsZero() || w.State.Live() {
				t.Errorf("first = %+v; want Dee's withdrawn request, closed, with its reason", w)
			}
			if p.ID != picked || p.RequesterID != f.cat.ID || p.State != trade.RequestPicked || p.Reason != "" ||
				!p.ClosedAt.IsZero() || !p.State.Live() {
				t.Errorf("second = %+v; want Cat's picked request, open, no reason", p)
			}
			got, err := trade.GetRequest(ctx, tx, picked)
			if err != nil || got != p {
				t.Errorf("GetRequest = %+v, %v; want %+v", got, err, p)
			}
			return nil
		})
	})
}

// AC-27, AC-52: two people list one shift at the same moment. The second
// waits for the first, and once the first commits it is refused; the shift
// keeps the first listing alone.
func TestAC52QASimultaneousListingsOfOneShiftTheFirstWins(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 13)
	admin := testdb.Admin(t)
	ctx := context.Background()

	first := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	var firstID string
	if err := first.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2) RETURNING id::text`,
		shift, f.ann.ID).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	second := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	secondPID := testdb.BackendPID(t, second)
	done := make(chan error, 1)
	go func() {
		_, err := second.Exec(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'vacancy', $2)`, shift, f.pat.ID)
		done <- err
	}()
	testdb.WaitUntilWaitingOn(t, admin, secondPID, testdb.BackendPID(t, first), done)
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-52/the second of two simultaneous listings is refused", func(t *testing.T) {
		if err := <-done; !testdb.Violated(err, "23505", "listings_one_active") {
			t.Errorf("second listing: %v, want listings_one_active", err)
		}
	})
	_ = second.Rollback(ctx)
	t.Run("AC-27/the shift keeps the first listing alone", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, ok, err := trade.ActiveFor(ctx, tx, shift)
			if err != nil || !ok || l.ID != firstID || l.Kind != trade.KindRelease {
				t.Errorf("ActiveFor = %+v, %v, %v; want %s", l, ok, err, firstID)
			}
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM listings WHERE shift_id = $1", shift).Scan(&n); err != nil {
				return err
			}
			if n != 1 {
				t.Errorf("%d listings of the shift, want 1", n)
			}
			return nil
		})
	})
}
