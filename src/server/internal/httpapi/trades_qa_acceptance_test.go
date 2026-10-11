package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qa091SetRule commits set for rule of the Nursing track at the root.
func (tr trading) qa091SetRule(t *testing.T, rule rules.Rule, set rules.Setting) {
	t.Helper()
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		_, err = rules.Set(ctx, tx, tree, tr.track.ID, rules.Row{UnitID: tr.org.RootUnitID, Rule: rule, Setting: set})
		return err
	})
}

// qa091Holder returns the committed holder of shift id.
func (tr trading) qa091Holder(t *testing.T, id string) string {
	t.Helper()
	var holder string
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		s, err := roster.GetShift(context.Background(), tx, id)
		holder = s.HolderID
		return err
	})
	return holder
}

// qa091Notices returns the kinds of c's notices over the API.
func qa091Notices(t *testing.T, c *client) []notice.Kind {
	t.Helper()
	b := decodeBody[noticesBody](t, c.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
	var kinds []notice.Kind
	for _, n := range b.Notices {
		kinds = append(kinds, n.Kind)
	}
	return kinds
}

// qa091Release releases shift id for c over the API with body.
func qa091Release(t *testing.T, c *client, id string, body any) listingBody {
	t.Helper()
	return decodeBody[listingBody](t, c.mustDo(http.MethodPost, "/api/v1/shifts/"+id+"/release", body, http.StatusCreated))
}

// qa091Ask has c request listing id over the API.
func qa091Ask(t *testing.T, c *client, id string) madeRequestBody {
	t.Helper()
	return decodeBody[madeRequestBody](t, c.mustDo(http.MethodPost, "/api/v1/listings/"+id+"/requests", nil, http.StatusCreated))
}

// qa091Failed returns the failing result of rule in b, if any.
func qa091Failed(b *reportBody, rule rules.Rule) (ruleResultBody, bool) {
	if b == nil {
		return ruleResultBody{}, false
	}
	for _, r := range b.Results {
		if r.Rule == rule && !r.Passed {
			return r, true
		}
	}
	return ruleResultBody{}, false
}

// AC-26: the on-top amount is kept, and the holder stays responsible.
func TestAC26QAReleaseKeepsTheHolderAndTheOnTop(t *testing.T) {
	tr := setUpTrading(t)
	panel := tradeOf(t, tr.annC, tr.annShift.ID)
	t.Run("AC-26/the panel shows the default toggles: on-top on, reason not required", func(t *testing.T) {
		if !panel.Toggles.OnTop || panel.Toggles.ReasonRequired {
			t.Errorf("toggles = %+v, want onTop on, reason off", panel.Toggles)
		}
	})
	l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{"onTop": 500})
	t.Run("AC-26/the listing is OPEN with its on-top amount", func(t *testing.T) {
		if l.State != "open" || l.OnTop != 500 {
			t.Errorf("listing = %+v, want open with onTop 500", l)
		}
		if got := tradeOf(t, tr.catC, tr.annShift.ID); got.Listing == nil || got.Listing.OnTop != 500 {
			t.Errorf("Cat's panel listing = %+v, want onTop 500", got.Listing)
		}
	})
	t.Run("AC-26/the holder stays responsible for the shift", func(t *testing.T) {
		if h := tr.qa091Holder(t, tr.annShift.ID); h != tr.ann.ID {
			t.Errorf("holder = %q, want Ann %q", h, tr.ann.ID)
		}
		if got := tradeOf(t, tr.annC, tr.annShift.ID); got.CanRelease {
			t.Errorf("Ann may release a listed shift: %+v", got)
		}
	})
	t.Run("AC-26/an on-top amount of exactly the most is allowed", func(t *testing.T) {
		got := qa091Release(t, tr.catC, tr.catShift.ID, map[string]any{"onTop": trade.MaxOnTop})
		if got.OnTop != trade.MaxOnTop {
			t.Errorf("listing = %+v, want onTop %d", got, trade.MaxOnTop)
		}
	})
}

