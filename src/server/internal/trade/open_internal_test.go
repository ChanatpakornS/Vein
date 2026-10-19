package trade

import (
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// listedAt is a listed shift id from start for hours.
func listedAt(id string, start time.Time, hours int) roster.Listed {
	return roster.Listed{Shift: roster.Shift{ID: id, StartsAt: start, EndsAt: start.Add(time.Duration(hours) * time.Hour)}}
}

// The schedule window Open for me reads spans every shift whatever order
// they come in, so it does not rest on how ListedIn sorts them.
func TestOpenWindowSpansEveryShiftInAnyOrder(t *testing.T) {
	day := time.Date(2026, 11, 10, 7, 0, 0, 0, time.UTC)
	shifts := []roster.Listed{
		listedAt("b", day.Add(48*time.Hour), 8),
		listedAt("a", day, 12),
		listedAt("c", day.Add(24*time.Hour), 40),
	}
	first, last := openWindow(shifts)
	if !first.Equal(day) {
		t.Errorf("first = %v; want %v", first, day)
	}
	if want := day.Add(64 * time.Hour); !last.Equal(want) {
		t.Errorf("last = %v; want %v", last, want)
	}
}

// Each shift Open for me lists is paired with its listing; a shift with
// none is an error naming it, not a listing with an empty ID.
func TestOpenListingsPairEachShiftWithItsListing(t *testing.T) {
	day := time.Date(2026, 11, 10, 7, 0, 0, 0, time.UTC)
	byShift := map[string]Listing{"a": {ID: "la", ShiftID: "A"}, "b": {ID: "lb", ShiftID: "b"}}
	t.Run("every shift has a listing", func(t *testing.T) {
		got, err := listingsOf([]roster.Listed{listedAt("b", day, 8), listedAt("A", day, 8)}, byShift)
		if err != nil {
			t.Fatalf("listingsOf: %v", err)
		}
		if len(got) != 2 || got[0].ID != "lb" || got[1].ID != "la" {
			t.Errorf("listingsOf = %+v; want lb, la", got)
		}
	})
	t.Run("a shift without one is an error naming it", func(t *testing.T) {
		got, err := listingsOf([]roster.Listed{listedAt("a", day, 8), listedAt("gone", day, 8)}, byShift)
		if err == nil || !strings.Contains(err.Error(), "gone") || got != nil {
			t.Errorf("listingsOf = %+v, %v; want an error naming gone", got, err)
		}
	})
}
