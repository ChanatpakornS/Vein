package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// quotaBody is one entry of the monthly quota per shift type.
type quotaBody struct {
	Codes []string `json:"codes"`
	Max   int      `json:"max"`
}

// ruleValueBody is a rule's value: a check's severity and its limit or,
// for type_quota, its entries; a toggle's on.
type ruleValueBody struct {
	Severity rules.Severity `json:"severity,omitempty"`
	Limit    *int           `json:"limit,omitempty"`
	Quotas   []quotaBody    `json:"quotas,omitempty"`
	On       *bool          `json:"on,omitempty"`
}

// ownRuleBody is the row a unit itself has for a rule.
type ownRuleBody struct {
	ruleValueBody
	Locked bool `json:"locked"`
}

// ruleBody is one settable rule at a unit (AC-43): the value that applies
// there, the unit it comes from (absent for the track's defaults), whether
// that unit locked it, the bounds of its limit, and the unit's own row,
// which a lock above keeps from counting.
type ruleBody struct {
	Rule rules.Rule `json:"rule"`
	ruleValueBody
	From   string       `json:"from,omitempty"`
	Locked bool         `json:"locked"`
	Min    *int         `json:"min,omitempty"`
	Max    *int         `json:"max,omitempty"`
	Own    *ownRuleBody `json:"own,omitempty"`
}

// ruleSettingsBody is a track's rules at one unit.
type ruleSettingsBody struct {
	TrackID  string        `json:"trackId"`
	UnitID   string        `json:"unitId"`
	Defaults rules.Profile `json:"defaults"`
	Rules    []ruleBody    `json:"rules"`
}

// ruleChangeBody sets a rule at a unit. It replaces the unit's whole row,
// so it carries every field the rule uses and no other, as ruleValueBody
// shows them, and always locked. The fields are pointers, and quotas a
// slice, so that a field left out reads as missing, not as 0 or false.
type ruleChangeBody struct {
	Severity *rules.Severity `json:"severity"`
	Limit    *int            `json:"limit"`
	Quotas   []quotaBody     `json:"quotas"`
	On       *bool           `json:"on"`
	Locked   *bool           `json:"locked"`
}

type ruleDefaultsBody struct {
	Defaults rules.Profile `json:"defaults"`
}

// errRuleField answers a rule change that leaves out a field the rule
// needs, or names one the rule does not use.
func errRuleField(field string) *apiError {
	return &apiError{status: http.StatusUnprocessableEntity, code: "rule_field_invalid",
		params: map[string]any{"field": field}}
}

// setting returns b as rule's setting, unvalidated. A field rule does not
// use, a toggle without on, and a missing locked answer rule_field_invalid;
// a check without severity reads as "" and one without its limit answers
// rules.ErrInvalidLimit, as a value out of range does, so the caller's
// rules.Validate refuses them with the rule's own code. A rule that is not
// settable is not checked here: rules.Validate answers it 404.
func (b ruleChangeBody) setting(rule rules.Rule) (rules.Setting, error) {
	if !rule.Known() {
		return rules.Setting{}, nil
	}
	toggle, quota := rule.Toggle(), rule == rules.TypeQuota
	for _, f := range []struct {
		name         string
		given, takes bool
	}{
		{"severity", b.Severity != nil, !toggle},
		{"limit", b.Limit != nil, !toggle && !quota},
		{"quotas", b.Quotas != nil, quota},
		{"on", b.On != nil, toggle},
	} {
		if f.given && !f.takes {
			return rules.Setting{}, errRuleField(f.name)
		}
	}
	var s rules.Setting
	switch {
	case toggle:
		if b.On == nil {
			return rules.Setting{}, errRuleField("on")
		}
		s.On = *b.On
	case b.Severity != nil:
		s.Severity = *b.Severity
	}
	if !toggle && !quota {
		if b.Limit == nil {
			return rules.Setting{}, fmt.Errorf("%s: no limit: %w", rule, rules.ErrInvalidLimit)
		}
		s.Limit = *b.Limit
	}
	for _, q := range b.Quotas {
		s.Quotas = append(s.Quotas, rules.Quota{Codes: q.Codes, Max: q.Max})
	}
	return s, nil
}

