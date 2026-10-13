package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// historyReason returns the reason the history of shiftID, as c reads it,
// gives the first event action, and whether it has the event at all.
func (tr trading) historyReason(t *testing.T, c *client, shiftID, action string) (string, bool) {
	t.Helper()
	got := decodeBody[veinDetailBody](t, c.mustDo(http.MethodGet, "/api/v1/shifts/"+shiftID, nil, http.StatusOK))
	for _, h := range got.History {
		if h.Action != action {
			continue
		}
		for _, ch := range h.Changes {
			if ch.Field == "reason" {
				return ch.To, true
			}
		}
		return "", true
	}
	return "", false
}

// AC-18 to AC-21 over the API: a listed shift shows its listing in the
// views, Open for me lists it with the caller's results, the dashboard
// lists the caller's trades, and notices name the shift.
func TestAC18AC21TheListingViewsShowTrades(t *testing.T) {
	tr := setUpTrading(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{"reason": "Family"}, http.StatusCreated))
	month := "from=" + tr.month.Date(1) + "&to=" + tr.month.Date(30)
	t.Run("AC-20/Open for me lists Ann's shift for Cat, with her results", func(t *testing.T) {
		raw := tr.catC.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK)
		got := decodeBody[openShiftsBody](t, raw)
		if len(got.Shifts) != 1 || got.Shifts[0].Shift.ID != tr.annShift.ID || got.Shifts[0].Shift.Status != veinOpen ||
			got.Shifts[0].Shift.Listing == nil || got.Shifts[0].Shift.Listing.ID != l.ID ||
			got.Shifts[0].Shift.Listing.Kind != trade.KindRelease || !got.Shifts[0].CanRequest || got.Shifts[0].Requested ||
			got.Shifts[0].Report.Outcome != rules.Pass || got.TimeZone != "Asia/Bangkok" {
			t.Errorf("open shifts = %+v, want Ann's, requestable", got)
		}
		if strings.Contains(string(raw), "Family") {
			t.Errorf("open shifts = %s, want no holder's reason", raw)
		}
		for _, r := range got.Shifts[0].Report.Results {
			if r.Side == rules.Holder && r.Passed {
				t.Errorf("result %+v: Cat sees the holder's passing results", r)
			}
		}
	})
	t.Run("AC-25/Ann's Open for me leaves out her own shift", func(t *testing.T) {
		mine := decodeBody[openShiftsBody](t, tr.annC.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK))
		if len(mine.Shifts) != 0 {
			t.Errorf("Ann's Open for me = %+v, want none of her own", mine.Shifts)
		}
	})
	t.Run("AC-19/Open for me checks its dates as the calendar does", func(t *testing.T) {
		expectError(t, tr.catC.do(http.MethodGet, "/api/v1/open-shifts?from="+tr.month.Date(1), nil), http.StatusUnprocessableEntity,
			"date_invalid")
		expectError(t, tr.catC.do(http.MethodGet, "/api/v1/open-shifts?from="+tr.month.Date(30)+"&to="+tr.month.Date(1), nil),
			http.StatusUnprocessableEntity, "range_invalid")
	})
	t.Run("AC-25/someone who does not trade sees it, without results, and may not request it", func(t *testing.T) {
		got := decodeBody[openShiftsBody](t, tr.nobody.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK))
		if len(got.Shifts) != 1 || got.Shifts[0].CanRequest {
			t.Fatalf("open shifts = %+v, want the shift, not requestable", got.Shifts)
		}
		if r := got.Shifts[0].Report; r.Outcome != rules.Pass || r.Results == nil || len(r.Results) != 0 {
			t.Errorf("report = %+v, want an empty one: no rule results for someone who does not trade", r)
		}
	})
	t.Run("AC-20/the holder's own views show the shift open, with its listing", func(t *testing.T) {
		got := tr.myShifts(t, tr.annC, 1, 30)
		if len(got.Shifts) != 1 || got.Shifts[0].Status != veinOpen || got.Shifts[0].Listing == nil ||
			got.Shifts[0].Listing.State != trade.Open {
			t.Errorf("my shifts = %+v, want the shift open", got.Shifts)
		}
		unit := decodeBody[veinsBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/unit-shifts?date="+tr.month.Date(10), nil,
			http.StatusOK))
		if len(unit.Shifts) != 1 || unit.Shifts[0].Status != veinOpen {
			t.Errorf("unit shifts = %+v, want Ann's open", unit.Shifts)
		}
		other := tr.myShifts(t, tr.catC, 1, 30)
		if len(other.Shifts) != 1 || other.Shifts[0].Status != veinRostered || other.Shifts[0].Listing != nil {
			t.Errorf("Cat's shifts = %+v, want hers as rostered", other.Shifts)
		}
	})
	t.Run("AC-21/the history shows the release and its reason to the holder only", func(t *testing.T) {
		if reason, ok := tr.historyReason(t, tr.annC, tr.annShift.ID, "listing.released"); !ok || reason != "Family" {
			t.Errorf("Ann's history: listing.released %v, reason %q; want Family", ok, reason)
		}
		if reason, ok := tr.historyReason(t, tr.catC, tr.annShift.ID, "listing.released"); !ok || reason != "" {
			t.Errorf("Cat's history: listing.released %v, reason %q; want the event without it", ok, reason)
		}
	})
	made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	t.Run("AC-28/Cat's Open for me says she has requested it", func(t *testing.T) {
		got := decodeBody[openShiftsBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK))
		if len(got.Shifts) != 1 || !got.Shifts[0].Requested || got.Shifts[0].CanRequest {
			t.Errorf("open shifts = %+v, want requested", got.Shifts)
		}
	})
	t.Run("AC-18/the dashboard lists each one's trades", func(t *testing.T) {
		ann := decodeBody[myTradesBody](t, tr.annC.mustDo(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK))
		if len(ann.Listings) != 1 || ann.Listings[0].Requests != 1 || ann.Listings[0].Shift.ID != tr.annShift.ID ||
			ann.Listings[0].Listing.Reason != "Family" || ann.Listings[0].Shift.Status != veinOpen || len(ann.Requests) != 0 {
			t.Errorf("Ann's trades = %+v, want her listing with one request", ann)
		}
		raw := tr.catC.mustDo(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK)
		cat := decodeBody[myTradesBody](t, raw)
		if len(cat.Listings) != 0 || len(cat.Requests) != 1 || cat.Requests[0].Request.ID != made.Request.ID ||
			cat.Requests[0].Shift.Holder == nil || cat.Requests[0].Shift.Holder.Name != "Ann" ||
			cat.Requests[0].Shift.Listing == nil || cat.Requests[0].Shift.Listing.ID != l.ID {
			t.Errorf("Cat's trades = %+v, want her request", cat)
		}
		if strings.Contains(string(raw), "Family") {
			t.Errorf("Cat's trades = %s, want no holder's reason", raw)
		}
		none := decodeBody[myTradesBody](t, tr.deeC.mustDo(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK))
		if none.Listings == nil || none.Requests == nil || len(none.Listings)+len(none.Requests) != 0 {
			t.Errorf("Dee's trades = %+v, want two empty lists", none)
		}
	})
	t.Run("AC-18/Ann's notice of the request names the shift", func(t *testing.T) {
		got := decodeBody[noticesBody](t, tr.annC.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
		found := false
		for _, n := range got.Notices {
			if n.Kind == "trade.requested" && n.ShiftID == tr.annShift.ID {
				found = true
			}
		}
		if !found {
			t.Errorf("notices = %+v, want trade.requested about the shift", got.Notices)
		}
	})
	decodeBody[pickedBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick",
		map[string]string{"requestId": made.Request.ID}, http.StatusOK))
	t.Run("AC-20/a picked listing reads pending, and leaves Open for me", func(t *testing.T) {
		got := tr.myShifts(t, tr.annC, 1, 30)
		if len(got.Shifts) != 1 || got.Shifts[0].Status != veinPending || got.Shifts[0].Listing == nil {
			t.Errorf("my shifts = %+v, want the shift pending", got.Shifts)
		}
		open := decodeBody[openShiftsBody](t, tr.deeC.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK))
		if len(open.Shifts) != 0 {
			t.Errorf("Dee's Open for me = %+v, want none", open.Shifts)
		}
	})
	t.Run("AC-21/the picked requester may read the release's reason", func(t *testing.T) {
		if reason, _ := tr.historyReason(t, tr.catC, tr.annShift.ID, "listing.released"); reason != "Family" {
			t.Errorf("Cat's history: reason %q, want Family", reason)
		}
	})
	t.Run("AC-21/a rejection's reason is the approver's, the rejected requester's and the holder's", func(t *testing.T) {
		tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject",
			map[string]string{"requestId": made.Request.ID, "reason": "Short-staffed"}, http.StatusOK)
		for _, c := range []struct {
			name   string
			client *client
			want   string
		}{{"the approver", tr.approver, "Short-staffed"}, {"Cat", tr.catC, "Short-staffed"}, {"Ann", tr.annC, "Short-staffed"},
			{"a unit member", tr.nobody, ""}} {
			if reason, ok := tr.historyReason(t, c.client, tr.annShift.ID, "listing.rejected"); !ok || reason != c.want {
				t.Errorf("%s's history: listing.rejected %v, reason %q; want %q", c.name, ok, reason, c.want)
			}
		}
	})
}

