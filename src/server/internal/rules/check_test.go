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
		r, err := f.check(t, req)
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, r, rules.Rest, rules.Taker); got.Limit != "660" {
			t.Errorf("rest = %+v, want 5B's 660 minutes", got)
		}
	})
	t.Run("AC-43/where both units set lower values, the higher of the two applies", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 45}}); err != nil {
			t.Fatal(err)
		}
		r, err := f.check(t, req)
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed || got.Limit != "45" || got.Severity != rules.Block {
			t.Errorf("rest = %+v, want a pass at 45 minutes, at 5A's Block", got)
		}
	})
	t.Run("AC-43/a lock at the department holds both wards", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Override, Limit: 600},
			Locked: true}); err != nil {
			t.Fatal(err)
		}
		r, err := f.check(t, req)
		if err != nil {
			t.Fatal(err)
		}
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
		r, err := f.check(t, with)
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, r, rules.TradeQuota, rules.Holder); got.Passed || got.Actual != "5" {
			t.Errorf("holder's trade quota = %+v, want a failure at 5", got)
		}
	})
	t.Run("AC-42/the cutoff is the organisation's setting", func(t *testing.T) {
		late := req
		late.Now = time.Date(2026, time.November, 9, 8, 0, 0, 0, bangkok) // 23h before the start
		r, err := f.check(t, late)
		if err != nil {
			t.Fatal(err)
		}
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

// vacate commits shift id as a vacancy: no one holds it.
func (f trading) vacate(t *testing.T, id string) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		_, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", id)
		return err
	})
}

// addRun commits n shifts of type st for p in unit, one on each of the n
// days from first, a date, in published rosters.
func (f trading) addRun(t *testing.T, unit string, p people.Person, st shifttype.Type, first time.Time, n int) {
	t.Helper()
	var months []roster.Month
	days := map[roster.Month][]int{}
	for i := range n {
		d := first.AddDate(0, 0, i)
		m := roster.Month{Year: d.Year(), Month: d.Month()}
		if _, ok := days[m]; !ok {
			months = append(months, m)
		}
		days[m] = append(days[m], d.Day())
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		for _, m := range months {
			r, _, err := roster.Ensure(ctx, tx, unit, m)
			if err != nil {
				return err
			}
			var shifts []roster.NewShift
			for _, day := range days[m] {
				s, err := roster.Build(roster.Place{Tree: tree, UnitID: unit, Month: m, Loc: bangkok}, m.Date(day), st, p, "")
				if err != nil {
					return err
				}
				shifts = append(shifts, s)
			}
			if _, err := roster.Add(ctx, tx, r, shifts); err != nil {
				return err
			}
			if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// AC-42: a vacancy is checked for the taker alone, and a request with no
// taker, a malformed taker or a zero Now is refused for what it is.
func TestAC42ACheckOfAVacancyAndOfAMalformedRequest(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true)
	f.vacate(t, shift)

	t.Run("AC-42/a vacancy has no holder, so no holder result", func(t *testing.T) {
		r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.cat.ID, HolderTrades: 99})
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range r.Results {
			if x.Side == rules.Holder {
				t.Errorf("vacancy has a holder result: %+v", x)
			}
		}
		if r.Outcome() != rules.Pass {
			t.Errorf("Outcome = %s, want pass: %+v", r.Outcome(), r)
		}
	})
	for _, c := range []struct{ name, takerID string }{
		{"AC-42/a vacancy with no taker reads as a missing person, not as their own shift", ""},
		{"AC-42/a taker ID that is not a UUID reads as a missing person", "not-a-uuid"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := f.check(t, rules.Request{ShiftID: shift, TakerID: c.takerID})
			if !errors.Is(err, db.ErrNotFound) || errors.Is(err, rules.ErrOwnShift) {
				t.Errorf("Check = %v, want db.ErrNotFound and not ErrOwnShift", err)
			}
		})
	}
	t.Run("AC-42/a zero Now is refused before the shift is read", func(t *testing.T) {
		unknown := "5f0c8a1e-0000-4000-8000-000000000077"
		var err error
		f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
			_, err = rules.Check(ctx, tx, rules.Request{ShiftID: unknown, TakerID: f.cat.ID})
			return nil
		})
		if !errors.Is(err, rules.ErrInvalidInput) {
			t.Errorf("Check = %v, want ErrInvalidInput", err)
		}
	})
}

// AC-42: the taker's schedule reaches Lookaround either side of the shift,
// so a run of days that starts or ends about 60 days away counts in full.
func TestAC42TheScheduleReachesSixtyDaysEitherSide(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	// 07:00 on 10 November, Ward 5A; Cat works every day from 11
	// September to 9 November and from 11 November to 9 January.
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true)
	f.addRun(t, f.ward5b.ID, f.cat, f.morning, time.Date(2026, time.September, 11, 0, 0, 0, 0, time.UTC), 60)
	f.addRun(t, f.ward5b.ID, f.cat, f.morning, time.Date(2026, time.November, 11, 0, 0, 0, 0, time.UTC), 60)

	t.Run("AC-42/a run from 60 days before to 60 days after counts every day", func(t *testing.T) {
		r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.cat.ID})
		if err != nil {
			t.Fatal(err)
		}
		if d := result(t, r, rules.Days, rules.Taker); d.Actual != "121" {
			t.Errorf("days = %+v, want 121: 11 September to 9 January", d)
		}
	})
}

// AC-42: a shift after midnight in Bangkok, still the day before in UTC,
// counts on its Bangkok day and in its Bangkok month.
func TestAC42AShiftAfterMidnightCountsOnItsDayInTheOrganisationsZone(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	var early shifttype.Type
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		var err error
		early, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ร", Label: "Early", Start: 60, Length: 5 * 60,
			Colour: "#808080", TrackID: f.nursing.ID})
		return err
	})
	// 01:00 on 1 December in Bangkok is 18:00 on 30 November in UTC.
	shift := f.add(t, f.ward.ID, f.ann, early, december, 1, true)
	f.add(t, f.ward5b.ID, f.cat, f.morning, november, 30, true) // 07:00 to 15:00 on 30 November, both zones
	f.add(t, f.ward5b.ID, f.cat, early, december, 2, true)      // 01:00 on 2 December; 1 December in UTC
	if err := f.set(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.TypeQuota,
		Setting: rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{{Codes: []string{"ร"}, Max: 1}}}}); err != nil {
		t.Fatal(err)
	}
	r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.cat.ID})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("AC-42/days in a row are Bangkok days", func(t *testing.T) {
		if d := result(t, r, rules.Days, rules.Taker); d.Actual != "3" {
			t.Errorf("days = %+v, want 3: 30 November to 2 December in Bangkok, not 2 in UTC", d)
		}
	})
	t.Run("AC-42/the type quota counts the Bangkok month", func(t *testing.T) {
		if q := result(t, r, rules.TypeQuota, rules.Taker); q.Passed || q.Actual != "2" {
			t.Errorf("type quota = %+v, want a failure at 2 days in December", q)
		}
	})
}
