package trade_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qa148VanishingTx is a transaction in which every roster is unpublished
// just before QueuePage's second read of its page's shifts (the listed
// shifts read, the one naming holder_name) and published again at the
// statement after it, so the page's shifts go between QueuePage's two
// reads, as when a roster is unpublished by another transaction. times
// bounds how often it happens; below 0 is always.
type qa148VanishingTx struct {
	pgx.Tx
	t        *testing.T
	times    int
	restore  bool
	vanished int
}

func (v *qa148VanishingTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if v.restore {
		v.restore = false
		if _, err := v.Tx.Exec(ctx, `UPDATE rosters SET status = 'published', published_at = now()`); err != nil {
			v.t.Fatalf("republish: %v", err)
		}
	}
	if strings.Contains(sql, "holder_name") && v.times != 0 {
		v.times--
		v.vanished++
		if _, err := v.Tx.Exec(ctx, `UPDATE rosters SET status = 'draft', published_at = NULL`); err != nil {
			v.t.Fatalf("unpublish: %v", err)
		}
		v.restore = true
	}
	return v.Tx.Query(ctx, sql, args...)
}

// qa148VanishingPage reads Pat's queue page of limit after after in a
// transaction whose shifts vanish between QueuePage's reads times times.
func (f fixture) qa148VanishingPage(t *testing.T, after *trade.QueueKey, limit, times int) ([]trade.Queued, bool, int) {
	t.Helper()
	var page []trade.Queued
	var more bool
	var vanished int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		v := &qa148VanishingTx{Tx: tx, t: t, times: times}
		var err error
		page, more, err = trade.QueuePage(ctx, v, f.pat.ID, after, limit)
		vanished = v.vanished
		if v.restore { // the last read vanished: leave the rosters published
			_, err2 := tx.Exec(ctx, `UPDATE rosters SET status = 'published', published_at = now()`)
			if err == nil {
				err = err2
			}
		}
		return err
	})
	return page, more, vanished
}

// AC-72 QA round 2: when every listing of a page loses its shift between
// QueuePage's two reads while more follow, QueuePage reads on past them
// and returns the next page, never an empty page that says more follow;
// when every page empties so, it ends with an empty last page.
func TestAC72QAAPageEmptiedBetweenTheReadsReadsOnAndEnds(t *testing.T) {
	f := newFixture(t)
	// Ann gives Cat a morning on each of days 1 to 7: seven pending
	// releases of Ward 5A, routed to Pat.
	var listings []string
	for day := 1; day <= 7; day++ {
		listings = append(listings, f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, day), f.cat.ID,
			trade.KindRelease, trade.Pending))
	}
	t.Run("AC-72/a page emptied between the reads reads on to the next, with a cursor that follows it", func(t *testing.T) {
		page, more, vanished := f.qa148VanishingPage(t, nil, 3, 1)
		if vanished != 1 {
			t.Fatalf("shifts vanished %d times; want once", vanished)
		}
		if !slices.Equal(queueIDs(page), listings[3:6]) || !more {
			t.Fatalf("page = %v, more %v; want %v and more", queueIDs(page), more, listings[3:6])
		}
		key := page[len(page)-1].Key()
		rest, more := f.queuePage(t, f.pat, &key, 3)
		if !slices.Equal(queueIDs(rest), listings[6:]) || more {
			t.Errorf("next page = %v, more %v; want %v and no more", queueIDs(rest), more, listings[6:])
		}
	})
	t.Run("AC-72/when every page empties so, the read ends with an empty page and no more", func(t *testing.T) {
		page, more, vanished := f.qa148VanishingPage(t, nil, 3, -1)
		if len(page) != 0 || more {
			t.Errorf("page = %v, more %v; want empty and no more", queueIDs(page), more)
		}
		if vanished != 3 {
			t.Errorf("shifts vanished %d times; want 3, once for each page of 3, 3 and 1", vanished)
		}
	})
	t.Run("AC-72/once the shifts are back the queue pages whole, once each", func(t *testing.T) {
		page, more := f.queuePage(t, f.pat, nil, 2)
		key := page[len(page)-1].Key()
		var got []string
		got = append(got, queueIDs(page)...)
		for more {
			var next []trade.Queued
			next, more = f.queuePage(t, f.pat, &key, 2)
			if len(next) == 0 && more {
				t.Fatal("an empty page says more follow")
			}
			got = append(got, queueIDs(next)...)
			if len(next) > 0 {
				key = next[len(next)-1].Key()
			}
		}
		if !slices.Equal(got, listings) {
			t.Errorf("queue = %v; want %v once each", got, listings)
		}
	})
}
