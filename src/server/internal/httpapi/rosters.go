package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// rosterBody is a unit's roster for a month as a screen shows it: its
// status, none until a roster exists, the people its grid lists and its
// shifts. Times are in the organisation's time zone (AC-57).
type rosterBody struct {
	ID          string             `json:"id,omitempty"`
	UnitID      string             `json:"unitId"`
	Month       string             `json:"month"`
	Status      roster.Status      `json:"status"`
	Revision    int                `json:"revision"`
	PublishedAt *time.Time         `json:"publishedAt,omitempty"`
	TimeZone    string             `json:"timeZone"`
	CanManage   bool               `json:"canManage"`
	People      []rosterPersonBody `json:"people"`
	Shifts      []shiftBody        `json:"shifts"`
}

// rosterPersonBody is a person on a roster's grid: a member of its unit, or
// a holder of one of its shifts who is not.
type rosterPersonBody struct {
	ID      string `json:"id"`
	StaffID string `json:"staffId"`
	Name    string `json:"name"`
	TrackID string `json:"trackId"`
	RankID  string `json:"rankId"`
	Member  bool   `json:"member"`
}

// shiftBody is a shift as the API shows it. holderId is absent for a
// vacancy.
type shiftBody struct {
	ID          string    `json:"id"`
	Date        string    `json:"date"`
	ShiftTypeID string    `json:"shiftTypeId"`
	HolderID    string    `json:"holderId,omitempty"`
	MinRankID   string    `json:"minRankId"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	Traded      bool      `json:"traded"`
}

func shiftOf(s roster.Shift, loc *time.Location) shiftBody {
	return shiftBody{ID: s.ID, Date: s.Date, ShiftTypeID: s.TypeID, HolderID: s.HolderID, MinRankID: s.MinRankID,
		StartsAt: s.StartsAt.In(loc), EndsAt: s.EndsAt.In(loc), Traded: s.Traded}
}

// shiftChangeBody is a shift to add, or every field of one to change.
// minRankId may be left out: it is then the holder's rank (AC-15).
type shiftChangeBody struct {
	Date        string `json:"date"`
	ShiftTypeID string `json:"shiftTypeId"`
	HolderID    string `json:"holderId"`
	MinRankID   string `json:"minRankId,omitempty"`
}

// getRoster answers a unit's roster for a month to a member of the unit,
// or to whoever holds roster.view or roster.manage there (AC-14). A Draft is
// shown only to whoever holds roster.manage at the unit; to anyone else, a
// month whose roster is a Draft reads as one with none.
func getRoster(c *call) (int, any, error) {
	unitID := strings.ToLower(c.r.PathValue("id"))
	manage, err := c.rosterAccess(unitID)
	if err != nil {
		return 0, nil, err
	}
	m, err := roster.ParseMonth(c.r.PathValue("month"))
	if err != nil {
		return 0, nil, err
	}
	o, err := org.Get(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return 0, nil, err
	}
	b := rosterBody{UnitID: unitID, Month: m.String(), Status: roster.StatusNone, TimeZone: o.TimeZone, CanManage: manage,
		People: []rosterPersonBody{}, Shifts: []shiftBody{}}
	r, err := roster.Find(c.ctx, c.tx, unitID, m)
	switch {
	case errors.Is(err, roster.ErrNoRoster):
	case err != nil:
		return 0, nil, err
	case r.Status == roster.StatusDraft && !manage:
		// A Draft is the Roster Managers' alone (AC-14).
	default:
		b.ID, b.Status, b.Revision = r.ID, r.Status, r.Revision
		if r.Status == roster.StatusPublished {
			at := r.PublishedAt.In(loc)
			b.PublishedAt = &at
		}
	}
	if b.Status == roster.StatusNone && !manage {
		return http.StatusOK, b, nil
	}
	var shifts []roster.Shift
	if b.ID != "" {
		if shifts, err = roster.Shifts(c.ctx, c.tx, b.ID); err != nil {
			return 0, nil, err
		}
	}
	if b.People, err = c.rosterPeople(unitID, shifts); err != nil {
		return 0, nil, err
	}
	for _, s := range shifts {
		b.Shifts = append(b.Shifts, shiftOf(s, loc))
	}
	return http.StatusOK, b, nil
}

// rosterAccess returns nil, with whether the caller may manage the roster,
// if the caller may see unit unitID's roster: as a member of the unit, or
// with roster.view or roster.manage there. A unit that is not the
// organisation's reads as missing; one the caller may not see is
// errForbidden.
func (c *call) rosterAccess(unitID string) (manage bool, err error) {
	tree, err := c.loadTree()
	if err != nil {
		return false, err
	}
	if _, ok := tree.Unit(unitID); !ok {
		return false, errNotFound
	}
	grants, err := rbac.GrantsOf(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return false, err
	}
	if manage, err = grants.Allows(tree, rbac.ManageRoster, unitID); err != nil || manage {
		return manage, err
	}
	if view, err := grants.Allows(tree, rbac.ViewRoster, unitID); err != nil || view {
		return false, err
	}
	me, err := people.Get(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return false, err
	}
	if !isMember(me, unitID) {
		return false, errForbidden
	}
	return false, nil
}

// isMember reports whether person p is a member of unit unitID, home or
// secondary. IDs compare in any case, as UUIDs do.
func isMember(p people.Person, unitID string) bool {
	same := func(id string) bool { return strings.EqualFold(id, unitID) }
	return same(p.HomeUnitID) || slices.ContainsFunc(p.SecondaryUnitIDs, same)
}

// rosterPeople returns the active members of unit unitID, then the
// holders of shifts who are not among them, each by staff ID.
func (c *call) rosterPeople(unitID string, shifts []roster.Shift) ([]rosterPersonBody, error) {
	members, err := people.Members(c.ctx, c.tx, unitID)
	if err != nil {
		return nil, err
	}
	out := []rosterPersonBody{}
	listed := map[string]bool{}
	for _, p := range members {
		if p.Active {
			out = append(out, rosterPersonOf(p, true))
			listed[p.ID] = true
		}
	}
	var others []rosterPersonBody
	for _, s := range shifts {
		if s.HolderID == "" || listed[s.HolderID] {
			continue
		}
		p, err := people.Get(c.ctx, c.tx, s.HolderID)
		if err != nil {
			return nil, err
		}
		others = append(others, rosterPersonOf(p, isMember(p, unitID)))
		listed[p.ID] = true
	}
	slices.SortFunc(others, func(a, b rosterPersonBody) int { return strings.Compare(a.StaffID, b.StaffID) })
	return append(out, others...), nil
}

func rosterPersonOf(p people.Person, member bool) rosterPersonBody {
	return rosterPersonBody{ID: p.ID, StaffID: p.StaffID, Name: p.Name, TrackID: p.TrackID, RankID: p.RankID, Member: member}
}

// location returns the organisation's time zone, in which times are
// answered (AC-57).
func (c *call) location() (*time.Location, error) {
	o, err := org.Get(c.ctx, c.tx)
	if err != nil {
		return nil, err
	}
	return roster.Location(o.TimeZone)
}

// place returns where unit unitID's shifts of month m go, with the
// organisation's time zone.
func (c *call) place(unitID string, m roster.Month) (roster.Place, error) {
	tree, err := c.loadTree()
	if err != nil {
		return roster.Place{}, err
	}
	o, err := org.Get(c.ctx, c.tx)
	if err != nil {
		return roster.Place{}, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return roster.Place{}, err
	}
	return roster.Place{Tree: tree, UnitID: unitID, Month: m, Loc: loc}, nil
}

// checkIDs returns errBadRequest unless in's holderId and shiftTypeId, and
// its minRankId if given, are IDs that can name a row.
func (in *shiftChangeBody) checkIDs() error {
	for _, id := range []string{in.HolderID, in.ShiftTypeID} {
		if db.CheckID(id) != nil {
			return errBadRequest
		}
	}
	if in.MinRankID != "" && db.CheckID(in.MinRankID) != nil {
		return errBadRequest
	}
	return nil
}

// buildShift checks in, a shift for place pl, and returns it with its
// holder and type. A missing or malformed ID in it is errBadRequest.
func (c *call) buildShift(pl roster.Place, in *shiftChangeBody) (roster.NewShift, people.Person, shifttype.Type, error) {
	if err := in.checkIDs(); err != nil {
		return roster.NewShift{}, people.Person{}, shifttype.Type{}, err
	}
	p, err := people.Get(c.ctx, c.tx, in.HolderID)
	if err != nil {
		return roster.NewShift{}, people.Person{}, shifttype.Type{}, err
	}
	st, err := shifttype.Get(c.ctx, c.tx, in.ShiftTypeID)
	if err != nil {
		return roster.NewShift{}, people.Person{}, shifttype.Type{}, err
	}
	s, err := roster.Build(pl, in.Date, st, p, strings.ToLower(in.MinRankID))
	return s, p, st, err
}

// checkOverlap refuses, with roster.ErrOverlap, a shift that shares a moment
// with another of its holder's shifts in any roster, but the shift skipID
// names (AC-13). The caller holds the organisation's lock (lockTree), so no
// other roster write comes between this check and its own (decision D1).
func (c *call) checkOverlap(s roster.NewShift, skipID string) error {
	busy, err := roster.HeldBetween(c.ctx, c.tx, []string{s.HolderID}, s.StartsAt, s.EndsAt)
	if err != nil {
		return err
	}
	if _, ok := roster.FirstOverlap(busy, s, skipID); ok {
		return roster.ErrOverlap
	}
	return nil
}

// addShift adds one shift to a unit's roster for a month, creating the
// roster as a Draft if the month has none (AC-14). It needs roster.manage at
// the unit. The holder must be an active member of the unit, the type one
// of their track that applies there, and the shift must not overlap another
// of theirs (AC-13, AC-15).
func addShift(c *call) (int, any, error) {
	in := c.body.(*shiftChangeBody)
	unitID := strings.ToLower(c.r.PathValue("id"))
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	m, err := roster.ParseMonth(c.r.PathValue("month"))
	if err != nil {
		return 0, nil, err
	}
	pl, err := c.place(unitID, m)
	if err != nil {
		return 0, nil, err
	}
	s, p, st, err := c.buildShift(pl, in)
	if err != nil {
		return 0, nil, err
	}
	if err := c.checkOverlap(s, ""); err != nil {
		return 0, nil, err
	}
	r, created, err := roster.Ensure(c.ctx, c.tx, unitID, m)
	if err != nil {
		return 0, nil, err
	}
	added, err := roster.Add(c.ctx, c.tx, r, []roster.NewShift{s})
	if err != nil {
		return 0, nil, err
	}
	if r, err = roster.Touch(c.ctx, c.tx, r.ID, r.Revision); err != nil {
		return 0, nil, err
	}
	if created {
		if err := c.recordRoster("roster.created", r, nil, map[string]string{"status": string(r.Status)}); err != nil {
			return 0, nil, err
		}
	}
	if err := c.recordShift("shift.created", added[0], p.Name, st.Code, nil, shiftValues(added[0])); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, shiftOf(added[0], pl.Loc), nil
}

// changeShift sets every field of a shift (AC-14): its date in the roster's
// month, its type, its holder and its minimum rank, the holder's rank when
// left out (AC-15). It needs roster.manage at the shift's unit, and checks
// the shift as addShift does. A change that changes nothing is neither
// counted nor audited.
func changeShift(c *call) (int, any, error) {
	in := c.body.(*shiftChangeBody)
	// Whoever holds roster.manage nowhere is refused before the lock, so
	// they cannot hold up the writes that wait on it.
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	// The locks, the organisation's and then the shift's (package trade's
	// lock order), so the shift read below is the one the change replaces,
	// and a Release or a decision of it waits for the change (D20).
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	before, err := roster.LockShift(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(before.UnitID); err != nil {
		return 0, nil, err
	}
	r, err := roster.Get(c.ctx, c.tx, before.RosterID)
	if err != nil {
		return 0, nil, err
	}
	pl, err := c.place(r.UnitID, r.Month)
	if err != nil {
		return 0, nil, err
	}
	s, p, st, err := c.buildShift(pl, in)
	if err != nil {
		return 0, nil, err
	}
	if shiftUnchanged(before, s) {
		return http.StatusOK, shiftOf(before, pl.Loc), nil
	}
	if err := c.checkOverlap(s, before.ID); err != nil {
		return 0, nil, err
	}
	// A change cancels the shift's active listing and tells everyone
	// involved, the holder before the change among them (AC-17).
	if _, err := trade.ShiftsChanged(c.ctx, c.tx, c.principal.PersonID, []string{before.ID}, c.now); err != nil {
		return 0, nil, err
	}
	after, err := roster.Change(c.ctx, c.tx, before.ID, s)
	if err != nil {
		return 0, nil, err
	}
	if _, err := roster.Touch(c.ctx, c.tx, r.ID, r.Revision); err != nil {
		return 0, nil, err
	}
	if err := c.recordShift("shift.updated", after, p.Name, st.Code, shiftValues(before), shiftValues(after)); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, shiftOf(after, pl.Loc), nil
}

// shiftUnchanged reports whether writing s over shift before would change
// nothing. IDs compare in any case, as UUIDs do.
func shiftUnchanged(before roster.Shift, s roster.NewShift) bool {
	return s.Date == before.Date && strings.EqualFold(s.TypeID, before.TypeID) && strings.EqualFold(s.TrackID, before.TrackID) &&
		strings.EqualFold(s.HolderID, before.HolderID) && strings.EqualFold(s.MinRankID, before.MinRankID) &&
		s.StartsAt.Equal(before.StartsAt) && s.EndsAt.Equal(before.EndsAt)
}

// removeShift deletes a shift (AC-14). It needs roster.manage at the
// shift's unit. A shift that changed hands through an approved trade or a
// reassignment stays, with its decisions, and answers 409 shift_traded
// (AC-63): the database refuses to delete it (migration 0023), and the
// listing ShiftsChanged cancelled first rolls back with the rest.
func removeShift(c *call) (int, any, error) {
	// As in changeShift, refused before the lock.
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	s, err := roster.LockShift(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(s.UnitID); err != nil {
		return 0, nil, err
	}
	r, err := roster.Get(c.ctx, c.tx, s.RosterID)
	if err != nil {
		return 0, nil, err
	}
	label, code, err := c.shiftLabel(s)
	if err != nil {
		return 0, nil, err
	}
	// Removing the shift cancels its active listing and tells everyone
	// involved first; the listing goes with the shift (AC-17).
	if _, err := trade.ShiftsChanged(c.ctx, c.tx, c.principal.PersonID, []string{s.ID}, c.now); err != nil {
		return 0, nil, err
	}
	if err := roster.Remove(c.ctx, c.tx, []string{s.ID}); err != nil {
		return 0, nil, err
	}
	if _, err := roster.Touch(c.ctx, c.tx, r.ID, r.Revision); err != nil {
		return 0, nil, err
	}
	if err := c.recordShift("shift.deleted", s, label, code, shiftValues(s), nil); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

// shiftLabel returns the name of shift s's holder, empty for a vacancy, and
// its type's code, which label its audit events.
func (c *call) shiftLabel(s roster.Shift) (holder, code string, err error) {
	if s.HolderID != "" {
		var p people.Person
		if p, err = people.Get(c.ctx, c.tx, s.HolderID); err != nil {
			return "", "", err
		}
		holder = p.Name
	}
	var st shifttype.Type
	if st, err = shifttype.Get(c.ctx, c.tx, s.TypeID); err != nil {
		return "", "", err
	}
	return holder, st.Code, nil
}

// shiftValues are a shift's fields as an audit event's flat values.
func shiftValues(s roster.Shift) map[string]string {
	return map[string]string{"date": s.Date, "shiftTypeId": s.TypeID, "holderId": s.HolderID, "minRankId": s.MinRankID}
}

// recordShift records a change to shift s, labelled with its holder's name,
// date and type code, under its unit.
func (c *call) recordShift(action string, s roster.Shift, holder, code string, before, after map[string]string) error {
	label := strings.TrimSpace(holder + " " + s.Date + " " + code)
	return c.record(audit.Event{Action: action, TargetType: "shift", TargetID: s.ID, TargetLabel: label,
		ScopeUnitID: s.UnitID, Before: before, After: after})
}

// recordRoster records a change to roster r, labelled with its unit's name
// and month, under its unit.
func (c *call) recordRoster(action string, r roster.Roster, before, after map[string]string) error {
	tree, err := c.loadTree()
	if err != nil {
		return err
	}
	u, ok := tree.Unit(r.UnitID)
	if !ok {
		return fmt.Errorf("roster %s: %w", r.ID, org.ErrUnknownUnit)
	}
	return c.record(audit.Event{Action: action, TargetType: "roster", TargetID: r.ID,
		TargetLabel: strings.TrimSpace(u.Name + " " + r.Month.String()), ScopeUnitID: r.UnitID, Before: before, After: after})
}

// publishBody is the revision of the roster the caller saw. It is
// required: a body without it is a bad request, not a stale revision.
type publishBody struct {
	Revision *int `json:"revision"`
}

// publishedBody is a roster as publishing it left it, and how many of its
// unit's members it told.
type publishedBody struct {
	Status      roster.Status `json:"status"`
	Revision    int           `json:"revision"`
	PublishedAt time.Time     `json:"publishedAt"`
	Notified    int           `json:"notified"`
}

// publishRoster publishes a Draft (AC-14): its shifts become visible to
// the unit's members, each active member gets an in-app notice, and the
// roster stays published. It needs roster.manage at the roster's unit, and
// the revision the caller saw, so that a change made since is not published
// unseen (409 roster_stale); a body without it is a bad request. A
// published roster is answered as it is, with notified 0, and not audited
// again. publishedAt is in the organisation's time zone (AC-57).
func publishRoster(c *call) (int, any, error) {
	in := c.body.(*publishBody)
	if in.Revision == nil {
		return 0, nil, errBadRequest
	}
	// As in changeShift, refused before the lock.
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	// The lock, so the revision compared below is the one published.
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	r, err := roster.Get(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(r.UnitID); err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	if r.Status == roster.StatusPublished {
		return http.StatusOK, publishedBody{Status: r.Status, Revision: r.Revision, PublishedAt: r.PublishedAt.In(loc)}, nil
	}
	if *in.Revision != r.Revision {
		return 0, nil, fmt.Errorf("publish roster %s at revision %d, now %d: %w", r.ID, *in.Revision, r.Revision, roster.ErrStaleRoster)
	}
	r, published, err := roster.Publish(c.ctx, c.tx, r.ID)
	if err != nil {
		return 0, nil, err
	}
	if !published {
		// Published since it was read: answered as it is, as above.
		return http.StatusOK, publishedBody{Status: r.Status, Revision: r.Revision, PublishedAt: r.PublishedAt.In(loc)}, nil
	}
	told, err := notice.RosterPublished(c.ctx, c.tx, r.ID)
	if err != nil {
		return 0, nil, err
	}
	if err := c.recordRoster("roster.published", r, map[string]string{"status": string(roster.StatusDraft)},
		map[string]string{"status": string(r.Status), "notified": strconv.Itoa(told)}); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, publishedBody{Status: r.Status, Revision: r.Revision, PublishedAt: r.PublishedAt.In(loc), Notified: told}, nil
}
