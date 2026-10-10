package rules

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// Shift is the part of a shift the rules need.
type Shift struct {
	ID           string
	UnitID       string
	TrackID      string
	MinRankLevel int
	// Code is the shift type's code, which TypeQuota counts.
	Code string
	// Start and End bound the shift. The quotas count it on the date, and
	// in the calendar month, its Start falls on in Input.Zone (AC-45).
	Start, End time.Time
}

func (s Shift) span() Span { return Span{Start: s.Start, End: s.End} }

// Party is one side of a trade: the taker, or the holder giving the shift.
type Party struct {
	Person eligibility.Person
	// Schedule is the taker's published shifts, in every unit (AC-42,
	// AC-45, D9); Plan 8 adds their approved and pending trades. It runs
	// from at least 64 days before the shift to 64 days after it and
	// across its whole month. The traded shift may be among them; Evaluate
	// counts it once. The holder's is not read: giving a
	// shift away adds to no check but the trade quota.
	Schedule []Shift
	// Trades is how many trades the party gave or took, approved or
	// pending, in the calendar month of the shift's date, this one not
	// counted (AC-45).
	Trades int
	// Settings are the party's settings for this trade: the stricter of
	// those at the shift's unit and at the party's home unit (AC-43).
	Settings Settings
}

// Input is one trade to check: Taker taking Shift from Holder.
type Input struct {
	Tree  *org.Tree
	Shift Shift
	Taker Party
	// Holder is nil for a vacancy, which has no one to give it.
	Holder *Party
	// Now is when the check runs, which the cutoff is measured from. It
	// must not be zero.
	Now time.Time
	// CutoffHours is the organisation's trade cutoff (AC-08), zero or more.
	CutoffHours int
	// Zone is the organisation's time zone, whose calendar days Days and
	// the quotas count (AC-45, AC-57). A nil Zone counts days in UTC.
	Zone *time.Location
}

// Side says whose schedule a result is about.
type Side string

// The sides of a trade.
const (
	Taker  Side = "taker"
	Holder Side = "holder"
)

// Measure is what a result's limit and actual value count.
type Measure string

// The measures.
const (
	Minutes Measure = "minutes"
	Count   Measure = "count"
)

// Result is one rule checked for one side: the rule, the limit and the
// actual value (AC-42). Eligibility gives one result per failing check, as
// package eligibility reports it, or one passing result.
type Result struct {
	Rule     Rule
	Side     Side
	Severity Severity
	Passed   bool
	// Measure is what Limit and Actual count; empty for Eligibility, whose
	// limit and actual value are as eligibility.Failure gives them.
	Measure Measure
	Limit   string
	// Actual is empty for Rest when the schedule has no other duty.
	Actual string
	// Detail is the eligibility check that failed, or a TypeQuota entry's
	// codes joined with "+".
	Detail string
	// UnitID is the membership an eligibility failure belongs to.
	UnitID string
}

// Outcome sums up a report (AC-29, AC-41).
type Outcome string

// The outcomes, from the best.
const (
	Pass         Outcome = "pass"     // every check passes
	Warned       Outcome = "warn"     // only Warn failures
	NeedOverride Outcome = "override" // an Override failure, no Block one
	Blocked      Outcome = "block"    // a Block failure
)

// Report is every result of one check.
type Report struct {
	Results []Result
}

// failed reports whether r has a failing result of severity s.
func (r Report) failed(s Severity) bool {
	return slices.ContainsFunc(r.Results, func(x Result) bool { return !x.Passed && x.Severity == s })
}

// Outcome returns the strictest severity among r's failures.
func (r Report) Outcome() Outcome {
	switch {
	case r.failed(Block):
		return Blocked
	case r.failed(Override):
		return NeedOverride
	case r.failed(Warn):
		return Warned
	}
	return Pass
}

// CanRequest reports whether the taker may request the shift, and the
// holder pick them: no check fails at Block (AC-41).
func (r Report) CanRequest() bool { return !r.failed(Block) }

// CanApprove reports whether an approver may approve: no check fails at
// Block, and an Override failure only with an override (AC-41, AC-37).
func (r Report) CanApprove(override bool) bool {
	return !r.failed(Block) && (override || !r.failed(Override))
}

