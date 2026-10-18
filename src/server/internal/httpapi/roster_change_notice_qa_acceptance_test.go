package httpapi

import (
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-64: a re-import that removes a listed shift is a Roster Manager's
// removal too, so the holder's trade.cancelled notice names the shift's
// date and shift type and says the roster changed, as a removal by hand
// does.
func TestAC64QAReImportThatRemovesAListedShiftSaysTheRosterChanged(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.assign(t, r.ann.ID, r.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	annC := r.signedIn(t, r.ann)
	days := r.month.Days()
	first := r.importRoster(t, r.manager, rosterFile(t, days, rosterLine{"N0001", map[int]string{10: "ช", 11: "ช"}}), true, 0)
	published := decodeBody[publishedBody](t, r.manager.mustDo(http.MethodPost, "/api/v1/rosters/"+r.getRoster(t, r.manager).ID+"/publish",
		map[string]int{"revision": first.Revision}, http.StatusOK))
	var listed string
	for _, s := range r.getRoster(t, r.manager).Shifts {
		if s.Date == r.month.Date(11) {
			listed = s.ID
		}
	}
	r.released(t, r.ann, listed)
	applied := r.importRoster(t, r.manager, rosterFile(t, days, rosterLine{"N0001", map[int]string{10: "ช"}}), true, published.Revision)
	if !applied.Applied || applied.RemovedCount != 1 {
		t.Fatalf("applied = %+v, want the 11th's morning removed", applied)
	}
	t.Run("AC-64/the holder is told the roster changed, with the removed shift's date and type", func(t *testing.T) {
		n, ok := newestCancellation(t, annC)
		want := noticeShiftBody{Date: r.month.Date(11), Code: "ช", Label: "Morning", UnitName: "Ward 5A"}
		if !ok || n.RosterChange == nil || *n.RosterChange != want || n.ShiftID != "" {
			t.Errorf("notice = %+v, %v; want a removed shift's rosterChange %+v", n, ok, want)
		}
	})
}
