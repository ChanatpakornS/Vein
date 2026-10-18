package roster_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// at is day day of a fixed month at hour in Bangkok, for hours hours.
// PlanImport reads no clock, so the month never goes stale.
func at(t *testing.T, day, hour, hours int) (time.Time, time.Time) {
	t.Helper()
	start := time.Date(2026, time.November, day, hour, 0, 0, 0, mustLoc(t, "Asia/Bangkok"))
	return start, start.Add(time.Duration(hours) * time.Hour)
}

func wantedShift(t *testing.T, holder, typeID string, day, hour int) roster.NewShift {
	t.Helper()
	start, end := at(t, day, hour, 8)
	return roster.NewShift{Date: start.Format(time.DateOnly), TypeID: typeID, TrackID: "nursing", MinRankID: "rn",
		HolderID: holder, StartsAt: start, EndsAt: end}
}

func storedShift(t *testing.T, id, holder, typeID string, day, hour int) roster.Shift {
	t.Helper()
	w := wantedShift(t, holder, typeID, day, hour)
	return roster.Shift{ID: id, RosterID: "r1", UnitID: "ward-5a", Date: w.Date, TypeID: w.TypeID, TrackID: w.TrackID,
		MinRankID: w.MinRankID, HolderID: holder, RosteredHolderID: holder, StartsAt: w.StartsAt, EndsAt: w.EndsAt}
}

// AC-13: an import keeps the shifts the roster has, adds the new ones,
// removes the ones the file no longer names, and leaves out overlaps.
func TestAC13PlanImportMakesTheRosterTheFile(t *testing.T) {
	current := []roster.Shift{
		storedShift(t, "s1", "ann", "morning", 1, 8),
		storedShift(t, "s2", "ann", "morning", 2, 8),
		storedShift(t, "s3", "ben", "night", 1, 0),
	}
	wanted := []roster.NewShift{
		wantedShift(t, "ann", "morning", 1, 8),  // 0: kept
		wantedShift(t, "ann", "evening", 2, 16), // 1: added
		wantedShift(t, "ann", "early", 1, 7),    // 2: overlaps the kept morning
		wantedShift(t, "ben", "evening", 3, 16), // 3: overlaps Ben's shift in another roster
		wantedShift(t, "ben", "morning", 4, 8),  // 4: added
		wantedShift(t, "ben", "early", 4, 7),    // 5: overlaps the earlier line
	}
	elsewhere := storedShift(t, "o1", "ben", "x", 3, 20)
	elsewhere.RosterID = "r2"
	got := roster.PlanImport(current, wanted, []roster.Shift{elsewhere}, nil)
	want := roster.Import{Add: []int{1, 4}, Kept: 1, Remove: []roster.Shift{current[1], current[2]}, Overlaps: []int{2, 3, 5}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
	}
	t.Run("AC-13/a file the roster already is changes nothing", func(t *testing.T) {
		again := roster.PlanImport(current[:1], wanted[:1], nil, nil)
		if !reflect.DeepEqual(again, roster.Import{Kept: 1}) {
			t.Errorf("PlanImport = %+v, want one kept", again)
		}
	})
	t.Run("AC-13/a code repeated in one cell is one shift and an overlap", func(t *testing.T) {
		twice := []roster.NewShift{wantedShift(t, "ann", "morning", 5, 8), wantedShift(t, "ann", "morning", 5, 8)}
		got := roster.PlanImport(nil, twice, nil, nil)
		if !reflect.DeepEqual(got, roster.Import{Add: []int{0}, Overlaps: []int{1}}) {
			t.Errorf("PlanImport of a new day = %+v", got)
		}
		got = roster.PlanImport(current[:1], []roster.NewShift{wanted[0], wanted[0]}, nil, nil)
		if !reflect.DeepEqual(got, roster.Import{Kept: 1, Overlaps: []int{1}}) {
			t.Errorf("PlanImport of a kept day = %+v", got)
		}
	})
	t.Run("AC-13/IDs compare in any case", func(t *testing.T) {
		upper := wanted[0]
		upper.TypeID, upper.HolderID = "MORNING", "ANN"
		if got := roster.PlanImport(current[:1], []roster.NewShift{upper}, nil, nil); !reflect.DeepEqual(got, roster.Import{Kept: 1}) {
			t.Errorf("PlanImport = %+v, want one kept", got)
		}
	})
}

