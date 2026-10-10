package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaCountTold returns how many notices of kind about shiftID person p has.
func (f fixture) qaCountTold(t *testing.T, p people.Person, kind notice.Kind, shiftID string) int {
	t.Helper()
	n := 0
	for _, x := range f.notices(t, p) {
		if x.Kind == kind && x.ShiftID == shiftID {
			n++
		}
	}
	return n
}

// qaActive returns shiftID's active listing, if any.
func (f fixture) qaActive(t *testing.T, shiftID string) (trade.Listing, bool) {
	t.Helper()
	var l trade.Listing
	var ok bool
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		l, ok, err = trade.ActiveFor(ctx, tx, shiftID)
		return err
	})
	return l, ok
}

// AC-26 and AC-58: a shift of another organisation, or one that names
// nothing, reads as missing, and nothing is listed.
func TestAC26QAAnotherOrganisationsShiftIsNotFound(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	other, err := org.CreateOrg(context.Background(), f.pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-26/another organisation's shift is not found", func(t *testing.T) {
		testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
			if _, err := trade.Release(context.Background(), tx, f.ann.ID, shift, trade.Offer{}, at(1, 0)); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Release = %v, want db.ErrNotFound", err)
			}
			return nil
		})
		if l, ok := f.qaActive(t, shift); ok {
			t.Errorf("listing %+v was created through another organisation", l)
		}
	})
	t.Run("AC-26/an unknown shift UUID is not found", func(t *testing.T) {
		unknown := testdb.NewID(t, testdb.Admin(t))
		if _, err := f.release(t, f.ann, unknown, trade.Offer{}, at(1, 0)); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Release = %v, want db.ErrNotFound", err)
		}
	})
}

// AC-26: the cutoff is the organisation's setting, not a fixed 24 hours.
func TestAC26QACutoffIsTheOrganisationsSetting(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 12) // 07:00 on the 12th
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := org.GetSettings(ctx, tx)
		if err != nil {
			return err
		}
		s.TradeCutoffHours = 48
		return org.UpdateSettings(ctx, tx, s)
	})
	t.Run("AC-26/exactly a 48-hour cutoff before the start is too late", func(t *testing.T) {
		if _, err := f.release(t, f.ann, shift, trade.Offer{}, at(10, 7)); !errors.Is(err, trade.ErrCutoffPassed) {
			t.Errorf("Release = %v, want ErrCutoffPassed", err)
		}
	})
	t.Run("AC-26/25 hours before is too late under a 48-hour cutoff", func(t *testing.T) {
		if _, err := f.release(t, f.ann, shift, trade.Offer{}, at(11, 6)); !errors.Is(err, trade.ErrCutoffPassed) {
			t.Errorf("Release = %v, want ErrCutoffPassed", err)
		}
	})
	t.Run("AC-26/a minute more than a 48-hour cutoff is in time", func(t *testing.T) {
		if l, err := f.release(t, f.ann, shift, trade.Offer{}, at(10, 7).Add(-time.Minute)); err != nil || l.State != trade.Open {
			t.Errorf("Release = %+v, %v; want an open listing", l, err)
		}
	})
}

// AC-26: a refused release lists nothing and records nothing; with the
// on-top field off, no on-top amount is still a release.
func TestAC26QARefusedReleaseLeavesNoTrace(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.setRule(t, rules.Row{UnitID: f.ward.ID, Rule: rules.OnTop, Setting: rules.Setting{On: false}})
	f.setRule(t, rules.Row{UnitID: f.ward.ID, Rule: rules.Reason, Setting: rules.Setting{On: true}})
	for _, c := range []struct {
		name  string
		offer trade.Offer
		want  error
	}{
		{"AC-26/an on-top amount where the field is off lists nothing", trade.Offer{OnTop: 100, Reason: "sick"}, trade.ErrOnTopOff},
		{"AC-26/a missing required reason lists nothing", trade.Offer{}, trade.ErrReasonRequired},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := f.release(t, f.ann, shift, c.offer, at(1, 0)); !errors.Is(err, c.want) {
				t.Errorf("Release = %v, want %v", err, c.want)
			}
			if l, ok := f.qaActive(t, shift); ok {
				t.Errorf("refused release left listing %+v", l)
			}
			if got := f.actions(t, shift); len(got) != 0 {
				t.Errorf("refused release recorded %v", got)
			}
		})
	}
	t.Run("AC-26/an on-top amount of 0 where the field is off is listed without one", func(t *testing.T) {
		l, err := f.release(t, f.ann, shift, trade.Offer{OnTop: 0, Reason: "sick"}, at(1, 0))
		if err != nil || l.State != trade.Open || l.OnTop != 0 || l.Reason != "sick" {
			t.Errorf("Release = %+v, %v; want an open listing, no on-top, reason sick", l, err)
		}
	})
}

