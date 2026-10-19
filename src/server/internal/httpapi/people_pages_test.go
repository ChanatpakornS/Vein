package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73 over the API: GET /people answers ?limit= people at most, by staff
// ID, with next while more follow, and ?q= searches them by name or staff
// ID on the server, within the units the caller manages.
func TestAC73ThePeopleListIsPagedAndSearchedOverTheAPI(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	page := func(c *client, query string) ([]string, string) {
		t.Helper()
		b := decodeBody[peopleBody](t, c.mustDo(http.MethodGet, "/api/v1/people?"+query, nil, http.StatusOK))
		var ids []string
		for _, p := range b.People {
			ids = append(ids, p.StaffID)
		}
		return ids, b.Next
	}
	t.Run("AC-73/pages of two, by staff ID, until no more follow", func(t *testing.T) {
		var got []string
		next := ""
		for pages := 1; ; pages++ {
			ids, n := page(s.admin, "limit=2&after="+url.QueryEscape(next))
			got = append(got, ids...)
			if n == "" {
				if pages != 3 {
					t.Errorf("%d pages, want 3", pages)
				}
				break
			}
			next = n
		}
		if want := []string{"A0001", "P0001", "S0001", "W0001", "X0001"}; !slices.Equal(got, want) {
			t.Errorf("pages = %v, want %v", got, want)
		}
	})
	t.Run("AC-73/a search on the server finds people by staff ID or name, in any case", func(t *testing.T) {
		for q, want := range map[string][]string{"s000": {"S0001"}, "ADMIN": {"A0001"}, "0001": {"A0001", "P0001", "S0001", "W0001", "X0001"}} {
			if got, next := page(s.admin, "q="+url.QueryEscape(q)); !slices.Equal(got, want) || next != "" {
				t.Errorf("?q=%s = %v, next %q; want %v", q, got, next, want)
			}
		}
	})
	t.Run("AC-73/a search stays within the units the caller manages", func(t *testing.T) {
		if got, _ := page(s.wardAdmin, "q=admin"); len(got) != 0 {
			t.Errorf("wardAdmin's ?q=admin = %v, want no one: the admin is at home at the root", got)
		}
	})
	t.Run("AC-73/a cursor or limit the API did not offer is refused", func(t *testing.T) {
		for _, q := range []string{"after=nope", "after=" + pageCursor("S0001"), "after=" + pageCursor("S0001", "nope"), "limit=0", "limit=101"} {
			expectError(t, s.admin.do(http.MethodGet, "/api/v1/people?"+q, nil), http.StatusBadRequest, "bad_request")
		}
	})
	t.Run("AC-73/a search or cursor holding a NUL byte or invalid UTF-8 is refused", func(t *testing.T) {
		for _, q := range []string{"q=a%00b", "q=%FF", "q=s%C3", "after=" + pageCursor("S\x000001", s.adminID)} {
			expectError(t, s.admin.do(http.MethodGet, "/api/v1/people?"+q, nil), http.StatusBadRequest, "bad_request")
		}
	})
	t.Run("AC-73/a search is trimmed of spaces around it", func(t *testing.T) {
		if got, _ := page(s.admin, "q="+url.QueryEscape("  s000\t")); !slices.Equal(got, []string{"S0001"}) {
			t.Errorf("?q=' s000' = %v, want [S0001]", got)
		}
		all, _ := page(s.admin, "")
		if got, _ := page(s.admin, "q="+url.QueryEscape("   ")); !slices.Equal(got, all) {
			t.Errorf("?q='   ' = %v, want everyone %v", got, all)
		}
	})
}