// ErrMissingSetting reports a party whose Settings lack a check.
var ErrMissingSetting = errors.New("no setting for a rule")

// ErrInvalidSetting reports a setting Evaluate cannot judge with: a
// severity that is not one of Severities, or a limit that is negative or
// too large to measure. Such a setting is an error, never a pass.
var ErrInvalidSetting = errors.New("invalid setting")

// ErrInvalidInput reports input Evaluate cannot judge: a zero Now, or a
// CutoffHours that is negative or too large to measure.
var ErrInvalidInput = errors.New("invalid input")

// ErrInvalidShift reports a traded shift whose End is not after its Start:
// it holds no time, so no check can judge it.
var ErrInvalidShift = errors.New("shift does not end after it starts")

// Evaluate checks in: eligibility, overlap and the cutoff, at Block, then
// every check on the taker's whole schedule after the trade, and the trade
// quota for the holder (AC-41, AC-42, AC-44). A check that is Off gives no
// result. A check fails only where the trade adds to it: a rest, duty,
// window or run of days that holds the shift, or a month the shift counts
// in; a schedule that already broke a rule elsewhere does not fail the
// trade. Rest fails only on a side of the shift's duty whose gap the trade
// makes new or shorter; Duty fails only when the duty that holds the shift
// is new or longer than it was without it; Days fails only when the shift
// adds a day no other shift has time on. The shift-type quota cannot rise
// when a shift leaves a schedule, so it is not checked for the holder.
//
// A shift in the schedule whose End is not after its Start holds no time:
// it overlaps nothing and every measure leaves it out.
//
// Evaluate returns an error for a traded shift whose End is not after its
// Start (ErrInvalidShift), for a zero Now or a bad CutoffHours
// (ErrInvalidInput), for input eligibility cannot judge, for a party whose
// Settings lack a check (ErrMissingSetting), and for a party whose setting
// has a bad severity or limit (ErrInvalidSetting).
func Evaluate(in Input) (Report, error) {
	if !valid(in.Shift.span()) {
		return Report{}, fmt.Errorf("shift %s: %w", in.Shift.ID, ErrInvalidShift)
	}
	if in.Now.IsZero() {
		return Report{}, fmt.Errorf("now is zero: %w", ErrInvalidInput)
	}
	if in.CutoffHours < 0 || int64(in.CutoffHours) > math.MaxInt64/int64(time.Hour) {
		return Report{}, fmt.Errorf("cutoff of %d hours: %w", in.CutoffHours, ErrInvalidInput)
	}
	if in.Zone == nil {
		in.Zone = time.UTC
	}
	var out []Result
	add := func(r Result) { out = append(out, r) }

	el, err := eligibility.Evaluate(in.Tree, in.Taker.Person, eligibility.Shift{
		UnitID: in.Shift.UnitID, TrackID: in.Shift.TrackID, MinRankLevel: in.Shift.MinRankLevel})
	if err != nil {
		return Report{}, fmt.Errorf("eligibility: %w", err)
	}
	if el.Allowed {
		add(Result{Rule: Eligibility, Side: Taker, Severity: Block, Passed: true})
	}
	for _, f := range el.Failures {
		add(Result{Rule: Eligibility, Side: Taker, Severity: Block, Limit: f.Limit, Actual: f.Actual,
			Detail: string(f.Check), UnitID: f.UnitID})
	}

	left := in.Shift.Start.Sub(in.Now)
	cutoff := time.Duration(in.CutoffHours) * time.Hour
	add(Result{Rule: Cutoff, Side: Taker, Severity: Block, Passed: left > cutoff, Measure: Minutes,
		Limit: minutes(cutoff), Actual: minutes(left)})

	others := without(in.Taker.Schedule, in.Shift)
	overlaps := 0
	for _, o := range others {
		if valid(o.span()) && o.Start.Before(in.Shift.End) && in.Shift.Start.Before(o.End) {
			overlaps++
		}
	}
	add(Result{Rule: Overlap, Side: Taker, Severity: Block, Passed: overlaps == 0, Measure: Count,
		Limit: "0", Actual: strconv.Itoa(overlaps)})

	taker, err := checks(in, Taker, in.Taker, others)
	if err != nil {
		return Report{}, err
	}
	out = append(out, taker...)
	if in.Holder != nil {
		set, err := setting(in.Holder.Settings, TradeQuota)
		if err != nil {
			return Report{}, fmt.Errorf("%s: %w", Holder, err)
		}
		if r, on := tradeQuota(set, Holder, in.Holder.Trades); on {
			add(r)
		}
	}
	return Report{Results: out}, nil
}

