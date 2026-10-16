package main

// VEIN-112 QA: the Stage 2 pilot runbook in src/deploy/README.md and the
// Plan 9 settings in vein.env.example say what the code does, leave the
// user's open questions 2 and 5 as decisions, and mark every step (human).

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
)

const qa112Heading = "### Stage 2: LINE notifications and PDPA"

var qa112Step = regexp.MustCompile(`(?m)^\d+\. \*\*`)

// qa112Steps returns the Stage 2 section's intro and each numbered step,
// in order, each from its number on.
func qa112Steps(t *testing.T) (intro string, steps []string) {
	t.Helper()
	section := runbookSection(t, qa112Heading)
	idx := qa112Step.FindAllStringIndex(section, -1)
	if len(idx) == 0 {
		t.Fatal("the Stage 2 section has no numbered steps")
	}
	intro = section[:idx[0][0]]
	for i, m := range idx {
		end := len(section)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		steps = append(steps, section[m[0]:end])
	}
	return intro, steps
}

// AC-47, AC-49, AC-61: every Stage 2 step is a person's, and the two
// questions only the hospital and product owner can answer stay open.
func TestAC47QA112TheStage2StepsAreHumanAndLeaveTheDecisionsOpen(t *testing.T) {
	intro, steps := qa112Steps(t)
	t.Run("AC-47/six numbered steps, every one (human)", func(t *testing.T) {
		if !strings.HasPrefix(strings.TrimSpace(intro), "**(human)** every step") || !strings.Contains(flat(intro), "No agent runs any of them") {
			t.Errorf("the Stage 2 intro does not say every step is (human) and no agent runs one: %q", flat(intro))
		}
		if len(steps) != 6 {
			t.Fatalf("Stage 2 has %d numbered steps, want 6", len(steps))
		}
		for i, s := range steps {
			title, _, ok := strings.Cut(strings.SplitN(s, "**", 2)[1], "**")
			if !ok || !strings.Contains(title, "(human") {
				t.Errorf("step %d's title %q is not marked (human)", i+1, title)
			}
		}
	})
	t.Run("AC-47/open question 2 is a decision, and pushing waits on it", func(t *testing.T) {
		s := flat(steps[0]) + " " + flat(steps[2])
		for _, want := range []string{"**Decision (open question 2", "this runbook does not make it",
			"`VEIN_LINE_PUSH` stays off", "Only once step 1's decision is recorded"} {
			if !strings.Contains(s, want) {
				t.Errorf("steps 1 and 3 do not say %q", want)
			}
		}
		if strings.Contains(flat(intro)+s, "the hospital holds and pays") {
			t.Error("the runbook states open question 2's default as the answer")
		}
	})
	t.Run("AC-61/open question 5 is a decision for who takes requests and for backups", func(t *testing.T) {
		for i, want := range map[int][]string{
			4: {"**Decision (open question 5", "this runbook does not name them"},
			5: {"**Decision (open question 5", "this runbook does not set it"},
		} {
			for _, w := range want {
				if !strings.Contains(flat(steps[i]), w) {
					t.Errorf("step %d does not say %q", i+1, w)
				}
			}
		}
		if !strings.Contains(flat(intro), "recommendations, not answers") {
			t.Error("the intro does not say the defaults are recommendations, not answers")
		}
	})
}

