package rules_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// tree is Hospital → Surgery → Ward 5A, Ward 5B, and Hospital → Medicine →
// Ward 3A, with Surgery and Medicine boundaries, as in AC-24.
var tree = func() *org.Tree {
	t, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital", Boundary: true},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery", Boundary: true},
		{ID: "5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine", Boundary: true},
		{ID: "3a", ParentID: "medicine", Name: "Ward 3A"},
	})
	if err != nil {
		panic(err)
	}
	return t
}()

// nurse is an RN at home in Ward 5A with a secondary membership in Ward 3A.
var nurse = eligibility.Person{TrackID: "nursing", RankLevel: 1, UnitIDs: []string{"5a", "3a"}}

// shift is a Nursing shift of Ward 5A with code, starting at start and
// lasting d.
func shift(id, code string, start time.Time, d time.Duration) rules.Shift {
	return rules.Shift{ID: id, UnitID: "5a", TrackID: "nursing", MinRankLevel: 1, Code: code,
		Start: start, End: start.Add(d)}
}

// only returns Nursing's defaults with every check but rule Off, and rule
// set to set.
func only(rule rules.Rule, set rules.Setting) rules.Settings {
	s := rules.Defaults(rules.Nursing)
	for _, r := range rules.Checks {
		s[r] = rules.Setting{Severity: rules.Off}
	}
	s[rule] = set
	return s
}

// trade is the nurse taking s, with schedule and settings, two weeks before
// it, with the default cutoff.
func trade(s rules.Shift, schedule []rules.Shift, settings rules.Settings) rules.Input {
	return rules.Input{Tree: tree, Shift: s, Now: s.Start.Add(-14 * 24 * h), CutoffHours: 24, Zone: bangkok,
		Taker: rules.Party{Person: nurse, Schedule: schedule, Settings: settings}}
}

