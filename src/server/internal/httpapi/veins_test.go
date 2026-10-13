package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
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

// unitShifts returns the shifts of c's units on day day of the month.
func (r rostered) unitShifts(t *testing.T, c *client, day int) veinsBody {
	t.Helper()
	return decodeBody[veinsBody](t, c.mustDo(http.MethodGet, "/api/v1/unit-shifts?date="+r.month.Date(day), nil, http.StatusOK))
}

// AC-20: a day's shifts of the person's units, home and secondary, from
// published rosters, each with its holder or none, and its status.
func TestAC20ADaysShiftsOfThePersonsUnits(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	annMorning := r.addShift(t, r.ann, r.morning, 2)
	catNight := r.addShift(t, r.cat, r.night, 2)
	r.addShift(t, r.ann, r.morning, 3)
	ann, dee := r.signedIn(t, r.ann), r.signedIn(t, r.dee)

	t.Run("AC-20/a Draft lists nothing", func(t *testing.T) {
		if got := r.unitShifts(t, ann, 2); len(got.Shifts) != 0 {
			t.Errorf("before publishing = %+v", got.Shifts)
		}
	})
	r.publish(t)

	t.Run("AC-20/the day's shifts of the unit, by start, with their holders", func(t *testing.T) {
		got := r.unitShifts(t, ann, 2)
		if len(got.Shifts) != 2 || got.Shifts[0].ID != annMorning.ID || got.Shifts[1].ID != catNight.ID {
			t.Fatalf("shifts = %+v, want Ann's morning, then Cat's night", got.Shifts)
		}
		if n := got.Shifts[1]; n.Holder == nil || n.Holder.Name != "Cat" || n.UnitID != r.ward.ID || n.Status != veinRostered {
			t.Errorf("night = %+v", n)
		}
	})

	t.Run("AC-20/a unit the person is not a member of is not theirs", func(t *testing.T) {
		if got := r.unitShifts(t, dee, 2); len(got.Shifts) != 0 {
			t.Errorf("Dee, of Surgery, sees %+v", got.Shifts)
		}
		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
			return people.AddSecondary(context.Background(), tx, r.dee.ID, r.ward.ID)
		})
		if got := r.unitShifts(t, dee, 2); len(got.Shifts) != 2 {
			t.Errorf("Dee, now a secondary member of Ward 5A, sees %+v", got.Shifts)
		}
	})

	t.Run("AC-20/a traded shift and a vacancy say so", func(t *testing.T) {
		// Trades and vacancies are Plan 8's; the rows are set as they will
		// leave them.
		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
			ctx := context.Background()
			if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = $2, traded_at = now() WHERE id = $1", annMorning.ID, r.dee.ID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", catNight.ID)
			return err
		})
		got := r.unitShifts(t, ann, 2)
		if len(got.Shifts) != 2 {
			t.Fatalf("shifts = %+v", got.Shifts)
		}
		if s := got.Shifts[0]; s.Status != veinTraded || s.Holder == nil || s.Holder.Name != "Dee" {
			t.Errorf("traded = %+v", s)
		}
		if s := got.Shifts[1]; s.Status != veinVacancy || s.Holder != nil {
			t.Errorf("vacancy = %+v", s)
		}
	})

	t.Run("AC-20/a bad date is refused", func(t *testing.T) {
		for _, q := range []string{"", "?date=2026-11-31", "?date=2100-01-01"} {
			expectError(t, ann.do(http.MethodGet, "/api/v1/unit-shifts"+q, nil), http.StatusUnprocessableEntity, "date_invalid")
		}
	})
}

