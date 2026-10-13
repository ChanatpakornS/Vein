package rules_test

// QA acceptance tests for VEIN-074 (AC-41, AC-42, AC-44, AC-45, AC-46):
// rules.Evaluate judged against the story's Given/When/Then, the plan's
// Task 2 and the Plan 7 open-question defaults. Helpers shift, only, trade,
// evaluate, result, at, h and bangkok come from the package's other tests.

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

const q74Min = time.Minute

// q74Failing returns, for each of the six settable checks, a trade that
// fails that check alone under Nursing's limits.
func q74Failing() map[rules.Rule]rules.Input {
	out := map[rules.Rule]rules.Input{}
	// Rest: 10h after a night that ends 08:00.
	out[rules.Rest] = trade(shift("n", "บ", at(10, 18, 0), 5*h),
		[]rules.Shift{shift("o", "ด", at(9, 20, 0), 12*h)}, nil)
	// Duty: 8h then 30 min break then 5h = 13h30.
	out[rules.Duty] = trade(shift("n", "บ", at(10, 15, 30), 5*h),
		[]rules.Shift{shift("o", "ช", at(10, 7, 0), 8*h)}, nil)
	// Week: six 10h shifts and a traded 10h shift in 7 days = 70h.
	var week []rules.Shift
	for d := 1; d <= 6; d++ {
		week = append(week, shift(fmt.Sprint("w", d), "ช", at(d, 6, 0), 10*h))
	}
	out[rules.Week] = trade(shift("n", "ช", at(7, 6, 0), 10*h), week, nil)
	// Days: an eighth day in a row.
	var run []rules.Shift
	for d := 1; d <= 7; d++ {
		run = append(run, shift(fmt.Sprint("d", d), "ช", at(d, 7, 0), 8*h))
	}
	out[rules.Days] = trade(shift("n", "ช", at(8, 7, 0), 8*h), run, nil)
	// TypeQuota: a third double shift in November.
	tq := []rules.Shift{
		shift("m2", "ช", at(2, 7, 0), 8*h), shift("a2", "บ", at(2, 15, 0), 8*h),
		shift("m4", "ช", at(4, 7, 0), 8*h), shift("a4", "บ", at(4, 15, 0), 8*h),
		shift("m20", "ช", at(20, 7, 0), 8*h),
	}
	out[rules.TypeQuota] = trade(shift("n", "บ", at(20, 15, 0), 8*h), tq, nil)
	// TradeQuota: a fifth trade.
	in := trade(shift("n", "ช", at(20, 7, 0), 8*h), nil, nil)
	in.Taker.Trades = 4
	out[rules.TradeQuota] = in
	return out
}

// AC-41: what each severity of a failing check does to Outcome, CanRequest
// and CanApprove, for each of the six settable checks.
func TestAC41QAEachSeverityOnEveryCheck(t *testing.T) {
	nursing := rules.Defaults(rules.Nursing)
	type want struct {
		outcome                  rules.Outcome
		request, approve, forced bool
	}
	wants := map[rules.Severity]want{
		rules.Block:    {rules.Blocked, false, false, false},
		rules.Override: {rules.NeedOverride, true, false, true},
		rules.Warn:     {rules.Warned, true, true, true},
		rules.Off:      {rules.Pass, true, true, true},
	}
	for rule, in := range q74Failing() {
		for _, sev := range rules.Severities {
			t.Run(fmt.Sprintf("AC-41/%s at %s", rule, sev), func(t *testing.T) {
				s := nursing[rule]
				s.Severity = sev
				in := in
				in.Taker.Settings = only(rule, s)
				r := evaluate(t, in)
				w := wants[sev]
				if r.Outcome() != w.outcome || r.CanRequest() != w.request || r.CanApprove(false) != w.approve ||
					r.CanApprove(true) != w.forced {
					t.Errorf("Outcome %s, CanRequest %v, CanApprove %v / override %v; want %+v; results %+v",
						r.Outcome(), r.CanRequest(), r.CanApprove(false), r.CanApprove(true), w, r.Results)
				}
				ran := slices.ContainsFunc(r.Results, func(x rules.Result) bool { return x.Rule == rule })
				if sev == rules.Off && ran {
					t.Errorf("%s is Off but has a result", rule)
				}
				if sev != rules.Off {
					got := result(t, r, rule, rules.Taker)
					if got.Passed || got.Severity != sev {
						t.Errorf("%s = %+v, want a %s failure", rule, got, sev)
					}
				}
			})
		}
	}
}

