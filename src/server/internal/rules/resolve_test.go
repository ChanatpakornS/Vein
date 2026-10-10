package rules_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// rest returns a row setting a minimum rest of hours at unit, at Block.
func rest(unit string, hours int, locked bool) rules.Row {
	return rules.Row{UnitID: unit, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: hours * 60}, Locked: locked}
}

// AC-43: the nearest unit at or above the shift's unit that sets a rule
// wins, unless an ancestor locked it.
func TestAC43TheNearestSettingWinsUnlessAnAncestorLockedIt(t *testing.T) {
	for _, c := range []struct {
		name   string
		rows   []rules.Row
		unit   string
		hours  int
		from   string
		locked bool
	}{
		{"AC-43/without a row the profile's default applies", nil, "5a", 11, "", false},
		{"AC-43/a row at the root reaches every unit", []rules.Row{rest("hospital", 10, false)}, "5a", 10, "hospital", false},
		{"AC-43/the nearest unit above wins", []rules.Row{rest("hospital", 10, false), rest("surgery", 12, false)},
			"5a", 12, "surgery", false},
		{"AC-43/the unit's own row counts", []rules.Row{rest("surgery", 12, false), rest("5a", 9, false)}, "5a", 9, "5a", false},
		{"AC-43/a row of a sibling branch does not count", []rules.Row{rest("hospital", 10, false), rest("surgery", 12, false)},
			"3a", 10, "hospital", false},
		{"AC-43/a row below the unit does not count", []rules.Row{rest("5a", 9, false)}, "surgery", 11, "", false},
		{"AC-43/a lock above keeps a nearer row out", []rules.Row{rest("hospital", 10, true), rest("surgery", 12, false)},
			"5a", 10, "hospital", true},
		{"AC-43/the highest lock wins", []rules.Row{rest("hospital", 10, true), rest("surgery", 12, true)},
			"5a", 10, "hospital", true},
		{"AC-43/a lock binds the unit that set it", []rules.Row{rest("surgery", 12, true), rest("5a", 9, false)},
			"5a", 12, "surgery", true},
		{"AC-43/a lock does not reach another branch", []rules.Row{rest("surgery", 12, true), rest("3a", 9, false)},
			"3a", 9, "3a", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := rules.Resolve(tree, rules.Nursing, c.rows, c.unit)
			if err != nil {
				t.Fatal(err)
			}
			r := got[rules.Rest]
			if r.Setting.Limit != c.hours*60 || r.From != c.from || r.Locked != c.locked {
				t.Errorf("rest = %+v, want %dh from %q, locked %v", r, c.hours, c.from, c.locked)
			}
			if len(got) != len(rules.Settable) {
				t.Errorf("Resolve gave %d rules, want %d", len(got), len(rules.Settable))
			}
			if d := got[rules.Duty]; d.From != "" || d.Setting.Limit != 12*60 {
				t.Errorf("duty = %+v, want the default, untouched by rest's rows", d)
			}
		})
	}
	t.Run("AC-43/each track starts from its own profile", func(t *testing.T) {
		got, err := rules.Resolve(tree, rules.Medicine, nil, "5a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Setting.Limit != 8*60 {
			t.Errorf("Medicine's rest = %+v, want 8h", r)
		}
	})
	t.Run("AC-43/a row of a rule that is not settable does not count", func(t *testing.T) {
		rows := []rules.Row{{UnitID: "5a", Rule: rules.Cutoff, Setting: rules.Setting{Severity: rules.Warn, Limit: 60}}}
		got, err := rules.Resolve(tree, rules.Nursing, rows, "5a")
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := got[rules.Cutoff]; ok || len(got) != len(rules.Settable) {
			t.Errorf("Resolve = %+v, want only the settable rules", got)
		}
	})
	t.Run("AC-58/a unit the tree does not hold is unknown", func(t *testing.T) {
		if _, err := rules.Resolve(tree, rules.Nursing, nil, "elsewhere"); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("err = %v, want org.ErrUnknownUnit", err)
		}
	})
}

