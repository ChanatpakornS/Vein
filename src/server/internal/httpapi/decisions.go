package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// approvalBody is one listing of the approvals queue (AC-18, AC-33): the
// listing, its shift, and, for a release, the picked requester; and how
// many live requests it has.
type approvalBody struct {
	Listing  listingBody `json:"listing"`
	Shift    veinBody    `json:"shift"`
	Picked   *holderBody `json:"picked,omitempty"`
	Requests int         `json:"requests"`
}

// approvalsBody is the caller's approvals queue, soonest shift first.
type approvalsBody struct {
	TimeZone  string         `json:"timeZone"`
	Approvals []approvalBody `json:"approvals"`
}

// listShift returns shift s as the listing views show it, with its
// holder's name.
func (c *call) listShift(s roster.Shift, loc *time.Location) (veinBody, error) {
	name := ""
	if s.HolderID != "" {
		p, err := people.Get(c.ctx, c.tx, s.HolderID)
		if err != nil {
			return veinBody{}, err
		}
		name = p.Name
	}
	return veinOf(roster.Listed{Shift: s, HolderName: name}, loc), nil
}

// listApprovals answers the listings routed to the caller for a decision
// (AC-18, AC-33, AC-34). It needs trade.approve at some unit.
func listApprovals(c *call) (int, any, error) {
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	queue, err := trade.Queue(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	b := approvalsBody{TimeZone: loc.String(), Approvals: []approvalBody{}}
	for _, l := range queue {
		s, err := roster.GetShift(c.ctx, c.tx, l.ShiftID)
		if err != nil {
			return 0, nil, err
		}
		vb, err := c.listShift(s, loc)
		if err != nil {
			return 0, nil, err
		}
		a := approvalBody{Listing: listingOf(l, loc), Shift: vb}
		requests, err := trade.Requests(c.ctx, c.tx, l.ID)
		if err != nil {
			return 0, nil, err
		}
		for _, r := range requests {
			if r.State.Live() {
				a.Requests++
			}
			if strings.EqualFold(r.ID, l.PickedRequestID) {
				p, err := people.Get(c.ctx, c.tx, r.RequesterID)
				if err != nil {
					return 0, nil, err
				}
				a.Picked = &holderBody{ID: p.ID, Name: p.Name}
			}
		}
		b.Approvals = append(b.Approvals, a)
	}
	return http.StatusOK, b, nil
}

// decidedListing returns listing id and its shift once the caller holds
// the route's permission at the shift's unit (authorize: 403 otherwise). A
// listing of a shift whose roster is not published reads as missing.
func (c *call) decidedListing(id string) (trade.Listing, roster.Shift, error) {
	l, err := trade.Get(c.ctx, c.tx, id)
	if err != nil {
		return trade.Listing{}, roster.Shift{}, err
	}
	s, err := roster.GetShift(c.ctx, c.tx, l.ShiftID)
	if err != nil {
		return trade.Listing{}, roster.Shift{}, err
	}
	if err := c.authorize(s.UnitID); err != nil {
		return trade.Listing{}, roster.Shift{}, err
	}
	r, err := roster.Get(c.ctx, c.tx, s.RosterID)
	if err != nil {
		return trade.Listing{}, roster.Shift{}, err
	}
	if r.Status != roster.StatusPublished {
		return trade.Listing{}, roster.Shift{}, errNotFound
	}
	return l, s, nil
}

// takerOf returns who would take listing l's shift on a decision about
// request requestID: a release's picked requester, whatever request is
// named, or the requester of a vacancy's request requestID. It is empty
// when there is none.
func (c *call) takerOf(l trade.Listing, requestID string) (string, error) {
	id := requestID
	if l.Kind == trade.KindRelease {
		id = l.PickedRequestID
	}
	if id == "" {
		return "", nil
	}
	r, err := trade.GetRequest(c.ctx, c.tx, id)
	if err != nil {
		return "", err
	}
	return r.RequesterID, nil
}

// activeCaller returns errPersonInactive unless the caller is active: a
// deactivation that committed after the caller's grants were read leaves
// them no say.
func (c *call) activeCaller() error {
	me, err := people.Get(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return err
	}
	if !me.Active {
		return errPersonInactive
	}
	return nil
}

// mayDecide returns nil if the caller, once authorized at shift s's unit,
// may decide a trade of s to takerID ("" for none): they are not a party
// to it (trade.ErrConflict, AC-34), they are active, and the trade is
// routed to them (AC-33): an approver at a level above the nearest one
// with an approver, or an Org Admin while any level has one, answers
// errForbidden.
func (c *call) mayDecide(s roster.Shift, takerID string) error {
	me := c.principal.PersonID
	if (s.HolderID != "" && strings.EqualFold(s.HolderID, me)) || (takerID != "" && strings.EqualFold(takerID, me)) {
		return trade.ErrConflict
	}
	if err := c.activeCaller(); err != nil {
		return err
	}
	tree, err := c.loadTree()
	if err != nil {
		return err
	}
	routed, err := trade.Approvers(c.ctx, c.tx, tree, s.UnitID, s.HolderID, takerID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(routed, func(id string) bool { return strings.EqualFold(id, me) }) {
		return errForbidden
	}
	return nil
}

// mayOverride reports whether the caller holds rule.override at unit
// unitID (AC-37, AC-40): only then is trade.Decision.MayOverride set.
func (c *call) mayOverride(unitID string) (bool, error) {
	tree, err := c.loadTree()
	if err != nil {
		return false, err
	}
	return c.grants.Allows(tree, rbac.OverrideRule, strings.ToLower(unitID))
}

// decisionBody is a listing as its approver decides it (AC-36 to AC-39):
// the requests to decide, each rechecked now, with its results, whether
// the caller may override, and when the cutoff is.
type decisionBody struct {
	Listing     listingBody   `json:"listing"`
	Shift       veinBody      `json:"shift"`
	CutoffAt    time.Time     `json:"cutoffAt"`
	MayOverride bool          `json:"mayOverride"`
	Requests    []requestBody `json:"requests"`
}

// getDecision answers a listing for an approver to decide: a pending
// release's picked request, or an open vacancy's live requests but the
// caller's own, each rechecked, declining any no longer eligible (AC-53),
// so it writes, and commits what it wrote. It needs trade.approve at the
// shift's unit and the trade routed to the caller (mayDecide); a party to
// it answers 403 approver_conflict (AC-34).
func getDecision(c *call) (int, any, error) {
	l, s, err := c.decidedListing(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	taker, err := c.takerOf(l, "")
	if err != nil {
		return 0, nil, err
	}
	if err := c.mayDecide(s, taker); err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	reviewed, err := trade.Review(c.ctx, c.tx, l.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	// The review may have unpicked the listing.
	if l, err = trade.Get(c.ctx, c.tx, l.ID); err != nil {
		return 0, nil, err
	}
	settings, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	may, err := c.mayOverride(s.UnitID)
	if err != nil {
		return 0, nil, err
	}
	vb, err := c.listShift(s, loc)
	if err != nil {
		return 0, nil, err
	}
	b := decisionBody{Listing: listingOf(l, loc), Shift: vb, MayOverride: may, Requests: []requestBody{},
		CutoffAt: s.StartsAt.Add(-time.Duration(settings.TradeCutoffHours) * time.Hour).In(loc)}
	for _, x := range reviewed {
		if l.Kind == trade.KindRelease && !strings.EqualFold(x.Request.ID, l.PickedRequestID) {
			continue
		}
		if strings.EqualFold(x.Request.RequesterID, c.principal.PersonID) {
			continue // a vacancy's request of the caller's own goes to another approver
		}
		rb, err := c.requestOf(x.Request, &x.Report, loc)
		if err != nil {
			return 0, nil, err
		}
		b.Requests = append(b.Requests, rb)
	}
	return http.StatusOK, b, nil
}

// approveBody is an approval (AC-36, AC-37).
type approveBody struct {
	RequestID string `json:"requestId"`
	Override  bool   `json:"override"`
	Reason    string `json:"reason"`
}

// keepsApproval reports whether a refused approval keeps what it wrote
// (trade.KeepsWrites): the expiry at the cutoff (AC-55), or the recheck's
// declines before a request found no longer eligible, blocked, or needing
// an override, the permission for it or a reason (AC-37, AC-38, AC-53).
// Every other refusal of Approve comes before any write or must not keep
// what was written.
func keepsApproval(err error) bool {
	for _, kept := range []error{trade.ErrExpired, trade.ErrNotEligible, trade.ErrBlocked, trade.ErrOverrideRequired,
		trade.ErrOverrideNotAllowed, trade.ErrReasonRequired} {
		if errors.Is(err, kept) {
			return trade.KeepsWrites(err)
		}
	}
	return false
}

// keepsRejection reports whether a refused rejection keeps what it wrote:
// only the expiry at the cutoff (AC-55). Reject writes nothing before its
// other refusals.
func keepsRejection(err error) bool {
	return errors.Is(err, trade.ErrExpired) && trade.KeepsWrites(err)
}

// approveListing approves a request (AC-32, AC-36, AC-37). It needs
// trade.approve at the shift's unit and the trade routed to the caller
// (mayDecide), and rule.override there to override. A refusal that keeps
// writes (keepsApproval) commits them; a refusal of the checks carries the
// report (withDecisionReport).
func approveListing(c *call) (int, any, error) {
	in := c.body.(*approveBody)
	l, s, err := c.decidedListing(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if in.RequestID == "" {
		return 0, nil, errBadRequest
	}
	taker, err := c.takerOf(l, in.RequestID)
	if err != nil {
		return 0, nil, err
	}
	if err := c.mayDecide(s, taker); err != nil {
		return 0, nil, err
	}
	may, err := c.mayOverride(s.UnitID)
	if err != nil {
		return 0, nil, err
	}
	l, report, err := trade.Approve(c.ctx, c.tx, c.principal.PersonID, l.ID, in.RequestID,
		trade.Decision{Override: in.Override, MayOverride: may, Reason: in.Reason}, c.now)
	if err != nil {
		c.keepOnError = keepsApproval(err)
		return 0, nil, withDecisionReport(err, report)
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, pickedBody{Listing: listingOf(l, loc), Report: reportOf(report)}, nil
}

// rejectBody is a rejection, with an optional reason (AC-39).
type rejectBody struct {
	RequestID string `json:"requestId"`
	Reason    string `json:"reason"`
}

// rejectListing rejects a pending listing's picked request (AC-39). It
// needs trade.approve at the shift's unit and the trade routed to the
// caller (mayDecide). Past the cutoff the expiry is committed
// (keepsRejection).
func rejectListing(c *call) (int, any, error) {
	in := c.body.(*rejectBody)
	l, s, err := c.decidedListing(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if in.RequestID == "" {
		return 0, nil, errBadRequest
	}
	taker, err := c.takerOf(l, in.RequestID)
	if err != nil {
		return 0, nil, err
	}
	if err := c.mayDecide(s, taker); err != nil {
		return 0, nil, err
	}
	if l, err = trade.Reject(c.ctx, c.tx, c.principal.PersonID, l.ID, in.RequestID, in.Reason, c.now); err != nil {
		c.keepOnError = keepsRejection(err)
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, listingOf(l, loc), nil
}

// vacancyBody is a vacancy to post (AC-32): its date, type and minimum
// rank, the track's lowest when left out.
type vacancyBody struct {
	Date        string `json:"date"`
	ShiftTypeID string `json:"shiftTypeId"`
	MinRankID   string `json:"minRankId"`
}

// postedBody is a posted vacancy: its listing and its shift.
type postedBody struct {
	Listing listingBody `json:"listing"`
	Shift   veinBody    `json:"shift"`
}

// postVacancy posts a vacancy at a unit (AC-32). It needs vacancy.post at
// the unit, checked before the body.
func postVacancy(c *call) (int, any, error) {
	in := c.body.(*vacancyBody)
	unitID := c.r.PathValue("id")
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	if in.ShiftTypeID == "" || in.Date == "" {
		return 0, nil, errBadRequest
	}
	if err := c.activeCaller(); err != nil {
		return 0, nil, err
	}
	l, s, err := trade.PostVacancy(c.ctx, c.tx, c.principal.PersonID,
		trade.Vacancy{UnitID: unitID, Date: in.Date, TypeID: in.ShiftTypeID, MinRankID: in.MinRankID}, c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, postedBody{Listing: listingOf(l, loc), Shift: veinOf(roster.Listed{Shift: s}, loc)}, nil
}

// candidateBody is a person a shift may be reassigned to, with their
// results (AC-40).
type candidateBody struct {
	Person holderBody `json:"person"`
	Report reportBody `json:"report"`
}

// candidatesBody is a shift's candidates, best first, and whether the
// caller may override a failing check.
type candidatesBody struct {
	MayOverride bool            `json:"mayOverride"`
	Candidates  []candidateBody `json:"candidates"`
}

// urgentShift returns shift id once the caller holds the route's
// permission at its unit (authorize: 403 otherwise) and is active. It
// reads the shift before trade.Candidates or trade.Reassign does, which
// trust their caller's authority.
func (c *call) urgentShift(id string) (roster.Shift, error) {
	s, err := roster.GetShift(c.ctx, c.tx, id)
	if err != nil {
		return roster.Shift{}, err
	}
	if err := c.authorize(s.UnitID); err != nil {
		return roster.Shift{}, err
	}
	if err := c.activeCaller(); err != nil {
		return roster.Shift{}, err
	}
	return s, nil
}

// listCandidates answers who a shift inside its cutoff may be reassigned
// to (AC-40). It needs shift.reassign at the shift's unit.
func listCandidates(c *call) (int, any, error) {
	s, err := c.urgentShift(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	cs, err := trade.Candidates(c.ctx, c.tx, c.principal.PersonID, s.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	may, err := c.mayOverride(s.UnitID)
	if err != nil {
		return 0, nil, err
	}
	b := candidatesBody{MayOverride: may, Candidates: make([]candidateBody, 0, len(cs))}
	for _, x := range cs {
		b.Candidates = append(b.Candidates, candidateBody{Person: holderBody{ID: x.Person.ID, Name: x.Person.Name},
			Report: reportOf(x.Report)})
	}
	return http.StatusOK, b, nil
}

// reassignBody is an emergency reassignment (AC-40).
type reassignBody struct {
	PersonID string `json:"personId"`
	Reason   string `json:"reason"`
	Override bool   `json:"override"`
}

// reassignedBody is a reassigned shift and the results it was given on.
type reassignedBody struct {
	Shift  veinBody   `json:"shift"`
	Report reportBody `json:"report"`
}

// reassignShift reassigns a shift inside its cutoff (AC-40). It needs
// shift.reassign at the shift's unit, checked before the body, and
// rule.override there for any failing check. Every refusal of Reassign
// comes before it writes, so none is committed; a refusal of the checks
// carries the report (withDecisionReport).
func reassignShift(c *call) (int, any, error) {
	in := c.body.(*reassignBody)
	s, err := c.urgentShift(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if in.PersonID == "" {
		return 0, nil, errBadRequest
	}
	may, err := c.mayOverride(s.UnitID)
	if err != nil {
		return 0, nil, err
	}
	s, report, err := trade.Reassign(c.ctx, c.tx, c.principal.PersonID, s.ID, in.PersonID,
		trade.Decision{Override: in.Override, MayOverride: may, Reason: in.Reason}, c.now)
	if err != nil {
		return 0, nil, withDecisionReport(err, report)
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	vb, err := c.listShift(s, loc)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, reassignedBody{Shift: vb, Report: reportOf(report)}, nil
}
