package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa093History returns shiftID's history as c reads it: for each event of
// action, its changes by field.
func qa093History(t *testing.T, c *client, shiftID, action string) []map[string]string {
	t.Helper()
	got := decodeBody[veinDetailBody](t, c.mustDo(http.MethodGet, "/api/v1/shifts/"+shiftID, nil, http.StatusOK))
	var out []map[string]string
	for _, h := range got.History {
		if h.Action != action {
			continue
		}
		m := map[string]string{}
		for _, ch := range h.Changes {
			m[ch.Field] = ch.To
		}
		out = append(out, m)
	}
	return out
}

// qa093Ward5B adds Ward 5B under Surgery, as in AC-24, and Bea, at home
// there with Staff, signed in.
func qa093Ward5B(t *testing.T, tr trading) *client {
	t.Helper()
	var ward5B org.Unit
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		var err error
		ward5B, err = org.AddUnit(context.Background(), tx, tr.surgery.ID, "Ward 5B")
		return err
	})
	bea := tr.addPerson(t, "N0093", "Bea", ward5B.ID)
	tr.assign(t, bea.ID, ward5B.ID, rbac.RoleRef{Builtin: rbac.Staff})
	return tr.signedIn(t, bea)
}

// AC-25 (with AC-24's "Cat | Ward 5A | allowed"): a listed shift of a
// sibling unit inside Bea's boundary appears in her Open for me, and its
// detail opens: the trade panel with her results, and the shift itself.
// Dee is checked too: at Surgery she already sees Ward 5A's roster.
func TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail(t *testing.T) {
	tr := setUpTrading(t)
	beaC := qa093Ward5B(t, tr)
	tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release", map[string]any{"onTop": 500}, http.StatusCreated)
	month := "from=" + tr.month.Date(1) + "&to=" + tr.month.Date(30)
	for _, c := range []struct {
		name   string
		client *client
	}{{"Bea at Ward 5B", beaC}, {"Dee at Surgery", tr.deeC}} {
		t.Run("AC-25/"+c.name+" sees Ward 5A's listed shift in Open for me", func(t *testing.T) {
			got := decodeBody[openShiftsBody](t, c.client.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK))
			if len(got.Shifts) != 1 || got.Shifts[0].Shift.ID != tr.annShift.ID || got.Shifts[0].Shift.Listing == nil ||
				got.Shifts[0].Shift.Listing.OnTop != 500 {
				t.Errorf("Open for me = %+v, want Ann's shift with its on-top amount", got.Shifts)
			}
		})
		t.Run("AC-25/its trade panel gives "+c.name+" their results", func(t *testing.T) {
			got := tradeOf(t, c.client, tr.annShift.ID)
			if got.Listing == nil || got.MyReport == nil {
				t.Errorf("trade panel = %+v, want the listing and the caller's report", got)
			}
		})
		t.Run("AC-25/its detail opens for "+c.name, func(t *testing.T) {
			resp := c.client.do(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID, nil)
			body := readBody(t, resp)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /shifts/{id} = %d %s; want 200: a shift shown in Open for me must open in its detail (AC-25)",
					resp.StatusCode, body)
			}
			got := decodeBody[veinDetailBody](t, body)
			if got.ID != tr.annShift.ID || got.Status != veinOpen || got.Listing == nil || got.Listing.OnTop != 500 {
				t.Errorf("detail = %+v, want Ann's shift, open, with its on-top amount", got.veinBody)
			}
		})
	}
}

