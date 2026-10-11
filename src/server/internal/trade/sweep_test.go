package trade_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// state returns listing id's state.
func (f fixture) state(t *testing.T, id string) trade.State {
	t.Helper()
	var l trade.Listing
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		l, err = trade.Get(ctx, tx, id)
		return err
	})
	return l.State
}

// expireDue runs trade.ExpireDue at now in a committed transaction and
// returns how many listings it expired.
func (f fixture) expireDue(t *testing.T, now time.Time) int {
	t.Helper()
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.ExpireDue(ctx, tx, now)
		return err
	})
	return n
}

// AC-31 and AC-56: at the cutoff a listing, open or pending, expires: the
// holder keeps the shift and everyone involved is told; a vacancy with no
// request expires too, and its approvers are told.
func TestAC31AC56ListingsExpireAtTheCutoff(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	later := f.shift(t, f.ward, f.ann, f.morning, 20)
	pending, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	open, err := f.release(t, f.ann, later, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	vacancy, vacant, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-10", TypeID: f.afternoon.ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-31/before the cutoff nothing expires", func(t *testing.T) {
		if n := f.expireDue(t, at(9, 6)); n != 0 {
			t.Errorf("ExpireDue = %d, want 0", n)
		}
	})
	t.Run("AC-31/at the cutoff the pending listing and the vacancy expire", func(t *testing.T) {
		if n := f.expireDue(t, at(9, 15)); n != 2 { // the vacancy's cutoff is 15:00 on the 9th
			t.Errorf("ExpireDue = %d, want 2", n)
		}
		if f.state(t, pending.ID) != trade.Expired || f.state(t, vacancy.ID) != trade.Expired || f.state(t, open.ID) != trade.Open {
			t.Errorf("states = %s, %s, %s; want expired, expired, open",
				f.state(t, pending.ID), f.state(t, vacancy.ID), f.state(t, open.ID))
		}
		if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
			t.Errorf("holder = %s, want Ann still", holder)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			for _, id := range []string{requests[0].ID, requests[1].ID} {
				r, err := trade.GetRequest(ctx, tx, id)
				if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedExpired {
					t.Errorf("request = %+v, %v; want declined, listing_expired", r, err)
				}
			}
			return nil
		})
		for _, p := range []struct {
			name string
			told bool
		}{
			{"Ann, the holder", f.told(t, f.ann, notice.KindTradeExpired, shift)},
			{"Cat, the picked requester", f.told(t, f.cat, notice.KindTradeExpired, shift)},
			{"Dee, a requester", f.told(t, f.dee, notice.KindTradeExpired, shift)},
			{"Pat, approver of the pending trade", f.told(t, f.pat, notice.KindTradeExpired, shift)},
			{"AC-56/Pat, approver of the vacancy", f.told(t, f.pat, notice.KindTradeExpired, vacant.ID)},
		} {
			if !p.told {
				t.Errorf("%s was not told", p.name)
			}
		}
		if got := f.audited(t, shift, "listing.expired"); !slices.Equal(got, []string{"system " + trade.DeclinedExpired}) {
			t.Errorf("listing.expired = %v, want one, by Vein", got)
		}
		if got := f.audited(t, shift, "request.declined"); len(got) != 2 {
			t.Errorf("request.declined = %v, want one per live request", got)
		}
		if got := f.audited(t, vacant.ID, "listing.expired"); len(got) != 1 {
			t.Errorf("AC-56: the vacancy's listing.expired = %v, want one", got)
		}
	})
	t.Run("AC-31/a listing already expired is not expired again", func(t *testing.T) {
		if n := f.expireDue(t, at(9, 15)); n != 0 {
			t.Errorf("ExpireDue = %d, want 0", n)
		}
	})
}

// AC-31 and AC-52: the sweep and an approval of the same listing, in
// either order: the first wins. The sweep takes the organisation's lock,
// then the shift's, then the listing's, as Approve does, so neither
// deadlocks the other.
func TestAC31TheSweepRacingApprove(t *testing.T) {
	t.Run("AC-31/the approval first: the sweep leaves the trade and expires the rest", func(t *testing.T) {
		f := newFixture(t)
		shift := f.shift(t, f.ward, f.ann, f.morning, 10)
		other := f.shift(t, f.ward, f.ann, f.afternoon, 10)
		l, requests := f.picked(t, f.ann, shift, f.cat)
		rest, err := f.release(t, f.ann, other, trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		n := -1
		err = f.race(t, func(ctx context.Context, tx pgx.Tx) error {
			_, _, err := trade.Approve(ctx, tx, f.pat.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
			return err
		}, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			n, err = trade.ExpireDue(ctx, tx, at(9, 16))
			return err
		})
		if err != nil || n != 1 {
			t.Errorf("ExpireDue after the approval = %d, %v; want 1", n, err)
		}
		if f.state(t, l.ID) != trade.Approved || f.state(t, rest.ID) != trade.Expired {
			t.Errorf("states = %s, %s; want approved, expired", f.state(t, l.ID), f.state(t, rest.ID))
		}
		if holder, _ := f.holderOf(t, shift); holder != f.cat.ID {
			t.Errorf("holder = %s, want Cat", holder)
		}
	})
	t.Run("AC-31/the sweep first: the approval finds the listing expired", func(t *testing.T) {
		f := newFixture(t)
		shift := f.shift(t, f.ward, f.ann, f.morning, 10)
		l, requests := f.picked(t, f.ann, shift, f.cat)
		err := f.race(t, func(ctx context.Context, tx pgx.Tx) error {
			n, err := trade.ExpireDue(ctx, tx, at(9, 8))
			if err == nil && n != 1 {
				t.Errorf("ExpireDue = %d, want 1", n)
			}
			return err
		}, func(ctx context.Context, tx pgx.Tx) error {
			_, _, err := trade.Approve(ctx, tx, f.pat.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
			return err
		})
		if !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Approve after the sweep = %v, want ErrAlreadyDecided", err)
		}
		if f.state(t, l.ID) != trade.Expired {
			t.Errorf("state = %s, want expired", f.state(t, l.ID))
		}
		if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
			t.Errorf("holder = %s, want Ann still", holder)
		}
	})
}

