package roster_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is Hospital → Ward 5A with a Nursing track (PN, RN), a morning
// and a night shift type, and Ann (RN) at home in the ward.
type fixture struct {
	pool           *db.AppPool
	org            org.Org
	ward           org.Unit
	nursing        track.Track
	morning, night shifttype.Type
	ann            people.Person
	month          roster.Month
}

func newFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o}
	f.month, _ = roster.ParseMonth("2026-11")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if f.ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		if f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"PN", "RN"}); err != nil {
			return err
		}
		if f.morning, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 8 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.nursing.ID}); err != nil {
			return err
		}
		if f.night, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ด", Label: "Night", Start: 20 * 60, Length: 12 * 60,
			Colour: "#000080", TrackID: f.nursing.ID}); err != nil {
			return err
		}
		f.ann, err = people.Create(ctx, tx, people.NewPerson{StaffID: "N001", Name: "Ann", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[1].ID, HomeUnitID: f.ward.ID})
		return err
	})
	return f
}

// place is where the ward's shifts of the fixture's month go.
func (f fixture) place(t *testing.T, tx pgx.Tx) roster.Place {
	t.Helper()
	tree, err := org.LoadTree(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}
	return roster.Place{Tree: tree, UnitID: f.ward.ID, Month: f.month, Loc: mustLoc(t, f.org.TimeZone)}
}

// shift builds Ann's shift of type st on day day of the month.
func (f fixture) shift(t *testing.T, tx pgx.Tx, st shifttype.Type, day int) roster.NewShift {
	t.Helper()
	s, err := roster.Build(f.place(t, tx), f.month.Date(day), st, f.ann, "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// AC-15: a roster is a Draft for one unit and month, and its shifts keep
// their type's track, the holder's rank as their minimum rank, and their
// times in the organisation's time zone.
func TestAC15RostersAndShiftsAreStored(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := roster.Find(ctx, tx, f.ward.ID, f.month); !errors.Is(err, roster.ErrNoRoster) {
			t.Errorf("Find before any roster = %v, want ErrNoRoster", err)
		}
		r, created, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		if !created || r.Status != roster.StatusDraft || r.Revision != 1 || r.Month != f.month || !r.PublishedAt.IsZero() {
			t.Errorf("new roster = %+v, created %v", r, created)
		}
		if again, created, err := roster.Ensure(ctx, tx, f.ward.ID, f.month); err != nil || created || again.ID != r.ID {
			t.Errorf("Ensure again = %+v, %v, %v; want the same roster", again, created, err)
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.night, 30), f.shift(t, tx, f.morning, 2)})
		if err != nil {
			return err
		}
		if len(added) != 2 || added[0].Date != "2026-11-30" || added[1].Date != "2026-11-02" {
			t.Fatalf("added = %+v, want them in their order", added)
		}
		t.Run("AC-15/track, minimum rank and holders", func(t *testing.T) {
			s := added[0]
			if s.TrackID != f.nursing.ID || s.MinRankID != f.ann.RankID || s.HolderID != f.ann.ID || s.RosteredHolderID != f.ann.ID ||
				s.Traded || s.UnitID != f.ward.ID || s.RosterID != r.ID {
				t.Errorf("shift = %+v", s)
			}
		})
		t.Run("AC-57/the night shift ends at 08:00 Bangkok time on 1 December", func(t *testing.T) {
			if want := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC); !added[0].EndsAt.Equal(want) {
				t.Errorf("ends at %v, want %v", added[0].EndsAt, want)
			}
		})
		listed, err := roster.Shifts(ctx, tx, r.ID)
		if err != nil || len(listed) != 2 || listed[0].Date != "2026-11-02" {
			t.Errorf("Shifts = %+v, %v; want both by date", listed, err)
		}
		held, err := roster.HeldBetween(ctx, tx, []string{f.ann.ID}, added[0].EndsAt.Add(-time.Hour), added[0].EndsAt.Add(time.Hour))
		if err != nil || len(held) != 1 || held[0].ID != added[0].ID {
			t.Errorf("HeldBetween around the night's end = %+v, %v", held, err)
		}
		changed, err := roster.Change(ctx, tx, added[1].ID, f.shift(t, tx, f.night, 3))
		if err != nil || changed.TypeID != f.night.ID || changed.Date != "2026-11-03" {
			t.Errorf("Change = %+v, %v", changed, err)
		}
		if locked, err := roster.LockShift(ctx, tx, added[1].ID); err != nil || locked != changed {
			t.Errorf("LockShift = %+v, %v; want %+v", locked, err, changed)
		}
		if err := roster.Remove(ctx, tx, []string{added[1].ID}); err != nil {
			return err
		}
		if _, err := roster.GetShift(ctx, tx, added[1].ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("a removed shift = %v, want ErrNotFound", err)
		}
		for _, id := range []string{added[1].ID, "not-a-uuid"} {
			if _, err := roster.LockShift(ctx, tx, id); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("LockShift(%q) = %v, want ErrNotFound", id, err)
			}
		}
		if err := roster.Remove(ctx, tx, []string{added[1].ID}); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("removing it again = %v, want ErrNotFound", err)
		}
		touched, err := roster.Touch(ctx, tx, r.ID, r.Revision)
		if err != nil || touched.Revision != 2 {
			t.Errorf("Touch = %+v, %v; want revision 2", touched, err)
		}
		found, err := roster.Find(ctx, tx, f.ward.ID, f.month)
		if err != nil || found.ID != r.ID || found.Revision != 2 {
			t.Errorf("Find = %+v, %v", found, err)
		}
		return nil
	})
}