// AC-21: one shift, with where and when it is, its track and minimum rank,
// its holder and status, and its history, to whoever may see it.
func TestAC21AShiftWithItsHistory(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	morning := r.addShift(t, r.ann, r.morning, 2)
	r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+morning.ID,
		map[string]string{"date": r.month.Date(4), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID}, http.StatusOK)
	ann, cat, dee := r.signedIn(t, r.ann), r.signedIn(t, r.cat), r.signedIn(t, r.dee)
	path := "/api/v1/shifts/" + morning.ID

	t.Run("AC-21/a Draft's shift is its Roster Managers' alone", func(t *testing.T) {
		expectError(t, ann.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
		got := decodeBody[veinDetailBody](t, r.manager.mustDo(http.MethodGet, path, nil, http.StatusOK))
		if got.RosterStatus != "draft" || len(got.History) != 2 {
			t.Errorf("the manager's view = %+v", got)
		}
	})
	r.publish(t)

	t.Run("AC-21/the shift's unit, date, type, times, track, minimum rank, holder and status", func(t *testing.T) {
		got := decodeBody[veinDetailBody](t, ann.mustDo(http.MethodGet, path, nil, http.StatusOK))
		if got.ID != morning.ID || got.UnitID != r.ward.ID || got.Date != r.month.Date(4) || got.ShiftTypeID != r.morning.ID ||
			got.TrackID != r.track.ID || got.MinRankID != r.ann.RankID || got.Holder == nil || got.Holder.Name != "Ann" ||
			got.Status != veinRostered || got.RosterStatus != "published" || got.TimeZone != "Asia/Bangkok" {
			t.Errorf("detail = %+v", got)
		}
		if s := got.StartsAt.Format(time.RFC3339); s != r.month.Date(4)+"T08:00:00+07:00" {
			t.Errorf("startsAt = %s", s)
		}
	})

	t.Run("AC-21/its history, oldest first, with who did what", func(t *testing.T) {
		got := decodeBody[veinDetailBody](t, ann.mustDo(http.MethodGet, path, nil, http.StatusOK)).History
		if len(got) != 3 || got[0].Action != "shift.created" || got[1].Action != "shift.updated" || got[2].Action != "roster.published" {
			t.Fatalf("history = %+v", got)
		}
		for _, h := range got {
			if h.Actor != "Rosa" || h.At.Format("-07:00") != "+07:00" {
				t.Errorf("event %+v: want Rosa, in Bangkok's offset", h)
			}
		}
		created := got[0].Changes
		if len(created) != 4 || created[0] != (changeBody{Field: "date", To: r.month.Date(2)}) ||
			created[1] != (changeBody{Field: "shiftType", To: r.morning.ID}) || created[2] != (changeBody{Field: "holder", To: "Ann"}) ||
			created[3] != (changeBody{Field: "minRank", To: r.ann.RankID}) {
			t.Errorf("created = %+v", created)
		}
		if moved := got[1].Changes; len(moved) != 1 || moved[0] != (changeBody{Field: "date", From: r.month.Date(2), To: r.month.Date(4)}) {
			t.Errorf("updated = %+v, want the date alone", moved)
		}
		if len(got[2].Changes) != 0 {
			t.Errorf("published = %+v, want no changes", got[2].Changes)
		}
	})

	t.Run("AC-21/a member of the unit sees it; one of another unit does not", func(t *testing.T) {
		cat.mustDo(http.MethodGet, path, nil, http.StatusOK)
		r.admin.mustDo(http.MethodGet, path, nil, http.StatusOK)
		expectError(t, dee.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
	})

	t.Run("AC-21/a shift traded to someone of another unit is theirs to see", func(t *testing.T) {
		testdb.InOrg(t, pool, r.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), "UPDATE shifts SET holder_id = $2, traded_at = now() WHERE id = $1",
				morning.ID, r.dee.ID)
			return err
		})
		got := decodeBody[veinDetailBody](t, dee.mustDo(http.MethodGet, path, nil, http.StatusOK))
		if got.Status != veinTraded || got.Holder == nil || got.Holder.Name != "Dee" {
			t.Errorf("traded = %+v", got)
		}
	})

	t.Run("AC-58/another organisation's shift, or no shift, is not found", func(t *testing.T) {
		other := newOrgFixture(t, pool, nil)
		stranger := other.signedIn(t, other.addPerson(t, "Z0001", "Zed", other.ward.ID))
		expectError(t, stranger.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
		expectError(t, ann.do(http.MethodGet, "/api/v1/shifts/nothing", nil), http.StatusNotFound, "not_found")
		expectError(t, ann.do(http.MethodGet, "/api/v1/shifts/"+r.ward.ID, nil), http.StatusNotFound, "not_found")
	})
}
