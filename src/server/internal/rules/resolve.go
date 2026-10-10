package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// Row is one rule an Org Admin set at one unit, for one track.
type Row struct {
	UnitID  string
	Rule    Rule
	Setting Setting
	// Locked keeps the units below UnitID from setting Rule for the track:
	// their own rows no longer count (AC-43).
	Locked bool
}

// Resolved is a rule's setting at a unit, and where it comes from.
type Resolved struct {
	Setting Setting
	// From is the unit whose row sets it, or "" for the track's defaults.
	From string
	// Locked reports that From locked it, so no unit below can change it.
	Locked bool
}

// Resolve returns every settable rule's setting at unit unitID, for a
// track with profile p and rows (AC-43). For each rule, the nearest unit at
// or above unitID whose row sets it wins, unless a unit above that one
// locked it: then the highest lock wins. Without a row, the profile's
// default applies. Rows of units off the path from the root to unitID, and
// of rules that are not settable, do not count. A unit tree does not hold
// returns an error wrapping org.ErrUnknownUnit.
func Resolve(tree *org.Tree, p Profile, rows []Row, unitID string) (map[Rule]Resolved, error) {
	path, err := pathTo(tree, unitID)
	if err != nil {
		return nil, err
	}
	at := map[string]map[Rule]Row{}
	for _, r := range rows {
		if at[r.UnitID] == nil {
			at[r.UnitID] = map[Rule]Row{}
		}
		at[r.UnitID][r.Rule] = r
	}
	defaults := Defaults(p)
	out := make(map[Rule]Resolved, len(Settable))
	for _, rule := range Settable {
		res := Resolved{Setting: defaults[rule]}
		for _, u := range path {
			r, ok := at[u][rule]
			if !ok {
				continue
			}
			res = Resolved{Setting: r.Setting, From: u, Locked: r.Locked}
			if r.Locked {
				break
			}
		}
		out[rule] = res
	}
	return out, nil
}

// pathTo returns the units from the root down to unitID.
func pathTo(tree *org.Tree, unitID string) ([]string, error) {
	u, ok := tree.Unit(unitID)
	if !ok {
		return nil, fmt.Errorf("rules: %w: %q", org.ErrUnknownUnit, unitID)
	}
	path := []string{u.ID}
	for u.ParentID != "" {
		u, _ = tree.Unit(u.ParentID)
		path = append(path, u.ID)
	}
	slices.Reverse(path)
	return path, nil
}

// ForParty returns the settings of one party to a trade of a shift of unit
// shiftUnitID, for the party's track with profile p and rows: where the
// shift's unit and the party's home unit resolve to different values, the
// stricter applies (AC-43).
func ForParty(tree *org.Tree, p Profile, rows []Row, shiftUnitID, homeUnitID string) (Settings, error) {
	shift, err := Resolve(tree, p, rows, shiftUnitID)
	if err != nil {
		return nil, err
	}
	home, err := Resolve(tree, p, rows, homeUnitID)
	if err != nil {
		return nil, err
	}
	a, b := Settings{}, Settings{}
	for rule := range shift {
		a[rule], b[rule] = shift[rule].Setting, home[rule].Setting
	}
	return Stricter(a, b), nil
}

// severityRank orders the severities, the strictest highest.
func severityRank(s Severity) int { return len(Severities) - slices.Index(Severities, s) }

// Stricter returns, rule by rule, the stricter of a and b (AC-43): a check
// that is Off takes the other's setting whole; otherwise the stricter
// severity and the stricter limit, each on its own: the longer minimum
// rest, the lower maximum for every other check, and for the shift-type
// quota every entry of either, with the lower maximum where both have the
// same codes. A toggle is a release setting, which only the shift's unit
// decides, so it takes a's. A rule only one of them has keeps its setting.
func Stricter(a, b Settings) Settings {
	out := Settings{}
	for rule, s := range b {
		out[rule] = s
	}
	for rule, x := range a {
		y, ok := b[rule]
		switch {
		case !ok || rule.Toggle() || y.Severity == Off:
			out[rule] = x
		case x.Severity == Off:
			out[rule] = y
		default:
			out[rule] = stricter(rule, x, y)
		}
	}
	return out
}

// stricter returns the stricter of two settings of a check, neither Off.
func stricter(rule Rule, x, y Setting) Setting {
	s := x
	if severityRank(y.Severity) > severityRank(x.Severity) {
		s.Severity = y.Severity
	}
	switch rule {
	case Rest:
		s.Limit = max(x.Limit, y.Limit)
	case TypeQuota:
		s.Quotas = mergeQuotas(x.Quotas, y.Quotas)
	default:
		s.Limit = min(x.Limit, y.Limit)
	}
	return s
}

// mergeQuotas returns every entry of a, then those of b with other codes,
// each with the lower maximum of the two for the same codes.
func mergeQuotas(a, b []Quota) []Quota {
	key := func(q Quota) string {
		codes := slices.Clone(q.Codes)
		slices.Sort(codes)
		return strings.Join(codes, "+")
	}
	out := make([]Quota, 0, len(a)+len(b))
	index := map[string]int{}
	for _, q := range slices.Concat(a, b) {
		if i, ok := index[key(q)]; ok {
			out[i].Max = min(out[i].Max, q.Max)
			continue
		}
		index[key(q)] = len(out)
		out = append(out, Quota{Codes: slices.Clone(q.Codes), Max: q.Max})
	}
	return out
}