// AC-15: the database keeps a shift in its roster's month, of its type's
// track, with a minimum rank of that track.
func TestAC15TheDatabaseRefusesAShiftThatBreaksItsRoster(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	var other track.Track
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		other, err = track.Create(ctx, tx, "Medicine", []string{"Intern"})
		return err
	})
	for _, c := range []struct {
		name string
		edit func(*roster.NewShift)
		want error
	}{
		{"AC-15/a minimum rank of another track", func(s *roster.NewShift) { s.MinRankID = other.Ranks[0].ID }, roster.ErrRankNotInTrack},
		{"AC-15/a track other than the type's", func(s *roster.NewShift) { s.TrackID = other.ID; s.MinRankID = other.Ranks[0].ID }, db.ErrNotFound},
		{"AC-13/a date outside the month", func(s *roster.NewShift) { s.Date = "2026-12-01" }, roster.ErrInvalidDate},
		{"AC-58/an unknown holder", func(s *roster.NewShift) { s.HolderID = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01" }, db.ErrNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
				r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
				if err != nil {
					return err
				}
				s := f.shift(t, tx, f.morning, 1)
				c.edit(&s)
				_, err = roster.Add(ctx, tx, r, []roster.NewShift{s})
				return err
			})
			if !errors.Is(err, c.want) {
				t.Errorf("Add = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-04/a shift type that shifts use keeps its track", func(t *testing.T) {
		testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
			if err != nil {
				return err
			}
			_, err = roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.morning, 5)})
			return err
		})
		testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := shifttype.Update(ctx, tx, f.morning.ID, shifttype.Fields{Code: "ช", Label: "Morning", Start: 9 * 60,
				Length: 8 * 60, Colour: "#ffd700", TrackID: other.ID})
			if !errors.Is(err, shifttype.ErrTypeInUse) {
				t.Errorf("moving a used type to another track = %v, want ErrTypeInUse", err)
			}
			// The refusal left the transaction usable: the start time still
			// changes, and the stored shift keeps its own times.
			if _, err := shifttype.Update(ctx, tx, f.morning.ID, shifttype.Fields{Code: "ช", Label: "Morning", Start: 9 * 60,
				Length: 8 * 60, Colour: "#ffd700", TrackID: f.nursing.ID}); err != nil {
				return err
			}
			r, err := roster.Find(ctx, tx, f.ward.ID, f.month)
			if err != nil {
				return err
			}
			shifts, err := roster.Shifts(ctx, tx, r.ID)
			if err != nil || len(shifts) != 1 || shifts[0].StartsAt.Hour() != 1 {
				t.Errorf("shifts = %+v, %v; want the 08:00 Bangkok start kept", shifts, err)
			}
			return nil
		})
	})
	t.Run("AC-13/a unit has one roster a month, and none outside 2000 to 2099", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO rosters (unit_id, month) VALUES ($1, '2026-11-15')", f.ward.ID)
			return err
		})
		if !db.ConstraintViolated(err, "rosters_month_check") {
			t.Errorf("a month starting on the 15th = %v, want rosters_month_check", err)
		}
	})
}

