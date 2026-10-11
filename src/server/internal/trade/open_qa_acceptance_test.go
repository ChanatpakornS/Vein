package trade_test

import (
	"reflect"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-25 and AC-42 (round 2): Open for me checks each listing as no listing
// at all, from counts read once. Its results must still be exactly what
// Preview gives for that listing, with trades approved and pending in the
// month, a pending take next to the listed shift, and the trade quota
// reached.
func TestAC25QAOpenForMeReportsWhatPreviewReports(t *testing.T) {
	f := newFixture(t)
	// Cat (Ward 5B) has taken four trades in November: three approved, one
	// pending, all Ann's, the pending one her morning of the 7th.
	for _, day := range []int{3, 5} {
		f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, day), f.cat.ID, trade.KindRelease, trade.Approved)
	}
	f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 2), f.cat.ID, trade.KindRelease, trade.Approved)
	f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 7), f.cat.ID, trade.KindRelease, trade.Pending)
	// Open listings, all Ann's: the afternoon of the 7th, straight after Cat's
	// pending morning; the morning of the 20th; the night of the 22nd.
	listed := []string{
		f.shift(t, f.ward, f.ann, f.afternoon, 7),
		f.shift(t, f.ward, f.ann, f.morning, 20),
		f.shift(t, f.ward, f.ann, f.night, 22),
	}
	for _, s := range listed {
		if _, err := f.release(t, f.ann, s, trade.Offer{}, at(1, 0)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		p    people.Person
		want int
	}{{f.cat, 3}, {f.dee, 3}, {f.eve, 0}} {
		p, offered := c.p, f.openFor(t, c.p)
		t.Run("AC-25/"+p.Name+"'s Open for me matches Preview listing by listing", func(t *testing.T) {
			if len(offered) != c.want {
				t.Fatalf("OpenFor(%s) has %d listings, want %d", p.Name, len(offered), c.want)
			}
			for _, o := range offered {
				want, refused := f.preview(t, p, o.Listing.ID)
				if refused != nil && !trade.RequestRefused(refused) {
					t.Fatalf("Preview(%s, %s): %v", p.Name, o.Listing.ID, refused)
				}
				if !reflect.DeepEqual(o.Report.Results, want.Results) {
					t.Errorf("listing of shift %s: OpenFor results\n%+v\nPreview results\n%+v", o.Shift.ID, o.Report.Results, want.Results)
				}
			}
		})
	}
	t.Run("AC-25/Cat's results show the trade quota reached and the pending take next to the 7th", func(t *testing.T) {
		quota, duty := false, false
		for _, o := range f.openFor(t, f.cat) {
			for _, r := range o.Report.Results {
				if r.Passed || r.Side != rules.Taker {
					continue
				}
				if r.Rule == rules.TradeQuota {
					quota = true
				}
				if o.Shift.ID == listed[0] && r.Rule == rules.Duty {
					duty = true
				}
			}
		}
		if !quota || !duty {
			t.Errorf("Cat's Open for me: trade quota failing %v, continuous duty failing on the 7th %v; want both", quota, duty)
		}
	})
}
