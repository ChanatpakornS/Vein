package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// rostered is a staffed organisation with what a roster needs: a morning
// (08:00, 8 hours) and a night (20:00, 12 hours) shift type of the Nursing
// track, Ann and Cat at home in Ward 5A, Dee at home in Surgery, a Roster
// Manager of Ward 5A, Rosa, signed in as manager, and month, the month after
// the fixture's clock in the organisation's time zone.
type rostered struct {
	staffed
	morning, night shifttype.Type
	ann, cat, dee  people.Person
	manager        *client
	managerID      string
	month          roster.Month
}

func setUpRostered(t *testing.T, f orgFixture) rostered {
	t.Helper()
	r := rostered{staffed: setUpStaffed(t, f)}
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if r.morning, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 8 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.track.ID}); err != nil {
			return err
		}
		r.night, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ด", Label: "Night", Start: 20 * 60, Length: 12 * 60,
			Colour: "#000080", TrackID: f.track.ID})
		return err
	})
	r.ann = f.addPerson(t, "N0001", "Ann", f.ward.ID)
	r.cat = f.addPerson(t, "N0002", "Cat", f.ward.ID)
	r.dee = f.addPerson(t, "N0003", "Dee", f.surgery.ID)
	m := f.addPerson(t, "R0001", "Rosa", f.ward.ID)
	f.assign(t, m.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
	r.manager, r.managerID = f.signedIn(t, m), m.ID
	loc, err := roster.Location(f.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	r.month = roster.MonthAt(f.clock.Now(), loc).Next()
	return r
}

// rosterPath is the path of unit unitID's roster for the fixture's month.
func (r rostered) rosterPath(unitID string) string {
	return "/api/v1/units/" + unitID + "/rosters/" + r.month.String()
}

// addShift adds p's shift of type st on day day of the month to Ward 5A's
// roster over the API, as the manager, and returns it.
func (r rostered) addShift(t *testing.T, p people.Person, st shifttype.Type, day int) shiftBody {
	t.Helper()
	return decodeBody[shiftBody](t, r.manager.mustDo(http.MethodPost, r.rosterPath(r.ward.ID)+"/shifts",
		map[string]string{"date": r.month.Date(day), "shiftTypeId": st.ID, "holderId": p.ID}, http.StatusCreated))
}

// getRoster returns Ward 5A's roster for the month as c sees it.
func (r rostered) getRoster(t *testing.T, c *client) rosterBody {
	t.Helper()
	return decodeBody[rosterBody](t, c.mustDo(http.MethodGet, r.rosterPath(r.ward.ID), nil, http.StatusOK))
}
