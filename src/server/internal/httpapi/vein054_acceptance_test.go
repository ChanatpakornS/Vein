package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa054Day returns the shifts of c's units dated date.
func qa054Day(t *testing.T, c *client, date string) veinsBody {
	t.Helper()
	return decodeBody[veinsBody](t, c.mustDo(http.MethodGet, "/api/v1/unit-shifts?date="+date, nil, http.StatusOK))
}

// AC-58: unit-shifts lists only the caller's organisation's shifts, and a
// session of one organisation reads nothing at another.
func TestAC58UnitShiftsStayInTheCallersOrganisation(t *testing.T) {
	pool := testdb.New(t)
	a := setUpRostered(t, newOrgFixture(t, pool, nil))
	b := setUpRostered(t, newOrgFixture(t, pool, nil))
	mine := a.addShift(t, a.cat, a.morning, 2)
	a.publish(t)
	// Organisation B has the same people and units by name, with published
	// shifts on the same day.
	theirs := []string{b.addShift(t, b.ann, b.morning, 2).ID, b.addShift(t, b.cat, b.night, 2).ID}
	b.publish(t)
	ann := a.signedIn(t, a.ann)

	t.Run("AC-58/another organisation's shifts of the day are not listed", func(t *testing.T) {
		if got := qa054Day(t, ann, a.month.Date(2)); !slices.Equal(qa053IDs(got), []string{mine.ID}) {
			t.Errorf("A's Ann sees %v, want only %s (B's are %v)", qa053IDs(got), mine.ID, theirs)
		}
	})
	t.Run("AC-58/the other organisation's member sees only their own", func(t *testing.T) {
		if got := qa054Day(t, b.signedIn(t, b.ann), b.month.Date(2)); !slices.Equal(qa053IDs(got), theirs) {
			t.Errorf("B's Ann sees %v, want %v", qa053IDs(got), theirs)
		}
	})
	t.Run("AC-58/a session of organisation A lists nothing at organisation B", func(t *testing.T) {
		c := a.signedIn(t, a.ann)
		c.host = b.host
		expectError(t, c.do(http.MethodGet, "/api/v1/unit-shifts?date="+b.month.Date(2), nil), http.StatusUnauthorized, "no_session")
	})
	t.Run("AC-58/without a session, no shifts", func(t *testing.T) {
		expectError(t, a.client(t).do(http.MethodGet, "/api/v1/unit-shifts?date="+a.month.Date(2), nil),
			http.StatusUnauthorized, "no_session")
	})
}

