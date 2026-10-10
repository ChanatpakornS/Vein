package rules_test

// QA acceptance tests for VEIN-075 (AC-43): rules.Resolve, rules.ForParty and
// rules.Stricter judged against the story's Given/When/Then and the Plan 7
// open-question defaults (question 3: severity and limit each on its own).
// The helpers tree and rest come from the package's other tests.

import (
	"errors"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// q75Row returns an unlocked row of rule at unit.
func q75Row(unit string, rule rules.Rule, s rules.Setting) rules.Row {
	return rules.Row{UnitID: unit, Rule: rule, Setting: s}
}

func TestAC43QAResolution(t *testing.T) {
	t.Run("AC-43/a lock at the shift's own unit is reported as locked there", func(t *testing.T) {
		got, err := rules.Resolve(tree, rules.Nursing, []rules.Row{rest("hospital", 10, false), rest("5a", 9, true)}, "5a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Setting.Limit != 9*60 || r.From != "5a" || !r.Locked {
			t.Errorf("rest = %+v, want 9h from 5a, locked", r)
		}
	})
	t.Run("AC-43/an unlocked root row under a locked middle row is overridden by the lock", func(t *testing.T) {
		got, err := rules.Resolve(tree, rules.Nursing,
			[]rules.Row{rest("5a", 9, false), rest("surgery", 12, true), rest("hospital", 10, false)}, "5a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Setting.Limit != 12*60 || r.From != "surgery" || !r.Locked {
			t.Errorf("rest = %+v, want 12h from surgery, locked", r)
		}
	})
	t.Run("AC-43/a lock reaches a sibling below the same ancestor", func(t *testing.T) {
		got, err := rules.Resolve(tree, rules.Nursing, []rules.Row{rest("surgery", 12, true), rest("5b", 8, false)}, "5b")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Setting.Limit != 12*60 || r.From != "surgery" {
			t.Errorf("rest = %+v, want surgery's locked 12h", r)
		}
	})
	t.Run("AC-43/the order of the rows does not matter", func(t *testing.T) {
		rows := []rules.Row{rest("5a", 9, false), rest("hospital", 10, false), rest("surgery", 12, false)}
		for i := 0; i < len(rows); i++ {
			rows = append(rows[1:], rows[0])
			got, err := rules.Resolve(tree, rules.Nursing, rows, "5a")
			if err != nil {
				t.Fatal(err)
			}
			if r := got[rules.Rest]; r.Setting.Limit != 9*60 || r.From != "5a" {
				t.Errorf("rows %v: rest = %+v, want 5a's 9h", rows, r)
			}
		}
	})
	t.Run("AC-43/the root unit resolves its own row and the defaults", func(t *testing.T) {
		got, err := rules.Resolve(tree, rules.Medicine, []rules.Row{rest("hospital", 10, false)}, "hospital")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Setting.Limit != 10*60 || r.From != "hospital" {
			t.Errorf("rest = %+v, want the hospital's 10h", r)
		}
		if d := got[rules.Duty]; d.Setting.Limit != 24*60 || d.From != "" {
			t.Errorf("duty = %+v, want Medicine's default 24h", d)
		}
	})
	t.Run("AC-43/every rule resolves on its own", func(t *testing.T) {
		rows := []rules.Row{
			{UnitID: "hospital", Rule: rules.Days, Setting: rules.Setting{Severity: rules.Block, Limit: 6}, Locked: true},
			q75Row("5a", rules.Days, rules.Setting{Severity: rules.Block, Limit: 5}),
			q75Row("surgery", rules.OnTop, rules.Setting{On: false}),
			q75Row("5a", rules.TradeQuota, rules.Setting{Severity: rules.Warn, Limit: 2}),
		}
		got, err := rules.Resolve(tree, rules.Nursing, rows, "5a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Days]; r.Setting.Limit != 6 || r.From != "hospital" || !r.Locked {
			t.Errorf("days = %+v, want the hospital's locked 6", r)
		}
		if r := got[rules.OnTop]; r.Setting.On || r.From != "surgery" {
			t.Errorf("on_top = %+v, want surgery's off", r)
		}
		if r := got[rules.TradeQuota]; r.Setting.Limit != 2 || r.Setting.Severity != rules.Warn || r.From != "5a" {
			t.Errorf("trade_quota = %+v, want 5a's 2 at Warn", r)
		}
		if r := got[rules.Rest]; r.From != "" || r.Setting.Limit != 11*60 {
			t.Errorf("rest = %+v, want the default", r)
		}
	})
	t.Run("AC-43/each resolve gets its own copy of the defaults", func(t *testing.T) {
		a, err := rules.Resolve(tree, rules.Nursing, nil, "5a")
		if err != nil {
			t.Fatal(err)
		}
		r := a[rules.TypeQuota]
		r.Setting.Quotas[0].Max = 99
		b, err := rules.Resolve(tree, rules.Nursing, nil, "5a")
		if err != nil {
			t.Fatal(err)
		}
		if got := b[rules.TypeQuota].Setting.Quotas[0].Max; got != 2 {
			t.Errorf("type quota after another caller's change = %d, want 2", got)
		}
	})
}

func TestAC43QAForParty(t *testing.T) {
	t.Run("AC-43/the same unit for shift and home is its resolved value", func(t *testing.T) {
		rows := []rules.Row{rest("surgery", 9, false), q75Row("5a", rules.Week, rules.Setting{Severity: rules.Warn, Limit: 70 * 60})}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "5a", "5a")
		if err != nil {
			t.Fatal(err)
		}
		res, err := rules.Resolve(tree, rules.Nursing, rows, "5a")
		if err != nil {
			t.Fatal(err)
		}
		for _, rule := range rules.Settable {
			if !got[rule].Equal(res[rule].Setting) {
				t.Errorf("%s = %+v, want %+v", rule, got[rule], res[rule].Setting)
			}
		}
	})
	t.Run("AC-43/the home unit's stricter value applies, whichever side it is on", func(t *testing.T) {
		rows := []rules.Row{rest("5a", 9, false), rest("3a", 12, false)}
		for _, c := range [][2]string{{"5a", "3a"}, {"3a", "5a"}} {
			got, err := rules.ForParty(tree, rules.Nursing, rows, c[0], c[1])
			if err != nil {
				t.Fatal(err)
			}
			if r := got[rules.Rest]; r.Limit != 12*60 || r.Severity != rules.Block {
				t.Errorf("shift %s, home %s: rest = %+v, want 12h Block", c[0], c[1], r)
			}
		}
	})
	t.Run("AC-43/a home unit's locked laxer value does not loosen the shift unit's", func(t *testing.T) {
		rows := []rules.Row{rest("surgery", 8, true), rest("3a", 12, false)}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "3a", "5a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Limit != 12*60 {
			t.Errorf("rest = %+v, want 3A's 12h", r)
		}
	})
	t.Run("AC-43/the home unit's stricter severity applies with the shift unit's stricter limit", func(t *testing.T) {
		rows := []rules.Row{
			q75Row("5a", rules.Duty, rules.Setting{Severity: rules.Warn, Limit: 10 * 60}),
			q75Row("3a", rules.Duty, rules.Setting{Severity: rules.Block, Limit: 16 * 60}),
		}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "5a", "3a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Duty]; r.Limit != 10*60 || r.Severity != rules.Block {
			t.Errorf("duty = %+v, want 10h Block", r)
		}
	})
	t.Run("AC-43/the home unit's check that is Off does not switch off the shift unit's", func(t *testing.T) {
		rows := []rules.Row{q75Row("3a", rules.Days, rules.Setting{Severity: rules.Off})}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "5a", "3a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Days]; r.Severity != rules.Block || r.Limit != 7 {
			t.Errorf("days = %+v, want the shift unit's 7 at Block", r)
		}
	})
	t.Run("AC-43/toggles come from the shift's unit, not the home unit", func(t *testing.T) {
		rows := []rules.Row{
			q75Row("3a", rules.Reason, rules.Setting{On: true}),
			q75Row("3a", rules.OnTop, rules.Setting{On: false}),
		}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "5a", "3a")
		if err != nil {
			t.Fatal(err)
		}
		if got[rules.Reason].On || !got[rules.OnTop].On {
			t.Errorf("reason = %+v, on_top = %+v, want 5A's defaults off and on", got[rules.Reason], got[rules.OnTop])
		}
		got, err = rules.ForParty(tree, rules.Nursing, rows, "3a", "5a")
		if err != nil {
			t.Fatal(err)
		}
		if !got[rules.Reason].On || got[rules.OnTop].On {
			t.Errorf("reason = %+v, on_top = %+v, want 3A's on and off", got[rules.Reason], got[rules.OnTop])
		}
	})
	t.Run("AC-43/type quota lines of both units apply", func(t *testing.T) {
		rows := []rules.Row{q75Row("3a", rules.TypeQuota, rules.Setting{Severity: rules.Override,
			Quotas: []rules.Quota{{Codes: []string{"ด"}, Max: 8}, {Codes: []string{"บ", "ช"}, Max: 3}}})}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "5a", "3a")
		if err != nil {
			t.Fatal(err)
		}
		want := rules.Setting{Severity: rules.Override, Quotas: []rules.Quota{{Codes: []string{"ช", "บ"}, Max: 2}, {Codes: []string{"ด"}, Max: 8}}}
		if r := got[rules.TypeQuota]; !r.Equal(want) {
			t.Errorf("type quota = %+v, want %+v", r, want)
		}
	})
	t.Run("AC-58/an unknown shift unit or home unit is unknown", func(t *testing.T) {
		for _, c := range [][2]string{{"elsewhere", "5a"}, {"5a", "elsewhere"}} {
			if _, err := rules.ForParty(tree, rules.Nursing, nil, c[0], c[1]); !errors.Is(err, org.ErrUnknownUnit) {
				t.Errorf("ForParty(%q, %q) err = %v, want org.ErrUnknownUnit", c[0], c[1], err)
			}
		}
	})
}

