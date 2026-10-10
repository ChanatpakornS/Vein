package httpapi

import (
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// rulesPath is the path of rule of the fixture's track at unit.
func (f orgFixture) rulesPath(unit, rule string) string {
	return "/api/v1/rules/" + f.track.ID + "/" + unit + "/" + rule
}

// ruleOf returns the body's entry for rule.
func ruleOf(t *testing.T, b ruleSettingsBody, rule string) ruleBody {
	t.Helper()
	for _, r := range b.Rules {
		if string(r.Rule) == rule {
			return r
		}
	}
	t.Fatalf("rules = %+v, want %s", b.Rules, rule)
	return ruleBody{}
}

// AC-44: a new organisation's rules step shows AC-44's defaults for each
// track, which an Org Admin can switch to Medicine's.
func TestAC44TheRulesShowTheDefaults(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	b := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID, nil, http.StatusOK))
	if b.UnitID != s.org.RootUnitID || b.Defaults != "nursing" || len(b.Rules) != 8 {
		t.Fatalf("rules = %+v, want the root's 8 rules from Nursing's defaults", b)
	}
	rest := ruleOf(t, b, "rest")
	if rest.Severity != "block" || rest.Limit == nil || *rest.Limit != 660 || rest.From != "" || rest.Own != nil ||
		rest.Min == nil || *rest.Min != 1 || *rest.Max != 2880 {
		t.Errorf("rest = %+v, want the default 660 minutes at Block, 1 to 2880", rest)
	}
	if q := ruleOf(t, b, "type_quota"); len(q.Quotas) != 1 || q.Quotas[0].Max != 2 || q.Limit != nil || q.Min != nil {
		t.Errorf("type quota = %+v, want ช+บ ≤ 2 and no limit", q)
	}
	if on := ruleOf(t, b, "on_top"); on.On == nil || !*on.On || on.Severity != "" {
		t.Errorf("on top = %+v, want a toggle that is on", on)
	}
	after := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/rules/"+s.track.ID+"/defaults",
		map[string]string{"defaults": "medicine"}, http.StatusOK))
	if r := ruleOf(t, after, "rest"); after.Defaults != "medicine" || *r.Limit != 480 {
		t.Errorf("after = %+v, rest %+v; want Medicine's 480 minutes", after, r)
	}
	s.admin.mustDo(http.MethodPut, "/api/v1/rules/"+s.track.ID+"/defaults", map[string]string{"defaults": "medicine"}, http.StatusOK)
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/rules/"+s.track.ID+"/defaults", map[string]string{"defaults": "private"}),
		http.StatusUnprocessableEntity, "rule_defaults_invalid")
	t.Run("AC-50/changing the defaults is audited once", func(t *testing.T) {
		evs := s.events(t, "rule.defaults_changed")
		if len(evs) != 1 || evs[0].Before["defaults"] != "nursing" || evs[0].After["defaults"] != "medicine" ||
			evs[0].TargetID != s.track.ID || evs[0].TargetLabel != "Nursing" {
			t.Errorf("rule.defaults_changed = %+v", evs)
		}
	})
}