// AC-26: the two toggles of the release.
func TestAC26QAReleaseFollowsTheToggles(t *testing.T) {
	tr := setUpTrading(t)
	tr.qa091SetRule(t, rules.Reason, rules.Setting{On: true})
	tr.qa091SetRule(t, rules.OnTop, rules.Setting{On: false})
	t.Run("AC-26/the panel shows reason required and on-top hidden", func(t *testing.T) {
		got := tradeOf(t, tr.annC, tr.annShift.ID)
		if !got.Toggles.ReasonRequired || got.Toggles.OnTop {
			t.Errorf("toggles = %+v, want reason required and onTop off", got.Toggles)
		}
	})
	t.Run("AC-26/a release without a reason is refused when one is required", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release", map[string]any{}),
			http.StatusUnprocessableEntity, "reason_required")
	})
	t.Run("AC-26/an on-top amount is refused when the field is off", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
			map[string]any{"onTop": 100, "reason": "Family"}), http.StatusUnprocessableEntity, "on_top_off")
	})
	t.Run("AC-26/a release with a reason and no on-top is OPEN", func(t *testing.T) {
		l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{"reason": "Family"})
		if l.State != "open" || l.Reason != "Family" || l.OnTop != 0 {
			t.Errorf("listing = %+v", l)
		}
	})
}

// AC-26 and AC-28: release and request stop at the trade cutoff, exactly.
func TestAC26QAReleaseAndRequestStopAtTheCutoff(t *testing.T) {
	tr := setUpTrading(t)
	annCutoff := tradeOf(t, tr.annC, tr.annShift.ID).CutoffAt
	catCutoff := tradeOf(t, tr.catC, tr.catShift.ID).CutoffAt
	if !annCutoff.Before(catCutoff) {
		t.Fatalf("cutoffs %v, %v: Ann's should come first", annCutoff, catCutoff)
	}
	tr.clock.advance(annCutoff.Sub(tr.clock.Now()))
	// Weeks pass: sign in again.
	tr.annC, tr.catC = tr.signedIn(t, tr.ann), tr.signedIn(t, tr.cat)
	t.Run("AC-26/at the cutoff the holder may not release", func(t *testing.T) {
		if got := tradeOf(t, tr.annC, tr.annShift.ID); got.CanRelease {
			t.Errorf("trade = %+v, want no canRelease at the cutoff", got)
		}
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release", map[string]any{}),
			http.StatusConflict, "cutoff_passed")
	})
	tr.clock.advance(catCutoff.Add(-time.Second).Sub(tr.clock.Now()))
	tr.annC, tr.catC = tr.signedIn(t, tr.ann), tr.signedIn(t, tr.cat)
	var l listingBody
	t.Run("AC-26/a second before the cutoff the holder may release", func(t *testing.T) {
		if got := tradeOf(t, tr.catC, tr.catShift.ID); !got.CanRelease {
			t.Errorf("trade = %+v, want canRelease a second before the cutoff", got)
		}
		l = qa091Release(t, tr.catC, tr.catShift.ID, map[string]any{})
	})
	if l.ID == "" {
		t.Fatal("no listing")
	}
	tr.clock.advance(time.Second)
	t.Run("AC-28/at the cutoff no one may request", func(t *testing.T) {
		if got := tradeOf(t, tr.annC, tr.catShift.ID); got.CanRequest {
			t.Errorf("trade = %+v, want no canRequest at the cutoff", got)
		}
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "cutoff_passed")
	})
}

// AC-26: a shift of a roster that is not published has no trade.
func TestAC26QADraftShiftHasNoTrade(t *testing.T) {
	tr := setUpTrading(t)
	next := tr.month.Next()
	draft := decodeBody[shiftBody](t, tr.manager.mustDo(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/rosters/"+next.String()+"/shifts",
		map[string]string{"date": next.Date(10), "shiftTypeId": tr.morning.ID, "holderId": tr.ann.ID}, http.StatusCreated))
	t.Run("AC-26/a Draft's shift is not found for release or its panel", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/shifts/"+draft.ID+"/release", map[string]any{}), http.StatusNotFound, "not_found")
		expectError(t, tr.annC.do(http.MethodGet, "/api/v1/shifts/"+draft.ID+"/trade", nil), http.StatusNotFound, "not_found")
	})
}

