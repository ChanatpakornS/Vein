package trade_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// urgent is noon on the 9th: inside the 24-hour cutoff of a shift at
// 07:00 on the 10th.
var urgent = at(9, 12)

// reassign runs trade.Reassign in a committed transaction.
func (f fixture) reassign(t *testing.T, approver people.Person, shiftID string, taker people.Person, d trade.Decision,
	now time.Time) (roster.Shift, rules.Report, error) {
	t.Helper()
	var s roster.Shift
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, report, refused = trade.Reassign(ctx, tx, approver.ID, shiftID, taker.ID, d, now)
		return nil
	})
	return s, report, refused
}

// candidates returns the names of trade.Candidates for shiftID, for Pat,
// Ward 5A's approver.
func (f fixture) candidates(t *testing.T, shiftID string, now time.Time) ([]string, error) {
	t.Helper()
	return f.candidatesFor(t, f.pat, shiftID, now)
}

// candidatesFor returns the names of trade.Candidates for shiftID, for
// approver.
func (f fixture) candidatesFor(t *testing.T, approver people.Person, shiftID string, now time.Time) ([]string, error) {
	t.Helper()
	var names []string
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var cs []trade.Candidate
		cs, refused = trade.Candidates(ctx, tx, approver.ID, shiftID, now)
		for _, c := range cs {
			names = append(names, c.Person.Name)
		}
		return nil
	})
	return names, refused
}

// listing returns listing id as it is now.
func (f fixture) listing(t *testing.T, id string) trade.Listing {
	t.Helper()
	var l trade.Listing
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		l, err = trade.Get(ctx, tx, id)
		return err
	})
	return l
}

