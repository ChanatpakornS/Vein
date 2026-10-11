package trade_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-17: ShiftsChanged cancels only an active listing; a shift with no
// listing, or one whose listing is already closed, is left as it is and
// no one is told again.
func TestAC17QAShiftsChangedLeavesClosedListingsAlone(t *testing.T) {
	f := newFixture(t)
	bare := f.shift(t, f.ward, f.ann, f.morning, 10)
	closed := f.shift(t, f.ward, f.ann, f.morning, 12)
	l, err := f.release(t, f.ann, closed, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.cancel(t, f.ann, l.ID); err != nil {
		t.Fatal(err)
	}
	before := f.qaCountTold(t, f.ann, notice.KindTradeCancelled, closed)
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.ShiftsChanged(ctx, tx, f.oli.ID, []string{bare, closed}, at(1, 5))
		return err
	})
	if n != 0 {
		t.Errorf("AC-17: ShiftsChanged = %d, want 0", n)
	}
	t.Run("AC-17/a cancelled listing stays cancelled with its first reason", func(t *testing.T) {
		if got := f.state(t, l.ID); got != trade.Cancelled {
			t.Errorf("listing = %s, want cancelled", got)
		}
		if got := f.audited(t, closed, "listing.cancelled"); len(got) != 1 {
			t.Errorf("listing.cancelled records = %v, want only the holder's", got)
		}
	})
	t.Run("AC-17/no one is told again", func(t *testing.T) {
		if got := f.qaCountTold(t, f.ann, notice.KindTradeCancelled, closed); got != before {
			t.Errorf("Ann's cancellation notices %d → %d", before, got)
		}
	})
	t.Run("AC-17/an empty list changes nothing", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.ShiftsChanged(ctx, tx, f.oli.ID, nil, at(1, 5))
			if err != nil || got != 0 {
				t.Errorf("ShiftsChanged(nil) = %d, %v; want 0, nil", got, err)
			}
			return nil
		})
	})
}

// AC-17: a change to a listed vacancy cancels it, declines its requests and
// tells the requester and the approvers it was routed to.
func TestAC17QAChangingAListedVacancyTellsItsApprovers(t *testing.T) {
	f := newFixture(t)
	shift, listing := f.vacancy(t, f.ward, f.ann, 20)
	r, _, err := f.ask(t, f.cat, listing)
	if err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.ShiftsChanged(ctx, tx, f.oli.ID, []string{shift}, at(1, 5))
		return err
	})
	if got := f.state(t, listing); got != trade.Cancelled {
		t.Errorf("AC-17: vacancy listing = %s, want cancelled", got)
	}
	if state, reason := f.requestState(t, r.ID); state != trade.RequestDeclined || reason != trade.DeclinedShiftChanged {
		t.Errorf("AC-17: Cat's request = %s, %s; want declined, shift_changed", state, reason)
	}
	for _, p := range []struct {
		name string
		ok   bool
	}{
		{"Cat", f.told(t, f.cat, notice.KindTradeCancelled, shift)},
		{"Pat", f.told(t, f.pat, notice.KindTradeCancelled, shift)},
	} {
		if !p.ok {
			t.Errorf("AC-17: %s was not told", p.name)
		}
	}
}

// AC-17 and AC-58: another organisation's shift is not found, and its
// listing stays open.
func TestAC17QAAnotherOrganisationsShiftIsNotFound(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t)
	theirs := other.shift(t, other.ward, other.ann, other.morning, 10)
	l, err := other.release(t, other.ann, theirs, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := trade.ShiftsChanged(ctx, tx, f.oli.ID, []string{theirs}, at(1, 5)); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("AC-58: ShiftsChanged(their shift) = %v, want db.ErrNotFound", err)
		}
		return nil
	})
	if got := other.state(t, l.ID); got != trade.Open {
		t.Errorf("AC-58: their listing = %s, want open", got)
	}
}

