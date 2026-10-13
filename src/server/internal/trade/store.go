package trade

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Listing is one shift offered (AC-26, AC-32).
type Listing struct {
	ID      string
	ShiftID string
	Kind    Kind
	// ListedBy is the holder who released it, or the approver who posted
	// the vacancy.
	ListedBy string
	// OnTop is the whole baht offered on top of the shift's pay; 0 for
	// none.
	OnTop int
	// Reason is why the holder released it; empty for none.
	Reason string
	State  State
	// PickedRequestID is the picked request while the listing is pending,
	// and the approved one once it is approved; empty otherwise.
	PickedRequestID string
	CreatedAt       time.Time
	// ClosedAt is when the listing left open and pending; zero while it is
	// active.
	ClosedAt time.Time
}

// Request is one person asking for one listing (AC-28).
type Request struct {
	ID          string
	ListingID   string
	RequesterID string
	State       RequestState
	// Reason is why the request was rejected or declined; empty otherwise.
	Reason    string
	CreatedAt time.Time
	ClosedAt  time.Time
}

const listingColumns = `id::text, shift_id::text, kind, listed_by::text, coalesce(on_top, 0), coalesce(reason, ''), state,
	coalesce(picked_request_id::text, ''), created_at, closed_at`

func scanListing(row pgx.Row) (Listing, error) {
	var l Listing
	var closed *time.Time
	err := row.Scan(&l.ID, &l.ShiftID, &l.Kind, &l.ListedBy, &l.OnTop, &l.Reason, &l.State, &l.PickedRequestID,
		&l.CreatedAt, &closed)
	if closed != nil {
		l.ClosedAt = *closed
	}
	return l, err
}

const requestColumns = `id::text, listing_id::text, requester_id::text, state, coalesce(reason, ''), created_at, closed_at`

func scanRequest(row pgx.Row) (Request, error) {
	var r Request
	var closed *time.Time
	err := row.Scan(&r.ID, &r.ListingID, &r.RequesterID, &r.State, &r.Reason, &r.CreatedAt, &closed)
	if closed != nil {
		r.ClosedAt = *closed
	}
	return r, err
}

// Get returns listing id. A listing of another organisation, an unknown
// ID and one that is not a UUID return an error wrapping db.ErrNotFound.
func Get(ctx context.Context, tx pgx.Tx, id string) (Listing, error) {
	return getListing(ctx, tx, id, noLock)
}

// lockMode says whether getListing locks the row it reads.
type lockMode bool

// The ways getListing reads a listing.
const (
	noLock    lockMode = false // a plain read
	forUpdate lockMode = true  // locked until the transaction ends
)

// getListing returns listing id, read as mode says.
func getListing(ctx context.Context, tx pgx.Tx, id string, mode lockMode) (Listing, error) {
	if err := db.CheckID(id); err != nil {
		return Listing{}, fmt.Errorf("listing: %w", err)
	}
	q := "SELECT " + listingColumns + " FROM listings WHERE id = $1"
	if mode == forUpdate {
		q += " FOR UPDATE"
	}
	l, err := scanListing(tx.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, fmt.Errorf("listing %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Listing{}, fmt.Errorf("get listing: %w", err)
	}
	return l, nil
}

// ActiveFor returns shift shiftID's open or pending listing, and whether it
// has one (AC-27). A shift ID that is not a UUID returns an error wrapping
// db.ErrNotFound. false does not prove the shift exists in this
// organisation: a caller that needs the shift must load it first.
func ActiveFor(ctx context.Context, tx pgx.Tx, shiftID string) (Listing, bool, error) {
	if err := db.CheckID(shiftID); err != nil {
		return Listing{}, false, fmt.Errorf("active listing: shift: %w", err)
	}
	l, err := scanListing(tx.QueryRow(ctx, "SELECT "+listingColumns+
		" FROM listings WHERE shift_id = $1 AND state IN ('open', 'pending')", shiftID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, false, nil
	}
	if err != nil {
		return Listing{}, false, fmt.Errorf("active listing: %w", err)
	}
	return l, true, nil
}

// Requests returns listing listingID's requests, oldest first. A missing
// or foreign listing yields none, not db.ErrNotFound: call Get first.
func Requests(ctx context.Context, tx pgx.Tx, listingID string) ([]Request, error) {
	if err := db.CheckID(listingID); err != nil {
		return nil, fmt.Errorf("requests: listing: %w", err)
	}
	rows, err := tx.Query(ctx, "SELECT "+requestColumns+
		" FROM trade_requests WHERE listing_id = $1 ORDER BY created_at, id", listingID)
	if err != nil {
		return nil, fmt.Errorf("requests: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Request, error) { return scanRequest(row) })
	if err != nil {
		return nil, fmt.Errorf("requests: %w", err)
	}
	return out, nil
}

// GetRequest returns request id, or an error wrapping db.ErrNotFound.
func GetRequest(ctx context.Context, tx pgx.Tx, id string) (Request, error) {
	if err := db.CheckID(id); err != nil {
		return Request{}, fmt.Errorf("request: %w", err)
	}
	r, err := scanRequest(tx.QueryRow(ctx, "SELECT "+requestColumns+" FROM trade_requests WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, fmt.Errorf("request %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Request{}, fmt.Errorf("get request: %w", err)
	}
	return r, nil
}
