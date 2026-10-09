package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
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

// changeBody is one field an event changed: date, shiftType, holder or
// minRank, from one value to another, either absent when there was none. A
// holder is given by name, the others as the API gives them elsewhere.
type changeBody struct {
	Field string `json:"field"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
}

// historyBody is one event of a shift's history: when it happened, in the
// organisation's time zone, what it was, who did it, and what it changed.
type historyBody struct {
	At      time.Time    `json:"at"`
	Action  string       `json:"action"`
	Actor   string       `json:"actor"`
	Changes []changeBody `json:"changes"`
}

// veinDetailBody is one shift, with its roster's status and its history,
// oldest first (AC-21).
type veinDetailBody struct {
	veinBody
	RosterStatus roster.Status `json:"rosterStatus"`
	TimeZone     string        `json:"timeZone"`
	History      []historyBody `json:"history"`
}

// historyFields are the audit values of a shift the history shows, in its
// order, by the names it gives them.
var historyFields = []struct{ key, field string }{
	{"date", "date"}, {"shiftTypeId", "shiftType"}, {"holderId", "holder"}, {"minRankId", "minRank"},
}

// getShift answers one shift with its history (AC-21): the events about
// it, and its roster's publishing, oldest first. A published shift is the
// holder's, its unit's members' and whoever holds roster.view or
// roster.manage at its unit; a Draft's, only whoever holds roster.manage
// there. Any other shift answers 404 not_found, as one that does not exist
// does, so that an ID says nothing of a shift the caller may not see.
func getShift(c *call) (int, any, error) {
	s, err := roster.GetShift(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	r, err := roster.Get(c.ctx, c.tx, s.RosterID)
	if err != nil {
		return 0, nil, err
	}
	if err := c.shiftAccess(s, r); err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	names := map[string]string{}
	name := func(id string) (string, error) {
		if n, ok := names[id]; ok || id == "" {
			return n, nil
		}
		p, err := people.Get(c.ctx, c.tx, id)
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			return "", err
		}
		names[id] = p.Name
		return p.Name, nil
	}
	holder, err := name(s.HolderID)
	if err != nil {
		return 0, nil, err
	}
	b := veinDetailBody{veinBody: veinOf(roster.Listed{Shift: s, HolderName: holder}, loc), RosterStatus: r.Status,
		TimeZone: loc.String(), History: []historyBody{}}
	events, err := audit.About(c.ctx, c.tx, "shift", s.ID)
	if err != nil {
		return 0, nil, err
	}
	rosterEvents, err := audit.About(c.ctx, c.tx, "roster", r.ID)
	if err != nil {
		return 0, nil, err
	}
	for _, e := range rosterEvents {
		if e.Action == "roster.published" {
			events = append(events, e)
		}
	}
	slices.SortStableFunc(events, func(a, b audit.Recorded) int { return a.At.Compare(b.At) })
	for _, e := range events {
		h := historyBody{At: e.At.In(loc), Action: e.Action, Actor: e.ActorName, Changes: []changeBody{}}
		for _, f := range historyFields {
			from, to := e.Before[f.key], e.After[f.key]
			if from == to {
				continue
			}
			if f.field == "holder" {
				if from, err = name(from); err != nil {
					return 0, nil, err
				}
				if to, err = name(to); err != nil {
					return 0, nil, err
				}
			}
			h.Changes = append(h.Changes, changeBody{Field: f.field, From: from, To: to})
		}
		b.History = append(b.History, h)
	}
	return http.StatusOK, b, nil
}

// shiftAccess returns nil if the caller may see shift s of roster r, and
// errNotFound otherwise: a published shift is its holder's, and its unit's
// as rosterAccess allows the unit's roster; a Draft's shift, only its
// Roster Managers' (Plan 4, decision D14).
func (c *call) shiftAccess(s roster.Shift, r roster.Roster) error {
	if r.Status == roster.StatusPublished && strings.EqualFold(s.HolderID, c.principal.PersonID) {
		return nil
	}
	manage, err := c.rosterAccess(s.UnitID)
	switch {
	case errors.Is(err, errForbidden):
		return errNotFound
	case err != nil:
		return err
	case r.Status != roster.StatusPublished && !manage:
		return errNotFound
	}
	return nil
}