// evaluate runs rules.Evaluate and fails the test on an error.
func evaluate(t *testing.T, in rules.Input) rules.Report {
	t.Helper()
	r, err := rules.Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// result returns the report's one result for rule and side.
func result(t *testing.T, r rules.Report, rule rules.Rule, side rules.Side) rules.Result {
	t.Helper()
	var found []rules.Result
	for _, x := range r.Results {
		if x.Rule == rule && x.Side == side {
			found = append(found, x)
		}
	}
	if len(found) != 1 {
		t.Fatalf("results for %s %s = %+v, want one", side, rule, found)
	}
	return found[0]
}

// AC-44: a new organisation's rules are the defaults of AC-44, for Nursing
// and for Medicine.
func TestAC44TheDefaultsOfANewOrganisation(t *testing.T) {
	double := []rules.Quota{{Codes: []string{"ช", "บ"}, Max: 2}}
	for _, c := range []struct {
		profile rules.Profile
		want    rules.Settings
	}{
		{rules.Nursing, rules.Settings{
			rules.Rest: {Severity: rules.Block, Limit: 11 * 60}, rules.Duty: {Severity: rules.Block, Limit: 12 * 60},
			rules.Week: {Severity: rules.Override, Limit: 60 * 60}, rules.Days: {Severity: rules.Block, Limit: 7},
			rules.TypeQuota: {Severity: rules.Override, Quotas: double}, rules.TradeQuota: {Severity: rules.Override, Limit: 4},
			rules.Reason: {On: false}, rules.OnTop: {On: true},
		}},
		{rules.Medicine, rules.Settings{
			rules.Rest: {Severity: rules.Block, Limit: 8 * 60}, rules.Duty: {Severity: rules.Block, Limit: 24 * 60},
			rules.Week: {Severity: rules.Override, Limit: 80 * 60}, rules.Days: {Severity: rules.Block, Limit: 7},
			rules.TypeQuota: {Severity: rules.Override, Quotas: double}, rules.TradeQuota: {Severity: rules.Override, Limit: 4},
			rules.Reason: {On: false}, rules.OnTop: {On: true},
		}},
	} {
		t.Run("AC-44/"+string(c.profile), func(t *testing.T) {
			got := rules.Defaults(c.profile)
			if len(got) != len(rules.Settable) {
				t.Errorf("Defaults has %d rules, want the %d settable ones", len(got), len(rules.Settable))
			}
			for _, r := range rules.Settable {
				if !got[r].Equal(c.want[r]) {
					t.Errorf("%s = %+v, want %+v", r, got[r], c.want[r])
				}
			}
		})
	}
	t.Run("AC-44/eligibility, overlap and the cutoff are always on at Block", func(t *testing.T) {
		s := shift("new", "ช", at(20, 7, 0), 8*h)
		r := evaluate(t, trade(s, nil, rules.Defaults(rules.Nursing)))
		for _, rule := range []rules.Rule{rules.Eligibility, rules.Overlap, rules.Cutoff} {
			if got := result(t, r, rule, rules.Taker); got.Severity != rules.Block || !got.Passed {
				t.Errorf("%s = %+v, want a passing Block check", rule, got)
			}
		}
		if r.Outcome() != rules.Pass {
			t.Errorf("Outcome = %s, want pass", r.Outcome())
		}
	})
}

// AC-41: a failing Block check prevents the request, the pick and the
// approval; Override allows the request and the pick but approval needs an
// override; Warn only warns; Off is not checked.
func TestAC41Severities(t *testing.T) {
	night := shift("night", "ด", at(9, 20, 0), 12*h) // ends 08:00 on the 10th
	s := shift("new", "บ", at(10, 18, 0), 5*h)       // 10h of rest
	for _, c := range []struct {
		severity                 rules.Severity
		outcome                  rules.Outcome
		request, approve, forced bool
	}{
		{rules.Block, rules.Blocked, false, false, false},
		{rules.Override, rules.NeedOverride, true, false, true},
		{rules.Warn, rules.Warned, true, true, true},
		{rules.Off, rules.Pass, true, true, true},
	} {
		t.Run("AC-41/"+string(c.severity), func(t *testing.T) {
			r := evaluate(t, trade(s, []rules.Shift{night}, only(rules.Rest, rules.Setting{Severity: c.severity, Limit: 11 * 60})))
			if r.Outcome() != c.outcome || r.CanRequest() != c.request || r.CanApprove(false) != c.approve ||
				r.CanApprove(true) != c.forced {
				t.Errorf("Outcome %s, CanRequest %v, CanApprove %v, with override %v; want %s, %v, %v, %v",
					r.Outcome(), r.CanRequest(), r.CanApprove(false), r.CanApprove(true), c.outcome, c.request, c.approve, c.forced)
			}
			ran := slices.ContainsFunc(r.Results, func(x rules.Result) bool { return x.Rule == rules.Rest })
			if ran == (c.severity == rules.Off) {
				t.Errorf("rest checked = %v at %s", ran, c.severity)
			}
		})
	}
}

// AC-42: the rules run on the taker's whole schedule after the trade,
// across all their units; the trade quota also runs for the holder; every
// result records the rule, the limit and the actual value.
func TestAC42RulesRunOnTheTakersWholeScheduleAfterTheTrade(t *testing.T) {
	s := shift("new", "ช", at(10, 7, 0), 8*h)
	elsewhere := shift("3a-night", "ด", at(9, 22, 0), 8*h) // Ward 3A, ends 06:00
	elsewhere.UnitID = "3a"
	nursing := rules.Defaults(rules.Nursing)

	t.Run("AC-42/a shift in another unit counts, with the limit and the actual value", func(t *testing.T) {
		r := evaluate(t, trade(s, []rules.Shift{elsewhere}, nursing))
		got := result(t, r, rules.Rest, rules.Taker)
		if got.Passed || got.Severity != rules.Block || got.Measure != rules.Minutes || got.Limit != "660" || got.Actual != "60" {
			t.Errorf("rest = %+v, want a Block failure, limit 660, actual 60 minutes", got)
		}
	})
	t.Run("AC-42/the traded shift already in the schedule counts once", func(t *testing.T) {
		r := evaluate(t, trade(s, []rules.Shift{s}, nursing))
		if got := result(t, r, rules.Overlap, rules.Taker); !got.Passed {
			t.Errorf("overlap = %+v, want the shift not to overlap itself", got)
		}
		if got := result(t, r, rules.Duty, rules.Taker); got.Actual != "480" {
			t.Errorf("duty = %+v, want 480 minutes", got)
		}
	})
	t.Run("AC-42/a failure elsewhere in the schedule does not fail the trade", func(t *testing.T) {
		// Two shifts on the 1st with 2h between them break the minimum
		// rest; the new shift is nine days later.
		early := shift("a", "ช", at(1, 7, 0), 8*h)
		late := shift("b", "ด", at(1, 17, 0), 8*h)
		r := evaluate(t, trade(s, []rules.Shift{early, late}, nursing))
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed {
			t.Errorf("rest = %+v, want a pass", got)
		}
	})
	t.Run("AC-42/the trade quota runs for the holder too", func(t *testing.T) {
		in := trade(s, nil, nursing)
		in.Taker.Trades = 1
		in.Holder = &rules.Party{Person: nurse, Trades: 4, Settings: nursing}
		r := evaluate(t, in)
		if got := result(t, r, rules.TradeQuota, rules.Taker); !got.Passed || got.Actual != "2" {
			t.Errorf("taker's trade quota = %+v, want a pass at 2", got)
		}
		if got := result(t, r, rules.TradeQuota, rules.Holder); got.Passed || got.Actual != "5" || got.Limit != "4" {
			t.Errorf("holder's trade quota = %+v, want a failure, 5 over 4", got)
		}
		if r.Outcome() != rules.NeedOverride {
			t.Errorf("Outcome = %s, want override", r.Outcome())
		}
	})
	t.Run("AC-42/a vacancy has no holder to check", func(t *testing.T) {
		r := evaluate(t, trade(s, nil, nursing))
		if slices.ContainsFunc(r.Results, func(x rules.Result) bool { return x.Side == rules.Holder }) {
			t.Errorf("results = %+v, want none for a holder", r.Results)
		}
	})
	t.Run("AC-42/every failing eligibility check is a Block result", func(t *testing.T) {
		far := s
		far.UnitID = "hospital" // above the nurse's level, outside 3A's boundary
		r := evaluate(t, trade(far, nil, nursing))
		var checks []string
		for _, x := range r.Results {
			if x.Rule == rules.Eligibility {
				if x.Passed || x.Severity != rules.Block || x.Limit == "" || x.Actual == "" {
					t.Errorf("eligibility = %+v, want a Block failure with its limit and actual value", x)
				}
				checks = append(checks, x.Detail+"@"+x.UnitID)
			}
		}
		if want := []string{"boundary@5a", "level@5a", "boundary@3a", "level@3a"}; !slices.Equal(checks, want) {
			t.Errorf("eligibility failures = %v, want %v", checks, want)
		}
		if r.CanRequest() {
			t.Error("CanRequest = true, want false")
		}
	})
	t.Run("AC-42/a missing setting is an error, never a pass", func(t *testing.T) {
		partial := rules.Defaults(rules.Nursing)
		delete(partial, rules.Week)
		if _, err := rules.Evaluate(trade(s, nil, partial)); !errors.Is(err, rules.ErrMissingSetting) {
			t.Errorf("err = %v, want ErrMissingSetting", err)
		}
	})
}

// AC-46: every M1 rule passes at its exact limit and fails one step beyond.
func TestAC46EveryRuleAtItsExactLimit(t *testing.T) {
	m := time.Minute
	week := func(last time.Duration) []rules.Shift {
		var out []rules.Shift
		for d := 1; d <= 7; d++ {
			out = append(out, shift(fmt.Sprint("w", d), "ช", at(d, 7, 0), 8*h))
		}
		return append(out, shift("w8", "บ", at(7, 16, 0), last))
	}
	run := func(days int) []rules.Shift {
		var out []rules.Shift
		for d := 1; d < days; d++ {
			out = append(out, shift(fmt.Sprint("d", d), "ช", at(d, 7, 0), 8*h))
		}
		return out
	}
	doubles := func(n int) []rules.Shift {
		var out []rules.Shift
		for d := 1; d <= n; d++ {
			out = append(out, shift(fmt.Sprint("m", d), "ช", at(d*2, 7, 0), 8*h), shift(fmt.Sprint("a", d), "บ", at(d*2, 15, 0), 8*h))
		}
		return out
	}
	nursing := rules.Defaults(rules.Nursing)
	for _, c := range []struct {
		name     string
		rule     rules.Rule
		shift    rules.Shift
		schedule []rules.Shift
		trades   int
		now      time.Time
		pass     bool
		actual   string
	}{
		{"AC-46/rest of exactly 11h00 passes", rules.Rest, shift("n", "บ", at(10, 19, 0), 4*h),
			[]rules.Shift{shift("o", "ด", at(9, 20, 0), 12*h)}, 0, time.Time{}, true, "660"},
		{"AC-46/rest of 10h59 fails", rules.Rest, shift("n", "บ", at(10, 18, 59), 4*h),
			[]rules.Shift{shift("o", "ด", at(9, 20, 0), 12*h)}, 0, time.Time{}, false, "659"},
		{"AC-46/a duty of exactly 12h passes", rules.Duty, shift("n", "บ", at(10, 15, 30), 3*h+30*m),
			[]rules.Shift{shift("o", "ช", at(10, 7, 0), 8*h)}, 0, time.Time{}, true, "720"},
		{"AC-46/a duty of 12h01 fails", rules.Duty, shift("n", "บ", at(10, 15, 30), 3*h+31*m),
			[]rules.Shift{shift("o", "ช", at(10, 7, 0), 8*h)}, 0, time.Time{}, false, "721"},
		{"AC-46/exactly 60h in 168h passes", rules.Week, shift("w8", "บ", at(7, 16, 0), 4*h),
			week(4 * h), 0, time.Time{}, true, "3600"},
		{"AC-46/60h01 in 168h fails", rules.Week, shift("w8", "บ", at(7, 16, 0), 4*h+m),
			week(4*h + m), 0, time.Time{}, false, "3601"},
		{"AC-46/exactly 7 days in a row passes", rules.Days, shift("n", "ช", at(7, 7, 0), 8*h),
			run(7), 0, time.Time{}, true, "7"},
		{"AC-46/8 days in a row fails", rules.Days, shift("n", "ช", at(8, 7, 0), 8*h),
			run(8), 0, time.Time{}, false, "8"},
		{"AC-46/a second double shift in a month passes", rules.TypeQuota, shift("n", "บ", at(20, 15, 0), 8*h),
			append(doubles(1), shift("nm", "ช", at(20, 7, 0), 8*h)), 0, time.Time{}, true, "2"},
		{"AC-46/a third double shift in a month fails", rules.TypeQuota, shift("n", "บ", at(20, 15, 0), 8*h),
			append(doubles(2), shift("nm", "ช", at(20, 7, 0), 8*h)), 0, time.Time{}, false, "3"},
		{"AC-46/a shift that makes no double shift passes over the quota", rules.TypeQuota, shift("n", "บ", at(20, 15, 0), 8*h),
			doubles(3), 0, time.Time{}, true, "3"},
		{"AC-46/a fourth trade in a month passes", rules.TradeQuota, shift("n", "ช", at(20, 7, 0), 8*h),
			nil, 3, time.Time{}, true, "4"},
		{"AC-46/a fifth trade in a month fails", rules.TradeQuota, shift("n", "ช", at(20, 7, 0), 8*h),
			nil, 4, time.Time{}, false, "5"},
		{"AC-46/24h01 before the start is before the cutoff", rules.Cutoff, shift("n", "ช", at(20, 7, 0), 8*h),
			nil, 0, at(19, 6, 59), true, "1441"},
		{"AC-46/exactly 24h before the start the cutoff is reached", rules.Cutoff, shift("n", "ช", at(20, 7, 0), 8*h),
			nil, 0, at(19, 7, 0), false, "1440"},
		{"AC-46/a shift that starts as another ends does not overlap", rules.Overlap, shift("n", "บ", at(20, 15, 0), 8*h),
			[]rules.Shift{shift("o", "ช", at(20, 7, 0), 8*h)}, 0, time.Time{}, true, "0"},
		{"AC-46/a shift that starts a minute before another ends overlaps", rules.Overlap, shift("n", "บ", at(20, 14, 59), 8*h),
			[]rules.Shift{shift("o", "ช", at(20, 7, 0), 8*h)}, 0, time.Time{}, false, "1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			settings := nursing
			if c.rule.Known() {
				settings = only(c.rule, nursing[c.rule])
			}
			in := trade(c.shift, c.schedule, settings)
			in.Taker.Trades = c.trades
			if !c.now.IsZero() {
				in.Now = c.now
			}
			got := result(t, evaluate(t, in), c.rule, rules.Taker)
			if got.Passed != c.pass || got.Actual != c.actual {
				t.Errorf("%s = %+v, want passed %v, actual %s", c.rule, got, c.pass, c.actual)
			}
		})
	}
}

