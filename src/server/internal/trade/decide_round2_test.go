package trade_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// deactivate commits p as no longer active.
func (f fixture) deactivate(t *testing.T, p people.Person) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := people.SetActive(ctx, tx, p.ID, false)
		return err
	})
}

// requestState returns request id's state and reason.
func (f fixture) requestState(t *testing.T, id string) (trade.RequestState, string) {
	t.Helper()
	var r trade.Request
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		r, err = trade.GetRequest(ctx, tx, id)
		return err
	})
	return r.State, r.Reason
}

// AC-55 and AC-53: KeepsWrites names the refusals after which the caller
// commits: an expiry, and the declines of a recheck.
func TestAC55AC53KeepsWritesNamesTheRefusalsToCommit(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want bool
	}{
		{"AC-55/an expiry", trade.ErrExpired, true},
		{"AC-53/a pick no longer eligible", trade.ErrNotEligible, true},
		{"AC-38/a block", trade.ErrBlocked, true},
		{"AC-37/an override needed", trade.ErrOverrideRequired, true},
		{"AC-37/an override not allowed", trade.ErrOverrideNotAllowed, true},
		{"AC-37/an override without a reason", trade.ErrReasonRequired, true},
		{"AC-55/a wrapped expiry", fmt.Errorf("approve: %w", trade.ErrExpired), true},
		{"AC-36/no error", nil, false},
		{"AC-39/an invalid reason", trade.ErrInvalidReason, false},
		{"AC-52/a trade already decided", trade.ErrAlreadyDecided, false},
		{"AC-34/a party to the trade", trade.ErrConflict, false},
		{"AC-58/not found", db.ErrNotFound, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := trade.KeepsWrites(c.err); got != c.want {
				t.Errorf("KeepsWrites(%v) = %v, want %v", c.err, got, c.want)
			}
		})
	}
}

// AC-37 and AC-53: an approval with a reason that is not valid is refused
// before anything is rechecked, so it declines no one.
func TestAC37AnInvalidReasonWritesNothing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	f.deactivate(t, f.dee)
	_, _, err := f.approve(t, f.pat, l.ID, requests[0].ID,
		trade.Decision{Override: true, MayOverride: true, Reason: strings.Repeat("x", trade.MaxReason+1)}, at(1, 4))
	if !errors.Is(err, trade.ErrInvalidReason) || trade.KeepsWrites(err) {
		t.Fatalf("AC-37: Approve = %v, want ErrInvalidReason, which keeps nothing", err)
	}
	if state, _ := f.requestState(t, requests[1].ID); state != trade.RequestActive {
		t.Errorf("AC-53: Dee's request = %s, want active: nothing is rechecked", state)
	}
	if acts := f.actions(t, shift); acts[len(acts)-1] != "listing.picked" {
		t.Errorf("AC-37: audit = %v, want nothing after listing.picked", acts)
	}
}

// AC-37 and AC-53: a refused override keeps the recheck's declines, as
// KeepsWrites says.
func TestAC37ARefusedOverrideKeepsTheDeclines(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9)
	l, requests := f.picked(t, f.ann, shift, f.sam, f.dee)
	f.deactivate(t, f.dee)
	_, report, err := f.approve(t, f.pat, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
	if !errors.Is(err, trade.ErrOverrideRequired) || !trade.KeepsWrites(err) || report.Outcome() != rules.NeedOverride {
		t.Fatalf("AC-37: Approve = %s, %v; want ErrOverrideRequired, which keeps the declines", report.Outcome(), err)
	}
	if state, reason := f.requestState(t, requests[1].ID); state != trade.RequestDeclined || reason != trade.DeclinedInactive {
		t.Errorf("AC-53: Dee's request = %s, %s; want declined as inactive", state, reason)
	}
}

// AC-36: an approval tells the other approvers the trade was routed to,
// but not the approver who decided it, for a release and a vacancy alike.
func TestAC36TheOtherApproversAreToldOfTheApproval(t *testing.T) {
	f := newFixture(t)
	t.Run("AC-36/Sam approves a release routed to Pat: Pat is told", func(t *testing.T) {
		shift := f.shift(t, f.ward, f.ann, f.morning, 10)
		l, requests := f.picked(t, f.ann, shift, f.cat)
		if _, _, err := f.approve(t, f.sam, l.ID, requests[0].ID, trade.Decision{}, at(1, 4)); err != nil {
			t.Fatal(err)
		}
		if !f.told(t, f.pat, notice.KindTradeApproved, shift) {
			t.Errorf("Pat, to whom the pick was routed, was not told of the approval")
		}
		if f.told(t, f.sam, notice.KindTradeApproved, shift) {
			t.Errorf("Sam, who approved it, was told")
		}
	})
	t.Run("AC-36/Pat approves: no one else was routed to, so no one else is told", func(t *testing.T) {
		shift := f.shift(t, f.ward, f.ann, f.morning, 11)
		l, requests := f.picked(t, f.ann, shift, f.cat)
		if _, _, err := f.approve(t, f.pat, l.ID, requests[0].ID, trade.Decision{}, at(1, 4)); err != nil {
			t.Fatal(err)
		}
		for _, p := range []people.Person{f.pat, f.sam} {
			if f.told(t, p, notice.KindTradeApproved, shift) {
				t.Errorf("%s was told of the approval", p.Name)
			}
		}
	})
	t.Run("AC-32/Sam approves a vacancy request routed to Pat: Pat is told", func(t *testing.T) {
		vacant, listing := f.vacancy(t, f.ward, f.ann, 20)
		r, _, err := f.ask(t, f.cat, listing)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.approve(t, f.sam, listing, r.ID, trade.Decision{}, at(1, 4)); err != nil {
			t.Fatal(err)
		}
		if !f.told(t, f.pat, notice.KindTradeApproved, vacant) {
			t.Errorf("Pat, told of the request, was not told of the approval")
		}
	})
}

