package rules_test

// QA acceptance tests for VEIN-076 (AC-43, AC-44, AC-58): rules.Validate,
// rules.Set, rules.Clear, rules.Rows, rules.TrackProfile and
// rules.SetTrackProfile, judged against the story and the Plan 7
// open-question defaults (question 1: a per-track profile, Nursing first;
// question 8: the bounds of each value). newDBFixture and its helpers come
// from store_test.go.

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

func q76Quotas(n, codes, max int) []rules.Quota {
	all := []string{"ช", "บ", "ด", "N", "X"}
	qs := make([]rules.Quota, n)
	for i := range qs {
		qs[i] = rules.Quota{Codes: append([]string(nil), all[:codes]...), Max: max}
	}
	return qs
}

// Question 8: rest and duty 1 minute to 48 hours; the 7-day maximum up to
// 168 hours; days in a row 1 to 31; 0 to 100 trades; the type quota 1 to 10
// lines of 1 to 4 codes and 0 to 31 days. Each bound is accepted, one past
// it refused.
func TestAC43QAValidateBounds(t *testing.T) {
	check := func(s rules.Severity, limit int) rules.Setting { return rules.Setting{Severity: s, Limit: limit} }
	quota := func(qs []rules.Quota) rules.Setting { return rules.Setting{Severity: rules.Warn, Quotas: qs} }
	for _, c := range []struct {
		name string
		rule rules.Rule
		s    rules.Setting
		want error
	}{
		{"AC-43/rest of 1 minute is accepted", rules.Rest, check(rules.Block, 1), nil},
		{"AC-43/rest of 48 hours is accepted", rules.Rest, check(rules.Block, 48*60), nil},
		{"AC-43/rest of -1 is refused", rules.Rest, check(rules.Block, -1), rules.ErrInvalidLimit},
		{"AC-43/duty of 1 minute is accepted", rules.Duty, check(rules.Block, 1), nil},
		{"AC-43/duty of 48 hours is accepted", rules.Duty, check(rules.Block, 48*60), nil},
		{"AC-43/duty of 0 is refused", rules.Duty, check(rules.Block, 0), rules.ErrInvalidLimit},
		{"AC-43/duty over 48 hours is refused", rules.Duty, check(rules.Block, 48*60+1), rules.ErrInvalidLimit},
		{"AC-43/week of 168 hours is accepted", rules.Week, check(rules.Override, 168*60), nil},
		{"AC-43/week of 1 minute is accepted", rules.Week, check(rules.Override, 1), nil},
		{"AC-43/week of 0 is refused", rules.Week, check(rules.Override, 0), rules.ErrInvalidLimit},
		{"AC-43/days of 1 is accepted", rules.Days, check(rules.Block, 1), nil},
		{"AC-43/days of 31 is accepted", rules.Days, check(rules.Block, 31), nil},
		{"AC-43/days of 0 is refused", rules.Days, check(rules.Block, 0), rules.ErrInvalidLimit},
		{"AC-43/trade quota of 0 is accepted", rules.TradeQuota, check(rules.Override, 0), nil},
		{"AC-43/trade quota of 100 is accepted", rules.TradeQuota, check(rules.Override, 100), nil},
		{"AC-43/trade quota of 101 is refused", rules.TradeQuota, check(rules.Override, 101), rules.ErrInvalidLimit},
		{"AC-43/trade quota of -1 is refused", rules.TradeQuota, check(rules.Override, -1), rules.ErrInvalidLimit},
		{"AC-43/an empty severity is refused", rules.Rest, check("", 600), rules.ErrInvalidSeverity},
		{"AC-43/severity Off is accepted", rules.Rest, check(rules.Off, 600), nil},
		{"AC-43/10 quota lines of 4 codes, 31 days, are accepted", rules.TypeQuota, quota(q76Quotas(10, 4, 31)), nil},
		{"AC-43/a quota line of 0 days is accepted", rules.TypeQuota, quota(q76Quotas(1, 1, 0)), nil},
		{"AC-43/11 quota lines are refused", rules.TypeQuota, quota(q76Quotas(11, 1, 2)), rules.ErrInvalidQuota},
		{"AC-43/a quota line of 5 codes is refused", rules.TypeQuota, quota(q76Quotas(1, 5, 2)), rules.ErrInvalidQuota},
		{"AC-43/a quota line of -1 days is refused", rules.TypeQuota, quota(q76Quotas(1, 1, -1)), rules.ErrInvalidQuota},
		{"AC-43/a quota line of no codes is refused", rules.TypeQuota, quota(q76Quotas(1, 0, 2)), rules.ErrInvalidQuota},
		{"AC-43/an empty quota list is refused", rules.TypeQuota, quota([]rules.Quota{}), rules.ErrInvalidQuota},
		{"AC-43/a type quota needs a severity", rules.TypeQuota, rules.Setting{Quotas: q76Quotas(1, 1, 2)}, rules.ErrInvalidSeverity},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := rules.Validate(c.rule, c.s)
			if c.want == nil {
				if err != nil {
					t.Fatalf("Validate = %v, want it accepted", err)
				}
				if c.rule != rules.TypeQuota && (got.Limit != c.s.Limit || got.Severity != c.s.Severity) {
					t.Errorf("Validate = %+v, want %+v kept", got, c.s)
				}
				return
			}
			if !errors.Is(err, c.want) {
				t.Errorf("Validate = %+v, %v; want %v", got, err, c.want)
			}
		})
	}
	t.Run("AC-43/a check keeps no toggle value and no quotas", func(t *testing.T) {
		got, err := rules.Validate(rules.Rest, rules.Setting{Severity: rules.Warn, Limit: 600, On: true, Quotas: q76Quotas(1, 1, 2)})
		if err != nil || !got.Equal(rules.Setting{Severity: rules.Warn, Limit: 600}) {
			t.Errorf("Validate = %+v, %v; want only the severity and limit", got, err)
		}
	})
}

