package trade

import (
	"slices"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// AC-72: a queued listing sorts where the read that ordered the page put
// it, whatever the later read of its shift says, and one whose shift that
// read no longer finds is left out rather than shown with a zero shift and
// a zero key that would restart the next page from the top.
func TestAC72QueueKeysComeFromTheReadThatOrderedThem(t *testing.T) {
	day := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	routed := []candidate{
		{l: Listing{ID: "l1", ShiftID: "S1", Kind: KindRelease}, startsAt: day.Add(7 * time.Hour), takers: []string{"P1"}},
		{l: Listing{ID: "l2", ShiftID: "s2", Kind: KindVacancy}, startsAt: day.Add(8 * time.Hour)},
		{l: Listing{ID: "l3", ShiftID: "s3", Kind: KindVacancy}, startsAt: day.Add(9 * time.Hour)},
	}
	// The later read finds s1 moved and s3 gone.
	shifts := map[string]roster.Listed{
		"s1": listedAt("s1", day.Add(30*time.Hour), 8),
		"s2": listedAt("s2", day.Add(8*time.Hour), 8),
	}
	live := map[string]int{"l1": 1, "l2": 2}
	persons := map[string]people.Person{"p1": {ID: "p1", Name: "Cat"}}
	got := queuedOf(routed, shifts, live, persons)
	t.Run("AC-72/a listing whose shift is gone is left out", func(t *testing.T) {
		var ids []string
		for _, q := range got {
			ids = append(ids, q.Listing.ID)
		}
		if !slices.Equal(ids, []string{"l1", "l2"}) {
			t.Fatalf("queued = %v; want l1, l2", ids)
		}
	})
	t.Run("AC-72/each key is the ordering read's", func(t *testing.T) {
		for i, want := range []QueueKey{{StartsAt: day.Add(7 * time.Hour), ListingID: "l1"}, {StartsAt: day.Add(8 * time.Hour), ListingID: "l2"}} {
			if k := got[i].Key(); !k.StartsAt.Equal(want.StartsAt) || k.ListingID != want.ListingID {
				t.Errorf("key %d = %+v; want %+v", i, k, want)
			}
		}
	})
	t.Run("AC-72/each keeps its shift, requests and pick", func(t *testing.T) {
		if q := got[0]; q.Shift.ID != "s1" || q.Requests != 1 || q.Picked == nil || q.Picked.Name != "Cat" {
			t.Errorf("first = shift %q, %d requests, picked %+v; want s1, 1, Cat", q.Shift.ID, q.Requests, q.Picked)
		}
	})
}