// AC-43: an Org Admin sets a rule at a unit for its subtree, locks it, and
// clears it again; a unit below a lock cannot set it.
func TestAC43AnOrgAdminSetsLocksAndClearsRules(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	at := func(unit string) ruleSettingsBody {
		return decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodGet,
			"/api/v1/rules?trackId="+s.track.ID+"&unitId="+unit, nil, http.StatusOK))
	}
	s.admin.mustDo(http.MethodPut, s.rulesPath(s.surgery.ID, "rest"), map[string]any{"severity": "warn", "limit": 720, "locked": true},
		http.StatusOK)
	t.Run("AC-43/the ward inherits its department's locked rule", func(t *testing.T) {
		r := ruleOf(t, at(s.ward.ID), "rest")
		if r.From != s.surgery.ID || !r.Locked || *r.Limit != 720 || r.Severity != "warn" || r.Own != nil {
			t.Errorf("rest = %+v, want Surgery's locked 720 at Warn", r)
		}
	})
	t.Run("AC-43/the ward cannot set a rule locked above it", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPut, s.rulesPath(s.ward.ID, "rest"), map[string]any{"severity": "block", "limit": 600, "locked": false}),
			http.StatusConflict, "rule_locked")
	})
	t.Run("AC-43/the ward sets and clears a rule of its own", func(t *testing.T) {
		b := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodPut, s.rulesPath(s.ward.ID, "type_quota"),
			map[string]any{"severity": "warn", "quotas": []map[string]any{{"codes": []string{"ด"}, "max": 6}}, "locked": false},
			http.StatusOK))
		q := ruleOf(t, b, "type_quota")
		if q.From != s.ward.ID || q.Own == nil || len(q.Quotas) != 1 || q.Quotas[0].Codes[0] != "ด" || q.Severity != "warn" {
			t.Errorf("type quota = %+v, want the ward's own ด ≤ 6", q)
		}
		if up := ruleOf(t, at(s.surgery.ID), "type_quota"); up.From != "" {
			t.Errorf("Surgery's type quota = %+v, want the default: a ward's row stays in the ward", up)
		}
		b = decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodDelete, s.rulesPath(s.ward.ID, "type_quota"), nil, http.StatusOK))
		if q := ruleOf(t, b, "type_quota"); q.From != "" || q.Own != nil || q.Quotas[0].Max != 2 {
			t.Errorf("type quota = %+v, want the default again", q)
		}
		s.admin.mustDo(http.MethodDelete, s.rulesPath(s.ward.ID, "type_quota"), nil, http.StatusOK)
	})
	t.Run("AC-43/a toggle is set as on or off", func(t *testing.T) {
		b := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodPut, s.rulesPath(s.ward.ID, "reason"),
			map[string]any{"on": true, "locked": false}, http.StatusOK))
		if r := ruleOf(t, b, "reason"); r.On == nil || !*r.On || r.From != s.ward.ID {
			t.Errorf("reason = %+v, want the ward's on", r)
		}
	})
	for _, c := range []struct {
		name, rule string
		body       map[string]any
		status     int
		code       string
	}{
		{"AC-43/an unknown severity", "duty", map[string]any{"severity": "maybe", "limit": 600, "locked": false}, http.StatusUnprocessableEntity,
			"rule_severity_invalid"},
		{"AC-43/a limit out of the rule's range", "days", map[string]any{"severity": "block", "limit": 32, "locked": false}, http.StatusUnprocessableEntity,
			"rule_limit_invalid"},
		{"AC-43/a quota without entries", "type_quota", map[string]any{"severity": "block", "locked": false}, http.StatusUnprocessableEntity,
			"rule_quota_invalid"},
		{"AC-43/the cutoff is set in Settings", "cutoff", map[string]any{"severity": "block", "limit": 60, "locked": false}, http.StatusNotFound,
			"not_found"},
		{"AC-43/a field the rules do not have", "duty", map[string]any{"severity": "block", "limit": 600, "locked": false, "max": 3},
			http.StatusBadRequest, "bad_request"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, s.admin.do(http.MethodPut, s.rulesPath(s.ward.ID, c.rule), c.body), c.status, c.code)
		})
	}
	t.Run("AC-50/setting and clearing rules is audited, a change that changes nothing is not", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, s.rulesPath(s.surgery.ID, "rest"), map[string]any{"severity": "warn", "limit": 720, "locked": true},
			http.StatusOK)
		set, cleared := s.events(t, "rule.set"), s.events(t, "rule.cleared")
		if len(set) != 3 || set[0].After["rule"] != "rest" || set[0].After["limit"] != "720" || set[0].After["locked"] != "true" ||
			set[0].Before != nil || set[0].ScopeUnitID != s.surgery.ID || set[1].After["quotas"] != "ด<=6" || set[2].After["on"] != "true" {
			t.Errorf("rule.set = %+v", set)
		}
		if len(cleared) != 1 || cleared[0].Before["rule"] != "type_quota" || cleared[0].ScopeUnitID != s.ward.ID {
			t.Errorf("rule.cleared = %+v", cleared)
		}
	})
}