// valueOf returns rule's setting s as the API shows it.
func valueOf(rule rules.Rule, s rules.Setting) ruleValueBody {
	switch {
	case rule.Toggle():
		on := s.On
		return ruleValueBody{On: &on}
	case rule == rules.TypeQuota:
		v := ruleValueBody{Severity: s.Severity, Quotas: []quotaBody{}}
		for _, q := range s.Quotas {
			v.Quotas = append(v.Quotas, quotaBody{Codes: q.Codes, Max: q.Max})
		}
		return v
	}
	limit := s.Limit
	return ruleValueBody{Severity: s.Severity, Limit: &limit}
}

// ruleTrack returns the organisation's track with ID id. Another
// organisation's track, an unknown ID and one that is not a UUID return an
// error wrapping db.ErrNotFound: the rules store does not refuse them all
// itself (rules.Clear clears nothing and returns nil), so every handler
// checks the track here first.
func (c *call) ruleTrack(id string) (track.Track, error) {
	tracks, err := track.List(c.ctx, c.tx)
	if err != nil {
		return track.Track{}, err
	}
	for _, t := range tracks {
		if strings.EqualFold(t.ID, id) {
			return t, nil
		}
	}
	return track.Track{}, fmt.Errorf("track %q: %w", id, db.ErrNotFound)
}

// ruleSettings returns track t's rules at unit unitID. A stored row or
// profile rules.Resolve refuses (rules.ErrInvalidSetting,
// rules.ErrUnknownProfile) is the server's fault, not the caller's, so it is
// not a refusal and answers 500.
func (c *call) ruleSettings(t track.Track, unitID string) (ruleSettingsBody, error) {
	tree, err := c.loadTree()
	if err != nil {
		return ruleSettingsBody{}, err
	}
	profile, err := rules.TrackProfile(c.ctx, c.tx, t.ID)
	if err != nil {
		return ruleSettingsBody{}, err
	}
	rows, err := rules.Rows(c.ctx, c.tx, t.ID)
	if err != nil {
		return ruleSettingsBody{}, err
	}
	resolved, err := rules.Resolve(tree, profile, rows, unitID)
	if err != nil {
		return ruleSettingsBody{}, err
	}
	b := ruleSettingsBody{TrackID: t.ID, UnitID: unitID, Defaults: profile, Rules: make([]ruleBody, 0, len(rules.Settable))}
	for _, rule := range rules.Settable {
		res := resolved[rule]
		rb := ruleBody{Rule: rule, ruleValueBody: valueOf(rule, res.Setting), From: res.From, Locked: res.Locked}
		if r, ok := rules.Limits[rule]; ok {
			rb.Min, rb.Max = &r.Min, &r.Max
		}
		for _, row := range rows {
			if row.UnitID == unitID && row.Rule == rule {
				rb.Own = &ownRuleBody{ruleValueBody: valueOf(rule, row.Setting), Locked: row.Locked}
			}
		}
		b.Rules = append(b.Rules, rb)
	}
	return b, nil
}