// AC-25: the panel of a shift the person cannot book shows every failing
// check with its limit and actual value, and no request.
func TestAC25QAThePanelShowsEveryFailingCheck(t *testing.T) {
	tr := setUpTrading(t)
	// Cat's night before Ann's morning: 20 hours' duty, blocked above 12.
	tr.addShift(t, tr.cat, tr.night, 9)
	l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{})
	// And the shift now needs a Senior RN, which Cat is not.
	tr.exec(t, "UPDATE shifts SET min_rank_id = $2 WHERE id = $1", tr.annShift.ID, tr.track.Ranks[1].ID)
	got := tradeOf(t, tr.catC, tr.annShift.ID)
	t.Run("AC-25/Request is unavailable", func(t *testing.T) {
		if got.CanRequest || got.MyReport == nil || got.MyReport.Outcome != "block" {
			t.Errorf("trade = %+v, want block and no canRequest", got)
		}
	})
	t.Run("AC-25/the duty failure shows its limit and actual value", func(t *testing.T) {
		r, ok := qa091Failed(got.MyReport, rules.Duty)
		if !ok || r.Limit != "720" || r.Actual != "1200" {
			t.Errorf("duty = %+v, %v; want failing, 1200 of 720", r, ok)
		}
	})
	t.Run("AC-25/the eligibility failure shows its limit and actual value", func(t *testing.T) {
		r, ok := qa091Failed(got.MyReport, rules.Eligibility)
		if !ok || r.Limit == "" || r.Actual == "" {
			t.Errorf("eligibility = %+v, %v; want failing with limit and actual", r, ok)
		}
	})
	t.Run("AC-25/every failing check is shown", func(t *testing.T) {
		n := 0
		for _, r := range got.MyReport.Results {
			if !r.Passed {
				n++
			}
		}
		if n < 2 {
			t.Errorf("failing results = %d, want at least duty and eligibility: %+v", n, got.MyReport.Results)
		}
	})
	t.Run("AC-25/the request is refused", func(t *testing.T) {
		expectError(t, tr.catC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "trade_blocked")
	})
}

// AC-28: each person sees only their own request and results.
func TestAC28QAEachPersonSeesOnlyTheirOwnRequest(t *testing.T) {
	tr := setUpTrading(t)
	l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{})
	cat := qa091Ask(t, tr.catC, l.ID)
	dee := qa091Ask(t, tr.deeC, l.ID)
	for _, c := range []struct {
		name string
		c    *client
		want string
	}{{"Cat", tr.catC, cat.Request.ID}, {"Dee", tr.deeC, dee.Request.ID}} {
		t.Run("AC-28/"+c.name+" sees her own request only", func(t *testing.T) {
			got := tradeOf(t, c.c, tr.annShift.ID)
			if got.MyRequest == nil || got.MyRequest.ID != c.want || len(got.Requests) != 0 || got.CanRequest {
				t.Errorf("trade = %+v, want only her own request %s", got, c.want)
			}
		})
	}
	t.Run("AC-28/the withdrawal is the requester's own", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/requests/"+cat.Request.ID+"/withdraw", nil), http.StatusForbidden, "not_requester")
	})
	t.Run("AC-28/after withdrawing, the panel has no live request of hers", func(t *testing.T) {
		tr.catC.mustDo(http.MethodPost, "/api/v1/requests/"+cat.Request.ID+"/withdraw", nil, http.StatusOK)
		if got := tradeOf(t, tr.catC, tr.annShift.ID); got.MyRequest != nil {
			t.Errorf("myRequest = %+v, want none", got.MyRequest)
		}
		if got := tradeOf(t, tr.annC, tr.annShift.ID); len(got.Requests) != 1 || got.Requests[0].ID != dee.Request.ID {
			t.Errorf("holder's requests = %+v, want Dee's only", got.Requests)
		}
	})
}

