package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-74 over the API, with AC-28, AC-29 and AC-53: now that requesters are
// read with the review and the caller names their own requests, each
// request is still named after its requester in the holder's panel, the
// approver's decision, the requester's own panel and trades, and the
// answers to a request and a withdrawal; an inactive and an erased
// requester are declined, and a request withdrawn or picked between two
// reads is shown as it now is.
func TestAC74QARequestersAreNamedAsBeforeOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	ctx := context.Background()
	shift := tr.annShift.ID
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+shift+"/release", map[string]any{},
		http.StatusCreated))
	named := func(t *testing.T, what string, got holderBody, p people.Person) {
		t.Helper()
		if got.ID != p.ID || got.Name != p.Name {
			t.Errorf("%s: requester %+v, want %s (%s)", what, got, p.Name, p.ID)
		}
	}
	cat := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	dee := decodeBody[madeRequestBody](t, tr.deeC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	t.Run("AC-74/a request's answer names the caller", func(t *testing.T) {
		named(t, "Cat's request", cat.Request.Requester, tr.cat)
		named(t, "Dee's request", dee.Request.Requester, tr.dee)
	})
	gone := tr.addPerson(t, "QA001", "Gone QA", tr.ward.ID)
	erased := tr.addPerson(t, "QA002", "Erased QA", tr.ward.ID)
	leaver := tr.addPerson(t, "QA003", "Leaver QA", tr.ward.ID)
	others := map[string]string{}
	for _, p := range []people.Person{gone, erased, leaver} {
		testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
			r, _, err := trade.MakeRequest(ctx, tx, p.ID, l.ID, tr.clock.Now())
			others[p.ID] = r.ID
			return err
		})
	}
	all := []people.Person{tr.cat, tr.dee, gone, erased, leaver}
	t.Run("AC-74/the holder's panel names every requester, in order, with results", func(t *testing.T) {
		got := tradeOf(t, tr.annC, shift).Requests
		if len(got) != len(all) {
			t.Fatalf("Ann's panel = %d requests, want %d", len(got), len(all))
		}
		for i, r := range got {
			named(t, "Ann's panel", r.Requester, all[i])
			if r.Report == nil || r.Report.Outcome == "" {
				t.Errorf("request %d has no results: %+v", i+1, r)
			}
		}
	})
	t.Run("AC-74/a requester's own panel and trades name them", func(t *testing.T) {
		mine := tradeOf(t, tr.catC, shift).MyRequest
		if mine == nil || mine.ID != cat.Request.ID {
			t.Fatalf("Cat's panel: my request = %+v, want %s", mine, cat.Request.ID)
		}
		named(t, "Cat's panel", mine.Requester, tr.cat)
		trades := decodeBody[myTradesBody](t, tr.deeC.mustDo(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK))
		if len(trades.Requests) != 1 || trades.Requests[0].Request.ID != dee.Request.ID {
			t.Fatalf("Dee's trades = %+v, want her one request", trades.Requests)
		}
		named(t, "Dee's trades", trades.Requests[0].Request.Requester, tr.dee)
	})
	// Between two reads: one requester is switched off, one erased, and one
	// withdraws.
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		for _, p := range []people.Person{gone, erased} {
			if _, err := people.SetActive(ctx, tx, p.ID, false); err != nil {
				return err
			}
		}
		if _, err := pdpa.Erase(ctx, tx, audit.Person(tr.adminID), erased.ID); err != nil {
			return err
		}
		_, err := trade.Withdraw(ctx, tx, leaver.ID, others[leaver.ID], tr.clock.Now())
		return err
	})
	t.Run("AC-53/the inactive and erased requesters are declined, the withdrawn one gone, the rest named", func(t *testing.T) {
		got := tradeOf(t, tr.annC, shift).Requests
		if len(got) != 2 {
			t.Fatalf("Ann's panel = %+v, want Cat's and Dee's", got)
		}
		named(t, "Ann's panel", got[0].Requester, tr.cat)
		named(t, "Ann's panel", got[1].Requester, tr.dee)
		for _, p := range []people.Person{gone, erased} {
			if r := tr.request(t, others[p.ID]); r.State != trade.RequestDeclined || r.Reason != trade.DeclinedInactive {
				t.Errorf("%s's request = %s, %s; want declined, %s", p.Name, r.State, r.Reason, trade.DeclinedInactive)
			}
		}
		if r := tr.request(t, others[leaver.ID]); r.State != trade.RequestWithdrawn {
			t.Errorf("the leaver's request = %s, want withdrawn", r.State)
		}
	})
	tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": dee.Request.ID}, http.StatusOK)
	t.Run("AC-74/the approver's decision names the request picked since", func(t *testing.T) {
		got := decodeBody[decisionBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil, http.StatusOK))
		if len(got.Requests) != 1 || got.Requests[0].ID != dee.Request.ID {
			t.Fatalf("decision = %+v, want Dee's picked request", got.Requests)
		}
		named(t, "the decision", got.Requests[0].Requester, tr.dee)
		if got.Requests[0].Report == nil {
			t.Errorf("the decision's request has no results")
		}
	})
	t.Run("AC-74/a withdrawal's answer names the caller", func(t *testing.T) {
		got := decodeBody[requestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/requests/"+cat.Request.ID+"/withdraw", nil,
			http.StatusOK))
		if got.ID != cat.Request.ID || got.State != trade.RequestWithdrawn {
			t.Errorf("withdrawal = %+v, want Cat's request withdrawn", got)
		}
		named(t, "Cat's withdrawal", got.Requester, tr.cat)
	})
}