// AC-45: the quotas count the calendar month of the shift's date; the trade
// quota counts the party's trades given or taken, plus this one.
func TestAC45QuotasCountTheCalendarMonthOfTheShiftsDate(t *testing.T) {
	oct := func(day, hh int) time.Time { return time.Date(2026, time.October, day, hh, 0, 0, 0, bangkok) }
	october := []rules.Shift{
		shift("o1", "ช", oct(30, 7), 8*h), shift("o2", "บ", oct(30, 15), 8*h),
		shift("o3", "ช", oct(31, 7), 8*h), shift("o4", "บ", oct(31, 15), 8*h),
	}
	s := shift("n", "บ", at(20, 15, 0), 8*h)
	schedule := append(slices.Clone(october), shift("nm", "ช", at(20, 7, 0), 8*h))
	settings := only(rules.TypeQuota, rules.Defaults(rules.Nursing)[rules.TypeQuota])

	t.Run("AC-45/double shifts of the month before do not count", func(t *testing.T) {
		got := result(t, evaluate(t, trade(s, schedule, settings)), rules.TypeQuota, rules.Taker)
		if !got.Passed || got.Actual != "1" || got.Limit != "2" || got.Detail != "ช+บ" {
			t.Errorf("type quota = %+v, want a pass, 1 of 2, for ช+บ", got)
		}
	})
	t.Run("AC-45/a shift dated the 31st counts in its own month", func(t *testing.T) {
		last := shift("n", "บ", oct(31, 15), 8*h)
		got := result(t, evaluate(t, trade(last, october, settings)), rules.TypeQuota, rules.Taker)
		if !got.Passed || got.Actual != "2" {
			t.Errorf("type quota = %+v, want a pass at 2", got)
		}
	})
	t.Run("AC-45/the trade quota counts the given trades and this one", func(t *testing.T) {
		in := trade(s, nil, only(rules.TradeQuota, rules.Defaults(rules.Nursing)[rules.TradeQuota]))
		in.Taker.Trades = 2
		if got := result(t, evaluate(t, in), rules.TradeQuota, rules.Taker); !got.Passed || got.Actual != "3" {
			t.Errorf("trade quota = %+v, want a pass at 3", got)
		}
	})
}