// AC-29 and AC-41: the holder sees each request's outcome; Warn and
// Override allow the request and the pick, Off is not checked, and the pick
// tells the requester and the approvers.
func TestAC29QASeveritiesAndThePick(t *testing.T) {
	for _, c := range []struct {
		severity rules.Severity
		outcome  string
	}{{rules.Override, "override"}, {rules.Warn, "warn"}, {rules.Off, "pass"}} {
		t.Run("AC-41/"+string(c.severity), func(t *testing.T) {
			tr := setUpTrading(t)
			// One hour's duty at most: Ann's eight-hour morning fails it.
			tr.qa091SetRule(t, rules.Duty, rules.Setting{Severity: c.severity, Limit: 60})
			l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{})
			panel := tradeOf(t, tr.catC, tr.annShift.ID)
			if !panel.CanRequest || panel.MyReport == nil || string(panel.MyReport.Outcome) != c.outcome {
				t.Errorf("AC-41: Cat's panel = %+v, want canRequest and %s", panel, c.outcome)
			}
			made := qa091Ask(t, tr.catC, l.ID)
			if string(made.Report.Outcome) != c.outcome {
				t.Errorf("AC-41: request report = %+v, want %s", made.Report, c.outcome)
			}
			_, failed := qa091Failed(&made.Report, rules.Duty)
			if c.severity == rules.Off && failed {
				t.Errorf("AC-41: an Off rule was checked: %+v", made.Report)
			}
			if c.severity != rules.Off && !failed {
				t.Errorf("AC-41: duty did not fail at %s: %+v", c.severity, made.Report)
			}
			holder := tradeOf(t, tr.annC, tr.annShift.ID)
			if len(holder.Requests) != 1 || holder.Requests[0].Report == nil || string(holder.Requests[0].Report.Outcome) != c.outcome {
				t.Errorf("AC-29: holder's requests = %+v, want one with %s", holder.Requests, c.outcome)
			} else if c.severity != rules.Off {
				if r, ok := qa091Failed(holder.Requests[0].Report, rules.Duty); !ok || r.Limit != "60" || r.Actual != "480" {
					t.Errorf("AC-29: holder's duty detail = %+v, %v; want 480 of 60", r, ok)
				}
			}
			picked := decodeBody[pickedBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick",
				map[string]string{"requestId": made.Request.ID}, http.StatusOK))
			if picked.Listing.State != "pending" || string(picked.Report.Outcome) != c.outcome {
				t.Errorf("AC-29: pick = %+v, want pending with %s", picked, c.outcome)
			}
			if n := count(tr.noticed(t, tr.cat), notice.KindTradePicked); n != 1 {
				t.Errorf("AC-29: Cat has %d picked notices, want 1", n)
			}
			if n := count(qa091Notices(t, tr.approver), notice.KindTradePicked); n != 1 {
				t.Errorf("AC-29: the approver has %d picked notices, want 1", n)
			}
		})
	}
}

// AC-30: cancelling an OPEN listing declines every active request and tells
// the requesters; cancelling a PENDING one also tells the approvers.
func TestAC30QACancelDeclinesAndTellsEveryone(t *testing.T) {
	t.Run("AC-30/an OPEN listing with requests", func(t *testing.T) {
		tr := setUpTrading(t)
		l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{})
		cat := qa091Ask(t, tr.catC, l.ID)
		dee := qa091Ask(t, tr.deeC, l.ID)
		got := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK))
		if got.State != "cancelled" {
			t.Errorf("listing = %+v, want cancelled", got)
		}
		for _, id := range []string{cat.Request.ID, dee.Request.ID} {
			if r := tr.request(t, id); r.State != trade.RequestDeclined {
				t.Errorf("request %s = %s, want declined", id, r.State)
			}
		}
		for _, p := range []struct {
			name string
			c    *client
		}{{"Cat", tr.catC}, {"Dee", tr.deeC}} {
			if n := count(qa091Notices(t, p.c), notice.KindTradeCancelled); n != 1 {
				t.Errorf("%s has %d cancellation notices, want 1", p.name, n)
			}
		}
		if h := tr.qa091Holder(t, tr.annShift.ID); h != tr.ann.ID {
			t.Errorf("holder = %q, want Ann", h)
		}
	})
	t.Run("AC-30/a PENDING listing", func(t *testing.T) {
		tr := setUpTrading(t)
		l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{})
		cat := qa091Ask(t, tr.catC, l.ID)
		dee := qa091Ask(t, tr.deeC, l.ID)
		tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": cat.Request.ID}, http.StatusOK)
		got := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK))
		if got.State != "cancelled" {
			t.Errorf("listing = %+v, want cancelled", got)
		}
		for _, id := range []string{cat.Request.ID, dee.Request.ID} {
			if r := tr.request(t, id); r.State != trade.RequestDeclined {
				t.Errorf("request %s = %s, want declined", id, r.State)
			}
		}
		if n := count(qa091Notices(t, tr.approver), notice.KindTradeCancelled); n != 1 {
			t.Errorf("the approver has %d cancellation notices, want 1", n)
		}
		if n := count(qa091Notices(t, tr.catC), notice.KindTradeCancelled); n != 1 {
			t.Errorf("Cat has %d cancellation notices, want 1", n)
		}
	})
}

