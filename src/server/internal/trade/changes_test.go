package trade_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-17: a Roster Manager's change to a listed shift cancels its listing
// and tells everyone involved.
func TestAC17AChangeCancelsTheShiftsListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	quiet := f.shift(t, f.ward, f.ann, f.morning, 12)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.ShiftsChanged(ctx, tx, f.oli.ID, []string{shift, quiet}, at(1, 5))
		return err
	})
	if n != 1 || f.state(t, l.ID) != trade.Cancelled {
		t.Errorf("AC-17: ShiftsChanged = %d, listing %s; want 1, cancelled", n, f.state(t, l.ID))
	}
	t.Run("AC-17/the requests are declined as shift_changed", func(t *testing.T) {
		for _, r := range requests {
			if state, reason := f.requestState(t, r.ID); state != trade.RequestDeclined || reason != trade.DeclinedShiftChanged {
				t.Errorf("request = %s, %s; want declined, shift_changed", state, reason)
			}
		}
	})
	t.Run("AC-17/everyone involved but the Roster Manager is told", func(t *testing.T) {
		for _, p := range []people.Person{f.ann, f.cat, f.dee, f.pat} {
			if !f.told(t, p, notice.KindTradeCancelled, shift) {
				t.Errorf("%s was not told", p.Name)
			}
		}
		if f.told(t, f.oli, notice.KindTradeCancelled, shift) {
			t.Errorf("Oli, who made the change, was told")
		}
	})
	t.Run("AC-17/the cancellation and each decline are audited as the Roster Manager's", func(t *testing.T) {
		if got := f.audited(t, shift, "listing.cancelled"); !slices.Equal(got, []string{f.oli.ID + " shift_changed"}) {
			t.Errorf("listing.cancelled = %v", got)
		}
		want := []string{f.oli.ID + " shift_changed", f.oli.ID + " shift_changed"}
		if got := f.audited(t, shift, "request.declined"); !slices.Equal(got, want) {
			t.Errorf("request.declined = %v, want %v", got, want)
		}
	})
}

// AC-17: a removed shift's people are told before its listing goes with
// it; the notices stay, without the shift.
func TestAC17RemovingAListedShiftTellsEveryoneFirst(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, _ := f.picked(t, f.ann, shift, f.cat)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := trade.ShiftsChanged(ctx, tx, f.oli.ID, []string{shift}, at(1, 5)); err != nil {
			return err
		}
		return roster.Remove(ctx, tx, []string{shift})
	})
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := trade.Get(ctx, tx, l.ID); err == nil {
			t.Errorf("AC-17: the removed shift's listing is still there")
		}
		return nil
	})
	for _, p := range []people.Person{f.ann, f.cat, f.pat} {
		n := 0
		for _, x := range f.notices(t, p) {
			if x.Kind == notice.KindTradeCancelled {
				n++
			}
		}
		if n != 1 {
			t.Errorf("AC-17: %s has %d cancellation notices, want 1", p.Name, n)
		}
	}
}

// AC-17: a roster that goes back to Draft cancels its active and pending
// listings, which no one could decide otherwise: a Draft's shift reads as
// missing to Approve and Reject.
func TestAC17ARosterBackToDraftCancelsItsListings(t *testing.T) {
	f := newFixture(t)
	pending := f.shift(t, f.ward, f.ann, f.morning, 10)
	open := f.shift(t, f.ward, f.ann, f.morning, 12)
	other := f.shift(t, f.ward5b, f.cat, f.morning, 12)
	pendingListing, requests := f.picked(t, f.ann, pending, f.cat)
	openListing, err := f.release(t, f.ann, open, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	otherListing, err := f.release(t, f.cat, other, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var s roster.Shift
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if s, err = roster.GetShift(ctx, tx, pending); err != nil {
			return err
		}
		if n, err = trade.BackToDraft(ctx, tx, f.oli.ID, s.RosterID, at(1, 5)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE rosters SET status = 'draft', published_at = NULL WHERE id = $1", s.RosterID)
		return err
	})
	if n != 2 {
		t.Errorf("AC-17: BackToDraft = %d, want 2", n)
	}
	t.Run("AC-17/the roster's open and pending listings are cancelled", func(t *testing.T) {
		for _, id := range []string{pendingListing.ID, openListing.ID} {
			if got := f.state(t, id); got != trade.Cancelled {
				t.Errorf("listing %s = %s, want cancelled", id, got)
			}
		}
		if state, reason := f.requestState(t, requests[0].ID); state != trade.RequestDeclined || reason != trade.DeclinedShiftChanged {
			t.Errorf("request = %s, %s; want declined, shift_changed", state, reason)
		}
		if !f.told(t, f.cat, notice.KindTradeCancelled, pending) || !f.told(t, f.pat, notice.KindTradeCancelled, pending) {
			t.Errorf("Cat and Pat were not told")
		}
	})
	t.Run("AC-17/another roster's listing stays open", func(t *testing.T) {
		if got := f.state(t, otherListing.ID); got != trade.Open {
			t.Errorf("Ward 5B's listing = %s, want open", got)
		}
	})
}

// AC-17 and D20: ShiftsChanged locks the shift before the listing, the
// package's lock order, so it never deadlocks with a Release or a decision.
func TestAC17ShiftsChangedLocksTheShiftBeforeTheListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := roster.LockShift(ctx, tx1, shift); err != nil {
		t.Fatal(err)
	}
	tx2 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	pid, holder := testdb.BackendPID(t, tx2), testdb.BackendPID(t, tx1)
	done := make(chan error, 1)
	go func() {
		_, err := trade.ShiftsChanged(ctx, tx2, f.oli.ID, []string{shift}, at(1, 5))
		done <- err
	}()
	testdb.WaitUntilBlockedBy(t, f.pool, pid, holder, done)
	if _, err := tx1.Exec(ctx, "SELECT 1 FROM listings WHERE id = $1 FOR UPDATE NOWAIT", l.ID); err != nil {
		t.Errorf("AC-17: tx1 cannot lock the listing while ShiftsChanged waits: %v", err)
	}
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("AC-17: ShiftsChanged = %v", err)
	}
	if err := tx2.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.state(t, l.ID); got != trade.Cancelled {
		t.Errorf("listing = %s, want cancelled", got)
	}
}