// AC-58: another organisation's rosters and shifts read as missing, and its
// units cannot have a roster made for them.
func TestAC58AnotherOrganisationsRostersAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var theirs roster.Roster
	var theirShift roster.Shift
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		var err error
		if theirs, _, err = roster.Ensure(ctx, tx, other.ward.ID, other.month); err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, theirs, []roster.NewShift{other.shift(t, tx, other.morning, 1)})
		if err == nil {
			theirShift = added[0]
		}
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := roster.Find(ctx, tx, other.ward.ID, other.month); !errors.Is(err, roster.ErrNoRoster) {
			t.Errorf("Find at another organisation's unit = %v, want ErrNoRoster", err)
		}
		if _, err := roster.Get(ctx, tx, theirs.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Get another organisation's roster = %v, want ErrNotFound", err)
		}
		if _, err := roster.GetShift(ctx, tx, theirShift.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("GetShift of another organisation = %v, want ErrNotFound", err)
		}
		if _, err := roster.LockShift(ctx, tx, theirShift.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("LockShift of another organisation = %v, want ErrNotFound", err)
		}
		if err := roster.Remove(ctx, tx, []string{theirShift.ID}); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Remove another organisation's shift = %v, want ErrNotFound", err)
		}
		if _, err := roster.Touch(ctx, tx, theirs.ID, theirs.Revision); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Touch another organisation's roster = %v, want ErrNotFound", err)
		}
		held, err := roster.HeldBetween(ctx, tx, []string{other.ann.ID}, theirShift.StartsAt, theirShift.EndsAt)
		if err != nil || len(held) != 0 {
			t.Errorf("HeldBetween for another organisation's person = %+v, %v; want none", held, err)
		}
		if _, _, err := roster.Ensure(ctx, tx, other.ward.ID, f.month); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Ensure at another organisation's unit = %v, want ErrNotFound", err)
		}
		// The refusal left the transaction usable.
		_, _, err = roster.Ensure(ctx, tx, f.ward.ID, f.month)
		return err
	})
}

// thisMonth returns the fixture moved to the current month in time zone
// loc, so that a test names no calendar date.
func (f fixture) thisMonth(loc *time.Location) fixture {
	f.month = roster.MonthAt(time.Now(), loc)
	return f
}

// AC-13: Add checks the shifts it writes against each other, as callers
// check each against the holder's stored shifts, and writes none of them
// when two of one holder overlap.
func TestAC13AddRefusesABatchWithTwoOverlappingShiftsOfOneHolder(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	f = f.thisMonth(mustLoc(t, f.org.TimeZone))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		cat, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N002", Name: "Cat", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[0].ID, HomeUnitID: f.ward.ID})
		if err != nil {
			return err
		}
		night, morning := f.shift(t, tx, f.night, 1), f.shift(t, tx, f.morning, 2)
		// The night ends at 08:00 on day 2, as the morning starts: no overlap.
		catsNight := night
		catsNight.HolderID = cat.ID
		upper := night
		upper.HolderID = strings.ToUpper(night.HolderID)
		for _, c := range []struct {
			name  string
			batch []roster.NewShift
		}{
			{"AC-13/the same shift twice", []roster.NewShift{morning, night, morning}},
			{"AC-13/a holder written in upper case the second time", []roster.NewShift{night, upper}},
		} {
			t.Run(c.name, func(t *testing.T) {
				if _, err := roster.Add(ctx, tx, r, c.batch); !errors.Is(err, roster.ErrOverlap) {
					t.Errorf("Add = %v, want ErrOverlap", err)
				}
				if stored, err := roster.Shifts(ctx, tx, r.ID); err != nil || len(stored) != 0 {
					t.Errorf("shifts after the refusal = %+v, %v; want none", stored, err)
				}
			})
		}
		t.Run("AC-13/back to back, and two holders at once, are no overlap", func(t *testing.T) {
			added, err := roster.Add(ctx, tx, r, []roster.NewShift{morning, night, catsNight})
			if err != nil || len(added) != 3 {
				t.Errorf("Add = %+v, %v; want three shifts", added, err)
			}
		})
		return nil
	})
}

// A change made from an old view of a roster, such as an import previewed
// before another one applied, is refused.
func TestTouchRefusesAStaleRevision(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	f = f.thisMonth(mustLoc(t, f.org.TimeZone))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		touched, err := roster.Touch(ctx, tx, r.ID, r.Revision)
		if err != nil || touched.Revision != r.Revision+1 {
			t.Fatalf("Touch at the current revision = %+v, %v; want the next revision", touched, err)
		}
		for _, stale := range []int{r.Revision, touched.Revision + 1} {
			if _, err := roster.Touch(ctx, tx, r.ID, stale); !errors.Is(err, roster.ErrStaleRoster) {
				t.Errorf("Touch at revision %d of a roster at %d = %v, want ErrStaleRoster", stale, touched.Revision, err)
			}
		}
		if now, err := roster.Get(ctx, tx, r.ID); err != nil || now.Revision != touched.Revision {
			t.Errorf("roster after the refusals = %+v, %v; want revision %d", now, err, touched.Revision)
		}
		if _, err := roster.Touch(ctx, tx, testdb.NewID(t, tx), 1); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Touch of no roster = %v, want ErrNotFound", err)
		}
		return nil
	})
}

