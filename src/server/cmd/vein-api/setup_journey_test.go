package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// decodeAs decodes raw into a T, failing the test if it cannot.
func decodeAs[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return v
}

// xlsxOf is an .xlsx staff list: a header row, then rows.
func xlsxOf(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	all := append([][]any{{"Staff ID", "Name", "Track", "Rank", "Home unit"}}, rows...)
	for i, r := range all {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type setupState struct {
	Steps []struct {
		Step string `json:"step"`
		Done bool   `json:"done"`
	} `json:"steps"`
}

func (s setupState) done() map[string]bool {
	m := map[string]bool{}
	for _, st := range s.Steps {
		m[st.Step] = st.Done
	}
	return m
}

// AC-01 to AC-08, end to end: the Org Admin vein-api create-org invited
// signs in at the organisation's subdomain and works through the setup
// checklist, through the real vein-api server and database: the unit tree
// with a trading boundary, a track with ranks, a shift type, a staff list
// imported from Excel, a role, the rules and the settings, marking each step
// done; then reopens one. Vitest checks the screens that send these calls.
//
// The subtests are one ordered sequence, each building on the ones before:
// never run them filtered with -run. The sequence stops at the first that
// fails, which reports the failure itself.
func TestAC07AnOrgAdminCompletesTheSetupChecklist(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "set-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Setup Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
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
	// step runs one subtest of the sequence, pointing b at its t, unless an
	// earlier one failed.
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			b.t = t
			f(t)
		})
	}
	mark := func(t *testing.T, step string) {
		t.Helper()
		_, raw := b.expect(http.MethodPut, "/api/v1/setup/steps/"+step, map[string]bool{"done": true}, http.StatusOK)
		if !decodeAs[setupState](t, raw).done()[step] {
			t.Fatalf("after marking %s: %s", step, raw)
		}
	}

	step("AC-07/a new organisation's checklist has every step open, in order", func(t *testing.T) {
		_, raw := b.expect(http.MethodGet, "/api/v1/setup", nil, http.StatusOK)
		s := decodeAs[setupState](t, raw)
		var order []string
		for _, st := range s.Steps {
			order = append(order, st.Step)
			if st.Done {
				t.Errorf("step %s is done in a new organisation", st.Step)
			}
		}
		if fmt.Sprint(order) != "[tree tracks shift_types people roles rules settings]" {
			t.Errorf("steps = %v", order)
		}
	})

	type unit struct {
		ID       string `json:"id"`
		ParentID string `json:"parentId"`
		Name     string `json:"name"`
		Boundary bool   `json:"boundary"`
	}
	var medicine unit
	step("AC-01/AC-02/the tree: units at any depth, one a trading boundary", func(t *testing.T) {
		_, raw := b.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		units := decodeAs[[]unit](t, raw)
		if len(units) == 0 {
			t.Fatalf("units = %s, want the root", raw)
		}
		root := units[0]
		_, raw = b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Medicine"}, http.StatusCreated)
		medicine = decodeAs[unit](t, raw)
		b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": medicine.ID, "name": "Ward 5"}, http.StatusCreated)
		_, raw = b.expect(http.MethodPatch, "/api/v1/units/"+medicine.ID, map[string]bool{"boundary": true}, http.StatusOK)
		if !decodeAs[unit](t, raw).Boundary {
			t.Errorf("Medicine = %s, want a boundary", raw)
		}
		mark(t, "tree")
	})

	var trackID string
	step("AC-03/tracks and ranks", func(t *testing.T) {
		_, raw := b.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
		trackID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		mark(t, "tracks")
	})

	step("AC-04/shift types", func(t *testing.T) {
		b.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ด", "label": "Night", "start": "20:00",
			"lengthMinutes": 720, "colour": "#1e3a8a", "trackId": trackID}, http.StatusCreated)
		mark(t, "shift_types")
	})

	var nurseID string
	step("AC-05/people, imported from an Excel staff list", func(t *testing.T) {
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Medicine / Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Medicine"})
		_, raw := b.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		if r := decodeAs[map[string]int](t, raw); r["created"] != 2 || r["updated"] != 0 {
			t.Errorf("import = %s, want two people created", raw)
		}
		// The same list again, its staff IDs in another case, changes no one.
		file = xlsxOf(t, []any{"n001", "Malee", "Nursing", "RN", "Medicine / Ward 5"}, []any{"n002", "Suda", "Nursing", "PN", "Medicine"})
		_, raw = b.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		if r := decodeAs[map[string]int](t, raw); r["created"] != 0 || r["unchanged"] != 2 {
			t.Errorf("second import = %s, want both unchanged", raw)
		}
		_, raw = b.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			if p.StaffID == "N001" {
				nurseID = p.ID
			}
		}
		if nurseID == "" {
			t.Fatalf("people = %s, want N001", raw)
		}
		b.expect(http.MethodPost, "/api/v1/people/"+nurseID+"/invite", nil, http.StatusCreated)
		mark(t, "people")
	})

	step("AC-06/roles", func(t *testing.T) {
		b.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": nurseID, "unitId": medicine.ID,
			"role": map[string]string{"builtin": "approver"}}, http.StatusCreated)
		mark(t, "roles")
	})

	// Before Plan 7 the rules step only shows AC-44's defaults: marking it
	// done is all it offers.
	step("AC-07/the rules step", func(t *testing.T) {
		mark(t, "rules")
	})

	step("AC-08/settings: the trade cutoff, LINE and the default language", func(t *testing.T) {
		b.expect(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 12, "defaultLanguage": "en"}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1650000000",
			"loginChannelSecret": "0123456789abcdef0123456789abcdef", "messagingAccessToken": "journey-token-0123456789"}, http.StatusOK)
		mark(t, "settings")
		_, raw := b.expect(http.MethodGet, "/api/v1/settings", nil, http.StatusOK)
		if s := decodeAs[struct {
			TradeCutoffHours int `json:"tradeCutoffHours"`
		}](t, raw); s.TradeCutoffHours != 12 {
			t.Errorf("settings = %s, want the trade cutoff 12 hours", raw)
		}
		_, raw = b.expect(http.MethodGet, "/api/v1/org", nil, http.StatusOK)
		if decodeAs[map[string]string](t, raw)["defaultLanguage"] != "en" {
			t.Errorf("org = %s, want the default language en", raw)
		}
	})

	step("AC-07/every step is done, and any can be reopened", func(t *testing.T) {
		_, raw := b.expect(http.MethodGet, "/api/v1/setup", nil, http.StatusOK)
		done := decodeAs[setupState](t, raw).done()
		if len(done) != 7 {
			t.Errorf("setup = %s, want seven steps", raw)
		}
		for st, d := range done {
			if !d {
				t.Errorf("step %s is open after the walkthrough", st)
			}
		}
		_, raw = b.expect(http.MethodPut, "/api/v1/setup/steps/tree", map[string]bool{"done": false}, http.StatusOK)
		if decodeAs[setupState](t, raw).done()["tree"] {
			t.Errorf("tree after reopening: %s", raw)
		}
	})
}