// AC-52: a pick and a withdrawal, and a request and a cancel, conflict:
// the first wins and the second is told "already decided".
func TestAC52QAConflictingActionsOnOneListing(t *testing.T) {
	tr := setUpTrading(t)
	l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{})
	cat := qa091Ask(t, tr.catC, l.ID)
	t.Run("AC-52/a withdrawal first, then the pick is already decided", func(t *testing.T) {
		tr.catC.mustDo(http.MethodPost, "/api/v1/requests/"+cat.Request.ID+"/withdraw", nil, http.StatusOK)
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": cat.Request.ID}),
			http.StatusConflict, "already_decided")
		if got := tradeOf(t, tr.annC, tr.annShift.ID); got.Listing == nil || got.Listing.State != "open" {
			t.Errorf("listing = %+v, want still open", got.Listing)
		}
	})
	t.Run("AC-52/a cancel first, then a request is already decided", func(t *testing.T) {
		tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK)
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "already_decided")
	})
}

// AC-58: permissions are enforced on the server, and unknown or foreign
// ids are not found.
func TestAC58QATradePermissionsAndUnknownIDs(t *testing.T) {
	tr := setUpTrading(t)
	l := qa091Release(t, tr.annC, tr.annShift.ID, map[string]any{})
	made := qa091Ask(t, tr.catC, l.ID)
	t.Run("AC-58/a person without trade.participate cannot pick, cancel or withdraw", func(t *testing.T) {
		expectError(t, tr.nobody.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": made.Request.ID}),
			http.StatusForbidden, "forbidden")
		expectError(t, tr.nobody.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil), http.StatusForbidden, "forbidden")
		expectError(t, tr.nobody.do(http.MethodPost, "/api/v1/requests/"+made.Request.ID+"/withdraw", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-58/a person without trade.participate may not request from the panel", func(t *testing.T) {
		resp := tr.nobody.do(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID+"/trade", nil)
		if resp.StatusCode == http.StatusOK {
			if got := decodeBody[tradeBody](t, readBody(t, resp)); got.CanRequest || got.CanRelease {
				t.Errorf("trade = %+v, want neither canRequest nor canRelease", got)
			}
		} else if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusForbidden {
			t.Errorf("status = %d, want 200, 403 or 404", resp.StatusCode)
		}
	})
	t.Run("AC-58/signed out, the trade routes answer 401", func(t *testing.T) {
		resp := tr.client(t).do(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID+"/trade", nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", resp.StatusCode)
		}
	})
	const unknown = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"
	for _, c := range []struct {
		name, method, path string
		body               any
	}{
		{"panel of an unknown shift", http.MethodGet, "/api/v1/shifts/" + unknown + "/trade", nil},
		{"release of an unknown shift", http.MethodPost, "/api/v1/shifts/" + unknown + "/release", map[string]any{}},
		{"request of an unknown listing", http.MethodPost, "/api/v1/listings/" + unknown + "/requests", nil},
		{"cancel of an unknown listing", http.MethodPost, "/api/v1/listings/" + unknown + "/cancel", nil},
		{"pick of an unknown request", http.MethodPost, "/api/v1/listings/" + l.ID + "/pick", map[string]string{"requestId": unknown}},
		{"withdrawal of an unknown request", http.MethodPost, "/api/v1/requests/" + unknown + "/withdraw", nil},
		{"panel of a malformed id", http.MethodGet, "/api/v1/shifts/not-a-uuid/trade", nil},
	} {
		t.Run("AC-58/"+c.name+" is not found", func(t *testing.T) {
			expectError(t, tr.annC.do(c.method, c.path, c.body), http.StatusNotFound, "not_found")
		})
	}
	t.Run("AC-58/another organisation's request is not picked into this listing", func(t *testing.T) {
		other := setUpTrading(t)
		ol := qa091Release(t, other.annC, other.annShift.ID, map[string]any{})
		om := qa091Ask(t, other.catC, ol.ID)
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": om.Request.ID}),
			http.StatusNotFound, "not_found")
		if r := tr.request(t, made.Request.ID); r.State != trade.RequestActive {
			t.Errorf("Cat's request = %s, want still active", r.State)
		}
	})
}
