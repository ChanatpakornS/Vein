package rules

import (
	"errors"
	"fmt"
	"slices"

	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// Range is the values a check's limit may take, inclusive.
type Range struct{ Min, Max int }

// Limits are the bounds of each check's limit: rest and duty up to 48
// hours, the 7-day maximum up to the whole window, up to 31 days in a row,
// and up to 100 trades a month.
var Limits = map[Rule]Range{
	Rest:       {Min: 1, Max: 48 * hour},
	Duty:       {Min: 1, Max: 48 * hour},
	Week:       {Min: 1, Max: int(Window.Minutes())},
	Days:       {Min: 1, Max: 31},
	TradeQuota: {Min: 0, Max: 100},
}

// The bounds of the shift-type quota: how many entries, how many codes an
// entry names, and its most days a month.
const (
	MaxQuotas     = 10
	MaxQuotaCodes = 4
	MaxQuotaDays  = 31
)

// Errors returned by Validate and the store, besides db.ErrNotFound.
var (
	// ErrUnknownRule reports a rule name that is not settable.
	ErrUnknownRule     = errors.New("unknown rule")
	ErrInvalidSeverity = errors.New("the severity is block, override, warn or off")
	ErrInvalidLimit    = errors.New("the limit is outside the rule's range")
	ErrInvalidQuota    = errors.New("a shift-type quota needs 1 to 10 entries, each of 1 to 4 different codes and at most 31 days")
	ErrInvalidProfile  = errors.New("the defaults are nursing or medicine")
	// ErrLockedAbove reports setting a rule at a unit below one that locked
	// it for the track.
	ErrLockedAbove = errors.New("a unit above locked this rule")
)

// Validate returns s as rule stores it: a toggle keeps only On, a check
// only its severity and its limit or, for TypeQuota, its entries, each code
// cleaned as shift types clean theirs (AC-04). A rule that is not settable
// returns an error wrapping ErrUnknownRule.
func Validate(rule Rule, s Setting) (Setting, error) {
	if !rule.Known() {
		return Setting{}, fmt.Errorf("%w: %q", ErrUnknownRule, rule)
	}
	if rule.Toggle() {
		return Setting{On: s.On}, nil
	}
	if !s.Severity.Valid() {
		return Setting{}, ErrInvalidSeverity
	}
	if rule != TypeQuota {
		if r := Limits[rule]; s.Limit < r.Min || s.Limit > r.Max {
			return Setting{}, ErrInvalidLimit
		}
		return Setting{Severity: s.Severity, Limit: s.Limit}, nil
	}
	if len(s.Quotas) == 0 || len(s.Quotas) > MaxQuotas {
		return Setting{}, ErrInvalidQuota
	}
	out := Setting{Severity: s.Severity, Quotas: make([]Quota, 0, len(s.Quotas))}
	for _, q := range s.Quotas {
		if len(q.Codes) == 0 || len(q.Codes) > MaxQuotaCodes || q.Max < 0 || q.Max > MaxQuotaDays {
			return Setting{}, ErrInvalidQuota
		}
		codes := make([]string, 0, len(q.Codes))
		for _, c := range q.Codes {
			c, err := shifttype.CleanCode(c)
			if err != nil || slices.Contains(codes, c) {
				return Setting{}, ErrInvalidQuota
			}
			codes = append(codes, c)
		}
		out.Quotas = append(out.Quotas, Quota{Codes: codes, Max: q.Max})
	}
	return out, nil
}