// AC-06: org.manage at a department covers its subtree's rules, not the
// root's, a track's defaults, or a lock set above it.
func TestAC06RulesAreManagedWhereTheyApply(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	ed := s.addPerson(t, "E0001", "Editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Unit editor", rbac.ManageOrg)})
	c := s.signedIn(t, ed)
	rest := map[string]any{"severity": "block", "limit": 600, "locked": false}
	c.mustDo(http.MethodPut, s.rulesPath(s.ward.ID, "rest"), rest, http.StatusOK)
	c.mustDo(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID+"&unitId="+s.surgery.ID, nil, http.StatusOK)
	expectError(t, c.do(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID, nil), http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPut, s.rulesPath(s.org.RootUnitID, "rest"), rest), http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPut, "/api/v1/rules/"+s.track.ID+"/defaults", map[string]string{"defaults": "medicine"}),
		http.StatusForbidden, "forbidden")
	s.admin.mustDo(http.MethodPut, s.rulesPath(s.org.RootUnitID, "duty"), map[string]any{"severity": "block", "limit": 720, "locked": true},
		http.StatusOK)
	expectError(t, c.do(http.MethodPut, s.rulesPath(s.surgery.ID, "duty"), rest), http.StatusConflict, "rule_locked")
	expectError(t, s.staff.do(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID+"&unitId="+s.ward.ID, nil), http.StatusForbidden,
		"forbidden")
}

// AC-58: another organisation's track and unit read as missing.
func TestAC58AnotherOrganisationsRulesAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	rest := map[string]any{"severity": "block", "limit": 600, "locked": false}
	expectError(t, s.admin.do(http.MethodGet, "/api/v1/rules?trackId="+other.track.ID, nil), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/rules/"+other.track.ID+"/"+s.ward.ID+"/rest", rest), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPut, s.rulesPath(other.ward.ID, "rest"), rest), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodDelete, "/api/v1/rules/"+other.track.ID+"/"+s.ward.ID+"/rest", nil), http.StatusNotFound,
		"not_found")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/rules/"+other.track.ID+"/defaults", map[string]string{"defaults": "medicine"}),
		http.StatusNotFound, "not_found")
	t.Run("AC-58/another organisation's unit and its rows", func(t *testing.T) {
		other.admin.mustDo(http.MethodPut, other.rulesPath(other.ward.ID, "rest"), rest, http.StatusOK)
		expectError(t, s.admin.do(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID+"&unitId="+other.ward.ID, nil),
			http.StatusNotFound, "not_found")
		expectError(t, s.admin.do(http.MethodDelete, s.rulesPath(other.ward.ID, "rest"), nil), http.StatusNotFound, "not_found")
		expectError(t, s.admin.do(http.MethodDelete, "/api/v1/rules/"+other.track.ID+"/"+other.ward.ID+"/rest", nil),
			http.StatusNotFound, "not_found")
		b := decodeBody[ruleSettingsBody](t, other.admin.mustDo(http.MethodGet,
			"/api/v1/rules?trackId="+other.track.ID+"&unitId="+other.ward.ID, nil, http.StatusOK))
		if r := ruleOf(t, b, "rest"); r.From != other.ward.ID || r.Own == nil || *r.Limit != 600 {
			t.Errorf("the other organisation's rest = %+v, want its own 600 still set", r)
		}
		if n := len(other.events(t, "rule.cleared")); n != 0 {
			t.Errorf("the other organisation has %d rule.cleared events, want 0", n)
		}
	})
}

// AC-43: a rule the API does not know answers 404 on every route that names
// one, and a unit that is not a UUID too.
func TestAC43AnUnknownRuleOrUnitIsNotFound(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	expectError(t, s.admin.do(http.MethodDelete, s.rulesPath(s.ward.ID, "cutoff"), nil), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPut, s.rulesPath("not-a-unit", "rest"), map[string]any{"severity": "block", "limit": 600, "locked": false}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodGet, "/api/v1/rules?trackId=not-a-track", nil), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodGet, "/api/v1/rules", nil), http.StatusNotFound, "not_found")
}

