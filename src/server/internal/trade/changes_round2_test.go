package trade_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// racePick has holder pick request requestID of listing listingID in a
// second transaction while tx1 keeps what it has locked, then runs then in
// tx1 while the pick is still uncommitted: a holder's pick, which locks the
// listing and then tells people about the shift, meets an admin's change,
// which locks the shift or a person and then the listing. The pick must
// not wait on tx1, and then must wait for the pick and then succeed. It
// fails the test if the pick waits on tx1, and reports the deadlock that
// follows.
func (f fixture) racePick(t *testing.T, tx1 pgx.Tx, holder people.Person, listingID, requestID string,
	then func(context.Context, pgx.Tx) error) {
	t.Helper()
	ctx := context.Background()
	tx2 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	pid1, pid2 := testdb.BackendPID(t, tx1), testdb.BackendPID(t, tx2)
	picked := make(chan error, 1)
	go func() {
		_, _, err := trade.Pick(ctx, tx2, holder.ID, listingID, requestID, at(1, 2))
		picked <- err
	}()
	var pickErr error
	pickWaits := false
	select {
	case pickErr = <-picked:
	case <-time.After(3 * time.Second):
		pickWaits = true
		t.Errorf("the pick, holding the listing, waits on a lock tx1 holds")
	}
	done := make(chan error, 1)
	go func() { done <- then(ctx, tx1) }()
	if pickWaits {
		// tx1 now waits on the listing the pick holds: Postgres breaks the
		// cycle by failing one of them; the other goes on once the failed
		// one rolls back.
		select {
		case err := <-done:
			_ = tx1.Rollback(ctx)
			t.Fatalf("tx1 = %v; then the pick = %v", err, <-picked)
		case err := <-picked:
			_ = tx2.Rollback(ctx)
			t.Fatalf("the pick = %v; then tx1 = %v", err, <-done)
		}
	}
	if pickErr != nil {
		t.Fatalf("Pick = %v", pickErr)
	}
	testdb.WaitUntilBlockedBy(t, f.pool, pid1, pid2, done)
	if err := tx2.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("tx1, after the pick = %v", err)
	}
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// AC-17 and D20: a Roster Manager's change holds the shift while the
// holder's pick, holding the listing, tells the requester about it. The
// shift's lock lets the notice's reference to the shift through, so the
// pick goes on, the change waits for it, and neither deadlocks.
func TestAC17AChangeDoesNotDeadlockWithAPickThatTellsSomeone(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	// As changeShift and removeShift do, before they call ShiftsChanged.
	if _, err := roster.LockShift(context.Background(), tx1, shift); err != nil {
		t.Fatal(err)
	}
	f.racePick(t, tx1, f.ann, l.ID, cat.ID, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.ShiftsChanged(ctx, tx, f.oli.ID, []string{shift}, at(1, 5))
		return err
	})
	if !f.told(t, f.cat, notice.KindTradePicked, shift) {
		t.Errorf("AC-17: Cat was not told of the pick")
	}
	if got := f.state(t, l.ID); got != trade.Cancelled {
		t.Errorf("AC-17: listing = %s, want cancelled", got)
	}
	if state, reason := f.requestState(t, cat.ID); state != trade.RequestDeclined || reason != trade.DeclinedShiftChanged {
		t.Errorf("AC-17: Cat's request = %s, %s; want declined, shift_changed", state, reason)
	}
}

// AC-54 and D20: deactivating Cat holds her person row while Ann's pick,
// holding the listing, tells Cat she was picked. The person's lock lets
// the notice's reference to Cat through, so the pick goes on, Deactivated
// waits for it, and neither deadlocks. The UPDATE that marks Cat inactive
// locks her row as FOR UPDATE does, so it comes after Deactivated, as in
// setPersonActive.
func TestAC54ADeactivationDoesNotDeadlockWithAPickThatTellsThePerson(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	// As setPersonActive does, before it calls Deactivated.
	if err := rbac.CheckNotLastOrgAdmin(ctx, tx1, f.cat.ID); err != nil {
		t.Fatal(err)
	}
	f.racePick(t, tx1, f.ann, l.ID, cat.ID, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := trade.Deactivated(ctx, tx, f.oli.ID, f.cat.ID, at(1, 5)); err != nil {
			return err
		}
		changed, err := people.SetActive(ctx, tx, f.cat.ID, false)
		if err == nil && !changed {
			t.Errorf("SetActive changed nothing")
		}
		return err
	})
	if f.told(t, f.cat, notice.KindTradeWithdrawn, shift) {
		t.Errorf("AC-54: Cat, whose request was withdrawn, was told")
	}
	if state, reason := f.requestState(t, cat.ID); state != trade.RequestWithdrawn || reason != trade.DeclinedInactive {
		t.Errorf("AC-54: Cat's request = %s, %s; want withdrawn, requester_inactive", state, reason)
	}
	if got := f.state(t, l.ID); got != trade.Open {
		t.Errorf("AC-54: listing = %s, want open again", got)
	}
}
