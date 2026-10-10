package rules_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// november and december are the months the trading fixture rosters: plain
// data, never today's months, since Request.Now is given.
var (
	november = roster.Month{Year: 2026, Month: time.November}
	december = roster.Month{Year: 2026, Month: time.December}
)

// trading is the database fixture with Ann at home in Ward 5A and Cat in
// Ward 5B, the morning (ช, 07:00 for 8h) and night (ด, 22:00 for 8h)
// types, and November's published rosters of both wards.
type trading struct {
	dbFixture
	ann, cat       people.Person
	morning, night shifttype.Type
}

func newTrading(t *testing.T, pool *db.AppPool) trading {
	t.Helper()
	f := trading{dbFixture: newDBFixture(t, pool)}
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		var err error
		for _, p := range []struct {
			to             *people.Person
			id, name, home string
		}{{&f.ann, "N0001", "Ann", f.ward.ID}, {&f.cat, "N0002", "Cat", f.ward5b.ID}} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{StaffID: p.id, Name: p.name, TrackID: f.nursing.ID,
				RankID: f.nursing.Ranks[0].ID, HomeUnitID: p.home}); err != nil {
				return err
			}
		}
		if f.morning, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.nursing.ID}); err != nil {
			return err
		}
		f.night, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ด", Label: "Night", Start: 22 * 60, Length: 8 * 60,
			Colour: "#000080", TrackID: f.nursing.ID})
		return err
	})
	return f
}

// add commits a shift of type st on day of month m for p in unit, in a
// roster published or left a Draft, and returns its ID.
func (f trading) add(t *testing.T, unit string, p people.Person, st shifttype.Type, m roster.Month, day int, publish bool) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		r, _, err := roster.Ensure(ctx, tx, unit, m)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: unit, Month: m, Loc: bangkok}, m.Date(day), st, p, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		id = added[0].ID
		if publish {
			_, _, err = roster.Publish(ctx, tx, r.ID)
		}
		return err
	})
	return id
}

// check runs rules.Check for req, with Now at the start of November in
// Bangkok unless req sets it.
func (f trading) check(t *testing.T, req rules.Request) (rules.Report, error) {
	t.Helper()
	if req.Now.IsZero() {
		req.Now = time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok)
	}
	var r rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		r, refused = rules.Check(ctx, tx, req)
		return nil
	})
	return r, refused
}