// AC-54: deactivating a person withdraws their requests, cancels their
// listings and flags their shifts to the Roster Managers.
func TestAC54DeactivationSettlesThePersonsTrades(t *testing.T) {
	f := newFixture(t)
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
	annsListed := f.shift(t, f.ward, f.ann, f.morning, 10)
	annsOther := f.shift(t, f.ward, f.ann, f.morning, 12)
	annsPast := f.shift(t, f.ward, f.ann, f.morning, 1)
	catsShift := f.shift(t, f.ward5b, f.cat, f.morning, 11)
	listing, err := f.release(t, f.ann, annsListed, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	deesAsk, _, err := f.ask(t, f.dee, listing.ID)
	if err != nil {
		t.Fatal(err)
	}
	catsListing, requests := f.picked(t, f.cat, catsShift, f.ann)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := people.SetActive(ctx, tx, f.ann.ID, false); err != nil {
			return err
		}
		got, err := trade.Deactivated(ctx, tx, f.oli.ID, f.ann.ID, at(1, 8))
		if err != nil {
			return err
		}
		if got != (trade.Deactivation{Withdrawn: 1, Cancelled: 1, Flagged: 2}) {
			t.Errorf("Deactivated = %+v, want one withdrawn, one cancelled, two flagged", got)
		}
		return nil
	})
	t.Run("AC-54/Ann's picked request is withdrawn and Cat's listing is open again", func(t *testing.T) {
		if state, reason := f.requestState(t, requests[0].ID); state != trade.RequestWithdrawn || reason != trade.DeclinedInactive {
			t.Errorf("request = %s, %s; want withdrawn, requester_inactive", state, reason)
		}
		if f.state(t, catsListing.ID) != trade.Open || !f.told(t, f.cat, notice.KindTradeWithdrawn, catsShift) {
			t.Errorf("Cat's listing = %s, want open, and Cat told", f.state(t, catsListing.ID))
		}
		if got := f.audited(t, catsShift, "request.withdrawn"); !slices.Equal(got, []string{f.oli.ID + " requester_inactive"}) {
			t.Errorf("request.withdrawn = %v", got)
		}
	})
	t.Run("AC-54/Ann's listing is cancelled and Dee's request declined as holder_inactive", func(t *testing.T) {
		if f.state(t, listing.ID) != trade.Cancelled {
			t.Errorf("listing = %s, want cancelled", f.state(t, listing.ID))
		}
		if state, reason := f.requestState(t, deesAsk.ID); state != trade.RequestDeclined || reason != trade.DeclinedHolderInactive {
			t.Errorf("Dee's request = %s, %s; want declined, holder_inactive", state, reason)
		}
		if !f.told(t, f.dee, notice.KindTradeCancelled, annsListed) {
			t.Errorf("Dee was not told")
		}
	})
	t.Run("AC-54/Ann's shifts to come are flagged to Ward 5A's Roster Manager, and keep their holder", func(t *testing.T) {
		for _, s := range []string{annsListed, annsOther} {
			if !f.told(t, rosa, notice.KindShiftFlagged, s) {
				t.Errorf("Rosa was not told of shift %s", s)
			}
			if holder, _ := f.holderOf(t, s); holder != f.ann.ID {
				t.Errorf("holder = %s, want Ann still", holder)
			}
		}
		if f.told(t, rosa, notice.KindShiftFlagged, annsPast) {
			t.Errorf("Rosa was told of a shift that has started")
		}
		if f.told(t, f.oli, notice.KindShiftFlagged, annsListed) {
			t.Errorf("Oli was told, though Rosa manages Ward 5A")
		}
	})
}

// AC-54 and D20: Deactivated locks a shift before its listing, the
// package's lock order.
func TestAC54DeactivatedLocksTheShiftBeforeTheListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := roster.LockShift(ctx, tx1, shift); err != nil {
		t.Fatal(err)
	}
	tx2 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	pid, holder := testdb.BackendPID(t, tx2), testdb.BackendPID(t, tx1)
	done := make(chan error, 1)
	go func() {
		_, err := trade.Deactivated(ctx, tx2, f.oli.ID, f.ann.ID, at(1, 5))
		done <- err
	}()
	testdb.WaitUntilBlockedBy(t, f.pool, pid, holder, done)
	if _, err := tx1.Exec(ctx, "SELECT 1 FROM listings WHERE id = $1 FOR UPDATE NOWAIT", l.ID); err != nil {
		t.Errorf("AC-54: tx1 cannot lock the listing while Deactivated waits: %v", err)
	}
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("AC-54: Deactivated = %v", err)
	}
	if err := tx2.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.state(t, l.ID); got != trade.Cancelled {
		t.Errorf("listing = %s, want cancelled", got)
	}
}
