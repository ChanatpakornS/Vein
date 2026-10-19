package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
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

// approvalsBody is a page of the caller's approvals queue, soonest shift
// first (AC-72): Next, when more follow, is the cursor ?after= takes to
// read them.
type approvalsBody struct {
	TimeZone  string         `json:"timeZone"`
	Approvals []approvalBody `json:"approvals"`
	Next      string         `json:"next,omitempty"`
}

// listShift returns shift s as the listing views show it, with its
// holder's name and its active listing.
func (c *call) listShift(s roster.Shift, loc *time.Location) (veinBody, error) {
	name := ""
	if s.HolderID != "" {
		p, err := people.Get(c.ctx, c.tx, s.HolderID)
		if err != nil {
			return veinBody{}, err
		}
		name = p.Name
	}
	list, err := c.listedVeins([]roster.Listed{{Shift: s, HolderName: name}}, loc)
	if err != nil {
		return veinBody{}, err
	}
	return list[0], nil
}

// listApprovals answers a page of the listings routed to the caller for a
// decision (AC-18, AC-33, AC-34, AC-72): ?limit= of them, 50 by default,
// after ?after=, the cursor the page before gave. It needs trade.approve
// at some unit.
func listApprovals(c *call) (int, any, error) {
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	limit, key, err := c.pageOf(2)
	if err != nil {
		return 0, nil, err
	}
	var after *trade.QueueKey
	if key != nil {
		at, err := time.Parse(time.RFC3339Nano, key[0])
		if err != nil || db.CheckID(key[1]) != nil {
			return 0, nil, errBadRequest
		}
		after = &trade.QueueKey{StartsAt: at, ListingID: key[1]}
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	page, more, err := trade.QueuePage(c.ctx, c.tx, c.principal.PersonID, after, limit)
	if err != nil {
		return 0, nil, err
	}
	b := approvalsBody{TimeZone: loc.String(), Approvals: make([]approvalBody, 0, len(page))}
	for _, q := range page {
		a := approvalBody{Listing: listingOf(q.Listing, loc), Shift: withListing(veinOf(q.Shift, loc), q.Listing),
			Requests: q.Requests}
		if q.Picked != nil {
			a.Picked = &holderBody{ID: q.Picked.ID, Name: q.Picked.Name}
		}
		b.Approvals = append(b.Approvals, a)
	}
	if more {
		last := page[len(page)-1].Key()
		b.Next = pageCursor(last.StartsAt.UTC().Format(time.RFC3339Nano), last.ListingID)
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
// when there is none. A request named that is not one of l's is not found
// (db.ErrNotFound), before any check of who may decide.
func (c *call) takerOf(l trade.Listing, requestID string) (string, error) {
	taker := ""
	if requestID != "" {
		r, err := trade.GetRequest(c.ctx, c.tx, requestID)
		if err != nil {
			return "", err
		}
		if !strings.EqualFold(r.ListingID, l.ID) {
			return "", fmt.Errorf("request %q of listing %q: %w", requestID, l.ID, db.ErrNotFound)
		}
		taker = r.RequesterID
	}
	if l.Kind != trade.KindRelease {
		return taker, nil
	}
	if l.PickedRequestID == "" {
		return "", nil
	}
	r, err := trade.GetRequest(c.ctx, c.tx, l.PickedRequestID)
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

// routedRequests returns the IDs, lower-cased, of vacancy l's active
// requests that the caller, once authorized at shift s's unit, may decide
// (AC-33, AC-34): each is routed as Approve routes it, leaving out its
// requester, and is the caller's to decide if its routing reaches them.
// The caller must be active (activeCaller). With none routed to them, a
// caller who made every active request is a party (trade.ErrConflict),
// and any other answers errForbidden; a vacancy with no active request is
// routed as no one's.
func (c *call) routedRequests(l trade.Listing, s roster.Shift) (map[string]bool, error) {
	if err := c.activeCaller(); err != nil {
		return nil, err
	}
	requests, err := trade.Requests(c.ctx, c.tx, l.ID)
	if err != nil {
		return nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return nil, err
	}
	holders, err := rbac.HoldersOf(c.ctx, c.tx, rbac.ApproveTrade)
	if err != nil {
		return nil, err
	}
	me := c.principal.PersonID
	reaches := func(exclude string) (bool, error) {
		to, err := trade.Route(tree, holders, s.UnitID, s.HolderID, exclude)
		return slices.ContainsFunc(to, func(id string) bool { return strings.EqualFold(id, me) }), err
	}
	routed := map[string]bool{}
	live, own := 0, 0
	for _, r := range requests {
		if r.State != trade.RequestActive {
			continue
		}
		live++
		if strings.EqualFold(r.RequesterID, me) {
			own++
			continue
		}
		ok, err := reaches(r.RequesterID)
		if err != nil {
			return nil, err
		}
		if ok {
			routed[strings.ToLower(r.ID)] = true
		}
	}
	switch {
	case len(routed) > 0:
		return routed, nil
	case live > 0 && own == live:
		return nil, trade.ErrConflict
	case live == 0:
		ok, err := reaches("")
		if err != nil {
			return nil, err
		}
		if ok {
			return routed, nil
		}
	}
	return nil, errForbidden
}

// lockAndRegrant takes the organisation's lock (org.LockOrg) before a
// decision reads who may make it, and reads the caller's grants and the
// tree again under it: a unit move, which takes the lock, that committed
// while the request waited is the tree the decision is authorised on, and
// a grant revoked since the request's grants were read no longer counts.
func (c *call) lockAndRegrant() error {
	if err := org.LockOrg(c.ctx, c.tx); err != nil {
		return err
	}
	grants, err := rbac.GrantsOf(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return err
	}
	c.grants, c.tree = grants, nil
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
// release's picked request, or those of an open vacancy's active requests
// routed to the caller (routedRequests), each rechecked, declining any no
// longer eligible (AC-53), so it writes, and commits what it wrote. It
// needs trade.approve at the shift's unit and the trade routed to the
// caller (mayDecide, routedRequests); a party to it answers 403
// approver_conflict (AC-34).
func getDecision(c *call) (int, any, error) {
	l, s, err := c.decidedListing(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	var routed map[string]bool // a vacancy's requests the caller decides
	if l.Kind == trade.KindRelease {
		taker, err := c.takerOf(l, "")
		if err != nil {
			return 0, nil, err
		}
		if err := c.mayDecide(s, taker); err != nil {
			return 0, nil, err
		}
	} else if routed, err = c.routedRequests(l, s); err != nil {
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
		if l.Kind == trade.KindVacancy && !routed[strings.ToLower(x.Request.ID)] {
			continue // routed to another approver, such as the caller's own request
		}
		b.Requests = append(b.Requests, reviewedOf(x, loc))
	}
	return http.StatusOK, b, nil
}

// approveBody is an approval (AC-36, AC-37).
type approveBody struct {
	RequestID string `json:"requestId"`
	Override  bool   `json:"override"`
	Reason    string `json:"reason"`
}

// keepsRejection reports whether a refused rejection keeps what it wrote:
// only the expiry at the cutoff (AC-55). Reject writes nothing before its
// other refusals.
func keepsRejection(err error) bool {
	return errors.Is(err, trade.ErrExpired) && trade.KeepsWrites(err)
}

// approveListing approves a request (AC-32, AC-36, AC-37). Under the
// organisation's lock (lockAndRegrant) it needs trade.approve at the
// shift's unit and the trade routed to the caller (mayDecide), and
// rule.override there to override. A refusal that keeps writes
// (trade.KeepsWrites) commits them; a refusal of the checks carries the
// report (withDecisionReport).
func approveListing(c *call) (int, any, error) {
	in := c.body.(*approveBody)
	if err := c.lockAndRegrant(); err != nil {
		return 0, nil, err
	}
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
		c.keepOnError = trade.KeepsWrites(err)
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

// rejectListing rejects a pending listing's picked request (AC-39). Under
// the organisation's lock (lockAndRegrant) it needs trade.approve at the
// shift's unit and the trade routed to the caller (mayDecide). Past the
// cutoff the expiry is committed (keepsRejection).
func rejectListing(c *call) (int, any, error) {
	in := c.body.(*rejectBody)
	if err := c.lockAndRegrant(); err != nil {
		return 0, nil, err
	}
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
// carries the report (withDecisionReport). A person out of the caller's
// reach (not_eligible) may be anyone in the organisation, so that refusal
// carries only the eligibility checks they fail (failedEligibility), none
// of their schedule.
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
	if errors.Is(err, trade.ErrNotEligible) {
		report = failedEligibility(report)
	}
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

// failedEligibility returns report with only its failed eligibility
// results.
func failedEligibility(report rules.Report) rules.Report {
	out := rules.Report{}
	for _, r := range report.Results {
		if r.Rule == rules.Eligibility && !r.Passed {
			out.Results = append(out.Results, r)
		}
	}
	return out
}