// AC-16: a traded shift and a vacancy are never removed or changed by an
// import; a file that would is flagged, and the shift's new holder stays
// busy at its time.
func TestAC16PlanImportNeverOverwritesATradedShift(t *testing.T) {
	traded := storedShift(t, "s1", "cat", "morning", 1, 8)
	traded.RosteredHolderID, traded.Traded = "ann", true
	vacancy := storedShift(t, "s2", "", "night", 2, 0)
	vacancy.RosteredHolderID = "ben"
	current := []roster.Shift{traded, vacancy}
	t.Run("AC-16/the file still gives the shift to its rostered holder", func(t *testing.T) {
		got := roster.PlanImport(current, []roster.NewShift{wantedShift(t, "ann", "morning", 1, 8)}, nil, nil)
		want := roster.Import{Kept: 1, Protected: []roster.Shift{vacancy}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
	t.Run("AC-16/the file moves or drops the shift", func(t *testing.T) {
		got := roster.PlanImport(current, []roster.NewShift{
			wantedShift(t, "ann", "evening", 1, 16),
			wantedShift(t, "cat", "early", 1, 7), // the taker is busy with the traded shift
		}, nil, nil)
		want := roster.Import{Add: []int{0}, Overlaps: []int{1}, Protected: []roster.Shift{traded, vacancy}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
	t.Run("AC-16/protected and plain shifts", func(t *testing.T) {
		plain := storedShift(t, "s3", "ann", "morning", 3, 8)
		for _, c := range []struct {
			s    roster.Shift
			want bool
		}{{traded, true}, {vacancy, true}, {plain, false}} {
			if got := c.s.Protected(); got != c.want {
				t.Errorf("%s Protected = %v, want %v", c.s.ID, got, c.want)
			}
		}
	})
}

// AC-63: a shift a trade decision records changing hands is protected
// even when its holder is back with its rostered holder, as migration 0023
// refuses to delete it.
func TestAC63PlanImportKeepsAShiftThatChangedHands(t *testing.T) {
	back := storedShift(t, "s1", "ann", "morning", 1, 8)
	back.RosteredHolderID, back.ChangedHands = "ann", true
	if !back.Protected() {
		t.Errorf("AC-63: Protected = false, want true")
	}
	got := roster.PlanImport([]roster.Shift{back}, nil, nil, nil)
	if want := (roster.Import{Protected: []roster.Shift{back}}); !reflect.DeepEqual(got, want) {
		t.Errorf("AC-63: PlanImport = %+v,\nwant %+v", got, want)
	}
}

// AC-13: a row or a cell of the file with a problem is left out, not read
// as empty, so the shifts it covers stay as they are.
func TestAC13PlanImportLeavesTheShiftsOfAProblemRowOrCellAlone(t *testing.T) {
	current := []roster.Shift{
		storedShift(t, "s1", "ann", "morning", 1, 8),
		storedShift(t, "s2", "ann", "morning", 2, 8),
		storedShift(t, "s3", "ben", "night", 1, 0),
		storedShift(t, "s4", "ben", "night", 5, 0),
	}
	t.Run("AC-13/a problem row holds the whole month", func(t *testing.T) {
		got := roster.PlanImport(current, nil, nil, []roster.Hold{{HolderID: "BEN"}})
		want := roster.Import{Remove: current[:2], Held: current[2:]}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
	t.Run("AC-13/a problem cell holds that day alone", func(t *testing.T) {
		date := current[1].Date
		got := roster.PlanImport(current, nil, nil, []roster.Hold{{HolderID: "ann", Date: date}})
		want := roster.Import{Remove: []roster.Shift{current[0], current[2], current[3]}, Held: []roster.Shift{current[1]}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
	t.Run("AC-13/a held shift keeps its holder busy", func(t *testing.T) {
		early := wantedShift(t, "ann", "early", 2, 7)
		got := roster.PlanImport(current[:2], []roster.NewShift{early}, nil, []roster.Hold{{HolderID: "ann", Date: early.Date}})
		want := roster.Import{Overlaps: []int{0}, Remove: current[:1], Held: current[1:2]}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
	t.Run("AC-13/a cell left out as an overlap holds that day too", func(t *testing.T) {
		// Ann's evening on day 2 overlaps her shift in another roster, so
		// her morning that day stays rather than go with nothing in its
		// place; Ben's night on day 1 is moved to day 3 as the file says.
		evening := wantedShift(t, "ann", "evening", 2, 16)
		elsewhere := storedShift(t, "o1", "ann", "x", 2, 18)
		elsewhere.RosterID = "r2"
		moved := wantedShift(t, "ben", "night", 3, 0)
		got := roster.PlanImport(current[:3], []roster.NewShift{wantedShift(t, "ann", "morning", 1, 8), evening, moved},
			[]roster.Shift{elsewhere}, nil)
		want := roster.Import{Add: []int{2}, Kept: 1, Overlaps: []int{1}, Remove: current[2:3], Held: current[1:2]}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
	t.Run("AC-13/a held shift can leave out another of the file, and hold its day", func(t *testing.T) {
		// Ann's day-2 evening overlaps elsewhere, which holds her day-2
		// morning; the file's day-1 night, which runs into day 2's
		// morning, then overlaps it, and holds her day-1 morning.
		evening := wantedShift(t, "ann", "evening", 2, 16)
		elsewhere := storedShift(t, "o1", "ann", "x", 2, 18)
		elsewhere.RosterID = "r2"
		late := wantedShift(t, "ann", "late", 1, 22) // 22:00 to 06:00 is clear of nothing held yet
		late.EndsAt = late.EndsAt.Add(4 * time.Hour) // now to 10:00 on day 2
		got := roster.PlanImport(current[:2], []roster.NewShift{evening, late}, []roster.Shift{elsewhere}, nil)
		want := roster.Import{Overlaps: []int{0, 1}, Held: current[:2]}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
}
