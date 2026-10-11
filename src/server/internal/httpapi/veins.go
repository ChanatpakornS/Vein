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
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// veinStatus is where a shift is, as the listing views show it (AC-20,
// AC-21): a listed shift is open or pending, whoever holds it.
type veinStatus string

const (
	// veinRostered is held by the person the roster gave it to.
	veinRostered veinStatus = "rostered"
	// veinTraded is held by someone a trade or reassignment gave it to.
	veinTraded veinStatus = "traded"
	// veinVacancy is held by no one.
	veinVacancy veinStatus = "vacancy"
	// veinOpen has an open listing (AC-26, AC-32).
	veinOpen veinStatus = "open"
	// veinPending has a listing whose holder picked a request (AC-29).
	veinPending veinStatus = "pending"
)

// veinListingBody is a shift's active listing, as the listing views show
// it to anyone who sees the shift: its kind, its state and any on-top
// amount (AC-20, AC-21). It carries no reason, which may be personal.
type veinListingBody struct {
	ID    string      `json:"id"`
	Kind  trade.Kind  `json:"kind"`
	State trade.State `json:"state"`
	OnTop int         `json:"onTop,omitempty"`
}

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
	// Listing is the shift's active listing; absent for none.
	Listing *veinListingBody `json:"listing,omitempty"`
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

// withListing returns b with active listing l shown on it, its status
// open or pending.
func withListing(b veinBody, l trade.Listing) veinBody {
	b.Listing = &veinListingBody{ID: l.ID, Kind: l.Kind, State: l.State, OnTop: l.OnTop}
	b.Status = veinOpen
	if l.State == trade.Pending {
		b.Status = veinPending
	}
	return b
}

// listedVeins returns shifts as the listing views show them, each with its
// active listing, read at once (trade.ActiveForShifts).
func (c *call) listedVeins(shifts []roster.Listed, loc *time.Location) ([]veinBody, error) {
	ids := make([]string, len(shifts))
	for i, s := range shifts {
		ids[i] = s.ID
	}
	listings, err := trade.ActiveForShifts(c.ctx, c.tx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]veinBody, 0, len(shifts))
	for _, s := range shifts {
		b := veinOf(s, loc)
		if l, ok := listings[strings.ToLower(s.ID)]; ok {
			b = withListing(b, l)
		}
		out = append(out, b)
	}
	return out, nil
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
	list, err := c.listedVeins(shifts, loc)
	if err != nil {
		return veinsBody{}, err
	}
	return veinsBody{TimeZone: loc.String(), Shifts: list}, nil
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

// changeBody is one field an event changed: date, shiftType, holder,
// minRank, or, of a trade, state, onTop or reason, from one value to
// another, either absent when there was none. A holder is given by name,
// the others as the API gives them elsewhere.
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
	{"state", "state"}, {"onTop", "onTop"}, {"reason", "reason"},
}

// personalReasons are the events whose reason someone wrote, which may be
// personal: the holder's on a release, and an approver's on an approval,
// a rejection or a reassignment. Every other event's reason is one of
// Vein's codes, such as trade.DeclinedCancelled.
var personalReasons = map[string]bool{
	"listing.released": true, "listing.approved": true, "listing.rejected": true, "shift.reassigned": true,
}

// seesEventReason reports whether the caller may read the reason of event
// e about shift s in its history (AC-21), as the trade views let them
// read it: anyone, for one of Vein's codes; and, for words someone wrote
// (personalReasons), whoever wrote them, and, for a release, whom
// seesReason allows; for a rejection, the rejected requester and the
// holder who released the shift; for an approval or a reassignment, the
// holders before and after it.
func (c *call) seesEventReason(e audit.Recorded, s roster.Shift) (bool, error) {
	me := c.principal.PersonID
	if !personalReasons[e.Action] || strings.EqualFold(e.ActorID, me) {
		return true, nil
	}
	is := func(id string) bool { return id != "" && strings.EqualFold(id, me) }
	switch e.Action {
	case "listing.released":
		l, err := trade.Get(c.ctx, c.tx, e.After["listingId"])
		if errors.Is(err, db.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		pickedBy := ""
		if l.PickedRequestID != "" {
			r, err := trade.GetRequest(c.ctx, c.tx, l.PickedRequestID)
			if err != nil {
				return false, err
			}
			pickedBy = r.RequesterID
		}
		return c.seesReason(l, s, pickedBy)
	case "listing.rejected":
		r, err := trade.GetRequest(c.ctx, c.tx, e.After["requestId"])
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			return false, err
		}
		if err == nil && is(r.RequesterID) {
			return true, nil
		}
		l, err := trade.Get(c.ctx, c.tx, e.After["listingId"])
		if errors.Is(err, db.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return l.Kind == trade.KindRelease && is(l.ListedBy), nil
	default:
		return is(e.Before["holderId"]) || is(e.After["holderId"]), nil
	}
}

// getShift answers one shift, with its active listing, and its history
// (AC-21): the events about it, its trades' included, and its roster's
// publishing, oldest first. A reason someone wrote shows only to whom
// seesEventReason allows. A published shift is the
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
	list, err := c.listedVeins([]roster.Listed{{Shift: s, HolderName: holder}}, loc)
	if err != nil {
		return 0, nil, err
	}
	b := veinDetailBody{veinBody: list[0], RosterStatus: r.Status, TimeZone: loc.String(), History: []historyBody{}}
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
			if f.field == "reason" {
				sees, err := c.seesEventReason(e, s)
				if err != nil {
					return 0, nil, err
				}
				if !sees {
					continue
				}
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
