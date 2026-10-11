package main

// QA acceptance tests for VEIN-081 (AC-07, AC-43, AC-44; Plan 7, Task 9):
// the rules step through the real vein-api server and database. The setup
// journey switches to Medicine first, so these check what a new
// organisation sees when rules are first opened (Nursing), that a refused
// change under a lock leaves the rule as it was, and that lifting the lock
// lets the nearest unit win again.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

type qa081Rule struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Limit    *int   `json:"limit"`
	On       *bool  `json:"on"`
	From     string `json:"from"`
	Locked   bool   `json:"locked"`
}

type qa081Settings struct {
	Defaults string      `json:"defaults"`
	Rules    []qa081Rule `json:"rules"`
}

func TestAC44AC43QA081TheRulesStepThroughTheRealServer(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "r81-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Rules Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	m := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	addr, _, _ := startServe(t, envOf(env))
	b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
	t.Cleanup(b.client.CloseIdleConnections)
	b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "a0001", "code": m[1]}, http.StatusOK)
	b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)

	type unit struct {
		ID string `json:"id"`
	}
	_, raw := b.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
	root := decodeAs[[]unit](t, raw)[0]
	_, raw = b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Medicine"}, http.StatusCreated)
	medicine := decodeAs[unit](t, raw)
	_, raw = b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": medicine.ID, "name": "Ward 5"}, http.StatusCreated)
	ward := decodeAs[unit](t, raw)
	_, raw = b.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
	track := decodeAs[unit](t, raw).ID

	get := func(t *testing.T, unitID string) (string, map[string]qa081Rule) {
		t.Helper()
		b.t = t
		_, raw := b.expect(http.MethodGet, "/api/v1/rules?trackId="+track+"&unitId="+unitID, nil, http.StatusOK)
		s := decodeAs[qa081Settings](t, raw)
		byName := map[string]qa081Rule{}
		for _, r := range s.Rules {
			byName[r.Rule] = r
		}
		return s.Defaults, byName
	}
	limit := func(r qa081Rule) int {
		if r.Limit == nil {
			return -1
		}
		return *r.Limit
	}

	t.Run("AC-44/a new organisation's rules open on Nursing's defaults, at the root and at a ward", func(t *testing.T) {
		for _, u := range []string{root.ID, ward.ID} {
			defaults, rules := get(t, u)
			if defaults != "nursing" {
				t.Errorf("defaults at %s = %q, want nursing", u, defaults)
			}
			for name, w := range map[string]struct {
				severity string
				limit    int
			}{
				"rest": {"block", 660}, "duty": {"block", 720}, "week": {"override", 3600},
				"days": {"block", 7}, "trade_quota": {"override", 4},
			} {
				r := rules[name]
				if r.Severity != w.severity || limit(r) != w.limit || r.From != "" || r.Locked {
					t.Errorf("%s at %s = %+v, want %s %d from the defaults, unlocked", name, u, r, w.severity, w.limit)
				}
			}
			if r := rules["reason"]; r.On == nil || *r.On {
				t.Errorf("reason at %s = %+v, want off", u, r)
			}
			if r := rules["on_top"]; r.On == nil || !*r.On {
				t.Errorf("on_top at %s = %+v, want on", u, r)
			}
		}
	})

	t.Run("AC-43/a change refused under a lock leaves the rule as it was", func(t *testing.T) {
		b.t = t
		b.expect(http.MethodPut, "/api/v1/rules/"+track+"/"+medicine.ID+"/rest",
			map[string]any{"severity": "block", "limit": 600, "locked": true}, http.StatusOK)
		_, raw := b.expect(http.MethodPut, "/api/v1/rules/"+track+"/"+ward.ID+"/rest",
			map[string]any{"severity": "warn", "limit": 540, "locked": false}, http.StatusConflict)
		var e struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(raw, &e); err != nil || e.Error.Code != "rule_locked" {
			t.Errorf("refusal = %s, want rule_locked", raw)
		}
		_, rules := get(t, ward.ID)
		if r := rules["rest"]; limit(r) != 600 || r.Severity != "block" || r.From != medicine.ID || !r.Locked {
			t.Errorf("rest at Ward 5 = %+v, want Medicine's locked 600 unchanged", r)
		}
	})

	t.Run("AC-43/lifting the lock lets Ward 5's own value win", func(t *testing.T) {
		b.t = t
		b.expect(http.MethodPut, "/api/v1/rules/"+track+"/"+medicine.ID+"/rest",
			map[string]any{"severity": "block", "limit": 600, "locked": false}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/rules/"+track+"/"+ward.ID+"/rest",
			map[string]any{"severity": "block", "limit": 540, "locked": false}, http.StatusOK)
		_, rules := get(t, ward.ID)
		if r := rules["rest"]; limit(r) != 540 || r.From != ward.ID || r.Locked {
			t.Errorf("rest at Ward 5 = %+v, want its own 540", r)
		}
		_, rules = get(t, medicine.ID)
		if r := rules["rest"]; limit(r) != 600 || r.From != medicine.ID {
			t.Errorf("rest at Medicine = %+v, want its own 600", r)
		}
	})

	t.Run("AC-07/the rules step is marked done and reopened", func(t *testing.T) {
		b.t = t
		_, raw := b.expect(http.MethodPut, "/api/v1/setup/steps/rules", map[string]bool{"done": true}, http.StatusOK)
		if !decodeAs[setupState](t, raw).done()["rules"] {
			t.Fatalf("after marking rules: %s", raw)
		}
		_, raw = b.expect(http.MethodPut, "/api/v1/setup/steps/rules", map[string]bool{"done": false}, http.StatusOK)
		if decodeAs[setupState](t, raw).done()["rules"] {
			t.Errorf("after reopening rules: %s", raw)
		}
	})
}