// AC-41: the strictest failure decides; a passing check does not count.
func TestAC41QAMixedSeverities(t *testing.T) {
	nursing := rules.Defaults(rules.Nursing)
	// Rest and Week both fail in one trade: six 10h shifts end 16:00 on
	// days 1–6, and the trade runs 02:00–12:00 on day 7, after 10h of rest,
	// making 70h in the week.
	var week []rules.Shift
	for d := 1; d <= 6; d++ {
		week = append(week, shift(fmt.Sprint("w", d), "ช", at(d, 6, 0), 10*h))
	}
	s := shift("n", "ช", at(7, 2, 0), 10*h)
	for _, c := range []struct {
		name                     string
		rest, week               rules.Severity
		outcome                  rules.Outcome
		request, approve, forced bool
	}{
		{"AC-41/Block and Override failing is Block", rules.Block, rules.Override, rules.Blocked, false, false, false},
		{"AC-41/Override and Warn failing is Override", rules.Warn, rules.Override, rules.NeedOverride, true, false, true},
		{"AC-41/Warn and Warn failing is Warn", rules.Warn, rules.Warn, rules.Warned, true, true, true},
		{"AC-41/Warn with the other Off is Warn", rules.Off, rules.Warn, rules.Warned, true, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			settings := only(rules.Rest, rules.Setting{Severity: c.rest, Limit: nursing[rules.Rest].Limit})
			settings[rules.Week] = rules.Setting{Severity: c.week, Limit: nursing[rules.Week].Limit}
			r := evaluate(t, trade(s, week, settings))
			if c.rest != rules.Off {
				if got := result(t, r, rules.Rest, rules.Taker); got.Passed {
					t.Fatalf("setup: rest = %+v, want a failure", got)
				}
			}
			if got := result(t, r, rules.Week, rules.Taker); got.Passed {
				t.Fatalf("setup: week = %+v, want a failure", got)
			}
			if r.Outcome() != c.outcome || r.CanRequest() != c.request || r.CanApprove(false) != c.approve ||
				r.CanApprove(true) != c.forced {
				t.Errorf("Outcome %s, CanRequest %v, CanApprove %v / override %v; want %s %v %v %v",
					r.Outcome(), r.CanRequest(), r.CanApprove(false), r.CanApprove(true), c.outcome, c.request, c.approve, c.forced)
			}
		})
	}
	t.Run("AC-41/a holder's failing trade quota at Block blocks the request", func(t *testing.T) {
		in := trade(shift("n", "ช", at(20, 7, 0), 8*h), nil, nursing)
		hs := rules.Defaults(rules.Nursing)
		hs[rules.TradeQuota] = rules.Setting{Severity: rules.Block, Limit: 4}
		in.Holder = &rules.Party{Person: nurse, Trades: 4, Settings: hs}
		r := evaluate(t, in)
		if r.Outcome() != rules.Blocked || r.CanRequest() || r.CanApprove(true) {
			t.Errorf("Outcome %s, CanRequest %v, CanApprove(override) %v; want block, false, false",
				r.Outcome(), r.CanRequest(), r.CanApprove(true))
		}
	})
	for _, c := range []struct {
		name string
		mod  func(in *rules.Input)
		rule rules.Rule
	}{
		{"AC-41/a failing cutoff is Block whatever the settings", func(in *rules.Input) { in.Now = in.Shift.Start.Add(-h) }, rules.Cutoff},
		{"AC-41/an overlap is Block whatever the settings", func(in *rules.Input) {
			in.Taker.Schedule = []rules.Shift{shift("o", "ช", in.Shift.Start.Add(h), 8*h)}
		}, rules.Overlap},
		{"AC-41/an eligibility failure is Block whatever the settings", func(in *rules.Input) { in.Shift.TrackID = "medicine" }, rules.Eligibility},
	} {
		t.Run(c.name, func(t *testing.T) {
			allWarn := rules.Defaults(rules.Nursing)
			for _, r := range rules.Checks {
				s := allWarn[r]
				s.Severity = rules.Warn
				allWarn[r] = s
			}
			in := trade(shift("n", "ช", at(20, 7, 0), 8*h), nil, allWarn)
			c.mod(&in)
			r := evaluate(t, in)
			got := result(t, r, c.rule, rules.Taker)
			if got.Passed || got.Severity != rules.Block || r.Outcome() != rules.Blocked || r.CanRequest() || r.CanApprove(true) {
				t.Errorf("%s = %+v, Outcome %s; want a Block failure that blocks", c.rule, got, r.Outcome())
			}
		})
	}
	t.Run("AC-41/every check passing is Pass", func(t *testing.T) {
		r := evaluate(t, trade(shift("n", "ช", at(20, 7, 0), 8*h), nil, nursing))
		if r.Outcome() != rules.Pass || !r.CanRequest() || !r.CanApprove(false) {
			t.Errorf("Outcome %s, CanRequest %v, CanApprove %v; want pass, true, true", r.Outcome(), r.CanRequest(), r.CanApprove(false))
		}
	})
}

