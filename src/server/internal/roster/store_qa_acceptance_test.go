package roster_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// qaFixture is newFixture with its month moved to the month after the
// current one in the organisation's time zone, so that no test depends on a
// calendar date that passes.
func qaFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	f := newFixture(t, pool)
	f.month = roster.MonthAt(time.Now(), mustLoc(t, f.org.TimeZone)).Next()
	return f
}

// buildIn builds Ann's shift of type st on day day of month m at the ward,
// with minimum rank minRank (the holder's when empty).
func (f fixture) buildIn(t *testing.T, tx pgx.Tx, m roster.Month, st shifttype.Type, day int, minRank string) roster.NewShift {
	t.Helper()
	pl := f.place(t, tx)
	pl.Month = m
	s, err := roster.Build(pl, m.Date(day), st, f.ann, minRank)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// AC-13 and AC-57: a night shift on the last day of a month is stored in
// that month's roster and ends the next morning, in the next month, in the
// organisation's time zone; a shift of the next month's roster that starts
// before it ends overlaps it, and one that starts as it ends does not.
func TestAC13AC57QAOverlapsAcrossMidnightAndTheMonthsEnd(t *testing.T) {
	f := qaFixture(t, testdb.New(t))
	ctx := context.Background()
	loc := mustLoc(t, f.org.TimeZone)
	next := f.month.Next()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		early, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "E", Label: "Early", Start: 7 * 60, Length: 8 * 60,
			Colour: "#00ff00", TrackID: f.nursing.ID})
		if err != nil {
			return err
		}
		this, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		last := f.month.Days()
		added, err := roster.Add(ctx, tx, this, []roster.NewShift{f.buildIn(t, tx, f.month, f.night, last, "")})
		if err != nil {
			return err
		}
		night := added[0]
		t.Run("AC-57/the last night is stored on its own date and ends at 08:00 local on the first of the next month", func(t *testing.T) {
			stored, err := roster.GetShift(ctx, tx, night.ID)
			if err != nil {
				t.Fatal(err)
			}
			start, end := stored.StartsAt.In(loc), stored.EndsAt.In(loc)
			if stored.Date != f.month.Date(last) || start.Hour() != 20 || start.Day() != last {
				t.Errorf("night = %s starting %v; want %s at 20:00 local", stored.Date, start, f.month.Date(last))
			}
			if end.Day() != 1 || end.Hour() != 8 || end.Minute() != 0 || roster.MonthAt(stored.EndsAt, loc) != next {
				t.Errorf("night ends %v; want 08:00 local on the first of %v", end, next)
			}
			if stored.EndsAt.Sub(stored.StartsAt) != 12*time.Hour {
				t.Errorf("night lasts %v, want 12h", stored.EndsAt.Sub(stored.StartsAt))
			}
		})
		later, _, err := roster.Ensure(ctx, tx, f.ward.ID, next)
		if err != nil {
			return err
		}
		if later.ID == this.ID || later.Status != roster.StatusDraft {
			t.Errorf("next month's roster = %+v; want a Draft of its own", later)
		}
		t.Run("AC-13/a 07:00 shift on the first of the next month overlaps the night", func(t *testing.T) {
			s := f.buildIn(t, tx, next, early, 1, "")
			busy, err := roster.HeldBetween(ctx, tx, []string{f.ann.ID}, s.StartsAt, s.EndsAt)
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := roster.FirstOverlap(busy, s, ""); !ok || got.ID != night.ID {
				t.Errorf("FirstOverlap = %+v, %v; want the night of %s", got, ok, f.month.Date(last))
			}
		})
		t.Run("AC-13/an 08:00 shift on the first of the next month only touches the night", func(t *testing.T) {
			s := f.buildIn(t, tx, next, f.morning, 1, "")
			busy, err := roster.HeldBetween(ctx, tx, []string{f.ann.ID}, s.StartsAt, s.EndsAt)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := roster.FirstOverlap(busy, s, ""); ok || len(busy) != 0 {
				t.Errorf("busy = %+v; want no shift sharing a moment with 08:00 to 16:00", busy)
			}
			if _, err := roster.Add(ctx, tx, later, []roster.NewShift{s}); err != nil {
				t.Errorf("adding the touching morning = %v", err)
			}
		})
		t.Run("AC-13/a shift is checked against itself only when it is not skipped", func(t *testing.T) {
			s := f.buildIn(t, tx, f.month, f.night, last, "")
			busy, err := roster.HeldBetween(ctx, tx, []string{f.ann.ID}, s.StartsAt, s.EndsAt)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := roster.FirstOverlap(busy, s, night.ID); ok {
				t.Error("editing the night in place found it overlapping itself")
			}
			if _, ok := roster.FirstOverlap(busy, s, ""); !ok {
				t.Error("a second night on the same date did not overlap the first")
			}
		})
		return nil
	})
}