// AC-20: the caller's home and secondary units are listed; a parent or a
// child unit is not, unless the caller is a member of it; a Draft of one of
// the caller's units is hidden while another is published.
func TestAC20UnitShiftsCoverOnlyTheCallersUnits(t *testing.T) {
	f := newOrgFixture(t, testdb.New(t), nil)
	var stepDown org.Unit
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		stepDown, err = org.AddUnit(context.Background(), tx, f.ward.ID, "Step-down Team")
		return err
	})
	r := setUpRostered(t, f)
	eve := f.addPerson(t, "N0009", "Eve", stepDown.ID)
	day := r.month.Date(2)
	wardNight := r.addShift(t, r.cat, r.night, 2)
	wardMorning := r.addShift(t, r.ann, r.morning, 2)
	surgery := qa053Add(t, r.admin, r.surgery.ID, r.month, r.dee, r.morning, day)
	child := qa053Add(t, r.admin, stepDown.ID, r.month, eve, r.morning, day)
	r.publish(t)
	r.admin.mustDo(http.MethodPost, "/api/v1/people/"+r.ann.ID+"/memberships", map[string]string{"unitId": r.surgery.ID}, http.StatusOK)
	ann, dee, ev := r.signedIn(t, r.ann), r.signedIn(t, r.dee), r.signedIn(t, eve)

	t.Run("AC-20/a secondary unit's Draft is hidden while the home unit's roster is published", func(t *testing.T) {
		if got := qa054Day(t, ann, day); !slices.Equal(qa053IDs(got), []string{wardMorning.ID, wardNight.ID}) {
			t.Errorf("Ann sees %v, want Ward 5A's only %v", qa053IDs(got), []string{wardMorning.ID, wardNight.ID})
		}
		if got := qa054Day(t, dee, day); len(got.Shifts) != 0 {
			t.Errorf("Dee, of Surgery whose roster is a Draft, sees %v", qa053IDs(got))
		}
	})
	qa053Publish(t, r.admin, r.surgery.ID, r.month)
	qa053Publish(t, r.admin, stepDown.ID, r.month)

	t.Run("AC-20/home and secondary units, by start then holder's name, no child unit", func(t *testing.T) {
		got := qa054Day(t, ann, day)
		// Ann's and Dee's mornings start together: Ann before Dee.
		want := []string{wardMorning.ID, surgery.ID, wardNight.ID}
		if !slices.Equal(qa053IDs(got), want) {
			t.Fatalf("Ann sees %v, want %v (not Step-down's %s)", qa053IDs(got), want, child.ID)
		}
		if got.Shifts[1].UnitID != r.surgery.ID || got.Shifts[1].Holder == nil || got.Shifts[1].Holder.Name != "Dee" {
			t.Errorf("Surgery's shift = %+v", got.Shifts[1])
		}
	})
	t.Run("AC-20/a member of the parent unit does not see its child units", func(t *testing.T) {
		if got := qa054Day(t, dee, day); !slices.Equal(qa053IDs(got), []string{surgery.ID}) {
			t.Errorf("Dee sees %v, want Surgery's %s only", qa053IDs(got), surgery.ID)
		}
	})
	t.Run("AC-20/a member of the child unit does not see its parent", func(t *testing.T) {
		if got := qa054Day(t, ev, day); !slices.Equal(qa053IDs(got), []string{child.ID}) {
			t.Errorf("Eve sees %v, want Step-down's %s only", qa053IDs(got), child.ID)
		}
	})
	t.Run("AC-20/another day lists that day only", func(t *testing.T) {
		if got := qa054Day(t, ann, r.month.Date(3)); len(got.Shifts) != 0 {
			t.Errorf("the 3rd = %v, want none", qa053IDs(got))
		}
	})
}

// AC-20 and AC-57: times are in the organisation's zone, and a shift is on
// the day it starts in that zone, so a night begun the day before is not
// on the day it ends.
func TestAC20UnitShiftsAreOnTheirStartDayInTheOrganisationsZone(t *testing.T) {
	f := newOrgFixture(t, testdb.New(t), nil)
	if _, err := testdb.Admin(t).Exec(context.Background(), "UPDATE orgs SET time_zone = 'Asia/Tokyo' WHERE id = $1", f.org.ID); err != nil {
		t.Fatal(err)
	}
	r := setUpRostered(t, f)
	night := r.addShift(t, r.cat, r.night, 1)
	// 08:00 in Tokyo on the 2nd is 23:00 UTC on the 1st.
	morning := r.addShift(t, r.ann, r.morning, 2)
	last := r.addShift(t, r.cat, r.night, r.month.Days())
	r.publish(t)
	ann := r.signedIn(t, r.ann)

	t.Run("AC-20/a night that started the day before is not on the day it ends", func(t *testing.T) {
		if got := qa054Day(t, ann, r.month.Date(2)); !slices.Equal(qa053IDs(got), []string{morning.ID}) {
			t.Errorf("the 2nd = %v, want the morning %s only (not the night %s)", qa053IDs(got), morning.ID, night.ID)
		}
		if got := qa054Day(t, ann, r.month.Next().Date(1)); len(got.Shifts) != 0 {
			t.Errorf("the 1st of the next month = %v, want none (the month's last night %s is on its own day)", qa053IDs(got), last.ID)
		}
	})
	t.Run("AC-20/the night is on the day it starts, in the organisation's zone", func(t *testing.T) {
		got := qa054Day(t, ann, r.month.Date(1))
		if got.TimeZone != "Asia/Tokyo" {
			t.Errorf("timeZone = %q, want Asia/Tokyo", got.TimeZone)
		}
		if !slices.Equal(qa053IDs(got), []string{night.ID}) {
			t.Fatalf("the 1st = %v, want the night %s only", qa053IDs(got), night.ID)
		}
		n := got.Shifts[0]
		if n.Date != r.month.Date(1) {
			t.Errorf("date = %s, want %s", n.Date, r.month.Date(1))
		}
		if s := n.StartsAt.Format(time.RFC3339); s != r.month.Date(1)+"T20:00:00+09:00" {
			t.Errorf("night starts %s, want 20:00 in Tokyo", s)
		}
		if s := n.EndsAt.Format(time.RFC3339); s != r.month.Date(2)+"T08:00:00+09:00" {
			t.Errorf("night ends %s, want 08:00 the next day in Tokyo", s)
		}
	})
	t.Run("AC-20/the default zone is Bangkok", func(t *testing.T) {
		b := setUpRostered(t, newOrgFixture(t, r.pool, nil))
		b.addShift(t, b.ann, b.morning, 2)
		b.publish(t)
		got := qa054Day(t, b.signedIn(t, b.ann), b.month.Date(2))
		if got.TimeZone != "Asia/Bangkok" || len(got.Shifts) != 1 ||
			got.Shifts[0].StartsAt.Format(time.RFC3339) != b.month.Date(2)+"T08:00:00+07:00" {
			t.Errorf("Bangkok = %+v", got)
		}
	})
}

