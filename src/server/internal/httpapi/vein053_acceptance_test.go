package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa053Add adds p's shift of type st on date to unit unitID's roster for
// month m, as c, and returns it.
func qa053Add(t *testing.T, c *client, unitID string, m roster.Month, p people.Person, st shifttype.Type, date string) shiftBody {
	t.Helper()
	return decodeBody[shiftBody](t, c.mustDo(http.MethodPost, "/api/v1/units/"+unitID+"/rosters/"+m.String()+"/shifts",
		map[string]string{"date": date, "shiftTypeId": st.ID, "holderId": p.ID}, http.StatusCreated))
}

// qa053Publish publishes unit unitID's roster for month m as c.
func qa053Publish(t *testing.T, c *client, unitID string, m roster.Month) {
	t.Helper()
	b := decodeBody[rosterBody](t, c.mustDo(http.MethodGet, "/api/v1/units/"+unitID+"/rosters/"+m.String(), nil, http.StatusOK))
	c.mustDo(http.MethodPost, "/api/v1/rosters/"+b.ID+"/publish", map[string]int{"revision": b.Revision}, http.StatusOK)
}

// qa053List returns c's own shifts from from to to.
func qa053List(t *testing.T, c *client, from, to string) veinsBody {
	t.Helper()
	return decodeBody[veinsBody](t, c.mustDo(http.MethodGet, "/api/v1/my-shifts?from="+from+"&to="+to, nil, http.StatusOK))
}

func qa053IDs(b veinsBody) []string {
	out := make([]string, 0, len(b.Shifts))
	for _, s := range b.Shifts {
		out = append(out, s.ID)
	}
	return out
}

// AC-58: my-shifts lists only the caller's organisation's shifts, and a
// session of one organisation reads nothing at another.
func TestAC58MyShiftsStayInTheCallersOrganisation(t *testing.T) {
	pool := testdb.New(t)
	a := setUpRostered(t, newOrgFixture(t, pool, nil))
	b := setUpRostered(t, newOrgFixture(t, pool, nil))
	mine := a.addShift(t, a.ann, a.morning, 3)
	a.publish(t)
	// Organisation B has a person with the same staff ID and name, with
	// published shifts on the same days.
	theirs := []string{b.addShift(t, b.ann, b.morning, 2).ID, b.addShift(t, b.ann, b.night, 3).ID}
	b.publish(t)
	ann := a.signedIn(t, a.ann)

	t.Run("AC-58/another organisation's shifts are not listed", func(t *testing.T) {
		got := qa053List(t, ann, a.month.Date(1), a.month.Date(30))
		if !slices.Equal(qa053IDs(got), []string{mine.ID}) {
			t.Errorf("A's Ann's shifts = %v, want only %s (B's are %v)", qa053IDs(got), mine.ID, theirs)
		}
	})
	t.Run("AC-58/the other organisation's person sees only their own", func(t *testing.T) {
		bAnn := b.signedIn(t, b.ann)
		got := qa053List(t, bAnn, b.month.Date(1), b.month.Date(30))
		if !slices.Equal(qa053IDs(got), theirs) {
			t.Errorf("B's Ann's shifts = %v, want %v", qa053IDs(got), theirs)
		}
	})
	t.Run("AC-58/a session of organisation A lists nothing at organisation B", func(t *testing.T) {
		c := a.signedIn(t, a.ann)
		c.host = b.host
		expectError(t, c.do(http.MethodGet, "/api/v1/my-shifts?from="+b.month.Date(1)+"&to="+b.month.Date(7), nil),
			http.StatusUnauthorized, "no_session")
	})
}