// AC-42: a span whose end is not after its start holds no time. The measures
// leave it out of the schedule (VEIN-073), so overlap does too; as the traded
// shift it cannot be judged, so Evaluate refuses it rather than pass it.
func TestAC42ShiftsWithNoTime(t *testing.T) {
	s := shift("new", "ช", at(10, 7, 0), 8*h)
	nursing := rules.Defaults(rules.Nursing)

	t.Run("AC-42/an inverted shift in the schedule overlaps nothing", func(t *testing.T) {
		bad := shift("bad", "ด", at(10, 10, 0), 0)
		bad.End = at(10, 9, 0) // ends before it starts, inside s
		r := evaluate(t, trade(s, []rules.Shift{bad}, nursing))
		if got := result(t, r, rules.Overlap, rules.Taker); !got.Passed || got.Actual != "0" {
			t.Errorf("overlap = %+v, want a pass at 0", got)
		}
		if r.Outcome() != rules.Pass {
			t.Errorf("Outcome = %s, want pass", r.Outcome())
		}
	})
	for _, c := range []struct {
		name string
		d    time.Duration
	}{
		{"AC-42/a traded shift that ends as it starts is an error", 0},
		{"AC-42/a traded shift that ends before it starts is an error", -h},
	} {
		t.Run(c.name, func(t *testing.T) {
			bad := shift("new", "ช", at(10, 7, 0), c.d)
			if _, err := rules.Evaluate(trade(bad, nil, nursing)); !errors.Is(err, rules.ErrInvalidShift) {
				t.Errorf("err = %v, want ErrInvalidShift", err)
			}
		})
	}
}