// AC-43: a PUT replaces the unit's whole row, so it names every field the
// rule uses, locked included, and no field the rule does not use. A field
// left out is refused, not read as zero or false: a trade quota with no
// limit would stop trading, an edit without locked would lift a lock.
func TestAC43ARuleChangeNamesEveryFieldTheRuleUses(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	s.admin.mustDo(http.MethodPut, s.rulesPath(s.surgery.ID, "rest"), map[string]any{"severity": "warn", "limit": 720, "locked": true},
		http.StatusOK)
	quotas := []map[string]any{{"codes": []string{"ด"}, "max": 6}}
	for _, c := range []struct {
		name, rule string
		body       map[string]any
		code       string
		field      string
	}{
		{"AC-43/a trade quota without a limit", "trade_quota", map[string]any{"severity": "block", "locked": false},
			"rule_limit_invalid", ""},
		{"AC-43/a limit of null", "days", map[string]any{"severity": "block", "limit": nil, "locked": false},
			"rule_limit_invalid", ""},
		{"AC-43/a check without a severity", "week", map[string]any{"limit": 3000, "locked": false},
			"rule_severity_invalid", ""},
		{"AC-43/a toggle without on", "reason", map[string]any{"locked": false}, "rule_field_invalid", "on"},
		{"AC-43/a check without locked", "rest", map[string]any{"severity": "block", "limit": 600}, "rule_field_invalid", "locked"},
		{"AC-43/a toggle without locked", "on_top", map[string]any{"on": false}, "rule_field_invalid", "locked"},
		{"AC-43/a quota without locked", "type_quota", map[string]any{"severity": "warn", "quotas": quotas},
			"rule_field_invalid", "locked"},
		{"AC-43/on for a check", "duty", map[string]any{"severity": "block", "limit": 600, "on": true, "locked": false},
			"rule_field_invalid", "on"},
		{"AC-43/quotas for a limit", "rest", map[string]any{"severity": "block", "limit": 600, "quotas": quotas, "locked": false},
			"rule_field_invalid", "quotas"},
		{"AC-43/a limit for the quota", "type_quota", map[string]any{"severity": "warn", "quotas": quotas, "limit": 2, "locked": false},
			"rule_field_invalid", "limit"},
		{"AC-43/a severity for a toggle", "on_top", map[string]any{"severity": "warn", "on": true, "locked": false},
			"rule_field_invalid", "severity"},
		{"AC-43/a limit for a toggle", "reason", map[string]any{"limit": 1, "on": true, "locked": false},
			"rule_field_invalid", "limit"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := expectError(t, s.admin.do(http.MethodPut, s.rulesPath(s.surgery.ID, c.rule), c.body),
				http.StatusUnprocessableEntity, c.code)
			if c.field != "" && e.Params["field"] != c.field {
				t.Errorf("params = %v, want field %s", e.Params, c.field)
			}
		})
	}
	t.Run("AC-43/a refused change leaves the rules as they were", func(t *testing.T) {
		b := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodGet,
			"/api/v1/rules?trackId="+s.track.ID+"&unitId="+s.surgery.ID, nil, http.StatusOK))
		if r := ruleOf(t, b, "rest"); !r.Locked || *r.Limit != 720 || r.From != s.surgery.ID {
			t.Errorf("rest = %+v, want Surgery's locked 720 still", r)
		}
		if r := ruleOf(t, b, "trade_quota"); r.From != "" || r.Own != nil {
			t.Errorf("trade quota = %+v, want the default: no row was written", r)
		}
	})
	t.Run("AC-50/a refused change is not audited", func(t *testing.T) {
		if evs := s.events(t, "rule.set"); len(evs) != 1 {
			t.Errorf("rule.set = %+v, want only the first lock", evs)
		}
	})
	t.Run("AC-43/a full body sets a toggle and a trade quota of 0", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, s.rulesPath(s.surgery.ID, "on_top"), map[string]any{"on": false, "locked": true}, http.StatusOK)
		b := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodPut, s.rulesPath(s.surgery.ID, "trade_quota"),
			map[string]any{"severity": "block", "limit": 0, "locked": false}, http.StatusOK))
		if r := ruleOf(t, b, "trade_quota"); r.Limit == nil || *r.Limit != 0 || r.From != s.surgery.ID {
			t.Errorf("trade quota = %+v, want Surgery's 0", r)
		}
		if r := ruleOf(t, b, "on_top"); r.On == nil || *r.On || !r.Locked {
			t.Errorf("on top = %+v, want Surgery's locked off", r)
		}
	})
}
