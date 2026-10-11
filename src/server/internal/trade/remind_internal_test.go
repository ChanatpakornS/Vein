package trade

import (
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// AC-47: only the three listings a trade can wait on have an audience;
// any other kind and state, such as a pending vacancy, which the state
// machine and listings_vacancy_check never allow, is an error rather than
// a reminder to the wrong people.
func TestAC47OnlyAListingThatWaitsOnSomeoneHasAnAudience(t *testing.T) {
	s := roster.Shift{ID: "shift", UnitID: "ward", HolderID: "ann"}
	for _, l := range []Listing{
		{ID: "l1", Kind: KindVacancy, State: Pending},
		{ID: "l2", Kind: KindRelease, State: Approved},
		{ID: "l3", Kind: "swap", State: Open},
	} {
		t.Run("AC-47/a "+string(l.State)+" "+string(l.Kind)+" is an error", func(t *testing.T) {
			if to, err := audience(nil, nil, l, s, "dee", []string{"cat"}); err == nil {
				t.Errorf("audience = %v, want an error", to)
			}
		})
	}
	t.Run("AC-47/a pending release with no picked request is an error", func(t *testing.T) {
		if to, err := audience(nil, nil, Listing{ID: "l4", Kind: KindRelease, State: Pending}, s, "", nil); err == nil {
			t.Errorf("audience = %v, want an error", to)
		}
	})
}