// historyOf returns the history of shiftID as c reads it.
func historyOf(t *testing.T, c *client, shiftID string) []historyBody {
	t.Helper()
	return decodeBody[veinDetailBody](t, c.mustDo(http.MethodGet, "/api/v1/shifts/"+shiftID, nil, http.StatusOK)).History
}

// eventsOf returns the events of history whose action is action.
func eventsOf(history []historyBody, action string) []historyBody {
	var out []historyBody
	for _, h := range history {
		if h.Action == action {
			out = append(out, h)
		}
	}
	return out
}

// AC-25: a listed shift of a sibling unit within the caller's reach opens
// in its detail, with its listing and no history; once it is no longer
// listed, or for a shift that never was, it reads as not found.
func TestAC25AListedShiftWithinReachOpensWithoutItsHistory(t *testing.T) {
	tr := setUpTrading(t)
	beaC := qa093Ward5B(t, tr)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{"onTop": 500, "reason": "Family"}, http.StatusCreated))
	t.Run("AC-25/Bea at Ward 5B opens it, with its listing and no history", func(t *testing.T) {
		raw := beaC.mustDo(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID, nil, http.StatusOK)
		got := decodeBody[veinDetailBody](t, raw)
		if got.Status != veinOpen || got.Listing == nil || got.Listing.ID != l.ID || got.Listing.OnTop != 500 ||
			got.History == nil || len(got.History) != 0 {
			t.Errorf("detail = %+v, want the open shift with its listing and an empty history", got)
		}
		if strings.Contains(string(raw), "Family") {
			t.Errorf("detail = %s, want no holder's reason", raw)
		}
	})
	t.Run("AC-25/Dee, who sees Ward 5A's roster, still reads its history", func(t *testing.T) {
		if len(eventsOf(historyOf(t, tr.deeC, tr.annShift.ID), "listing.released")) != 1 {
			t.Errorf("Dee's history has no listing.released")
		}
	})
	t.Run("AC-25/an unlisted shift of Ward 5A is not found for Bea", func(t *testing.T) {
		expectError(t, beaC.do(http.MethodGet, "/api/v1/shifts/"+tr.catShift.ID, nil), http.StatusNotFound, "not_found")
	})
	t.Run("AC-25/once the listing is cancelled, the shift is not found for Bea", func(t *testing.T) {
		tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK)
		expectError(t, beaC.do(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID, nil), http.StatusNotFound, "not_found")
	})
}

