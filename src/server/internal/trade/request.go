package trade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Errors of requests and picks.
var (
	// ErrOwnShift reports a holder requesting their own shift.
	ErrOwnShift = errors.New("the person holds the shift")
	// ErrAlreadyRequested reports a person with a live request for the
	// listing already (AC-28).
	ErrAlreadyRequested = errors.New("the person already has a request for this listing")
	// ErrRejectedBefore reports a person whose request for the listing an
	// approver rejected: they cannot request it again (AC-39).
	ErrRejectedBefore = errors.New("the person's request for this listing was rejected")
	// ErrNotRequester reports someone withdrawing a request that is not
	// theirs.
	ErrNotRequester = errors.New("only the requester may withdraw a request")
	// ErrBlocked reports a trade a check fails at Block: it cannot be
	// requested, picked or approved (AC-38, AC-41).
	ErrBlocked = errors.New("a rule blocks the trade")
	// ErrNotEligible reports a request declined because its requester is
	// no longer eligible for the shift (AC-53).
	ErrNotEligible = errors.New("the requester is no longer eligible")
	// ErrNoApprover reports a pick, or a vacancy request, no one could
	// decide: no approver is left at the shift's unit or above it once the
	// holder and the requester are left out, and no Org Admin covering it
	// is left either (AC-33, AC-34).
	ErrNoApprover = errors.New("no one can approve this trade")
)

// errNotClosed reports closing a request into a state that is not a
// closed one.
var errNotClosed = errors.New("not a closed request state")

// The reasons Vein declines a request with (RequestDeclined), which the app
// translates.
const (
	DeclinedCancelled      = "listing_cancelled"  // the holder cancelled the listing (AC-30)
	DeclinedExpired        = "listing_expired"    // the cutoff came first (AC-31)
	DeclinedTaken          = "listing_taken"      // another request was approved (AC-36)
	DeclinedNotEligible    = "not_eligible"       // the requester no longer passes AC-22 (AC-53)
	DeclinedInactive       = "requester_inactive" // the requester was deactivated (AC-54)
	DeclinedShiftChanged   = "shift_changed"      // a Roster Manager changed or removed the shift, or unpublished its roster (AC-17)
	DeclinedHolderInactive = "holder_inactive"    // the shift's holder was deactivated (AC-54)
)

// Reviewed is a live request with the rules' results for it now (AC-29),
// and its requester, read with the others at once (AC-74).
type Reviewed struct {
	Request   Request
	Requester people.Person
	Report    rules.Report
}

// MakeRequest asks for listing listingID for requesterID at now (AC-28),
// after checking the trade: the rules run on the requester's whole
// schedule after it (AC-42), and a Block failure refuses the request with
// ErrBlocked and the report (AC-41). It returns the request and the
// report. It refuses a listing no longer open (ErrAlreadyDecided), the
// holder (ErrOwnShift), a person who is not active (ErrInactive), a shift
// whose cutoff has passed (ErrCutoffPassed), a person an approver rejected
// for it (ErrRejectedBefore, AC-39) and a second live request
// (ErrAlreadyRequested), and a vacancy request no one could decide
// (ErrNoApprover), before it writes anything. It holds the listing's lock
// (AC-52). The holder, or a vacancy's approvers, are told; it records
// request.created.
func MakeRequest(ctx context.Context, tx pgx.Tx, requesterID, listingID string, now time.Time) (Request, rules.Report, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return Request{}, rules.Report{}, err
	}
	s, err := requestable(ctx, tx, requesterID, l, now)
	if err != nil {
		return Request{}, rules.Report{}, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return Request{}, rules.Report{}, err
	}
	tell := []string{s.HolderID}
	if l.Kind == KindVacancy {
		if tell, err = Approvers(ctx, tx, c.rules.Tree(), s.UnitID, requesterID); err != nil {
			return Request{}, rules.Report{}, err
		}
		if len(tell) == 0 {
			return Request{}, rules.Report{}, ErrNoApprover
		}
	}
	report, err := c.check(ctx, s, requesterID, l.ID)
	if err != nil {
		return Request{}, rules.Report{}, err
	}
	if !report.CanRequest() {
		return Request{}, report, ErrBlocked
	}
	r, err := scanRequest(tx.QueryRow(ctx, `
		INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2) RETURNING `+requestColumns,
		l.ID, requesterID))
	if err != nil {
		return Request{}, rules.Report{}, fmt.Errorf("make request: %w", err)
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeRequested, s.ID, nonEmpty(tell)); err != nil {
		return Request{}, rules.Report{}, err
	}
	if err := record(ctx, tx, audit.Person(requesterID), "request.created", s, nil,
		map[string]string{"listingId": l.ID, "requestId": r.ID, "requesterId": requesterID}); err != nil {
		return Request{}, rules.Report{}, err
	}
	return r, report, nil
}

