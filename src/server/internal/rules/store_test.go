package rules_test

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

// dbFixture is Hospital → Surgery → Ward 5A, Ward 5B on PostgreSQL, with a
// Nursing track.
type dbFixture struct {
	pool                  *db.AppPool
	org                   org.Org
	surgery, ward, ward5b org.Unit
	nursing               track.Track
}

func newDBFixture(t *testing.T, pool *db.AppPool) dbFixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := dbFixture{pool: pool, org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if f.surgery, err = org.AddUnit(ctx, tx, o.RootUnitID, "Surgery"); err != nil {
			return err
		}
		if f.ward, err = org.AddUnit(ctx, tx, f.surgery.ID, "Ward 5A"); err != nil {
			return err
		}
		if f.ward5b, err = org.AddUnit(ctx, tx, f.surgery.ID, "Ward 5B"); err != nil {
			return err
		}
		f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"})
		return err
	})
	return f
}

// in runs fn in a committed transaction of the fixture's organisation, with
// its tree.
func (f dbFixture) in(t *testing.T, fn func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		return fn(ctx, tx, tree)
	})
}

// set stores r for the Nursing track and returns the refusal, if any.
func (f dbFixture) set(t *testing.T, r rules.Row) error {
	t.Helper()
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		_, refused = rules.Set(ctx, tx, tree, f.nursing.ID, r)
		return nil
	})
	return refused
}

// resolve returns the Nursing track's settings at unit.
func (f dbFixture) resolve(t *testing.T, unit string) map[rules.Rule]rules.Resolved {
	t.Helper()
	var got map[rules.Rule]rules.Resolved
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		p, err := rules.TrackProfile(ctx, tx, f.nursing.ID)
		if err != nil {
			return err
		}
		rows, err := rules.Rows(ctx, tx, f.nursing.ID)
		if err != nil {
			return err
		}
		got, err = rules.Resolve(tree, p, rows, unit)
		return err
	})
	return got
}

// AC-44: a new organisation's tracks start from Nursing's defaults, with
// nothing stored; an Org Admin can start a track from Medicine's instead.
func TestAC44ATrackStartsFromItsDefaults(t *testing.T) {
	f := newDBFixture(t, testdb.New(t))
	got := f.resolve(t, f.ward.ID)
	for _, r := range rules.Settable {
		if got[r].From != "" || !got[r].Setting.Equal(rules.Defaults(rules.Nursing)[r]) {
			t.Errorf("%s = %+v, want Nursing's default", r, got[r])
		}
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		before, err := rules.SetTrackProfile(ctx, tx, f.nursing.ID, rules.Medicine)
		if err != nil || before != rules.Nursing {
			t.Errorf("SetTrackProfile = %q, %v; want it to replace nursing", before, err)
		}
		if _, err := rules.SetTrackProfile(ctx, tx, f.nursing.ID, "private"); !errors.Is(err, rules.ErrInvalidProfile) {
			t.Errorf("SetTrackProfile(private) = %v, want ErrInvalidProfile", err)
		}
		return nil
	})
	if r := f.resolve(t, f.ward.ID)[rules.Rest]; r.Setting.Limit != 8*60 {
		t.Errorf("rest = %+v, want Medicine's 8h", r)
	}
}

