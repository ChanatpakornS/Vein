package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// trading is a rostered organisation whose Ann, Cat and Dee hold Staff at
// home, so they trade, each signed in, with Ward 5A's roster published:
// Ann's morning on the 10th and Cat's on the 12th.
type trading struct {
	rostered
	annC, catC, deeC *client
	annShift         shiftBody
	catShift         shiftBody
}

func setUpTrading(t *testing.T) trading {
	t.Helper()
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	tr := trading{rostered: r}
	for _, p := range []struct {
		home string
		id   string
	}{{r.ward.ID, r.ann.ID}, {r.ward.ID, r.cat.ID}, {r.surgery.ID, r.dee.ID}} {
		r.assign(t, p.id, p.home, rbac.RoleRef{Builtin: rbac.Staff})
	}
	tr.annC, tr.catC, tr.deeC = r.signedIn(t, r.ann), r.signedIn(t, r.cat), r.signedIn(t, r.dee)
	tr.annShift = r.addShift(t, r.ann, r.morning, 10)
	tr.catShift = r.addShift(t, r.cat, r.morning, 12)
	r.publish(t)
	return tr
}

// tradeOf returns shiftID's trade panel as c sees it.
func tradeOf(t *testing.T, c *client, shiftID string) tradeBody {
	t.Helper()
	return decodeBody[tradeBody](t, c.mustDo(http.MethodGet, "/api/v1/shifts/"+shiftID+"/trade", nil, http.StatusOK))
}

// request returns request id as it is committed.
func (tr trading) request(t *testing.T, id string) trade.Request {
	t.Helper()
	var r trade.Request
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		var err error
		r, err = trade.GetRequest(context.Background(), tx, id)
		return err
	})
	return r
}

// exec runs sql with args in the organisation, committed.
func (tr trading) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), sql, args...)
		return err
	})
}

// reportIn returns the report an error's params carry (AC-41).
func reportIn(t *testing.T, e errorDetail) reportBody {
	t.Helper()
	raw, err := json.Marshal(e.Params["report"])
	if err != nil {
		t.Fatal(err)
	}
	return decodeBody[reportBody](t, raw)
}

