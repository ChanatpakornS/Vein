package httpapi

import (
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// newestCancellation returns the newest trade.cancelled notice c's person
// has, all of them unread.
func newestCancellation(t *testing.T, c *client) (noticeBody, bool) {
	t.Helper()
	got := decodeBody[noticesBody](t, c.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
	for _, n := range got.Notices {
		if n.Kind == notice.KindTradeCancelled {
			return n, true
		}
	}
	return noticeBody{}, false
}

// AC-64: removing a shift with an active listing tells everyone involved
// that the roster changed, naming the shift's date and shift type, though
// the shift is gone.
func TestAC64RemovingAListedShiftSaysTheRosterChanged(t *testing.T) {
	tr := setUpTrading(t)
	tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.manager.mustDo(http.MethodDelete, "/api/v1/shifts/"+tr.annShift.ID, nil, http.StatusNoContent)
	want := noticeShiftBody{Date: tr.annShift.Date, Code: "ช", Label: "Morning", UnitName: "Ward 5A"}
	for _, p := range []struct {
		name string
		c    *client
	}{{"the holder", tr.annC}, {"the picked requester", tr.catC}, {"the approver", tr.approver}} {
		t.Run("AC-64/"+p.name+" is told the roster changed, with the shift's date and type", func(t *testing.T) {
			n, ok := newestCancellation(t, p.c)
			if !ok || n.RosterChange == nil || *n.RosterChange != want || n.ShiftID != "" {
				t.Errorf("notice = %+v, %v; want a removed shift's rosterChange %+v", n, ok, want)
			}
		})
	}
}

// AC-64: changing a listed shift tells everyone involved that the roster
// changed, naming the shift as it was before the change, and still leads
// to it; a holder's own cancellation reads as before.
func TestAC64ChangingAListedShiftSaysTheRosterChanged(t *testing.T) {
	tr := setUpTrading(t)
	tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+tr.annShift.ID,
		map[string]string{"date": tr.annShift.Date, "shiftTypeId": tr.night.ID, "holderId": tr.ann.ID}, http.StatusOK)
	t.Run("AC-64/the requester is told the roster changed, with the shift as it was", func(t *testing.T) {
		n, ok := newestCancellation(t, tr.catC)
		want := noticeShiftBody{Date: tr.annShift.Date, Code: "ช", Label: "Morning", UnitName: "Ward 5A"}
		if !ok || n.RosterChange == nil || *n.RosterChange != want || n.ShiftID != tr.annShift.ID {
			t.Errorf("notice = %+v, %v; want rosterChange %+v and the shift", n, ok, want)
		}
	})
	t.Run("AC-64/a holder's own cancellation has no roster change", func(t *testing.T) {
		l := decodeBody[listingBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.catShift.ID+"/release",
			map[string]any{}, http.StatusCreated))
		tr.deeC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated)
		tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK)
		if n, ok := newestCancellation(t, tr.deeC); !ok || n.RosterChange != nil || n.ShiftID != tr.catShift.ID {
			t.Errorf("notice = %+v, %v; want a plain cancellation of Cat's shift", n, ok)
		}
	})
}