// AC-18, AC-19 and AC-57: times come in the organisation's own zone, not a
// fixed Bangkok one, and a night is listed on the day it starts (D2).
func TestAC18MyShiftsAreInTheOrganisationsTimeZone(t *testing.T) {
	f := newOrgFixture(t, testdb.New(t), nil)
	if _, err := testdb.Admin(t).Exec(context.Background(), "UPDATE orgs SET time_zone = 'Asia/Tokyo' WHERE id = $1", f.org.ID); err != nil {
		t.Fatal(err)
	}
	r := setUpRostered(t, f)
	morning := r.addShift(t, r.ann, r.morning, 2)
	night := r.addShift(t, r.ann, r.night, 3)
	r.publish(t)
	ann := r.signedIn(t, r.ann)

	t.Run("AC-18/the zone and offsets are the organisation's", func(t *testing.T) {
		got := qa053List(t, ann, r.month.Date(1), r.month.Date(7))
		if got.TimeZone != "Asia/Tokyo" {
			t.Errorf("timeZone = %q, want Asia/Tokyo", got.TimeZone)
		}
		if !slices.Equal(qa053IDs(got), []string{morning.ID, night.ID}) {
			t.Fatalf("shifts = %v, want the morning, then the night", qa053IDs(got))
		}
		if s := got.Shifts[0].StartsAt.Format(time.RFC3339); s != r.month.Date(2)+"T08:00:00+09:00" {
			t.Errorf("morning starts %s, want 08:00 in Tokyo", s)
		}
		if s := got.Shifts[1].StartsAt.Format(time.RFC3339); s != r.month.Date(3)+"T20:00:00+09:00" {
			t.Errorf("night starts %s, want 20:00 in Tokyo", s)
		}
		if s := got.Shifts[1].EndsAt.Format(time.RFC3339); s != r.month.Date(4)+"T08:00:00+09:00" {
			t.Errorf("night ends %s, want 08:00 the next day in Tokyo", s)
		}
	})
	t.Run("AC-19/a night is on the day it starts, not the day it ends", func(t *testing.T) {
		if got := qa053List(t, ann, r.month.Date(4), r.month.Date(4)); len(got.Shifts) != 0 {
			t.Errorf("the 4th = %v, want nothing", qa053IDs(got))
		}
		if got := qa053List(t, ann, r.month.Date(3), r.month.Date(3)); !slices.Equal(qa053IDs(got), []string{night.ID}) {
			t.Errorf("the 3rd = %v, want the night", qa053IDs(got))
		}
	})
}

// AC-19: the range's limits at their exact edges.
func TestAC19MyShiftsRangeEdges(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	next := r.month.Next()
	first := r.addShift(t, r.ann, r.morning, 1)
	// The 42nd day from the 1st of a 30-day month is the 12th of the next.
	last := qa053Add(t, r.manager, r.ward.ID, next, r.ann, r.morning, next.Date(12))
	beyond := qa053Add(t, r.manager, r.ward.ID, next, r.ann, r.morning, next.Date(13))
	r.publish(t)
	qa053Publish(t, r.manager, r.ward.ID, next)
	ann := r.signedIn(t, r.ann)
	if r.month.Days() != 30 {
		t.Fatalf("the fixture's month %s has %d days; this test assumes 30", r.month, r.month.Days())
	}

	t.Run("AC-19/exactly 42 days are listed, both ends included", func(t *testing.T) {
		got := qa053List(t, ann, r.month.Date(1), next.Date(12))
		if !slices.Equal(qa053IDs(got), []string{first.ID, last.ID}) {
			t.Errorf("42 days = %v, want %v (not %s)", qa053IDs(got), []string{first.ID, last.ID}, beyond.ID)
		}
	})
	t.Run("AC-19/a one-day range is listed", func(t *testing.T) {
		if got := qa053List(t, ann, next.Date(13), next.Date(13)); !slices.Equal(qa053IDs(got), []string{beyond.ID}) {
			t.Errorf("one day = %v, want %s", qa053IDs(got), beyond.ID)
		}
	})
	t.Run("AC-19/the furthest dates a roster may hold are accepted", func(t *testing.T) {
		for _, q := range [][2]string{{"2000-01-01", "2000-02-11"}, {"2099-11-20", "2099-12-31"}} {
			if got := qa053List(t, ann, q[0], q[1]); len(got.Shifts) != 0 {
				t.Errorf("%s..%s = %v, want none", q[0], q[1], qa053IDs(got))
			}
		}
	})
	t.Run("AC-19/43 days or an end before the start are range_invalid", func(t *testing.T) {
		for _, q := range [][2]string{
			{r.month.Date(1), next.Date(13)},
			{r.month.Date(2), r.month.Date(1)},
			{"2026-12-31", "2026-01-01"},
			{"2000-01-01", "2099-12-31"},
		} {
			e := expectError(t, ann.do(http.MethodGet, "/api/v1/my-shifts?from="+q[0]+"&to="+q[1], nil),
				http.StatusUnprocessableEntity, "range_invalid")
			if e.Params["maxDays"] != float64(42) {
				t.Errorf("%s..%s: params = %v, want maxDays 42", q[0], q[1], e.Params)
			}
		}
	})
	t.Run("AC-19/malformed or missing dates are date_invalid", func(t *testing.T) {
		for _, q := range []string{
			"",
			"to=2026-11-07",
			"from=&to=2026-11-07",
			"from=2026-11-1&to=2026-11-07",
			"from=2026/11/01&to=2026-11-07",
			"from=2026-11-01T00:00:00Z&to=2026-11-07",
			"from=2026-02-29&to=2026-03-01",
			"from=2026-13-01&to=2026-11-07",
			"from=1999-12-31&to=2000-01-01",
			"from=2099-12-31&to=2100-01-01",
			"from=2026-11-01&to=2026-11-07x",
			"from=%20" + "2026-11-01&to=2026-11-07",
		} {
			expectError(t, ann.do(http.MethodGet, "/api/v1/my-shifts?"+q, nil), http.StatusUnprocessableEntity, "date_invalid")
		}
	})
}