// AC-42: results come in the order eligibility, cutoff and overlap, the
// taker's six checks, then the holder; each records rule, limit and actual.
func TestAC42QAOrderAndEveryResultsRuleLimitAndActual(t *testing.T) {
	nursing := rules.Defaults(rules.Nursing)
	s := shift("n", "ช", at(20, 7, 0), 8*h)
	prior := shift("p", "ด", at(19, 14, 0), 8*h) // ends 22:00: 9h rest
	in := trade(s, []rules.Shift{prior}, nursing)
	in.Taker.Trades = 1
	in.Holder = &rules.Party{Person: nurse, Trades: 2, Settings: nursing}
	in.Now = s.Start.Add(-48 * h)

	t.Run("AC-42/the order of results and each one's rule, limit and actual value", func(t *testing.T) {
		r := evaluate(t, in)
		type row struct {
			rule          rules.Rule
			side          rules.Side
			sev           rules.Severity
			passed        bool
			measure       rules.Measure
			limit, actual string
			detail        string
		}
		want := []row{
			{rules.Eligibility, rules.Taker, rules.Block, true, "", "", "", ""},
			{rules.Cutoff, rules.Taker, rules.Block, true, rules.Minutes, "1440", "2880", ""},
			{rules.Overlap, rules.Taker, rules.Block, true, rules.Count, "0", "0", ""},
			{rules.Rest, rules.Taker, rules.Block, false, rules.Minutes, "660", "540", ""},
			{rules.Duty, rules.Taker, rules.Block, true, rules.Minutes, "720", "480", ""},
			{rules.Week, rules.Taker, rules.Override, true, rules.Minutes, "3600", "960", ""},
			{rules.Days, rules.Taker, rules.Block, true, rules.Count, "7", "2", ""},
			{rules.TypeQuota, rules.Taker, rules.Override, true, rules.Count, "2", "0", "ช+บ"},
			{rules.TradeQuota, rules.Taker, rules.Override, true, rules.Count, "4", "2", ""},
			{rules.TradeQuota, rules.Holder, rules.Override, true, rules.Count, "4", "3", ""},
		}
		var got []row
		for _, x := range r.Results {
			got = append(got, row{x.Rule, x.Side, x.Severity, x.Passed, x.Measure, x.Limit, x.Actual, x.Detail})
		}
		if !slices.Equal(got, want) {
			t.Errorf("results =\n%+v\nwant\n%+v", got, want)
		}
	})
	t.Run("AC-42/failing eligibility comes first and the other checks still run", func(t *testing.T) {
		far := in
		far.Shift.UnitID = "hospital"
		r := evaluate(t, far)
		var order []rules.Rule
		for _, x := range r.Results {
			if len(order) == 0 || order[len(order)-1] != x.Rule {
				order = append(order, x.Rule)
			}
		}
		want := []rules.Rule{rules.Eligibility, rules.Cutoff, rules.Overlap, rules.Rest, rules.Duty, rules.Week,
			rules.Days, rules.TypeQuota, rules.TradeQuota}
		if !slices.Equal(order, want) {
			t.Errorf("rule order = %v, want %v", order, want)
		}
		if last := r.Results[len(r.Results)-1]; last.Side != rules.Holder {
			t.Errorf("last result = %+v, want the holder's", last)
		}
	})
	t.Run("AC-42/rest with no other duty passes with no actual value", func(t *testing.T) {
		got := result(t, evaluate(t, trade(s, nil, nursing)), rules.Rest, rules.Taker)
		if !got.Passed || got.Actual != "" || got.Limit != "660" {
			t.Errorf("rest = %+v, want a pass, limit 660, no actual", got)
		}
	})
}