func TestAC43QAStricter(t *testing.T) {
	sevs := []rules.Severity{rules.Block, rules.Override, rules.Warn}
	t.Run("AC-43/the stricter severity of every pair, in both orders", func(t *testing.T) {
		for i, x := range sevs {
			for j, y := range sevs {
				want := sevs[min(i, j)]
				got := rules.Stricter(rules.Settings{rules.Week: {Severity: x, Limit: 3600}},
					rules.Settings{rules.Week: {Severity: y, Limit: 3600}})[rules.Week]
				if got.Severity != want || got.Limit != 3600 {
					t.Errorf("Stricter(%s, %s) = %+v, want %s at 3600", x, y, got, want)
				}
			}
		}
	})
	t.Run("AC-43/Off against each severity takes the other whole, in both orders", func(t *testing.T) {
		for _, s := range sevs {
			other := rules.Setting{Severity: s, Limit: 600}
			off := rules.Setting{Severity: rules.Off, Limit: 900}
			for _, pair := range [][2]rules.Setting{{off, other}, {other, off}} {
				got := rules.Stricter(rules.Settings{rules.Rest: pair[0]}, rules.Settings{rules.Rest: pair[1]})[rules.Rest]
				if !got.Equal(other) {
					t.Errorf("Stricter(%+v, %+v) = %+v, want %+v", pair[0], pair[1], got, other)
				}
			}
		}
	})
	t.Run("AC-43/a type quota that is Off takes the other's lines whole", func(t *testing.T) {
		on := rules.Setting{Severity: rules.Warn, Quotas: []rules.Quota{{Codes: []string{"ด"}, Max: 5}}}
		off := rules.Setting{Severity: rules.Off, Quotas: []rules.Quota{{Codes: []string{"ด"}, Max: 1}}}
		got := rules.Stricter(rules.Settings{rules.TypeQuota: off}, rules.Settings{rules.TypeQuota: on})[rules.TypeQuota]
		if !got.Equal(on) {
			t.Errorf("type quota = %+v, want %+v", got, on)
		}
	})
	t.Run("AC-43/equal values give the same value", func(t *testing.T) {
		for _, rule := range rules.Checks {
			d := rules.Defaults(rules.Nursing)[rule]
			got := rules.Stricter(rules.Settings{rule: d}, rules.Settings{rule: rules.Defaults(rules.Nursing)[rule]})[rule]
			if !got.Equal(d) {
				t.Errorf("%s: Stricter(d, d) = %+v, want %+v", rule, got, d)
			}
		}
	})
	t.Run("AC-43/a quota line's codes match in any order and the lower maximum wins in both orders", func(t *testing.T) {
		a := rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{{Codes: []string{"บ", "ช"}, Max: 3}}}
		b := rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{{Codes: []string{"ช", "บ"}, Max: 1}}}
		for _, pair := range [][2]rules.Setting{{a, b}, {b, a}} {
			got := rules.Stricter(rules.Settings{rules.TypeQuota: pair[0]}, rules.Settings{rules.TypeQuota: pair[1]})[rules.TypeQuota]
			if len(got.Quotas) != 1 || got.Quotas[0].Max != 1 {
				t.Errorf("type quota = %+v, want one line at most 1", got)
			}
		}
	})
	t.Run("AC-43/Stricter does not change its inputs", func(t *testing.T) {
		a := rules.Settings{rules.TypeQuota: {Severity: rules.Warn, Quotas: []rules.Quota{{Codes: []string{"ช", "บ"}, Max: 3}}}}
		b := rules.Settings{rules.TypeQuota: {Severity: rules.Block, Quotas: []rules.Quota{{Codes: []string{"บ", "ช"}, Max: 1}}}}
		out := rules.Stricter(a, b)
		out[rules.TypeQuota].Quotas[0].Max = 42
		out[rules.TypeQuota].Quotas[0].Codes[0] = "x"
		if q := a[rules.TypeQuota].Quotas[0]; q.Max != 3 || !slices.Equal(q.Codes, []string{"ช", "บ"}) {
			t.Errorf("a changed: %+v", q)
		}
		if q := b[rules.TypeQuota].Quotas[0]; q.Max != 1 || !slices.Equal(q.Codes, []string{"บ", "ช"}) {
			t.Errorf("b changed: %+v", q)
		}
		if a[rules.TypeQuota].Severity != rules.Warn {
			t.Errorf("a's severity changed")
		}
	})
	t.Run("AC-43/a rule on one side only keeps its setting", func(t *testing.T) {
		got := rules.Stricter(rules.Settings{rules.Rest: {Severity: rules.Warn, Limit: 60}},
			rules.Settings{rules.Duty: {Severity: rules.Block, Limit: 120}})
		if len(got) != 2 || got[rules.Rest].Limit != 60 || got[rules.Duty].Limit != 120 {
			t.Errorf("Stricter = %+v, want both rules as given", got)
		}
	})
}
