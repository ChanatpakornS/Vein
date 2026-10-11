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

// released releases shift shiftID for its holder p, at the clock's time,
// straight through the trade package, and returns the listing.
func (r rostered) released(t *testing.T, p people.Person, shiftID string) trade.Listing {
	t.Helper()
	var l trade.Listing
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		l, err = trade.Release(context.Background(), tx, p.ID, shiftID, trade.Offer{}, r.clock.Now())
		return err
	})
	return l
}

// listing returns listing id, or ok false once it is gone.
func (r rostered) listing(t *testing.T, id string) (l trade.Listing, ok bool) {
	t.Helper()
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		l, err = trade.Get(context.Background(), tx, id)
		ok = err == nil
		return nil
	})
	return l, ok
}

// noticed returns the kinds of person p's notices, newest first.
func (r rostered) noticed(t *testing.T, p people.Person) []notice.Kind {
	t.Helper()
	var kinds []notice.Kind
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		list, _, err := notice.List(context.Background(), tx, p.ID)
		for _, n := range list {
			kinds = append(kinds, n.Kind)
		}
		return err
	})
	return kinds
}

// count returns how many of kinds are kind.
func count(kinds []notice.Kind, kind notice.Kind) int {
	n := 0
	for _, k := range kinds {
		if k == kind {
			n++
		}
	}
	return n
}

// AC-17: a Roster Manager's change to a listed shift, or its removal,
// cancels the listing and tells everyone involved.
func TestAC17EditingAListedShiftCancelsTheListing(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	changed := r.addShift(t, r.ann, r.morning, 10)
	removed := r.addShift(t, r.ann, r.morning, 12)
	r.publish(t)
	first, second := r.released(t, r.ann, changed.ID), r.released(t, r.ann, removed.ID)
	t.Run("AC-17/changing the shift cancels its listing", func(t *testing.T) {
		r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+changed.ID,
			map[string]string{"date": changed.Date, "shiftTypeId": r.night.ID, "holderId": r.ann.ID}, http.StatusOK)
		if l, ok := r.listing(t, first.ID); !ok || l.State != trade.Cancelled {
			t.Errorf("listing = %+v, %v; want cancelled", l, ok)
		}
	})
	t.Run("AC-17/removing the shift tells the holder before the listing goes with it", func(t *testing.T) {
		r.manager.mustDo(http.MethodDelete, "/api/v1/shifts/"+removed.ID, nil, http.StatusNoContent)
		if _, ok := r.listing(t, second.ID); ok {
			t.Errorf("the removed shift's listing is still there")
		}
	})
	if n := count(r.noticed(t, r.ann), notice.KindTradeCancelled); n != 2 {
		t.Errorf("AC-17: Ann has %d cancellation notices, want 2", n)
	}
}

// AC-17: a change that changes nothing leaves the listing open.
func TestAC17AnUnchangedShiftKeepsItsListing(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	s := r.addShift(t, r.ann, r.morning, 10)
	r.publish(t)
	l := r.released(t, r.ann, s.ID)
	r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+s.ID,
		map[string]string{"date": s.Date, "shiftTypeId": r.morning.ID, "holderId": r.ann.ID}, http.StatusOK)
	if got, ok := r.listing(t, l.ID); !ok || got.State != trade.Open {
		t.Errorf("AC-17: listing = %+v, %v; want open", got, ok)
	}
}

// AC-54: deactivating a person over the API cancels their listings.
func TestAC54DeactivatingAPersonCancelsTheirListings(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	s := r.addShift(t, r.ann, r.morning, 10)
	r.publish(t)
	l := r.released(t, r.ann, s.ID)
	r.admin.mustDo(http.MethodPut, "/api/v1/people/"+r.ann.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
	if got, ok := r.listing(t, l.ID); !ok || got.State != trade.Cancelled {
		t.Errorf("AC-54: listing = %+v, %v; want cancelled", got, ok)
	}
	t.Run("AC-54/the shift is flagged to Ward 5A's Roster Manager", func(t *testing.T) {
		var rosa people.Person
		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
			var err error
			rosa, err = people.Get(context.Background(), tx, r.managerID)
			return err
		})
		if n := count(r.noticed(t, rosa), notice.KindShiftFlagged); n != 1 {
			t.Errorf("Rosa has %d flags, want 1", n)
		}
	})
}

// AC-16 and AC-17: a re-import that removes a listed shift cancels its
// listing and tells the holder, as a removal by hand does.
func TestAC17AReImportThatRemovesAListedShiftCancelsItsListing(t *testing.T) {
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
	applied := r.importRoster(t, r.manager, rosterFile(t, days, rosterLine{"N0001", map[int]string{10: "ช"}}), true, published.Revision)
	if !applied.Applied || applied.RemovedCount != 1 {
		t.Fatalf("applied = %+v, want the 11th's morning removed", applied)
	}
	if _, ok := r.listing(t, l.ID); ok {
		t.Errorf("AC-17: the removed shift's listing is still there")
	}
	if n := count(r.noticed(t, r.ann), notice.KindTradeCancelled); n != 1 {
		t.Errorf("AC-17: Ann's notices = %v, want the cancellation", r.noticed(t, r.ann))
	}
}
