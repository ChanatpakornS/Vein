package trade_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaAsked releases holder's shift of day and has asker request it; it
// returns the listing and the request.
func (f fixture) qaAsked(t *testing.T, holder, asker people.Person, day int) (string, trade.Listing, trade.Request) {
	t.Helper()
	shift := f.shift(t, f.ward, holder, f.morning, day)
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

// AC-47: the reminder's window is exactly the 12 hours before the cutoff:
// a minute before it opens no one is reminded, and a minute before the
// cutoff a listing not yet reminded about still is.
func TestAC47QAReminderWindowBoundaries(t *testing.T) {
	f := newFixture(t)
	everyone := []people.Person{f.ann, f.cat, f.dee, f.pat, f.sam, f.oli}
	// Day 10 07:00 start; cutoff day 9 07:00; window opens day 8 19:00.
	shift, _, _ := f.qaAsked(t, f.ann, f.cat, 10)
	t.Run("AC-47/a minute before the 12 hours no one is reminded", func(t *testing.T) {
		if n := f.remindDue(t, at(8, 19).Add(-time.Minute)); n != 0 {
			t.Errorf("RemindDue at 18:59 = %d, want 0", n)
		}
		if got := f.reminded(t, shift, everyone...); len(got) != 0 {
			t.Errorf("reminded = %v, want no one", got)
		}
	})
	t.Run("AC-47/a minute before the cutoff the holder is still reminded", func(t *testing.T) {
		if n := f.remindDue(t, at(9, 7).Add(-time.Minute)); n != 1 {
			t.Errorf("RemindDue at 06:59 on the cutoff day = %d, want 1", n)
		}
		if got := f.reminded(t, shift, everyone...); !slices.Equal(got, []string{"Ann"}) {
			t.Errorf("reminded = %v, want Ann", got)
		}
	})
}

// AC-47: another organisation's listing, due at the same moment, is not
// reminded about in this organisation's round, and is left for its own.
func TestAC47QAAnotherOrganisationsListingIsNotReminded(t *testing.T) {
	mine, theirs := newFixture(t), newFixture(t)
	myShift, _, _ := mine.qaAsked(t, mine.ann, mine.cat, 10)
	theirShift, _, _ := theirs.qaAsked(t, theirs.ann, theirs.cat, 10)
	if n := mine.remindDue(t, at(8, 20)); n != 1 {
		t.Fatalf("RemindDue in my organisation = %d, want 1 (only mine)", n)
	}
	if got := mine.reminded(t, myShift, mine.ann); !slices.Equal(got, []string{"Ann"}) {
		t.Errorf("my Ann reminded = %v, want Ann", got)
	}
	if got := theirs.reminded(t, theirShift, theirs.ann); len(got) != 0 {
		t.Errorf("AC-47: the other organisation's Ann was reminded by my round: %v", got)
	}
	if n := theirs.remindDue(t, at(8, 20)); n != 1 {
		t.Errorf("RemindDue in the other organisation = %d, want 1: its listing is still due", n)
	}
}

// AC-47: a listing whose action is no longer pending waits on no one: a
// cancelled release, and an open release whose only request was withdrawn.
func TestAC47QANothingPendingNoReminder(t *testing.T) {
	f := newFixture(t)
	everyone := []people.Person{f.ann, f.cat, f.dee, f.pat, f.sam, f.oli}
	cancelled, l, _ := f.qaAsked(t, f.ann, f.cat, 10)
	if _, err := f.cancel(t, f.ann, l.ID); err != nil {
		t.Fatal(err)
	}
	withdrawn, _, r := f.qaAsked(t, f.ann, f.cat, 12)
	if _, err := f.withdraw(t, f.cat, r.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-47/a cancelled release is not reminded about", func(t *testing.T) {
		if n := f.remindDue(t, at(8, 20)); n != 0 {
			t.Errorf("RemindDue = %d, want 0", n)
		}
		if got := f.reminded(t, cancelled, everyone...); len(got) != 0 {
			t.Errorf("reminded = %v, want no one", got)
		}
	})
	t.Run("AC-47/an open release whose request was withdrawn is not reminded about", func(t *testing.T) {
		if n := f.remindDue(t, at(10, 20)); n != 0 {
			t.Errorf("RemindDue = %d, want 0", n)
		}
		if got := f.reminded(t, withdrawn, everyone...); len(got) != 0 {
			t.Errorf("reminded = %v, want no one", got)
		}
	})
}

// AC-47: the approvers reminded about a pending trade are those it is
// routed to: when the picked taker is the unit's own approver, the next
// approver up, not the taker.
func TestAC47QAPendingTradeRemindsTheRoutedApproversNotTheTaker(t *testing.T) {
	f := newFixture(t)
	everyone := []people.Person{f.ann, f.cat, f.dee, f.pat, f.sam, f.oli}
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.picked(t, f.ann, shift, f.pat)
	if n := f.remindDue(t, at(8, 20)); n != 1 {
		t.Fatalf("RemindDue = %d, want 1", n)
	}
	if got := f.reminded(t, shift, everyone...); !slices.Equal(got, []string{"Sam"}) {
		t.Errorf("AC-47: reminded = %v, want Sam, Surgery's approver, as Pat is the taker", got)
	}
}

// AC-47: a vacancy asked for by several people reminds each requester's
// routed approvers, once each.
func TestAC47QAVacancyRemindsEveryRequestersApprovers(t *testing.T) {
	f := newFixture(t)
	everyone := []people.Person{f.ann, f.cat, f.dee, f.pat, f.sam, f.oli}
	f.shift(t, f.ward, f.ann, f.morning, 10) // Ward 5A's November roster is published
	vacancy, vacant, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-16", TypeID: f.morning.ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []people.Person{f.cat, f.pat, f.dee} {
		if _, _, err := f.ask(t, p, vacancy.ID); err != nil {
			t.Fatalf("%s asks: %v", p.Name, err)
		}
	}
	if n := f.remindDue(t, at(14, 20)); n != 1 {
		t.Fatalf("RemindDue = %d, want 1", n)
	}
	if got := f.reminded(t, vacant.ID, everyone...); !slices.Equal(got, []string{"Pat", "Sam"}) {
		t.Errorf("AC-47: reminded = %v, want Pat (for Cat and Dee) and Sam (for Pat), once each", got)
	}
}

// AC-47: a listing another transaction holds is skipped, not waited on,
// and the next round reminds about it.
func TestAC47QALockedListingIsSkippedAndRemindedNextRound(t *testing.T) {
	f := newFixture(t)
	shift, l, _ := f.qaAsked(t, f.ann, f.cat, 10)
	ctx := context.Background()
	holder := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := holder.Exec(ctx, "SELECT 1 FROM listings WHERE id = $1 FOR UPDATE", l.ID); err != nil {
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
		if r.err != nil || r.n != 0 {
			t.Errorf("RemindDue while the listing is held = %d, %v; want 0", r.n, r.err)
		}
	case <-time.After(5 * time.Second):
		_ = holder.Rollback(ctx)
		<-done
		t.Fatal("AC-47: RemindDue waited on a listing another transaction holds")
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.reminded(t, shift, f.ann); len(got) != 0 {
		t.Errorf("reminded while held = %v, want no one", got)
	}
	if n := f.remindDue(t, at(8, 21)); n != 1 {
		t.Errorf("AC-47: the next round's RemindDue = %d, want 1", n)
	}
	if got := f.reminded(t, shift, f.ann); !slices.Equal(got, []string{"Ann"}) {
		t.Errorf("reminded = %v, want Ann", got)
	}
}
