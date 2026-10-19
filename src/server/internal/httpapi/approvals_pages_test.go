package httpapi

import (
	"net/http"
	"net/url"
	"testing"
)

// AC-72 over the API: GET /approvals answers ?limit= listings at most,
// with next, the cursor ?after= takes to read the rest; the last page has
// none. A cursor or limit the API did not offer is 400 bad_request.
func TestAC72TheApprovalsQueueIsPagedOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	first, _ := tr.listed(t, tr.annC, tr.annShift.ID, tr.deeC)
	second, _ := tr.listed(t, tr.catC, tr.catShift.ID, tr.deeC)
	page := func(query string) approvalsBody {
		t.Helper()
		return decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals?"+query, nil, http.StatusOK))
	}
	one := page("limit=1")
	t.Run("AC-72/a page holds at most the limit, soonest first, with a cursor to the next", func(t *testing.T) {
		if len(one.Approvals) != 1 || one.Approvals[0].Listing.ID != first.ID || one.Next == "" {
			t.Fatalf("page = %+v, next %q; want Ann's listing and a cursor", one.Approvals, one.Next)
		}
	})
	t.Run("AC-72/the cursor reads the next page, the last, which has none", func(t *testing.T) {
		two := page("limit=1&after=" + url.QueryEscape(one.Next))
		if len(two.Approvals) != 1 || two.Approvals[0].Listing.ID != second.ID || two.Next != "" {
			t.Errorf("next page = %+v, next %q; want Cat's listing and no cursor", two.Approvals, two.Next)
		}
		if all := page(""); len(all.Approvals) != 2 || all.Next != "" {
			t.Errorf("default page = %d listings, next %q; want both and no cursor", len(all.Approvals), all.Next)
		}
	})
	t.Run("AC-72/a cursor or limit the API did not offer is refused", func(t *testing.T) {
		for _, q := range []string{"after=nope", "after=" + pageCursor("2026-11-10T00:00:00Z"), "after=" + pageCursor("yesterday", first.ID),
			"after=" + pageCursor("2026-11-10T00:00:00Z", "nope"), "limit=0", "limit=101", "limit=ten"} {
			expectError(t, tr.approver.do(http.MethodGet, "/api/v1/approvals?"+q, nil), http.StatusBadRequest, "bad_request")
		}
	})
}
