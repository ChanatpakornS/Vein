package httpapi

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// qa148Queue commits n more pending releases routed to Surgery's
// approver: copies of Ann's morning, all starting at the same instant, each
// given to Cat.
func (tr trading) qa148Queue(t *testing.T, n int) {
	t.Helper()
	tr.exec(t, `
		WITH s AS (
		    INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id,
		                        holder_id, rostered_holder_id, starts_at, ends_at)
		    SELECT roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id,
		           holder_id, rostered_holder_id, starts_at, ends_at
		    FROM shifts, generate_series(1, $2::int) WHERE id = $1
		    RETURNING id, holder_id),
		l AS (INSERT INTO listings (shift_id, kind, listed_by) SELECT id, 'release', holder_id FROM s RETURNING id)
		INSERT INTO trade_requests (listing_id, requester_id, state) SELECT id, $3, 'picked' FROM l`,
		tr.annShift.ID, n, tr.cat.ID)
	tr.exec(t, `
		UPDATE listings l SET state = 'pending', picked_request_id = r.id
		FROM trade_requests r WHERE r.listing_id = l.id AND l.state = 'open' AND r.state = 'picked'`)
}

// qa148Expected returns the IDs of the pending listings, in queue order.
func (tr trading) qa148Expected(t *testing.T) []string {
	t.Helper()
	ids := tr.text(t, `SELECT coalesce(string_agg(l.id::text, ',' ORDER BY s.starts_at, l.id), '')
		FROM listings l JOIN shifts s ON s.id = l.shift_id WHERE l.state = 'pending'`)
	if ids == "" {
		return nil
	}
	return strings.Split(ids, ",")
}

// qa148Pages reads c's whole queue page by page with query, following
// next, and returns the listing IDs and the page sizes.
func qa148Pages(t *testing.T, c *client, query string) ([]string, []int) {
	t.Helper()
	var ids []string
	var sizes []int
	after := ""
	for range 20 {
		q := query
		if after != "" {
			q += "&after=" + url.QueryEscape(after)
		}
		page := decodeBody[approvalsBody](t, c.mustDo(http.MethodGet, "/api/v1/approvals?"+q, nil, http.StatusOK))
		sizes = append(sizes, len(page.Approvals))
		for _, a := range page.Approvals {
			ids = append(ids, a.Listing.ID)
		}
		if page.Next == "" {
			return ids, sizes
		}
		after = page.Next
	}
	t.Fatalf("the queue never ended: %d listings in %v", len(ids), sizes)
	return nil, nil
}

// AC-72 QA: the default page is 50, the most 100; 51 listings at one
// instant come in listing-ID order across the page boundary, none twice.
func TestAC72QATheDefaultPageIsFiftyAndTiesPageByListingID(t *testing.T) {
	tr := setUpTrading(t)
	tr.qa148Queue(t, 51)
	want := tr.qa148Expected(t)
	if len(want) != 51 {
		t.Fatalf("seeded %d pending listings, want 51", len(want))
	}
	t.Run("AC-72/without a limit a page holds 50, then the 51st on the last", func(t *testing.T) {
		got, sizes := qa148Pages(t, tr.approver, "")
		if !slices.Equal(sizes, []int{50, 1}) || !slices.Equal(got, want) {
			t.Errorf("pages of %v = %v, want 50 then 1 in order %v", sizes, got, want)
		}
	})
	t.Run("AC-72/a limit of 100 reads all 51 on one page with no cursor", func(t *testing.T) {
		got, sizes := qa148Pages(t, tr.approver, "limit=100")
		if !slices.Equal(sizes, []int{51}) || !slices.Equal(got, want) {
			t.Errorf("pages of %v = %v, want one of 51", sizes, got)
		}
	})
	t.Run("AC-72/ties at one start page by listing ID, a page of 7 at a time", func(t *testing.T) {
		got, sizes := qa148Pages(t, tr.approver, "limit=7")
		if !slices.Equal(sizes, []int{7, 7, 7, 7, 7, 7, 7, 2}) || !slices.Equal(got, want) {
			t.Errorf("pages of %v = %v, want %v", sizes, got, want)
		}
	})
	t.Run("AC-72/a limit of exactly the queue has no cursor", func(t *testing.T) {
		page := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals?limit=51", nil, http.StatusOK))
		if len(page.Approvals) != 51 || page.Next != "" {
			t.Errorf("page = %d, next %q; want 51 and no cursor", len(page.Approvals), page.Next)
		}
		page = decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals?limit=50", nil, http.StatusOK))
		if len(page.Approvals) != 50 || page.Next == "" {
			t.Errorf("page = %d, next %q; want 50 and a cursor", len(page.Approvals), page.Next)
		}
	})
}