// AC-54: a deactivated person's request for a vacancy is withdrawn, the
// vacancy's approvers are told, and the vacancy stays open for others.
func TestAC54QADeactivationWithdrawsAVacancyRequest(t *testing.T) {
	f := newFixture(t)
	shift, listing := f.vacancy(t, f.ward, f.ann, 20)
	r, _, err := f.ask(t, f.cat, listing)
	if err != nil {
		t.Fatal(err)
	}
	var got trade.Deactivation
	f.deactivate(t, f.cat)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		got, err = trade.Deactivated(ctx, tx, f.oli.ID, f.cat.ID, at(1, 8))
		return err
	})
	if got.Withdrawn != 1 || got.Cancelled != 0 {
		t.Errorf("AC-54: Deactivated = %+v, want one withdrawn, none cancelled", got)
	}
	if state, reason := f.requestState(t, r.ID); state != trade.RequestWithdrawn || reason != trade.DeclinedInactive {
		t.Errorf("AC-54: request = %s, %s; want withdrawn, requester_inactive", state, reason)
	}
	if !f.told(t, f.pat, notice.KindTradeWithdrawn, shift) {
		t.Errorf("AC-54: Pat, the vacancy's approver, was not told")
	}
	if st := f.state(t, listing); st != trade.Open {
		t.Errorf("AC-54: vacancy = %s, want open", st)
	}
}

// AC-54: deactivation leaves closed trades alone: a request already
// withdrawn and a listing already cancelled are not touched again, and a
// person with no shifts or trades changes nothing.
func TestAC54QADeactivationLeavesClosedTradesAlone(t *testing.T) {
	f := newFixture(t)
	catsShift := f.shift(t, f.ward5b, f.cat, f.morning, 11)
	catsListing, err := f.release(t, f.cat, catsShift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := f.ask(t, f.dee, catsListing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.withdraw(t, f.dee, r.ID); err != nil {
		t.Fatal(err)
	}
	annsShift := f.shift(t, f.ward, f.ann, f.morning, 10)
	annsListing, err := f.release(t, f.ann, annsShift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.cancel(t, f.ann, annsListing.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-54/Dee's withdrawn request stays as she left it", func(t *testing.T) {
		var got trade.Deactivation
		f.deactivate(t, f.dee)
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			got, err = trade.Deactivated(ctx, tx, f.oli.ID, f.dee.ID, at(1, 8))
			return err
		})
		if got != (trade.Deactivation{}) {
			t.Errorf("Deactivated(Dee) = %+v, want nothing", got)
		}
		if state, reason := f.requestState(t, r.ID); state != trade.RequestWithdrawn || reason != "" {
			t.Errorf("request = %s, %q; want withdrawn with no reason", state, reason)
		}
		if st := f.state(t, catsListing.ID); st != trade.Open {
			t.Errorf("Cat's listing = %s, want open", st)
		}
	})
	t.Run("AC-54/Ann's cancelled listing is not cancelled again", func(t *testing.T) {
		before := f.qaCountTold(t, f.ann, notice.KindTradeCancelled, annsShift)
		// Rosa manages Ward 5A, so the flag has someone to go to besides
		// Oli, who deactivates Ann.
		var rosa people.Person
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			if rosa, err = people.Create(ctx, tx, people.NewPerson{StaffID: "R0001", Name: "Rosa", TrackID: f.nursing.ID,
				RankID: f.nursing.Ranks[0].ID, HomeUnitID: f.ward.ID}); err != nil {
				return err
			}
			_, err = rbac.Assign(ctx, tx, rosa.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
			return err
		})
		var got trade.Deactivation
		f.deactivate(t, f.ann)
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			got, err = trade.Deactivated(ctx, tx, f.oli.ID, f.ann.ID, at(1, 8))
			return err
		})
		if got.Cancelled != 0 || got.Flagged != 1 {
			t.Errorf("Deactivated(Ann) = %+v, want none cancelled, one flagged", got)
		}
		if !f.told(t, rosa, notice.KindShiftFlagged, annsShift) {
			t.Errorf("Rosa, Ward 5A's Roster Manager, was not told of Ann's shift")
		}
		if records := f.audited(t, annsShift, "listing.cancelled"); len(records) != 1 {
			t.Errorf("listing.cancelled records = %v, want only Ann's own", records)
		}
		if n := f.qaCountTold(t, f.ann, notice.KindTradeCancelled, annsShift); n != before {
			t.Errorf("Ann's cancellation notices %d → %d", before, n)
		}
	})
}