// AC-27: a shift whose listing is pending cannot be listed again, by its
// holder or anyone else.
func TestAC27QAPendingListingBlocksAnotherRelease(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	pending := f.tradeRaw(t, shift, f.cat.ID, trade.KindRelease, trade.Pending)
	t.Run("AC-27/the holder cannot list a shift with a pending listing", func(t *testing.T) {
		if _, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0)); !errors.Is(err, trade.ErrAlreadyListed) {
			t.Errorf("Release = %v, want ErrAlreadyListed", err)
		}
	})
	t.Run("AC-27/anyone else is refused too", func(t *testing.T) {
		for _, p := range []people.Person{f.cat, f.pat} {
			if _, err := f.release(t, p, shift, trade.Offer{}, at(1, 0)); err == nil {
				t.Errorf("Release by %s succeeded on a listed shift", p.Name)
			}
		}
	})
	t.Run("AC-27/the pending listing is still the active one", func(t *testing.T) {
		if l, ok := f.qaActive(t, shift); !ok || l.ID != pending || l.State != trade.Pending {
			t.Errorf("ActiveFor = %+v, %v; want the pending listing %s", l, ok, pending)
		}
	})
}

// AC-27 and AC-52: of two releases of one shift at once, the second waits
// for the first and is refused once it commits.
func TestAC27QAConcurrentReleasesListOnce(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	admin := testdb.Admin(t)
	ctx := context.Background()

	first := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	firstListing, err := trade.Release(ctx, first, f.ann.ID, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	second := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	secondPID := testdb.BackendPID(t, second)
	done := make(chan error, 1)
	go func() {
		_, err := trade.Release(ctx, second, f.ann.ID, shift, trade.Offer{}, at(1, 0))
		done <- err
	}()
	testdb.WaitUntilWaitingOn(t, admin, secondPID, testdb.BackendPID(t, first), done)
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-27/the second of two releases at once is refused", func(t *testing.T) {
		if err := <-done; !errors.Is(err, trade.ErrAlreadyListed) {
			t.Errorf("second Release = %v, want ErrAlreadyListed", err)
		}
		var one int
		if err := second.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
			t.Errorf("second transaction unusable after the refusal: %v", err)
		}
	})
	_ = second.Rollback(ctx)
	t.Run("AC-27/the shift keeps the first listing alone", func(t *testing.T) {
		if l, ok := f.qaActive(t, shift); !ok || l.ID != firstListing.ID {
			t.Errorf("ActiveFor = %+v, %v; want %s", l, ok, firstListing.ID)
		}
	})
}

