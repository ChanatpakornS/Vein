package rules

import (
	"errors"
	"fmt"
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
	// Date is the local date the shift starts on, YYYY-MM-DD: its calendar
	// month is the month the quotas count it in (AC-45).
	Date       string
	Start, End time.Time
}

func (s Shift) span() Span { return Span{Start: s.Start, End: s.End} }

// Party is one side of a trade: the taker, or the holder giving the shift.
type Party struct {
	Person eligibility.Person
	// Schedule is the taker's shifts, in every unit, approved and pending
	// (AC-42, AC-45), from at least 64 days before the shift to 64 days
	// after it and across its whole month. The traded shift may be among
	// them; Evaluate counts it once. The holder's is not read: giving a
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
	// Now is when the check runs, which the cutoff is measured from.
	Now time.Time
	// CutoffHours is the organisation's trade cutoff (AC-08).
	CutoffHours int
	// Zone is the organisation's time zone, whose calendar days Days
	// counts (AC-57). A nil Zone counts days in UTC.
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

// ErrInvalidShift reports a traded shift whose End is not after its Start:
// it holds no time, so no check can judge it.
var ErrInvalidShift = errors.New("shift does not end after it starts")

// Evaluate checks in: eligibility, overlap and the cutoff, at Block, then
// every check on the taker's whole schedule after the trade, and the trade
// quota for the holder (AC-41, AC-42, AC-44). A check that is Off gives no
// result. A check fails only where the trade adds to it: a rest, duty,
// window or run of days that holds the shift, or a month the shift counts
// in; a schedule that already broke a rule elsewhere does not fail the
// trade. The shift-type quota cannot rise when a shift leaves a schedule,
// so it is not checked for the holder.
//
// A shift in the schedule whose End is not after its Start holds no time:
// it overlaps nothing and every measure leaves it out.
//
// Evaluate returns an error for a traded shift whose End is not after its
// Start (ErrInvalidShift), for input eligibility cannot judge, and for a
// party whose Settings lack a check (ErrMissingSetting).
func Evaluate(in Input) (Report, error) {
	if !valid(in.Shift.span()) {
		return Report{}, fmt.Errorf("shift %s: %w", in.Shift.ID, ErrInvalidShift)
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

	others := without(in.Taker.Schedule, in.Shift.ID)
	overlaps := 0
	for _, o := range others {
		if valid(o.span()) && o.Start.Before(in.Shift.End) && in.Shift.Start.Before(o.End) {
			overlaps++
		}
	}
	add(Result{Rule: Overlap, Side: Taker, Severity: Block, Passed: overlaps == 0, Measure: Count,
		Limit: "0", Actual: strconv.Itoa(overlaps)})

	after := append(others, in.Shift)
	taker, err := checks(in, Taker, in.Taker, after)
	if err != nil {
		return Report{}, err
	}
	out = append(out, taker...)
	if in.Holder != nil {
		set, ok := in.Holder.Settings[TradeQuota]
		if !ok {
			return Report{}, fmt.Errorf("holder: %s: %w", TradeQuota, ErrMissingSetting)
		}
		if r, on := tradeQuota(set, Holder, in.Holder.Trades); on {
			add(r)
		}
	}
	return Report{Results: out}, nil
}

// checks runs the settable checks on party p's schedule after the trade.
func checks(in Input, side Side, p Party, after []Shift) ([]Result, error) {
	spans := make([]Span, len(after))
	for i, s := range after {
		spans[i] = s.span()
	}
	s := in.Shift.span()
	var out []Result
	for _, rule := range Checks {
		set, ok := p.Settings[rule]
		if !ok {
			return nil, fmt.Errorf("%s: %s: %w", side, rule, ErrMissingSetting)
		}
		if set.Severity == Off {
			continue
		}
		limit := time.Duration(set.Limit) * time.Minute
		r := Result{Rule: rule, Side: side, Severity: set.Severity, Measure: Minutes, Limit: strconv.Itoa(set.Limit)}
		switch rule {
		case Rest:
			rest, ok := RestAround(spans, s)
			r.Passed = !ok || rest >= limit
			if ok {
				r.Actual = minutes(rest)
			}
		case Duty:
			d := DutyAround(spans, s)
			r.Passed, r.Actual = d <= limit, minutes(d)
		case Week:
			w := MostInWindow(spans, s)
			r.Passed, r.Actual = w <= limit, minutes(w)
		case Days:
			n := DaysInARow(spans, s, in.Zone)
			r.Measure, r.Passed, r.Actual = Count, n <= set.Limit, strconv.Itoa(n)
		case TypeQuota:
			out = append(out, typeQuotas(set, side, in.Shift, after)...)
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
// entry. An entry fails only when the shift's own day is such a day.
func typeQuotas(set Setting, side Side, s Shift, after []Shift) []Result {
	month := monthOf(s.Date)
	codesOn := map[string][]string{} // date → codes worked that day
	for _, a := range after {
		if monthOf(a.Date) == month {
			codesOn[a.Date] = append(codesOn[a.Date], a.Code)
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
			Passed: !qualifies(s.Date) || n <= q.Max, Measure: Count, Limit: strconv.Itoa(q.Max), Actual: strconv.Itoa(n),
			Detail: strings.Join(q.Codes, "+")})
	}
	return out
}

// without returns schedule without the shift with ID id, in a new slice.
func without(schedule []Shift, id string) []Shift {
	out := make([]Shift, 0, len(schedule)+1)
	for _, s := range schedule {
		if s.ID != id {
			out = append(out, s)
		}
	}
	return out
}

// monthOf returns the YYYY-MM of date, a YYYY-MM-DD.
func monthOf(date string) string {
	if len(date) < 7 {
		return date
	}
	return date[:7]
}

// minutes returns d in whole minutes, as text.
func minutes(d time.Duration) string { return strconv.FormatInt(int64(d/time.Minute), 10) }