// AC-43: rule settings are stored per track and unit, inherited down the
// tree, and kept from units below a lock.
func TestAC43RuleSettingsAreStoredInheritedAndLocked(t *testing.T) {
	f := newDBFixture(t, testdb.New(t))
	root := f.org.RootUnitID
	quota := rules.Setting{Severity: rules.Warn, Quotas: []rules.Quota{{Codes: []string{" ด "}, Max: 6}}}
	for _, r := range []rules.Row{
		{UnitID: root, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 10 * 60}},
		{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 12 * 60}, Locked: true},
		{UnitID: f.ward.ID, Rule: rules.TypeQuota, Setting: quota},
		{UnitID: f.ward.ID, Rule: rules.Reason, Setting: rules.Setting{Severity: rules.Block, Limit: 9, On: true}},
	} {
		if err := f.set(t, r); err != nil {
			t.Fatalf("Set(%+v) = %v", r, err)
		}
	}
	t.Run("AC-43/a ward inherits its department's locked rule and keeps its own", func(t *testing.T) {
		got := f.resolve(t, f.ward.ID)
		if r := got[rules.Rest]; r.From != f.surgery.ID || !r.Locked || r.Setting.Limit != 12*60 || r.Setting.Severity != rules.Warn {
			t.Errorf("rest = %+v, want Surgery's locked 12h at Warn", r)
		}
		if q := got[rules.TypeQuota]; q.From != f.ward.ID || len(q.Setting.Quotas) != 1 || q.Setting.Quotas[0].Codes[0] != "ด" {
			t.Errorf("type quota = %+v, want the ward's ด ≤ 6, its code trimmed", q)
		}
		if r := got[rules.Reason]; !r.Setting.Equal(rules.Setting{On: true}) {
			t.Errorf("reason = %+v, want only On kept", r)
		}
		if r := f.resolve(t, root)[rules.Rest]; r.From != root || r.Setting.Limit != 10*60 {
			t.Errorf("the root's rest = %+v, want its own 10h", r)
		}
	})
	t.Run("AC-43/a unit below a lock cannot set the rule", func(t *testing.T) {
		err := f.set(t, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 600}})
		if !errors.Is(err, rules.ErrLockedAbove) {
			t.Errorf("Set under a lock = %v, want ErrLockedAbove", err)
		}
		if err := f.set(t, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 600}}); err != nil {
			t.Errorf("Set of another rule = %v, want it stored", err)
		}
	})
	t.Run("AC-43/the unit that locked a rule can change it, and above it the lock does not bind", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 11 * 60},
			Locked: true}); err != nil {
			t.Errorf("Set at the lock = %v", err)
		}
		if err := f.set(t, rules.Row{UnitID: root, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 9 * 60}}); err != nil {
			t.Errorf("Set above the lock = %v", err)
		}
	})
	t.Run("AC-43/clearing a rule inherits it again", func(t *testing.T) {
		var before *rules.Row
		f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
			var err error
			before, err = rules.Clear(ctx, tx, f.nursing.ID, f.ward.ID, rules.TypeQuota)
			return err
		})
		if before == nil || before.Setting.Quotas[0].Max != 6 {
			t.Errorf("Clear = %+v, want the ward's quota", before)
		}
		if q := f.resolve(t, f.ward.ID)[rules.TypeQuota]; q.From != "" || q.Setting.Quotas[0].Max != 2 {
			t.Errorf("type quota = %+v, want the default again", q)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
			again, err := rules.Clear(ctx, tx, f.nursing.ID, f.ward.ID, rules.TypeQuota)
			if again != nil || err != nil {
				t.Errorf("Clear again = %+v, %v; want nothing to clear", again, err)
			}
			return nil
		})
	})
	t.Run("AC-43/setting a rule again returns the setting it replaces", func(t *testing.T) {
		var before *rules.Row
		f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
			var err error
			before, err = rules.Set(ctx, tx, tree, f.nursing.ID, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Duty,
				Setting: rules.Setting{Severity: rules.Warn, Limit: 700}})
			return err
		})
		if before == nil || before.Setting.Limit != 600 || before.Setting.Severity != rules.Block {
			t.Errorf("before = %+v, want the 600-minute Block duty", before)
		}
	})
}

// AC-43: a setting outside its rule's bounds is refused before the
// database is reached, and the table refuses a setting of the wrong shape.
func TestAC43ASettingIsValidated(t *testing.T) {
	f := newDBFixture(t, testdb.New(t))
	for _, c := range []struct {
		name string
		row  rules.Row
		want error
	}{
		{"AC-43/an unknown rule", rules.Row{Rule: "streak", Setting: rules.Setting{Severity: rules.Warn, Limit: 3}}, rules.ErrUnknownRule},
		{"AC-43/the cutoff is a setting, not a rule", rules.Row{Rule: rules.Cutoff, Setting: rules.Setting{Severity: rules.Block, Limit: 60}},
			rules.ErrUnknownRule},
		{"AC-43/an unknown severity", rules.Row{Rule: rules.Rest, Setting: rules.Setting{Severity: "maybe", Limit: 600}}, rules.ErrInvalidSeverity},
		{"AC-43/a rest of no minutes", rules.Row{Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block}}, rules.ErrInvalidLimit},
		{"AC-43/a rest over 48 hours", rules.Row{Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 48*60 + 1}},
			rules.ErrInvalidLimit},
		{"AC-43/more than 168 hours in 168 hours", rules.Row{Rule: rules.Week, Setting: rules.Setting{Severity: rules.Block, Limit: 10081}},
			rules.ErrInvalidLimit},
		{"AC-43/more than 31 days in a row", rules.Row{Rule: rules.Days, Setting: rules.Setting{Severity: rules.Block, Limit: 32}},
			rules.ErrInvalidLimit},
		{"AC-43/a quota with no entry", rules.Row{Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Warn}}, rules.ErrInvalidQuota},
		{"AC-43/a quota entry with a code twice", rules.Row{Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Warn,
			Quotas: []rules.Quota{{Codes: []string{"ช", " ช"}, Max: 2}}}}, rules.ErrInvalidQuota},
		{"AC-43/a quota entry with a blank code", rules.Row{Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Warn,
			Quotas: []rules.Quota{{Codes: []string{" "}, Max: 2}}}}, rules.ErrInvalidQuota},
		{"AC-43/a quota over 31 days", rules.Row{Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Warn,
			Quotas: []rules.Quota{{Codes: []string{"ด"}, Max: 32}}}}, rules.ErrInvalidQuota},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.row.UnitID = f.ward.ID
			if err := f.set(t, c.row); !errors.Is(err, c.want) {
				t.Errorf("Set = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-43/the table refuses a check without a severity", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `INSERT INTO rule_settings (track_id, unit_id, rule, limit_value)
				VALUES ($1, $2, 'rest', 600)`, f.nursing.ID, f.ward.ID)
			return err
		})
		if !testdb.Violated(err, "23514", "rule_settings_shape") {
			t.Errorf("err = %v, want rule_settings_shape", err)
		}
	})
}