// requestRefusals are the refusals requestable gives.
var requestRefusals = []error{ErrAlreadyDecided, ErrOwnShift, ErrInactive, ErrCutoffPassed, ErrRejectedBefore,
	ErrAlreadyRequested}

// requestable returns listing l's shift when person personID may ask for l
// at now as far as the checks before the rules go, and otherwise the
// refusal, in this order: a listing no longer open (ErrAlreadyDecided), the
// holder (ErrOwnShift), a person who is not active (ErrInactive), a shift
// whose cutoff has passed (ErrCutoffPassed), a person an approver rejected
// for l (ErrRejectedBefore, AC-39) and a second live request
// (ErrAlreadyRequested). It is the one place MakeRequest and Preview take
// these checks from, so the trade panel offers a request only when
// MakeRequest would let the rules decide it (AC-28). A shift whose roster
// is not published reads as missing (db.ErrNotFound).
func requestable(ctx context.Context, tx pgx.Tx, personID string, l Listing, now time.Time) (roster.Shift, error) {
	if l.State != Open {
		return roster.Shift{}, ErrAlreadyDecided
	}
	s, err := publishedShift(ctx, tx, l.ShiftID)
	if err != nil {
		return roster.Shift{}, err
	}
	if isHolder(s, personID) {
		return roster.Shift{}, ErrOwnShift
	}
	p, err := people.Get(ctx, tx, personID)
	if err != nil {
		return roster.Shift{}, err
	}
	settings, err := org.GetSettings(ctx, tx)
	if err != nil {
		return roster.Shift{}, err
	}
	var seen asked
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(bool_or(state = 'rejected'), false), coalesce(bool_or(state IN ('active', 'picked')), false)
		FROM trade_requests WHERE listing_id = $1 AND requester_id = $2`, l.ID, personID).Scan(&seen.rejected, &seen.live); err != nil {
		return roster.Shift{}, fmt.Errorf("requestable: %w", err)
	}
	if err := refusal(l, s, p, settings.TradeCutoffHours, now, seen); err != nil {
		return roster.Shift{}, err
	}
	return s, nil
}

// asked is whether a person has asked for a listing: whether an approver
// rejected a request of theirs for it, and whether they have a live one.
type asked struct{ rejected, live bool }

// refusal returns why person p may not ask for listing l, of published
// shift s, at now, with the organisation's trade cutoff of cutoffHours and
// what p has asked for l before, as far as the checks before the rules go;
// nil if they may. It is requestable's order, read from what its callers
// have read: requestable for one listing, OpenFor for many (AC-20, AC-28).
func refusal(l Listing, s roster.Shift, p people.Person, cutoffHours int, now time.Time, a asked) error {
	switch {
	case l.State != Open:
		return ErrAlreadyDecided
	case isHolder(s, p.ID):
		return ErrOwnShift
	case !p.Active:
		return ErrInactive
	case cutoffPassed(s, cutoffHours, now):
		return ErrCutoffPassed
	case a.rejected:
		return ErrRejectedBefore
	case a.live:
		return ErrAlreadyRequested
	}
	return nil
}

// RequestRefused reports whether err is one of the refusals MakeRequest and
// Preview give before the rules run: the person may not ask for the
// listing now, whatever the rules say (AC-28).
func RequestRefused(err error) bool {
	for _, r := range requestRefusals {
		if errors.Is(err, r) {
			return true
		}
	}
	return false
}

// nonEmpty returns ids without the empty ones, in a new slice.
func nonEmpty(ids []string) []string { return without(ids, "") }

// Withdraw withdraws request requestID for its requester, requesterID, at
// now, before an approver decides it (AC-28): a picked request's listing
// returns to OPEN (reopen). The holder, or a vacancy's approvers, are
// told, in the app only (AC-48). It refuses
// someone else's request (ErrNotRequester) and one no longer live
// (ErrAlreadyDecided, AC-52). It reads the request again under the
// listing's lock, so a pick it races either waits for it or is seen by it:
// no listing is left pending with a withdrawn pick. It records
// request.withdrawn.
func Withdraw(ctx context.Context, tx pgx.Tx, requesterID, requestID string, now time.Time) (Request, error) {
	r, err := GetRequest(ctx, tx, requestID)
	if err != nil {
		return Request{}, err
	}
	l, err := lock(ctx, tx, r.ListingID)
	if err != nil {
		return Request{}, err
	}
	// Every change to a listing's requests holds the listing's lock, so
	// this read sees the last one.
	if r, err = GetRequest(ctx, tx, requestID); err != nil {
		return Request{}, err
	}
	if requesterID == "" || !strings.EqualFold(r.RequesterID, requesterID) {
		return Request{}, ErrNotRequester
	}
	if !r.State.Live() {
		return Request{}, ErrAlreadyDecided
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return Request{}, err
	}
	return withdrawRequest(ctx, tx, audit.Person(requesterID), l, s, r, "", now)
}

// withdrawRequest withdraws live request r of listing l, locked, of shift
// s, for actor at now, with reason, empty for none: the holder, or a
// vacancy's approvers, are told; request.withdrawn is recorded, with the
// reason if any; and a picked request's listing returns to OPEN (reopen).
// It is Withdraw's, and Deactivated's for a deactivated requester (AC-54).
func withdrawRequest(ctx context.Context, tx pgx.Tx, actor audit.Actor, l Listing, s roster.Shift, r Request, reason string,
	now time.Time) (Request, error) {
	before := r.State
	r, err := closeRequest(ctx, tx, r.ID, RequestWithdrawn, reason, now)
	if err != nil {
		return Request{}, err
	}
	var tree *org.Tree
	if l.Kind == KindVacancy || before == RequestPicked {
		if tree, err = org.LoadTree(ctx, tx); err != nil {
			return Request{}, err
		}
	}
	tell := []string{s.HolderID}
	if l.Kind == KindVacancy {
		if tell, err = Approvers(ctx, tx, tree, s.UnitID, r.RequesterID); err != nil {
			return Request{}, err
		}
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeWithdrawn, s.ID, nonEmpty(tell)); err != nil {
		return Request{}, err
	}
	after := map[string]string{"requestId": r.ID, "state": string(r.State)}
	if r.Reason != "" {
		after["reason"] = r.Reason
	}
	if err := record(ctx, tx, actor, "request.withdrawn", s,
		map[string]string{"requestId": r.ID, "state": string(before)}, after); err != nil {
		return Request{}, err
	}
	if before == RequestPicked {
		if _, err := reopen(ctx, tx, actor, tree, l, s, r, notice.KindTradeWithdrawn); err != nil {
			return Request{}, err
		}
	}
	return r, nil
}

// reopen returns pending listing l, locked, of shift s, whose picked
// request r was just withdrawn or declined, to OPEN, its pick dropped
// (AC-28, AC-53), and returns it. The approvers the pick was routed to,
// the holder and r's requester left out as Pick leaves them, are told
// with a notice of kind, and listing.reopened is recorded for actor. Every
// path that drops a pick its requester withdrew or Vein declined goes
// through it; an approver's rejection (Reject) unpicks itself and records
// listing.rejected instead. A listing no longer pending with r picked
// returns ErrAlreadyDecided.
func reopen(ctx context.Context, tx pgx.Tx, actor audit.Actor, tree *org.Tree, l Listing, s roster.Shift, r Request,
	kind notice.Kind) (Listing, error) {
	to, err := unpick(ctx, tx, l, r.ID)
	if err != nil {
		return Listing{}, err
	}
	approvers, err := Approvers(ctx, tx, tree, s.UnitID, s.HolderID, r.RequesterID)
	if err != nil {
		return Listing{}, err
	}
	if _, err := notice.About(ctx, tx, kind, s.ID, approvers); err != nil {
		return Listing{}, err
	}
	if err := record(ctx, tx, actor, "listing.reopened", s,
		map[string]string{"listingId": l.ID, "state": string(l.State), "requestId": r.ID},
		map[string]string{"listingId": l.ID, "state": string(to)}); err != nil {
		return Listing{}, err
	}
	l.State, l.PickedRequestID = to, ""
	return l, nil
}

// unpick returns pending listing l, locked, whose picked request is
// requestID, to OPEN, its pick dropped, and returns the state it moved
// to. A listing no longer in that state returns ErrAlreadyDecided and
// changes nothing.
func unpick(ctx context.Context, tx pgx.Tx, l Listing, requestID string) (State, error) {
	to, err := Next(l.Kind, l.State, EventDrop)
	if err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE listings SET state = $2, picked_request_id = NULL
		WHERE id = $1 AND state = $3 AND picked_request_id = $4`, l.ID, to, l.State, requestID)
	if err != nil {
		return "", fmt.Errorf("unpick: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return "", ErrAlreadyDecided
	}
	return to, nil
}