// q74Limits are the default limits of AC-44's two columns, in minutes for
// rest, duty and week.
var q74Limits = map[rules.Profile]struct{ rest, duty, week, days, double, trades int }{
	rules.Nursing:  {11 * 60, 12 * 60, 60 * 60, 7, 2, 4},
	rules.Medicine: {8 * 60, 24 * 60, 80 * 60, 7, 2, 4},
}

// AC-46, AC-44: every rule at its exact default limit, one minute or one
// count either side, for Nursing and for Medicine.
func TestAC46QAEveryRuleAtItsDefaultLimitInBothColumns(t *testing.T) {
	type tc struct {
		name   string
		rule   rules.Rule
		in     rules.Input
		pass   bool
		limit  string
		actual string
	}
	for _, p := range rules.Profiles {
		d := rules.Defaults(p)
		lim := q74Limits[p]
		var cases []tc
		for _, delta := range []int{-1, 0, 1} {
			// Rest: a night ends 08:00 on the 10th; the trade starts after a
			// gap of the limit plus delta minutes.
			gap := time.Duration(lim.rest+delta) * q74Min
			cases = append(cases, tc{fmt.Sprintf("rest of %d min", lim.rest+delta), rules.Rest,
				trade(shift("n", "บ", at(10, 8, 0).Add(gap), 4*h), []rules.Shift{shift("o", "ด", at(9, 20, 0), 12*h)}, nil),
				delta >= 0, fmt.Sprint(lim.rest), fmt.Sprint(lim.rest + delta)})
			// Duty: 8h, a 30-minute break, then the rest of the limit.
			tail := time.Duration(lim.duty+delta)*q74Min - 8*h - 30*q74Min
			cases = append(cases, tc{fmt.Sprintf("duty of %d min", lim.duty+delta), rules.Duty,
				trade(shift("n", "บ", at(10, 15, 30), tail), []rules.Shift{shift("o", "ช", at(10, 7, 0), 8*h)}, nil),
				delta <= 0, fmt.Sprint(lim.duty), fmt.Sprint(lim.duty + delta)})
			// Week: six equal shifts on days 1–6 and a 4h trade on day 7.
			each := (time.Duration(lim.week)*q74Min - 4*h) / 6
			var week []rules.Shift
			for day := 1; day <= 6; day++ {
				week = append(week, shift(fmt.Sprint("w", day), "ช", at(day, 6, 0), each))
			}
			cases = append(cases, tc{fmt.Sprintf("week of %d min", lim.week+delta), rules.Week,
				trade(shift("n", "ช", at(7, 7, 0), 4*h+time.Duration(delta)*q74Min), week, nil),
				delta <= 0, fmt.Sprint(lim.week), fmt.Sprint(lim.week + delta)})
			// Days: a run of limit+delta days ending with the trade.
			n := lim.days + delta
			var run []rules.Shift
			for day := 1; day < n; day++ {
				run = append(run, shift(fmt.Sprint("d", day), "ช", at(day, 7, 0), 8*h))
			}
			cases = append(cases, tc{fmt.Sprintf("%d days in a row", n), rules.Days,
				trade(shift("n", "ช", at(n, 7, 0), 8*h), run, nil),
				delta <= 0, fmt.Sprint(lim.days), fmt.Sprint(n)})
			// TypeQuota: the trade makes the (limit+delta)th double shift.
			k := lim.double + delta
			var tq []rules.Shift
			for i := 1; i < k; i++ {
				tq = append(tq, shift(fmt.Sprint("m", i), "ช", at(i*2, 7, 0), 8*h), shift(fmt.Sprint("a", i), "บ", at(i*2, 15, 0), 8*h))
			}
			tq = append(tq, shift("m20", "ช", at(20, 7, 0), 8*h))
			cases = append(cases, tc{fmt.Sprintf("double shift number %d", k), rules.TypeQuota,
				trade(shift("n", "บ", at(20, 15, 0), 8*h), tq, nil),
				delta <= 0, fmt.Sprint(lim.double), fmt.Sprint(k)})
			// TradeQuota: this trade is number limit+delta in the month.
			in := trade(shift("n", "ช", at(20, 7, 0), 8*h), nil, nil)
			in.Taker.Trades = lim.trades + delta - 1
			cases = append(cases, tc{fmt.Sprintf("trade number %d", lim.trades+delta), rules.TradeQuota,
				in, delta <= 0, fmt.Sprint(lim.trades), fmt.Sprint(lim.trades + delta)})
		}
		for _, c := range cases {
			verdict := "fails"
			if c.pass {
				verdict = "passes"
			}
			t.Run(fmt.Sprintf("AC-46/%s/%s %s", p, c.name, verdict), func(t *testing.T) {
				in := c.in
				in.Taker.Settings = only(c.rule, d[c.rule])
				got := result(t, evaluate(t, in), c.rule, rules.Taker)
				if got.Passed != c.pass || got.Limit != c.limit || got.Actual != c.actual || got.Severity != d[c.rule].Severity {
					t.Errorf("%s = %+v, want passed %v, limit %s, actual %s, severity %s",
						c.rule, got, c.pass, c.limit, c.actual, d[c.rule].Severity)
				}
			})
		}
	}
}