// AC-58: another organisation's track, unit and rule settings read as
// missing.
func TestAC58AnotherOrganisationsRuleSettingsAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	f, other := newDBFixture(t, pool), newDBFixture(t, pool)
	if err := other.set(t, rules.Row{UnitID: other.ward.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 600}}); err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		if rows, err := rules.Rows(ctx, tx, other.nursing.ID); err != nil || len(rows) != 0 {
			t.Errorf("Rows of their track = %+v, %v; want none", rows, err)
		}
		if _, err := rules.TrackProfile(ctx, tx, other.nursing.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("TrackProfile of their track = %v, want db.ErrNotFound", err)
		}
		row := rules.Row{UnitID: f.ward.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 600}}
		if _, err := rules.Set(ctx, tx, tree, other.nursing.ID, row); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Set on their track = %v, want db.ErrNotFound", err)
		}
		row.UnitID = other.ward.ID
		if _, err := rules.Set(ctx, tx, tree, f.nursing.ID, row); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Set at their unit = %v, want db.ErrNotFound", err)
		}
		return nil
	})
}

// AC-43: a stored row the table's shape allows but Validate would refuse,
// a shift-type quota entry with no codes, is refused when it is resolved.
func TestAC43AStoredQuotaEntryWithNoCodesIsRefused(t *testing.T) {
	f := newDBFixture(t, testdb.New(t))
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		if _, err := tx.Exec(ctx, `INSERT INTO rule_settings (track_id, unit_id, rule, severity, quotas)
			VALUES ($1, $2, 'type_quota', 'warn', '[{"codes": [], "max": 2}]')`, f.nursing.ID, f.ward.ID); err != nil {
			return err
		}
		rows, err := rules.Rows(ctx, tx, f.nursing.ID)
		if err != nil {
			return err
		}
		if _, err := rules.Resolve(tree, rules.Nursing, rows, f.ward.ID); !errors.Is(err, rules.ErrInvalidSetting) {
			t.Errorf("Resolve = %v, want ErrInvalidSetting", err)
		}
		return nil
	})
}