// AC-31 and AC-52: a listing a decision expired between the sweep's read
// and its lock is already decided: the sweep skips it, without expiring
// it twice, and carries on with the rest of the organisation's listings.
func TestAC31TheSweepSkipsAListingADecisionExpiredFirst(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	other := f.shift(t, f.ward, f.ann, f.afternoon, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	rest, err := f.release(t, f.ann, other, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	n := -1
	err = f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		// Reject locks the shift, not the organisation, and at the cutoff
		// expires the listing itself (AC-55).
		if _, err := trade.Reject(ctx, tx, f.pat.ID, l.ID, requests[0].ID, "", at(9, 16)); !errors.Is(err, trade.ErrExpired) {
			t.Fatalf("Reject = %v, want ErrExpired", err)
		}
		return nil
	}, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.ExpireDue(ctx, tx, at(9, 16))
		return err
	})
	if err != nil || n != 1 {
		t.Errorf("ExpireDue = %d, %v; want 1", n, err)
	}
	if f.state(t, l.ID) != trade.Expired || f.state(t, rest.ID) != trade.Expired {
		t.Errorf("states = %s, %s; want expired, expired", f.state(t, l.ID), f.state(t, rest.ID))
	}
	if got := f.audited(t, shift, "listing.expired"); len(got) != 1 {
		t.Errorf("listing.expired = %v, want one", got)
	}
}

// AC-31: the sweep does not wait for a listing another transaction holds:
// it skips it, which that transaction settles or the next sweep expires.
func TestAC31TheSweepSkipsAListingAnotherTransactionHolds(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	other := f.shift(t, f.ward, f.ann, f.afternoon, 10)
	held, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	rest, err := f.release(t, f.ann, other, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := tx1.Exec(ctx, "SELECT 1 FROM listings WHERE id = $1 FOR UPDATE", held.ID); err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		// A wait would fail here, not hang the test.
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
			return err
		}
		n, err := trade.ExpireDue(ctx, tx, at(9, 16))
		if err != nil || n != 1 {
			t.Errorf("ExpireDue = %d, %v; want 1", n, err)
		}
		return nil
	})
	if err := tx1.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if f.state(t, held.ID) != trade.Open || f.state(t, rest.ID) != trade.Expired {
		t.Errorf("states = %s, %s; want open, expired", f.state(t, held.ID), f.state(t, rest.ID))
	}
	if n := f.expireDue(t, at(9, 16)); n != 1 || f.state(t, held.ID) != trade.Expired {
		t.Errorf("the next sweep = %d, state %s; want 1, expired", n, f.state(t, held.ID))
	}
}

// AC-31: the sweep finds the organisations with due listings, though
// row-level security hides them, and expires each one's in its own
// transaction; the server runs it every minute.
func TestAC31TheSweepExpiresEveryOrganisationsListings(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	quiet, err := org.CreateOrg(context.Background(), f.pool, "Quiet")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	t.Run("AC-31/only organisations with a due listing are swept", func(t *testing.T) {
		ids, err := trade.DueOrgs(ctx, f.pool, at(9, 8))
		if err != nil || !slices.Contains(ids, f.org.ID) || slices.Contains(ids, quiet.ID) {
			t.Errorf("DueOrgs = %v, %v; want the hospital's, not Quiet's", ids, err)
		}
		if ids, err := trade.DueOrgs(ctx, f.pool, at(1, 0)); err != nil || slices.Contains(ids, f.org.ID) {
			t.Errorf("DueOrgs before the cutoff = %v, %v", ids, err)
		}
	})
	t.Run("AC-31/the sweeper expires the listing and stops with its context", func(t *testing.T) {
		run, stop := context.WithCancel(ctx)
		wait := trade.StartSweeper(run, f.pool, 10*time.Millisecond, func() time.Time { return at(9, 8) },
			slog.New(slog.NewTextHandler(io.Discard, nil)))
		deadline := time.Now().Add(5 * time.Second)
		for f.state(t, l.ID) != trade.Expired && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		stop()
		wait()
		if got := f.state(t, l.ID); got != trade.Expired {
			t.Errorf("state = %s, want expired", got)
		}
	})
}