// AC-18: a person's shifts of every unit they hold one in, a unit's Draft
// left out while another unit's roster is published, and a status per D3.
func TestAC18MyShiftsCoverEveryUnitButNoDraft(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.admin.mustDo(http.MethodPost, "/api/v1/people/"+r.ann.ID+"/memberships", map[string]string{"unitId": r.surgery.ID}, http.StatusOK)
	ward := r.addShift(t, r.ann, r.night, 2)
	surgery := qa053Add(t, r.admin, r.surgery.ID, r.month, r.ann, r.morning, r.month.Date(1))
	r.publish(t)
	ann := r.signedIn(t, r.ann)

	t.Run("AC-18/another unit's Draft is left out", func(t *testing.T) {
		if got := qa053List(t, ann, r.month.Date(1), r.month.Date(7)); !slices.Equal(qa053IDs(got), []string{ward.ID}) {
			t.Errorf("shifts = %v, want only Ward 5A's %s", qa053IDs(got), ward.ID)
		}
	})
	qa053Publish(t, r.admin, r.surgery.ID, r.month)
	t.Run("AC-18/shifts of every unit, by start", func(t *testing.T) {
		got := qa053List(t, ann, r.month.Date(1), r.month.Date(7))
		if !slices.Equal(qa053IDs(got), []string{surgery.ID, ward.ID}) {
			t.Fatalf("shifts = %v, want Surgery's, then Ward 5A's", qa053IDs(got))
		}
		if got.Shifts[0].UnitID != r.surgery.ID || got.Shifts[1].UnitID != r.ward.ID {
			t.Errorf("units = %s, %s", got.Shifts[0].UnitID, got.Shifts[1].UnitID)
		}
	})
	t.Run("AC-18/a shift a trade gave the person is traded", func(t *testing.T) {
		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), "UPDATE shifts SET traded_at = now() WHERE id = $1", ward.ID)
			return err
		})
		got := qa053List(t, ann, r.month.Date(2), r.month.Date(2))
		if len(got.Shifts) != 1 || got.Shifts[0].Status != veinTraded || got.Shifts[0].Holder == nil ||
			got.Shifts[0].Holder.ID != r.ann.ID {
			t.Errorf("traded shift = %+v, want status traded, held by Ann", got.Shifts)
		}
	})
}