// setting returns settings' setting for rule, checked: an error when it is
// missing, its severity is not one of Severities, or it is on and its limit
// is negative or too large to measure in minutes.
func setting(settings Settings, rule Rule) (Setting, error) {
	set, ok := settings[rule]
	if !ok {
		return Setting{}, fmt.Errorf("%s: %w", rule, ErrMissingSetting)
	}
	if !set.Severity.Valid() {
		return Setting{}, fmt.Errorf("%s: severity %q: %w", rule, set.Severity, ErrInvalidSetting)
	}
	if set.Severity != Off && (set.Limit < 0 || int64(set.Limit) > math.MaxInt64/int64(time.Minute)) {
		return Setting{}, fmt.Errorf("%s: limit %d: %w", rule, set.Limit, ErrInvalidSetting)
	}
	return set, nil
}

// checks runs the settable checks on party p's schedule after the trade:
// before, which does not hold the traded shift, with it added.
func checks(in Input, side Side, p Party, before []Shift) ([]Result, error) {
	prior := make([]Span, len(before))
	for i, s := range before {
		prior[i] = s.span()
	}
	s := in.Shift.span()
	after := append(slices.Clip(before), in.Shift)
	spans := with(prior, s)
	var out []Result
	for _, rule := range Checks {
		set, err := setting(p.Settings, rule)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", side, err)
		}
		if set.Severity == Off {
			continue
		}
		limit := time.Duration(set.Limit) * time.Minute
		r := Result{Rule: rule, Side: side, Severity: set.Severity, Measure: Minutes, Limit: strconv.Itoa(set.Limit)}
		switch rule {
		case Rest:
			rest, judged, ok := restAdded(prior, s)
			r.Passed = !ok || !judged || rest >= limit
			if ok {
				r.Actual = minutes(rest)
			}
		case Duty:
			d, longer := dutyAdded(prior, s)
			r.Passed, r.Actual = d <= limit || !longer, minutes(d)
		case Week:
			w := MostInWindow(spans, s)
			r.Passed, r.Actual = w <= limit, minutes(w)
		case Days:
			n := DaysInARow(spans, s, in.Zone)
			r.Measure, r.Passed, r.Actual = Count, n <= set.Limit || !newDay(prior, s, in.Zone), strconv.Itoa(n)
		case TypeQuota:
			out = append(out, typeQuotas(set, side, in.Shift, after, in.Zone)...)
			continue
		case TradeQuota:
			r, _ = tradeQuota(set, side, p.Trades)
		}
		out = append(out, r)
	}
	return out, nil
}

// tradeQuota checks the trade quota for a party with trades before this
// one; on is false when the rule is Off.
func tradeQuota(set Setting, side Side, trades int) (r Result, on bool) {
	if set.Severity == Off {
		return Result{}, false
	}
	n := trades + 1
	return Result{Rule: TradeQuota, Side: side, Severity: set.Severity, Passed: n <= set.Limit, Measure: Count,
		Limit: strconv.Itoa(set.Limit), Actual: strconv.Itoa(n)}, true
}

// typeQuotas checks each TypeQuota entry the shift's code is in: the days
// of the shift's month on which after holds a shift of every code of the
// entry, each shift on the date its Start falls on in loc. An entry fails
// only when the shift's own day is such a day. Shifts with no time are left
// out.
func typeQuotas(set Setting, side Side, s Shift, after []Shift, loc *time.Location) []Result {
	day := func(x Shift) string { return x.Start.In(loc).Format(time.DateOnly) }
	month := func(date string) string { return date[:len("2006-01")] }
	own := day(s)
	codesOn := map[string][]string{} // date → codes worked that day
	for _, a := range after {
		if d := day(a); valid(a.span()) && month(d) == month(own) {
			codesOn[d] = append(codesOn[d], a.Code)
		}
	}
	var out []Result
	for _, q := range set.Quotas {
		if !slices.Contains(q.Codes, s.Code) {
			continue
		}
		qualifies := func(date string) bool {
			for _, c := range q.Codes {
				if !slices.Contains(codesOn[date], c) {
					return false
				}
			}
			return true
		}
		n := 0
		for date := range codesOn {
			if qualifies(date) {
				n++
			}
		}
		out = append(out, Result{Rule: TypeQuota, Side: side, Severity: set.Severity,
			Passed: !qualifies(own) || n <= q.Max, Measure: Count, Limit: strconv.Itoa(q.Max), Actual: strconv.Itoa(n),
			Detail: strings.Join(q.Codes, "+")})
	}
	return out
}

