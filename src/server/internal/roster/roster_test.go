package roster_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

func mustLoc(t *testing.T, zone string) *time.Location {
	t.Helper()
	loc, err := roster.Location(zone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestMonthsAreParsedAndCounted(t *testing.T) {
	for _, c := range []struct {
		in   string
		days int
	}{{"2026-02", 28}, {"2028-02", 29}, {"2026-04", 30}, {"2026-12", 31}, {"2000-01", 31}, {"2099-12", 31}} {
		m, err := roster.ParseMonth(c.in)
		if err != nil || m.String() != c.in || m.Days() != c.days {
			t.Errorf("ParseMonth(%q) = %v (%d days), %v; want %d days", c.in, m, m.Days(), err, c.days)
		}
	}
	for _, bad := range []string{"", "2026-13", "2026-00", "2026-1", "1999-12", "2100-01", "26-11", "2026/11", "+026-11", "2026-+1"} {
		if _, err := roster.ParseMonth(bad); !errors.Is(err, roster.ErrInvalidMonth) {
			t.Errorf("ParseMonth(%q) = %v, want ErrInvalidMonth", bad, err)
		}
	}
	m, _ := roster.ParseMonth("2026-12")
	if m.Next().String() != "2027-01" || m.Prev().String() != "2026-11" || m.First() != "2026-12-01" || m.Date(31) != "2026-12-31" {
		t.Errorf("around 2026-12: next %v, prev %v, first %s", m.Next(), m.Prev(), m.First())
	}
	if d, err := m.Day("2026-12-09"); err != nil || d != 9 {
		t.Errorf("Day(2026-12-09) = %d, %v", d, err)
	}
	for _, bad := range []string{"2026-11-30", "2027-01-01", "2026-12-32", "9 December"} {
		if _, err := m.Day(bad); !errors.Is(err, roster.ErrInvalidDate) {
			t.Errorf("Day(%q) = %v, want ErrInvalidDate", bad, err)
		}
	}
}

// AC-57: a shift's times are its type's local start and length on its date
// in the organisation's time zone, crossing midnight where the type does.
func TestAC57ShiftTimesAreInTheOrganisationsTimeZone(t *testing.T) {
	bangkok := mustLoc(t, "Asia/Bangkok")
	night := shifttype.Type{Start: 20 * 60, Length: 12 * 60}
	start, end, err := roster.Times(bangkok, "2026-11-30", night)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-57/a night shift starts at 20:00 Bangkok time, 13:00 UTC", func(t *testing.T) {
		if want := time.Date(2026, 11, 30, 13, 0, 0, 0, time.UTC); !start.Equal(want) {
			t.Errorf("start = %v, want %v", start, want)
		}
	})
	t.Run("AC-57/and ends at 08:00 the next day, in the next month", func(t *testing.T) {
		local := end.In(bangkok)
		if local.Day() != 1 || local.Month() != time.December || local.Hour() != 8 {
			t.Errorf("end = %v, want 08:00 on 1 December in Bangkok", local)
		}
		if roster.MonthAt(end, bangkok).String() != "2026-12" || roster.MonthAt(start, bangkok).String() != "2026-11" {
			t.Errorf("months of start and end = %v, %v", roster.MonthAt(start, bangkok), roster.MonthAt(end, bangkok))
		}
	})
	t.Run("AC-57/the same type in another zone starts at another instant", func(t *testing.T) {
		other, _, err := roster.Times(mustLoc(t, "Europe/London"), "2026-11-30", night)
		if err != nil || other.Equal(start) {
			t.Errorf("London start = %v, %v; want an instant other than Bangkok's %v", other, err, start)
		}
	})
	t.Run("AC-57/across a clock change a shift lasts its length", func(t *testing.T) {
		// Europe/London goes back an hour at 02:00 on 25 October 2026.
		s, e, err := roster.Times(mustLoc(t, "Europe/London"), "2026-10-24", night)
		if err != nil || e.Sub(s) != 12*time.Hour || e.In(s.Location()).Hour() != 7 {
			t.Errorf("night across the change = %v to %v, %v; want 12 hours, ending 07:00 local", s, e, err)
		}
	})
	if _, err := roster.Location("Mars/Olympus"); !errors.Is(err, roster.ErrInvalidZone) {
		t.Errorf("Location(Mars/Olympus) = %v, want ErrInvalidZone", err)
	}
	for _, zone := range []string{"Local", "localtime", "posixrules"} {
		t.Run("AC-66/Location refuses "+zone+", a host file rather than an IANA zone", func(t *testing.T) {
			if _, err := roster.Location(zone); !errors.Is(err, roster.ErrInvalidZone) {
				t.Errorf("Location(%s) = %v, want ErrInvalidZone", zone, err)
			}
		})
	}
	if _, _, err := roster.Times(bangkok, "30/11/2026", night); !errors.Is(err, roster.ErrInvalidDate) {
		t.Errorf("Times with a bad date = %v, want ErrInvalidDate", err)
	}
}

