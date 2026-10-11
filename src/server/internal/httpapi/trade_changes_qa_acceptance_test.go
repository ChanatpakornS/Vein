package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaAsk has p request listing listingID straight through the trade
// package, at the clock's time, and returns the request.
func (r rostered) qaAsk(t *testing.T, p people.Person, listingID string) trade.Request {
	t.Helper()
	var req trade.Request
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		req, _, err = trade.MakeRequest(context.Background(), tx, p.ID, listingID, r.clock.Now())
		return err
	})
	return req
}

// qaRequest returns request id.
func (r rostered) qaRequest(t *testing.T, id string) trade.Request {
	t.Helper()
	var req trade.Request
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		req, err = trade.GetRequest(context.Background(), tx, id)
		return err
	})
	return req
}

// qaManager returns Ward 5A's Roster Manager, Rosa.
func (r rostered) qaManager(t *testing.T) people.Person {
	t.Helper()
	var rosa people.Person
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		rosa, err = people.Get(context.Background(), tx, r.managerID)
		return err
	})
	return rosa
}

// AC-17: editing a listed shift over the API declines its requests as
// shift_changed and tells the requester as well as the holder.
func TestAC17QAEditingAListedShiftTellsTheRequester(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	s := r.addShift(t, r.ann, r.morning, 10)
	r.publish(t)
	l := r.released(t, r.ann, s.ID)
	req := r.qaAsk(t, r.cat, l.ID)
	r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+s.ID,
		map[string]string{"date": r.month.Date(12), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID}, http.StatusOK)
	if got, ok := r.listing(t, l.ID); !ok || got.State != trade.Cancelled {
		t.Errorf("AC-17: listing = %+v, %v; want cancelled", got, ok)
	}
	if got := r.qaRequest(t, req.ID); got.State != trade.RequestDeclined || got.Reason != trade.DeclinedShiftChanged {
		t.Errorf("AC-17: Cat's request = %s, %q; want declined, shift_changed", got.State, got.Reason)
	}
	for _, p := range []people.Person{r.ann, r.cat} {
		if n := count(r.noticed(t, p), notice.KindTradeCancelled); n != 1 {
			t.Errorf("AC-17: %s has %d cancellation notices, want 1", p.Name, n)
		}
	}
	if n := count(r.noticed(t, r.qaManager(t)), notice.KindTradeCancelled); n != 0 {
		t.Errorf("AC-17: the Roster Manager who made the change has %d cancellation notices, want 0", n)
	}
}

// AC-17: a change the roster refuses changes nothing, so the listing stays
// open and no one is told.
func TestAC17QARefusedChangeKeepsTheListing(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	s := r.addShift(t, r.ann, r.morning, 10)
	r.addShift(t, r.ann, r.night, 11)
	r.publish(t)
	l := r.released(t, r.ann, s.ID)
	expectError(t, r.manager.do(http.MethodPut, "/api/v1/shifts/"+s.ID,
		map[string]string{"date": r.month.Date(11), "shiftTypeId": r.night.ID, "holderId": r.ann.ID}), http.StatusConflict, "shift_overlap")
	if got, ok := r.listing(t, l.ID); !ok || got.State != trade.Open {
		t.Errorf("AC-17: listing = %+v, %v; want open", got, ok)
	}
	if n := count(r.noticed(t, r.ann), notice.KindTradeCancelled); n != 0 {
		t.Errorf("AC-17: Ann has %d cancellation notices, want 0", n)
	}
}

// AC-16: a re-import that keeps a listed shift leaves its listing open.
func TestAC16QAReImportThatKeepsAListedShiftKeepsItsListing(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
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
	l := r.released(t, r.ann, listed)
	applied := r.importRoster(t, r.manager,
		rosterFile(t, days, rosterLine{"N0001", map[int]string{10: "ช", 11: "ช", 13: "ช"}}), true, published.Revision)
	if !applied.Applied || applied.RemovedCount != 0 || applied.AddedCount != 1 {
		t.Fatalf("applied = %+v, want the 13th added and nothing removed", applied)
	}
	if got, ok := r.listing(t, l.ID); !ok || got.State != trade.Open {
		t.Errorf("AC-16: listing = %+v, %v; want open", got, ok)
	}
	if n := count(r.noticed(t, r.ann), notice.KindTradeCancelled); n != 0 {
		t.Errorf("AC-16: Ann has %d cancellation notices, want 0", n)
	}
}

// AC-54: a deactivation that changes nothing, or a reactivation, does not
// flag the shifts again.
func TestAC54QADeactivatingTwiceFlagsOnce(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	s := r.addShift(t, r.ann, r.morning, 10)
	r.publish(t)
	l := r.released(t, r.ann, s.ID)
	path := "/api/v1/people/" + r.ann.ID + "/active"
	r.admin.mustDo(http.MethodPut, path, map[string]bool{"active": false}, http.StatusOK)
	r.admin.mustDo(http.MethodPut, path, map[string]bool{"active": false}, http.StatusOK)
	rosa := r.qaManager(t)
	if n := count(r.noticed(t, rosa), notice.KindShiftFlagged); n != 1 {
		t.Errorf("AC-54: Rosa has %d flags after two deactivations, want 1", n)
	}
	r.admin.mustDo(http.MethodPut, path, map[string]bool{"active": true}, http.StatusOK)
	t.Run("AC-54/reactivating flags nothing and leaves the listing cancelled", func(t *testing.T) {
		if n := count(r.noticed(t, rosa), notice.KindShiftFlagged); n != 1 {
			t.Errorf("Rosa has %d flags, want 1", n)
		}
		if got, ok := r.listing(t, l.ID); !ok || got.State != trade.Cancelled {
			t.Errorf("listing = %+v, %v; want cancelled", got, ok)
		}
	})
}
