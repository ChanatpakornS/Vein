package httpapi_test

// QA acceptance tests for VEIN-078 (AC-43 and AC-44 over the API, AC-06,
// AC-50 and AC-58 for the rule routes), black-box through the exported
// server over real HTTP.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa078Rule is one rule as GET /rules answers it.
type qa078Rule struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Limit    *int   `json:"limit"`
	Quotas   []struct {
		Codes []string `json:"codes"`
		Max   int      `json:"max"`
	} `json:"quotas"`
	On     *bool  `json:"on"`
	From   string `json:"from"`
	Locked bool   `json:"locked"`
	Min    *int   `json:"min"`
	Max    *int   `json:"max"`
	Own    *struct {
		Limit  *int `json:"limit"`
		Locked bool `json:"locked"`
	} `json:"own"`
}

// qa078Settings is a track's rules at a unit as the API answers them.
type qa078Settings struct {
	TrackID  string      `json:"trackId"`
	UnitID   string      `json:"unitId"`
	Defaults string      `json:"defaults"`
	Rules    []qa078Rule `json:"rules"`
}

func (s qa078Settings) rule(t *testing.T, name string) qa078Rule {
	t.Helper()
	for _, r := range s.Rules {
		if r.Rule == name {
			return r
		}
	}
	t.Fatalf("rules %+v have no %s", s.Rules, name)
	return qa078Rule{}
}

// qa078Get returns the track's rules at unit as token, the root when unit
// is empty.
func qa078Get(o rbacOrg, token, unit string) qa078Settings {
	o.t.Helper()
	path := "/api/v1/rules?trackId=" + o.track.ID
	if unit != "" {
		path += "&unitId=" + unit
	}
	resp, body := o.do(http.MethodGet, path, "", token)
	if resp.StatusCode != http.StatusOK {
		o.t.Fatalf("GET %s = %d %s", path, resp.StatusCode, body)
	}
	var s qa078Settings
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		o.t.Fatalf("GET %s: %v in %s", path, err, body)
	}
	return s
}

func qa078Path(o rbacOrg, unit, rule string) string {
	return "/api/v1/rules/" + o.track.ID + "/" + unit + "/" + rule
}

// qa078Put sets rule at unit as token and fails unless it answers status.
func qa078Put(o rbacOrg, token, unit, rule, body string, status int) string {
	o.t.Helper()
	resp, b := o.do(http.MethodPut, qa078Path(o, unit, rule), body, token)
	if resp.StatusCode != status {
		o.t.Fatalf("PUT %s %s = %d %s, want %d", rule, body, resp.StatusCode, b, status)
	}
	return b
}

// qa078Event is an audit event of the rule routes.
type qa078Event struct {
	Actor, TargetType, TargetID, Scope string
	Before, After                      map[string]string
	At                                 time.Time
}