// AC-43: where the shift's unit and the taker's home unit resolve to
// different values, the stricter applies.
func TestAC43TheStricterValueApplies(t *testing.T) {
	set := func(sev rules.Severity, limit int) rules.Setting { return rules.Setting{Severity: sev, Limit: limit} }
	for _, c := range []struct {
		name string
		rule rules.Rule
		a, b rules.Setting
		want rules.Setting
		// either says the order of a and b does not matter.
		either bool
	}{
		{"AC-43/the longer minimum rest", rules.Rest, set(rules.Block, 480), set(rules.Block, 660), set(rules.Block, 660), true},
		{"AC-43/the shorter maximum duty", rules.Duty, set(rules.Block, 1440), set(rules.Block, 720), set(rules.Block, 720), true},
		{"AC-43/the lower maximum in any 7 days", rules.Week, set(rules.Override, 4800), set(rules.Override, 3600),
			set(rules.Override, 3600), true},
		{"AC-43/the fewer consecutive days", rules.Days, set(rules.Block, 6), set(rules.Block, 7), set(rules.Block, 6), true},
		{"AC-43/the lower trade quota", rules.TradeQuota, set(rules.Override, 4), set(rules.Override, 6),
			set(rules.Override, 4), true},
		{"AC-43/the stricter severity, with the stricter limit", rules.Rest, set(rules.Warn, 660), set(rules.Block, 480),
			set(rules.Block, 660), true},
		{"AC-43/a rule that is Off takes the other whole", rules.Week, set(rules.Off, 0), set(rules.Warn, 4800),
			set(rules.Warn, 4800), true},
		{"AC-43/Off on both sides stays Off", rules.Days, set(rules.Off, 7), set(rules.Off, 6), set(rules.Off, 7), false},
		{"AC-43/every quota entry of either, the lower maximum for the same codes", rules.TypeQuota,
			rules.Setting{Severity: rules.Override, Quotas: []rules.Quota{{Codes: []string{"ช", "บ"}, Max: 2}, {Codes: []string{"ด"}, Max: 8}}},
			rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{{Codes: []string{"บ", "ช"}, Max: 1}, {Codes: []string{"ช"}, Max: 20}}},
			rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{
				{Codes: []string{"ช", "บ"}, Max: 1}, {Codes: []string{"ด"}, Max: 8}, {Codes: []string{"ช"}, Max: 20}}}, false},
		{"AC-43/a toggle is the shift unit's", rules.Reason, rules.Setting{On: false}, rules.Setting{On: true},
			rules.Setting{On: false}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := rules.Stricter(rules.Settings{c.rule: c.a}, rules.Settings{c.rule: c.b})[c.rule]; !got.Equal(c.want) {
				t.Errorf("Stricter(a, b) = %+v, want %+v", got, c.want)
			}
			if !c.either {
				return
			}
			if got := rules.Stricter(rules.Settings{c.rule: c.b}, rules.Settings{c.rule: c.a})[c.rule]; !got.Equal(c.want) {
				t.Errorf("Stricter(b, a) = %+v, want %+v", got, c.want)
			}
		})
	}
	t.Run("AC-43/a taker at home elsewhere gets the stricter of both units", func(t *testing.T) {
		rows := []rules.Row{rest("5a", 9, false), rest("3a", 12, false),
			{UnitID: "5a", Rule: rules.Week, Setting: rules.Setting{Severity: rules.Warn, Limit: 50 * 60}}}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "5a", "3a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Limit != 12*60 {
			t.Errorf("rest = %+v, want 3A's 12h", r)
		}
		if w := got[rules.Week]; w.Limit != 50*60 || w.Severity != rules.Override {
			t.Errorf("week = %+v, want 5A's 50h at the default's Override", w)
		}
		if len(got) != len(rules.Settable) {
			t.Errorf("ForParty gave %d rules, want %d", len(got), len(rules.Settable))
		}
	})
}

