package main

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// journeyReport is one check's results, as far as the journey reads them.
type journeyReport struct {
	Outcome string `json:"outcome"`
	Results []struct {
		Rule   string `json:"rule"`
		Passed bool   `json:"passed"`
	} `json:"results"`
}

// failed reports whether a result of rule failed.
func (r journeyReport) failed(rule string) bool {
	for _, x := range r.Results {
		if x.Rule == rule && !x.Passed {
			return true
		}
	}
	return false
}

// journeyOpen is Open for me, as far as the journey reads it.
type journeyOpen struct {
	Shifts []struct {
		Shift struct {
			journeyVein
			Listing *struct {
				ID    string `json:"id"`
				State string `json:"state"`
			} `json:"listing"`
		} `json:"shift"`
		CanRequest bool          `json:"canRequest"`
		Requested  bool          `json:"requested"`
		Report     journeyReport `json:"report"`
	} `json:"shifts"`
}

// journeyListing is a listing, as far as the journey reads it.
type journeyListing struct {
	ID              string `json:"id"`
	State           string `json:"state"`
	Reason          string `json:"reason"`
	PickedRequestID string `json:"pickedRequestId"`
}

// journeyTrade is a shift's trade panel, as far as the journey reads it.
type journeyTrade struct {
	Listing    *journeyListing `json:"listing"`
	CanRequest bool            `json:"canRequest"`
	Requests   []struct {
		ID        string `json:"id"`
		State     string `json:"state"`
		Requester struct {
			Name string `json:"name"`
		} `json:"requester"`
	} `json:"requests"`
}

// journeyHistory is a shift's history, as far as the journey reads it.
type journeyHistory struct {
	journeyVein
	History []struct {
		Action string `json:"action"`
		Actor  string `json:"actor"`
	} `json:"history"`
}

// actions returns the history's actions, oldest first.
func (h journeyHistory) actions() []string {
	out := make([]string, 0, len(h.History))
	for _, e := range h.History {
		out = append(out, e.Action)
	}
	return out
}

// journeyPeople is the first page of the people list, as far as the
// journeys read it: their few people fit on it (AC-73).
type journeyPeople struct {
	People []struct {
		ID      string `json:"id"`
		StaffID string `json:"staffId"`
	} `json:"people"`
}

// journeyApprovals is the approvals queue, as far as the journey reads it.
type journeyApprovals struct {
	Approvals []struct {
		Listing journeyListing `json:"listing"`
		Picked  *struct {
			Name string `json:"name"`
		} `json:"picked"`
		Requests int `json:"requests"`
	} `json:"approvals"`
}

