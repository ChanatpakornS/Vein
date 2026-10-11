package trade_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// remindDue runs trade.RemindDue at now in a committed transaction and
// returns how many listings it reminded about.
func (f fixture) remindDue(t *testing.T, now time.Time) int {
	t.Helper()
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.RemindDue(ctx, tx, now)
		return err
	})
	return n
}

// reminded returns who of people was reminded about shiftID, by name.
func (f fixture) reminded(t *testing.T, shiftID string, people ...people.Person) []string {
	t.Helper()
	var got []string
	for _, p := range people {
		for _, n := range f.notices(t, p) {
			if n.Kind == notice.KindTradeReminder && n.ShiftID == shiftID {
				got = append(got, p.Name)
			}
		}
	}
	return got
}

// AC-47: 12 hours before the cutoff, with an action still pending, Vein
// reminds the holder who has to pick, or the approvers who have to decide,
// once.
func TestAC47TwelveHoursBeforeTheCutoffWhoeverATradeWaitsOnIsReminded(t *testing.T) {
	f := newFixture(t)
	everyone := []people.Person{f.ann, f.cat, f.dee, f.pat, f.sam, f.oli}
	// Each shift starts at 07:00 on its day; the cutoff is 24 hours before,
	// and the reminder 12 hours before that: 19:00 two days before.
	toPick := f.shift(t, f.ward, f.ann, f.morning, 10)
	open, err := f.release(t, f.ann, toPick, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.ask(t, f.cat, open.ID); err != nil {
		t.Fatal(err)
	}
	toDecide := f.shift(t, f.ward, f.ann, f.morning, 12)
	f.picked(t, f.ann, toDecide, f.dee)
	unasked := f.shift(t, f.ward, f.ann, f.morning, 14)
	if _, err := f.release(t, f.ann, unasked, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	vacancy, vacant, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-16", TypeID: f.morning.ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.ask(t, f.cat, vacancy.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-47/more than 12 hours before the cutoff no one is reminded", func(t *testing.T) {
		if n := f.remindDue(t, at(8, 18)); n != 0 {
			t.Errorf("RemindDue = %d, want 0", n)
		}
	})
	t.Run("AC-47/12 hours before the cutoff the holder is reminded to pick", func(t *testing.T) {
		if n := f.remindDue(t, at(8, 19)); n != 1 {
			t.Errorf("RemindDue = %d, want 1", n)
		}
		if got := f.reminded(t, toPick, everyone...); !slices.Equal(got, []string{"Ann"}) {
			t.Errorf("reminded = %v, want Ann", got)
		}
	})
	t.Run("AC-47/a listing is reminded about once", func(t *testing.T) {
		if n := f.remindDue(t, at(9, 6)); n != 0 {
			t.Errorf("RemindDue = %d, want 0", n)
		}
		if got := f.reminded(t, toPick, everyone...); len(got) != 1 {
			t.Errorf("reminded = %v, want Ann once", got)
		}
	})
	t.Run("AC-47/a pending trade's approvers are reminded to decide", func(t *testing.T) {
		if n := f.remindDue(t, at(10, 19)); n != 1 {
			t.Errorf("RemindDue = %d, want 1", n)
		}
		if got := f.reminded(t, toDecide, everyone...); !slices.Equal(got, []string{"Pat"}) {
			t.Errorf("reminded = %v, want Pat, the ward's approver", got)
		}
	})
	t.Run("AC-47/a listing no one asked for waits on no one", func(t *testing.T) {
		if n := f.remindDue(t, at(12, 19)); n != 0 {
			t.Errorf("RemindDue = %d, want 0", n)
		}
		if got := f.reminded(t, unasked, everyone...); len(got) != 0 {
			t.Errorf("reminded = %v, want no one", got)
		}
	})
	t.Run("AC-47/a vacancy's approvers are reminded to pick", func(t *testing.T) {
		if n := f.remindDue(t, at(14, 19)); n != 1 {
			t.Errorf("RemindDue = %d, want 1", n)
		}
		if got := f.reminded(t, vacant.ID, everyone...); !slices.Equal(got, []string{"Pat"}) {
			t.Errorf("reminded = %v, want Pat", got)
		}
	})
}

// AC-47: once the cutoff is reached the listing expires instead; it is not
// reminded about.
func TestAC47NoReminderAtOrAfterTheCutoff(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.remindDue(t, at(9, 7)); n != 0 {
		t.Errorf("AC-47: RemindDue at the cutoff = %d, want 0", n)
	}
}

// remindedAt returns when listing id was reminded about, or nil.
func (f fixture) remindedAt(t *testing.T, id string) *time.Time {
	t.Helper()
	var when *time.Time
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT reminded_at FROM listings WHERE id = $1", id).Scan(&when)
	})
	return when
}