// AC-45: a gap under 1 hour joins two shifts into one duty; a gap of 1 hour
// does not, and is then rest.
func TestAC45QAContinuousDutyGapThroughEvaluate(t *testing.T) {
	settings := only(rules.Duty, rules.Defaults(rules.Nursing)[rules.Duty])
	for _, c := range []struct {
		name   string
		gap    time.Duration
		actual string
	}{
		{"AC-45/a 59-minute gap is one duty", 59 * q74Min, fmt.Sprint(8*60 + 59 + 4*60)},
		{"AC-45/a 60-minute gap ends the duty", h, fmt.Sprint(4 * 60)},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := shift("n", "บ", at(10, 15, 0).Add(c.gap), 4*h)
			got := result(t, evaluate(t, trade(s, []rules.Shift{shift("o", "ช", at(10, 7, 0), 8*h)}, settings)), rules.Duty, rules.Taker)
			if got.Actual != c.actual {
				t.Errorf("duty = %+v, want actual %s", got, c.actual)
			}
		})
	}
}

// Default 6 (D8): a check fails only where the trade adds to it.
func TestAC42QAFailsOnlyWhereTheTradeAdds(t *testing.T) {
	nursing := rules.Defaults(rules.Nursing)
	// Days 1–9: a nine-day run of 10h shifts at 06:00, which also holds a
	// 70h week and, on day 1, a 13h duty and a 2h rest.
	var bad []rules.Shift
	for d := 1; d <= 9; d++ {
		bad = append(bad, shift(fmt.Sprint("b", d), "ช", at(d, 6, 0), 10*h))
	}
	bad = append(bad, shift("b1x", "บ", at(1, 16, 30), 2*h+30*q74Min)) // day 1: 06:00–19:00 one duty
	bad = append(bad, shift("b2x", "บ", at(2, 18, 0), 4*h))            // day 2: 2h after 16:00
	// Three double shifts, over the quota of 2.
	bad = append(bad,
		shift("q3", "บ", at(3, 16, 30), 4*h), shift("q4", "บ", at(4, 16, 30), 4*h))

	far := shift("n", "ช", at(25, 7, 0), 8*h)
	for _, rule := range []rules.Rule{rules.Rest, rules.Duty, rules.Week, rules.Days, rules.TypeQuota} {
		t.Run(fmt.Sprintf("AC-42/%s broken elsewhere does not fail a trade far from it", rule), func(t *testing.T) {
			in := trade(far, bad, only(rule, nursing[rule]))
			got := result(t, evaluate(t, in), rule, rules.Taker)
			if !got.Passed {
				t.Errorf("%s = %+v, want a pass", rule, got)
			}
		})
	}
	t.Run("AC-42/setup: the schedule really breaks the rules where it is", func(t *testing.T) {
		// A trade inside the bad stretch, on day 5, which adds to the duty,
		// the window and the day's double shift. Day 5 is already worked, so
		// it adds no day and Days is not probed here: the next subtest proves
		// the run's breach with day 10, a day the trade adds.
		near := shift("n", "บ", at(5, 16, 30), 2*h+30*q74Min)
		for _, rule := range []rules.Rule{rules.Duty, rules.Week, rules.TypeQuota} {
			got := result(t, evaluate(t, trade(near, bad, only(rule, nursing[rule]))), rule, rules.Taker)
			if got.Passed {
				t.Errorf("%s = %+v, want a failure where the trade joins the stretch", rule, got)
			}
		}
	})
	t.Run("AC-42/a trade that lengthens a run already too long fails", func(t *testing.T) {
		got := result(t, evaluate(t, trade(shift("n", "ช", at(10, 6, 0), 10*h), bad, only(rules.Days, nursing[rules.Days]))),
			rules.Days, rules.Taker)
		if got.Passed || got.Actual != "10" {
			t.Errorf("days = %+v, want a failure at 10", got)
		}
	})
	t.Run("AC-42/a shift whose code is in no quota line gives no type-quota result", func(t *testing.T) {
		r := evaluate(t, trade(shift("n", "ด", at(5, 22, 0), 8*h), bad, only(rules.TypeQuota, nursing[rules.TypeQuota])))
		if slices.ContainsFunc(r.Results, func(x rules.Result) bool { return x.Rule == rules.TypeQuota }) {
			t.Errorf("results = %+v, want no type-quota result for a ด shift", r.Results)
		}
	})
}