// AC-18, AC-20, AC-25, AC-26, AC-28, AC-29, AC-33 and AC-36, end to end: a
// nurse offers her shift, a colleague of her rank finds it open for her and
// requests it, a junior colleague sees it blocked and is refused, a nurse
// beyond the ward's trading boundary finds nothing, the nurse picks the
// request, and the ward's approver approves it from the queue, which the
// Org Admin above her sees empty: the colleague holds the shift, and both
// nurses are told, through the real vein-api server and database. Vitest
// checks the screens that send these calls (TradePanel.test.tsx,
// OpenForMe.test.tsx, Approvals.test.tsx).
//
// The subtests are one ordered sequence, each building on the ones before:
// never run them filtered with -run. The sequence stops at the first that
// fails, which reports the failure itself, and logs each step it skips. A
// step that needs an ID an earlier step carries fails at once if it is empty.
func TestAC36ANurseTradesAShiftEndToEnd(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "trd-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Trading Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if code == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	addr, _, _ := startServe(t, envOf(env))
	newBrowser := func() *browser {
		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
		t.Cleanup(b.client.CloseIdleConnections)
		return b
	}
	admin, rosa, malee, nok, suda, ploy := newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser()
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	// The month after now in Bangkok: its 10th is at least 10 days away. The
	// setup step reads the org's trade cutoff and checks it is clear of the
	// morning, and the roster step checks the org's zone is Bangkok.
	month := roster.MonthAt(time.Now(), loc).Next()
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			t.Logf("skipping %q: an earlier step failed", name)
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			admin.t, rosa.t, malee.t, nok.t, suda.t, ploy.t = t, t, t, t, t, t
			f(t)
		})
	}
	openForMonth := "/api/v1/open-shifts?from=" + month.Date(1) + "&to=" + month.Date(month.Days())
	openOf := func(b *browser) journeyOpen {
		_, raw := b.expect(http.MethodGet, openForMonth, nil, http.StatusOK)
		return decodeAs[journeyOpen](b.t, raw)
	}
	panelOf := func(b *browser, shiftID string) journeyTrade {
		_, raw := b.expect(http.MethodGet, "/api/v1/shifts/"+shiftID+"/trade", nil, http.StatusOK)
		return decodeAs[journeyTrade](b.t, raw)
	}
	historyOf := func(b *browser, shiftID string) journeyHistory {
		_, raw := b.expect(http.MethodGet, "/api/v1/shifts/"+shiftID, nil, http.StatusOK)
		return decodeAs[journeyHistory](b.t, raw)
	}
	kindsOf := func(b *browser) map[string]bool {
		_, raw := b.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		kinds := map[string]bool{}
		for _, n := range decodeAs[journeyNotices](b.t, raw).Notices {
			kinds[n.Kind] = true
		}
		return kinds
	}
	// need fails the step at once if an ID an earlier step carries is
	// empty, as it is when that step was filtered out with -run.
	need := func(t *testing.T, ids ...string) {
		t.Helper()
		for i := 0; i+1 < len(ids); i += 2 {
			if ids[i+1] == "" {
				t.Fatalf("%s is empty: run the whole sequence, not one step", ids[i])
			}
		}
	}

	var wardID, shiftID, listingID, requestID string
	people := map[string]string{}
	step("AC-05/the Org Admin sets up a ward, a ward beyond its boundary, their staff and roles", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		units := decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)
		if len(units) == 0 {
			t.Fatalf("units = %s, want the root unit", raw)
		}
		root := units[0]
		// The morning on the 10th starts at 08:00 Bangkok time; it must be
		// clear of the org's trade cutoff for the trade to be possible.
		_, raw = admin.expect(http.MethodGet, "/api/v1/settings", nil, http.StatusOK)
		cutoff := decodeAs[struct {
			TradeCutoffHours int `json:"tradeCutoffHours"`
		}](t, raw).TradeCutoffHours
		starts := time.Date(month.Year, month.Month, 10, 8, 0, 0, 0, loc)
		if closes := starts.Add(-time.Duration(cutoff) * time.Hour); !time.Now().Add(time.Hour).Before(closes) {
			t.Fatalf("trade cutoff = %d hours: the morning of %s closes to trades at %s, too soon for the journey",
				cutoff, month.Date(10), closes)
		}
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
		wardID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		// Ward 9 is a trading boundary of its own: Ward 5 is beyond its
		// staff's reach (AC-22 check 1).
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 9"}, http.StatusCreated)
		farID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		admin.expect(http.MethodPatch, "/api/v1/units/"+farID, map[string]bool{"boundary": true}, http.StatusOK)
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
		trackID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
			[]any{"N003", "Nok", "Nursing", "RN", "Ward 5"}, []any{"R001", "Rosa", "Nursing", "RN", "Ward 5"},
			[]any{"N004", "Ploy", "Nursing", "RN", "Ward 9"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[journeyPeople](t, raw).People {
			people[p.StaffID] = p.ID
		}
		for _, id := range []string{"N001", "N002", "N003", "N004", "R001"} {
			if people[id] == "" {
				t.Fatalf("people = %s, want %s imported", raw, id)
			}
		}
		for _, a := range []struct{ staffID, unitID, role string }{
			{"R001", wardID, "roster_manager"}, {"R001", wardID, "approver"}, {"N001", wardID, "staff"},
			{"N002", wardID, "staff"}, {"N003", wardID, "staff"}, {"N004", farID, "staff"},
		} {
			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": a.unitID,
				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
		}
		for _, who := range []struct {
			b       *browser
			staffID string
		}{{rosa, "R001"}, {malee, "N001"}, {suda, "N002"}, {nok, "N003"}, {ploy, "N004"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
	})

	step("AC-14/the Roster Manager rosters Malee's morning and publishes", func(t *testing.T) {
		need(t, "wardID", wardID)
		path := "/api/v1/units/" + wardID + "/rosters/" + month.String()
		_, raw := rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": month.Date(10),
			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N001"]}, http.StatusCreated)
		shiftID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = rosa.expect(http.MethodGet, path, nil, http.StatusOK)
		draft := decodeAs[journeyRoster](t, raw)
		if draft.TimeZone != "Asia/Bangkok" {
			t.Fatalf("roster zone = %q, want Asia/Bangkok: the journey's month and cutoff check assume it", draft.TimeZone)
		}
		rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		// Malee holds the morning before she offers it: her 10th is empty
		// after the trade because she gave it away, not because the query
		// misses it.
		_, raw = malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+month.Date(10)+"&to="+month.Date(10), nil, http.StatusOK)
		if got := decodeAs[journeyVeins](t, raw); len(got.Shifts) != 1 || got.Shifts[0].ID != shiftID {
			t.Errorf("Malee's 10th = %s, want her morning", raw)
		}
	})

	step("AC-26/Malee offers her morning, with a reason", func(t *testing.T) {
		need(t, "shiftID", shiftID)
		_, raw := malee.expect(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]string{"reason": "Family"},
			http.StatusCreated)
		l := decodeAs[journeyListing](t, raw)
		listingID = l.ID
		if l.State != "open" || l.Reason != "Family" {
			t.Errorf("listing = %s, want open, with Malee's reason", raw)
		}
		if p := panelOf(malee, shiftID); p.Listing == nil || p.Listing.ID != listingID || p.Listing.Reason != "Family" {
			t.Errorf("Malee's panel = %+v, want her open listing, with its reason", p)
		}
	})

	step("AC-20/AC-25/Nok finds it open for her; Suda, a PN, sees it blocked; Ploy, beyond reach, finds nothing", func(t *testing.T) {
		need(t, "shiftID", shiftID, "listingID", listingID)
		got := openOf(nok)
		if len(got.Shifts) != 1 || got.Shifts[0].Shift.ID != shiftID || !got.Shifts[0].CanRequest ||
			got.Shifts[0].Report.Outcome != "pass" || got.Shifts[0].Shift.Status != "open" || got.Shifts[0].Shift.Listing == nil ||
			got.Shifts[0].Shift.Listing.ID != listingID || got.Shifts[0].Requested {
			t.Errorf("Nok's open shifts = %+v, want Malee's morning, requestable", got)
		}
		got = openOf(suda)
		if len(got.Shifts) != 1 || got.Shifts[0].Shift.ID != shiftID || got.Shifts[0].CanRequest ||
			got.Shifts[0].Report.Outcome != "block" || !got.Shifts[0].Report.failed("eligibility") {
			t.Errorf("Suda's open shifts = %+v, want Malee's morning, blocked by its rank", got)
		}
		if got := openOf(malee); len(got.Shifts) != 0 {
			t.Errorf("Malee's open shifts = %+v, want none: her own is not open for her", got)
		}
		// Ploy is signed in, so her empty list is her reach, not her access.
		ploy.expect(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
		if got := openOf(ploy); len(got.Shifts) != 0 {
			t.Errorf("Ploy's open shifts = %+v, want none: Ward 5 is beyond her reach", got)
		}
		// Rosa approves and rosters, but does not trade: she sees the
		// listing with no results, and may not request it.
		got = openOf(rosa)
		if len(got.Shifts) != 1 || got.Shifts[0].CanRequest || len(got.Shifts[0].Report.Results) != 0 {
			t.Errorf("Rosa's open shifts = %+v, want Malee's morning, with an empty report, not requestable", got)
		}
		// Malee's reason is hers, not the requesters'.
		for _, b := range []*browser{nok, suda} {
			if p := panelOf(b, shiftID); p.Listing == nil || p.Listing.ID != listingID || p.Listing.Reason != "" {
				t.Errorf("panel = %+v, want the open listing, without its reason", p)
			}
		}
		if p := panelOf(nok, shiftID); !p.CanRequest {
			t.Errorf("Nok's panel = %+v, want Request open to her", p)
		}
		ploy.expect(http.MethodGet, "/api/v1/shifts/"+shiftID+"/trade", nil, http.StatusNotFound)
		ploy.expect(http.MethodGet, "/api/v1/shifts/"+shiftID, nil, http.StatusNotFound)
	})

	step("AC-28/Nok requests it; Suda is refused with her checks; Ploy finds no listing", func(t *testing.T) {
		need(t, "shiftID", shiftID, "listingID", listingID)
		_, raw := nok.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusCreated)
		made := decodeAs[struct {
			Request struct {
				ID    string `json:"id"`
				State string `json:"state"`
			} `json:"request"`
			Report journeyReport `json:"report"`
		}](t, raw)
		requestID = made.Request.ID
		if made.Request.State != "active" || made.Report.Outcome != "pass" {
			t.Errorf("Nok's request = %s, want active, every check passed", raw)
		}
		if got := openOf(nok); len(got.Shifts) != 1 || got.Shifts[0].Shift.ID != shiftID || !got.Shifts[0].Requested ||
			got.Shifts[0].CanRequest {
			t.Errorf("Nok's open shifts = %+v, want her request shown and no second Request", got)
		}
		_, raw = suda.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusConflict)
		refused := decodeAs[struct {
			Error struct {
				Code   string `json:"code"`
				Params struct {
					Report journeyReport `json:"report"`
				} `json:"params"`
			} `json:"error"`
		}](t, raw)
		if refused.Error.Code != "trade_blocked" || !refused.Error.Params.Report.failed("eligibility") {
			t.Errorf("Suda's request = %s, want trade_blocked by the eligibility check", raw)
		}
		ploy.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusNotFound)
		if !kindsOf(malee)["trade.requested"] {
			t.Error("Malee's notices lack trade.requested")
		}
		// Nok's request is in the history for her and the holder, not for
		// Suda, who is not concerned by it.
		if h := historyOf(nok, shiftID).actions(); !slices.Contains(h, "listing.released") || !slices.Contains(h, "request.created") {
			t.Errorf("Nok's history = %v, want the release and her request", h)
		}
		if h := historyOf(malee, shiftID).actions(); !slices.Contains(h, "request.created") {
			t.Errorf("Malee's history = %v, want Nok's request", h)
		}
		if h := historyOf(suda, shiftID).actions(); !slices.Contains(h, "listing.released") || slices.Contains(h, "request.created") {
			t.Errorf("Suda's history = %v, want the release and no one's request", h)
		}
	})

	step("AC-18/AC-29/Malee's trades ask her to pick, and she picks Nok", func(t *testing.T) {
		need(t, "shiftID", shiftID, "listingID", listingID, "requestID", requestID)
		_, raw := malee.expect(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK)
		mine := decodeAs[struct {
			Listings []struct {
				Listing  journeyListing `json:"listing"`
				Requests int            `json:"requests"`
			} `json:"listings"`
		}](t, raw)
		if len(mine.Listings) != 1 || mine.Listings[0].Listing.ID != listingID || mine.Listings[0].Requests != 1 ||
			mine.Listings[0].Listing.Reason != "Family" {
			t.Errorf("Malee's trades = %s, want her listing, with its reason and one request", raw)
		}
		_, raw = nok.expect(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK)
		theirs := decodeAs[struct {
			Requests []struct {
				Request struct {
					ID string `json:"id"`
				} `json:"request"`
			} `json:"requests"`
		}](t, raw)
		if len(theirs.Requests) != 1 || theirs.Requests[0].Request.ID != requestID {
			t.Errorf("Nok's trades = %s, want her request", raw)
		}
		if p := panelOf(malee, shiftID); len(p.Requests) != 1 || p.Requests[0].ID != requestID || p.Requests[0].Requester.Name != "Nok" ||
			p.Requests[0].State != "active" {
			t.Errorf("Malee's panel = %+v, want Nok's active request", p)
		}
		_, raw = malee.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/pick", map[string]string{"requestId": requestID}, http.StatusOK)
		picked := decodeAs[struct {
			Listing journeyListing `json:"listing"`
		}](t, raw)
		if picked.Listing.State != "pending" || picked.Listing.PickedRequestID != requestID {
			t.Errorf("the pick = %s, want the listing pending on Nok's request", raw)
		}
		// The picked requester and the routed approver are told, and Nok
		// now reads Malee's reason; Suda still does not.
		for _, b := range []*browser{nok, rosa} {
			if !kindsOf(b)["trade.picked"] {
				t.Error("notices lack trade.picked")
			}
		}
		if p := panelOf(nok, shiftID); p.Listing == nil || p.Listing.State != "pending" || p.Listing.Reason != "Family" {
			t.Errorf("Nok's panel = %+v, want the pending listing, with its reason", p)
		}
		if p := panelOf(suda, shiftID); p.Listing == nil || p.Listing.Reason != "" {
			t.Errorf("Suda's panel = %+v, want the listing, without its reason", p)
		}
	})

	step("AC-33/AC-36/the ward's approver approves from the queue", func(t *testing.T) {
		need(t, "listingID", listingID, "requestID", requestID)
		_, raw := rosa.expect(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK)
		queue := decodeAs[journeyApprovals](t, raw)
		if len(queue.Approvals) != 1 || queue.Approvals[0].Listing.ID != listingID || queue.Approvals[0].Picked == nil ||
			queue.Approvals[0].Picked.Name != "Nok" || queue.Approvals[0].Requests != 1 || queue.Approvals[0].Listing.Reason != "Family" {
			t.Fatalf("Rosa's queue = %s, want Malee's listing, Nok picked", raw)
		}
		// The Org Admin approves at the root, above Ward 5's nearest
		// approver: the trade is not routed to her (AC-33).
		_, raw = admin.expect(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK)
		if got := decodeAs[journeyApprovals](t, raw); len(got.Approvals) != 0 {
			t.Errorf("the Org Admin's queue = %s, want none", raw)
		}
		admin.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/approve", map[string]string{"requestId": requestID}, http.StatusForbidden)
		malee.expect(http.MethodGet, "/api/v1/approvals", nil, http.StatusForbidden)
		malee.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/approve", map[string]string{"requestId": requestID}, http.StatusForbidden)
		rosa.expect(http.MethodGet, "/api/v1/listings/"+listingID+"/decision", nil, http.StatusOK)
		_, raw = rosa.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/approve", map[string]string{"requestId": requestID}, http.StatusOK)
		if got := decodeAs[struct {
			Listing journeyListing `json:"listing"`
		}](t, raw); got.Listing.State != "approved" {
			t.Errorf("the approval = %s, want the listing approved", raw)
		}
		_, raw = rosa.expect(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK)
		if got := decodeAs[journeyApprovals](t, raw); len(got.Approvals) != 0 {
			t.Errorf("Rosa's queue = %s, want none left", raw)
		}
	})

	step("AC-36/Nok holds the shift, and both nurses are told", func(t *testing.T) {
		need(t, "shiftID", shiftID)
		got := historyOf(nok, shiftID)
		if got.Holder == nil || got.Holder.Name != "Nok" || got.Status != "traded" || !slices.Contains(got.actions(), "listing.approved") {
			t.Errorf("the shift = %+v, want Nok's, traded, its approval in its history", got)
		}
		for _, b := range []*browser{malee, nok} {
			if !kindsOf(b)["trade.approved"] {
				t.Error("notices lack trade.approved")
			}
		}
		if kindsOf(suda)["trade.approved"] || kindsOf(ploy)["trade.approved"] {
			t.Error("a bystander was told of the approval")
		}
		day := "/api/v1/my-shifts?from=" + month.Date(10) + "&to=" + month.Date(10)
		_, raw := nok.expect(http.MethodGet, day, nil, http.StatusOK)
		if got := decodeAs[journeyVeins](t, raw); len(got.Shifts) != 1 || got.Shifts[0].ID != shiftID {
			t.Errorf("Nok's 10th = %s, want the traded morning", raw)
		}
		_, raw = malee.expect(http.MethodGet, day, nil, http.StatusOK)
		if got := decodeAs[journeyVeins](t, raw); len(got.Shifts) != 0 {
			t.Errorf("Malee's 10th = %s, want nothing: she gave it away", raw)
		}
		if got := openOf(suda); len(got.Shifts) != 0 {
			t.Errorf("Suda's open shifts = %+v, want none: the trade is done", got)
		}
	})
}