// springForward returns the first local date from today on which the clock
// in loc goes forward, so that the day lasts less than 24 hours.
func springForward(t *testing.T, loc *time.Location) time.Time {
	t.Helper()
	now := time.Now().In(loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	for range 400 {
		next := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc)
		if next.Sub(day) < 24*time.Hour {
			return day
		}
		day = next
	}
	t.Fatalf("%s's clock does not go forward within 400 days", loc)
	return time.Time{}
}

// AC-57: a shift lasts at most 24 hours of elapsed time, which a day a
// clock goes forward does not shorten, whatever the session's time zone.
func TestAC57AShiftOfADayIsKeptOnTheDayTheClockGoesForward(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	newYork := mustLoc(t, "America/New_York")
	day := springForward(t, newYork)
	f.month = roster.MonthAt(day, newYork)
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		// The database works out calendar arithmetic in the session's zone.
		if _, err := tx.Exec(ctx, "SET LOCAL TimeZone = 'America/New_York'"); err != nil {
			return err
		}
		allDay, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "วัน", Label: "All day", Start: 0, Length: shifttype.MinutesPerDay,
			Colour: "#808080", TrackID: f.nursing.ID})
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		pl := f.place(t, tx)
		pl.Loc = newYork
		s, err := roster.Build(pl, day.Format(time.DateOnly), allDay, f.ann, "")
		if err != nil {
			return err
		}
		t.Run("AC-57/the day's shift lasts 24 hours, past the next midnight", func(t *testing.T) {
			added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
			if err != nil {
				t.Fatalf("Add a 24-hour shift on %s in New York = %v", day.Format(time.DateOnly), err)
			}
			if got := added[0].EndsAt.Sub(added[0].StartsAt); got != 24*time.Hour {
				t.Errorf("stored length = %v, want 24h", got)
			}
		})
		t.Run("AC-57/a second longer is refused", func(t *testing.T) {
			longer := s
			longer.EndsAt = s.StartsAt.Add(24*time.Hour + time.Second)
			if _, err := roster.Add(ctx, tx, r, []roster.NewShift{longer}); !errors.Is(err, shifttype.ErrInvalidLength) {
				t.Errorf("Add a shift of 24 hours and a second = %v, want ErrInvalidLength", err)
			}
		})
		return nil
	})
}

// Dates are read the same whatever the session's DateStyle.
func TestDatesAreReadWhateverTheDateStyle(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	f = f.thisMonth(mustLoc(t, f.org.TimeZone))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL DateStyle = 'German, DMY'"); err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		if r.Month != f.month {
			t.Errorf("roster month = %v, want %v", r.Month, f.month)
		}
		if _, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.morning, 2)}); err != nil {
			return err
		}
		shifts, err := roster.Shifts(ctx, tx, r.ID)
		if err != nil || len(shifts) != 1 || shifts[0].Date != f.month.Date(2) {
			t.Errorf("Shifts = %+v, %v; want one on %s", shifts, err, f.month.Date(2))
		}
		return nil
	})
}

// AC-14: a Draft is published once; publishing it again changes nothing.
func TestAC14PublishPublishesADraftOnce(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		published, done, err := roster.Publish(ctx, tx, r.ID)
		if err != nil || !done || published.Status != roster.StatusPublished || published.Revision != r.Revision+1 || published.PublishedAt.IsZero() {
			t.Errorf("Publish = %+v, %v, %v", published, done, err)
		}
		again, done, err := roster.Publish(ctx, tx, strings.ToUpper(r.ID))
		if err != nil || done || again.ID != published.ID || again.Revision != published.Revision || !again.PublishedAt.Equal(published.PublishedAt) {
			t.Errorf("Publish again = %+v, %v, %v; want it as it was", again, done, err)
		}
		if _, _, err := roster.Publish(ctx, tx, f.ward.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Publish of no roster = %v, want ErrNotFound", err)
		}
		if _, _, err := roster.Publish(ctx, tx, "not-a-uuid"); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Publish of a malformed ID = %v, want ErrNotFound", err)
		}
		return nil
	})
}