// AC-26 to AC-30 over the API: Ann releases her shift, Cat sees her own
// results and requests it, Ann sees Cat's and picks her, Cat withdraws,
// and Ann cancels.
func TestAC26AC30ReleaseRequestPickOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	shift := tr.annShift.ID
	t.Run("AC-26/the holder may release a shift before its cutoff", func(t *testing.T) {
		got := tradeOf(t, tr.annC, shift)
		if !got.CanRelease || got.Listing != nil || got.CutoffAt.IsZero() {
			t.Errorf("trade = %+v, want canRelease, no listing", got)
		}
		if tradeOf(t, tr.catC, shift).CanRelease {
			t.Errorf("Cat may release Ann's shift")
		}
	})
	t.Run("AC-26/someone else cannot release it", func(t *testing.T) {
		expectError(t, tr.catC.do(http.MethodPost, "/api/v1/shifts/"+shift+"/release", map[string]any{}), http.StatusForbidden, "not_holder")
	})
	t.Run("AC-58/a person without trade.participate cannot release", func(t *testing.T) {
		expectError(t, tr.nobody.do(http.MethodPost, "/api/v1/shifts/"+shift+"/release", map[string]any{}), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-26/an on-top amount over the most is refused", func(t *testing.T) {
		e := expectError(t, tr.annC.do(http.MethodPost, "/api/v1/shifts/"+shift+"/release", map[string]any{"onTop": trade.MaxOnTop + 1}),
			http.StatusUnprocessableEntity, "on_top_invalid")
		if e.Params["max"] != float64(trade.MaxOnTop) {
			t.Errorf("params = %v, want max %d", e.Params, trade.MaxOnTop)
		}
	})
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+shift+"/release",
		map[string]any{"reason": "Family"}, http.StatusCreated))
	t.Run("AC-26/the listing is open, with its reason", func(t *testing.T) {
		if l.State != "open" || l.Kind != "release" || l.Reason != "Family" || l.ListedBy != tr.ann.ID {
			t.Errorf("listing = %+v", l)
		}
	})
	t.Run("AC-27/a listed shift is not listed again", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/shifts/"+shift+"/release", map[string]any{}), http.StatusConflict, "already_listed")
	})
	t.Run("AC-28/Cat sees her own results before requesting", func(t *testing.T) {
		got := tradeOf(t, tr.catC, shift)
		if got.Listing == nil || got.Listing.ID != l.ID || got.MyReport == nil || got.MyReport.Outcome != "pass" || !got.CanRequest {
			t.Errorf("trade = %+v, want the listing, Cat's results and canRequest", got)
		}
		if len(got.Requests) != 0 {
			t.Errorf("Cat sees requests %+v", got.Requests)
		}
	})
	t.Run("AC-58/a person without trade.participate cannot request", func(t *testing.T) {
		expectError(t, tr.nobody.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-28/the holder cannot request her own shift", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "own_shift")
	})
	made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	t.Run("AC-28/one live request per person", func(t *testing.T) {
		if made.Request.State != "active" || made.Request.Requester.ID != tr.cat.ID || made.Report.Outcome != "pass" {
			t.Errorf("request = %+v", made)
		}
		expectError(t, tr.catC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "already_requested")
		if got := tradeOf(t, tr.catC, shift); got.MyRequest == nil || got.MyRequest.ID != made.Request.ID || got.CanRequest {
			t.Errorf("trade = %+v, want Cat's request and no canRequest", got)
		}
	})
	t.Run("AC-29/Ann sees each request with its results", func(t *testing.T) {
		got := tradeOf(t, tr.annC, shift)
		if len(got.Requests) != 1 || got.Requests[0].Requester.Name != "Cat" || got.Requests[0].Report == nil ||
			got.Requests[0].Report.Outcome != "pass" {
			t.Errorf("requests = %+v", got.Requests)
		}
	})
	t.Run("AC-29/only the holder picks", func(t *testing.T) {
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": made.Request.ID}),
			http.StatusForbidden, "not_holder")
	})
	t.Run("AC-29/a pick names its request", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{}),
			http.StatusBadRequest, "bad_request")
	})
	t.Run("AC-29/Ann picks Cat, and the listing is pending", func(t *testing.T) {
		got := decodeBody[pickedBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick",
			map[string]string{"requestId": made.Request.ID}, http.StatusOK))
		if got.Listing.State != "pending" || got.Listing.PickedRequestID != made.Request.ID || got.Report.Outcome != "pass" {
			t.Errorf("pick = %+v", got)
		}
	})
	t.Run("AC-52/a second pick finds the listing decided", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": made.Request.ID}),
			http.StatusConflict, "already_decided")
	})
	t.Run("AC-28/Cat withdraws, and the listing is open again", func(t *testing.T) {
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/requests/"+made.Request.ID+"/withdraw", nil), http.StatusForbidden, "not_requester")
		got := decodeBody[requestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/requests/"+made.Request.ID+"/withdraw", nil, http.StatusOK))
		if got.State != "withdrawn" {
			t.Errorf("request = %+v", got)
		}
		if p := tradeOf(t, tr.annC, shift); p.Listing == nil || p.Listing.State != "open" {
			t.Errorf("listing = %+v, want open", p.Listing)
		}
	})
	t.Run("AC-52/a second withdrawal finds it decided", func(t *testing.T) {
		expectError(t, tr.catC.do(http.MethodPost, "/api/v1/requests/"+made.Request.ID+"/withdraw", nil), http.StatusConflict, "already_decided")
	})
	t.Run("AC-30/only the holder cancels", func(t *testing.T) {
		expectError(t, tr.catC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil), http.StatusForbidden, "not_holder")
	})
	t.Run("AC-30/Ann cancels the listing", func(t *testing.T) {
		got := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK))
		if got.State != "cancelled" || got.ClosedAt == nil {
			t.Errorf("listing = %+v", got)
		}
		if p := tradeOf(t, tr.annC, shift); p.Listing != nil || !p.CanRelease {
			t.Errorf("trade = %+v, want no listing and canRelease", p)
		}
	})
	t.Run("AC-52/a second cancel finds it decided", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil), http.StatusConflict, "already_decided")
	})
}

// AC-41 and AC-25 over the API: a request a check blocks is refused with
// the failing checks.
func TestAC41ABlockedRequestShowsItsChecks(t *testing.T) {
	tr := setUpTrading(t)
	// 20:00 on the 9th to 08:00 on the 10th: with Ann's morning, 20 hours'
	// duty, which the Nursing defaults block above 12.
	tr.addShift(t, tr.cat, tr.night, 9)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	t.Run("AC-25/Cat sees why she cannot request it", func(t *testing.T) {
		got := tradeOf(t, tr.catC, tr.annShift.ID)
		if got.CanRequest || got.MyReport == nil || got.MyReport.Outcome != "block" {
			t.Errorf("trade = %+v, want block and no canRequest", got)
		}
	})
	t.Run("AC-41/the request is refused with the report", func(t *testing.T) {
		e := expectError(t, tr.catC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "trade_blocked")
		report := reportIn(t, e)
		failed := false
		for _, r := range report.Results {
			if r.Rule == "duty" && !r.Passed && r.Limit == "720" && r.Actual == "1200" {
				failed = true
			}
		}
		if report.Outcome != "block" || !failed {
			t.Errorf("report = %+v, want duty failing, 1200 of 720 minutes", report)
		}
	})
}