// AC-43: a stored row that counts, a settable rule on the path, is checked
// when it is resolved, so a bad value is an error that names its unit and
// rule rather than a value that outranks Block.
func TestAC43ResolveRejectsAnInvalidRow(t *testing.T) {
	q := func(max int) rules.Setting {
		return rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{{Codes: []string{"ช"}, Max: max}}}
	}
	for _, c := range []struct {
		name string
		row  rules.Row
	}{
		{"AC-43/an unknown severity", rules.Row{UnitID: "surgery", Rule: rules.Rest, Setting: rules.Setting{Severity: "strict", Limit: 60}}},
		{"AC-43/an empty severity on a check", rules.Row{UnitID: "surgery", Rule: rules.Duty, Setting: rules.Setting{Limit: 60}}},
		{"AC-43/a negative limit", rules.Row{UnitID: "surgery", Rule: rules.Week, Setting: rules.Setting{Severity: rules.Warn, Limit: -1}}},
		{"AC-43/a negative limit on a check that is Off", rules.Row{UnitID: "surgery", Rule: rules.Days, Setting: rules.Setting{Severity: rules.Off, Limit: -1}}},
		{"AC-43/a limit too large to measure", rules.Row{UnitID: "surgery", Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: math.MaxInt}}},
		{"AC-43/a negative quota maximum", rules.Row{UnitID: "surgery", Rule: rules.TypeQuota, Setting: q(-1)}},
		{"AC-43/a severity on a toggle", rules.Row{UnitID: "surgery", Rule: rules.Reason, Setting: rules.Setting{Severity: rules.Block, On: true}}},
		{"AC-43/a quota entry with no codes", rules.Row{UnitID: "surgery", Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Block,
			Quotas: []rules.Quota{{Codes: []string{}, Max: 2}}}}},
		{"AC-43/a quota entry with nil codes", rules.Row{UnitID: "surgery", Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Block,
			Quotas: []rules.Quota{{Codes: []string{"ช"}, Max: 2}, {Max: 2}}}}},
		{"AC-43/a limit on the type quota", rules.Row{UnitID: "surgery", Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Block,
			Limit: 5, Quotas: []rules.Quota{{Codes: []string{"ช"}, Max: 2}}}}},
		{"AC-43/a type quota of no entries", rules.Row{UnitID: "surgery", Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Block}}},
		{"AC-43/a type quota of an empty list of entries", rules.Row{UnitID: "surgery", Rule: rules.TypeQuota,
			Setting: rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{}}}},
		{"AC-43/quotas on a check that is not the type quota", rules.Row{UnitID: "surgery", Rule: rules.Days, Setting: rules.Setting{Severity: rules.Block,
			Limit: 6, Quotas: []rules.Quota{{Codes: []string{"ช"}, Max: 2}}}}},
		{"AC-43/quotas on a toggle", rules.Row{UnitID: "surgery", Rule: rules.Reason, Setting: rules.Setting{On: true,
			Quotas: []rules.Quota{{Codes: []string{"ช"}, Max: 2}}}}},
		{"AC-43/a limit on a toggle", rules.Row{UnitID: "surgery", Rule: rules.OnTop, Setting: rules.Setting{Limit: 1, On: true}}},
		{"AC-43/a row below a lock still counts", rules.Row{UnitID: "surgery", Rule: rules.TradeQuota, Setting: rules.Setting{Severity: "x", Limit: 4}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows := []rules.Row{c.row,
				{UnitID: "hospital", Rule: rules.TradeQuota, Setting: rules.Setting{Severity: rules.Block, Limit: 2}, Locked: true}}
			_, err := rules.Resolve(tree, rules.Nursing, rows, "5a")
			if !errors.Is(err, rules.ErrInvalidSetting) {
				t.Fatalf("err = %v, want ErrInvalidSetting", err)
			}
			if msg := err.Error(); !strings.Contains(msg, `"surgery"`) || !strings.Contains(msg, string(c.row.Rule)) {
				t.Errorf("err = %q, want it to name unit surgery and rule %s", msg, c.row.Rule)
			}
			if _, err := rules.ForParty(tree, rules.Nursing, rows, "3a", "5a"); !errors.Is(err, rules.ErrInvalidSetting) {
				t.Errorf("ForParty err = %v, want ErrInvalidSetting", err)
			}
		})
	}
	t.Run("AC-43/an invalid row off the path does not count", func(t *testing.T) {
		rows := []rules.Row{{UnitID: "3a", Rule: rules.Rest, Setting: rules.Setting{Severity: "strict", Limit: -1}}}
		if _, err := rules.Resolve(tree, rules.Nursing, rows, "5a"); err != nil {
			t.Errorf("err = %v, want none for a row of another branch", err)
		}
	})
	t.Run("AC-43/an invalid row of a rule that is not settable does not count", func(t *testing.T) {
		rows := []rules.Row{{UnitID: "5a", Rule: rules.Cutoff, Setting: rules.Setting{Severity: "strict", Limit: -1}}}
		if _, err := rules.Resolve(tree, rules.Nursing, rows, "5a"); err != nil {
			t.Errorf("err = %v, want none for a rule that is not settable", err)
		}
	})
	t.Run("AC-43/valid rows of every kind resolve", func(t *testing.T) {
		rows := []rules.Row{
			{UnitID: "5a", Rule: rules.Days, Setting: rules.Setting{Severity: rules.Off}},
			{UnitID: "5a", Rule: rules.TypeQuota, Setting: q(0)},
			{UnitID: "5a", Rule: rules.OnTop, Setting: rules.Setting{On: false}},
			{UnitID: "5a", Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 0}},
		}
		if _, err := rules.Resolve(tree, rules.Nursing, rows, "5a"); err != nil {
			t.Errorf("err = %v, want none", err)
		}
	})
}

