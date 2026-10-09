package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// publish publishes Ward 5A's roster for the month as the manager.
func (r rostered) publish(t *testing.T) {
	t.Helper()
	b := r.getRoster(t, r.manager)
	r.manager.mustDo(http.MethodPost, "/api/v1/rosters/"+b.ID+"/publish", map[string]int{"revision": b.Revision}, http.StatusOK)
}

// myShifts returns c's own shifts dated from day from to day to of the
// month.
func (r rostered) myShifts(t *testing.T, c *client, from, to int) veinsBody {
	t.Helper()
	return decodeBody[veinsBody](t, c.mustDo(http.MethodGet,
		"/api/v1/my-shifts?from="+r.month.Date(from)+"&to="+r.month.Date(to), nil, http.StatusOK))
}

// AC-18 and AC-19: a person's own shifts, from published rosters, within a
// range of dates, with their times in the organisation's time zone.
func TestAC18APersonListsTheirOwnPublishedShifts(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	night := r.addShift(t, r.ann, r.night, 3)
	morning := r.addShift(t, r.ann, r.morning, 2)
	r.addShift(t, r.cat, r.morning, 2)
	ann := r.signedIn(t, r.ann)

	t.Run("AC-18/a Draft lists nothing, not even the person's own shifts", func(t *testing.T) {
		if got := r.myShifts(t, ann, 1, 7); len(got.Shifts) != 0 || got.TimeZone != "Asia/Bangkok" {
			t.Errorf("before publishing = %+v", got)
		}
	})
	r.publish(t)

	t.Run("AC-18/the person's shifts of the range, by start, in the organisation's zone", func(t *testing.T) {
		got := r.myShifts(t, ann, 1, 7)
		if len(got.Shifts) != 2 || got.Shifts[0].ID != morning.ID || got.Shifts[1].ID != night.ID {
			t.Fatalf("shifts = %+v, want the morning, then the night", got.Shifts)
		}
		m := got.Shifts[0]
		if m.UnitID != r.ward.ID || m.Date != r.month.Date(2) || m.ShiftTypeID != r.morning.ID || m.TrackID != r.track.ID ||
			m.MinRankID != r.ann.RankID || m.Status != veinRostered || m.Holder == nil || m.Holder.ID != r.ann.ID ||
			m.Holder.Name != "Ann" {
			t.Errorf("morning = %+v", m)
		}
		if got := m.StartsAt.Format(time.RFC3339); got != r.month.Date(2)+"T08:00:00+07:00" {
			t.Errorf("startsAt = %s, want 08:00 in Bangkok", got)
		}
		if got := got.Shifts[1].EndsAt.Format(time.RFC3339); got != r.month.Date(4)+"T08:00:00+07:00" {
			t.Errorf("the night ends %s, want 08:00 the next day", got)
		}
	})

	t.Run("AC-19/only the range's dates, and only the caller's own", func(t *testing.T) {
		if got := r.myShifts(t, ann, 3, 3); len(got.Shifts) != 1 || got.Shifts[0].ID != night.ID {
			t.Errorf("the 3rd = %+v, want the night only", got.Shifts)
		}
		cat := r.signedIn(t, r.cat)
		if got := r.myShifts(t, cat, 1, 7); len(got.Shifts) != 1 || got.Shifts[0].Holder.Name != "Cat" {
			t.Errorf("Cat's = %+v, want her morning only", got.Shifts)
		}
	})

	t.Run("AC-19/a bad date or range is refused", func(t *testing.T) {
		for _, c := range []struct{ query, code string }{
			{"from=" + r.month.Date(2) + "&to=" + r.month.Date(1), "range_invalid"},
			{"from=2026-11-01&to=2026-12-13", "range_invalid"},
			{"from=2026-11-01", "date_invalid"},
			{"from=2026-11-01&to=2026-11-31", "date_invalid"},
			{"from=yesterday&to=2026-11-01", "date_invalid"},
		} {
			e := expectError(t, ann.do(http.MethodGet, "/api/v1/my-shifts?"+c.query, nil), http.StatusUnprocessableEntity, c.code)
			if c.code == "range_invalid" && e.Params["maxDays"] != float64(42) {
				t.Errorf("%s: params = %v, want maxDays 42", c.query, e.Params)
			}
		}
	})

	t.Run("AC-58/without a session, no shifts", func(t *testing.T) {
		expectError(t, r.client(t).do(http.MethodGet, "/api/v1/my-shifts?from=2026-11-01&to=2026-11-07", nil),
			http.StatusUnauthorized, "no_session")
	})
}