// AC-21 with AC-28: a shift's history shows a request, and who made it,
// only to the holder, the requester and an approver of the shift's unit,
// as the trade panel shows each person only their own request.
func TestAC21TheHistoryShowsARequestOnlyToWhomItConcerns(t *testing.T) {
	tr := setUpTrading(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	cat := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil,
		http.StatusCreated))
	decodeBody[madeRequestBody](t, tr.deeC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": cat.Request.ID}, http.StatusOK)
	tr.catC.mustDo(http.MethodPost, "/api/v1/requests/"+cat.Request.ID+"/withdraw", nil, http.StatusOK)
	actors := func(history []historyBody, action string) []string {
		var out []string
		for _, h := range eventsOf(history, action) {
			out = append(out, h.Actor)
		}
		return out
	}
	for _, c := range []struct {
		name      string
		client    *client
		created   []string
		withdrawn []string
		reopened  []string
	}{
		{"Ann, the holder", tr.annC, []string{"Cat", "Dee"}, []string{"Cat"}, []string{"Cat"}},
		{"the approver", tr.approver, []string{"Cat", "Dee"}, []string{"Cat"}, []string{"Cat"}},
		{"Cat, a requester", tr.catC, []string{"Cat"}, []string{"Cat"}, []string{"Cat"}},
		{"Dee, the other requester", tr.deeC, []string{"Dee"}, nil, []string{""}},
		{"a unit-mate who trades", tr.staff, nil, nil, []string{""}},
		{"a unit member", tr.nobody, nil, nil, []string{""}},
	} {
		t.Run("AC-21/"+c.name+" sees only the requests that concern them", func(t *testing.T) {
			history := historyOf(t, c.client, tr.annShift.ID)
			if got := actors(history, "request.created"); !slices.Equal(got, c.created) {
				t.Errorf("request.created by %q, want %q", got, c.created)
			}
			if got := actors(history, "request.withdrawn"); !slices.Equal(got, c.withdrawn) {
				t.Errorf("request.withdrawn by %q, want %q", got, c.withdrawn)
			}
			if got := actors(history, "listing.reopened"); !slices.Equal(got, c.reopened) {
				t.Errorf("listing.reopened by %q, want %q", got, c.reopened)
			}
			if got := actors(history, "listing.picked"); !slices.Equal(got, []string{"Ann"}) {
				t.Errorf("listing.picked by %q, want Ann's", got)
			}
		})
	}
}

