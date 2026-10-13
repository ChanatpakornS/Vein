package rules

import "slices"

// Rule names one rule of AC-44.
type Rule string

// The M1 rules (AC-44). Eligibility, Overlap and Cutoff are always on, at
// Block; the cutoff's hours are the organisation's setting (AC-08). The
// others are set per track and unit (Settable).
const (
	Eligibility Rule = "eligibility" // AC-22 checks 1–3
	Overlap     Rule = "overlap"     // no overlapping shifts
	Cutoff      Rule = "cutoff"      // trade cutoff before the shift starts
	Rest        Rule = "rest"        // minimum rest between duties, in minutes
	Duty        Rule = "duty"        // maximum continuous duty, in minutes
	Week        Rule = "week"        // maximum minutes in any 168 hours
	Days        Rule = "days"        // maximum consecutive working days
	TypeQuota   Rule = "type_quota"  // monthly quota per shift type
	TradeQuota  Rule = "trade_quota" // monthly trade quota, giving and taking
	Reason      Rule = "reason"      // reason required on release (toggle)
	OnTop       Rule = "on_top"      // on-top field visible (toggle)
)

// Settable are the rules an organisation sets per track and unit, in the
// order of AC-44. Migration 0018 allows these names only.
var Settable = []Rule{Rest, Duty, Week, Days, TypeQuota, TradeQuota, Reason, OnTop}

// Checks are the settable rules a trade is checked against, in the order
// Evaluate reports them.
var Checks = []Rule{Rest, Duty, Week, Days, TypeQuota, TradeQuota}

// Known reports whether r is a settable rule.
func (r Rule) Known() bool { return slices.Contains(Settable, r) }

// Toggle reports whether r is a toggle, on or off, rather than a check.
func (r Rule) Toggle() bool { return r == Reason || r == OnTop }

// Severity is what a failing check does (AC-41).
type Severity string

// The severities, from the strictest.
const (
	// Block prevents the request, the pick and the approval.
	Block Severity = "block"
	// Override allows the request and the pick; approving needs an
	// override.
	Override Severity = "override"
	// Warn shows a warning to the holder and the approver.
	Warn Severity = "warn"
	// Off is not checked.
	Off Severity = "off"
)

// Severities are the severities, from the strictest.
var Severities = []Severity{Block, Override, Warn, Off}

// Valid reports whether s is a severity.
func (s Severity) Valid() bool { return slices.Contains(Severities, s) }

// Quota is one entry of the monthly quota per shift type: at most Max days
// in a calendar month on which a person works a shift of every code in
// Codes. One code counts the days with a shift of that type; ช and บ count
// the days with both, a double shift.
type Quota struct {
	Codes []string
	Max   int
}

// Setting is one rule's value at a unit, for one track.
type Setting struct {
	// Severity is what a failing check does; empty for a toggle.
	Severity Severity
	// Limit is the check's limit: minutes for Rest, Duty and Week, days for
	// Days, trades for TradeQuota. Zero for TypeQuota and the toggles.
	Limit int
	// Quotas are TypeQuota's entries.
	Quotas []Quota
	// On is a toggle's value.
	On bool
}

// Equal reports whether s and o are the same setting.
func (s Setting) Equal(o Setting) bool {
	return s.Severity == o.Severity && s.Limit == o.Limit && s.On == o.On &&
		slices.EqualFunc(s.Quotas, o.Quotas, func(a, b Quota) bool { return a.Max == b.Max && slices.Equal(a.Codes, b.Codes) })
}

// Settings are every settable rule's setting, resolved for one trade.
type Settings map[Rule]Setting

// Profile names the defaults a track starts with (AC-44).
type Profile string

// The two default profiles of AC-44.
const (
	Nursing  Profile = "nursing"
	Medicine Profile = "medicine"
)

// Profiles are the default profiles; a track starts on the first.
var Profiles = []Profile{Nursing, Medicine}

// Valid reports whether p is a profile.
func (p Profile) Valid() bool { return slices.Contains(Profiles, p) }

const hour = 60 // minutes

// Defaults returns the settings of AC-44 for profile p, in a new map: what
// a track has where no unit sets a rule. An unknown profile has Nursing's.
func Defaults(p Profile) Settings {
	rest, duty, week := 11*hour, 12*hour, 60*hour
	if p == Medicine {
		rest, duty, week = 8*hour, 24*hour, 80*hour
	}
	return Settings{
		Rest:       {Severity: Block, Limit: rest},
		Duty:       {Severity: Block, Limit: duty},
		Week:       {Severity: Override, Limit: week},
		Days:       {Severity: Block, Limit: 7},
		TypeQuota:  {Severity: Override, Quotas: []Quota{{Codes: []string{"ช", "บ"}, Max: 2}}},
		TradeQuota: {Severity: Override, Limit: 4},
		Reason:     {On: false},
		OnTop:      {On: true},
	}
}