// AC-36 and AC-50: each request declined as taken has its own audit record.
func TestAC36ARequestDeclinedAsTakenIsAudited(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee, f.sam)
	if _, _, err := f.approve(t, f.pat, l.ID, requests[0].ID, trade.Decision{}, at(1, 4)); err != nil {
		t.Fatal(err)
	}
	var events []audit.Recorded
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		events, err = audit.About(ctx, tx, "shift", shift)
		return err
	})
	declined := map[string]audit.Recorded{}
	for _, e := range events {
		if e.Action == "request.declined" {
			declined[e.After["requestId"]] = e
		}
	}
	for _, r := range requests[1:] {
		e, ok := declined[r.ID]
		if !ok {
			t.Errorf("AC-50: no request.declined for request %s", r.ID)
			continue
		}
		if e.ActorName != f.pat.Name || e.After["state"] != string(trade.RequestDeclined) || e.After["reason"] != trade.DeclinedTaken ||
			e.Before["state"] != string(trade.RequestActive) {
			t.Errorf("AC-50: request.declined = %+v; by Pat, active to declined, as taken", e)
		}
	}
	if _, ok := declined[requests[0].ID]; ok {
		t.Errorf("AC-50: the approved request was recorded as declined")
	}
}

// AC-35: the FYI leaves out the former holder, and anyone already among
// the approvers the trade was routed to.
func TestAC35TheFYILeavesOutTheHolderAndTheRoutedApprovers(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := rbac.Assign(ctx, tx, f.pat.ID, f.ward5b.ID, rbac.RoleRef{Builtin: rbac.Approver})
		return err
	})
	t.Run("AC-35/Pat, the holder, gets no FYI as Cat's home approver", func(t *testing.T) {
		shift := f.shift(t, f.ward, f.pat, f.morning, 10)
		l, requests := f.picked(t, f.pat, shift, f.cat)
		if _, _, err := f.approve(t, f.sam, l.ID, requests[0].ID, trade.Decision{}, at(1, 4)); err != nil {
			t.Fatal(err)
		}
		if !f.told(t, f.pat, notice.KindTradeApproved, shift) {
			t.Errorf("Pat, the holder, was not told of the approval")
		}
		if f.told(t, f.pat, notice.KindTradeFYI, shift) {
			t.Errorf("Pat, the holder, got an FYI")
		}
	})
	t.Run("AC-35/Pat, routed to at the shift's unit, gets no FYI as Cat's home approver", func(t *testing.T) {
		shift := f.shift(t, f.ward, f.ann, f.morning, 11)
		l, requests := f.picked(t, f.ann, shift, f.cat)
		if _, _, err := f.approve(t, f.sam, l.ID, requests[0].ID, trade.Decision{}, at(1, 4)); err != nil {
			t.Fatal(err)
		}
		if !f.told(t, f.pat, notice.KindTradeApproved, shift) {
			t.Errorf("Pat, to whom the pick was routed, was not told of the approval")
		}
		if f.told(t, f.pat, notice.KindTradeFYI, shift) {
			t.Errorf("Pat, to whom the pick was routed, got an FYI")
		}
	})
}

// AC-52: Approve hands the shift only from the holder it read; a holder
// changed since finds the trade decided.
func TestAC52AHolderChangedSinceTheCheckIsAlreadyDecided(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.LockShift(ctx, tx, shift)
		if err != nil {
			return err
		}
		stale := s
		stale.HolderID = f.dee.ID
		if _, err := trade.Hand(ctx, tx, stale, f.cat.ID, at(1, 4)); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("hand from a holder changed since = %v, want ErrAlreadyDecided", err)
		}
		if got, err := trade.Hand(ctx, tx, s, f.cat.ID, at(1, 4)); err != nil || got.HolderID != f.cat.ID {
			t.Errorf("hand = %+v, %v; want Cat's", got, err)
		}
		return nil
	})
}