// AC-40: inside the cutoff an approver reassigns a shift directly, choosing
// from people shown with their rule results, with a reason; everyone
// concerned is told.
func TestAC40AnApproverReassignsAShift(t *testing.T) {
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
	t.Run("AC-40/before the cutoff the shift is traded, not reassigned", func(t *testing.T) {
		if _, err := f.candidates(t, shift, at(1, 0)); !errors.Is(err, trade.ErrNotUrgent) {
			t.Errorf("Candidates = %v, want ErrNotUrgent", err)
		}
		if _, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "x"}, at(1, 0)); !errors.Is(err, trade.ErrNotUrgent) {
			t.Errorf("Reassign = %v, want ErrNotUrgent", err)
		}
	})
	t.Run("AC-40/a shift that has started is not reassigned", func(t *testing.T) {
		if _, err := f.candidates(t, shift, at(10, 7)); !errors.Is(err, trade.ErrStarted) {
			t.Errorf("Candidates = %v, want ErrStarted", err)
		}
		if _, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "x"}, at(10, 8)); !errors.Is(err, trade.ErrStarted) {
			t.Errorf("Reassign = %v, want ErrStarted", err)
		}
	})
	for _, c := range []struct {
		name     string
		approver people.Person
		want     []string
	}{
		{"AC-40/candidates are the track's people within reach, but the holder and the approver", f.pat,
			[]string{"Cat", "Dee", "Oli", "Sam"}},
		{"AC-40/another approver sees Pat, but not themselves", f.sam, []string{"Cat", "Dee", "Oli", "Pat"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := f.candidatesFor(t, c.approver, shift, urgent)
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("Candidates for %s = %v, want %v; Ann holds the shift and Eve is beyond Medicine's boundary",
					c.approver.Name, got, c.want)
			}
		})
	}
	t.Run("AC-40/a reason is required", func(t *testing.T) {
		if _, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: " "}, urgent); !errors.Is(err, trade.ErrReasonRequired) {
			t.Errorf("Reassign = %v, want ErrReasonRequired", err)
		}
	})
	t.Run("AC-34/the approver cannot reassign to themselves", func(t *testing.T) {
		if _, _, err := f.reassign(t, f.pat, shift, f.pat, trade.Decision{Reason: "x"}, urgent); !errors.Is(err, trade.ErrConflict) {
			t.Errorf("Reassign = %v, want ErrConflict", err)
		}
	})
	t.Run("AC-40/the holder is not a taker", func(t *testing.T) {
		if _, _, err := f.reassign(t, f.pat, shift, f.ann, trade.Decision{Reason: "x"}, urgent); !errors.Is(err, trade.ErrOwnShift) {
			t.Errorf("Reassign = %v, want ErrOwnShift", err)
		}
	})
	t.Run("AC-40/a taker out of reach is refused, even with an override", func(t *testing.T) {
		_, _, err := f.reassign(t, f.pat, shift, f.eve, trade.Decision{Override: true, MayOverride: true, Reason: "x"}, urgent)
		if !errors.Is(err, trade.ErrNotEligible) {
			t.Errorf("Reassign = %v, want ErrNotEligible", err)
		}
	})
	t.Run("AC-40/Pat reassigns Ann's shift to Cat", func(t *testing.T) {
		s, report, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "Ann is sick"}, urgent)
		if err != nil || s.HolderID != f.cat.ID || !s.Traded || report.Outcome() != rules.Pass {
			t.Fatalf("Reassign = %+v, %s, %v", s, report.Outcome(), err)
		}
		for _, r := range report.Results {
			if r.Rule == rules.Cutoff || r.Rule == rules.TradeQuota {
				t.Errorf("result %s: a reassignment is past the cutoff and not a trade", r.Rule)
			}
		}
		ds := f.decisions(t, shift)
		if len(ds) != 1 || ds[0].outcome != "reassigned" || ds[0].holder != f.ann.ID || ds[0].taker != f.cat.ID ||
			ds[0].reason != "Ann is sick" || ds[0].decidedBy != f.pat.ID || ds[0].results == 0 {
			t.Errorf("decisions = %+v", ds)
		}
	})
	t.Run("AC-40/the listing expired first", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.Get(ctx, tx, l.ID)
			if err != nil || got.State != trade.Expired {
				t.Errorf("listing = %+v, %v; want expired", got, err)
			}
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.Reason != trade.DeclinedExpired {
				t.Errorf("request = %+v, %v; want declined, listing_expired", r, err)
			}
			return nil
		})
	})
	t.Run("AC-40/the old and new holders and both home units' approvers are told", func(t *testing.T) {
		for _, p := range []people.Person{f.ann, f.cat, f.sam} {
			if !f.told(t, p, notice.KindShiftReassigned, shift) {
				t.Errorf("%s was not told", p.Name)
			}
		}
		if f.told(t, f.pat, notice.KindShiftReassigned, shift) {
			t.Errorf("Pat, who reassigned it, was told")
		}
		if acts := f.actions(t, shift); acts[len(acts)-1] != "shift.reassigned" {
			t.Errorf("audit = %v, want shift.reassigned last", acts)
		}
	})
}

// AC-40: any failing check, Block too, needs the Rule Override permission;
// an overlap cannot be overridden.
func TestAC40FailingChecksNeedAnOverride(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9)    // Sam would work 16 hours
	f.shift(t, f.surgery, f.dee, f.morning, 10) // Dee is already working
	t.Run("AC-40/an overlap is refused, even with an override", func(t *testing.T) {
		_, _, err := f.reassign(t, f.pat, shift, f.dee, trade.Decision{Override: true, MayOverride: true, Reason: "x"}, urgent)
		if !errors.Is(err, trade.ErrBlocked) {
			t.Errorf("Reassign = %v, want ErrBlocked", err)
		}
	})
	for _, c := range []struct {
		name string
		d    trade.Decision
		want error
	}{
		{"AC-40/an Override failure without an override", trade.Decision{Reason: "x"}, trade.ErrOverrideRequired},
		{"AC-40/an override without the permission", trade.Decision{Override: true, Reason: "x"}, trade.ErrOverrideNotAllowed},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := f.reassign(t, f.pat, shift, f.sam, c.d, urgent); !errors.Is(err, c.want) {
				t.Errorf("Reassign = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-40/a Block failure passes with the Rule Override permission", func(t *testing.T) {
		f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 12 * 60}})
		s, report, err := f.reassign(t, f.pat, shift, f.sam, trade.Decision{Override: true, MayOverride: true, Reason: "no one else"}, urgent)
		if err != nil || s.HolderID != f.sam.ID || report.Outcome() != rules.Blocked {
			t.Fatalf("Reassign = %+v, %s, %v", s, report.Outcome(), err)
		}
		if ds := f.decisions(t, shift); len(ds) != 1 || !ds[0].override {
			t.Errorf("decisions = %+v, want an override", ds)
		}
	})
}