// AC-41: a severity that is empty or not one of AC-41's four is an error,
// never a silent pass, for the taker's checks and the holder's trade quota.
func TestAC41AnInvalidSeverityIsAnError(t *testing.T) {
	s := shift("new", "ช", at(20, 7, 0), 8*h)
	for _, sev := range []rules.Severity{"", "maybe", "Block"} {
		for _, rule := range rules.Checks {
			t.Run(fmt.Sprintf("AC-41/taker's %s at %q", rule, sev), func(t *testing.T) {
				settings := rules.Defaults(rules.Nursing)
				x := settings[rule]
				x.Severity = sev
				settings[rule] = x
				if _, err := rules.Evaluate(trade(s, nil, settings)); !errors.Is(err, rules.ErrInvalidSetting) {
					t.Errorf("err = %v, want ErrInvalidSetting", err)
				}
			})
		}
		t.Run(fmt.Sprintf("AC-41/holder's trade quota at %q", sev), func(t *testing.T) {
			in := trade(s, nil, rules.Defaults(rules.Nursing))
			in.Holder = &rules.Party{Person: nurse, Trades: 9,
				Settings: rules.Settings{rules.TradeQuota: {Severity: sev, Limit: 4}}}
			if _, err := rules.Evaluate(in); !errors.Is(err, rules.ErrInvalidSetting) {
				t.Errorf("err = %v, want ErrInvalidSetting", err)
			}
		})
	}
	t.Run("AC-41/a negative limit is an error", func(t *testing.T) {
		settings := rules.Defaults(rules.Nursing)
		settings[rules.Duty] = rules.Setting{Severity: rules.Block, Limit: -1}
		if _, err := rules.Evaluate(trade(s, nil, settings)); !errors.Is(err, rules.ErrInvalidSetting) {
			t.Errorf("err = %v, want ErrInvalidSetting", err)
		}
	})
	t.Run("AC-41/a limit too large for a duration is an error", func(t *testing.T) {
		settings := rules.Defaults(rules.Nursing)
		settings[rules.Rest] = rules.Setting{Severity: rules.Block, Limit: math.MaxInt}
		if _, err := rules.Evaluate(trade(s, nil, settings)); !errors.Is(err, rules.ErrInvalidSetting) {
			t.Errorf("err = %v, want ErrInvalidSetting", err)
		}
	})
}