// remindOne runs trade.RemindOne in a committed transaction, with the
// organisation's approvers, or with none when noApprovers is set.
func (f fixture) remindOne(t *testing.T, listingID, shiftID string, now time.Time, noApprovers bool) bool {
	t.Helper()
	var reminded bool
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var holders []rbac.Holder
		if !noApprovers {
			var err error
			if holders, err = rbac.HoldersOf(ctx, tx, rbac.ApproveTrade); err != nil {
				return err
			}
		}
		var err error
		reminded, err = trade.RemindOne(ctx, tx, holders, listingID, shiftID, now)
		return err
	})
	return reminded
}

// AC-47: a listing whose reminder tells no one, as when no approver is
// left to route a pending trade to, keeps its one reminder for later.
func TestAC47AReminderThatTellsNoOneIsNotUsedUp(t *testing.T) {
	f := newFixture(t)
	everyone := []people.Person{f.ann, f.cat, f.dee, f.pat, f.sam, f.oli}
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, _ := f.picked(t, f.ann, shift, f.dee)
	if f.remindOne(t, l.ID, shift, at(8, 20), true) {
		t.Error("AC-47: a reminder routed to no approver reports it reminded")
	}
	if got := f.reminded(t, shift, everyone...); len(got) != 0 {
		t.Errorf("reminded = %v, want no one", got)
	}
	if when := f.remindedAt(t, l.ID); when != nil {
		t.Errorf("AC-47: reminded_at = %v after telling no one, want unset", when)
	}
	if n := f.remindDue(t, at(8, 21)); n != 1 {
		t.Errorf("AC-47: RemindDue once an approver can be told = %d, want 1", n)
	}
	if got := f.reminded(t, shift, everyone...); !slices.Equal(got, []string{"Pat"}) {
		t.Errorf("reminded = %v, want Pat", got)
	}
}

// AC-47: under the listing's lock the reminder checks again that the
// listing is due, so a change committed after RemindDue found it, such as
// a withdrawal, leaves it unreminded.
func TestAC47AReminderChecksTheListingIsStillDueUnderTheLock(t *testing.T) {
	f := newFixture(t)
	t.Run("AC-47/a listing whose only request was withdrawn waits on no one", func(t *testing.T) {
		shift := f.shift(t, f.ward, f.ann, f.morning, 10)
		l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		r, _, err := f.ask(t, f.cat, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.withdraw(t, f.cat, r.ID); err != nil {
			t.Fatal(err)
		}
		if f.remindOne(t, l.ID, shift, at(8, 20), false) {
			t.Error("AC-47: a listing with no live request was reminded about")
		}
		if got := f.reminded(t, shift, f.ann); len(got) != 0 || f.remindedAt(t, l.ID) != nil {
			t.Errorf("reminded = %v, reminded_at = %v; want neither", got, f.remindedAt(t, l.ID))
		}
	})
	t.Run("AC-47/a listing outside the 12 hours is not reminded about", func(t *testing.T) {
		shift := f.shift(t, f.ward, f.ann, f.morning, 20)
		l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
			t.Fatal(err)
		}
		if f.remindOne(t, l.ID, shift, at(8, 20), false) {
			t.Error("AC-47: a listing whose reminder is not due was reminded about")
		}
		if got := f.reminded(t, shift, f.ann); len(got) != 0 || f.remindedAt(t, l.ID) != nil {
			t.Errorf("reminded = %v, reminded_at = %v; want neither", got, f.remindedAt(t, l.ID))
		}
	})
}