// AC-53 and AC-41 at the handler: a pick rechecks the requests first, and
// the declines it writes are committed although the pick is refused
// (trade.KeepsWrites), whether it answers not_eligible or trade_blocked.
func TestAC53APickKeepsItsDeclinesWhenRefused(t *testing.T) {
	t.Run("AC-53/the picked request no longer eligible is declined and stays declined", func(t *testing.T) {
		tr := setUpTrading(t)
		l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
			map[string]any{}, http.StatusCreated))
		made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
		// The shift now needs a Senior RN: Cat, an RN, is no longer eligible.
		tr.exec(t, "UPDATE shifts SET min_rank_id = $2 WHERE id = $1", tr.annShift.ID, tr.track.Ranks[1].ID)
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": made.Request.ID}),
			http.StatusConflict, "not_eligible")
		if r := tr.request(t, made.Request.ID); r.State != trade.RequestDeclined || r.Reason != trade.DeclinedNotEligible {
			t.Errorf("request = %+v, want declined, not_eligible, committed", r)
		}
	})
	t.Run("AC-41/a blocked pick answers with the report, and another request's decline stays", func(t *testing.T) {
		tr := setUpTrading(t)
		l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
			map[string]any{}, http.StatusCreated))
		cat := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
		dee := decodeBody[madeRequestBody](t, tr.deeC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
		// Cat's night before Ann's morning makes 20 hours' duty, which
		// blocks; Dee is switched off, so the recheck declines her.
		tr.addShift(t, tr.cat, tr.night, 9)
		tr.exec(t, "UPDATE persons SET active = false WHERE id = $1", tr.dee.ID)
		e := expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": cat.Request.ID}),
			http.StatusConflict, "trade_blocked")
		if report := reportIn(t, e); report.Outcome != "block" {
			t.Errorf("report = %+v, want block", report)
		}
		if r := tr.request(t, dee.Request.ID); r.State != trade.RequestDeclined || r.Reason != trade.DeclinedInactive {
			t.Errorf("Dee's request = %+v, want declined, requester_inactive, committed", r)
		}
		if r := tr.request(t, cat.Request.ID); r.State != trade.RequestActive {
			t.Errorf("Cat's request = %+v, want active", r)
		}
	})
}

// AC-53 at the handler: the holder's trade panel rechecks the requests and
// commits the declines.
func TestAC53TheHoldersPanelDeclinesARequestNoLongerEligible(t *testing.T) {
	tr := setUpTrading(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	tr.exec(t, "UPDATE shifts SET min_rank_id = $2 WHERE id = $1", tr.annShift.ID, tr.track.Ranks[1].ID)
	if got := tradeOf(t, tr.annC, tr.annShift.ID); len(got.Requests) != 0 {
		t.Errorf("AC-53: requests = %+v, want none live", got.Requests)
	}
	if r := tr.request(t, made.Request.ID); r.State != trade.RequestDeclined || r.Reason != trade.DeclinedNotEligible {
		t.Errorf("AC-53: request = %+v, want declined, not_eligible", r)
	}
	if got := tradeOf(t, tr.catC, tr.annShift.ID); got.MyRequest != nil || got.CanRequest {
		t.Errorf("AC-53: Cat's panel = %+v, want no live request and no canRequest", got)
	}
}

// AC-58: another organisation's people see none of this one's trades.
func TestAC58TradesStayInTheirOrganisation(t *testing.T) {
	tr := setUpTrading(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	other := setUpStaffed(t, newOrgFixture(t, tr.pool, nil)).staff
	for _, c := range []struct {
		name, method, path string
		body               any
	}{
		{"the trade panel", http.MethodGet, "/api/v1/shifts/" + tr.annShift.ID + "/trade", nil},
		{"a release", http.MethodPost, "/api/v1/shifts/" + tr.annShift.ID + "/release", map[string]any{}},
		{"a request", http.MethodPost, "/api/v1/listings/" + l.ID + "/requests", nil},
		{"a cancel", http.MethodPost, "/api/v1/listings/" + l.ID + "/cancel", nil},
		{"a pick", http.MethodPost, "/api/v1/listings/" + l.ID + "/pick", map[string]string{"requestId": made.Request.ID}},
		{"a withdrawal", http.MethodPost, "/api/v1/requests/" + made.Request.ID + "/withdraw", nil},
	} {
		t.Run("AC-58/"+c.name+" of another organisation is not found", func(t *testing.T) {
			expectError(t, other.do(c.method, c.path, c.body), http.StatusNotFound, "not_found")
		})
	}
}