// AC-43: Set and Resolve over the stored rows, beyond the developer's cases:
// a lock two levels up, a lock of another track or another rule, a lock at
// a sibling, a unit the tree does not hold, and a refusal leaving tx usable.
func TestAC43QAStoredLocks(t *testing.T) {
	pool := testdb.New(t)
	f := newDBFixture(t, pool)
	root := f.org.RootUnitID
	var medicine track.Track
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		medicine, err = track.Create(context.Background(), tx, "Medicine", []string{"Resident"})
		return err
	})
	rest := func(unit string, limit int, locked bool) rules.Row {
		return rules.Row{UnitID: unit, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: limit}, Locked: locked}
	}
	if err := f.set(t, rest(root, 10*60, true)); err != nil {
		t.Fatalf("lock at the root = %v", err)
	}
	t.Run("AC-43/a lock at the root binds a ward two levels down", func(t *testing.T) {
		if err := f.set(t, rest(f.ward.ID, 9*60, false)); !errors.Is(err, rules.ErrLockedAbove) {
			t.Errorf("Set at the ward = %v, want ErrLockedAbove", err)
		}
		if err := f.set(t, rest(f.surgery.ID, 9*60, false)); !errors.Is(err, rules.ErrLockedAbove) {
			t.Errorf("Set at the department = %v, want ErrLockedAbove", err)
		}
		if r := f.resolve(t, f.ward.ID)[rules.Rest]; r.From != root || !r.Locked || r.Setting.Limit != 10*60 {
			t.Errorf("rest at the ward = %+v, want the root's locked 10h", r)
		}
	})
	t.Run("AC-43/a lock binds only its own track and rule", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
			if _, err := rules.Set(ctx, tx, tree, medicine.ID, rest(f.ward.ID, 8*60, false)); err != nil {
				t.Errorf("Set on the other track = %v, want it stored", err)
			}
			return nil
		})
		duty := rules.Row{UnitID: f.ward.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 600}}
		if err := f.set(t, duty); err != nil {
			t.Errorf("Set of duty under a rest lock = %v, want it stored", err)
		}
	})
	t.Run("AC-43/a lock at a sibling does not bind", func(t *testing.T) {
		days := func(unit string, locked bool) rules.Row {
			return rules.Row{UnitID: unit, Rule: rules.Days, Setting: rules.Setting{Severity: rules.Block, Limit: 6}, Locked: locked}
		}
		if err := f.set(t, days(f.ward5b.ID, true)); err != nil {
			t.Fatalf("lock at Ward 5B = %v", err)
		}
		if err := f.set(t, days(f.ward.ID, false)); err != nil {
			t.Errorf("Set at Ward 5A beside a lock at Ward 5B = %v, want it stored", err)
		}
	})
	t.Run("AC-43/a unit the tree does not hold is not found and leaves tx usable", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
			for _, unit := range []string{testdb.NewID(t, pool), "not-a-uuid", ""} {
				if _, err := rules.Set(ctx, tx, tree, f.nursing.ID, rest(unit, 600, false)); !errors.Is(err, db.ErrNotFound) {
					t.Errorf("Set at unit %q = %v, want db.ErrNotFound", unit, err)
				}
			}
			if _, err := rules.Set(ctx, tx, tree, testdb.NewID(t, pool), rest(f.ward.ID, 600, false)); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Set on an unknown track = %v, want db.ErrNotFound", err)
			}
			if _, err := rules.Rows(ctx, tx, f.nursing.ID); err != nil {
				t.Errorf("Rows after the refusals = %v, want tx usable", err)
			}
			return nil
		})
	})
	t.Run("AC-43/the lock itself is stored and read back", func(t *testing.T) {
		var rows []rules.Row
		f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
			var err error
			rows, err = rules.Rows(ctx, tx, f.nursing.ID)
			return err
		})
		var found bool
		for _, r := range rows {
			if r.UnitID == root && r.Rule == rules.Rest {
				found = r.Locked && r.Setting.Equal(rules.Setting{Severity: rules.Block, Limit: 10 * 60})
			}
		}
		if !found {
			t.Errorf("rows = %+v, want the root's locked 10h rest", rows)
		}
	})
}