// AC-72 QA over the API: listings decided between pages, the last one
// shown among them, neither repeat nor skip any other, ties included.
func TestAC72QADecisionsBetweenPagesSkipAndRepeatNone(t *testing.T) {
	tr := setUpTrading(t)
	tr.qa148Queue(t, 6)
	want := tr.qa148Expected(t)
	first := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals?limit=2", nil, http.StatusOK))
	if len(first.Approvals) != 2 || first.Next == "" || first.Approvals[1].Listing.ID != want[1] {
		t.Fatalf("first page = %+v, next %q", first.Approvals, first.Next)
	}
	// The approver rejects the last listing shown and the fourth, not yet
	// shown.
	for _, id := range []string{want[1], want[3]} {
		req := tr.text(t, `SELECT picked_request_id::text FROM listings WHERE id = $1`, id)
		tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+id+"/reject",
			map[string]string{"requestId": req, "reason": "short-staffed"}, http.StatusOK)
	}
	var rest []string
	after := first.Next
	for after != "" {
		page := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet,
			"/api/v1/approvals?limit=2&after="+url.QueryEscape(after), nil, http.StatusOK))
		for _, a := range page.Approvals {
			rest = append(rest, a.Listing.ID)
		}
		after = page.Next
	}
	t.Run("AC-72/the pages after hold the rest once each, the decided ones gone", func(t *testing.T) {
		if w := []string{want[2], want[4], want[5]}; !slices.Equal(rest, w) {
			t.Errorf("rest = %v, want %v", rest, w)
		}
	})
}

// AC-72 QA: a cursor or limit the API never gives is 400; another
// organisation's approver reads nothing with this one's cursor.
func TestAC72QACursorsTheAPIDidNotOfferAndOtherOrganisations(t *testing.T) {
	tr := setUpTrading(t)
	tr.qa148Queue(t, 3)
	first := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals?limit=1", nil, http.StatusOK))
	if first.Next == "" {
		t.Fatal("no cursor on the first page")
	}
	raw, err := base64.RawURLEncoding.DecodeString(first.Next)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-72/a malformed limit or cursor is refused", func(t *testing.T) {
		for _, q := range []string{
			"limit=-1", "limit=1.5", "limit=1e2", "limit=%20",
			"after=" + url.QueryEscape(base64.StdEncoding.EncodeToString(raw)+"=="),
			"after=" + pageCursor("2026-11-10T00:00:00Z", first.Approvals[0].Listing.ID, "extra"),
			"after=" + pageCursor(),
			"after=" + base64.RawURLEncoding.EncodeToString([]byte(`{"a":1}`)),
			"after=" + base64.RawURLEncoding.EncodeToString([]byte(`[1,2]`)),
			"after=" + pageCursor("", first.Approvals[0].Listing.ID),
		} {
			resp := tr.approver.do(http.MethodGet, "/api/v1/approvals?"+q, nil)
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("%s = %d, want 400", q, resp.StatusCode)
			}
			_ = resp.Body.Close()
		}
	})
	t.Run("AC-72/an empty cursor reads the first page", func(t *testing.T) {
		page := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals?limit=1&after=", nil, http.StatusOK))
		if len(page.Approvals) != 1 || page.Approvals[0].Listing.ID != first.Approvals[0].Listing.ID {
			t.Errorf("page = %+v, want the first", page.Approvals)
		}
	})
	t.Run("AC-72/a non-approver may not page the queue", func(t *testing.T) {
		resp := tr.annC.do(http.MethodGet, "/api/v1/approvals?limit=1&after="+url.QueryEscape(first.Next), nil)
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("Ann's page = %d, want 403", resp.StatusCode)
		}
		_ = resp.Body.Close()
	})
	other := setUpStaffed(t, newOrgFixture(t, tr.pool, nil))
	t.Run("AC-58/another organisation's approver reads nothing with this one's cursor", func(t *testing.T) {
		for _, c := range []*client{other.approver, other.admin} {
			for _, q := range []string{"", "limit=100", "limit=1&after=" + url.QueryEscape(first.Next)} {
				page := decodeBody[approvalsBody](t, c.mustDo(http.MethodGet, "/api/v1/approvals?"+q, nil, http.StatusOK))
				if len(page.Approvals) != 0 || page.Next != "" {
					t.Errorf("other org's page %q = %+v, next %q; want none", q, page.Approvals, page.Next)
				}
			}
		}
	})
}
