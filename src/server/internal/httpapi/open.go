package httpapi

import (
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// openShiftBody is a listed shift as Open for me shows it (AC-20, AC-25):
// the shift with its listing, the caller's results, and whether they may
// request it now or already have.
type openShiftBody struct {
	Shift  veinBody   `json:"shift"`
	Report reportBody `json:"report"`
	// CanRequest says the caller may request the listing now: they trade,
	// nothing refuses them before the rules (trade.RequestRefused), and no
	// check blocks them. Report is empty for a caller who does not trade.
	CanRequest bool `json:"canRequest"`
	// Requested says the caller has a live request for it.
	Requested bool `json:"requested"`
}

// openShiftsBody is Open for me, with the organisation's time zone.
type openShiftsBody struct {
	TimeZone string          `json:"timeZone"`
	Shifts   []openShiftBody `json:"shifts"`
}

// listOpenShifts answers the open listings of shifts dated from ?from= to
// ?to= that the caller may see, eligible or not, each with their results
// (trade.OpenFor): the dashboard's soonest five (AC-18), the calendar's
// counts (AC-19), the vein list's Open for me (AC-20, AC-25, AC-59). Each
// shows as getTrade shows it to someone who is not its holder: its
// listing without its reason, and the caller's results as requesterReport
// gives them. For a caller without trade.participate the rules do not run
// (trade.OpenUnchecked): each report is empty, and none is requestable.
// Dates are checked as listMyShifts checks them.
func listOpenShifts(c *call) (int, any, error) {
	participates, err := c.trades()
	if err != nil {
		return 0, nil, err
	}
	open := trade.OpenFor
	if !participates {
		open = trade.OpenUnchecked
	}
	q := c.r.URL.Query()
	offered, err := open(c.ctx, c.tx, c.principal.PersonID, q.Get("from"), q.Get("to"), c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	b := openShiftsBody{TimeZone: loc.String(), Shifts: make([]openShiftBody, 0, len(offered))}
	for _, o := range offered {
		b.Shifts = append(b.Shifts, openShiftBody{Shift: withListing(veinOf(o.Shift, loc), o.Listing),
			Report: reportOf(requesterReport(o.Report)), CanRequest: o.CanRequest(), Requested: o.Requested})
	}
	return http.StatusOK, b, nil
}

// myListingBody is one of the caller's listings in progress, with its
// shift and how many live requests it has: one open with requests waits
// for their pick (AC-18).
type myListingBody struct {
	Listing  listingBody `json:"listing"`
	Shift    veinBody    `json:"shift"`
	Requests int         `json:"requests"`
}

// myRequestBody is one of the caller's live requests, with its shift and
// the shift's listing.
type myRequestBody struct {
	Request requestBody `json:"request"`
	Shift   veinBody    `json:"shift"`
}

// myTradesBody is the caller's trades in progress (AC-18).
type myTradesBody struct {
	TimeZone string          `json:"timeZone"`
	Listings []myListingBody `json:"listings"`
	Requests []myRequestBody `json:"requests"`
}

// listMyTrades answers the caller's trades in progress, soonest shift
// first (AC-18, trade.MineOf): the active listings of the shifts they
// hold, with their reasons as seesReason allows, and their live requests,
// whose listings show without their reasons, as Open for me shows them.
func listMyTrades(c *call) (int, any, error) {
	mine, err := trade.MineOf(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	b := myTradesBody{TimeZone: loc.String(), Listings: make([]myListingBody, 0, len(mine.Listings)),
		Requests: make([]myRequestBody, 0, len(mine.Requests))}
	for _, x := range mine.Listings {
		lb := listingOf(x.Listing, loc)
		sees, err := c.seesReason(x.Listing, x.Shift.Shift, "")
		if err != nil {
			return 0, nil, err
		}
		if !sees {
			lb.Reason = ""
		}
		b.Listings = append(b.Listings, myListingBody{Listing: lb, Shift: withListing(veinOf(x.Shift, loc), x.Listing),
			Requests: x.Requests})
	}
	for _, x := range mine.Requests {
		rb, err := c.requestOf(x.Request, nil, loc)
		if err != nil {
			return 0, nil, err
		}
		b.Requests = append(b.Requests, myRequestBody{Request: rb, Shift: withListing(veinOf(x.Shift, loc), x.Listing)})
	}
	return http.StatusOK, b, nil
}
