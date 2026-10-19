package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73 over the API: GET /role-assignments answers ?limit= assignments at
// most, by unit, then staff ID, with next while more follow, of the units
// where the caller manages roles.
func TestAC73TheRoleAssignmentListIsPagedOverTheAPI(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	all := decodeBody[assignmentsBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK))
	t.Run("AC-73/pages of one until no more follow hold the list once each", func(t *testing.T) {
		var want, got []string
		for _, a := range all.Assignments {
			want = append(want, a.ID)
		}
		next := ""
		for pages := 1; ; pages++ {
			b := decodeBody[assignmentsBody](t, s.admin.mustDo(http.MethodGet,
				"/api/v1/role-assignments?limit=1&after="+url.QueryEscape(next), nil, http.StatusOK))
			for _, a := range b.Assignments {
				got = append(got, a.ID)
			}
			if b.Next == "" {
				if pages != len(want) {
					t.Errorf("%d pages, want %d", pages, len(want))
				}
				break
			}
			next = b.Next
		}
		if len(want) != 4 || all.Next != "" || !slices.Equal(got, want) {
			t.Errorf("pages = %v, want the default page's %v, of 4 and no cursor (%q)", got, want, all.Next)
		}
	})
	t.Run("AC-73/a cursor or limit the API did not offer is refused", func(t *testing.T) {
		for _, q := range []string{"after=nope", "after=" + pageCursor(s.org.RootUnitID, "A0001"),
			"after=" + pageCursor("nope", "A0001", s.adminAssignment.ID),
			"after=" + pageCursor(s.org.RootUnitID, "A\x00", s.adminAssignment.ID), "limit=0", "limit=101"} {
			expectError(t, s.admin.do(http.MethodGet, "/api/v1/role-assignments?"+q, nil), http.StatusBadRequest, "bad_request")
		}
	})
}