// Default 5 (D6): exactly the cutoff fails. The cutoff is the organisation's
// (AC-08), always Block, whichever column the track uses.
func TestAC46QACutoffAtExactly24Hours(t *testing.T) {
	s := shift("n", "ช", at(20, 7, 0), 8*h)
	for _, p := range rules.Profiles {
		for _, c := range []struct {
			left   time.Duration
			pass   bool
			actual string
		}{
			{24*h + q74Min, true, "1441"},
			{24 * h, false, "1440"},
			{24*h - q74Min, false, "1439"},
			{0, false, "0"},
		} {
			t.Run(fmt.Sprintf("AC-46/%s/cutoff with %s left", p, c.left), func(t *testing.T) {
				in := trade(s, nil, rules.Defaults(p))
				in.Now = s.Start.Add(-c.left)
				got := result(t, evaluate(t, in), rules.Cutoff, rules.Taker)
				if got.Passed != c.pass || got.Actual != c.actual || got.Limit != "1440" || got.Severity != rules.Block ||
					got.Measure != rules.Minutes {
					t.Errorf("cutoff = %+v, want passed %v, Block, limit 1440, actual %s minutes", got, c.pass, c.actual)
				}
			})
		}
	}
}

// Default 4 (D10): the holder is checked only for the trade quota.
func TestAC42QAHolderGetsOnlyTheTradeQuota(t *testing.T) {
	s := shift("n", "ช", at(20, 7, 0), 8*h)
	// The holder's schedule breaks every rule around the shift, and their
	// settings are all Block: none of it may count.
	var holderSchedule []rules.Shift
	for d := 10; d <= 19; d++ {
		holderSchedule = append(holderSchedule, shift(fmt.Sprint("h", d), "ช", at(d, 6, 0), 12*h))
	}
	holderSchedule = append(holderSchedule, s, shift("hb", "บ", at(20, 15, 30), 8*h))
	strict := rules.Defaults(rules.Nursing)
	for _, r := range rules.Checks {
		x := strict[r]
		x.Severity = rules.Block
		strict[r] = x
	}
	holderResults := func(r rules.Report) []rules.Result {
		var out []rules.Result
		for _, x := range r.Results {
			if x.Side == rules.Holder {
				out = append(out, x)
			}
		}
		return out
	}
	for _, c := range []struct {
		trades int
		pass   bool
		actual string
	}{{2, true, "3"}, {3, true, "4"}, {4, false, "5"}} {
		t.Run(fmt.Sprintf("AC-42/holder with %d trades has only a trade-quota result", c.trades), func(t *testing.T) {
			in := trade(s, nil, rules.Defaults(rules.Nursing))
			in.Holder = &rules.Party{Person: nurse, Schedule: holderSchedule, Trades: c.trades, Settings: strict}
			got := holderResults(evaluate(t, in))
			if len(got) != 1 || got[0].Rule != rules.TradeQuota || got[0].Passed != c.pass || got[0].Actual != c.actual ||
				got[0].Limit != "4" || got[0].Severity != rules.Block {
				t.Errorf("holder results = %+v, want one Block trade quota, passed %v, %s of 4", got, c.pass, c.actual)
			}
		})
	}
	t.Run("AC-42/a holder whose trade quota is Off has no result", func(t *testing.T) {
		in := trade(s, nil, rules.Defaults(rules.Nursing))
		hs := rules.Defaults(rules.Nursing)
		hs[rules.TradeQuota] = rules.Setting{Severity: rules.Off, Limit: 4}
		in.Holder = &rules.Party{Person: nurse, Trades: 50, Settings: hs}
		if got := holderResults(evaluate(t, in)); len(got) != 0 {
			t.Errorf("holder results = %+v, want none", got)
		}
	})
	t.Run("AC-42/a holder needs only a trade-quota setting", func(t *testing.T) {
		in := trade(s, nil, rules.Defaults(rules.Nursing))
		in.Holder = &rules.Party{Person: nurse, Trades: 0,
			Settings: rules.Settings{rules.TradeQuota: {Severity: rules.Override, Limit: 4}}}
		if got := holderResults(evaluate(t, in)); len(got) != 1 || !got[0].Passed {
			t.Errorf("holder results = %+v, want one passing trade quota", got)
		}
	})
}