// AC-42: on PostgreSQL, a trade is checked on the taker's published
// schedule in every unit, with each side's settings at the shift's unit
// and their home unit.
func TestAC42ATradeIsCheckedOnTheTakersPublishedSchedule(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true) // 07:00 on the 10th, Ward 5A
	req := rules.Request{ShiftID: shift, TakerID: f.cat.ID}

	t.Run("AC-42/with nothing else in the schedule, the trade passes", func(t *testing.T) {
		r, err := f.check(t, req)
		if err != nil || r.Outcome() != rules.Pass {
			t.Errorf("Check = %+v, %v; want a pass", r, err)
		}
	})
	t.Run("AC-42/a shift of a Draft is not yet in the schedule", func(t *testing.T) {
		last := f.add(t, f.ward.ID, f.ann, f.morning, november, 30, true)
		f.add(t, f.ward5b.ID, f.cat, f.morning, december, 1, false) // the next day, in a Draft
		r, err := f.check(t, rules.Request{ShiftID: last, TakerID: f.cat.ID})
		if err != nil {
			t.Fatal(err)
		}
		if d := result(t, r, rules.Days, rules.Taker); d.Actual != "1" {
			t.Errorf("days = %+v, want 1: the Draft's 1 December does not count", d)
		}
	})
	f.add(t, f.ward5b.ID, f.cat, f.night, november, 9, true) // 22:00 on the 9th to 06:00, her home ward
	t.Run("AC-42/a published shift in her home unit breaks the rest", func(t *testing.T) {
		r, err := f.check(t, req)
		if err != nil {
			t.Fatal(err)
		}
		got := result(t, r, rules.Rest, rules.Taker)
		if got.Passed || got.Actual != "60" || got.Limit != "660" || r.Outcome() != rules.Blocked {
			t.Errorf("rest = %+v, outcome %s; want a Block failure, 60 of 660 minutes", got, r.Outcome())
		}
		if d := result(t, r, rules.Days, rules.Taker); d.Actual != "2" {
			t.Errorf("days = %+v, want the 9th and the 10th", d)
		}
	})
	t.Run("AC-43/a lower rest at the shift's unit gives way to her home unit's stricter default", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.ward.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 30}}); err != nil {
			t.Fatal(err)
		}
		r, _ := f.check(t, req)
		if got := result(t, r, rules.Rest, rules.Taker); got.Limit != "660" {
			t.Errorf("rest = %+v, want 5B's 660 minutes", got)
		}
	})
	t.Run("AC-43/where both units set lower values, the higher of the two applies", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 45}}); err != nil {
			t.Fatal(err)
		}
		r, _ := f.check(t, req)
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed || got.Limit != "45" || got.Severity != rules.Block {
			t.Errorf("rest = %+v, want a pass at 45 minutes, at 5A's Block", got)
		}
	})
	t.Run("AC-43/a lock at the department holds both wards", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Override, Limit: 600},
			Locked: true}); err != nil {
			t.Fatal(err)
		}
		r, _ := f.check(t, req)
		if got := result(t, r, rules.Rest, rules.Taker); got.Passed || got.Limit != "600" || got.Severity != rules.Override {
			t.Errorf("rest = %+v, want Surgery's locked 600 at Override", got)
		}
		if r.Outcome() != rules.NeedOverride {
			t.Errorf("Outcome = %s, want override", r.Outcome())
		}
	})
	t.Run("AC-42/the trade quota runs for the holder", func(t *testing.T) {
		with := req
		with.HolderTrades = 4
		r, _ := f.check(t, with)
		if got := result(t, r, rules.TradeQuota, rules.Holder); got.Passed || got.Actual != "5" {
			t.Errorf("holder's trade quota = %+v, want a failure at 5", got)
		}
	})
	t.Run("AC-42/the cutoff is the organisation's setting", func(t *testing.T) {
		late := req
		late.Now = time.Date(2026, time.November, 9, 8, 0, 0, 0, bangkok) // 23h before the start
		r, _ := f.check(t, late)
		if got := result(t, r, rules.Cutoff, rules.Taker); got.Passed || got.Limit != "1440" || got.Actual != "1380" {
			t.Errorf("cutoff = %+v, want a failure, 1380 of 1440 minutes", got)
		}
	})
	t.Run("AC-42/a Draft's shift cannot be checked", func(t *testing.T) {
		draft := f.add(t, f.ward.ID, f.ann, f.morning, december, 10, false)
		if _, err := f.check(t, rules.Request{ShiftID: draft, TakerID: f.cat.ID}); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Check = %v, want db.ErrNotFound", err)
		}
	})
	t.Run("AC-42/the holder cannot take their own shift", func(t *testing.T) {
		if _, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.ann.ID}); !errors.Is(err, rules.ErrOwnShift) {
			t.Errorf("Check = %v, want ErrOwnShift", err)
		}
	})
}

// AC-58: another organisation's shift and person read as missing to a
// check.
func TestAC58ACheckFindsNoOtherOrganisationsShiftOrPerson(t *testing.T) {
	pool := testdb.New(t)
	f, other := newTrading(t, pool), newTrading(t, pool)
	mine := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true)
	theirs := other.add(t, other.ward.ID, other.ann, other.morning, november, 10, true)
	if _, err := f.check(t, rules.Request{ShiftID: theirs, TakerID: f.cat.ID}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Check of their shift = %v, want db.ErrNotFound", err)
	}
	if _, err := f.check(t, rules.Request{ShiftID: mine, TakerID: other.cat.ID}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Check for their person = %v, want db.ErrNotFound", err)
	}
}