// AC-21: the reason an approver writes on an approval or a reassignment
// shows to them and to the holders before and after it, not to a
// unit-mate; a vacancy's approval has no holder before.
func TestAC21AnApproversReasonShowsToTheHoldersBeforeAndAfter(t *testing.T) {
	tr := setUpTrading(t)
	t.Run("AC-21/an approval's reason", func(t *testing.T) {
		l, ann := tr.listed(t, tr.catC, tr.catShift.ID, tr.annC)
		tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
			map[string]string{"requestId": ann.ID, "reason": "Cover agreed"}, http.StatusOK)
		for _, c := range []struct {
			name   string
			client *client
			want   string
		}{{"the approver", tr.approver, "Cover agreed"}, {"Cat, the holder before", tr.catC, "Cover agreed"},
			{"Ann, the holder after", tr.annC, "Cover agreed"}, {"a unit-mate", tr.staff, ""}} {
			if reason, ok := tr.historyReason(t, c.client, tr.catShift.ID, "listing.approved"); !ok || reason != c.want {
				t.Errorf("%s's history: listing.approved %v, reason %q; want %q", c.name, ok, reason, c.want)
			}
		}
	})
	t.Run("AC-21/a vacancy's approval has no holder before", func(t *testing.T) {
		posted := decodeBody[postedBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
			map[string]string{"date": tr.month.Date(20), "shiftTypeId": tr.morning.ID}, http.StatusCreated))
		made := decodeBody[madeRequestBody](t, tr.deeC.mustDo(http.MethodPost, "/api/v1/listings/"+posted.Listing.ID+"/requests", nil,
			http.StatusCreated))
		tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+posted.Listing.ID+"/approve",
			map[string]string{"requestId": made.Request.ID, "reason": "Short-staffed"}, http.StatusOK)
		for _, c := range []struct {
			name   string
			client *client
			want   string
		}{{"the approver", tr.approver, "Short-staffed"}, {"Dee, the holder after", tr.deeC, "Short-staffed"},
			{"a unit-mate", tr.staff, ""}, {"a unit member", tr.nobody, ""}} {
			if reason, ok := tr.historyReason(t, c.client, posted.Shift.ID, "listing.approved"); !ok || reason != c.want {
				t.Errorf("%s's history: listing.approved %v, reason %q; want %q", c.name, ok, reason, c.want)
			}
		}
	})
	t.Run("AC-21/a reassignment's reason", func(t *testing.T) {
		tr.toCutoff(t)
		// Sessions do not last five weeks: everyone signs in again.
		approver := tr.signedIn(t, tr.approverAt(t, "P0093", "Pim", tr.surgery.ID, rbac.Approver))
		mate := tr.approverAt(t, "S0093", "Sam", tr.ward.ID, rbac.Staff)
		ann, cat, dee, staff := tr.signedIn(t, tr.ann), tr.signedIn(t, tr.cat), tr.signedIn(t, tr.dee), tr.signedIn(t, mate)
		approver.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
			map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}, http.StatusOK)
		for _, c := range []struct {
			name   string
			client *client
			want   string
		}{{"the approver", approver, "Ann is sick"}, {"Ann, the holder before", ann, "Ann is sick"},
			{"Dee, the holder after", dee, "Ann is sick"}, {"Cat, a unit-mate", cat, ""}, {"a unit-mate who trades", staff, ""}} {
			if reason, ok := tr.historyReason(t, c.client, tr.annShift.ID, "shift.reassigned"); !ok || reason != c.want {
				t.Errorf("%s's history: shift.reassigned %v, reason %q; want %q", c.name, ok, reason, c.want)
			}
		}
	})
}
