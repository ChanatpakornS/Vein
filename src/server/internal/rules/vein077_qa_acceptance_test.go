package rules_test

// QA acceptance tests for VEIN-077 (AC-42, AC-43): rules.Check on
// PostgreSQL, judged against the story and the Plan 7 open-question
// defaults (question 4: the holder runs only the trade quota; question 7:
// Draft shifts do not count in the taker's schedule). newTrading and its
// helpers come from check_test.go.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// q77Secondary adds a unit under the root and makes it one of p's
// secondary units, returning the unit and p as read again.
func q77Secondary(t *testing.T, f trading, p people.Person, name string) (org.Unit, people.Person) {
	t.Helper()
	var u org.Unit
	var again people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		var err error
		if u, err = org.AddUnit(ctx, tx, f.org.RootUnitID, name); err != nil {
			return err
		}
		if err = people.AddSecondary(ctx, tx, p.ID, u.ID); err != nil {
			return err
		}
		again, err = people.Get(ctx, tx, p.ID)
		return err
	})
	return u, again
}

// AC-42: the rules run on the taker's whole schedule across all their
// units, including a secondary unit outside the shift's branch of the tree.
func TestAC42QATakersScheduleSpansEveryUnit(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true)
	icu, cat := q77Secondary(t, f, f.cat, "ICU")

	t.Run("AC-42/a published shift in a secondary unit overlaps the trade", func(t *testing.T) {
		f.add(t, icu.ID, cat, f.morning, november, 10, true)
		r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.cat.ID})
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, r, rules.Overlap, rules.Taker); got.Passed || got.Actual != "1" {
			t.Errorf("overlap = %+v, want a failure with 1 overlapping shift from ICU", got)
		}
		if r.Outcome() != rules.Blocked {
			t.Errorf("Outcome = %s, want block", r.Outcome())
		}
	})
}

// Default 7 (D9): Draft shifts do not count in the taker's schedule, for
// any rule. Each case is a Draft shift that would break a Block rule if it
// counted.
func TestAC42QADraftShiftsDoNotCount(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true) // 07:00-15:00 on the 10th
	req := rules.Request{ShiftID: shift, TakerID: f.cat.ID}

	// Cat's home-ward November roster stays a Draft: an overlapping
	// morning on the 10th and a night on the 9th ending at 06:00 on the
	// 10th, an hour before the trade.
	f.add(t, f.ward5b.ID, f.cat, f.morning, november, 10, false)
	f.add(t, f.ward5b.ID, f.cat, f.night, november, 9, false)

	r, err := f.check(t, req)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-42/a Draft shift at the same time is no overlap", func(t *testing.T) {
		if got := result(t, r, rules.Overlap, rules.Taker); !got.Passed || got.Actual != "0" {
			t.Errorf("overlap = %+v, want a pass with 0", got)
		}
	})
	t.Run("AC-42/a Draft shift an hour before does not break rest", func(t *testing.T) {
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed {
			t.Errorf("rest = %+v, want a pass", got)
		}
	})
	t.Run("AC-42/Draft shifts add no days or duty", func(t *testing.T) {
		if got := result(t, r, rules.Days, rules.Taker); got.Actual != "1" {
			t.Errorf("days = %+v, want 1", got)
		}
		if got := result(t, r, rules.Duty, rules.Taker); got.Actual != "480" {
			t.Errorf("duty = %+v, want the trade's own 480 minutes", got)
		}
	})
	t.Run("AC-42/with only Drafts around it, the trade passes", func(t *testing.T) {
		if r.Outcome() != rules.Pass {
			t.Errorf("Outcome = %s, report %+v; want pass", r.Outcome(), r)
		}
	})
}

// AC-42: every result records the rule, the limit and the actual value;
// the holder runs the quota rules, which default 4 reads as the trade
// quota alone; the taker's trade quota counts the trades given.
func TestAC42QAResultsAndQuotas(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true)
	f.add(t, f.ward5b.ID, f.cat, f.night, november, 9, true)

	t.Run("AC-42/every result records the rule, the limit and the actual value", func(t *testing.T) {
		r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.cat.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Results) == 0 {
			t.Fatal("no results")
		}
		for _, x := range r.Results {
			if x.Rule == "" || x.Side == "" {
				t.Errorf("result %+v has no rule or side", x)
			}
			if x.Measure == "" { // Eligibility: as eligibility.Failure gives them
				continue
			}
			if x.Limit == "" || x.Actual == "" {
				t.Errorf("result %+v lacks a limit or an actual value", x)
			}
		}
	})
	t.Run("AC-42/the holder runs only the trade quota", func(t *testing.T) {
		r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.cat.ID, HolderTrades: 3})
		if err != nil {
			t.Fatal(err)
		}
		var holder []rules.Result
		for _, x := range r.Results {
			if x.Side == rules.Holder {
				holder = append(holder, x)
			}
		}
		if len(holder) != 1 || holder[0].Rule != rules.TradeQuota {
			t.Fatalf("holder results = %+v, want the trade quota only", holder)
		}
		if !holder[0].Passed || holder[0].Actual != "4" || holder[0].Limit != "4" {
			t.Errorf("holder's trade quota = %+v, want a pass at 4 of 4", holder[0])
		}
	})
	t.Run("AC-42/the taker's trade quota counts this trade", func(t *testing.T) {
		at, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.cat.ID, TakerTrades: 3})
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, at, rules.TradeQuota, rules.Taker); !got.Passed || got.Actual != "4" {
			t.Errorf("taker's trade quota = %+v, want a pass at 4", got)
		}
		over, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.cat.ID, TakerTrades: 4})
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, over, rules.TradeQuota, rules.Taker); got.Passed || got.Actual != "5" || got.Severity != rules.Override {
			t.Errorf("taker's trade quota = %+v, want an Override failure at 5", got)
		}
	})
}

// AC-43: the holder's settings resolve at the shift's unit and their own
// home unit, the stricter applying, as the taker's do.
func TestAC43QAHolderSettingsTakeTheStricterUnit(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	// Cat holds a 5B shift, so 5B is the shift's unit and 5A is Ann's home.
	shift := f.add(t, f.ward5b.ID, f.cat, f.morning, november, 10, true)
	if err := f.set(t, rules.Row{UnitID: f.ward5b.ID, Rule: rules.TradeQuota, Setting: rules.Setting{Severity: rules.Override, Limit: 10}}); err != nil {
		t.Fatal(err)
	}
	if err := f.set(t, rules.Row{UnitID: f.ward.ID, Rule: rules.TradeQuota, Setting: rules.Setting{Severity: rules.Override, Limit: 2}}); err != nil {
		t.Fatal(err)
	}
	r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.ann.ID, TakerTrades: 2, HolderTrades: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-43/the taker's home unit's lower quota applies", func(t *testing.T) {
		if got := result(t, r, rules.TradeQuota, rules.Taker); got.Passed || got.Limit != "2" {
			t.Errorf("taker's trade quota = %+v, want a failure at Ward 5A's 2", got)
		}
	})
	t.Run("AC-43/the holder at home in the shift's unit gets that unit's quota", func(t *testing.T) {
		if got := result(t, r, rules.TradeQuota, rules.Holder); !got.Passed || got.Limit != "10" {
			t.Errorf("holder's trade quota = %+v, want a pass at Ward 5B's 10", got)
		}
	})
}