func TestShiftsThatTouchDoNotOverlap(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 11, 1, h, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name         string
		a, b, c, d   int
		wantOverlaps bool
	}{
		{"back to back", 0, 8, 8, 16, false},
		{"one hour shared", 0, 8, 7, 15, true},
		{"one inside the other", 0, 12, 2, 4, true},
		{"apart", 0, 8, 9, 10, false},
	} {
		if got := roster.Overlap(at(c.a), at(c.b), at(c.c), at(c.d)); got != c.wantOverlaps {
			t.Errorf("%s: Overlap = %v", c.name, got)
		}
	}
}

// AC-13 and AC-15: a shift goes only to an active member of the roster's
// unit, of a type of their track that applies there; its track is the
// type's and its minimum rank defaults to the holder's rank.
func TestAC15BuildChecksTheHolderAndTheType(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "ward", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := roster.ParseMonth("2026-11")
	pl := roster.Place{Tree: tree, UnitID: "ward", Month: m, Loc: mustLoc(t, "Asia/Bangkok")}
	ann := people.Person{ID: "ann", TrackID: "nursing", RankID: "rn", Active: true, HomeUnitID: "ward"}
	morning := shifttype.Type{ID: "morning", Code: "ช", Start: 8 * 60, Length: 8 * 60, TrackID: "nursing", UnitID: "surgery"}

	s, err := roster.Build(pl, "2026-11-03", morning, ann, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-15/the track is the type's and the minimum rank the holder's", func(t *testing.T) {
		if s.TrackID != "nursing" || s.MinRankID != "rn" || s.HolderID != "ann" || s.TypeID != "morning" {
			t.Errorf("shift = %+v", s)
		}
	})
	t.Run("AC-15/a minimum rank given by hand is kept", func(t *testing.T) {
		s, err := roster.Build(pl, "2026-11-03", morning, ann, "pn")
		if err != nil || s.MinRankID != "pn" {
			t.Errorf("shift = %+v, %v; want minimum rank pn", s, err)
		}
	})
	t.Run("AC-57/the times are the type's on the date in Bangkok", func(t *testing.T) {
		if want := time.Date(2026, 11, 3, 1, 0, 0, 0, time.UTC); !s.StartsAt.Equal(want) || s.EndsAt.Sub(s.StartsAt) != 8*time.Hour {
			t.Errorf("times = %v to %v", s.StartsAt, s.EndsAt)
		}
	})
	secondary := ann
	secondary.HomeUnitID, secondary.SecondaryUnitIDs = "medicine", []string{"ward"}
	if _, err := roster.Build(pl, "2026-11-03", morning, secondary, ""); err != nil {
		t.Errorf("a secondary member = %v, want a shift", err)
	}
	for _, c := range []struct {
		name string
		date string
		typ  func(*shifttype.Type)
		who  func(*people.Person)
		want error
	}{
		{"AC-13/a date outside the month", "2026-12-01", nil, nil, roster.ErrInvalidDate},
		{"AC-13/someone who is not a member of the unit", "2026-11-03", nil, func(p *people.Person) { p.HomeUnitID = "medicine" }, roster.ErrNotMember},
		{"AC-13/someone switched off", "2026-11-03", nil, func(p *people.Person) { p.Active = false }, roster.ErrInactiveHolder},
		{"AC-15/a type of another track", "2026-11-03", func(st *shifttype.Type) { st.TrackID = "medicine" }, nil, roster.ErrWrongTrack},
		{"AC-13/a type of another unit", "2026-11-03", func(st *shifttype.Type) { st.UnitID = "medicine" }, nil, roster.ErrTypeNotAtUnit},
		{"AC-13/a type of a unit the tree does not have", "2026-11-03", func(st *shifttype.Type) { st.UnitID = "gone" }, nil, roster.ErrTypeNotAtUnit},
	} {
		t.Run(c.name, func(t *testing.T) {
			typ, who := morning, ann
			if c.typ != nil {
				c.typ(&typ)
			}
			if c.who != nil {
				c.who(&who)
			}
			if _, err := roster.Build(pl, c.date, typ, who, ""); !errors.Is(err, c.want) {
				t.Errorf("Build = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-13/a shift that shares a moment with the holder's other shift overlaps it", func(t *testing.T) {
		busy := []roster.Shift{{ID: "night", HolderID: "ann", StartsAt: s.StartsAt.Add(-4 * time.Hour), EndsAt: s.StartsAt.Add(time.Hour)}}
		if got, ok := roster.FirstOverlap(busy, s, ""); !ok || got.ID != "night" {
			t.Errorf("FirstOverlap = %+v, %v; want the night shift", got, ok)
		}
		if _, ok := roster.FirstOverlap(busy, s, "night"); ok {
			t.Error("FirstOverlap skipping the night shift found an overlap")
		}
		busy[0].HolderID = "cat"
		if _, ok := roster.FirstOverlap(busy, s, ""); ok {
			t.Error("another person's shift counted as an overlap")
		}
	})
	t.Run("AC-13/a busy time with no ID still overlaps when no shift is skipped", func(t *testing.T) {
		// An import checks a cell against the cells before it, which have no
		// ID yet; skipping by an empty ID would pass over every one of them.
		busy := []roster.Shift{{HolderID: "ann", StartsAt: s.StartsAt, EndsAt: s.EndsAt}}
		if _, ok := roster.FirstOverlap(busy, s, ""); !ok {
			t.Error("FirstOverlap passed over a busy time that has no ID")
		}
	})
}

// AC-13: IDs are UUIDs, which compare by value, so an ID written in upper
// case names the same shift, person and unit as in lower case.
func TestAC13IDsInUpperCaseNameTheSameShiftPersonAndUnit(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "ward", ParentID: "hospital", Name: "Ward 5A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := roster.MonthAt(time.Now(), time.UTC)
	pl := roster.Place{Tree: tree, UnitID: "WARD", Month: m, Loc: mustLoc(t, "Asia/Bangkok")}
	ann := people.Person{ID: "ann", TrackID: "nursing", RankID: "rn", Active: true, HomeUnitID: "ward"}
	morning := shifttype.Type{ID: "morning", Start: 8 * 60, Length: 8 * 60, TrackID: "nursing", UnitID: "hospital"}

	t.Run("AC-13/a roster unit in upper case is the member's unit and under the type's", func(t *testing.T) {
		if _, err := roster.Build(pl, m.Date(3), morning, ann, ""); err != nil {
			t.Errorf("Build at WARD = %v, want a shift", err)
		}
		secondary := ann
		secondary.HomeUnitID, secondary.SecondaryUnitIDs = "hospital", []string{"WARD"}
		if _, err := roster.Build(roster.Place{Tree: tree, UnitID: "ward", Month: m, Loc: pl.Loc}, m.Date(3), morning, secondary, ""); err != nil {
			t.Errorf("Build for a secondary member written WARD = %v, want a shift", err)
		}
	})
	t.Run("AC-13/a roster unit the tree does not have is an unknown unit", func(t *testing.T) {
		gone := pl
		gone.UnitID = "gone"
		if _, err := roster.Build(gone, m.Date(3), morning, ann, ""); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("Build at a unit the tree does not have = %v, want org.ErrUnknownUnit", err)
		}
		local := morning
		local.UnitID = ""
		if _, err := roster.Build(gone, m.Date(3), local, ann, ""); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("Build of an organisation-wide type at a unit the tree does not have = %v, want org.ErrUnknownUnit", err)
		}
	})
	s, err := roster.Build(pl, m.Date(3), morning, ann, "")
	if err != nil {
		t.Fatal(err)
	}
	busy := []roster.Shift{{ID: "a0b1c2d3-0000-4000-8000-00000000000a", HolderID: "ANN", StartsAt: s.StartsAt, EndsAt: s.EndsAt}}
	t.Run("AC-13/a holder written in upper case overlaps", func(t *testing.T) {
		if _, ok := roster.FirstOverlap(busy, s, ""); !ok {
			t.Error("FirstOverlap passed over the holder's shift written ANN")
		}
	})
	t.Run("AC-13/a shift skipped by its ID in upper case does not overlap itself", func(t *testing.T) {
		if got, ok := roster.FirstOverlap(busy, s, "A0B1C2D3-0000-4000-8000-00000000000A"); ok {
			t.Errorf("FirstOverlap skipping the shift in upper case = %+v, want none", got)
		}
	})
}
