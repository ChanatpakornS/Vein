package httpapi

import (
	"cmp"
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
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73 (QA): GET /role-assignments at its boundaries: the default and the
// largest page, ties on (unit, staff ID) broken by ID, every limit and
// cursor the API did not give, the units a manager of one ward manages,
// another organisation's assignments, and roles given and removed while
// the list is being read.
func TestAC73QATheRoleAssignmentListOverTheAPI(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	ctx := context.Background()

	// Ward 6 is Ward 5A's sibling under Surgery, with 105 staff; Tia holds
	// three roles at Ward 5A, a tie on (unit, staff ID); Nok manages roles
	// at Ward 5A alone.
	var ward6 org.Unit
	var wardRole rbac.Role
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if ward6, err = org.AddUnit(ctx, tx, s.surgery.ID, "Ward 6"); err != nil {
			return err
		}
		if wardRole, err = rbac.CreateRole(ctx, tx, "Roles of one ward", []rbac.Permission{rbac.ManageRoles}); err != nil {
			return err
		}
		for i := range 105 {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("G%04d", i), Name: "Six",
				TrackID: s.track.ID, RankID: s.track.Ranks[0].ID, HomeUnitID: ward6.ID})
			if err != nil {
				return err
			}
			if _, err := rbac.Assign(ctx, tx, p.ID, ward6.ID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
				return err
			}
		}
		return nil
	})
	tia := s.addPerson(t, "T0001", "Tia", s.ward.ID)
	for _, r := range []rbac.BuiltinRole{rbac.Staff, rbac.Approver, rbac.RuleOverride} {
		s.assign(t, tia.ID, s.ward.ID, rbac.RoleRef{Builtin: r})
	}
	nok := s.addPerson(t, "M0001", "Nok", s.ward.ID)
	s.assign(t, nok.ID, s.ward.ID, rbac.RoleRef{CustomID: wardRole.Ref.CustomID})
	nokC := s.signedIn(t, nok)
	otherAll := decodeBody[assignmentsBody](t, other.admin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK))

	get := func(t *testing.T, c *client, query string) (assignmentsBody, string) {
		t.Helper()
		raw := c.mustDo(http.MethodGet, "/api/v1/role-assignments?"+query, nil, http.StatusOK)
		return decodeBody[assignmentsBody](t, raw), string(raw)
	}
	// pages reads every page, limit at a time, and the IDs in order.
	pages := func(t *testing.T, c *client, limit int) ([]listedAssignmentBody, int) {
		t.Helper()
		var got []listedAssignmentBody
		next := ""
		for n := 1; n < 500; n++ {
			b, raw := get(t, c, fmt.Sprintf("limit=%d&after=%s", limit, url.QueryEscape(next)))
			if len(b.Assignments) > limit {
				t.Fatalf("page %d holds %d, over the limit %d", n, len(b.Assignments), limit)
			}
			got = append(got, b.Assignments...)
			if b.Next == "" {
				if strings.Contains(raw, `"next"`) {
					t.Errorf("the last page names next: %s", raw)
				}
				return got, n
			}
			if len(b.Assignments) != limit {
				t.Errorf("page %d holds %d with more to follow, want %d", n, len(b.Assignments), limit)
			}
			next = b.Next
		}
		t.Fatal("no last page")
		return nil, 0
	}
	idsOf := func(list []listedAssignmentBody) []string {
		out := []string{}
		for _, a := range list {
			out = append(out, a.ID)
		}
		return out
	}
	unitsOf := func(list []listedAssignmentBody) map[string]int {
		out := map[string]int{}
		for _, a := range list {
			out[a.UnitID]++
		}
		return out
	}
	byKey := func(a, b listedAssignmentBody) int {
		return cmp.Or(cmp.Compare(a.UnitID, b.UnitID), cmp.Compare(a.StaffID, b.StaffID), cmp.Compare(a.ID, b.ID))
	}

	// 4 from setUpStaffed, Tia's 3 and Nok's at Ward 5A, Ward 6's 105.
	const total = 4 + 3 + 1 + 105
	var all []listedAssignmentBody

	t.Run("AC-73/the default page is 50, the largest 100, by unit, staff ID, then ID, each once", func(t *testing.T) {
		first, _ := get(t, s.admin, "")
		if len(first.Assignments) != 50 || first.Next == "" {
			t.Fatalf("default page = %d, next %q; want 50 and a cursor", len(first.Assignments), first.Next)
		}
		if empty, _ := get(t, s.admin, "limit=&after="); !slices.Equal(idsOf(empty.Assignments), idsOf(first.Assignments)) {
			t.Errorf("an empty limit and cursor are not the default first page")
		}
		var n int
		all, n = pages(t, s.admin, 100)
		if len(all) != total || n != 2 {
			t.Fatalf("by 100: %d assignments in %d pages, want %d in 2", len(all), n, total)
		}
		if !slices.IsSortedFunc(all, byKey) {
			t.Errorf("not by unit, staff ID, then ID: %+v", all)
		}
		if ids := idsOf(all); len(slices.Compact(slices.Sorted(slices.Values(ids)))) != total {
			t.Errorf("an assignment came twice: %v", ids)
		}
		for _, limit := range []int{1, 3, 50} {
			got, n := pages(t, s.admin, limit)
			if !slices.Equal(idsOf(got), idsOf(all)) || n != (total+limit-1)/limit {
				t.Errorf("by %d: %d pages, ids differ from the pages of 100: %v", limit, n, !slices.Equal(idsOf(got), idsOf(all)))
			}
		}
		if u := unitsOf(all); u[s.org.RootUnitID] != 1 || u[s.surgery.ID] != 2 || u[s.ward.ID] != 5 || u[ward6.ID] != 105 {
			t.Errorf("by unit = %v", u)
		}
	})

	t.Run("AC-73/ties on unit and staff ID are broken by ID, one a page", func(t *testing.T) {
		var tias []listedAssignmentBody
		for _, a := range all {
			if a.StaffID == "T0001" {
				tias = append(tias, a)
			}
		}
		if len(tias) != 3 || !slices.IsSortedFunc(tias, byKey) {
			t.Fatalf("Tia's = %+v, want three by ID", tias)
		}
		// From just before Tia's first, a page of one each reads her three.
		i := slices.IndexFunc(all, func(a listedAssignmentBody) bool { return a.ID == tias[0].ID })
		prev := all[i-1]
		next := pageCursor(prev.UnitID, prev.StaffID, prev.ID)
		for k := range 3 {
			b, _ := get(t, s.admin, "limit=1&after="+next)
			if len(b.Assignments) != 1 || b.Assignments[0].ID != tias[k].ID {
				t.Fatalf("tie %d = %+v, want %s", k, b.Assignments, tias[k].ID)
			}
			next = b.Next
		}
	})

	t.Run("AC-73/a ward's role manager sees only that ward's assignments, a page at a time", func(t *testing.T) {
		got, n := pages(t, nokC, 1)
		if u := unitsOf(got); len(got) != 5 || n != 5 || len(u) != 1 || u[s.ward.ID] != 5 {
			t.Errorf("Nok sees %d in %d pages at %v, want Ward 5A's 5 in 5", len(got), n, u)
		}
		if !slices.IsSortedFunc(got, byKey) {
			t.Errorf("Nok's not in order: %+v", got)
		}
		// A cursor at the root, which Nok does not manage, starts the page
		// elsewhere but shows nothing outside Ward 5A.
		for _, key := range [][]string{{s.org.RootUnitID, "", "00000000-0000-4000-8000-000000000001"},
			{ward6.ID, "G0000", "00000000-0000-4000-8000-000000000001"}} {
			b, _ := get(t, nokC, "after="+pageCursor(key...))
			for _, a := range b.Assignments {
				if a.UnitID != s.ward.ID {
					t.Errorf("after %v Nok sees %+v", key, a)
				}
			}
		}
	})

	t.Run("AC-73/a role manager at Surgery sees its subtree but not the root", func(t *testing.T) {
		got, _ := pages(t, s.wardAdmin, 7)
		if u := unitsOf(got); len(got) != total-1 || u[s.org.RootUnitID] != 0 || u[ward6.ID] != 105 {
			t.Errorf("Surgery's manager sees %d at %v, want %d without the root", len(got), u, total-1)
		}
	})

	t.Run("AC-73/no one without roles.manage reads the list", func(t *testing.T) {
		expectError(t, s.staff.do(http.MethodGet, "/api/v1/role-assignments?limit=1", nil), http.StatusForbidden, "forbidden")
		expectError(t, s.nobody.do(http.MethodGet, "/api/v1/role-assignments", nil), http.StatusForbidden, "forbidden")
		resp := s.client(t).do(http.MethodGet, "/api/v1/role-assignments", nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("signed out = %d, want 401", resp.StatusCode)
		}
	})

	t.Run("AC-73/another organisation's assignments are in neither list, whatever the cursor", func(t *testing.T) {
		if len(otherAll.Assignments) != 4 {
			t.Fatalf("the other organisation lists %d, want its own 4", len(otherAll.Assignments))
		}
		mine := idsOf(all)
		for _, a := range otherAll.Assignments {
			if slices.Contains(mine, a.ID) {
				t.Errorf("the other organisation's %s is in this one's list", a.ID)
			}
			b, _ := get(t, s.admin, "after="+pageCursor(a.UnitID, a.StaffID, a.ID))
			for _, x := range b.Assignments {
				if slices.ContainsFunc(otherAll.Assignments, func(o listedAssignmentBody) bool { return o.ID == x.ID }) {
					t.Errorf("after the other's cursor, this one reads %s", x.ID)
				}
			}
		}
		theirs, _ := pages(t, other.admin, 1)
		if !slices.Equal(idsOf(theirs), idsOf(otherAll.Assignments)) {
			t.Errorf("the other organisation's pages = %v, want %v", idsOf(theirs), idsOf(otherAll.Assignments))
		}
	})

	t.Run("AC-73/a limit or cursor the API did not offer is 400", func(t *testing.T) {
		b64 := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
		anyID := "00000000-0000-4000-8000-000000000001"
		for _, q := range []string{
			"limit=0", "limit=-1", "limit=101", "limit=abc", "limit=1.5", "limit=%201", "limit=1e2",
			"after=nope", "after=" + b64(`["a"]`) + "=", "after=" + b64("null"), "after=" + b64(`{}`),
			"after=" + b64(`[1,2,3]`), "after=" + pageCursor(s.ward.ID, "M0001"),
			"after=" + pageCursor(s.ward.ID, "M0001", anyID, anyID),
			"after=" + pageCursor("nope", "M0001", anyID), "after=" + pageCursor(s.ward.ID, "M0001", "nope"),
			"after=" + pageCursor(s.ward.ID, "M\x00", anyID),
			"after=" + pageCursor(s.ward.ID, "M0001", "00000000-0000-0000-0000-000000000000"),
			"after=" + url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(`["`+s.ward.ID+`","M0001","`+anyID+`"]`))+"+/"),
		} {
			expectError(t, s.admin.do(http.MethodGet, "/api/v1/role-assignments?"+q, nil), http.StatusBadRequest, "bad_request")
		}
		// The same cursor with every value well formed is read, as are the
		// smallest and largest limits.
		for _, q := range []string{"after=" + pageCursor(s.ward.ID, "M0001", anyID), "limit=1", "limit=100"} {
			s.admin.mustDo(http.MethodGet, "/api/v1/role-assignments?"+q, nil, http.StatusOK)
		}
	})

	t.Run("AC-73/a role given or removed while reading: no skip, no repeat, and a fresh read shows it", func(t *testing.T) {
		// Ward 5A by Nok, two a page: M0001, S0001 | T0001 ×3.
		p1, _ := get(t, nokC, "limit=2")
		if len(p1.Assignments) != 2 || p1.Assignments[1].StaffID != "S0001" || p1.Next == "" {
			t.Fatalf("page 1 = %+v", p1)
		}
		removed := p1.Assignments[1]
		s.admin.mustDo(http.MethodDelete, "/api/v1/role-assignments/"+removed.ID, nil, http.StatusNoContent)
		before := s.addPerson(t, "B0001", "Before", s.ward.ID)
		after := s.addPerson(t, "Z9999", "After", s.ward.ID)
		var given []string
		for _, p := range []string{before.ID, after.ID} {
			a := decodeBody[listedAssignmentBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/role-assignments",
				map[string]any{"personId": p, "unitId": s.ward.ID, "role": map[string]string{"builtin": "staff"}}, http.StatusCreated))
			given = append(given, a.ID)
		}
		seen := idsOf(p1.Assignments)
		next := p1.Next
		for next != "" {
			b, _ := get(t, nokC, "limit=2&after="+url.QueryEscape(next))
			seen = append(seen, idsOf(b.Assignments)...)
			next = b.Next
		}
		// The rest reads Tia's three and the one after the cursor; the one
		// given before it is not read again, nor is anything repeated.
		want := []string{p1.Assignments[0].ID, removed.ID}
		for _, a := range all {
			if a.StaffID == "T0001" {
				want = append(want, a.ID)
			}
		}
		want = append(want, given[1])
		if !slices.Equal(seen, want) {
			t.Errorf("read across the change = %v, want %v", seen, want)
		}
		fresh, _ := pages(t, nokC, 2)
		ids := idsOf(fresh)
		if len(fresh) != 6 || slices.Contains(ids, removed.ID) || !slices.Contains(ids, given[0]) ||
			!slices.Contains(ids, given[1]) || !slices.IsSortedFunc(fresh, byKey) {
			t.Errorf("fresh read = %+v, want 6 by key with both given and without the removed", fresh)
		}
		if ids[0] != given[0] {
			t.Errorf("B0001's should come first: %v", ids)
		}
	})
}