// race starts call on a transaction of f's organisation that is not tx,
// waits until it waits for tx, then commits tx and returns call's error
// once call returns. The second transaction is committed if call succeeds.
func (f dbFixture) race(t *testing.T, tx pgx.Tx, call func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error) error {
	t.Helper()
	ctx := context.Background()
	other := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	tree, err := org.LoadTree(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	pid, holder := testdb.BackendPID(t, other), testdb.BackendPID(t, tx)
	done := make(chan error, 1)
	go func() {
		err := call(ctx, other, tree)
		if err == nil {
			err = other.Commit(ctx)
		}
		done <- err
	}()
	testdb.WaitUntilBlockedBy(t, f.pool, pid, holder, done)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return <-done
}

// AC-43: Set and Clear take the organisation's lock themselves, so a lock
// above, or a row, cannot change between their read and their write.
func TestAC43SetAndClearTakeTheOrganisationsLock(t *testing.T) {
	ctx := context.Background()
	f := newDBFixture(t, testdb.New(t))
	duty := func(limit int) rules.Row {
		return rules.Row{UnitID: f.ward.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: limit}}
	}
	t.Run("AC-43/Set waits for a lock above taken meanwhile", func(t *testing.T) {
		holder := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
		if err := org.LockOrg(ctx, holder); err != nil {
			t.Fatal(err)
		}
		if _, err := holder.Exec(ctx, `INSERT INTO rule_settings (track_id, unit_id, rule, severity, limit_value, locked)
			VALUES ($1, $2, 'week', 'block', 4800, true)`, f.nursing.ID, f.surgery.ID); err != nil {
			t.Fatal(err)
		}
		err := f.race(t, holder, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
			_, err := rules.Set(ctx, tx, tree, f.nursing.ID, rules.Row{UnitID: f.ward.ID, Rule: rules.Week,
				Setting: rules.Setting{Severity: rules.Warn, Limit: 6000}})
			return err
		})
		if !errors.Is(err, rules.ErrLockedAbove) {
			t.Errorf("Set while the lock above was written = %v, want ErrLockedAbove", err)
		}
	})
	t.Run("AC-43/Clear waits for the organisation's lock", func(t *testing.T) {
		if err := f.set(t, duty(600)); err != nil {
			t.Fatal(err)
		}
		holder := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
		if err := org.LockOrg(ctx, holder); err != nil {
			t.Fatal(err)
		}
		var before *rules.Row
		err := f.race(t, holder, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
			var err error
			before, err = rules.Clear(ctx, tx, f.nursing.ID, f.ward.ID, rules.Duty)
			return err
		})
		if err != nil || before == nil || before.Setting.Limit != 600 {
			t.Errorf("Clear = %+v, %v; want the 600-minute duty", before, err)
		}
	})
	t.Run("AC-43/a Clear racing a Set deletes and returns the row the Set stored", func(t *testing.T) {
		if err := f.set(t, duty(600)); err != nil {
			t.Fatal(err)
		}
		setter := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
		tree, err := org.LoadTree(ctx, setter)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := rules.Set(ctx, setter, tree, f.nursing.ID, duty(700)); err != nil {
			t.Fatal(err)
		}
		var cleared *rules.Row
		err = f.race(t, setter, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
			var err error
			cleared, err = rules.Clear(ctx, tx, f.nursing.ID, f.ward.ID, rules.Duty)
			return err
		})
		if err != nil || cleared == nil || cleared.Setting.Limit != 700 {
			t.Errorf("Clear = %+v, %v; want the 700-minute duty the Set stored", cleared, err)
		}
	})
	t.Run("AC-43/a Set racing a Clear replaces nothing", func(t *testing.T) {
		if err := f.set(t, duty(600)); err != nil {
			t.Fatal(err)
		}
		clearer := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
		if before, err := rules.Clear(ctx, clearer, f.nursing.ID, f.ward.ID, rules.Duty); err != nil || before == nil {
			t.Fatalf("Clear = %+v, %v", before, err)
		}
		var replaced *rules.Row
		err := f.race(t, clearer, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
			var err error
			replaced, err = rules.Set(ctx, tx, tree, f.nursing.ID, duty(700))
			return err
		})
		if err != nil || replaced != nil {
			t.Errorf("Set = %+v, %v; want it to replace nothing, as the row was cleared", replaced, err)
		}
		if d := f.resolve(t, f.ward.ID)[rules.Duty]; d.From != f.ward.ID || d.Setting.Limit != 700 {
			t.Errorf("duty = %+v, want the ward's 700 minutes", d)
		}
	})
}

// AC-44: SetTrackProfile returns the profile it replaced even when another
// change of the profile commits while it waits.
func TestAC44SetTrackProfileRacingAnotherReturnsWhatItReplaced(t *testing.T) {
	ctx := context.Background()
	f := newDBFixture(t, testdb.New(t))
	holder := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := rules.SetTrackProfile(ctx, holder, f.nursing.ID, rules.Medicine); err != nil {
		t.Fatal(err)
	}
	var before rules.Profile
	err := f.race(t, holder, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		var err error
		before, err = rules.SetTrackProfile(ctx, tx, f.nursing.ID, rules.Nursing)
		return err
	})
	if err != nil || before != rules.Medicine {
		t.Errorf("SetTrackProfile = %q, %v; want it to replace medicine", before, err)
	}
}

// AC-44: SetTrackProfile of a track deleted while it waits is not found.
func TestAC44SetTrackProfileOfATrackDeletedMeanwhileIsNotFound(t *testing.T) {
	ctx := context.Background()
	f := newDBFixture(t, testdb.New(t))
	holder := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := holder.Exec(ctx, "DELETE FROM tracks WHERE id = $1::uuid", f.nursing.ID); err != nil {
		t.Fatal(err)
	}
	err := f.race(t, holder, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		_, err := rules.SetTrackProfile(ctx, tx, f.nursing.ID, rules.Medicine)
		return err
	})
	if !errors.Is(err, db.ErrNotFound) {
		t.Errorf("SetTrackProfile = %v, want db.ErrNotFound", err)
	}
}

// AC-43: Set at a unit the tree does not hold is not found, and keeps the
// cause for the log.
func TestAC43SetAtAUnitTheTreeDoesNotHoldKeepsTheCause(t *testing.T) {
	f := newDBFixture(t, testdb.New(t))
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		_, err := rules.Set(ctx, tx, tree, f.nursing.ID, rules.Row{UnitID: testdb.NewID(t, f.pool), Rule: rules.Rest,
			Setting: rules.Setting{Severity: rules.Block, Limit: 600}})
		if !errors.Is(err, db.ErrNotFound) || !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("Set = %v, want db.ErrNotFound wrapping org.ErrUnknownUnit", err)
		}
		return nil
	})
}