// AC-47, AC-61: each setting, default and behaviour Stage 2 states is the
// code's.
func TestAC47QA112TheStage2RunbookStatesWhatTheCodeDoes(t *testing.T) {
	section := flat(runbookSection(t, qa112Heading))
	has := func(t *testing.T, want string) {
		t.Helper()
		if !strings.Contains(section, want) {
			t.Errorf("Stage 2 does not say %q", want)
		}
	}
	t.Run("AC-47/the notifier's interval and its default", func(t *testing.T) {
		has(t, "`VEIN_NOTIFY_INTERVAL` (default 30s)")
		if d, err := notifyInterval(func(string) string { return "" }); err != nil || d != 30*time.Second {
			t.Errorf("notifyInterval(unset) = %v, %v; want 30s", d, err)
		}
	})
	t.Run("AC-47/only notices less than a day old are pushed", func(t *testing.T) {
		has(t, "less than a day old")
		has(t, "Notices more than a day old are never sent")
		if notify.MaxAge != 24*time.Hour {
			t.Errorf("notify.MaxAge = %v, want a day", notify.MaxAge)
		}
	})
	t.Run("AC-47/the journal line and its counts", func(t *testing.T) {
		src, err := os.ReadFile(filepath.Join("..", "..", "internal", "notify", "notify.go"))
		if err != nil {
			t.Fatal(err)
		}
		has(t, "grep 'notify: round'")
		if !strings.Contains(string(src), `"notify: round"`) {
			t.Error("the notifier logs no \"notify: round\" line")
		}
		for _, key := range []string{"sent", "unlinked", "no_channel", "failed"} {
			has(t, "`"+key+"`")
			if !strings.Contains(string(src), `"`+key+`", d.`) {
				t.Errorf("the notifier's round line has no %q count", key)
			}
		}
	})
	t.Run("AC-47/the LINE link is the organisation's address from VEIN_BASE_DOMAIN", func(t *testing.T) {
		has(t, "`https://<slug>.<base domain>`, which Vein builds from `VEIN_BASE_DOMAIN`")
		if got := appURLFor("vein.example", ":443")("ward"); got != "https://ward.vein.example" {
			t.Errorf("appURLFor(vein.example)(ward) = %q", got)
		}
	})
	t.Run("AC-47/VEIN_LINE_PUSH=on pushes, unset does not", func(t *testing.T) {
		has(t, "`VEIN_LINE_PUSH=on`")
		if m, err := linePush(func(string) string { return "on" }); err != nil || m == nil {
			t.Errorf("linePush(on) = %v, %v; want a messenger", m, err)
		}
		if m, err := linePush(func(string) string { return "" }); err != nil || m != nil {
			t.Errorf("linePush(unset) = %v, %v; want none", m, err)
		}
	})
	t.Run("AC-61/the anonymiser's interval, its default and off, and the year", func(t *testing.T) {
		has(t, "`VEIN_ANONYMISE_INTERVAL` (default 1h; `0` turns it off)")
		has(t, "deactivated a year ago or more")
		if d, err := anonymiseInterval(func(string) string { return "" }); err != nil || d != time.Hour {
			t.Errorf("anonymiseInterval(unset) = %v, %v; want 1h", d, err)
		}
		if d, err := anonymiseInterval(func(string) string { return "0" }); err != nil || d != 0 {
			t.Errorf("anonymiseInterval(0) = %v, %v; want off", d, err)
		}
		if pdpa.Lapse != "1 year" {
			t.Errorf("pdpa.Lapse = %q, want 1 year", pdpa.Lapse)
		}
	})
	t.Run("AC-61/the audit actions and the permission it names exist", func(t *testing.T) {
		var src []byte
		for _, f := range []string{"httpapi/pdpa.go", "pdpa/pdpa.go"} {
			b, err := os.ReadFile(filepath.Join("..", "..", "internal", f))
			if err != nil {
				t.Fatal(err)
			}
			src = append(src, b...)
		}
		for _, name := range []string{"person.data_exported", "person.erased", "people.manage"} {
			has(t, "`"+name+"`")
			if !strings.Contains(string(src), name) {
				t.Errorf("internal/httpapi/pdpa.go and internal/pdpa/pdpa.go do not name %s", name)
			}
		}
	})
}