// AC-25: a shift inside Cat's boundary that she cannot book (it overlaps
// her own) is in her Open for me, not requestable, and every failing check
// is given with its limit and actual value.
func TestAC25QAAnUnbookableShiftIsShownWithEveryFailingCheck(t *testing.T) {
	tr := setUpTrading(t)
	clash := tr.addShift(t, tr.ann, tr.morning, 12) // Cat holds the morning of the 12th too
	tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+clash.ID+"/release", map[string]any{}, http.StatusCreated)
	month := "from=" + tr.month.Date(1) + "&to=" + tr.month.Date(30)
	got := decodeBody[openShiftsBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK))
	var row *openShiftBody
	for i := range got.Shifts {
		if got.Shifts[i].Shift.ID == clash.ID {
			row = &got.Shifts[i]
		}
	}
	if row == nil {
		t.Fatalf("Cat's Open for me = %+v, want the clashing shift shown", got.Shifts)
	}
	t.Run("AC-25/it is not requestable and blocks", func(t *testing.T) {
		if row.CanRequest || row.Report.Outcome != rules.Blocked {
			t.Errorf("row = %+v, want canRequest false and a block", row)
		}
	})
	t.Run("AC-25/every failing check has its limit and actual value", func(t *testing.T) {
		overlap := false
		for _, r := range row.Report.Results {
			if r.Passed {
				continue
			}
			if r.Rule == rules.Overlap {
				overlap = true
			}
			if r.Limit == "" || r.Actual == "" {
				t.Errorf("failing result %+v lacks its limit or actual value", r)
			}
		}
		if !overlap {
			t.Errorf("results = %+v, want the overlap failing", row.Report.Results)
		}
	})
	t.Run("AC-25/its trade panel says the same", func(t *testing.T) {
		panel := tradeOf(t, tr.catC, clash.ID)
		if panel.CanRequest || panel.MyReport == nil || panel.MyReport.Outcome != rules.Blocked {
			t.Errorf("trade panel = %+v, want not requestable, blocked", panel)
		}
	})
}

// AC-21: a vein's history shows a trade's state and on-top amount to
// anyone who may see the shift; the holder's own words show to the holder.
func TestAC21QAHistoryShowsATradesStateAndOnTop(t *testing.T) {
	tr := setUpTrading(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{"onTop": 500, "reason": "Family"}, http.StatusCreated))
	for _, c := range []struct {
		name       string
		client     *client
		wantReason string
	}{{"Ann, the holder", tr.annC, "Family"}, {"Cat, a unit-mate", tr.catC, ""}} {
		t.Run("AC-21/"+c.name+" reads the release's state and on-top amount", func(t *testing.T) {
			events := qa093History(t, c.client, tr.annShift.ID, "listing.released")
			if len(events) != 1 {
				t.Fatalf("listing.released events = %v, want one", events)
			}
			e := events[0]
			if e["state"] != "open" || e["onTop"] != "500" || e["reason"] != c.wantReason {
				t.Errorf("changes = %v, want state open, onTop 500, reason %q", e, c.wantReason)
			}
		})
	}
	t.Run("AC-21/a cancellation's Vein code shows to everyone", func(t *testing.T) {
		tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK)
		events := qa093History(t, tr.catC, tr.annShift.ID, "listing.cancelled")
		if len(events) != 1 || events[0]["state"] != "cancelled" || events[0]["reason"] != "listing_cancelled" {
			t.Errorf("Cat's listing.cancelled events = %v, want state cancelled, reason listing_cancelled", events)
		}
	})
}

// AC-58: another organisation's listing is never in Open for me or my
// trades, and its shift and trade panel read as not found.
func TestAC58QAAnotherOrganisationsListingIsNotInOpenForMe(t *testing.T) {
	tr := setUpTrading(t)
	other := setUpTrading(t)
	other.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+other.annShift.ID+"/release", map[string]any{"reason": "Secret"},
		http.StatusCreated)
	month := "from=" + tr.month.Date(1) + "&to=" + tr.month.Date(30)
	t.Run("AC-58/Open for me has none of it", func(t *testing.T) {
		for _, c := range []*client{tr.catC, tr.deeC, tr.admin} {
			raw := c.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK)
			got := decodeBody[openShiftsBody](t, raw)
			if len(got.Shifts) != 0 || strings.Contains(string(raw), other.annShift.ID) {
				t.Errorf("Open for me = %s, want nothing of the other organisation", raw)
			}
		}
	})
	t.Run("AC-58/my trades has none of it", func(t *testing.T) {
		raw := tr.annC.mustDo(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK)
		if strings.Contains(string(raw), other.annShift.ID) || strings.Contains(string(raw), "Secret") {
			t.Errorf("my trades = %s, want nothing of the other organisation", raw)
		}
	})
	t.Run("AC-58/its shift and trade panel are not found", func(t *testing.T) {
		expectError(t, tr.catC.do(http.MethodGet, "/api/v1/shifts/"+other.annShift.ID, nil), http.StatusNotFound, "not_found")
		expectError(t, tr.catC.do(http.MethodGet, "/api/v1/shifts/"+other.annShift.ID+"/trade", nil), http.StatusNotFound,
			"not_found")
	})
}