// without returns schedule without shift s, in a new slice: the shifts
// with s's ID, or, when s has no ID, the shifts identical to it.
func without(schedule []Shift, s Shift) []Shift {
	out := make([]Shift, 0, len(schedule)+1)
	for _, x := range schedule {
		if !same(x, s) {
			out = append(out, x)
		}
	}
	return out
}

// same reports whether a and b are the same shift: the same ID, or, with
// no ID, the same in every field.
func same(a, b Shift) bool {
	if a.ID != "" || b.ID != "" {
		return a.ID == b.ID
	}
	return a.UnitID == b.UnitID && a.TrackID == b.TrackID && a.MinRankLevel == b.MinRankLevel &&
		a.Code == b.Code && a.Start.Equal(b.Start) && a.End.Equal(b.End)
}

// restAdded returns the rest next to the duty that holds s once it is
// added to prior, which does not hold it. Each side of that duty is judged
// only when its gap is new or shorter than it was without s: judged is
// whether any side is, and rest is the shortest judged gap, or the shortest
// gap when none is. ok is false when there is no other duty.
func restAdded(prior []Span, s Span) (rest time.Duration, judged, ok bool) {
	duties, i := dutyOf(prior, s)
	if i < 0 {
		return 0, false, false
	}
	before := Duties(prior)
	var shortest time.Duration
	side := func(gap time.Duration, shortened bool) {
		if !ok || gap < shortest {
			shortest, ok = gap, true
		}
		if shortened && (!judged || gap < rest) {
			rest, judged = gap, true
		}
	}
	if i > 0 {
		// duties[i-1] is a duty of prior too, as s is at least
		// ContinuousGap after it; without s its gap ran to the next one.
		end := duties[i-1].End
		next := slices.IndexFunc(before, func(d Span) bool { return d.Start.After(end) })
		gap := duties[i].Start.Sub(end)
		side(gap, next < 0 || gap < before[next].Start.Sub(end))
	}
	if i+1 < len(duties) {
		// Likewise duties[i+1]; without s its gap ran from the one before.
		start := duties[i+1].Start
		prev := slices.IndexFunc(before, func(d Span) bool { return !d.Start.Before(start) }) - 1
		gap := start.Sub(duties[i].End)
		side(gap, prev < 0 || gap < start.Sub(before[prev].End))
	}
	if !judged {
		rest = shortest
	}
	return rest, judged, ok
}

// newDay reports whether s has time on a day of loc that prior has none on.
func newDay(prior []Span, s Span, loc *time.Location) bool {
	worked := map[time.Time]bool{}
	for _, p := range prior {
		for _, d := range days(p, loc) {
			worked[d] = true
		}
	}
	return slices.ContainsFunc(days(s, loc), func(d time.Time) bool { return !worked[d] })
}

// dutyAdded returns the length of the duty that holds s once it is added
// to prior, which does not hold it, and whether that duty is new or longer
// than every duty of prior it takes in.
func dutyAdded(prior []Span, s Span) (d time.Duration, longer bool) {
	duties, i := dutyOf(prior, s)
	if i < 0 {
		return 0, false
	}
	held := duties[i]
	d = held.End.Sub(held.Start)
	for _, b := range Duties(prior) {
		if !b.Start.Before(held.Start) && !b.End.After(held.End) && b.End.Sub(b.Start) == d {
			return d, false
		}
	}
	return d, true
}

// minutes returns d in whole minutes, as text.
func minutes(d time.Duration) string { return strconv.FormatInt(int64(d/time.Minute), 10) }