// AC-47: a listing that fails is reported and undone on its own; the
// reminders given about the other listings stand, and the next round
// reminds about the failed one.
func TestAC47AFailedListingLeavesTheOthersReminded(t *testing.T) {
	f := newFixture(t)
	// Day 10's ช (07:00) is due from day 8 19:00 and its บ (15:00) from
	// day 9 03:00, until day 9 07:00 and 15:00: both at day 9 05:00.
	morning, first, _ := f.asked(t, f.ann, f.cat, f.morning, 10)
	afternoon, _, _ := f.asked(t, f.ann, f.dee, f.afternoon, 10)
	failure := errors.New("a broken listing")
	var n int
	var err error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		n, err = trade.RemindDueFailing(ctx, tx, at(9, 5), first.ID, failure)
		return nil
	})
	if n != 1 || !errors.Is(err, trade.ErrNotReminded) || !errors.Is(err, failure) ||
		!strings.Contains(err.Error(), first.ID) {
		t.Errorf("AC-47: RemindDue = %d, %v; want 1 and the failed listing", n, err)
	}
	if got := f.reminded(t, afternoon, f.ann); !slices.Equal(got, []string{"Ann"}) {
		t.Errorf("AC-47: reminded about the other listing = %v, want Ann", got)
	}
	if got := f.reminded(t, morning, f.ann); len(got) != 0 || f.remindedAt(t, first.ID) != nil {
		t.Errorf("AC-47: the failed listing's reminder = %v, reminded_at %v; want undone", got, f.remindedAt(t, first.ID))
	}
	if n := f.remindDue(t, at(9, 6)); n != 1 {
		t.Errorf("AC-47: the next round's RemindDue = %d, want 1", n)
	}
	if got := f.reminded(t, morning, f.ann); !slices.Equal(got, []string{"Ann"}) {
		t.Errorf("AC-47: reminded about the failed listing next round = %v, want Ann", got)
	}
}

// asked commits holder's shift of type st on day, released and asked for
// by asker, and returns the shift, listing and request.
func (f fixture) asked(t *testing.T, holder, asker people.Person, st shifttype.Type, day int) (string, trade.Listing,
	trade.Request) {
	t.Helper()
	shift := f.shift(t, f.ward, holder, st, day)
	l, err := f.release(t, holder, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := f.ask(t, asker, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	return shift, l, r
}

// AC-47: the reminder locks the shift before the listing, as every trade
// action does, so a hand-over in progress finishes first and the new
// holder is the one reminded.
func TestAC47AReminderWaitsForTheShiftAndRemindsItsHolder(t *testing.T) {
	f := newFixture(t)
	shift, _, _ := f.asked(t, f.ann, f.cat, f.morning, 10)
	ctx := context.Background()
	handing := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	defer func() { _ = handing.Rollback(ctx) }() // a no-op after the commit
	if _, err := roster.LockShift(ctx, handing, shift); err != nil {
		t.Fatal(err)
	}
	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() {
		var n int
		err := db.InOrg(ctx, f.pool, f.org.ID, func(tx pgx.Tx) error {
			var err error
			n, err = trade.RemindDue(ctx, tx, at(8, 20))
			return err
		})
		done <- result{n, err}
	}()
	select {
	case r := <-done:
		t.Fatalf("AC-47: RemindDue = %d, %v without waiting for the shift's lock", r.n, r.err)
	case <-time.After(500 * time.Millisecond):
	}
	if _, err := roster.Hand(ctx, handing, shift, f.ann.ID, f.dee.ID, at(8, 19)); err != nil {
		t.Fatal(err)
	}
	if err := handing.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.err != nil || r.n != 1 {
		t.Fatalf("RemindDue = %d, %v; want 1", r.n, r.err)
	}
	if got := f.reminded(t, shift, f.ann, f.dee); !slices.Equal(got, []string{"Dee"}) {
		t.Errorf("AC-47: reminded = %v, want Dee, who holds the shift now", got)
	}
}