// Default 6 (D8): rest fails only on a side whose gap the trade makes new
// or shorter.
func TestAC42RestCountsOnlyTheGapsTheTradeShortens(t *testing.T) {
	settings := only(rules.Rest, rules.Defaults(rules.Nursing)[rules.Rest])
	night := shift("night", "ด", at(9, 20, 0), 12*h) // ends 08:00 on the 10th
	late := shift("late", "บ", at(10, 15, 0), 8*h)   // 7h after the night: already short
	next := shift("next", "ช", at(11, 5, 0), 8*h)
	for _, c := range []struct {
		name     string
		s        rules.Shift
		schedule []rules.Shift
		pass     bool
		actual   string
	}{
		// S joins late's duty at its end; the 7h gap before it is unchanged.
		{"AC-42/a trade that joins the end of a duty after a short rest passes",
			shift("new", "ด", at(10, 23, 30), 4*h), []rules.Shift{night, late}, true, "420"},
		// S joins late's duty at its start, cutting the gap to 6h.
		{"AC-42/a trade that joins the start of that duty and cuts the rest fails",
			shift("new", "ช", at(10, 14, 0), h), []rules.Shift{night, late}, false, "360"},
		// S stands alone 10h after the night and 6h before next.
		{"AC-42/a trade between two duties is judged on both new gaps",
			shift("new", "ช", at(10, 18, 0), 5*h), []rules.Shift{night, next}, false, "360"},
		// S joins late's end; the duty after comes 12h after S ends.
		{"AC-42/a new gap at the limit passes beside an unchanged short one",
			shift("new", "ด", at(10, 23, 30), 4*h),
			[]rules.Shift{night, late, shift("next", "ช", at(11, 15, 30), 8*h)}, true, "720"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := result(t, evaluate(t, trade(c.s, c.schedule, settings)), rules.Rest, rules.Taker)
			if got.Passed != c.pass || got.Actual != c.actual {
				t.Errorf("rest = %+v, want passed %v, actual %s", got, c.pass, c.actual)
			}
		})
	}
}