// AC-13: an import's shifts are written together or not at all, so a
// refused shift leaves the Draft as it was and the transaction usable.
func TestAC13QAAddWritesEveryShiftOrNone(t *testing.T) {
	f := qaFixture(t, testdb.New(t))
	ctx := context.Background()
	var medicine track.Track
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		medicine, err = track.Create(ctx, tx, "Medicine", []string{"Intern"})
		return err
	})
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		good := f.buildIn(t, tx, f.month, f.morning, 1, "")
		bad := f.buildIn(t, tx, f.month, f.morning, 2, "")
		bad.MinRankID = medicine.Ranks[0].ID
		if _, err := roster.Add(ctx, tx, r, []roster.NewShift{good, bad}); !errors.Is(err, roster.ErrRankNotInTrack) {
			t.Errorf("Add with one bad shift = %v, want ErrRankNotInTrack", err)
		}
		if shifts, err := roster.Shifts(ctx, tx, r.ID); err != nil || len(shifts) != 0 {
			t.Errorf("after the refusal: %+v, %v; want no shift", shifts, err)
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{good})
		if err != nil || len(added) != 1 {
			t.Errorf("Add after the refusal = %+v, %v; want the good shift", added, err)
		}
		got, err := roster.Get(ctx, tx, r.ID)
		if err != nil || got.Status != roster.StatusDraft {
			t.Errorf("roster = %+v, %v; want it still a Draft", got, err)
		}
		return nil
	})
}

// AC-15: a shift's minimum rank is the holder's rank when it is saved, or
// the one given by hand, and it stays what it was saved with when the
// holder's rank changes later.
func TestAC15QAMinimumRankIsFixedWhenTheShiftIsSaved(t *testing.T) {
	f := qaFixture(t, testdb.New(t))
	ctx := context.Background()
	pn, rn := f.nursing.Ranks[0].ID, f.nursing.Ranks[1].ID
	var byDefault, byHand roster.Shift
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{
			f.buildIn(t, tx, f.month, f.morning, 1, ""),
			f.buildIn(t, tx, f.month, f.morning, 2, pn),
		})
		if err != nil {
			return err
		}
		byDefault, byHand = added[0], added[1]
		return nil
	})
	t.Run("AC-15/the holder's rank by default, the given one by hand", func(t *testing.T) {
		if byDefault.MinRankID != rn || byHand.MinRankID != pn || byDefault.TrackID != f.morning.TrackID {
			t.Errorf("minimum ranks = %s, %s; want RN %s and PN %s", byDefault.MinRankID, byHand.MinRankID, rn, pn)
		}
	})
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		plan, err := people.PlanImport(ctx, tx, []people.NewPerson{{StaffID: f.ann.StaffID, Name: f.ann.Name,
			TrackID: f.nursing.ID, RankID: pn, HomeUnitID: f.ward.ID}})
		if err != nil {
			return err
		}
		if len(plan.Updated) != 1 {
			t.Fatalf("plan = %+v; want Ann's rank changed", plan)
		}
		_, err = people.ApplyImport(ctx, tx, plan)
		return err
	})
	t.Run("AC-15/a later change of the holder's rank leaves the saved minimum rank", func(t *testing.T) {
		testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			s, err := roster.GetShift(ctx, tx, byDefault.ID)
			if err != nil {
				return err
			}
			if s.MinRankID != rn {
				t.Errorf("minimum rank after Ann became PN = %s, want RN %s", s.MinRankID, rn)
			}
			return nil
		})
	})
}

// AC-58: an organisation can neither change, list, add to nor remove
// another organisation's shifts, and a removal that names one of them
// removes nothing.
func TestAC58QAAnotherOrganisationsShiftsCannotBeWritten(t *testing.T) {
	pool := testdb.New(t)
	f, other := qaFixture(t, pool), newFixture(t, pool)
	other.month = f.month
	ctx := context.Background()
	var theirs roster.Roster
	var theirShift roster.Shift
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		var err error
		if theirs, _, err = roster.Ensure(ctx, tx, other.ward.ID, other.month); err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, theirs, []roster.NewShift{other.buildIn(t, tx, other.month, other.morning, 1, "")})
		if err == nil {
			theirShift = added[0]
		}
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		mine, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, mine, []roster.NewShift{f.buildIn(t, tx, f.month, f.morning, 1, "")})
		if err != nil {
			return err
		}
		mineShift := added[0]
		t.Run("AC-58/changing their shift is not found", func(t *testing.T) {
			if _, err := roster.Change(ctx, tx, theirShift.ID, f.buildIn(t, tx, f.month, f.night, 2, "")); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Change = %v, want ErrNotFound", err)
			}
		})
		t.Run("AC-58/their roster lists no shift", func(t *testing.T) {
			if shifts, err := roster.Shifts(ctx, tx, theirs.ID); err != nil || len(shifts) != 0 {
				t.Errorf("Shifts = %+v, %v; want none", shifts, err)
			}
		})
		t.Run("AC-58/adding to their roster is not found", func(t *testing.T) {
			if _, err := roster.Add(ctx, tx, theirs, []roster.NewShift{f.buildIn(t, tx, theirs.Month, f.morning, 3, "")}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Add = %v, want ErrNotFound", err)
			}
		})
		t.Run("AC-58/removing their shift with mine removes neither", func(t *testing.T) {
			if err := roster.Remove(ctx, tx, []string{mineShift.ID, theirShift.ID}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Remove = %v, want ErrNotFound", err)
			}
			if _, err := roster.GetShift(ctx, tx, mineShift.ID); err != nil {
				t.Errorf("my shift after the refused removal = %v, want it kept", err)
			}
		})
		return nil
	})
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, theirShift.ID)
		if err != nil {
			return err
		}
		if s.TypeID != theirShift.TypeID || !s.StartsAt.Equal(theirShift.StartsAt) || s.HolderID != theirShift.HolderID {
			t.Errorf("their shift = %+v, want it unchanged %+v", s, theirShift)
		}
		if shifts, err := roster.Shifts(ctx, tx, theirs.ID); err != nil || len(shifts) != 1 {
			t.Errorf("their roster = %+v, %v; want its one shift", shifts, err)
		}
		return nil
	})
}
