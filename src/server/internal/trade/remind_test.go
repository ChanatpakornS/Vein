package trade_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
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
