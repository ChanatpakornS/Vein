package trade

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// CheckFor runs the rules for takerID taking shift s of listing listingID
// as every action does, for the tests.
func CheckFor(ctx context.Context, tx pgx.Tx, s roster.Shift, takerID, listingID string, now time.Time) (rules.Report, error) {
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return rules.Report{}, err
	}
	return c.check(ctx, s, takerID, listingID)
}

// Checker is the actions' checker, for the tests.
type Checker struct{ c *checker }

// NewCheckerFor returns the checker an action makes, for the tests.
func NewCheckerFor(ctx context.Context, tx pgx.Tx, now time.Time) (*Checker, error) {
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	return &Checker{c: c}, nil
}

// Check runs the checker's check of takerID taking shift s of listing
// listingID.
func (c *Checker) Check(ctx context.Context, s roster.Shift, takerID, listingID string) (rules.Report, error) {
	return c.c.check(ctx, s, takerID, listingID)
}

// Reset forgets what the checker has read.
func (c *Checker) Reset() { c.c.reset() }

// CloseListing runs closeListing, for the tests: l is taken as read, so a
// test can pass a listing whose state has since moved.
func CloseListing(ctx context.Context, tx pgx.Tx, actor audit.Actor, l Listing, s roster.Shift, e Event, declineReason string,
	now time.Time) (Listing, error) {
	return closeListing(ctx, tx, actor, l, s, e, declineReason, now)
}

// CloseRequest runs closeRequest, for the tests.
func CloseRequest(ctx context.Context, tx pgx.Tx, id string, state RequestState, reason string, now time.Time) (Request, error) {
	return closeRequest(ctx, tx, id, state, reason, now)
}

// ErrNotClosed is errNotClosed, for the tests.
var ErrNotClosed = errNotClosed

// PickRequest runs pickRequest, for the tests.
func PickRequest(ctx context.Context, tx pgx.Tx, id string) error { return pickRequest(ctx, tx, id) }

// ErrMismatch is errMismatch, for the tests.
var ErrMismatch = errMismatch

// WriteDecision writes a rejection by approverID of request r of listing
// l, of shift s, at at, for the tests.
func WriteDecision(ctx context.Context, tx pgx.Tx, l Listing, s roster.Shift, r Request, approverID string, at time.Time) error {
	return writeDecision(ctx, tx, decided{listing: l, shift: s, request: r, outcome: outcomeRejected, by: approverID, at: at})
}

// Hand runs hand, for the tests: s is taken as read, so a test can pass a
// shift whose holder has since changed.
func Hand(ctx context.Context, tx pgx.Tx, s roster.Shift, takerID string, now time.Time) (roster.Shift, error) {
	return hand(ctx, tx, s, takerID, now)
}

// WriteReassignment writes a reassignment by approverID of shift s, with
// listing l (zero for none), to takerID, at at, for the tests.
func WriteReassignment(ctx context.Context, tx pgx.Tx, s roster.Shift, l Listing, takerID, approverID, reason string,
	at time.Time) error {
	return writeDecision(ctx, tx, decided{listing: l, shift: s, outcome: outcomeReassigned, by: approverID, taker: takerID,
		reason: reason, at: at})
}

// RollbackOnly is rollbackOnly, for the tests.
func RollbackOnly(op string, err error) error { return rollbackOnly(op, err) }
