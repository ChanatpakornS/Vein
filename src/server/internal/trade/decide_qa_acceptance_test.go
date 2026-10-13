package trade_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaDecisionFailed reports whether shiftID has a stored decision whose
// results hold a failing result of rule.
func (f fixture) qaDecisionFailed(t *testing.T, shiftID string, rule rules.Rule) bool {
	t.Helper()
	var ok bool
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM trade_decisions
			               WHERE shift_id = $1 AND results @> jsonb_build_array(jsonb_build_object('rule', $2::text, 'passed', false)))`,
			shiftID, string(rule)).Scan(&ok)
	})
	return ok
}

// AC-58: an approver acting through another organisation finds neither
// the listing nor the request; nothing changes.
func TestAC58QAAnotherOrganisationCannotDecide(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	other, err := org.CreateOrg(context.Background(), f.pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-36/another organisation's approval is not found", func(t *testing.T) {
		testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
			_, _, err := trade.Approve(context.Background(), tx, f.pat.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Approve = %v, want db.ErrNotFound", err)
			}
			return nil
		})
	})
	t.Run("AC-39/another organisation's rejection is not found", func(t *testing.T) {
		testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
			_, err := trade.Reject(context.Background(), tx, f.pat.ID, l.ID, requests[0].ID, "", at(1, 4))
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Reject = %v, want db.ErrNotFound", err)
			}
			return nil
		})
	})
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		got, err := trade.Get(ctx, tx, l.ID)
		if err != nil || got.State != trade.Pending || got.PickedRequestID != requests[0].ID {
			t.Errorf("listing = %+v, %v; want pending with Cat picked", got, err)
		}
		return nil
	})
	if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
		t.Errorf("holder = %s, want Ann still", holder)
	}
	if ds := f.decisions(t, shift); len(ds) != 0 {
		t.Errorf("decisions = %+v, want none", ds)
	}
}

// AC-55: a minute before the cutoff the approval still goes through.
func TestAC55QAOneMinuteBeforeTheCutoffApproves(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // cutoff 07:00 on the 9th
	l, requests := f.picked(t, f.ann, shift, f.cat)
	justBefore := time.Date(2026, time.November, 9, 6, 59, 0, 0, bangkok)
	got, _, err := f.approve(t, f.pat, l.ID, requests[0].ID, trade.Decision{}, justBefore)
	if err != nil || got.State != trade.Approved {
		t.Fatalf("AC-55: Approve at 06:59 = %+v, %v; want approved", got, err)
	}
	if holder, _ := f.holderOf(t, shift); holder != f.cat.ID {
		t.Errorf("AC-55: holder = %s, want Cat", holder)
	}
}

// AC-36: a check failing only at Warn does not stop the approval and needs
// no override; the failure is kept with the decision.
func TestAC36QAWarnFailureApprovesWithoutOverride(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Warn, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9) // 16 hours' duty if Sam takes the morning
	l, requests := f.picked(t, f.ann, shift, f.sam)
	got, report, err := f.approve(t, f.pat, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
	if err != nil || got.State != trade.Approved || report.Outcome() != rules.Warned {
		t.Fatalf("AC-36: Approve = %+v, %s, %v; want approved with a warning", got, report.Outcome(), err)
	}
	ds := f.decisions(t, shift)
	if len(ds) != 1 || ds[0].override {
		t.Errorf("AC-36: decisions = %+v, want one without override", ds)
	}
	if !f.qaDecisionFailed(t, shift, rules.Duty) {
		t.Errorf("AC-36: the decision's results do not keep the failing duty check")
	}
}

// AC-37: an override is recorded in the audit log with its reason, and its
// failing check is kept with the decision.
func TestAC37QAOverrideIsInTheAuditLog(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9)
	l, requests := f.picked(t, f.ann, shift, f.sam)
	if _, _, err := f.approve(t, f.pat, l.ID, requests[0].ID,
		trade.Decision{Override: true, MayOverride: true, Reason: "  short-staffed  "}, at(1, 4)); err != nil {
		t.Fatalf("Approve = %v", err)
	}
	var events []audit.Recorded
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		events, err = audit.About(ctx, tx, "shift", shift)
		return err
	})
	found := false
	for _, e := range events {
		if e.Action == "listing.approved" {
			found = true
			if e.After["override"] != "true" || e.After["reason"] != "short-staffed" || e.After["holderId"] != f.sam.ID ||
				e.Before["holderId"] != f.ann.ID {
				t.Errorf("AC-37: listing.approved = before %v, after %v; want the override, its reason and both holders", e.Before, e.After)
			}
		}
	}
	if !found {
		t.Errorf("AC-37: no listing.approved event in %+v", events)
	}
	if !f.qaDecisionFailed(t, shift, rules.Duty) {
		t.Errorf("AC-37: the decision's results do not keep the overridden duty check")
	}
}

// AC-38: a Block failure at approval returns the failing check, and leaves
// the listing pending and the shift with its holder.
func TestAC38QABlockShowsTheFailingCheck(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Warn, Limit: 12 * 60}})
	l, requests := f.picked(t, f.ann, shift, f.sam)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 12 * 60}})
	for _, d := range []trade.Decision{{}, {Override: true, MayOverride: true, Reason: "needed"}} {
		_, report, err := f.approve(t, f.pat, l.ID, requests[0].ID, d, at(1, 4))
		if !errors.Is(err, trade.ErrBlocked) {
			t.Fatalf("AC-38: Approve(%+v) = %v, want ErrBlocked", d, err)
		}
		if r := qaResult(t, report, rules.Duty, rules.Taker); r.Passed || r.Severity != rules.Block {
			t.Errorf("AC-38: duty result = %+v, want a failing Block", r)
		}
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		got, err := trade.Get(ctx, tx, l.ID)
		if err != nil || got.State != trade.Pending || got.PickedRequestID != requests[0].ID {
			t.Errorf("AC-38: listing = %+v, %v; want pending with Sam picked", got, err)
		}
		return nil
	})
	if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
		t.Errorf("AC-38: holder = %s, want Ann still", holder)
	}
}

// AC-15: a shift taken by someone of a higher rank keeps the minimum rank
// it had: the holder's, not the taker's.
func TestAC15QAMinimumRankStaysAfterASeniorTakesIt(t *testing.T) {
	f := newFixture(t)
	var ray people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		ray, err = people.Create(ctx, tx, people.NewPerson{StaffID: "N0099", Name: "Ray", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[1].ID, HomeUnitID: f.ward.ID})
		return err
	})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, ray)
	if _, _, err := f.approve(t, f.pat, l.ID, requests[0].ID, trade.Decision{}, at(1, 4)); err != nil {
		t.Fatalf("Approve = %v", err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, shift)
		if err != nil || s.HolderID != ray.ID || s.MinRankID != f.nursing.Ranks[0].ID || s.TrackID != f.nursing.ID {
			t.Errorf("AC-15: shift = %+v, %v; want Ray holding it at minimum rank RN on Nursing", s, err)
		}
		return nil
	})
}

// AC-39: a reason that is too long is refused, and nothing changes.
func TestAC39QAInvalidReasonChangesNothing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	if _, err := f.reject(t, f.pat, l.ID, requests[0].ID, strings.Repeat("x", trade.MaxReason+1)); !errors.Is(err, trade.ErrInvalidReason) {
		t.Fatalf("AC-39: Reject = %v, want ErrInvalidReason", err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		got, err := trade.Get(ctx, tx, l.ID)
		if err != nil || got.State != trade.Pending || got.PickedRequestID != requests[0].ID {
			t.Errorf("AC-39: listing = %+v, %v; want pending", got, err)
		}
		r, err := trade.GetRequest(ctx, tx, requests[0].ID)
		if err != nil || r.State != trade.RequestPicked {
			t.Errorf("AC-39: request = %+v, %v; want picked", r, err)
		}
		return nil
	})
	if _, err := f.reject(t, f.pat, l.ID, requests[0].ID, strings.Repeat("x", trade.MaxReason)); err != nil {
		t.Errorf("AC-39: Reject with a reason of exactly %d characters = %v", trade.MaxReason, err)
	}
}

// AC-52: an approval, then a rejection of the same pick: the rejection
// finds the trade already decided and the approval stands.
func TestAC52QAARejectionAfterAnApproval(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	err := f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Approve(ctx, tx, f.pat.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.Reject(ctx, tx, f.sam.ID, l.ID, requests[0].ID, "", at(1, 4))
		return err
	})
	if !errors.Is(err, trade.ErrAlreadyDecided) {
		t.Errorf("AC-52: the rejection after the approval = %v, want ErrAlreadyDecided", err)
	}
	if holder, _ := f.holderOf(t, shift); holder != f.cat.ID {
		t.Errorf("AC-52: holder = %s, want Cat", holder)
	}
	if ds := f.decisions(t, shift); len(ds) != 1 || ds[0].outcome != "approved" {
		t.Errorf("AC-52: decisions = %+v, want the approval only", ds)
	}
}
