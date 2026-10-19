package httpapi

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73 (QA): GET /people at its boundaries: the default and largest page,
// every limit and cursor the API did not give, a search taken literally and
// paged, the units a manager of one ward manages, erased and inactive
// people, and another organisation's people.
func TestAC73QAThePeopleListOverTheAPI(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	ctx := context.Background()

	// Ward 6 is Ward 5A's sibling under Surgery; Nok manages people at
	// Ward 5A alone.
	var ward6 org.Unit
	var wardRole rbac.Role
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if ward6, err = org.AddUnit(ctx, tx, s.surgery.ID, "Ward 6"); err != nil {
			return err
		}
		wardRole, err = rbac.CreateRole(ctx, tx, "People of one ward", []rbac.Permission{rbac.ManagePeople})
		return err
	})
	nok := s.addPerson(t, "M0001", "Nok", s.ward.ID)
	s.assign(t, nok.ID, s.ward.ID, rbac.RoleRef{CustomID: wardRole.Ref.CustomID})
	nokC := s.signedIn(t, nok)
	six := s.addPerson(t, "W6001", "สมศรี มีสุข", ward6.ID)
	s.addPerson(t, "Q%001", "100% Pat", s.ward.ID)
	s.addPerson(t, "Q_001", "Under_score", s.ward.ID)
	other.addPerson(t, "Q9001", "Nok", other.ward.ID)

	type person struct {
		ID      string `json:"id"`
		StaffID string `json:"staffId"`
		Name    string `json:"name"`
		Active  bool   `json:"active"`
		Erased  bool   `json:"erased"`
	}
	type body struct {
		People []person `json:"people"`
		Next   *string  `json:"next"`
	}
	get := func(t *testing.T, c *client, query string) body {
		t.Helper()
		return decodeBody[body](t, c.mustDo(http.MethodGet, "/api/v1/people?"+query, nil, http.StatusOK))
	}
	ids := func(b body) []string {
		out := []string{}
		for _, p := range b.People {
			out = append(out, p.StaffID)
		}
		return out
	}
	// pages reads every page of query, limit at a time.
	pages := func(t *testing.T, c *client, query string, limit int) ([]string, int) {
		t.Helper()
		var got []string
		next := ""
		for n := 1; n < 200; n++ {
			b := get(t, c, fmt.Sprintf("%s&limit=%d&after=%s", query, limit, url.QueryEscape(next)))
			got = append(got, ids(b)...)
			if b.Next == nil {
				return got, n
			}
			if *b.Next == "" {
				t.Fatalf("next is empty rather than absent")
			}
			next = *b.Next
		}
		t.Fatal("no last page")
		return nil, 0
	}

	t.Run("AC-73/an empty search and an absent one list everyone the admin manages", func(t *testing.T) {
		all := ids(get(t, s.admin, ""))
		if got := ids(get(t, s.admin, "q=")); !slices.Equal(got, all) {
			t.Errorf("?q= = %v, want %v", got, all)
		}
		for _, id := range []string{"A0001", "M0001", "W6001", "S0001", "X0001"} {
			if !slices.Contains(all, id) {
				t.Errorf("the admin's list %v lacks %s", all, id)
			}
		}
		if slices.Contains(all, "Q9001") {
			t.Errorf("the admin's list %v holds the other organisation's Q9001", all)
		}
	})
	t.Run("AC-73/a manager of one ward sees its people only, searched or not", func(t *testing.T) {
		all, _ := pages(t, nokC, "", 1)
		for _, id := range all {
			if id == "W6001" || id == "A0001" {
				t.Errorf("Nok, of Ward 5A, sees %s: %v", id, all)
			}
		}
		if !slices.Contains(all, "M0001") || !slices.Contains(all, "S0001") {
			t.Errorf("Nok's list = %v, want Ward 5A's people", all)
		}
		if got := ids(get(t, nokC, "q="+url.QueryEscape("สมศรี"))); len(got) != 0 {
			t.Errorf("Nok's search for Ward 6's สมศรี = %v, want no one", got)
		}
		if got := ids(get(t, nokC, "q=w6")); len(got) != 0 {
			t.Errorf("Nok's search for W6 = %v, want no one", got)
		}
		if got := ids(get(t, s.wardAdmin, "q="+url.QueryEscape("มีสุข"))); !slices.Equal(got, []string{"W6001"}) {
			t.Errorf("the Surgery admin's search = %v, want W6001", got)
		}
	})
	t.Run("AC-73/a caller without people.manage is refused, with or without a search", func(t *testing.T) {
		for _, c := range []*client{s.staff, s.approver, s.nobody} {
			expectError(t, c.do(http.MethodGet, "/api/v1/people?q=a&limit=1", nil), http.StatusForbidden, "forbidden")
		}
		expectError(t, s.client(t).do(http.MethodGet, "/api/v1/people?q=a", nil), http.StatusUnauthorized, "no_session")
	})
	t.Run("AC-73/a search takes % and _ literally, and Thai in any part", func(t *testing.T) {
		for q, want := range map[string][]string{
			"%":       {"Q%001"},
			"_":       {"Q_001"},
			"q_0":     {"Q_001"},
			"100%":    {"Q%001"},
			"r_s":     {"Q_001"},
			"ศรี มี":  {"W6001"},
			"SOMCHAI": {},
			"NOK":     {"M0001"},
		} {
			if got := ids(get(t, s.admin, "q="+url.QueryEscape(q))); !slices.Equal(got, want) {
				t.Errorf("?q=%s = %v, want %v", q, got, want)
			}
		}
	})
	t.Run("AC-73/a search comes a page at a time", func(t *testing.T) {
		got, n := pages(t, s.admin, "q=0001", 2)
		want := ids(get(t, s.admin, "q=0001&limit=100"))
		if !slices.Equal(got, want) || len(want) < 6 {
			t.Errorf("pages of ?q=0001 = %v, want %v", got, want)
		}
		if wantPages := (len(want) + 1) / 2; n != wantPages {
			t.Errorf("%d pages of two for %d people, want %d", n, len(want), wantPages)
		}
	})
	t.Run("AC-73/the default page holds 50, a limit of 100 is allowed", func(t *testing.T) {
		for i := range 55 {
			s.addPerson(t, fmt.Sprintf("Z%04d", i), fmt.Sprintf("Bulk %d", i), s.ward.ID)
		}
		first := get(t, s.admin, "")
		if len(first.People) != 50 || first.Next == nil {
			t.Fatalf("the first page = %d people, next %v; want 50 and more", len(first.People), first.Next)
		}
		all, _ := pages(t, s.admin, "", 100)
		rest, _ := pages(t, s.admin, "", 50)
		if !slices.Equal(all, rest) || len(all) < 60 {
			t.Errorf("pages of 100 = %d people, of 50 = %d; want the same list", len(all), len(rest))
		}
		hundred := get(t, s.admin, "limit=100")
		if len(hundred.People) != len(all) || hundred.Next != nil {
			t.Errorf("?limit=100 = %d people, next %v; want all %d, no next", len(hundred.People), hundred.Next, len(all))
		}
		if !slices.Equal(ids(first), all[:50]) {
			t.Errorf("the default page is not the list's first 50")
		}
	})
	t.Run("AC-73/the last page has no next", func(t *testing.T) {
		raw := string(s.admin.mustDo(http.MethodGet, "/api/v1/people?q=W6001", nil, http.StatusOK))
		if strings.Contains(raw, `"next"`) {
			t.Errorf("the last page = %s, want no next", raw)
		}
		raw = string(s.admin.mustDo(http.MethodGet, "/api/v1/people?q=nobody-has-this", nil, http.StatusOK))
		if strings.TrimSpace(raw) != `{"people":[]}` {
			t.Errorf("no match = %s, want {\"people\":[]}", raw)
		}
	})
	t.Run("AC-73/a limit or cursor the API did not give is refused", func(t *testing.T) {
		b64 := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
		for _, q := range []string{
			"limit=abc", "limit=-1", "limit=1.5", "limit=1e2", "limit=0", "limit=101",
			"after=" + b64(`["A0001"]`), "after=" + b64(`["A0001","x","y"]`), "after=" + b64(`{"a":1}`),
			"after=" + b64(`[1,2]`), "after=" + b64(`["A0001","00000000-0000-0000-0000-000000000000"]`),
			"after=" + base64.URLEncoding.EncodeToString([]byte(`["A0001","`+s.adminID+`"]`)) + "%3D",
			"after=%25%25", "q=a&limit=0", "q=a&after=nope",
		} {
			expectError(t, s.admin.do(http.MethodGet, "/api/v1/people?"+q, nil), http.StatusBadRequest, "bad_request")
		}
	})
	t.Run("AC-73/an empty after is the first page; a cursor of the API's reads on", func(t *testing.T) {
		if got, want := ids(get(t, s.admin, "after=&limit=3")), ids(get(t, s.admin, "limit=3")); !slices.Equal(got, want) {
			t.Errorf("?after= = %v, want %v", got, want)
		}
		got := ids(get(t, s.admin, "limit=1&after="+pageCursor("A0001", s.adminID)))
		all := ids(get(t, s.admin, "limit=2"))
		if len(got) != 1 || got[0] != all[1] {
			t.Errorf("after A0001 = %v, want %v", got, all[1:])
		}
	})
	t.Run("AC-73/inactive and erased people are listed as such, and an erased name is not found", func(t *testing.T) {
		gone := s.addPerson(t, "E0001", "Gone Girl", s.ward.ID)
		s.admin.mustDo(http.MethodPut, "/api/v1/people/"+six.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
		s.admin.mustDo(http.MethodPut, "/api/v1/people/"+gone.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
		s.admin.mustDo(http.MethodPost, "/api/v1/people/"+gone.ID+"/erase", nil, http.StatusOK)
		if b := get(t, s.admin, "q=W6001"); len(b.People) != 1 || b.People[0].Active {
			t.Errorf("W6001 = %+v, want listed, inactive", b.People)
		}
		if got := ids(get(t, s.admin, "q=gone")); len(got) != 0 {
			t.Errorf("?q=gone = %v, want no one: the name was erased", got)
		}
		if got := ids(get(t, s.admin, "q=E0001")); len(got) != 0 {
			t.Errorf("?q=E0001 = %v, want no one: the staff ID was erased", got)
		}
		var found bool
		for _, p := range get(t, s.admin, "q=erased&limit=100").People {
			if p.ID == gone.ID {
				found = p.Erased && !p.Active
			}
		}
		if !found {
			t.Errorf("the erased person is not listed as erased")
		}
	})
	t.Run("AC-73/another organisation's people are not found by a search", func(t *testing.T) {
		if got := ids(get(t, s.admin, "q=Q9001")); len(got) != 0 {
			t.Errorf("?q=Q9001 = %v, want no one", got)
		}
		if got := ids(get(t, other.admin, "q=nok")); !slices.Equal(got, []string{"Q9001"}) {
			t.Errorf("the other admin's ?q=nok = %v, want their Q9001 alone", got)
		}
		if got := ids(get(t, other.admin, "limit=100&after="+pageCursor("A0001", s.adminID))); slices.ContainsFunc(got, func(id string) bool {
			return strings.HasPrefix(id, "Z") || id == "M0001"
		}) {
			t.Errorf("a cursor of this organisation's reads the other's people %v", got)
		}
	})
	t.Run("AC-73/round 2: text Postgres cannot hold is a 400 for every caller, and q is trimmed", func(t *testing.T) {
		for _, q := range []string{
			"q=%20%00%20", "q=%C0%80", "q=%E0%B8", "q=%ED%A0%80", "q=a%00&limit=1",
			"q=a&after=" + pageCursor("A\x00", s.adminID), "after=" + pageCursor("\x00", s.adminID),
		} {
			for _, c := range []*client{s.admin, nokC} {
				expectError(t, c.do(http.MethodGet, "/api/v1/people?"+q, nil), http.StatusBadRequest, "bad_request")
			}
		}
		// Raw invalid UTF-8 in a cursor's staff ID is read as U+FFFD by
		// encoding/json: it may read on or be refused, but never fail.
		raw := base64.RawURLEncoding.EncodeToString([]byte("[\"A\xff\",\"" + s.adminID + "\"]"))
		r := s.admin.do(http.MethodGet, "/api/v1/people?after="+raw, nil)
		_ = r.Body.Close()
		if r.StatusCode >= 500 {
			t.Errorf("a cursor with invalid UTF-8 = %d, want no server error", r.StatusCode)
		}
		if got := ids(get(t, s.admin, "q="+url.QueryEscape(" \u00a0สมศรี\n "))); !slices.Equal(got, []string{"W6001"}) {
			t.Errorf("a Thai search with spaces around it = %v, want [W6001]", got)
		}
		if got := ids(get(t, nokC, "q="+url.QueryEscape("  nok  "))); !slices.Equal(got, []string{"M0001"}) {
			t.Errorf("the ward manager's ' nok ' = %v, want [M0001]", got)
		}
		if got := ids(get(t, s.admin, "q="+url.QueryEscape("100% pat"))); !slices.Equal(got, []string{"Q%001"}) {
			t.Errorf("an inner space is kept: '100%% pat' = %v, want [Q%%001]", got)
		}
	})
}
