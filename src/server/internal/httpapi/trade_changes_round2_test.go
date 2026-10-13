package httpapi

import (
	"maps"
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-54: a deactivation records in person.deactivated what it did to the
// person's trades, and the person, whose trades are settled before they
// are marked inactive, is told nothing of it.
func TestAC54ADeactivationRecordsWhatItDidToTrading(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	s := r.addShift(t, r.ann, r.morning, 10)
	r.publish(t)
	l := r.released(t, r.ann, s.ID)
	r.admin.mustDo(http.MethodPut, "/api/v1/people/"+r.ann.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
	if got, ok := r.listing(t, l.ID); !ok || got.State != trade.Cancelled {
		t.Fatalf("listing = %+v, %v; want cancelled", got, ok)
	}
	t.Run("AC-54/person.deactivated counts what was withdrawn, cancelled and flagged", func(t *testing.T) {
		got := r.events(t, "person.deactivated")
		want := map[string]string{"active": "false", "withdrawn": "0", "cancelled": "1", "flagged": "1"}
		if len(got) != 1 || !maps.Equal(got[0].After, want) {
			t.Errorf("person.deactivated = %+v, want After %v", got, want)
		}
	})
	t.Run("AC-54/Ann is not told her own listing was cancelled", func(t *testing.T) {
		if n := count(r.noticed(t, r.ann), notice.KindTradeCancelled); n != 0 {
			t.Errorf("Ann has %d cancellation notices, want 0", n)
		}
	})
	t.Run("AC-54/a reactivation records no trading counts", func(t *testing.T) {
		r.admin.mustDo(http.MethodPut, "/api/v1/people/"+r.ann.ID+"/active", map[string]bool{"active": true}, http.StatusOK)
		got := r.events(t, "person.reactivated")
		if len(got) != 1 || !maps.Equal(got[0].After, map[string]string{"active": "true"}) {
			t.Errorf("person.reactivated = %+v, want After active true only", got)
		}
	})
}