// closeRequest moves live request id to state, a closed one, with reason,
// at now, and returns it. A state that is not closed returns errNotClosed,
// and a request no longer live ErrAlreadyDecided (AC-52). A decline needs
// a reason (AC-53): one with none returns ErrReasonRequired, and one that
// is not a valid reason ErrInvalidReason. Each refusal changes nothing.
func closeRequest(ctx context.Context, tx pgx.Tx, id string, state RequestState, reason string, now time.Time) (Request, error) {
	if !state.Closed() {
		return Request{}, fmt.Errorf("close request %q into %q: %w", id, state, errNotClosed)
	}
	reason, err := cleanReason(reason)
	if err != nil {
		return Request{}, err
	}
	if state == RequestDeclined && reason == "" {
		return Request{}, ErrReasonRequired
	}
	r, err := scanRequest(tx.QueryRow(ctx, `
		UPDATE trade_requests SET state = $2, reason = NULLIF($3, ''), closed_at = $4
		WHERE id = $1 AND state IN ('active', 'picked')
		RETURNING `+requestColumns, id, state, reason, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, ErrAlreadyDecided
	}
	if err != nil {
		return Request{}, fmt.Errorf("close request: %w", err)
	}
	return r, nil
}

// Review returns listing listingID's live requests, oldest first, each
// with the rules' results for it at now (AC-29), for its holder or an
// approver to choose from. It first declines, with the reason, every
// request whose requester is no longer active or eligible (AC-53, AC-54),
// so it writes, and takes the listing's lock. A listing no longer active
// has no live requests.
func Review(ctx context.Context, tx pgx.Tx, listingID string, now time.Time) ([]Reviewed, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return nil, err
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return nil, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	_, reviewed, err := recheck(ctx, tx, c, l, s)
	return reviewed, err
}

// recheck runs the rules for every live request of listing l, locked, of
// shift s, at c's time (AC-53): a request whose requester is no longer
// active, or no longer passes AC-22's checks, is declined with the reason,
// and its requester told; a picked one so declined returns the listing to
// OPEN (reopen). It returns the listing as it now is and the requests
// still live, with their requesters and reports. Rule failures other than
// eligibility leave a request live: the holder or approver sees them
// (AC-29, AC-38). It reads what every check needs at once
// (checker.prepare, AC-74); after each decline it resets c, since it
// wrote, and reads it again for the requests left.
func recheck(ctx context.Context, tx pgx.Tx, c *checker, l Listing, s roster.Shift) (Listing, []Reviewed, error) {
	requests, err := Requests(ctx, tx, l.ID)
	if err != nil {
		return Listing{}, nil, err
	}
	var live []Request
	for _, r := range requests {
		if r.State.Live() {
			live = append(live, r)
		}
	}
	var out []Reviewed
	for i, r := range live {
		if err := c.prepare(ctx, s, requesterIDs(live[i:]), l.ID); err != nil {
			return Listing{}, nil, err
		}
		requester, err := c.rules.Person(ctx, r.RequesterID)
		if err != nil {
			return Listing{}, nil, err
		}
		reason := ""
		var report rules.Report
		if !requester.Active {
			reason = DeclinedInactive
		} else if report, err = c.check(ctx, s, r.RequesterID, l.ID); err != nil {
			return Listing{}, nil, err
		} else if !eligible(report) {
			reason = DeclinedNotEligible
		}
		if reason == "" {
			out = append(out, Reviewed{Request: r, Requester: requester, Report: report})
			continue
		}
		declined, err := closeRequest(ctx, tx, r.ID, RequestDeclined, reason, c.now)
		if err != nil {
			return Listing{}, nil, err
		}
		if _, err := notice.About(ctx, tx, notice.KindTradeDeclined, s.ID, []string{r.RequesterID}); err != nil {
			return Listing{}, nil, err
		}
		if err := record(ctx, tx, vein, "request.declined", s,
			map[string]string{"requestId": r.ID, "state": string(r.State)},
			map[string]string{"requestId": r.ID, "state": string(RequestDeclined), "reason": reason}); err != nil {
			return Listing{}, nil, err
		}
		if r.State == RequestPicked {
			if l, err = reopen(ctx, tx, vein, c.rules.Tree(), l, s, declined, notice.KindTradeDeclined); err != nil {
				return Listing{}, nil, err
			}
		}
		c.reset()
	}
	return l, out, nil
}

// requesterIDs returns the requester of each of requests, in their order.
func requesterIDs(requests []Request) []string {
	ids := make([]string, 0, len(requests))
	for _, r := range requests {
		ids = append(ids, r.RequesterID)
	}
	return ids
}

// eligible reports whether report has no failing eligibility result: the
// taker passes AC-22's checks 1 to 3.
func eligible(report rules.Report) bool {
	for _, r := range report.Results {
		if r.Rule == rules.Eligibility && !r.Passed {
			return false
		}
	}
	return true
}

// Pick picks request requestID of listing listingID for the shift's
// holder, holderID, at now (AC-29): the listing moves to PENDING, and the
// picked requester and the approvers it is routed to are told (AC-33,
// AC-34). It refuses a vacancy (ErrWrongKind), a listing no longer open
// (ErrAlreadyDecided, AC-52), which it checks before the holder, someone
// who is not the holder (ErrNotHolder), a request of another listing
// (db.ErrNotFound) or no longer active (ErrAlreadyDecided), a shift whose
// cutoff has passed (ErrCutoffPassed), and a pick no one could approve
// (ErrNoApprover), before it writes anything. Requests are then rechecked
// (Review, AC-53): the request then declined returns ErrNotEligible, and
// one a rule blocks ErrBlocked with the report (AC-41); the declines stay,
// and the caller commits tx (KeepsWrites). It records listing.picked.
func Pick(ctx context.Context, tx pgx.Tx, holderID, listingID, requestID string, now time.Time) (Listing, rules.Report, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	// The kind and the state first: when an approval has moved the shift
	// on, the old holder's pick is the second action (AC-52).
	to, err := Next(l.Kind, l.State, EventPick)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	s, err := publishedShift(ctx, tx, l.ShiftID)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	if !isHolder(s, holderID) {
		return Listing{}, rules.Report{}, ErrNotHolder
	}
	r, err := GetRequest(ctx, tx, requestID)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	if r.ListingID != l.ID {
		return Listing{}, rules.Report{}, fmt.Errorf("request %q of listing %q: %w", requestID, listingID, db.ErrNotFound)
	}
	if r.State != RequestActive {
		return Listing{}, rules.Report{}, ErrAlreadyDecided
	}
	if err := beforeCutoff(ctx, tx, s, now); err != nil {
		return Listing{}, rules.Report{}, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	approvers, err := Approvers(ctx, tx, c.rules.Tree(), s.UnitID, s.HolderID, r.RequesterID)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	if len(approvers) == 0 {
		return Listing{}, rules.Report{}, ErrNoApprover
	}
	_, live, err := recheck(ctx, tx, c, l, s)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	var report *rules.Report
	for i := range live {
		if live[i].Request.ID == r.ID {
			report = &live[i].Report
		}
	}
	if report == nil {
		return Listing{}, rules.Report{}, ErrNotEligible
	}
	if !report.CanRequest() {
		return Listing{}, *report, ErrBlocked
	}
	if err := pickRequest(ctx, tx, r.ID); err != nil {
		return Listing{}, rules.Report{}, err
	}
	if l, err = scanListing(tx.QueryRow(ctx, `
		UPDATE listings SET state = $2, picked_request_id = $3 WHERE id = $1 RETURNING `+listingColumns,
		l.ID, to, r.ID)); err != nil {
		return Listing{}, rules.Report{}, fmt.Errorf("pick: %w", err)
	}
	if _, err := notice.About(ctx, tx, notice.KindTradePicked, s.ID, append(approvers, r.RequesterID)); err != nil {
		return Listing{}, rules.Report{}, err
	}
	if err := record(ctx, tx, audit.Person(holderID), "listing.picked", s,
		map[string]string{"listingId": l.ID, "state": string(Open)},
		map[string]string{"listingId": l.ID, "state": string(to), "requestId": r.ID, "takerId": r.RequesterID}); err != nil {
		return Listing{}, rules.Report{}, err
	}
	return l, *report, nil
}

// pickRequest moves active request id to picked. A request no longer
// active returns ErrAlreadyDecided and changes nothing (AC-52).
func pickRequest(ctx context.Context, tx pgx.Tx, id string) error {
	tag, err := tx.Exec(ctx, "UPDATE trade_requests SET state = 'picked' WHERE id = $1 AND state = 'active'", id)
	if err != nil {
		return fmt.Errorf("pick: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAlreadyDecided
	}
	return nil
}

// vein is the actor of what Vein does by itself: declining a request no
// longer eligible (AC-53) and expiring a listing (AC-31).
var vein = audit.Actor{Kind: audit.ActorSystem, Name: "Vein"}