// AC-30: cancelling declines only the live requests and tells each active
// person involved once; a closed request and an inactive person are left
// alone.
func TestAC30QACancelDeclinesOnlyLiveRequests(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	catReq := f.requestRaw(t, l.ID, f.cat.ID)
	deeReq := f.requestRaw(t, l.ID, f.dee.ID)
	eveReq := f.requestRaw(t, l.ID, f.eve.ID)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE trade_requests SET state = 'withdrawn', closed_at = $2 WHERE id = $1`,
			eveReq, at(1, 12)); err != nil {
			return err
		}
		_, err := people.SetActive(ctx, tx, f.dee.ID, false)
		return err
	})
	if _, err := f.cancel(t, f.ann, l.ID); err != nil {
		t.Fatalf("Cancel = %v", err)
	}
	states := map[string]trade.Request{}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rs, err := trade.Requests(ctx, tx, l.ID)
		for _, r := range rs {
			states[r.ID] = r
		}
		return err
	})
	t.Run("AC-30/a withdrawn request stays withdrawn", func(t *testing.T) {
		if r := states[eveReq]; r.State != trade.RequestWithdrawn || !r.ClosedAt.Equal(at(1, 12)) {
			t.Errorf("Eve's request = %+v, want withdrawn at its own time", r)
		}
	})
	t.Run("AC-30/an inactive requester's live request is declined", func(t *testing.T) {
		if r := states[deeReq]; r.State != trade.RequestDeclined || r.Reason != "listing_cancelled" {
			t.Errorf("Dee's request = %+v, want declined", r)
		}
	})
	t.Run("AC-30/each live requester is told exactly once", func(t *testing.T) {
		if r := states[catReq]; r.State != trade.RequestDeclined {
			t.Errorf("Cat's request = %+v, want declined", r)
		}
		if n := f.qaCountTold(t, f.cat, notice.KindTradeCancelled, shift); n != 1 {
			t.Errorf("Cat told %d times, want 1", n)
		}
	})
	t.Run("AC-30/a requester who withdrew is not told", func(t *testing.T) {
		if n := f.qaCountTold(t, f.eve, notice.KindTradeCancelled, shift); n != 0 {
			t.Errorf("Eve told %d times, want 0", n)
		}
	})
	t.Run("AC-30/an inactive person is not told", func(t *testing.T) {
		if n := f.qaCountTold(t, f.dee, notice.KindTradeCancelled, shift); n != 0 {
			t.Errorf("Dee told %d times, want 0", n)
		}
	})
	t.Run("AC-30/the shift has no active listing after the cancel", func(t *testing.T) {
		if got, ok := f.qaActive(t, shift); ok {
			t.Errorf("ActiveFor = %+v, want none", got)
		}
	})
}

// AC-30: cancelling a pending listing declines the picked request and
// clears the pick.
func TestAC30QACancelPendingDeclinesThePick(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	pending := f.tradeRaw(t, shift, f.cat.ID, trade.KindRelease, trade.Pending)
	got, err := f.cancel(t, f.ann, pending)
	t.Run("AC-30/the pending listing is cancelled with no pick", func(t *testing.T) {
		if err != nil || got.State != trade.Cancelled || got.PickedRequestID != "" || !got.ClosedAt.Equal(at(2, 0)) {
			t.Errorf("Cancel = %+v, %v; want cancelled, no pick", got, err)
		}
	})
	t.Run("AC-30/the picked request is declined", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			rs, err := trade.Requests(ctx, tx, pending)
			if err != nil {
				return err
			}
			if len(rs) != 1 || rs[0].State != trade.RequestDeclined || rs[0].Reason != "listing_cancelled" ||
				!rs[0].ClosedAt.Equal(at(2, 0)) {
				t.Errorf("requests = %+v, want Cat's declined, listing_cancelled", rs)
			}
			return nil
		})
	})
	t.Run("AC-30/each person involved is told exactly once", func(t *testing.T) {
		for _, p := range []people.Person{f.cat, f.pat} {
			if n := f.qaCountTold(t, p, notice.KindTradeCancelled, shift); n != 1 {
				t.Errorf("%s told %d times, want 1", p.Name, n)
			}
		}
	})
	t.Run("AC-30/the holder still holds the shift", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var holder string
			if err := tx.QueryRow(ctx, "SELECT holder_id::text FROM shifts WHERE id = $1", shift).Scan(&holder); err != nil {
				return err
			}
			if holder != f.ann.ID {
				t.Errorf("holder = %s, want Ann", holder)
			}
			return nil
		})
	})
}

// AC-30: a listing that is no longer open or pending cannot be cancelled,
// and a vacancy has no holder to cancel it.
func TestAC30QAOnlyOpenOrPendingReleasesAreCancelled(t *testing.T) {
	f := newFixture(t)
	approved := f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 10), f.cat.ID, trade.KindRelease, trade.Approved)
	t.Run("AC-30/an approved listing cannot be cancelled by the old holder", func(t *testing.T) {
		// AC-52: the approval came first, so Ann's cancel is told so.
		if _, err := f.cancel(t, f.ann, approved); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Cancel by Ann = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-30/an approved listing cannot be cancelled by the new holder", func(t *testing.T) {
		if _, err := f.cancel(t, f.cat, approved); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Cancel by Cat = %v, want ErrAlreadyDecided", err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, err := trade.Get(ctx, tx, approved)
			if err != nil || l.State != trade.Approved {
				t.Errorf("listing = %+v, %v; want still approved", l, err)
			}
			return nil
		})
	})
	t.Run("AC-30/a non-holder cannot cancel and nothing changes", func(t *testing.T) {
		shift := f.shift(t, f.ward, f.ann, f.morning, 12)
		l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []people.Person{f.cat, f.pat, f.oli} {
			if _, err := f.cancel(t, p, l.ID); !errors.Is(err, trade.ErrNotHolder) {
				t.Errorf("Cancel by %s = %v, want ErrNotHolder", p.Name, err)
			}
		}
		if got, ok := f.qaActive(t, shift); !ok || got.State != trade.Open {
			t.Errorf("ActiveFor = %+v, %v; want still open", got, ok)
		}
	})
}