// getRules answers a track's rules at a unit, the root without unitId
// (AC-43, AC-44). It needs org.manage there.
func getRules(c *call) (int, any, error) {
	q := c.r.URL.Query()
	unitID := strings.ToLower(q.Get("unitId"))
	if unitID == "" {
		root, err := c.root()
		if err != nil {
			return 0, nil, err
		}
		unitID = root
	}
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	t, err := c.ruleTrack(q.Get("trackId"))
	if err != nil {
		return 0, nil, err
	}
	b, err := c.ruleSettings(t, unitID)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// setRule sets a rule of a track at a unit, for its subtree, locked or not
// (AC-43). It needs org.manage at the unit, so only someone who holds it
// there or above can change or lift a lock. A unit below a lock is
// refused; a change that changes nothing records no event. The body
// replaces the unit's row, so a field it leaves out is refused (422), never
// read as 0 or false: a missing locked would otherwise lift a lock.
//
// It takes the organisation's lock (lockTree) before it reads the tree it
// authorises against and gives rules.Set, which takes the same lock, so no
// unit moves between the check of the locks above it and the write.
func setRule(c *call) (int, any, error) {
	in := c.body.(*ruleChangeBody)
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	unitID := strings.ToLower(c.r.PathValue("unitId"))
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	t, err := c.ruleTrack(c.r.PathValue("trackId"))
	if err != nil {
		return 0, nil, err
	}
	rule := rules.Rule(c.r.PathValue("rule"))
	set, err := in.setting(rule)
	if err != nil {
		return 0, nil, err
	}
	if set, err = rules.Validate(rule, set); err != nil {
		return 0, nil, err
	}
	if in.Locked == nil {
		return 0, nil, errRuleField("locked")
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	after := rules.Row{UnitID: unitID, Rule: rule, Setting: set, Locked: *in.Locked}
	before, err := rules.Set(c.ctx, c.tx, tree, t.ID, after)
	if err != nil {
		return 0, nil, err
	}
	if before == nil || !before.Setting.Equal(after.Setting) || before.Locked != after.Locked {
		ev := audit.Event{Action: "rule.set", TargetType: "track", TargetID: t.ID, TargetLabel: t.Name,
			ScopeUnitID: unitID, After: ruleValues(after)}
		if before != nil {
			ev.Before = ruleValues(*before)
		}
		if err := c.record(ev); err != nil {
			return 0, nil, err
		}
	}
	return c.rulesAnswer(t, unitID)
}

// clearRule removes a unit's own row for a rule, so the unit inherits it
// again (AC-43). It needs org.manage at the unit; with no row it records
// nothing.
//
// rules.Clear clears nothing for another organisation's track or unit and
// returns nil, so the track (ruleTrack) and the unit (authorize, against the
// tree read under the organisation's lock that rules.Clear takes too) are
// checked first: another organisation's ids answer 404.
func clearRule(c *call) (int, any, error) {
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	unitID := strings.ToLower(c.r.PathValue("unitId"))
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	t, err := c.ruleTrack(c.r.PathValue("trackId"))
	if err != nil {
		return 0, nil, err
	}
	before, err := rules.Clear(c.ctx, c.tx, t.ID, unitID, rules.Rule(c.r.PathValue("rule")))
	if err != nil {
		return 0, nil, err
	}
	if before != nil {
		if err := c.record(audit.Event{Action: "rule.cleared", TargetType: "track", TargetID: t.ID, TargetLabel: t.Name,
			ScopeUnitID: unitID, Before: ruleValues(*before)}); err != nil {
			return 0, nil, err
		}
	}
	return c.rulesAnswer(t, unitID)
}

// setRuleDefaults sets which defaults of AC-44 a track starts from. A
// track applies across the organisation, so it needs org.manage at the
// root.
func setRuleDefaults(c *call) (int, any, error) {
	in := c.body.(*ruleDefaultsBody)
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	t, err := c.ruleTrack(c.r.PathValue("trackId"))
	if err != nil {
		return 0, nil, err
	}
	before, err := rules.SetTrackProfile(c.ctx, c.tx, t.ID, in.Defaults)
	if err != nil {
		return 0, nil, err
	}
	if before != in.Defaults {
		if err := c.record(audit.Event{Action: "rule.defaults_changed", TargetType: "track", TargetID: t.ID,
			TargetLabel: t.Name, ScopeUnitID: root, Before: map[string]string{"defaults": string(before)},
			After: map[string]string{"defaults": string(in.Defaults)}}); err != nil {
			return 0, nil, err
		}
	}
	return c.rulesAnswer(t, root)
}

// rulesAnswer answers 200 with track t's rules at unit unitID.
func (c *call) rulesAnswer(t track.Track, unitID string) (int, any, error) {
	b, err := c.ruleSettings(t, unitID)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// ruleValues are a rule's row as an audit event's flat values.
func ruleValues(r rules.Row) map[string]string {
	v := map[string]string{"rule": string(r.Rule), "unitId": r.UnitID, "locked": strconv.FormatBool(r.Locked)}
	switch {
	case r.Rule.Toggle():
		v["on"] = strconv.FormatBool(r.Setting.On)
	case r.Rule == rules.TypeQuota:
		v["severity"] = string(r.Setting.Severity)
		var qs []string
		for _, q := range r.Setting.Quotas {
			qs = append(qs, strings.Join(q.Codes, "+")+"<="+strconv.Itoa(q.Max))
		}
		v["quotas"] = strings.Join(qs, ",")
	default:
		v["severity"], v["limit"] = string(r.Setting.Severity), strconv.Itoa(r.Setting.Limit)
	}
	return v
}
