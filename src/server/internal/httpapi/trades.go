package httpapi

import (
	"errors"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// ruleResultBody is one rule's result (AC-25, AC-29, AC-42): its rule, the
// side it checks, its severity, whether it passed, and, for a failure, the
// limit and the actual value, in what Measure says they count.
type ruleResultBody struct {
	Rule     rules.Rule     `json:"rule"`
	Side     rules.Side     `json:"side"`
	Severity rules.Severity `json:"severity"`
	Passed   bool           `json:"passed"`
	Measure  rules.Measure  `json:"measure,omitempty"`
	Limit    string         `json:"limit,omitempty"`
	Actual   string         `json:"actual,omitempty"`
	Detail   string         `json:"detail,omitempty"`
	UnitID   string         `json:"unitId,omitempty"`
}

// reportBody is every result of one check, and their outcome: pass, warn,
// override or block (AC-29, AC-41).
type reportBody struct {
	Outcome rules.Outcome    `json:"outcome"`
	Results []ruleResultBody `json:"results"`
}

func reportOf(r rules.Report) reportBody {
	b := reportBody{Outcome: r.Outcome(), Results: make([]ruleResultBody, 0, len(r.Results))}
	for _, x := range r.Results {
		b.Results = append(b.Results, ruleResultBody(x))
	}
	return b
}

// listingBody is one listing (AC-26, AC-32).
type listingBody struct {
	ID       string      `json:"id"`
	ShiftID  string      `json:"shiftId"`
	Kind     trade.Kind  `json:"kind"`
	State    trade.State `json:"state"`
	ListedBy string      `json:"listedBy"`
	// OnTop is the whole baht offered on top; absent for none.
	OnTop           int        `json:"onTop,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	PickedRequestID string     `json:"pickedRequestId,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	ClosedAt        *time.Time `json:"closedAt,omitempty"`
}

func listingOf(l trade.Listing, loc *time.Location) listingBody {
	b := listingBody{ID: l.ID, ShiftID: l.ShiftID, Kind: l.Kind, State: l.State, ListedBy: l.ListedBy, OnTop: l.OnTop,
		Reason: l.Reason, PickedRequestID: l.PickedRequestID, CreatedAt: l.CreatedAt.In(loc)}
	if !l.ClosedAt.IsZero() {
		closed := l.ClosedAt.In(loc)
		b.ClosedAt = &closed
	}
	return b
}

// requestBody is one request, by whom, with its rule results where the
// caller may see them (AC-28, AC-29).
type requestBody struct {
	ID        string             `json:"id"`
	ListingID string             `json:"listingId"`
	Requester holderBody         `json:"requester"`
	State     trade.RequestState `json:"state"`
	Reason    string             `json:"reason,omitempty"`
	CreatedAt time.Time          `json:"createdAt"`
	Report    *reportBody        `json:"report,omitempty"`
}

// requestOf returns r as a body, its requester named, with report when it
// is not nil.
func (c *call) requestOf(r trade.Request, report *rules.Report, loc *time.Location) (requestBody, error) {
	p, err := people.Get(c.ctx, c.tx, r.RequesterID)
	if err != nil {
		return requestBody{}, err
	}
	b := requestBody{ID: r.ID, ListingID: r.ListingID, Requester: holderBody{ID: p.ID, Name: p.Name}, State: r.State,
		Reason: r.Reason, CreatedAt: r.CreatedAt.In(loc)}
	if report != nil {
		rb := reportOf(*report)
		b.Report = &rb
	}
	return b, nil
}

// tradeBody is a shift as its trade panel shows it to the caller (AC-25,
// AC-26, AC-28, AC-29): when trading on it stops, its toggles, its active
// listing, and what the caller may do. The holder sees the live requests,
// each with its results; anyone else sees their own request and their own
// results.
type tradeBody struct {
	ShiftID  string      `json:"shiftId"`
	CutoffAt time.Time   `json:"cutoffAt"`
	Toggles  togglesBody `json:"toggles"`
	// CanRelease says the caller may release the shift now: they hold it,
	// trade, it is not listed, and its cutoff is ahead.
	CanRelease bool         `json:"canRelease"`
	Listing    *listingBody `json:"listing,omitempty"`
	// CanRequest says the caller may request the listing now: they trade,
	// it is open, they have no live request and were not rejected, its
	// cutoff is ahead, and no check blocks them.
	CanRequest bool          `json:"canRequest"`
	MyRequest  *requestBody  `json:"myRequest,omitempty"`
	MyReport   *reportBody   `json:"myReport,omitempty"`
	Requests   []requestBody `json:"requests"`
}

// togglesBody is a shift's two toggles (AC-44): whether a release needs a
// reason, and whether the on-top field is shown.
type togglesBody struct {
	ReasonRequired bool `json:"reasonRequired"`
	OnTop          bool `json:"onTop"`
}

// trades reports whether the caller holds trade.participate at some unit:
// trading is open to whoever holds it, wherever the shift is (D16; AC-22
// decides where they may take one).
func (c *call) trades() (bool, error) {
	g, err := rbac.GrantsOf(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return false, err
	}
	return g.Anywhere(rbac.Trade), nil
}

// mayTrade returns errForbidden unless the caller trades (c.trades).
func (c *call) mayTrade() error {
	ok, err := c.trades()
	if err != nil {
		return err
	}
	if !ok {
		return errForbidden
	}
	return nil
}

// withinReach reports whether unit unitID is inside the nearest trading
// boundary of one of person me's units (AC-22 check 1): where the caller
// sees the shift's listing, eligible or not (AC-25).
func (c *call) withinReach(me people.Person, unitID string) (bool, error) {
	tree, err := c.loadTree()
	if err != nil {
		return false, err
	}
	for _, u := range me.UnitIDs() {
		b, err := tree.NearestBoundary(u)
		if errors.Is(err, org.ErrUnknownUnit) {
			continue
		}
		if err != nil {
			return false, err
		}
		if in, err := tree.Contains(b, unitID); err == nil && in {
			return true, nil
		}
	}
	return false, nil
}

// tradeShift returns shift id of a published roster, with its active
// listing and whether it has one, if the caller may see it: as
// shiftAccess allows, or, for a listed shift, when it is within the
// caller's reach. Anything else is 404 not_found.
func (c *call) tradeShift(id string) (roster.Shift, trade.Listing, bool, error) {
	s, err := roster.GetShift(c.ctx, c.tx, id)
	if err != nil {
		return roster.Shift{}, trade.Listing{}, false, err
	}
	r, err := roster.Get(c.ctx, c.tx, s.RosterID)
	if err != nil {
		return roster.Shift{}, trade.Listing{}, false, err
	}
	if r.Status != roster.StatusPublished {
		return roster.Shift{}, trade.Listing{}, false, errNotFound
	}
	l, listed, err := trade.ActiveFor(c.ctx, c.tx, s.ID)
	if err != nil {
		return roster.Shift{}, trade.Listing{}, false, err
	}
	err = c.shiftAccess(s, r)
	if errors.Is(err, errNotFound) && listed {
		me, err := people.Get(c.ctx, c.tx, c.principal.PersonID)
		if err != nil {
			return roster.Shift{}, trade.Listing{}, false, err
		}
		ok, err := c.withinReach(me, s.UnitID)
		if err != nil {
			return roster.Shift{}, trade.Listing{}, false, err
		}
		if !ok {
			return roster.Shift{}, trade.Listing{}, false, errNotFound
		}
	} else if err != nil {
		return roster.Shift{}, trade.Listing{}, false, err
	}
	return s, l, listed, nil
}

// getTrade answers a shift's trade panel for the caller (AC-25 to AC-29).
// The holder's view rechecks the live requests first, declining any no
// longer eligible (AC-53), so it writes, and commits what it wrote.
func getTrade(c *call) (int, any, error) {
	s, l, listed, err := c.tradeShift(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	settings, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	toggles, err := trade.TogglesFor(c.ctx, c.tx, tree, s)
	if err != nil {
		return 0, nil, err
	}
	participates, err := c.trades()
	if err != nil {
		return 0, nil, err
	}
	cutoff := s.StartsAt.Add(-time.Duration(settings.TradeCutoffHours) * time.Hour)
	beforeCutoff := c.now.Before(cutoff)
	holder := s.HolderID != "" && strings.EqualFold(s.HolderID, c.principal.PersonID)
	b := tradeBody{ShiftID: s.ID, CutoffAt: cutoff.In(loc), Toggles: togglesBody(toggles), Requests: []requestBody{},
		CanRelease: holder && participates && !listed && beforeCutoff}
	if !listed {
		return http.StatusOK, b, nil
	}
	if holder {
		reviewed, err := trade.Review(c.ctx, c.tx, l.ID, c.now)
		if err != nil {
			return 0, nil, err
		}
		for _, x := range reviewed {
			rb, err := c.requestOf(x.Request, &x.Report, loc)
			if err != nil {
				return 0, nil, err
			}
			b.Requests = append(b.Requests, rb)
		}
		// The review may have unpicked the listing.
		if l, err = trade.Get(c.ctx, c.tx, l.ID); err != nil {
			return 0, nil, err
		}
		lb := listingOf(l, loc)
		b.Listing = &lb
		return http.StatusOK, b, nil
	}
	lb := listingOf(l, loc)
	b.Listing = &lb
	requests, err := trade.Requests(c.ctx, c.tx, l.ID)
	if err != nil {
		return 0, nil, err
	}
	refused := false
	for _, r := range requests {
		if !strings.EqualFold(r.RequesterID, c.principal.PersonID) {
			continue
		}
		if r.State == trade.RequestRejected {
			refused = true
		}
		if r.State.Live() {
			rb, err := c.requestOf(r, nil, loc)
			if err != nil {
				return 0, nil, err
			}
			b.MyRequest = &rb
		}
	}
	report, err := trade.Preview(c.ctx, c.tx, c.principal.PersonID, l.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	rb := reportOf(report)
	b.MyReport = &rb
	b.CanRequest = participates && l.State == trade.Open && b.MyRequest == nil && !refused && report.CanRequest() && beforeCutoff
	return http.StatusOK, b, nil
}

// releaseBody is what a holder adds to a release (AC-26).
type releaseBody struct {
	OnTop  int    `json:"onTop"`
	Reason string `json:"reason"`
}

// releaseShift lists the caller's shift (AC-26, AC-27).
func releaseShift(c *call) (int, any, error) {
	in := c.body.(*releaseBody)
	if err := c.mayTrade(); err != nil {
		return 0, nil, err
	}
	l, err := trade.Release(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"),
		trade.Offer{OnTop: in.OnTop, Reason: in.Reason}, c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, listingOf(l, loc), nil
}

// cancelListing cancels the caller's listing (AC-30).
func cancelListing(c *call) (int, any, error) {
	if err := c.mayTrade(); err != nil {
		return 0, nil, err
	}
	l, err := trade.Cancel(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"), c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, listingOf(l, loc), nil
}

// madeRequestBody is a new request and the caller's results (AC-28).
type madeRequestBody struct {
	Request requestBody `json:"request"`
	Report  reportBody  `json:"report"`
}

// requestListing requests a listing for the caller (AC-28). A check that
// blocks it answers 409 trade_blocked with the report (AC-41).
func requestListing(c *call) (int, any, error) {
	if err := c.mayTrade(); err != nil {
		return 0, nil, err
	}
	r, report, err := trade.MakeRequest(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"), c.now)
	if err != nil {
		return 0, nil, withReport(err, report)
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	rb, err := c.requestOf(r, nil, loc)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, madeRequestBody{Request: rb, Report: reportOf(report)}, nil
}

// withdrawRequest withdraws the caller's request (AC-28).
func withdrawRequest(c *call) (int, any, error) {
	if err := c.mayTrade(); err != nil {
		return 0, nil, err
	}
	r, err := trade.Withdraw(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"), c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	rb, err := c.requestOf(r, nil, loc)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, rb, nil
}

// pickBody names the request a holder picks (AC-29).
type pickBody struct {
	RequestID string `json:"requestId"`
}

// pickedBody is a listing as a pick left it, and the results it was taken
// on.
type pickedBody struct {
	Listing listingBody `json:"listing"`
	Report  reportBody  `json:"report"`
}

// pickRequest picks a request of the caller's listing (AC-29). The pick
// rechecks the live requests first: a picked request no longer eligible
// is declined and answers 409 not_eligible, and one a check blocks 409
// trade_blocked with the report (AC-41, AC-53). Either way the declines
// the recheck wrote are committed (keepWrites).
func pickRequest(c *call) (int, any, error) {
	in := c.body.(*pickBody)
	if in.RequestID == "" {
		return 0, nil, errBadRequest
	}
	if err := c.mayTrade(); err != nil {
		return 0, nil, err
	}
	l, report, err := trade.Pick(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"), in.RequestID, c.now)
	if err != nil {
		c.keepWrites(err)
		return 0, nil, withReport(err, report)
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, pickedBody{Listing: listingOf(l, loc), Report: reportOf(report)}, nil
}

// keepWrites commits the transaction despite err when err is a refusal
// after which the trade package's writes stand (trade.KeepsWrites): the
// declines of a recheck (AC-53) or a listing's expiry (AC-55).
func (c *call) keepWrites(err error) {
	if trade.KeepsWrites(err) {
		c.keepOnError = true
	}
}

// withReport returns err's API error with report among its params, so the
// app shows the failing checks (AC-38, AC-41); err itself when the API
// does not know it or the report has no results.
func withReport(err error, report rules.Report) error {
	ae, ok := toAPIError(err)
	if !ok || len(report.Results) == 0 {
		return err
	}
	out := *ae
	out.params = maps.Clone(ae.params)
	if out.params == nil {
		out.params = map[string]any{}
	}
	out.params["report"] = reportOf(report)
	return &out
}
