package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa097Result is one rule result, with the fields AC-25 and AC-42 show.
type qa097Result struct {
	Rule   string `json:"rule"`
	Side   string `json:"side"`
	Passed bool   `json:"passed"`
	Limit  string `json:"limit"`
	Actual string `json:"actual"`
	Detail string `json:"detail"`
}

// qa097Report is one check's report.
type qa097Report struct {
	Outcome string        `json:"outcome"`
	Results []qa097Result `json:"results"`
}

// qa097Shift is a Vein, with every field a list row shows (AC-20).
type qa097Shift struct {
	ID          string `json:"id"`
	UnitID      string `json:"unitId"`
	Date        string `json:"date"`
	ShiftTypeID string `json:"shiftTypeId"`
	StartsAt    string `json:"startsAt"`
	EndsAt      string `json:"endsAt"`
	Status      string `json:"status"`
	Holder      *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"holder"`
	Listing *struct {
		ID    string `json:"id"`
		State string `json:"state"`
		OnTop int    `json:"onTop"`
	} `json:"listing"`
}

// qa097Open is Open for me.
type qa097Open struct {
	Shifts []struct {
		Shift      qa097Shift  `json:"shift"`
		CanRequest bool        `json:"canRequest"`
		Requested  bool        `json:"requested"`
		Report     qa097Report `json:"report"`
	} `json:"shifts"`
}

// qa097Request is a trade request.
type qa097Request struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Reason    string `json:"reason"`
	Requester struct {
		Name string `json:"name"`
	} `json:"requester"`
	Report *qa097Report `json:"report"`
}

// qa097Trade is a shift's trade panel.
type qa097Trade struct {
	Listing *struct {
		ID    string `json:"id"`
		State string `json:"state"`
		OnTop int    `json:"onTop"`
	} `json:"listing"`
	CanRequest bool           `json:"canRequest"`
	MyRequest  *qa097Request  `json:"myRequest"`
	MyReport   *qa097Report   `json:"myReport"`
	Requests   []qa097Request `json:"requests"`
}

// TestAC36QATradeJourneyBoundaries runs a second trade through the real
// vein-api server and database, and proves what the developer's journey
// leaves unasserted: the row fields of Open for me (AC-20), a failing check's
// limit and actual value on the list and the panel (AC-25), the holder
// staying responsible after release, with an on-top amount (AC-26), the
// requester's results before confirming, one active request per listing and
// withdrawal (AC-28), each request's outcome for the holder (AC-29), an
// approver at the root not routed past the ward's (AC-33), and on approval
// the other requests declined and the results saved with the decision
// (AC-36).
//
// The subtests are one ordered sequence: never run them filtered with -run.
func TestAC36QATradeJourneyBoundaries(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "qa97-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "QA Trading Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if code == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatal(err)
	}
	addr, _, _ := startServe(t, envOf(env))
	newBrowser := func() *browser {
		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
		t.Cleanup(b.client.CloseIdleConnections)
		return b
	}
	admin, rosa, vera, malee, nok, kai, lek, suda := newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser(),
		newBrowser(), newBrowser()
	all := []*browser{admin, rosa, vera, malee, nok, kai, lek, suda}
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	month := roster.MonthAt(time.Now(), loc).Next()
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			for _, b := range all {
				b.t = t
			}
			f(t)
		})
	}
	openOf := func(b *browser) qa097Open {
		_, raw := b.expect(http.MethodGet, "/api/v1/open-shifts?from="+month.Date(1)+"&to="+month.Date(month.Days()), nil, http.StatusOK)
		return decodeAs[qa097Open](b.t, raw)
	}
	var shiftID, listingID string
	panelOf := func(b *browser) qa097Trade {
		_, raw := b.expect(http.MethodGet, "/api/v1/shifts/"+shiftID+"/trade", nil, http.StatusOK)
		return decodeAs[qa097Trade](b.t, raw)
	}
	shiftOf := func(b *browser) qa097Shift {
		_, raw := b.expect(http.MethodGet, "/api/v1/shifts/"+shiftID, nil, http.StatusOK)
		return decodeAs[qa097Shift](b.t, raw)
	}
	kindsOf := func(b *browser) map[string]bool {
		_, raw := b.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		kinds := map[string]bool{}
		for _, n := range decodeAs[journeyNotices](b.t, raw).Notices {
			kinds[n.Kind] = true
		}
		return kinds
	}
	queueOf := func(b *browser) journeyApprovals {
		_, raw := b.expect(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK)
		return decodeAs[journeyApprovals](b.t, raw)
	}
	request := func(b *browser) qa097Request {
		_, raw := b.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusCreated)
		return decodeAs[struct {
			Request qa097Request `json:"request"`
		}](b.t, raw).Request
	}

	var wardID, rootID, typeID string
	people := map[string]string{}
	step("AC-05/the Org Admin sets up a ward, its staff, and an approver at the root", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		rootID = decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)[0].ID
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": rootID, "name": "Ward 5"}, http.StatusCreated)
		wardID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
		trackID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
			[]any{"N003", "Nok", "Nursing", "RN", "Ward 5"}, []any{"N005", "Kai", "Nursing", "RN", "Ward 5"},
			[]any{"N006", "Lek", "Nursing", "RN", "Ward 5"}, []any{"R001", "Rosa", "Nursing", "RN", "Ward 5"},
			[]any{"V001", "Vera", "Nursing", "RN", "Ward 5"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			people[p.StaffID] = p.ID
		}
		for _, a := range []struct{ staffID, unitID, role string }{
			{"R001", wardID, "roster_manager"}, {"R001", wardID, "approver"}, {"V001", rootID, "approver"},
			{"N001", wardID, "staff"}, {"N002", wardID, "staff"}, {"N003", wardID, "staff"},
			{"N005", wardID, "staff"}, {"N006", wardID, "staff"},
		} {
			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": a.unitID,
				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
		}
		for _, who := range []struct {
			b       *browser
			staffID string
		}{{rosa, "R001"}, {vera, "V001"}, {malee, "N001"}, {suda, "N002"}, {nok, "N003"}, {kai, "N005"}, {lek, "N006"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
	})

	step("AC-14/the Roster Manager rosters Malee's morning and publishes", func(t *testing.T) {
		path := "/api/v1/units/" + wardID + "/rosters/" + month.String()
		typeID = typeOf(t, rosa, "ช")
		_, raw := rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": month.Date(10),
			"shiftTypeId": typeID, "holderId": people["N001"]}, http.StatusCreated)
		shiftID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = rosa.expect(http.MethodGet, path, nil, http.StatusOK)
		draft := decodeAs[journeyRoster](t, raw)
		rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
	})

	step("AC-26/Malee releases with an on-top amount, and stays responsible for the shift", func(t *testing.T) {
		_, raw := malee.expect(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]any{"onTop": 300, "reason": "Family"},
			http.StatusCreated)
		l := decodeAs[struct {
			ID    string `json:"id"`
			State string `json:"state"`
			OnTop int    `json:"onTop"`
		}](t, raw)
		listingID = l.ID
		if listingID == "" || l.State != "open" || l.OnTop != 300 {
			t.Fatalf("the release = %s, want an open listing with 300 baht on top", raw)
		}
		if s := shiftOf(malee); s.Holder == nil || s.Holder.ID != people["N001"] || s.Status != "open" ||
			s.Listing == nil || s.Listing.ID != listingID {
			t.Errorf("the released shift = %+v, want still Malee's, open, with its listing", s)
		}
		_, raw = malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+month.Date(10)+"&to="+month.Date(10), nil, http.StatusOK)
		if got := decodeAs[journeyVeins](t, raw); len(got.Shifts) != 1 || got.Shifts[0].ID != shiftID {
			t.Errorf("Malee's 10th after the release = %s, want her morning still hers", raw)
		}
		// AC-27's refusal is not in scope; a second release must not
		// create a second listing either way.
		malee.expect(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]any{}, http.StatusConflict)
	})

	step("AC-20/Nok's Open for me row shows type, times, unit, holder, status and on-top", func(t *testing.T) {
		got := openOf(nok)
		if len(got.Shifts) != 1 {
			t.Fatalf("Nok's open shifts = %+v, want Malee's morning", got)
		}
		s := got.Shifts[0].Shift
		if s.ID != shiftID || s.ShiftTypeID != typeID || s.UnitID != wardID || s.Date != month.Date(10) ||
			s.StartsAt == "" || s.EndsAt == "" || s.Holder == nil || s.Holder.Name != "Malee" || s.Status != "open" ||
			s.Listing == nil || s.Listing.OnTop != 300 {
			t.Errorf("Nok's row = %+v, want the morning's type, times, Ward 5, Malee, open and 300 on top", s)
		}
		start, err1 := time.Parse(time.RFC3339, s.StartsAt)
		end, err2 := time.Parse(time.RFC3339, s.EndsAt)
		if err1 != nil || err2 != nil || end.Sub(start) != 8*time.Hour || start.In(loc).Format("15:04") != "08:00" {
			t.Errorf("Nok's row times = %s to %s, want 08:00 for 8 hours in Bangkok", s.StartsAt, s.EndsAt)
		}
	})

	step("AC-25/Suda's list and panel show the failing check with its limit and actual value, and Request disabled", func(t *testing.T) {
		got := openOf(suda)
		if len(got.Shifts) != 1 || got.Shifts[0].CanRequest {
			t.Fatalf("Suda's open shifts = %+v, want Malee's morning, not requestable", got)
		}
		check := func(where string, r *qa097Report) {
			t.Helper()
			if r == nil || r.Outcome != "block" {
				t.Errorf("%s report = %+v, want block", where, r)
				return
			}
			failing := 0
			for _, x := range r.Results {
				if x.Passed {
					continue
				}
				failing++
				if x.Limit == "" || x.Actual == "" || x.Limit == x.Actual {
					t.Errorf("%s failing result %+v, want its limit and actual value, which differ", where, x)
				}
				if x.Rule == "eligibility" && x.Detail == "" {
					t.Errorf("%s eligibility failure %+v, want the check it names", where, x)
				}
			}
			if failing == 0 {
				t.Errorf("%s report = %+v, want a failing check shown", where, r)
			}
		}
		check("Suda's Open for me", &got.Shifts[0].Report)
		p := panelOf(suda)
		if p.CanRequest || p.Listing == nil || p.Listing.ID != listingID {
			t.Errorf("Suda's panel = %+v, want the listing, with Request disabled", p)
		}
		check("Suda's panel", p.MyReport)
	})

	var nokReq, kaiReq, lekReq qa097Request
	step("AC-28/Nok sees her results before confirming, requests once only; Lek withdraws", func(t *testing.T) {
		p := panelOf(nok)
		if !p.CanRequest || p.MyRequest != nil || p.MyReport == nil || p.MyReport.Outcome != "pass" || len(p.MyReport.Results) == 0 {
			t.Fatalf("Nok's panel before requesting = %+v, want Request open, with her passing results", p)
		}
		for _, x := range p.MyReport.Results {
			if !x.Passed {
				t.Errorf("Nok's result %+v, want passed", x)
			}
		}
		nokReq = request(nok)
		if nokReq.State != "active" {
			t.Errorf("Nok's request = %+v, want active", nokReq)
		}
		// At most one active request per person and listing.
		nok.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusConflict)
		if p := panelOf(nok); p.MyRequest == nil || p.MyRequest.ID != nokReq.ID || p.MyRequest.State != "active" {
			t.Errorf("Nok's panel after requesting = %+v, want her one active request", p)
		}
		if got := openOf(nok); len(got.Shifts) != 1 || !got.Shifts[0].Requested {
			t.Errorf("Nok's open shifts = %+v, want the morning marked requested", got)
		}
		kaiReq = request(kai)
		lekReq = request(lek)
		_, raw := lek.expect(http.MethodPost, "/api/v1/requests/"+lekReq.ID+"/withdraw", nil, http.StatusOK)
		if got := decodeAs[qa097Request](t, raw); got.State != "withdrawn" {
			t.Errorf("Lek's withdrawal = %s, want withdrawn", raw)
		}
		// Another person may not withdraw Nok's request.
		if resp, raw := kai.do(http.MethodPost, "/api/v1/requests/"+nokReq.ID+"/withdraw", nil); resp.StatusCode < 400 {
			t.Errorf("Kai withdrawing Nok's request answered %d %s, want a refusal", resp.StatusCode, raw)
		}
	})

	step("AC-29/Malee sees each live request with its outcome and results, picks Nok, and the routed approver is told", func(t *testing.T) {
		p := panelOf(malee)
		live := map[string]qa097Request{}
		for _, r := range p.Requests {
			if r.State == "active" {
				live[r.Requester.Name] = r
			}
		}
		if len(live) != 2 || live["Nok"].ID != nokReq.ID || live["Kai"].ID != kaiReq.ID {
			t.Fatalf("Malee's panel requests = %+v, want Nok's and Kai's live, not Lek's withdrawn", p.Requests)
		}
		for name, r := range live {
			if r.Report == nil || r.Report.Outcome != "pass" || len(r.Report.Results) == 0 {
				t.Errorf("%s's request in Malee's panel = %+v, want its outcome and rule detail", name, r)
			}
		}
		_, raw := malee.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/pick", map[string]string{"requestId": nokReq.ID}, http.StatusOK)
		if got := decodeAs[struct {
			Listing journeyListing `json:"listing"`
		}](t, raw); got.Listing.State != "pending" || got.Listing.PickedRequestID != nokReq.ID {
			t.Errorf("the pick = %s, want pending on Nok's request", raw)
		}
		if s := shiftOf(malee); s.Status != "pending" || s.Holder == nil || s.Holder.Name != "Malee" {
			t.Errorf("the picked shift = %+v, want pending, still Malee's", s)
		}
		if !kindsOf(rosa)["trade.picked"] {
			t.Error("Rosa's notices lack trade.picked")
		}
	})

	step("AC-33/the approver at the root is not routed past the ward's own", func(t *testing.T) {
		if q := queueOf(rosa); len(q.Approvals) != 1 || q.Approvals[0].Listing.ID != listingID {
			t.Fatalf("Rosa's queue = %+v, want Malee's listing", q)
		}
		if q := queueOf(vera); len(q.Approvals) != 0 {
			t.Errorf("Vera's queue = %+v, want none: Ward 5 has its own approver", q)
		}
		if kindsOf(vera)["trade.picked"] {
			t.Error("Vera was told of the pick, want only the ward's approver told")
		}
	})

	step("AC-36/Rosa approves: Nok holds it, Kai's request is declined, the results are saved with the decision", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, "/api/v1/listings/"+listingID+"/decision", nil, http.StatusOK)
		dec := decodeAs[struct {
			Requests []qa097Request `json:"requests"`
		}](t, raw)
		rechecked := false
		for _, r := range dec.Requests {
			if r.ID == nokReq.ID && r.Report != nil && r.Report.Outcome == "pass" && len(r.Report.Results) > 0 {
				rechecked = true
			}
		}
		if !rechecked {
			t.Errorf("Rosa's decision = %s, want Nok's request with its checks run again", raw)
		}
		_, raw = rosa.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/approve", map[string]string{"requestId": nokReq.ID}, http.StatusOK)
		if got := decodeAs[struct {
			Listing journeyListing `json:"listing"`
		}](t, raw); got.Listing.State != "approved" {
			t.Errorf("the approval = %s, want approved", raw)
		}
		if s := shiftOf(nok); s.Holder == nil || s.Holder.ID != people["N003"] || s.Status != "traded" {
			t.Errorf("the shift = %+v, want Nok's, traded", s)
		}
		_, raw = kai.expect(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK)
		kaiTrades := decodeAs[struct {
			Requests []struct {
				Request qa097Request `json:"request"`
			} `json:"requests"`
		}](t, raw)
		kaiState := ""
		for _, r := range kaiTrades.Requests {
			if r.Request.ID == kaiReq.ID {
				kaiState = r.Request.State
			}
		}
		if p := panelOf(kai); p.MyRequest != nil && p.MyRequest.ID == kaiReq.ID {
			kaiState = p.MyRequest.State
		}
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			var state string
			if err := tx.QueryRow(ctx, `SELECT state FROM trade_requests WHERE id = $1`, kaiReq.ID).Scan(&state); err != nil {
				return err
			}
			if state != "declined" || (kaiState != "" && kaiState != "declined") {
				t.Errorf("Kai's request = %q in the database, %q over the API, want declined", state, kaiState)
			}
			if err := tx.QueryRow(ctx, `SELECT state FROM trade_requests WHERE id = $1`, lekReq.ID).Scan(&state); err != nil {
				return err
			}
			if state != "withdrawn" {
				t.Errorf("Lek's request = %q, want still withdrawn", state)
			}
			var outcome, decidedBy, holder, taker string
			var results []byte
			if err := tx.QueryRow(ctx, `SELECT outcome, decided_by::text, holder_id::text, taker_id::text, results
				FROM trade_decisions WHERE listing_id = $1`, listingID).Scan(&outcome, &decidedBy, &holder, &taker, &results); err != nil {
				return err
			}
			var saved []map[string]any
			if err := json.Unmarshal(results, &saved); err != nil {
				return err
			}
			if outcome != "approved" || decidedBy != people["R001"] || holder != people["N001"] || taker != people["N003"] || len(saved) == 0 {
				t.Errorf("the decision = %s by %s, %s to %s, %d results; want approved by Rosa, Malee to Nok, with the results",
					outcome, decidedBy, holder, taker, len(saved))
			}
			return nil
		})
	})
}