// AC-40: an inactive person is no candidate and cannot be given a shift.
func TestAC40AnInactiveTakerIsRefused(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.deactivate(t, f.cat)
	names, err := f.candidates(t, shift, urgent)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if n == "Cat" {
			t.Errorf("Candidates = %v, has inactive Cat", names)
		}
	}
	if _, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "x"}, urgent); !errors.Is(err, trade.ErrInactive) {
		t.Errorf("Reassign = %v, want ErrInactive", err)
	}
}

// AC-40: a vacancy still listed at its cutoff is given to a candidate; its
// listing expires, and no one is told as its holder.
func TestAC40AVacancyIsReassigned(t *testing.T) {
	f := newFixture(t)
	shift, listing := f.vacancy(t, f.ward, f.ann, 10)
	s, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "cover"}, urgent)
	if err != nil || s.HolderID != f.cat.ID {
		t.Fatalf("Reassign = %+v, %v", s, err)
	}
	if got := f.listing(t, listing); got.State != trade.Expired {
		t.Errorf("listing = %+v, want expired", got)
	}
	if ds := f.decisions(t, shift); len(ds) != 1 || ds[0].holder != "" || ds[0].taker != f.cat.ID {
		t.Errorf("decisions = %+v, want one with no holder", ds)
	}
	if !f.told(t, f.sam, notice.KindShiftReassigned, shift) {
		t.Errorf("Sam, Cat's home approver, was not told")
	}
}

// D20: Reassign locks the shift before it looks for the listing, so a
// Release that holds the shift's lock is waited for and its listing
// expired, not missed.
func TestReassignWaitsForARelease(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	var l trade.Listing
	err := f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		l, err = trade.Release(ctx, tx, f.ann.ID, shift, trade.Offer{}, at(1, 0))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Reassign(ctx, tx, f.pat.ID, shift, f.cat.ID, trade.Decision{Reason: "x"}, urgent)
		return err
	})
	if err != nil {
		t.Fatalf("Reassign after the release = %v", err)
	}
	if got := f.listing(t, l.ID); got.State != trade.Expired {
		t.Errorf("listing = %+v, want expired", got)
	}
}

// writeDecision writes a reassignment with no listing or request, and
// only with a reason, as trade_decisions' checks demand.
func TestWriteDecisionOfAReassignment(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, shift)
		if err != nil {
			return err
		}
		if err := trade.WriteReassignment(ctx, tx, s, trade.Listing{}, f.cat.ID, f.pat.ID, " ", urgent); !errors.Is(err, trade.ErrReasonRequired) {
			t.Errorf("no reason: WriteReassignment = %v, want ErrReasonRequired", err)
		}
		if err := trade.WriteReassignment(ctx, tx, s, l, f.cat.ID, f.pat.ID, "x", urgent); !errors.Is(err, trade.ErrMismatch) {
			t.Errorf("with a listing: WriteReassignment = %v, want ErrMismatch", err)
		}
		if err := trade.WriteReassignment(ctx, tx, s, trade.Listing{}, "", f.pat.ID, "x", urgent); !errors.Is(err, trade.ErrMismatch) {
			t.Errorf("no taker: WriteReassignment = %v, want ErrMismatch", err)
		}
		if err := trade.WriteReassignment(ctx, tx, s, trade.Listing{}, f.cat.ID, f.pat.ID, "x", urgent); err != nil {
			t.Errorf("WriteReassignment = %v", err)
		}
		var nulls bool
		if err := tx.QueryRow(ctx, `SELECT listing_id IS NULL AND request_id IS NULL FROM trade_decisions
			WHERE shift_id = $1 AND outcome = 'reassigned'`, shift).Scan(&nulls); err != nil || !nulls {
			t.Errorf("stored reassignment: listing and request NULL = %v, %v", nulls, err)
		}
		return nil
	})
}