// Default 2 (D3): "ชบ ≤ 2" counts days in the calendar month of the
// shift's date with both a ช and a บ shift.
func TestAC45QADoubleShiftsByCalendarMonth(t *testing.T) {
	settings := only(rules.TypeQuota, rules.Defaults(rules.Nursing)[rules.TypeQuota])
	day := func(m time.Month, d, hh int) time.Time { return time.Date(2026, m, d, hh, 0, 0, 0, bangkok) }
	double := func(id string, m time.Month, d int) []rules.Shift {
		return []rules.Shift{shift(id+"m", "ช", day(m, d, 7), 8*h), shift(id+"a", "บ", day(m, d, 15), 8*h)}
	}
	check := func(t *testing.T, s rules.Shift, schedule []rules.Shift, pass bool, actual string) {
		t.Helper()
		got := result(t, evaluate(t, trade(s, schedule, settings)), rules.TypeQuota, rules.Taker)
		if got.Passed != pass || got.Actual != actual || got.Limit != "2" || got.Detail != "ช+บ" {
			t.Errorf("type quota = %+v, want passed %v, %s of 2, ช+บ", got, pass, actual)
		}
	}
	t.Run("AC-45/two doubles at the end of October do not count on 1 November", func(t *testing.T) {
		sched := append(append(double("o30", time.October, 30), double("o31", time.October, 31)...),
			shift("n1m", "ช", day(time.November, 1, 7), 8*h))
		check(t, shift("n", "บ", day(time.November, 1, 15), 8*h), sched, true, "1")
	})
	t.Run("AC-45/doubles in December do not count in November", func(t *testing.T) {
		sched := append(append(double("d1", time.December, 1), double("d2", time.December, 2)...),
			shift("n30m", "ช", day(time.November, 30, 7), 8*h))
		check(t, shift("n", "บ", day(time.November, 30, 15), 8*h), sched, true, "1")
	})
	t.Run("AC-45/a traded ช that completes a double counts", func(t *testing.T) {
		sched := append(append(double("a", time.November, 2), double("b", time.November, 4)...),
			shift("n20a", "บ", day(time.November, 20, 15), 8*h))
		check(t, shift("n", "ช", day(time.November, 20, 7), 8*h), sched, false, "3")
	})
	t.Run("AC-45/two ช shifts on one day are not a double", func(t *testing.T) {
		sched := append(append(double("a", time.November, 2), double("b", time.November, 4)...),
			shift("n20m", "ช", day(time.November, 20, 0), 6*h))
		check(t, shift("n", "ช", day(time.November, 20, 7), 8*h), sched, true, "2")
	})
	t.Run("AC-45/a day with ช, บ and another ช counts once", func(t *testing.T) {
		sched := append(double("a", time.November, 2), shift("x", "ช", day(time.November, 2, 0), 6*h),
			shift("n20m", "ช", day(time.November, 20, 7), 8*h))
		check(t, shift("n", "บ", day(time.November, 20, 15), 8*h), sched, true, "2")
	})
}