// Default 6 (D8): duty fails only when the trade makes the duty that holds
// it longer, or makes a new one, over the limit.
func TestAC42DutyFailsOnlyWhenTheTradeLengthensIt(t *testing.T) {
	settings := only(rules.Duty, rules.Defaults(rules.Nursing)[rules.Duty])
	// A 13h duty: 06:00–12:00, a 30-minute break, 12:30–19:00.
	long := []rules.Shift{shift("a", "ช", at(10, 6, 0), 6*h), shift("b", "บ", at(10, 12, 30), 6*h+30*time.Minute)}
	// Two duties, 06:00–11:00 and 13:00–19:00, with a 2h break.
	split := []rules.Shift{shift("a", "ช", at(10, 6, 0), 5*h), shift("b", "บ", at(10, 13, 0), 6*h)}
	for _, c := range []struct {
		name     string
		s        rules.Shift
		schedule []rules.Shift
		pass     bool
		actual   string
	}{
		{"AC-42/a trade inside a duty already too long passes",
			shift("new", "ด", at(10, 12, 0), 30*time.Minute), long, true, "780"},
		{"AC-42/a trade that lengthens a duty already too long fails",
			shift("new", "ด", at(10, 19, 30), h), long, false, "870"},
		{"AC-42/a trade that joins two duties into one too long fails",
			shift("new", "ด", at(10, 11, 30), h), split, false, "780"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := result(t, evaluate(t, trade(c.s, c.schedule, settings)), rules.Duty, rules.Taker)
			if got.Passed != c.pass || got.Actual != c.actual {
				t.Errorf("duty = %+v, want passed %v, actual %s", got, c.pass, c.actual)
			}
		})
	}
}

// AC-45: a shift counts toward a quota on the day and in the month its
// Start falls on in the organisation's zone.
func TestAC45TheQuotaMonthComesFromTheStartInTheZone(t *testing.T) {
	settings := only(rules.TypeQuota, rules.Defaults(rules.Nursing)[rules.TypeQuota])
	// 23:30 UTC on 31 October is 06:30 on 1 November in Bangkok.
	s := shift("n", "บ", time.Date(2026, time.October, 31, 23, 30, 0, 0, time.UTC), 4*h)
	octoberUTC := []rules.Shift{
		shift("o1", "ช", time.Date(2026, time.October, 2, 1, 0, 0, 0, time.UTC), 2*h),
		shift("o2", "บ", time.Date(2026, time.October, 2, 4, 0, 0, 0, time.UTC), 2*h),
		shift("o3", "ช", time.Date(2026, time.October, 3, 1, 0, 0, 0, time.UTC), 2*h),
		shift("o4", "บ", time.Date(2026, time.October, 3, 4, 0, 0, 0, time.UTC), 2*h),
	}
	sameDay := shift("nm", "ช", at(1, 11, 0), 4*h) // 1 November in Bangkok, 04:00 UTC
	t.Run("AC-45/in Bangkok the shift is in November", func(t *testing.T) {
		in := trade(s, append(slices.Clone(octoberUTC), sameDay), settings)
		got := result(t, evaluate(t, in), rules.TypeQuota, rules.Taker)
		if !got.Passed || got.Actual != "1" {
			t.Errorf("type quota = %+v, want a pass at 1", got)
		}
	})
	t.Run("AC-45/with no zone the shift is in October, by UTC", func(t *testing.T) {
		late := shift("om", "ช", time.Date(2026, time.October, 31, 10, 0, 0, 0, time.UTC), 4*h)
		in := trade(s, append(slices.Clone(octoberUTC), late), settings)
		in.Zone = nil
		got := result(t, evaluate(t, in), rules.TypeQuota, rules.Taker)
		if got.Passed || got.Actual != "3" {
			t.Errorf("type quota = %+v, want a failure at 3", got)
		}
	})
	t.Run("AC-45/a shift with no time does not count toward a quota", func(t *testing.T) {
		empty := shift("e", "ช", at(5, 7, 0), 0)
		sched := []rules.Shift{empty, shift("x", "บ", at(5, 15, 0), 8*h),
			shift("m2", "ช", at(2, 7, 0), 8*h), shift("a2", "บ", at(2, 15, 0), 8*h),
			shift("nm", "บ", at(20, 15, 0), 8*h)}
		got := result(t, evaluate(t, trade(shift("n", "ช", at(20, 7, 0), 8*h), sched, settings)), rules.TypeQuota, rules.Taker)
		if !got.Passed || got.Actual != "2" {
			t.Errorf("type quota = %+v, want a pass at 2", got)
		}
	})
}

