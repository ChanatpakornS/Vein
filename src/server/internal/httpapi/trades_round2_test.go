package httpapi

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// outsider signs in Eve, Staff at home in Medicine, a trading boundary
// beside Surgery: Ward 5A's shifts are beyond her reach (AC-22, AC-25).
func (tr trading) outsider(t *testing.T) *client {
	t.Helper()
	var medicine org.Unit
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		var err error
		if medicine, err = org.AddUnit(ctx, tx, tr.org.RootUnitID, "Medicine"); err != nil {
			return err
		}
		return org.SetBoundary(ctx, tx, medicine.ID, true)
	})
	eve := tr.addPerson(t, "N0009", "Eve", medicine.ID)
	tr.assign(t, eve.ID, medicine.ID, rbac.RoleRef{Builtin: rbac.Staff})
	return tr.signedIn(t, eve)
}

// setRule commits set for rule of the Nursing track at the root.
func (tr trading) setRule(t *testing.T, rule rules.Rule, set rules.Setting) {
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

// holderSide returns b's results about the holder's schedule.
func holderSide(b *reportBody) []ruleResultBody {
	if b == nil {
		return nil
	}
	var out []ruleResultBody
	for _, r := range b.Results {
		if r.Side == rules.Holder {
			out = append(out, r)
		}
	}
	return out
}

// AC-58 and AC-25: a member beyond a shift's reach reads its trade as
// missing on every route, as on its panel, whatever state the listing is
// in: no 403 or 409 tells her it exists, and no rule result is run for her.
func TestAC58ATradeBeyondReachIsNotFoundOnEveryRoute(t *testing.T) {
	tr := setUpTrading(t)
	eve := tr.outsider(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	routes := []struct {
		name, method, path string
		body               any
	}{
		{"the trade panel", http.MethodGet, "/api/v1/shifts/" + tr.annShift.ID + "/trade", nil},
		{"a release", http.MethodPost, "/api/v1/shifts/" + tr.annShift.ID + "/release", map[string]any{}},
		{"a request", http.MethodPost, "/api/v1/listings/" + l.ID + "/requests", nil},
		{"a cancel", http.MethodPost, "/api/v1/listings/" + l.ID + "/cancel", nil},
		{"a pick", http.MethodPost, "/api/v1/listings/" + l.ID + "/pick", map[string]string{"requestId": made.Request.ID}},
		{"a withdrawal", http.MethodPost, "/api/v1/requests/" + made.Request.ID + "/withdraw", nil},
	}
	for _, c := range routes {
		t.Run("AC-58/"+c.name+" of an OPEN listing beyond reach is not found", func(t *testing.T) {
			expectError(t, eve.do(c.method, c.path, c.body), http.StatusNotFound, "not_found")
		})
	}
	tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": made.Request.ID}, http.StatusOK)
	for _, c := range routes {
		t.Run("AC-58/"+c.name+" of a PENDING listing beyond reach is not found", func(t *testing.T) {
			expectError(t, eve.do(c.method, c.path, c.body), http.StatusNotFound, "not_found")
		})
	}
	t.Run("AC-58/nothing changed", func(t *testing.T) {
		if r := tr.request(t, made.Request.ID); r.State != trade.RequestPicked {
			t.Errorf("Cat's request = %s, want picked", r.State)
		}
	})
	t.Run("AC-58/within reach, the refusals stay", func(t *testing.T) {
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil), http.StatusForbidden, "not_holder")
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/requests/"+made.Request.ID+"/withdraw", nil), http.StatusForbidden, "not_requester")
	})
}

