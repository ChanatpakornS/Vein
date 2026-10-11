package trade_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// toldAbout counts p's notices of any kind about shiftID.
func (f fixture) toldAbout(t *testing.T, p people.Person, shiftID string) int {
	t.Helper()
	n := 0
	for _, x := range f.notices(t, p) {
		if x.ShiftID == shiftID {
			n++
		}
	}
	return n
}

// audited returns, for every audit event action about shiftID, oldest
// first, its acting person and its after-reason, as "person reason".
func (f fixture) audited(t *testing.T, shiftID, action string) []string {
	t.Helper()
	var out []string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT coalesce(actor_person_id::text, actor_kind) || ' ' || coalesce(after->>'reason', '')
			FROM audit_events WHERE target_type = 'shift' AND target_id = $1 AND action = $2
			ORDER BY occurred_at, id`, shiftID, action)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return out
}

// AC-40: the approver who reassigns a shift is told nothing about it, even
// when its expiring listing was routed to them: a vacancy or a pending
// release.
func TestAC40TheReassignerIsNotToldOfTheExpiry(t *testing.T) {
	t.Run("AC-40/a vacancy's listing", func(t *testing.T) {
		f := newFixture(t)
		shift, listing := f.vacancy(t, f.ward, f.ann, 10)
		if _, _, err := f.ask(t, f.dee, listing); err != nil {
			t.Fatal(err)
		}
		before := f.toldAbout(t, f.pat, shift)
		if _, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "cover"}, urgent); err != nil {
			t.Fatal(err)
		}
		if got := f.toldAbout(t, f.pat, shift); got != before {
			t.Errorf("Pat, who reassigned it, has %d notices about the shift, had %d", got, before)
		}
		if got := f.audited(t, shift, "listing.expired"); len(got) != 1 || got[0] != f.pat.ID+" "+trade.DeclinedExpired {
			t.Errorf("listing.expired = %v, want one by Pat", got)
		}
	})
	t.Run("AC-40/a pending release", func(t *testing.T) {
		f := newFixture(t)
		shift := f.shift(t, f.ward, f.ann, f.morning, 10)
		if l, _ := f.picked(t, f.ann, shift, f.cat); l.State != trade.Pending {
			t.Fatalf("listing = %+v, want pending", l)
		}
		before := f.toldAbout(t, f.pat, shift)
		if _, _, err := f.reassign(t, f.pat, shift, f.dee, trade.Decision{Reason: "cover"}, urgent); err != nil {
			t.Fatal(err)
		}
		if got := f.toldAbout(t, f.pat, shift); got != before {
			t.Errorf("Pat, who reassigned it, has %d notices about the shift, had %d", got, before)
		}
	})
}

// AC-40: every request the reassignment closes is recorded as declined by
// the approver, as an approval records those it declines.
func TestAC40ReassignRecordsEachDeclinedRequest(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []people.Person{f.cat, f.dee} {
		if _, _, err := f.ask(t, p, l.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := f.reassign(t, f.pat, shift, f.oli, trade.Decision{Reason: "cover"}, urgent); err != nil {
		t.Fatal(err)
	}
	got := f.audited(t, shift, "request.declined")
	want := f.pat.ID + " " + trade.DeclinedExpired
	if len(got) != 2 || got[0] != want || got[1] != want {
		t.Errorf("request.declined = %v, want two by Pat, %s", got, trade.DeclinedExpired)
	}
}

// After Reassign's first write, no error may tell the caller to commit: a
// partial reassignment must roll back.
func TestReassignErrorsAfterAWriteAreNeverKept(t *testing.T) {
	for _, err := range []error{trade.ErrExpired, trade.ErrNotEligible, trade.ErrBlocked, trade.ErrOverrideRequired,
		trade.ErrOverrideNotAllowed, trade.ErrReasonRequired, fmt.Errorf("wrapped: %w", trade.ErrReasonRequired)} {
		if got := trade.RollbackOnly("write decision", err); trade.KeepsWrites(got) || got == nil {
			t.Errorf("RollbackOnly(%v) = %v, which KeepsWrites keeps", err, got)
		}
	}
	if got := trade.RollbackOnly("hand", trade.ErrAlreadyDecided); !errors.Is(got, trade.ErrAlreadyDecided) {
		t.Errorf("RollbackOnly(ErrAlreadyDecided) = %v, want it kept as ErrAlreadyDecided", got)
	}
	if got := trade.RollbackOnly("hand", nil); got != nil {
		t.Errorf("RollbackOnly(nil) = %v", got)
	}
}

// AC-32: posting a vacancy counts a change to its roster, so a Roster
// Manager saving the roster as read before it is told it is stale.
func TestAC32PostVacancyTouchesTheRoster(t *testing.T) {
	f := newFixture(t)
	f.shift(t, f.ward, f.ann, f.morning, 10)
	var read roster.Roster
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		read, err = roster.Find(ctx, tx, f.ward.ID, november)
		return err
	})
	if _, _, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: f.morning.ID}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		now, err := roster.Find(ctx, tx, f.ward.ID, november)
		if err != nil {
			return err
		}
		if now.Revision != read.Revision+1 {
			t.Errorf("revision = %d, want %d", now.Revision, read.Revision+1)
		}
		if _, err := roster.Touch(ctx, tx, read.ID, read.Revision); !errors.Is(err, roster.ErrStaleRoster) {
			t.Errorf("Touch at the old revision = %v, want ErrStaleRoster", err)
		}
		return nil
	})
}