// AC-20: a missing or malformed date, or one outside 2000 to 2099, is
// date_invalid; the edges of that range are accepted.
func TestAC20UnitShiftsDateEdges(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	ann := r.signedIn(t, r.ann)

	t.Run("AC-20/malformed, missing or out-of-range dates are date_invalid", func(t *testing.T) {
		for _, q := range []string{
			"",
			"?date=",
			"?day=2026-11-02",
			"?date=2026-11-2",
			"?date=2026/11/02",
			"?date=02-11-2026",
			"?date=2026-11-02T00:00:00Z",
			"?date=2026-11-02x",
			"?date=%202026-11-02",
			"?date=yesterday",
			"?date=2026-02-29",
			"?date=2026-13-01",
			"?date=2026-00-10",
			"?date=1999-12-31",
			"?date=2100-01-01",
		} {
			expectError(t, ann.do(http.MethodGet, "/api/v1/unit-shifts"+q, nil), http.StatusUnprocessableEntity, "date_invalid")
		}
	})
	t.Run("AC-20/the first and last dates a roster may hold, and a leap day, are accepted", func(t *testing.T) {
		for _, d := range []string{"2000-01-01", "2099-12-31", "2028-02-29"} {
			if got := qa054Day(t, ann, d); len(got.Shifts) != 0 {
				t.Errorf("%s = %v, want none", d, qa053IDs(got))
			}
		}
	})
	t.Run("AC-20/a day with no shifts is an empty list, not null", func(t *testing.T) {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(ann.mustDo(http.MethodGet, "/api/v1/unit-shifts?date="+r.month.Date(5), nil, http.StatusOK), &raw); err != nil {
			t.Fatal(err)
		}
		if string(raw["shifts"]) != "[]" {
			t.Errorf("shifts = %s, want []", raw["shifts"])
		}
	})
}

// AC-20: a person with no unit gets an empty list, not an error. The schema
// requires a home unit, so the test removes the memberships with the
// trigger off, as the schema owner, to reach the state the handler guards.
func TestAC20UnitShiftsOfAPersonWithNoUnit(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 2)
	r.publish(t)
	noa := r.addPerson(t, "N0010", "Noa", r.ward.ID)
	c := r.signedIn(t, noa)
	if got := qa054Day(t, c, r.month.Date(2)); len(got.Shifts) != 1 {
		t.Fatalf("Noa, of Ward 5A, sees %v, want Ann's morning", qa053IDs(got))
	}
	ctx := context.Background()
	tx, err := testdb.Admin(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit
	if _, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM memberships WHERE person_id = $1", noa.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		p, err := people.Get(ctx, tx, noa.ID)
		if err == nil && len(p.UnitIDs()) != 0 {
			t.Fatalf("Noa still has units %v", p.UnitIDs())
		}
		return err
	})

	t.Run("AC-20/a person with no unit gets an empty list", func(t *testing.T) {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(c.mustDo(http.MethodGet, "/api/v1/unit-shifts?date="+r.month.Date(2), nil, http.StatusOK), &raw); err != nil {
			t.Fatal(err)
		}
		if string(raw["shifts"]) != "[]" {
			t.Errorf("shifts = %s, want []", raw["shifts"])
		}
	})
}