func qa078Events(o rbacOrg, action string) []qa078Event {
	o.t.Helper()
	var out []qa078Event
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT coalesce(actor_person_id::text, ''), target_type, coalesce(target_id::text, ''),
			       coalesce(scope_unit_id::text, ''), coalesce(before, 'null'), coalesce(after, 'null'), occurred_at
			FROM audit_events WHERE action = $1 ORDER BY occurred_at`, action)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (qa078Event, error) {
			var e qa078Event
			var before, after []byte
			if err := row.Scan(&e.Actor, &e.TargetType, &e.TargetID, &e.Scope, &before, &after, &e.At); err != nil {
				return e, err
			}
			if err := json.Unmarshal(before, &e.Before); err != nil {
				return e, err
			}
			return e, json.Unmarshal(after, &e.After)
		})
		return err
	})
	return out
}

// AC-44: a new organisation's rules, as first opened, are AC-44's table for
// Nursing, and for Medicine once a track is switched, at every unit.
func TestAC44EveryDefaultOverTheAPI(t *testing.T) {
	pool, url := newRBACServer(t)
	o := newRBACOrg(t, pool, url)
	_, admin := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})

	type want struct {
		severity string
		limit    int // -1: none
		on       *bool
	}
	on, off := true, false
	table := func(rest, duty, week int) map[string]want {
		return map[string]want{
			"rest":        {"block", rest, nil},
			"duty":        {"block", duty, nil},
			"week":        {"override", week, nil},
			"days":        {"block", 7, nil},
			"type_quota":  {"override", -1, nil},
			"trade_quota": {"override", 4, nil},
			"reason":      {"", -1, &off},
			"on_top":      {"", -1, &on},
		}
	}
	check := func(t *testing.T, s qa078Settings, profile string, w map[string]want) {
		t.Helper()
		if s.Defaults != profile || len(s.Rules) != len(w) {
			t.Fatalf("settings = %+v, want %d rules from %s", s, len(w), profile)
		}
		for name, w := range w {
			r := s.rule(t, name)
			if r.Severity != w.severity || r.From != "" || r.Locked || r.Own != nil {
				t.Errorf("%s/%s = %+v, want %+v from the defaults, unlocked", profile, name, r, w)
			}
			switch {
			case w.on != nil:
				if r.On == nil || *r.On != *w.on || r.Limit != nil {
					t.Errorf("%s/%s on = %v, want %v", profile, name, r.On, *w.on)
				}
			case w.limit >= 0:
				if r.Limit == nil || *r.Limit != w.limit {
					t.Errorf("%s/%s limit = %v, want %d", profile, name, r.Limit, w.limit)
				}
			}
		}
		q := s.rule(t, "type_quota")
		if len(q.Quotas) != 1 || q.Quotas[0].Max != 2 || strings.Join(q.Quotas[0].Codes, "+") != "ช+บ" {
			t.Errorf("%s type quota = %+v, want ชบ ≤ 2", profile, q.Quotas)
		}
	}

	t.Run("AC-44/Nursing's defaults at the root and at a ward", func(t *testing.T) {
		check(t, qa078Get(o, admin, ""), "nursing", table(11*60, 12*60, 60*60))
		check(t, qa078Get(o, admin, o.ward.ID), "nursing", table(11*60, 12*60, 60*60))
	})
	t.Run("AC-44/Medicine's defaults at the root and at a ward", func(t *testing.T) {
		resp, body := o.do(http.MethodPut, "/api/v1/rules/"+o.track.ID+"/defaults", `{"defaults":"medicine"}`, admin)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("switch to medicine = %d %s", resp.StatusCode, body)
		}
		check(t, qa078Get(o, admin, ""), "medicine", table(8*60, 24*60, 80*60))
		check(t, qa078Get(o, admin, o.medicine.ID), "medicine", table(8*60, 24*60, 80*60))
	})
	t.Run("AC-44/switching back gives Nursing's again", func(t *testing.T) {
		resp, body := o.do(http.MethodPut, "/api/v1/rules/"+o.track.ID+"/defaults", `{"defaults":"nursing"}`, admin)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("switch to nursing = %d %s", resp.StatusCode, body)
		}
		check(t, qa078Get(o, admin, o.surgery.ID), "nursing", table(11*60, 12*60, 60*60))
	})
	t.Run("AC-44/defaults that are neither Nursing nor Medicine are refused", func(t *testing.T) {
		for _, b := range []string{`{"defaults":""}`, `{"defaults":"Medicine"}`, `{}`} {
			resp, body := o.do(http.MethodPut, "/api/v1/rules/"+o.track.ID+"/defaults", b, admin)
			qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_defaults_invalid")
		}
	})
}

// AC-43: the nearest unit at or above that sets a rule wins, unless an
// ancestor locked it; the values are held to their bounds.
func TestAC43ResolutionAndBoundsOverTheAPI(t *testing.T) {
	pool, url := newRBACServer(t)
	o := newRBACOrg(t, pool, url)
	_, admin := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	limit := func(s qa078Settings, rule string) (int, string, bool) {
		r := s.rule(t, rule)
		if r.Limit == nil {
			t.Fatalf("%s has no limit: %+v", rule, r)
		}
		return *r.Limit, r.From, r.Locked
	}

	t.Run("AC-43/the nearest unit that sets a rule wins", func(t *testing.T) {
		qa078Put(o, admin, o.org.RootUnitID, "rest", `{"severity":"block","limit":600,"locked":false}`, http.StatusOK)
		qa078Put(o, admin, o.surgery.ID, "rest", `{"severity":"block","limit":540,"locked":false}`, http.StatusOK)
		if l, from, _ := limit(qa078Get(o, admin, o.ward.ID), "rest"); l != 540 || from != o.surgery.ID {
			t.Errorf("ward rest = %d from %s, want Surgery's 540", l, from)
		}
		if l, from, _ := limit(qa078Get(o, admin, o.medicine.ID), "rest"); l != 600 || from != o.org.RootUnitID {
			t.Errorf("Medicine rest = %d from %s, want the root's 600", l, from)
		}
		qa078Put(o, admin, o.ward.ID, "rest", `{"severity":"warn","limit":720,"locked":false}`, http.StatusOK)
		if l, from, _ := limit(qa078Get(o, admin, o.ward.ID), "rest"); l != 720 || from != o.ward.ID {
			t.Errorf("ward rest = %d from %s, want its own 720", l, from)
		}
		if l, from, _ := limit(qa078Get(o, admin, o.surgery.ID), "rest"); l != 540 || from != o.surgery.ID {
			t.Errorf("Surgery rest = %d from %s, want its own 540: a ward's row stays in the ward", l, from)
		}
		resp, body := o.do(http.MethodDelete, qa078Path(o, o.surgery.ID, "rest"), "", admin)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("clear Surgery rest = %d %s", resp.StatusCode, body)
		}
		if l, from, _ := limit(qa078Get(o, admin, o.surgery.ID), "rest"); l != 600 || from != o.org.RootUnitID {
			t.Errorf("Surgery rest after clearing = %d from %s, want the root's 600", l, from)
		}
	})

	t.Run("AC-43/a lock above wins over the units below and their own rows", func(t *testing.T) {
		qa078Put(o, admin, o.ward.ID, "duty", `{"severity":"block","limit":600,"locked":false}`, http.StatusOK)
		qa078Put(o, admin, o.surgery.ID, "duty", `{"severity":"block","limit":720,"locked":true}`, http.StatusOK)
		s := qa078Get(o, admin, o.ward.ID)
		if l, from, locked := limit(s, "duty"); l != 720 || from != o.surgery.ID || !locked {
			t.Errorf("ward duty = %d from %s locked %v, want Surgery's locked 720", l, from, locked)
		}
		if own := s.rule(t, "duty").Own; own == nil || own.Limit == nil || *own.Limit != 600 {
			t.Errorf("ward's own duty = %+v, want its 600 kept but not counting", own)
		}
		resp, body := o.do(http.MethodPut, qa078Path(o, o.ward.ID, "duty"), `{"severity":"block","limit":500,"locked":false}`, admin)
		qaWant(t, resp, body, http.StatusConflict, "rule_locked")
		// The locking unit itself still changes its value; a sibling is untouched.
		qa078Put(o, admin, o.surgery.ID, "duty", `{"severity":"block","limit":700,"locked":true}`, http.StatusOK)
		if l, _, _ := limit(qa078Get(o, admin, o.ward.ID), "duty"); l != 700 {
			t.Errorf("ward duty = %d, want Surgery's new 700", l)
		}
		qa078Put(o, admin, o.medicine.ID, "duty", `{"severity":"block","limit":800,"locked":false}`, http.StatusOK)
		// A lock at the root holds Surgery's own setting too.
		qa078Put(o, admin, o.org.RootUnitID, "duty", `{"severity":"block","limit":900,"locked":true}`, http.StatusOK)
		if l, from, locked := limit(qa078Get(o, admin, o.ward.ID), "duty"); l != 900 || from != o.org.RootUnitID || !locked {
			t.Errorf("ward duty under the root's lock = %d from %s locked %v, want the root's 900", l, from, locked)
		}
		resp, body = o.do(http.MethodPut, qa078Path(o, o.surgery.ID, "duty"), `{"severity":"block","limit":700,"locked":false}`, admin)
		qaWant(t, resp, body, http.StatusConflict, "rule_locked")
		// An edit that leaves locked out is refused and does not lift the lock.
		resp, body = o.do(http.MethodPut, qa078Path(o, o.org.RootUnitID, "duty"), `{"severity":"block","limit":840}`, admin)
		qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_field_invalid")
		resp, body = o.do(http.MethodPut, qa078Path(o, o.org.RootUnitID, "duty"), `{"severity":"block","limit":840,"locked":null}`, admin)
		qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_field_invalid")
		if l, from, locked := limit(qa078Get(o, admin, o.ward.ID), "duty"); l != 900 || from != o.org.RootUnitID || !locked {
			t.Errorf("ward duty after a PUT without locked = %d from %s locked %v, want the root's locked 900", l, from, locked)
		}
		// Lifting the locks lets the nearest unit win again.
		qa078Put(o, admin, o.org.RootUnitID, "duty", `{"severity":"block","limit":900,"locked":false}`, http.StatusOK)
		qa078Put(o, admin, o.surgery.ID, "duty", `{"severity":"block","limit":700,"locked":false}`, http.StatusOK)
		if l, from, locked := limit(qa078Get(o, admin, o.ward.ID), "duty"); l != 600 || from != o.ward.ID || locked {
			t.Errorf("ward duty after unlocking = %d from %s locked %v, want its own 600", l, from, locked)
		}
		qa078Put(o, admin, o.ward.ID, "duty", `{"severity":"block","limit":500,"locked":false}`, http.StatusOK)
	})

	t.Run("AC-43/every limit at and past its bounds", func(t *testing.T) {
		for _, c := range []struct {
			rule   string
			limit  int
			status int
		}{
			{"rest", 0, 422}, {"rest", 1, 200}, {"rest", 2880, 200}, {"rest", 2881, 422},
			{"duty", 0, 422}, {"duty", 1, 200}, {"duty", 2880, 200}, {"duty", 2881, 422},
			{"week", 0, 422}, {"week", 1, 200}, {"week", 10080, 200}, {"week", 10081, 422},
			{"days", 0, 422}, {"days", 1, 200}, {"days", 31, 200}, {"days", 32, 422},
			{"trade_quota", -1, 422}, {"trade_quota", 0, 200}, {"trade_quota", 100, 200}, {"trade_quota", 101, 422},
		} {
			body := fmt.Sprintf(`{"severity":"block","limit":%d,"locked":false}`, c.limit)
			resp, b := o.do(http.MethodPut, qa078Path(o, o.medicine.ID, c.rule), body, admin)
			if c.status == 422 {
				if resp.StatusCode != 422 || !strings.Contains(b, `"rule_limit_invalid"`) {
					t.Errorf("%s %d = %d %s, want 422 rule_limit_invalid", c.rule, c.limit, resp.StatusCode, b)
				}
				continue
			}
			if resp.StatusCode != 200 {
				t.Errorf("%s %d = %d %s, want 200", c.rule, c.limit, resp.StatusCode, b)
				continue
			}
			var s qa078Settings
			if err := json.Unmarshal([]byte(b), &s); err != nil {
				t.Fatal(err)
			}
			if l, from, _ := limit(s, c.rule); l != c.limit || from != o.medicine.ID {
				t.Errorf("%s after setting %d = %d from %s", c.rule, c.limit, l, from)
			}
		}
	})

	t.Run("AC-43/every severity and none other", func(t *testing.T) {
		for _, sev := range []string{"block", "override", "warn", "off"} {
			b := qa078Put(o, admin, o.medicine.ID, "week", `{"severity":"`+sev+`","limit":600,"locked":false}`, http.StatusOK)
			var s qa078Settings
			if err := json.Unmarshal([]byte(b), &s); err != nil {
				t.Fatal(err)
			}
			if got := s.rule(t, "week").Severity; got != sev {
				t.Errorf("week severity = %q, want %q", got, sev)
			}
		}
		for _, sev := range []string{"", "Block", "error"} {
			resp, body := o.do(http.MethodPut, qa078Path(o, o.medicine.ID, "week"), `{"severity":"`+sev+`","limit":600,"locked":false}`, admin)
			qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_severity_invalid")
		}
	})

	t.Run("AC-43/the shift-type quota at and past its bounds", func(t *testing.T) {
		line := func(codes string, max int) string {
			return fmt.Sprintf(`{"codes":[%s],"max":%d}`, codes, max)
		}
		lines := func(n int) string {
			l := make([]string, n)
			for i := range l {
				l[i] = line(`"ด"`, 1)
			}
			return strings.Join(l, ",")
		}
		for _, c := range []struct {
			name, quotas string
			ok           bool
		}{
			{"no lines", ``, false},
			{"10 lines", lines(10), true},
			{"11 lines", lines(11), false},
			{"4 codes", line(`"ช","บ","ด","ข"`, 2), true},
			{"5 codes", line(`"ช","บ","ด","ข","ค"`, 2), false},
			{"no codes", line(``, 2), false},
			{"a repeated code", line(`"ช","ช"`, 2), false},
			{"0 days", line(`"ด"`, 0), true},
			{"31 days", line(`"ด"`, 31), true},
			{"32 days", line(`"ด"`, 32), false},
			{"-1 days", line(`"ด"`, -1), false},
		} {
			body := `{"severity":"override","quotas":[` + c.quotas + `],"locked":false}`
			resp, b := o.do(http.MethodPut, qa078Path(o, o.medicine.ID, "type_quota"), body, admin)
			if c.ok && resp.StatusCode != http.StatusOK {
				t.Errorf("%s = %d %s, want 200", c.name, resp.StatusCode, b)
			}
			if !c.ok && (resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(b, `"rule_quota_invalid"`)) {
				t.Errorf("%s = %d %s, want 422 rule_quota_invalid", c.name, resp.StatusCode, b)
			}
		}
	})

	t.Run("AC-43/the rules that are always on or set elsewhere are not settable here", func(t *testing.T) {
		for _, rule := range []string{"eligibility", "overlap", "cutoff", "REST", "nope"} {
			resp, body := o.do(http.MethodPut, qa078Path(o, o.ward.ID, rule), `{"severity":"block","limit":60,"locked":false}`, admin)
			qaWant(t, resp, body, http.StatusNotFound, "not_found")
			resp, body = o.do(http.MethodDelete, qa078Path(o, o.ward.ID, rule), "", admin)
			qaWant(t, resp, body, http.StatusNotFound, "not_found")
		}
	})

	t.Run("AC-43/an unknown unit or track is not found", func(t *testing.T) {
		missing := "00000000-0000-4000-8000-000000000000"
		resp, body := o.do(http.MethodPut, qa078Path(o, missing, "rest"), `{"severity":"block","limit":600,"locked":false}`, admin)
		qaWant(t, resp, body, http.StatusNotFound, "not_found")
		resp, body = o.do(http.MethodPut, "/api/v1/rules/"+missing+"/"+o.ward.ID+"/rest", `{"severity":"block","limit":600,"locked":false}`, admin)
		qaWant(t, resp, body, http.StatusNotFound, "not_found")
		resp, body = o.do(http.MethodGet, "/api/v1/rules?trackId="+o.track.ID+"&unitId="+missing, "", admin)
		qaWant(t, resp, body, http.StatusNotFound, "not_found")
		resp, body = o.do(http.MethodPut, "/api/v1/rules/"+missing+"/defaults", `{"defaults":"medicine"}`, admin)
		qaWant(t, resp, body, http.StatusNotFound, "not_found")
	})
}

// AC-06: the rule routes need org.manage at the unit, which covers its
// subtree only; the built-in roles without it are refused.
func TestAC06RuleRoutesFollowTheRoleAtTheUnit(t *testing.T) {
	pool, url := newRBACServer(t)
	o := newRBACOrg(t, pool, url)
	_, admin := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	_, surgeryAdmin := o.with("Sam", o.surgery.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	rest := `{"severity":"block","limit":600,"locked":false}`

	t.Run("AC-06/built-in roles without org.manage are refused at the root", func(t *testing.T) {
		for _, role := range []rbac.BuiltinRole{rbac.Staff, rbac.Approver, rbac.RuleOverride, rbac.RosterManager} {
			_, tok := o.with("R "+string(role), o.org.RootUnitID, rbac.RoleRef{Builtin: role})
			before := o.auditCount()
			for _, r := range []struct{ method, path, body string }{
				{http.MethodGet, "/api/v1/rules?trackId=" + o.track.ID, ""},
				{http.MethodPut, "/api/v1/rules/" + o.track.ID + "/defaults", `{"defaults":"medicine"}`},
				{http.MethodPut, qa078Path(o, o.ward.ID, "rest"), rest},
				{http.MethodDelete, qa078Path(o, o.ward.ID, "rest"), ""},
			} {
				resp, body := o.do(r.method, r.path, r.body, tok)
				if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, `"forbidden"`) {
					t.Errorf("%s %s %s = %d %s, want 403", role, r.method, r.path, resp.StatusCode, body)
				}
			}
			if n := o.auditCount(); n != before {
				t.Errorf("%s: audit events %d → %d after refusals", role, before, n)
			}
		}
	})

	t.Run("AC-06/an Org Admin at a department manages its subtree only", func(t *testing.T) {
		qa078Get(o, surgeryAdmin, o.surgery.ID)
		qa078Get(o, surgeryAdmin, o.ward.ID)
		qa078Put(o, surgeryAdmin, o.surgery.ID, "rest", rest, http.StatusOK)
		qa078Put(o, surgeryAdmin, o.ward.ID, "rest", rest, http.StatusOK)
		resp, body := o.do(http.MethodDelete, qa078Path(o, o.ward.ID, "rest"), "", surgeryAdmin)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("clear at the ward = %d %s, want 200", resp.StatusCode, body)
		}
		for _, r := range []struct{ name, method, path, body string }{
			{"read the root", http.MethodGet, "/api/v1/rules?trackId=" + o.track.ID, ""},
			{"read the sibling", http.MethodGet, "/api/v1/rules?trackId=" + o.track.ID + "&unitId=" + o.medicine.ID, ""},
			{"set at the root", http.MethodPut, qa078Path(o, o.org.RootUnitID, "rest"), rest},
			{"set at the sibling", http.MethodPut, qa078Path(o, o.medicine.ID, "rest"), rest},
			{"clear at the root", http.MethodDelete, qa078Path(o, o.org.RootUnitID, "rest"), ""},
			{"clear at the sibling", http.MethodDelete, qa078Path(o, o.medicine.ID, "rest"), ""},
			{"switch the defaults", http.MethodPut, "/api/v1/rules/" + o.track.ID + "/defaults", `{"defaults":"medicine"}`},
		} {
			resp, body := o.do(r.method, r.path, r.body, surgeryAdmin)
			if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, `"forbidden"`) {
				t.Errorf("%s = %d %s, want 403", r.name, resp.StatusCode, body)
			}
		}
	})

	t.Run("AC-06/only a holder at the locking unit or above lifts a lock", func(t *testing.T) {
		qa078Put(o, admin, o.org.RootUnitID, "days", `{"severity":"block","limit":6,"locked":true}`, http.StatusOK)
		resp, body := o.do(http.MethodPut, qa078Path(o, o.org.RootUnitID, "days"), `{"severity":"block","limit":6,"locked":false}`, surgeryAdmin)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = o.do(http.MethodDelete, qa078Path(o, o.org.RootUnitID, "days"), "", surgeryAdmin)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = o.do(http.MethodPut, qa078Path(o, o.surgery.ID, "days"), `{"severity":"block","limit":7,"locked":false}`, surgeryAdmin)
		qaWant(t, resp, body, http.StatusConflict, "rule_locked")
		if r := qa078Get(o, surgeryAdmin, o.ward.ID).rule(t, "days"); !r.Locked || r.Limit == nil || *r.Limit != 6 {
			t.Errorf("ward days = %+v, want the root's locked 6", r)
		}
		qa078Put(o, surgeryAdmin, o.surgery.ID, "week", `{"severity":"block","limit":3000,"locked":true}`, http.StatusOK)
		qa078Put(o, surgeryAdmin, o.surgery.ID, "week", `{"severity":"block","limit":3000,"locked":false}`, http.StatusOK)
	})
}

// AC-50: every change through the rule routes is an audit event with the
// actor, action, target, before and after values, and time; a refusal or a
// change that changes nothing writes none.
func TestAC50RuleChangesAreAuditedWithBeforeAndAfter(t *testing.T) {
	pool, url := newRBACServer(t)
	o := newRBACOrg(t, pool, url)
	adminP, admin := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	sam, surgeryAdmin := o.with("Sam", o.surgery.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	start := time.Now().Add(-time.Minute)

	qa078Put(o, surgeryAdmin, o.surgery.ID, "rest", `{"severity":"block","limit":600,"locked":false}`, http.StatusOK)
	qa078Put(o, surgeryAdmin, o.surgery.ID, "rest", `{"severity":"warn","limit":540,"locked":false}`, http.StatusOK)
	qa078Put(o, surgeryAdmin, o.surgery.ID, "rest", `{"severity":"warn","limit":540,"locked":true}`, http.StatusOK)
	qa078Put(o, surgeryAdmin, o.surgery.ID, "rest", `{"severity":"warn","limit":540,"locked":true}`, http.StatusOK)
	qa078Put(o, admin, o.ward.ID, "on_top", `{"on":false,"locked":false}`, http.StatusOK)

	t.Run("AC-50/rule.set has the actor, target, before, after and time", func(t *testing.T) {
		evs := qa078Events(o, "rule.set")
		if len(evs) != 4 {
			t.Fatalf("rule.set events = %+v, want 4: the repeat changes nothing", evs)
		}
		for i, e := range evs[:3] {
			if e.Actor != sam.ID || e.TargetType != "track" || e.TargetID != o.track.ID || e.Scope != o.surgery.ID ||
				e.At.Before(start) || e.At.After(time.Now().Add(time.Minute)) {
				t.Errorf("event %d = %+v, want Sam's change of the track at Surgery, now", i, e)
			}
		}
		if evs[0].Before != nil || evs[0].After["limit"] != "600" || evs[0].After["severity"] != "block" {
			t.Errorf("first set = %+v, want no before and 600 Block after", evs[0])
		}
		if evs[1].Before["limit"] != "600" || evs[1].Before["severity"] != "block" ||
			evs[1].After["limit"] != "540" || evs[1].After["severity"] != "warn" {
			t.Errorf("change = %+v, want 600 Block → 540 Warn", evs[1])
		}
		if evs[2].Before["locked"] != "false" || evs[2].After["locked"] != "true" || evs[2].After["limit"] != "540" {
			t.Errorf("lock = %+v, want locked false → true", evs[2])
		}
		if e := evs[3]; e.Actor != adminP.ID || e.Scope != o.ward.ID || e.After["rule"] != "on_top" || e.After["on"] != "false" {
			t.Errorf("toggle = %+v, want the admin's on_top off at the ward", e)
		}
	})

	t.Run("AC-50/refusals write no event", func(t *testing.T) {
		before := o.auditCount()
		resp, body := o.do(http.MethodPut, qa078Path(o, o.ward.ID, "rest"), `{"severity":"block","limit":600,"locked":false}`, admin)
		qaWant(t, resp, body, http.StatusConflict, "rule_locked")
		resp, body = o.do(http.MethodPut, qa078Path(o, o.ward.ID, "days"), `{"severity":"block","limit":99,"locked":false}`, admin)
		qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_limit_invalid")
		resp, body = o.do(http.MethodPut, qa078Path(o, o.org.RootUnitID, "days"), `{"severity":"block","limit":5,"locked":false}`, surgeryAdmin)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = o.do(http.MethodPut, "/api/v1/rules/"+o.track.ID+"/defaults", `{"defaults":"x"}`, admin)
		qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_defaults_invalid")
		resp, body = o.do(http.MethodPut, qa078Path(o, o.surgery.ID, "rest"), `{"severity":"warn","limit":540}`, surgeryAdmin)
		qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_field_invalid")
		resp, body = o.do(http.MethodPut, qa078Path(o, o.ward.ID, "trade_quota"), `{"severity":"block","locked":false}`, admin)
		qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_limit_invalid")
		resp, body = o.do(http.MethodPut, qa078Path(o, o.ward.ID, "reason"), `{"locked":false}`, admin)
		qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_field_invalid")
		resp, body = o.do(http.MethodPut, qa078Path(o, o.ward.ID, "reason"), `{"on":true,"severity":"warn","locked":false}`, admin)
		qaWant(t, resp, body, http.StatusUnprocessableEntity, "rule_field_invalid")
		s := qa078Get(o, admin, o.ward.ID)
		if r := s.rule(t, "trade_quota"); r.From != "" || r.Limit == nil || *r.Limit != 4 {
			t.Errorf("ward trade quota after a PUT without limit = %+v, want the default 4", r)
		}
		if r := s.rule(t, "rest"); !r.Locked || r.From != o.surgery.ID {
			t.Errorf("ward rest after a PUT without locked = %+v, want Surgery's lock kept", r)
		}
		resp, body = o.do(http.MethodDelete, qa078Path(o, o.medicine.ID, "rest"), "", admin)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("clear with no row = %d %s", resp.StatusCode, body)
		}
		if n := o.auditCount(); n != before {
			t.Errorf("audit events %d → %d", before, n)
		}
	})

	t.Run("AC-50/rule.cleared has the row it removed", func(t *testing.T) {
		resp, body := o.do(http.MethodDelete, qa078Path(o, o.surgery.ID, "rest"), "", surgeryAdmin)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("clear = %d %s", resp.StatusCode, body)
		}
		evs := qa078Events(o, "rule.cleared")
		if len(evs) != 1 || evs[0].Actor != sam.ID || evs[0].TargetID != o.track.ID || evs[0].Scope != o.surgery.ID ||
			evs[0].Before["rule"] != "rest" || evs[0].Before["limit"] != "540" || evs[0].Before["locked"] != "true" ||
			evs[0].After != nil || evs[0].At.Before(start) {
			t.Errorf("rule.cleared = %+v, want Sam's removal of the locked 540", evs)
		}
	})

	t.Run("AC-50/rule.defaults_changed has the actor and both profiles", func(t *testing.T) {
		for _, p := range []string{"medicine", "medicine", "nursing"} {
			resp, body := o.do(http.MethodPut, "/api/v1/rules/"+o.track.ID+"/defaults", `{"defaults":"`+p+`"}`, admin)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("defaults %s = %d %s", p, resp.StatusCode, body)
			}
		}
		evs := qa078Events(o, "rule.defaults_changed")
		if len(evs) != 2 || evs[0].Actor != adminP.ID || evs[0].TargetID != o.track.ID || evs[0].Scope != o.org.RootUnitID ||
			evs[0].Before["defaults"] != "nursing" || evs[0].After["defaults"] != "medicine" ||
			evs[1].Before["defaults"] != "medicine" || evs[1].After["defaults"] != "nursing" {
			t.Errorf("rule.defaults_changed = %+v, want nursing → medicine → nursing", evs)
		}
	})
}

// AC-58: one organisation's rules neither reach nor change another's.
func TestAC58RulesStayInTheirOrganisation(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	b := newRBACOrg(t, pool, url)
	_, adminA := a.with("Admin A", a.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	_, adminB := b.with("Admin B", b.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})

	qa078Put(b, adminB, b.org.RootUnitID, "rest", `{"severity":"block","limit":300,"locked":true}`, http.StatusOK)
	resp, body := b.do(http.MethodPut, "/api/v1/rules/"+b.track.ID+"/defaults", `{"defaults":"medicine"}`, adminB)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("B defaults = %d %s", resp.StatusCode, body)
	}

	t.Run("AC-58/another organisation's rows and lock do not apply", func(t *testing.T) {
		s := qa078Get(a, adminA, a.ward.ID)
		r := s.rule(t, "rest")
		if s.Defaults != "nursing" || r.Locked || r.From != "" || r.Limit == nil || *r.Limit != 660 {
			t.Errorf("A's ward rest = %+v (defaults %s), want Nursing's unlocked 660", r, s.Defaults)
		}
		qa078Put(a, adminA, a.ward.ID, "rest", `{"severity":"block","limit":600,"locked":false}`, http.StatusOK)
	})

	t.Run("AC-58/another organisation's ids answer not found and change nothing", func(t *testing.T) {
		beforeB := b.auditCount()
		other := func(track, unit, rule string) string { return "/api/v1/rules/" + track + "/" + unit + "/" + rule }
		for _, r := range []struct{ name, method, path, body string }{
			{"read B's track at B's unit", http.MethodGet, "/api/v1/rules?trackId=" + b.track.ID + "&unitId=" + b.ward.ID, ""},
			{"read A's track at B's root", http.MethodGet, "/api/v1/rules?trackId=" + a.track.ID + "&unitId=" + b.org.RootUnitID, ""},
			{"set B's track at B's root", http.MethodPut, other(b.track.ID, b.org.RootUnitID, "rest"), `{"severity":"off","limit":1,"locked":false}`},
			{"set A's track at B's root", http.MethodPut, other(a.track.ID, b.org.RootUnitID, "rest"), `{"severity":"off","limit":1,"locked":false}`},
			{"clear B's track at B's root", http.MethodDelete, other(b.track.ID, b.org.RootUnitID, "rest"), ""},
			{"switch B's defaults", http.MethodPut, "/api/v1/rules/" + b.track.ID + "/defaults", `{"defaults":"nursing"}`},
		} {
			resp, body := a.do(r.method, r.path, r.body, adminA)
			if resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `"not_found"`) {
				t.Errorf("%s = %d %s, want 404 not_found", r.name, resp.StatusCode, body)
			}
		}
		// A's session at B's host is not a session there.
		resp, body := b.do(http.MethodGet, "/api/v1/rules?trackId="+b.track.ID, "", adminA)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("A's token at B's host = %d %s, want 401", resp.StatusCode, body)
		}
		s := qa078Get(b, adminB, b.ward.ID)
		r := s.rule(t, "rest")
		if s.Defaults != "medicine" || !r.Locked || r.Severity != "block" || r.Limit == nil || *r.Limit != 300 ||
			r.From != b.org.RootUnitID {
			t.Errorf("B's rest = %+v (defaults %s), want its locked 300 Block, Medicine", r, s.Defaults)
		}
		if n := b.auditCount(); n != beforeB {
			t.Errorf("B's audit events %d → %d", beforeB, n)
		}
	})
}
