package trade

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// ActiveForShifts returns the active listing of each of shiftIDs that has
// one, by lower-cased shift ID: the status and on-top amount the listing
// views show (AC-20, AC-21), in one read. An ID that is not a UUID
// returns an error wrapping db.ErrNotFound.
func ActiveForShifts(ctx context.Context, tx pgx.Tx, shiftIDs []string) (map[string]Listing, error) {
	for _, id := range shiftIDs {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("active listings: %w", err)
		}
	}
	out := map[string]Listing{}
	if len(shiftIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT `+listingColumns+` FROM listings
		WHERE state IN ('open', 'pending') AND shift_id = ANY ($1::uuid[])`, shiftIDs)
	if err != nil {
		return nil, fmt.Errorf("active listings: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return nil, fmt.Errorf("active listings: %w", err)
	}
	for _, l := range list {
		out[strings.ToLower(l.ShiftID)] = l
	}
	return out, nil
}

// MyListing is one of a person's active listings, with its shift and how
// many live requests it has: one open with requests waits for their pick
// (AC-18, AC-29).
type MyListing struct {
	Listing  Listing
	Shift    roster.Listed
	Requests int
}

// MyRequest is one of a person's live requests, with its listing and its
// shift.
type MyRequest struct {
	Request Request
	Listing Listing
	Shift   roster.Listed
}

// Mine is a person's trades in progress (AC-18): the active listings of the
// shifts they hold and their live requests, each of a published roster,
// soonest shift first.
type Mine struct {
	Listings []MyListing
	Requests []MyRequest
}

// MineOf returns person personID's trades in progress (AC-18). A person ID
// that is not a UUID returns an error wrapping db.ErrNotFound. It reads
// without locking.
func MineOf(ctx context.Context, tx pgx.Tx, personID string) (Mine, error) {
	if err := db.CheckID(personID); err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT `+listingColumns+` FROM listings
		WHERE state IN ('open', 'pending') AND shift_id IN (SELECT id FROM shifts WHERE holder_id = $1)`, personID)
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	listings, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	rows, err = tx.Query(ctx, `
		SELECT `+requestColumns+` FROM trade_requests
		WHERE state IN ('active', 'picked') AND requester_id = $1`, personID)
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	requests, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Request, error) { return scanRequest(row) })
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	if len(listings)+len(requests) == 0 {
		return Mine{}, nil
	}
	// The listings of the requests, with the person's own.
	listingIDs := make([]string, 0, len(listings)+len(requests))
	for _, l := range listings {
		listingIDs = append(listingIDs, l.ID)
	}
	for _, r := range requests {
		listingIDs = append(listingIDs, r.ListingID)
	}
	rows, err = tx.Query(ctx, `SELECT `+listingColumns+` FROM listings WHERE id = ANY ($1::uuid[])`, listingIDs)
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	byID := make(map[string]Listing, len(all))
	shiftIDs := make([]string, 0, len(all))
	for _, l := range all {
		byID[strings.ToLower(l.ID)] = l
		shiftIDs = append(shiftIDs, l.ShiftID)
	}
	live, err := liveCounts(ctx, tx, listingIDs[:len(listings)])
	if err != nil {
		return Mine{}, err
	}
	shifts, err := roster.ListedIn(ctx, tx, shiftIDs)
	if err != nil {
		return Mine{}, err
	}
	ownBy := map[string][]Listing{}
	for _, l := range listings {
		k := strings.ToLower(l.ShiftID)
		ownBy[k] = append(ownBy[k], l)
	}
	askedBy := map[string][]MyRequest{}
	for _, r := range requests {
		l := byID[strings.ToLower(r.ListingID)]
		k := strings.ToLower(l.ShiftID)
		askedBy[k] = append(askedBy[k], MyRequest{Request: r, Listing: l})
	}
	// shifts is by start: walk it, so that both lists are too. A shift of
	// a roster not published is not listed, nor is its trade.
	var out Mine
	for _, s := range shifts {
		k := strings.ToLower(s.ID)
		for _, l := range ownBy[k] {
			out.Listings = append(out.Listings, MyListing{Listing: l, Shift: s, Requests: live[strings.ToLower(l.ID)]})
		}
		for _, r := range askedBy[k] {
			r.Shift = s
			out.Requests = append(out.Requests, r)
		}
	}
	return out, nil
}

// liveCounts returns how many live requests each of listingIDs has, by
// lower-cased listing ID; one with none is not in it.
func liveCounts(ctx context.Context, tx pgx.Tx, listingIDs []string) (map[string]int, error) {
	out := map[string]int{}
	if len(listingIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT listing_id::text, count(*) FROM trade_requests
		WHERE listing_id = ANY ($1::uuid[]) AND state IN ('active', 'picked')
		GROUP BY listing_id`, listingIDs)
	if err != nil {
		return nil, fmt.Errorf("live requests: %w", err)
	}
	var id string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&id, &n}, func() error {
		out[strings.ToLower(id)] = n
		return nil
	}); err != nil {
		return nil, fmt.Errorf("live requests: %w", err)
	}
	return out, nil
}