// AC-49: each label Stage 2 tells staff to look for is the app's English
// label.
func TestAC49QA112TheStage2LabelsAreTheApps(t *testing.T) {
	section := flat(runbookSection(t, qa112Heading))
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "lib", "i18n", "en.json"))
	if err != nil {
		t.Fatal(err)
	}
	var en map[string]any
	if err := json.Unmarshal(raw, &en); err != nil {
		t.Fatal(err)
	}
	lookup := func(key string) string {
		var v any = en
		for _, part := range strings.Split(key, ".") {
			m, ok := v.(map[string]any)
			if !ok {
				return ""
			}
			v = m[part]
		}
		s, _ := v.(string)
		return s
	}
	for key, label := range map[string]string{
		"settings.title":        "Settings",
		"settings.lineConnect":  "Connect LINE",
		"notices.linkLine":      "Link LINE",
		"account.title":         "My account",
		"account.digest.optIn":  "Send me the daily digest",
		"account.data.download": "Download my data",
		"people.title":          "People",
		"people.data.erase":     "Erase their data",
	} {
		t.Run("AC-49/"+label, func(t *testing.T) {
			if got := lookup(key); got != label {
				t.Errorf("en.json %s = %q, want %q", key, got, label)
			}
			if !strings.Contains(section, label) {
				t.Errorf("Stage 2 does not name %q", label)
			}
		})
	}
}

// AC-47, AC-61: vein.env.example ships the three Plan 9 settings commented
// out, each at serve's default, so the shipped file pushes nothing to LINE.
func TestAC47QA112TheEnvExamplesPlan9SettingsAreServesDefaults(t *testing.T) {
	f, err := os.Open(filepath.Join(deployDir, "vein.env.example"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	commented := map[string]string{}
	var comments strings.Builder
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if k, v, ok := strings.Cut(strings.TrimPrefix(line, "#"), "="); ok && strings.HasPrefix(line, "#VEIN_") {
			commented[k] = v
		} else if strings.HasPrefix(line, "#") {
			comments.WriteString(strings.TrimPrefix(line, "#") + " ")
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	text := flat(comments.String())
	t.Run("AC-47/VEIN_NOTIFY_INTERVAL", func(t *testing.T) {
		v, ok := commented["VEIN_NOTIFY_INTERVAL"]
		d, err := notifyInterval(func(string) string { return v })
		if !ok || err != nil || d != notify.Every {
			t.Errorf("#VEIN_NOTIFY_INTERVAL=%q (%v): notifyInterval = %v, %v; want notify.Every %v", v, ok, d, err, notify.Every)
		}
		if off, err := notifyInterval(func(string) string { return "0" }); err != nil || off != 0 ||
			!strings.Contains(text, "VEIN_NOTIFY_INTERVAL (default 30s, 0 turns it off)") {
			t.Errorf("the comment's default and off do not match: %v, %v", off, err)
		}
	})
	t.Run("AC-47/VEIN_LINE_PUSH, off unless set", func(t *testing.T) {
		v, ok := commented["VEIN_LINE_PUSH"]
		if m, err := linePush(func(string) string { return v }); !ok || err != nil || m == nil {
			t.Errorf("#VEIN_LINE_PUSH=%q (%v): linePush = %v, %v; want it to push once uncommented", v, ok, m, err)
		}
		app := readEnvFile(t, "vein.env.example")
		if m, err := linePush(envOf(app)); err != nil || m != nil {
			t.Errorf("the shipped vein.env pushes to LINE: %v, %v", m, err)
		}
		if !strings.Contains(text, "VEIN_LINE_PUSH=on (off unless set)") || !strings.Contains(text, "Stage 2 test-push step") {
			t.Error("the comment does not say pushing is off unless set and is turned on at Stage 2's test push")
		}
	})
	t.Run("AC-61/VEIN_ANONYMISE_INTERVAL", func(t *testing.T) {
		v, ok := commented["VEIN_ANONYMISE_INTERVAL"]
		d, err := anonymiseInterval(func(string) string { return v })
		if !ok || err != nil || d != pdpa.Every {
			t.Errorf("#VEIN_ANONYMISE_INTERVAL=%q (%v): anonymiseInterval = %v, %v; want pdpa.Every %v", v, ok, d, err, pdpa.Every)
		}
		if _, err := anonymiseInterval(func(string) string { return "500ms" }); err == nil {
			t.Error("anonymiseInterval(500ms) is accepted; the comment says at least 1s")
		}
		if !strings.Contains(text, "VEIN_ANONYMISE_INTERVAL (default 1h; at least 1s, or 0 to turn it off)") {
			t.Error("the comment does not state the anonymiser's default, least and off")
		}
	})
}