// AC-42: input Evaluate cannot judge is an error, never a pass.
func TestAC42InvalidInputIsAnError(t *testing.T) {
	s := shift("new", "ช", at(20, 7, 0), 8*h)
	nursing := rules.Defaults(rules.Nursing)
	for _, c := range []struct {
		name string
		mod  func(in *rules.Input)
	}{
		{"AC-42/a negative cutoff is an error", func(in *rules.Input) { in.CutoffHours = -1 }},
		{"AC-42/a cutoff too large for a duration is an error", func(in *rules.Input) { in.CutoffHours = math.MaxInt }},
		{"AC-42/a zero Now is an error", func(in *rules.Input) { in.Now = time.Time{} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := trade(s, nil, nursing)
			c.mod(&in)
			if _, err := rules.Evaluate(in); !errors.Is(err, rules.ErrInvalidInput) {
				t.Errorf("err = %v, want ErrInvalidInput", err)
			}
		})
	}
}

// AC-42: a traded shift with no ID drops only its own copy from the
// schedule, not every shift that has no ID.
func TestAC42AShiftWithNoIDDropsOnlyItself(t *testing.T) {
	s := shift("", "ช", at(10, 7, 0), 8*h)
	other := shift("", "ด", at(9, 22, 0), 8*h) // ends 06:00: 1h of rest
	r := evaluate(t, trade(s, []rules.Shift{s, other}, rules.Defaults(rules.Nursing)))
	if got := result(t, r, rules.Overlap, rules.Taker); !got.Passed {
		t.Errorf("overlap = %+v, want the shift not to overlap itself", got)
	}
	if got := result(t, r, rules.Rest, rules.Taker); got.Passed || got.Actual != "60" {
		t.Errorf("rest = %+v, want a failure at 60", got)
	}
}

// Default 6 (D8): days in a row fails only when the trade adds a working
// day; a shift on days already worked passes, however long the run.
func TestAC42DaysPassWhenTheTradeAddsNoDay(t *testing.T) {
	settings := only(rules.Days, rules.Defaults(rules.Nursing)[rules.Days])
	var run []rules.Shift
	for d := 1; d <= 9; d++ {
		run = append(run, shift(fmt.Sprint("d", d), "ช", at(d, 7, 0), 8*h))
	}
	for _, c := range []struct {
		name   string
		s      rules.Shift
		pass   bool
		actual string
	}{
		{"AC-42/a shift on a day of a run already too long passes", shift("new", "บ", at(5, 17, 0), 4*h), true, "9"},
		{"AC-42/a night across two worked days passes", shift("new", "ด", at(5, 23, 0), 8*h), true, "9"},
		{"AC-42/a shift that adds a day to the run fails", shift("new", "ช", at(10, 7, 0), 8*h), false, "10"},
		{"AC-42/a night that runs into a new day fails", shift("new", "ด", at(9, 23, 0), 8*h), false, "10"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := result(t, evaluate(t, trade(c.s, run, settings)), rules.Days, rules.Taker)
			if got.Passed != c.pass || got.Actual != c.actual {
				t.Errorf("days = %+v, want passed %v, actual %s", got, c.pass, c.actual)
			}
		})
	}
}
