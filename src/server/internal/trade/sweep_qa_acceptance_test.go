package trade_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaSetCutoff commits the organisation's trade cutoff, in hours.
func (f fixture) qaSetCutoff(t *testing.T, hours int) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := org.GetSettings(ctx, tx)
		if err != nil {
			return err
		}
		s.TradeCutoffHours = hours
		return org.UpdateSettings(ctx, tx, s)
	})
}

// AC-31: an open release expires at the very instant its cutoff is
// reached, and not a second before. The holder keeps the shift, the live
// request is declined as listing_expired, a withdrawn one is left alone,
// and the holder and the live requester are each told once.
func TestAC31AnOpenReleaseExpiresAtTheExactCutoff(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // starts 07:00 on the 10th; the cutoff is 24 hours
	cutoff := at(9, 7)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	live, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	gone, _, err := f.ask(t, f.dee, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.withdraw(t, f.dee, gone.ID); err != nil {
		t.Fatal(err)
	}

	t.Run("AC-31/one second before the cutoff the open listing stays open", func(t *testing.T) {
		if n := f.expireDue(t, cutoff.Add(-time.Second)); n != 0 {
			t.Errorf("ExpireDue = %d, want 0", n)
		}
		if got := f.state(t, l.ID); got != trade.Open {
			t.Errorf("state = %s, want open", got)
		}
	})
	t.Run("AC-31/at the cutoff the open listing expires", func(t *testing.T) {
		if n := f.expireDue(t, cutoff); n != 1 {
			t.Errorf("ExpireDue = %d, want 1", n)
		}
		if got := f.state(t, l.ID); got != trade.Expired {
			t.Errorf("state = %s, want expired", got)
		}
	})
	t.Run("AC-31/the holder keeps the shift", func(t *testing.T) {
		if holder, traded := f.holderOf(t, shift); holder != f.ann.ID || traded {
			t.Errorf("holder = %s, traded %v; want Ann, not traded", holder, traded)
		}
	})
	t.Run("AC-31/the live request is declined and the withdrawn one is left alone", func(t *testing.T) {
		if r := f.qaRequest(t, live.ID); r.State != trade.RequestDeclined || r.Reason != trade.DeclinedExpired {
			t.Errorf("Cat's request = %s, %q; want declined, %s", r.State, r.Reason, trade.DeclinedExpired)
		}
		if r := f.qaRequest(t, gone.ID); r.State != trade.RequestWithdrawn {
			t.Errorf("Dee's withdrawn request = %s, want withdrawn still", r.State)
		}
		if got := f.audited(t, shift, "request.declined"); !slices.Equal(got, []string{"system " + trade.DeclinedExpired}) {
			t.Errorf("request.declined = %v, want one, for Cat's live request, by Vein", got)
		}
		if got := f.audited(t, shift, "listing.expired"); !slices.Equal(got, []string{"system " + trade.DeclinedExpired}) {
			t.Errorf("listing.expired = %v, want one, by Vein", got)
		}
	})
	t.Run("AC-31/the holder and the live requester are each told once", func(t *testing.T) {
		if n := f.qaCountTold(t, f.ann, notice.KindTradeExpired, shift); n != 1 {
			t.Errorf("Ann, the holder, told %d times, want 1", n)
		}
		if n := f.qaCountTold(t, f.cat, notice.KindTradeExpired, shift); n != 1 {
			t.Errorf("Cat, the requester, told %d times, want 1", n)
		}
		if n := f.qaCountTold(t, f.dee, notice.KindTradeExpired, shift); n != 0 {
			t.Errorf("Dee, who withdrew, told %d times, want 0", n)
		}
	})
}

// AC-31: the cutoff is the organisation's own setting, not a fixed 24
// hours: a longer one expires a listing earlier, a shorter one later.
func TestAC31TheOrganisationsCutoffDecidesWhenAListingExpires(t *testing.T) {
	t.Run("AC-31/a 48-hour cutoff expires the listing two days before the shift", func(t *testing.T) {
		f := newFixture(t)
		shift := f.shift(t, f.ward, f.ann, f.morning, 10)
		l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		f.qaSetCutoff(t, 48)
		if n := f.expireDue(t, at(8, 7).Add(-time.Second)); n != 0 || f.state(t, l.ID) != trade.Open {
			t.Errorf("one second before: ExpireDue = %d, state %s; want 0, open", n, f.state(t, l.ID))
		}
		if n := f.expireDue(t, at(8, 7)); n != 1 || f.state(t, l.ID) != trade.Expired {
			t.Errorf("at the cutoff: ExpireDue = %d, state %s; want 1, expired", n, f.state(t, l.ID))
		}
	})
	t.Run("AC-31/a 1-hour cutoff leaves the listing open a day before the shift", func(t *testing.T) {
		f := newFixture(t)
		shift := f.shift(t, f.ward, f.ann, f.morning, 10)
		l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		f.qaSetCutoff(t, 1)
		if n := f.expireDue(t, at(9, 7)); n != 0 || f.state(t, l.ID) != trade.Open {
			t.Errorf("24 hours before: ExpireDue = %d, state %s; want 0, open", n, f.state(t, l.ID))
		}
		if n := f.expireDue(t, at(10, 6)); n != 1 || f.state(t, l.ID) != trade.Expired {
			t.Errorf("1 hour before: ExpireDue = %d, state %s; want 1, expired", n, f.state(t, l.ID))
		}
	})
}

// AC-56: a vacancy with no requests expires at the cutoff and the
// approvers it is routed to are told: for Ward 5B, which has no approver
// of its own, Sam at Surgery, and not Pat, whose Ward 5A is not an
// ancestor. A vacancy with a request tells its requester as well.
func TestAC56AVacancyExpiresAtTheCutoffAndItsApproversAreTold(t *testing.T) {
	t.Run("AC-56/a vacancy with no requests expires and its approver is told", func(t *testing.T) {
		f := newFixture(t)
		f.shift(t, f.ward5b, f.cat, f.morning, 3) // Ward 5B's November roster is published
		l, vacant, err := f.post(t, f.sam, trade.Vacancy{UnitID: f.ward5b.ID, Date: "2026-11-12", TypeID: f.morning.ID}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		if n := f.expireDue(t, at(11, 7).Add(-time.Second)); n != 0 || f.state(t, l.ID) != trade.Open {
			t.Errorf("one second before: ExpireDue = %d, state %s; want 0, open", n, f.state(t, l.ID))
		}
		if n := f.expireDue(t, at(11, 7)); n != 1 || f.state(t, l.ID) != trade.Expired {
			t.Errorf("at the cutoff: ExpireDue = %d, state %s; want 1, expired", n, f.state(t, l.ID))
		}
		if holder, _ := f.holderOf(t, vacant.ID); holder != "" {
			t.Errorf("holder = %s, want none: an expired vacancy stays vacant", holder)
		}
		if n := f.qaCountTold(t, f.sam, notice.KindTradeExpired, vacant.ID); n != 1 {
			t.Errorf("Sam, the vacancy's approver, told %d times, want 1", n)
		}
		if n := f.toldAbout(t, f.pat, vacant.ID); n != 0 {
			t.Errorf("Pat, not an approver of Ward 5B, told %d times, want 0", n)
		}
		if got := f.audited(t, vacant.ID, "listing.expired"); !slices.Equal(got, []string{"system " + trade.DeclinedExpired}) {
			t.Errorf("listing.expired = %v, want one, by Vein", got)
		}
		if got := f.audited(t, vacant.ID, "request.declined"); len(got) != 0 {
			t.Errorf("request.declined = %v, want none: there was no request", got)
		}
	})
	t.Run("AC-56/a vacancy with a request expires and tells the requester and the approver", func(t *testing.T) {
		f := newFixture(t)
		f.shift(t, f.ward, f.ann, f.morning, 3)
		l, vacant, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-12", TypeID: f.morning.ID}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		r, _, err := f.ask(t, f.cat, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		if n := f.expireDue(t, at(11, 7)); n != 1 || f.state(t, l.ID) != trade.Expired {
			t.Errorf("at the cutoff: ExpireDue = %d, state %s; want 1, expired", n, f.state(t, l.ID))
		}
		if got := f.qaRequest(t, r.ID); got.State != trade.RequestDeclined || got.Reason != trade.DeclinedExpired {
			t.Errorf("Cat's request = %s, %q; want declined, %s", got.State, got.Reason, trade.DeclinedExpired)
		}
		if n := f.qaCountTold(t, f.cat, notice.KindTradeExpired, vacant.ID); n != 1 {
			t.Errorf("Cat, the requester, told %d times, want 1", n)
		}
		if n := f.qaCountTold(t, f.pat, notice.KindTradeExpired, vacant.ID); n != 1 {
			t.Errorf("Pat, the vacancy's approver, told %d times, want 1", n)
		}
	})
}

// AC-31 and AC-58: one organisation's sweep never touches another's
// listings, and the full sweep expires each organisation's due listings
// and only those. The fixtures are in January 2020, before any other
// test's shifts, so sweeping the whole test database at that time
// expires nothing of theirs.
func TestAC31TheSweepKeepsToEachOrganisationsOwnListings(t *testing.T) {
	jan := roster.Month{Year: 2020, Month: time.January}
	jat := func(day, hh int) time.Time { return time.Date(2020, time.January, day, hh, 0, 0, 0, bangkok) }
	a, b := newFixture(t), newFixture(t)
	release := func(f fixture, day int) trade.Listing {
		t.Helper()
		shift := f.qaShiftIn(t, f.ward, f.ann, f.morning, jan, day)
		l, err := f.release(t, f.ann, shift, trade.Offer{}, jat(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	dueA, dueB, laterB := release(a, 10), release(b, 10), release(b, 20)
	cutoff := jat(9, 7)
	ctx := context.Background()

	t.Run("AC-58/one organisation's expiry leaves another's due listing open", func(t *testing.T) {
		if n := a.expireDue(t, cutoff); n != 1 || a.state(t, dueA.ID) != trade.Expired {
			t.Errorf("ExpireDue in A = %d, A's listing %s; want 1, expired", n, a.state(t, dueA.ID))
		}
		if got := b.state(t, dueB.ID); got != trade.Open {
			t.Errorf("B's due listing = %s, want open: A's sweep must not reach it", got)
		}
	})
	t.Run("AC-31/the due organisations are B, not A, whose listing is already expired", func(t *testing.T) {
		ids, err := trade.DueOrgs(ctx, b.pool, cutoff)
		if err != nil || !slices.Contains(ids, b.org.ID) || slices.Contains(ids, a.org.ID) {
			t.Errorf("DueOrgs = %v, %v; want B's and not A's", ids, err)
		}
	})
	t.Run("AC-31/the sweep expires B's due listing and leaves its later one", func(t *testing.T) {
		n, err := trade.Sweep(ctx, b.pool, cutoff)
		if err != nil || n < 1 {
			t.Errorf("Sweep = %d, %v; want at least B's one listing, no error", n, err)
		}
		if got := b.state(t, dueB.ID); got != trade.Expired {
			t.Errorf("B's due listing = %s, want expired", got)
		}
		if got := b.state(t, laterB.ID); got != trade.Open {
			t.Errorf("B's later listing = %s, want open", got)
		}
		if got := a.audited(t, dueA.ShiftID, "listing.expired"); len(got) != 1 {
			t.Errorf("A's listing.expired = %v, want only the one", got)
		}
	})
}