// AC-26, AC-28 and AC-25: the panel shows the holder's reason only to the
// holder, the picked requester and the approvers it is routed to; a
// requester's results leave out the holder's schedule, but for a failing
// check, which AC-25 shows; and only someone who could request now gets a
// preview.
func TestAC28ThePanelShowsEachPersonOnlyWhatIsTheirs(t *testing.T) {
	tr := setUpTrading(t)
	// The holder's side checks the trade quota: a pass, at Warn.
	tr.setRule(t, rules.TradeQuota, rules.Setting{Severity: rules.Warn, Limit: 5})
	const reason = "Mother is ill"
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{"reason": reason}, http.StatusCreated))
	t.Run("AC-28/a requester's preview leaves out the holder's passing results", func(t *testing.T) {
		got := tradeOf(t, tr.catC, tr.annShift.ID)
		if got.MyReport == nil || !got.CanRequest {
			t.Fatalf("trade = %+v, want a preview and canRequest", got)
		}
		if h := holderSide(got.MyReport); len(h) != 0 {
			t.Errorf("Cat's preview has the holder's results %+v", h)
		}
	})
	cat := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	dee := decodeBody[madeRequestBody](t, tr.deeC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	t.Run("AC-28/a request's results leave out the holder's passing results", func(t *testing.T) {
		if h := holderSide(&cat.Report); len(h) != 0 {
			t.Errorf("Cat's request report has the holder's results %+v", h)
		}
	})
	t.Run("AC-29/the holder sees her own side in each request's results", func(t *testing.T) {
		got := tradeOf(t, tr.annC, tr.annShift.ID)
		if len(got.Requests) != 2 {
			t.Fatalf("requests = %+v, want Cat's and Dee's", got.Requests)
		}
		for _, r := range got.Requests {
			if h := holderSide(r.Report); len(h) != 1 || h[0].Rule != rules.TradeQuota {
				t.Errorf("%s's results = %+v, want the holder's trade quota", r.Requester.Name, r.Report)
			}
		}
		if got.Listing == nil || got.Listing.Reason != reason {
			t.Errorf("listing = %+v, want the reason", got.Listing)
		}
	})
	t.Run("AC-28/an OPEN listing's reason is the holder's own", func(t *testing.T) {
		for _, c := range []struct {
			name string
			c    *client
		}{{"Cat", tr.catC}, {"Dee", tr.deeC}, {"the approver", tr.approver}, {"the roster manager", tr.manager}} {
			if got := tradeOf(t, c.c, tr.annShift.ID); got.Listing == nil || got.Listing.Reason != "" {
				t.Errorf("%s sees listing %+v, want it without the reason", c.name, got.Listing)
			}
		}
	})
	t.Run("AC-28/a requester with a live request gets no preview", func(t *testing.T) {
		if got := tradeOf(t, tr.catC, tr.annShift.ID); got.MyReport != nil || got.CanRequest || got.MyRequest == nil {
			t.Errorf("trade = %+v, want her request and no preview", got)
		}
	})
	t.Run("AC-58/a person who does not trade gets no preview", func(t *testing.T) {
		if got := tradeOf(t, tr.nobody, tr.annShift.ID); got.MyReport != nil || got.CanRequest {
			t.Errorf("trade = %+v, want no preview", got)
		}
	})
	tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": cat.Request.ID}, http.StatusOK)
	t.Run("AC-29/a PENDING listing's reason goes to the picked requester and the approvers", func(t *testing.T) {
		for _, c := range []struct {
			name string
			c    *client
			want string
		}{{"Cat", tr.catC, reason}, {"the approver", tr.approver, reason}, {"Dee", tr.deeC, ""}, {"the roster manager", tr.manager, ""}} {
			if got := tradeOf(t, c.c, tr.annShift.ID); got.Listing == nil || got.Listing.Reason != c.want {
				t.Errorf("%s sees listing %+v, want reason %q", c.name, got.Listing, c.want)
			}
		}
	})
	t.Run("AC-28/a PENDING listing gives no preview", func(t *testing.T) {
		if got := tradeOf(t, tr.staff, tr.annShift.ID); got.MyReport != nil || got.CanRequest {
			t.Errorf("trade = %+v, want no preview", got)
		}
	})
	t.Run("AC-28/Dee still sees only her own request", func(t *testing.T) {
		got := tradeOf(t, tr.deeC, tr.annShift.ID)
		if got.MyRequest == nil || got.MyRequest.ID != dee.Request.ID || len(got.Requests) != 0 {
			t.Errorf("trade = %+v, want her own request only", got)
		}
	})
}

// AC-25: a check of the holder's side that fails is one of "every failing
// check", so the requester sees it with its limit and actual value, in
// the panel and in the refusal.
func TestAC25AFailingHolderCheckIsShownToTheRequester(t *testing.T) {
	tr := setUpTrading(t)
	tr.setRule(t, rules.TradeQuota, rules.Setting{Severity: rules.Block, Limit: 0})
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	failing := func(t *testing.T, b *reportBody) {
		t.Helper()
		h := holderSide(b)
		if len(h) != 1 || h[0].Passed || h[0].Limit != "0" || h[0].Actual != "1" {
			t.Errorf("holder's side = %+v, want the trade quota failing, 1 of 0", h)
		}
	}
	t.Run("AC-25/in the panel", func(t *testing.T) {
		got := tradeOf(t, tr.catC, tr.annShift.ID)
		if got.CanRequest {
			t.Errorf("trade = %+v, want no canRequest", got)
		}
		failing(t, got.MyReport)
	})
	t.Run("AC-41/in the refusal", func(t *testing.T) {
		e := expectError(t, tr.catC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "trade_blocked")
		report := reportIn(t, e)
		failing(t, &report)
	})
}

// fakeReach is a tree whose Contains answers err.
type fakeReach struct{ err error }

func (f fakeReach) NearestBoundary(id string) (string, error) { return "boundary", nil }
func (f fakeReach) Contains(_, _ string) (bool, error)        { return false, f.err }

// AC-25: reach is judged from the tree; a unit the tree does not know is
// out of reach, and any other error is an error, not a 404.
func TestAC25ReachPassesOnTreeErrors(t *testing.T) {
	t.Run("AC-25/an unknown unit is beyond reach", func(t *testing.T) {
		in, err := inReach(fakeReach{err: org.ErrUnknownUnit}, []string{"home"}, "shift")
		if in || err != nil {
			t.Errorf("inReach = %v, %v; want false, nil", in, err)
		}
	})
	t.Run("AC-25/another tree error is returned", func(t *testing.T) {
		boom := errors.New("boom")
		if _, err := inReach(fakeReach{err: boom}, []string{"home"}, "shift"); !errors.Is(err, boom) {
			t.Errorf("inReach = %v, want boom", err)
		}
	})
}

// AC-41: only a block carries the report among an error's params.
func TestAC41OnlyABlockCarriesItsReport(t *testing.T) {
	report := rules.Report{Results: []rules.Result{{Rule: rules.Duty, Side: rules.Taker, Severity: rules.Block}}}
	if ae, ok := toAPIError(withReport(trade.ErrBlocked, report)); !ok || ae.params["report"] == nil {
		t.Errorf("a block: %+v, want the report", ae)
	}
	if ae, ok := toAPIError(withReport(trade.ErrCutoffPassed, report)); !ok || ae.params["report"] != nil {
		t.Errorf("a cutoff: %+v, want no report", ae)
	}
}
