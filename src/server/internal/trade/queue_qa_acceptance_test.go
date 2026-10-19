package trade_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qa148All reads approver's whole queue limit at a time and returns the
// listing IDs and the page sizes.
func (f fixture) qa148All(t *testing.T, approver people.Person, limit int) ([]string, []int) {
	t.Helper()
	var ids []string
	var sizes []int
	var after *trade.QueueKey
	for range 50 {
		page, more := f.queuePage(t, approver, after, limit)
		sizes = append(sizes, len(page))
		ids = append(ids, queueIDs(page)...)
		if !more {
			return ids, sizes
		}
		if len(page) == 0 {
			t.Fatalf("an empty page says more follow")
		}
		key := page[len(page)-1].Key()
		after = &key
	}
	t.Fatalf("the queue never ended: %v", sizes)
	return nil, nil
}

// AC-72 QA: an approver above pages past every listing routed below them,
// more than a page's worth, to what is theirs; the approver below never
// sees their own release.
func TestAC72QAAnApproverAbovePagesPastListingsNotRoutedToThem(t *testing.T) {
	f := newFixture(t)
	var anns []string
	for day := 1; day <= 10; day++ {
		anns = append(anns, f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, day), f.cat.ID, trade.KindRelease, trade.Pending))
	}
	var pats []string
	for day := 11; day <= 13; day++ {
		pats = append(pats, f.tradeRaw(t, f.shift(t, f.ward, f.pat, f.night, day), f.cat.ID, trade.KindRelease, trade.Pending))
	}
	t.Run("AC-72/Sam's pages of one hold only Pat's releases, soonest first", func(t *testing.T) {
		got, sizes := f.qa148All(t, f.sam, 1)
		if !slices.Equal(got, pats) || !slices.Equal(sizes, []int{1, 1, 1}) {
			t.Errorf("Sam's queue = %v in pages %v, want %v one at a time", got, sizes, pats)
		}
	})
	t.Run("AC-72/Sam's first page of two says more follow", func(t *testing.T) {
		page, more := f.queuePage(t, f.sam, nil, 2)
		if !slices.Equal(queueIDs(page), pats[:2]) || !more {
			t.Errorf("Sam's first page = %v, more %v; want %v and more", queueIDs(page), more, pats[:2])
		}
	})
	t.Run("AC-72/Pat's pages of four hold Ann's ten, never his own", func(t *testing.T) {
		got, sizes := f.qa148All(t, f.pat, 4)
		if !slices.Equal(got, anns) || !slices.Equal(sizes, []int{4, 4, 2}) {
			t.Errorf("Pat's queue = %v in pages %v, want %v", got, sizes, anns)
		}
	})
	t.Run("AC-72/a staff member with no approval has an empty queue", func(t *testing.T) {
		if page, more := f.queuePage(t, f.ann, nil, 50); len(page) != 0 || more {
			t.Errorf("Ann's queue = %v, more %v; want none", queueIDs(page), more)
		}
	})
}

// AC-72 QA: listings at one start sort by listing ID, and one added at
// that start between pages comes later exactly when its ID sorts after the
// cursor's; none repeats.
func TestAC72QATiesAtOneStartAndAListingAddedAtTheCursor(t *testing.T) {
	f := newFixture(t)
	staff := f.staffOf(t, f.ward, "T", 7)
	var ids []string
	for _, p := range staff[:6] {
		ids = append(ids, f.tradeRaw(t, f.shift(t, f.ward, p, f.morning, 5), f.cat.ID, trade.KindRelease, trade.Pending))
	}
	slices.SortFunc(ids, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	first, more := f.queuePage(t, f.pat, nil, 3)
	if !more || !slices.Equal(queueIDs(first), ids[:3]) {
		t.Fatalf("first page = %v, more %v; want %v by listing ID", queueIDs(first), more, ids[:3])
	}
	cursor := first[2].Key()
	added := f.tradeRaw(t, f.shift(t, f.ward, staff[6], f.morning, 5), f.cat.ID, trade.KindRelease, trade.Pending)
	want := slices.Clone(ids[3:])
	if strings.ToLower(added) > strings.ToLower(cursor.ListingID) {
		want = append(want, added)
		slices.SortFunc(want, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	}
	var rest []string
	for after := &cursor; ; {
		page, more := f.queuePage(t, f.pat, after, 2)
		rest = append(rest, queueIDs(page)...)
		if !more {
			break
		}
		key := page[len(page)-1].Key()
		after = &key
	}
	t.Run("AC-72/the pages after the cursor hold the rest of the tie once each", func(t *testing.T) {
		if !slices.Equal(rest, want) {
			t.Errorf("rest = %v, want %v (added %s, cursor %s)", rest, want, added, cursor.ListingID)
		}
	})
	t.Run("AC-72/a fresh first page holds the added listing in its place", func(t *testing.T) {
		all, _ := f.qa148All(t, f.pat, 100)
		w := append(slices.Clone(ids), added)
		slices.SortFunc(w, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
		if !slices.Equal(all, w) {
			t.Errorf("queue = %v, want %v", all, w)
		}
	})
}

// AC-72 QA: a limit below one reads nothing, a cursor naming no listing
// ID is not found, and another organisation reads none of this one's
// queue, with or without its cursor.
func TestAC72QABoundsAndAnotherOrganisation(t *testing.T) {
	f := newFixture(t)
	l := f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 3), f.cat.ID, trade.KindRelease, trade.Pending)
	f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 4), f.cat.ID, trade.KindRelease, trade.Pending)
	first, _ := f.queuePage(t, f.pat, nil, 1)
	if !slices.Equal(queueIDs(first), []string{l}) {
		t.Fatalf("first page = %v, want %s", queueIDs(first), l)
	}
	key := first[0].Key()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, limit := range []int{0, -1} {
			if page, more, err := trade.QueuePage(ctx, tx, f.pat.ID, nil, limit); err != nil || len(page) != 0 || more {
				t.Errorf("AC-72/limit %d = %v, %v, %v; want nothing", limit, queueIDs(page), more, err)
			}
		}
		bad := trade.QueueKey{StartsAt: key.StartsAt, ListingID: "nope"}
		if _, _, err := trade.QueuePage(ctx, tx, f.pat.ID, &bad, 1); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("AC-72/a cursor of no listing ID = %v, want db.ErrNotFound", err)
		}
		return nil
	})
	other, err := org.CreateOrg(context.Background(), f.pool, "Other Hospital")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		for _, after := range []*trade.QueueKey{nil, &key} {
			page, more, err := trade.QueuePage(ctx, tx, f.pat.ID, after, 100)
			if err != nil || len(page) != 0 || more {
				t.Errorf("AC-58/another org's queue for Pat = %v, %v, %v; want none", queueIDs(page), more, err)
			}
		}
		return nil
	})
}