// AC-43: rows the table's shape allows but Validate refuses (cases C16 and
// C17 of testdata/migration0018_cases.sql) are refused when resolved, not
// read as a rule that checks nothing.
func TestAC43QAStoredRowsTheShapeAllows(t *testing.T) {
	for _, c := range []struct{ name, quotas string }{
		{"AC-43/a stored type quota of no entries is refused", `[]`},
		{"AC-43/a stored type quota entry of no codes is refused", `[{"codes": [], "max": 1}]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newDBFixture(t, testdb.New(t))
			err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
				ctx := context.Background()
				if _, err := tx.Exec(ctx, `INSERT INTO rule_settings (track_id, unit_id, rule, severity, quotas)
					VALUES ($1, $2, 'type_quota', 'override', $3::jsonb)`, f.nursing.ID, f.ward.ID, c.quotas); err != nil {
					return err
				}
				tree, err := org.LoadTree(ctx, tx)
				if err != nil {
					return err
				}
				rows, err := rules.Rows(ctx, tx, f.nursing.ID)
				if err != nil {
					return err
				}
				got, err := rules.Resolve(tree, rules.Nursing, rows, f.ward.ID)
				if !errors.Is(err, rules.ErrInvalidSetting) {
					t.Errorf("Resolve = type quota %+v, %v; want ErrInvalidSetting", got[rules.TypeQuota], err)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// AC-44: a new track starts from Nursing's defaults; switched to Medicine's,
// every rule has Medicine's default; and a new track of the same
// organisation still starts from Nursing's.
func TestAC44QAEveryDefaultOfEachProfile(t *testing.T) {
	pool := testdb.New(t)
	f := newDBFixture(t, pool)
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		p, err := rules.TrackProfile(ctx, tx, f.nursing.ID)
		if err != nil || p != rules.Nursing {
			t.Errorf("TrackProfile of a new track = %q, %v; want nursing", p, err)
		}
		_, err = rules.SetTrackProfile(ctx, tx, f.nursing.ID, rules.Medicine)
		return err
	})
	got := f.resolve(t, f.ward5b.ID)
	for _, r := range rules.Settable {
		if got[r].From != "" || !got[r].Setting.Equal(rules.Defaults(rules.Medicine)[r]) {
			t.Errorf("AC-44: %s = %+v, want Medicine's default", r, got[r])
		}
	}
	if got[rules.Rest].Setting.Limit != 8*60 || got[rules.Duty].Setting.Limit != 24*60 || got[rules.Week].Setting.Limit != 80*60 {
		t.Errorf("AC-44: Medicine's rest, duty, week = %+v, %+v, %+v; want 8h, 24h, 80h", got[rules.Rest], got[rules.Duty], got[rules.Week])
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		before, err := rules.SetTrackProfile(ctx, tx, f.nursing.ID, rules.Nursing)
		if err != nil || before != rules.Medicine {
			t.Errorf("SetTrackProfile back = %q, %v; want it to replace medicine", before, err)
		}
		for _, p := range []rules.Profile{"", "Nursing", "surgery"} {
			if _, err := rules.SetTrackProfile(ctx, tx, f.nursing.ID, p); !errors.Is(err, rules.ErrInvalidProfile) {
				t.Errorf("SetTrackProfile(%q) = %v, want ErrInvalidProfile", p, err)
			}
		}
		other, err := track.Create(ctx, tx, "Pharmacy", []string{"Pharmacist"})
		if err != nil {
			return err
		}
		if p, err := rules.TrackProfile(ctx, tx, other.ID); err != nil || p != rules.Nursing {
			t.Errorf("TrackProfile of another new track = %q, %v; want nursing", p, err)
		}
		return nil
	})
}

// AC-58: from organisation A, B's track profile cannot be changed, B's rows
// cannot be cleared, and B's settings are unchanged by every attempt.
func TestAC58QAAnotherOrganisationsRuleSettingsCannotBeChanged(t *testing.T) {
	pool := testdb.New(t)
	f, other := newDBFixture(t, pool), newDBFixture(t, pool)
	theirs := rules.Row{UnitID: other.ward.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 600}, Locked: true}
	if err := other.set(t, theirs); err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		if _, err := rules.SetTrackProfile(ctx, tx, other.nursing.ID, rules.Medicine); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("SetTrackProfile of their track = %v, want db.ErrNotFound", err)
		}
		if before, err := rules.Clear(ctx, tx, other.nursing.ID, other.ward.ID, rules.Rest); before != nil || err != nil {
			t.Errorf("Clear of their row = %+v, %v; want nothing found", before, err)
		}
		// Their lock does not bind our own ward, and their unit is not ours.
		mine := rules.Row{UnitID: f.ward.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 500}}
		if _, err := rules.Set(ctx, tx, tree, f.nursing.ID, mine); err != nil {
			t.Errorf("Set at our ward = %v, want it stored", err)
		}
		if _, err := rules.Clear(ctx, tx, f.nursing.ID, other.ward.ID, rules.Rest); err != nil {
			t.Errorf("Clear at their unit on our track = %v", err)
		}
		return nil
	})
	other.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		p, err := rules.TrackProfile(ctx, tx, other.nursing.ID)
		if err != nil || p != rules.Nursing {
			t.Errorf("their profile = %q, %v; want nursing, unchanged", p, err)
		}
		rows, err := rules.Rows(ctx, tx, other.nursing.ID)
		if err != nil || len(rows) != 1 || rows[0].UnitID != theirs.UnitID || !rows[0].Locked || !rows[0].Setting.Equal(theirs.Setting) {
			t.Errorf("their rows = %+v, %v; want their one locked row, unchanged", rows, err)
		}
		if mine, err := rules.Rows(ctx, tx, f.nursing.ID); err != nil || len(mine) != 0 {
			t.Errorf("our rows seen from their organisation = %+v, %v; want none", mine, err)
		}
		return nil
	})
}
