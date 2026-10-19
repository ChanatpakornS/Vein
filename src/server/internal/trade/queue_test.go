package trade_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// queuePage returns approver's queue page of limit after key after.
func (f fixture) queuePage(t *testing.T, approver people.Person, after *trade.QueueKey, limit int) ([]trade.Queued, bool) {
	t.Helper()
	var page []trade.Queued
	var more bool
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		page, more, err = trade.QueuePage(ctx, tx, approver.ID, after, limit)
		return err
	})
	return page, more
}

// queueIDs returns the listing IDs of page, in its order.
func queueIDs(page []trade.Queued) []string {
	ids := make([]string, 0, len(page))
	for _, q := range page {
		ids = append(ids, q.Listing.ID)
	}
	return ids
}

// AC-72: an approver's queue comes a page at a time, soonest shift first,
// each page after the key of the last one's last listing; a listing
// decided between pages and one added after the key repeat or skip none.
func TestAC72TheApprovalsQueueComesAPageAtATime(t *testing.T) {
	f := newFixture(t)
	// Ann gives Cat a morning on each of days 2 to 8: seven pending
	// releases of Ward 5A, routed to Pat.
	var listings []string
	for day := 2; day <= 8; day++ {
		listings = append(listings, f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, day), f.cat.ID,
			trade.KindRelease, trade.Pending))
	}
	// Pat gives Cat his own night on day 4, which goes to Sam, at Surgery.
	pats := f.tradeRaw(t, f.shift(t, f.ward, f.pat, f.night, 4), f.cat.ID, trade.KindRelease, trade.Pending)
	first, more := f.queuePage(t, f.pat, nil, 3)
	t.Run("AC-72/the first page is the three soonest, with a cursor to the next", func(t *testing.T) {
		if !more || !slices.Equal(queueIDs(first), listings[:3]) {
			t.Fatalf("first page = %v, more %v; want %v and more", queueIDs(first), more, listings[:3])
		}
		q := first[0]
		if q.Shift.HolderName != "Ann" || q.Picked == nil || q.Picked.Name != "Cat" || q.Requests != 1 {
			t.Errorf("first = shift held by %q, picked %+v, %d requests; want Ann's, Cat, 1", q.Shift.HolderName, q.Picked, q.Requests)
		}
	})
	// Between pages, Pat rejects the first listing, which was shown, and
	// the fifth, which was not yet; Ann gives Cat day 9, after the page,
	// and day 1, before it.
	for _, l := range []string{listings[0], listings[4]} {
		if _, err := f.reject(t, f.pat, l, f.listing(t, l).PickedRequestID, "short-staffed"); err != nil {
			t.Fatal(err)
		}
	}
	later := f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 9), f.cat.ID, trade.KindRelease, trade.Pending)
	earlier := f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 1), f.cat.ID, trade.KindRelease, trade.Pending)
	key := first[len(first)-1].Key()
	second, more := f.queuePage(t, f.pat, &key, 3)
	key = second[len(second)-1].Key()
	third, last := f.queuePage(t, f.pat, &key, 3)
	t.Run("AC-72/the next pages hold the rest once each: none repeated, none skipped", func(t *testing.T) {
		got := append(queueIDs(second), queueIDs(third)...)
		want := []string{listings[3], listings[5], listings[6], later}
		if !more || last || !slices.Equal(got, want) {
			t.Errorf("next pages = %v (more %v, then %v), want %v, then no more", got, more, last, want)
		}
	})
	t.Run("AC-72/a listing added before the cursor is first on a fresh first page", func(t *testing.T) {
		fresh, _ := f.queuePage(t, f.pat, nil, 3)
		if ids := queueIDs(fresh); len(ids) == 0 || ids[0] != earlier {
			t.Errorf("fresh first page = %v, want %s first", ids, earlier)
		}
	})
	t.Run("AC-72/an approver above sees only what is routed to them, past what is not", func(t *testing.T) {
		if page, more := f.queuePage(t, f.sam, nil, 1); !slices.Equal(queueIDs(page), []string{pats}) || more {
			t.Errorf("Sam's queue = %v, more %v; want Pat's release only", queueIDs(page), more)
		}
	})
}