// AC-43: a track starts from a profile of AC-44; any other profile is an
// error rather than Nursing's defaults.
func TestAC43ResolveRejectsAnUnknownProfile(t *testing.T) {
	for _, p := range []rules.Profile{"", "surgery", "Nursing"} {
		t.Run("AC-43/profile "+string(p), func(t *testing.T) {
			if _, err := rules.Resolve(tree, p, nil, "5a"); !errors.Is(err, rules.ErrUnknownProfile) {
				t.Errorf("Resolve err = %v, want ErrUnknownProfile", err)
			}
			if _, err := rules.ForParty(tree, p, nil, "5a", "3a"); !errors.Is(err, rules.ErrUnknownProfile) {
				t.Errorf("ForParty err = %v, want ErrUnknownProfile", err)
			}
		})
	}
}

// AC-43: a resolved or stricter setting shares no slice with its inputs, so
// a caller that changes it changes nothing else.
func TestAC43ResolvedSettingsShareNothingWithTheirInputs(t *testing.T) {
	quota := func(sev rules.Severity) rules.Setting {
		return rules.Setting{Severity: sev, Quotas: []rules.Quota{{Codes: []string{"ช", "บ"}, Max: 3}}}
	}
	scribble := func(s rules.Setting) {
		s.Quotas[0].Max = 42
		s.Quotas[0].Codes[0] = "x"
	}
	unchanged := func(t *testing.T, name string, s rules.Setting) {
		t.Helper()
		if q := s.Quotas[0]; q.Max != 3 || !slices.Equal(q.Codes, []string{"ช", "บ"}) {
			t.Errorf("%s changed: %+v", name, q)
		}
	}
	for _, c := range []struct {
		name string
		a, b rules.Settings
	}{
		{"AC-43/the other side is Off", rules.Settings{rules.TypeQuota: quota(rules.Warn)},
			rules.Settings{rules.TypeQuota: quota(rules.Off)}},
		{"AC-43/this side is Off", rules.Settings{rules.TypeQuota: quota(rules.Off)},
			rules.Settings{rules.TypeQuota: quota(rules.Warn)}},
		{"AC-43/the rule is on the first side only", rules.Settings{rules.TypeQuota: quota(rules.Warn)}, rules.Settings{}},
		{"AC-43/the rule is on the second side only", rules.Settings{}, rules.Settings{rules.TypeQuota: quota(rules.Warn)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			scribble(rules.Stricter(c.a, c.b)[rules.TypeQuota])
			for name, in := range map[string]rules.Settings{"a": c.a, "b": c.b} {
				if s, ok := in[rules.TypeQuota]; ok {
					unchanged(t, name, s)
				}
			}
		})
	}
	t.Run("AC-43/a resolved row", func(t *testing.T) {
		rows := []rules.Row{{UnitID: "surgery", Rule: rules.TypeQuota, Setting: quota(rules.Block)}}
		got, err := rules.Resolve(tree, rules.Nursing, rows, "5a")
		if err != nil {
			t.Fatal(err)
		}
		scribble(got[rules.TypeQuota].Setting)
		unchanged(t, "the row", rows[0].Setting)
	})
	t.Run("AC-43/a party's settings from one unit", func(t *testing.T) {
		rows := []rules.Row{{UnitID: "surgery", Rule: rules.TypeQuota, Setting: quota(rules.Off)}}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "5a", "5a")
		if err != nil {
			t.Fatal(err)
		}
		scribble(got[rules.TypeQuota])
		unchanged(t, "the row", rows[0].Setting)
	})
}
