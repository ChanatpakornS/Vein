package httpapi

import (
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// veinStatus is where a shift is, as the listing views show it (AC-20,
// AC-21). Stage 1 knows three; Plan 8 adds a listing's states.
type veinStatus string

const (
	// veinRostered is held by the person the roster gave it to.
	veinRostered veinStatus = "rostered"
	// veinTraded is held by someone a trade or reassignment gave it to.
	veinTraded veinStatus = "traded"
	// veinVacancy is held by no one.
	veinVacancy veinStatus = "vacancy"
)

// holderBody is who holds a shift, by name.
type holderBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// veinBody is a shift as the listing views show it: where and when it is,
// its track and minimum rank, who holds it, absent for a vacancy, and its
// status. Times are in the organisation's time zone (AC-57).
type veinBody struct {
	ID          string      `json:"id"`
	UnitID      string      `json:"unitId"`
	Date        string      `json:"date"`
	ShiftTypeID string      `json:"shiftTypeId"`
	TrackID     string      `json:"trackId"`
	MinRankID   string      `json:"minRankId"`
	StartsAt    time.Time   `json:"startsAt"`
	EndsAt      time.Time   `json:"endsAt"`
	Holder      *holderBody `json:"holder,omitempty"`
	Status      veinStatus  `json:"status"`
}

func veinOf(s roster.Listed, loc *time.Location) veinBody {
	b := veinBody{ID: s.ID, UnitID: s.UnitID, Date: s.Date, ShiftTypeID: s.TypeID, TrackID: s.TrackID, MinRankID: s.MinRankID,
		StartsAt: s.StartsAt.In(loc), EndsAt: s.EndsAt.In(loc), Status: veinRostered}
	switch {
	case s.HolderID == "":
		b.Status = veinVacancy
	case s.Traded:
		b.Status = veinTraded
	}
	if s.HolderID != "" {
		b.Holder = &holderBody{ID: s.HolderID, Name: s.HolderName}
	}
	return b
}

// veinsBody is a listing view's shifts, with the organisation's time zone,
// in which their times are given.
type veinsBody struct {
	TimeZone string     `json:"timeZone"`
	Shifts   []veinBody `json:"shifts"`
}

// veinsOf returns shifts as a listing view's body.
func (c *call) veinsOf(shifts []roster.Listed) (veinsBody, error) {
	loc, err := c.location()
	if err != nil {
		return veinsBody{}, err
	}
	b := veinsBody{TimeZone: loc.String(), Shifts: make([]veinBody, 0, len(shifts))}
	for _, s := range shifts {
		b.Shifts = append(b.Shifts, veinOf(s, loc))
	}
	return b, nil
}

// listMyShifts answers the caller's own shifts in published rosters, of any
// unit, dated from ?from= to ?to=, both YYYY-MM-DD and inclusive, at most six
// weeks: the dashboard's next seven days (AC-18) and the calendar's month
// (AC-19). A malformed or missing date is 422 date_invalid; a range that
// ends before it starts or is too long, 422 range_invalid.
func listMyShifts(c *call) (int, any, error) {
	q := c.r.URL.Query()
	shifts, err := roster.HeldBy(c.ctx, c.tx, c.principal.PersonID, q.Get("from"), q.Get("to"))
	if err != nil {
		return 0, nil, err
	}
	b, err := c.veinsOf(shifts)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// listUnitShifts answers the shifts of the published rosters of the
// caller's units, home and secondary, dated ?date=, YYYY-MM-DD: the vein
// list's "My unit's roster" (AC-20). A missing or malformed date is 422
// date_invalid.
func listUnitShifts(c *call) (int, any, error) {
	me, err := people.Get(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	shifts, err := roster.OnDay(c.ctx, c.tx, me.UnitIDs(), c.r.URL.Query().Get("date"))
	if err != nil {
		return 0, nil, err
	}
	b, err := c.veinsOf(shifts)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}
