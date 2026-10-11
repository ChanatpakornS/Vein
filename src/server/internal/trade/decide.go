package trade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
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

// Errors of decisions.
var (
	// ErrConflict reports an approver who holds the shift or made the
	// request: they cannot decide it (AC-34).
	ErrConflict = errors.New("the approver is a party to the trade")
	// ErrExpired reports a decision at or after the cutoff: the listing
	// expired instead (AC-55).
	ErrExpired = errors.New("the listing has expired")
	// ErrOverrideRequired reports an approval a check fails at Override
	// without an override: only "Approve with override" is open (AC-37).
	ErrOverrideRequired = errors.New("the trade needs an override")
	// ErrOverrideNotAllowed reports an override by someone without the
	// Rule Override permission at the shift's unit (AC-37, AC-40).
	ErrOverrideNotAllowed = errors.New("an override needs the Rule Override permission")
)

// KeepsWrites reports whether err is a refusal after which the caller
// commits tx, because the action wrote what it found on the way, and a
// rollback would undo it. It is the one place that says which refusals
// carry writes:
//
//   - ErrExpired: Approve and Reject expired the listing at its cutoff,
//     declined its requests and told everyone involved (AC-55).
//   - ErrNotEligible: Approve and Pick rechecked the live requests and
//     declined those no longer eligible, which may reopen the listing
//     (AC-53).
//   - ErrBlocked, ErrOverrideRequired, ErrOverrideNotAllowed and
//     ErrReasonRequired: Approve and Pick refused after that recheck, whose
//     declines stand (AC-37, AC-38, AC-53).
//
// After every other error the caller rolls tx back: the other refusals
// come before any write, or, as ErrAlreadyDecided when another change came
// first, must not keep what was written, and an error from the database
// leaves tx unusable. ShiftsChanged, BackToDraft and Deactivated have no
// refusals: their every error is one to roll back. A refusal that comes before any write, such as MakeRequest's ErrBlocked or
// Release's ErrReasonRequired, also reports true: committing then keeps
// nothing, as there is nothing to keep.
func KeepsWrites(err error) bool {
	for _, kept := range []error{ErrExpired, ErrNotEligible, ErrBlocked, ErrOverrideRequired, ErrOverrideNotAllowed,
		ErrReasonRequired} {
		if errors.Is(err, kept) {
			return true
		}
	}
	return false
}

// errMismatch reports a decision whose shift, listing and request do not
// belong together: a programming error, which the database does not catch.
var errMismatch = errors.New("trade: the decision's shift, listing and request do not match")

// Decision is what an approver adds to an approval (AC-37) or a
// reassignment (AC-40).
type Decision struct {
	// Override approves despite failing checks; it needs the Rule
	// Override permission and a reason.
	Override bool
	// MayOverride says the approver holds the Rule Override permission at
	// the shift's unit, which the caller checks.
	MayOverride bool
	// Reason is why: required with an override and for a reassignment.
	Reason string
}

// resultJSON is one rule result as a decision stores it (AC-36).
type resultJSON struct {
	Rule     rules.Rule     `json:"rule"`
	Side     rules.Side     `json:"side"`
	Severity rules.Severity `json:"severity"`
	Passed   bool           `json:"passed"`
	Measure  rules.Measure  `json:"measure,omitempty"`
	Limit    string         `json:"limit,omitempty"`
	Actual   string         `json:"actual,omitempty"`
	Detail   string         `json:"detail,omitempty"`
	UnitID   string         `json:"unitId,omitempty"`
}

// resultsJSON returns report's results as a JSON array.
func resultsJSON(report rules.Report) ([]byte, error) {
	out := make([]resultJSON, 0, len(report.Results))
	for _, r := range report.Results {
		out = append(out, resultJSON(r))
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("decision results: %w", err)
	}
	return b, nil
}

// outcome is what a stored decision did, as trade_decisions_outcome_check
// names it.
type outcome string

// The outcomes of a decision.
const (
	// outcomeApproved is an approved trade: the requester took the shift
	// (AC-36).
	outcomeApproved outcome = "approved"
	// outcomeRejected is a rejected pick (AC-39).
	outcomeRejected outcome = "rejected"
	// outcomeReassigned is an emergency reassignment, with no listing or
	// request and with a reason (AC-40).
	outcomeReassigned outcome = "reassigned"
)

// decided is a decision to write: about request of listing, of shift as
// it was before the decision; or, for a reassignment, about shift alone,
// given to taker.
type decided struct {
	listing Listing
	shift   roster.Shift
	request Request
	outcome outcome
	by      string
	// taker is who a reassignment gives the shift to; empty for a decision
	// about a request, whose requester is the taker.
	taker    string
	reason   string
	override bool
	report   rules.Report
	at       time.Time
}

// writeDecision stores d, decided at d.at, with the shift's holder before
// it as the holder. The taker is the requester, or d.taker for a
// reassignment. The database keeps the request on the listing, but not the
// listing on the shift, so it checks both here: parts that do not belong
// together return errMismatch and write nothing. A reassignment has no
// listing or request, and a taker (else errMismatch), and a reason (else
// ErrReasonRequired), as trade_decisions' checks demand. The reason is
// cleaned as cleanReason does.
func writeDecision(ctx context.Context, tx pgx.Tx, d decided) error {
	reason, err := cleanReason(d.reason)
	if err != nil {
		return err
	}
	var listingID, requestID *string
	taker := d.request.RequesterID
	switch d.outcome {
	case outcomeReassigned:
		if d.listing.ID != "" || d.request.ID != "" || d.taker == "" {
			return fmt.Errorf("write decision: reassignment of shift %q with listing %q, request %q and taker %q: %w",
				d.shift.ID, d.listing.ID, d.request.ID, d.taker, errMismatch)
		}
		if reason == "" {
			return ErrReasonRequired
		}
		taker = d.taker
	case outcomeApproved, outcomeRejected:
		if d.taker != "" || !strings.EqualFold(d.shift.ID, d.listing.ShiftID) ||
			!strings.EqualFold(d.request.ListingID, d.listing.ID) {
			return fmt.Errorf("write decision: shift %q, listing %q of shift %q, request %q of listing %q: %w",
				d.shift.ID, d.listing.ID, d.listing.ShiftID, d.request.ID, d.request.ListingID, errMismatch)
		}
		listingID, requestID = &d.listing.ID, &d.request.ID
	default:
		return fmt.Errorf("write decision: outcome %q: %w", d.outcome, errMismatch)
	}
	results, err := resultsJSON(d.report)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO trade_decisions (shift_id, listing_id, request_id, outcome, decided_by, holder_id, taker_id, reason,
		                             override, results, decided_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid, $7, NULLIF($8, ''), $9, $10, $11)`,
		d.shift.ID, listingID, requestID, d.outcome, d.by, d.shift.HolderID, taker, reason,
		d.override, results, d.at)
	if err != nil {
		return fmt.Errorf("write decision: %w", err)
	}
	return nil
}

// decidable returns listing listingID, its shift and its request
// requestID, which approver approverID may decide on event e: the picked
// request of a pending release, or an active request of an open vacancy.
// It locks the shift, then the listing: the order Release takes them in,
// so that the two never deadlock (D20). It refuses a listing no longer in
// a state to decide, and a request that is not the one to decide, or no
// longer live (ErrAlreadyDecided, AC-52), both compared under the
// listing's lock; a request of another listing (db.ErrNotFound); and an
// approver who is a party (ErrConflict, AC-34). At or after the cutoff it
// expires the listing and returns ErrExpired (AC-55): the caller commits
// tx to keep the expiry (KeepsWrites). A Draft's shift reads as missing.
func decidable(ctx context.Context, tx pgx.Tx, approverID, listingID, requestID string, e Event, now time.Time) (Listing,
	roster.Shift, Request, error) {
	if err := db.CheckID(approverID); err != nil {
		return Listing{}, roster.Shift{}, Request{}, fmt.Errorf("approver: %w", err)
	}
	// A listing's shift never changes, so the unlocked read names the
	// shift to lock first.
	peek, err := getListing(ctx, tx, listingID, noLock)
	if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	s, err := lockPublishedShift(ctx, tx, peek.ShiftID)
	if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	if _, err := Next(l.Kind, l.State, e); err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	r, err := GetRequest(ctx, tx, requestID)
	if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	if !strings.EqualFold(r.ListingID, l.ID) {
		return Listing{}, roster.Shift{}, Request{}, fmt.Errorf("request %q of listing %q: %w", requestID, listingID, db.ErrNotFound)
	}
	switch l.Kind {
	case KindRelease:
		if !strings.EqualFold(r.ID, l.PickedRequestID) || r.State != RequestPicked {
			return Listing{}, roster.Shift{}, Request{}, ErrAlreadyDecided
		}
	case KindVacancy:
		if r.State != RequestActive {
			return Listing{}, roster.Shift{}, Request{}, ErrAlreadyDecided
		}
	}
	if isHolder(s, approverID) || strings.EqualFold(approverID, r.RequesterID) {
		return Listing{}, roster.Shift{}, Request{}, ErrConflict
	}
	if err := beforeCutoff(ctx, tx, s, now); errors.Is(err, ErrCutoffPassed) {
		if _, err := closeListing(ctx, tx, vein, l, s, EventExpire, DeclinedExpired, now); err != nil {
			return Listing{}, roster.Shift{}, Request{}, err
		}
		return Listing{}, roster.Shift{}, Request{}, ErrExpired
	} else if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	return l, s, r, nil
}

// Approve approves request requestID of listing listingID for approver
// approverID at now (AC-36): the picked request of a pending release, or a
// request of an open vacancy, whose approval is its pick (AC-32). Every
// check runs again on the live requests as the schedules are now (AC-53);
// a request no longer eligible is declined, and if it is this one the
// approval returns ErrNotEligible. A Block failure refuses the approval
// with ErrBlocked and the report (AC-38); an Override failure needs
// d.Override, d.MayOverride and a reason (ErrOverrideRequired,
// ErrOverrideNotAllowed, ErrReasonRequired; AC-37). After each of these
// refusals, and after ErrExpired, the recheck's declines stand: the caller
// commits tx (KeepsWrites). A reason that is not valid (ErrInvalidReason)
// is refused first, before anything is written.
// Approved, the taker holds the shift, which keeps its track and minimum
// rank (roster.Hand, AC-15); the listing is APPROVED; the other live
// requests are declined as taken, each with a request.declined record; and
// the decision is stored with the rule results. The holder and the taker
// are told, so are the declined requesters and the other approvers the
// trade was routed to; and, when the taker's home unit is not the shift's,
// that unit's approvers get an FYI they cannot act on (AC-35). A shift
// whose holder changed since it was read returns ErrAlreadyDecided. It
// refuses as decidable does. It takes the organisation's lock first, as every change
// of a shift's holder does, then the shift's and the listing's, so that no
// other approval or roster edit changes the taker's schedule between the
// check and the change. It records listing.approved, with the holder
// before and after, and any override and its reason (AC-50).
func Approve(ctx context.Context, tx pgx.Tx, approverID, listingID, requestID string, d Decision, now time.Time) (Listing,
	rules.Report, error) {
	reason, err := cleanReason(d.Reason)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return Listing{}, rules.Report{}, err
	}
	l, s, r, err := decidable(ctx, tx, approverID, listingID, requestID, EventApprove, now)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	l, live, err := recheck(ctx, tx, c, l, s)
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
	override, reason, err := overriding(*report, d, reason)
	if err != nil {
		return Listing{}, *report, err
	}
	to, err := Next(l.Kind, l.State, EventApprove)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	// Every refusal is above. From the hand-over on, every error goes
	// through rollbackOnly, so the caller never commits half an approval.
	if _, err := hand(ctx, tx, s, r.RequesterID, now); err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: hand", err)
	}
	if _, err := closeRequest(ctx, tx, r.ID, RequestApproved, "", now); err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: close request", err)
	}
	var declined []string
	for _, x := range live {
		if x.Request.ID == r.ID {
			continue
		}
		if _, err := closeRequest(ctx, tx, x.Request.ID, RequestDeclined, DeclinedTaken, now); err != nil {
			return Listing{}, rules.Report{}, rollbackOnly("approve: decline request", err)
		}
		declined = append(declined, x.Request.RequesterID)
		if err := record(ctx, tx, audit.Person(approverID), "request.declined", s,
			map[string]string{"requestId": x.Request.ID, "state": string(x.Request.State)},
			map[string]string{"requestId": x.Request.ID, "state": string(RequestDeclined), "reason": DeclinedTaken}); err != nil {
			return Listing{}, rules.Report{}, rollbackOnly("approve: record decline", err)
		}
	}
	before := l.State
	approved, err := scanListing(tx.QueryRow(ctx, `
		UPDATE listings SET state = $2, picked_request_id = $3, closed_at = $4 WHERE id = $1 AND state = $5
		RETURNING `+listingColumns, l.ID, to, r.ID, now, before))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, rules.Report{}, rollbackOnly("approve: listing", ErrAlreadyDecided)
	}
	if err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: listing", err)
	}
	if err := writeDecision(ctx, tx, decided{listing: l, shift: s, request: r, outcome: outcomeApproved, by: approverID,
		reason: reason, override: override, report: *report, at: now}); err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: write decision", err)
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeApproved, s.ID, nonEmpty([]string{s.HolderID, r.RequesterID})); err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: tell", err)
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeDeclined, s.ID, declined); err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: tell declined", err)
	}
	// The approvers the trade was routed to, as Pick and MakeRequest routed
	// it: those of the shift's unit, but for its holder and the taker.
	routed, err := Approvers(ctx, tx, c.rules.Tree(), s.UnitID, s.HolderID, r.RequesterID)
	if err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: route", err)
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeApproved, s.ID, without(routed, approverID)); err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: tell approvers", err)
	}
	if err := tellHomeApprovers(ctx, tx, c.rules.Tree(), s, r.RequesterID, approverID, routed); err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: tell home approvers", err)
	}
	after := map[string]string{"listingId": l.ID, "state": string(to), "holderId": r.RequesterID, "requestId": r.ID,
		"override": strconv.FormatBool(override)}
	if reason != "" {
		after["reason"] = reason
	}
	if err := record(ctx, tx, audit.Person(approverID), "listing.approved", s,
		map[string]string{"listingId": l.ID, "state": string(before), "holderId": s.HolderID}, after); err != nil {
		return Listing{}, rules.Report{}, rollbackOnly("approve: record", err)
	}
	return approved, *report, nil
}

// hand gives shift s, as read under its lock, to takerID at now. A holder
// changed since s was read returns ErrAlreadyDecided: another decision came
// first (AC-52).
func hand(ctx context.Context, tx pgx.Tx, s roster.Shift, takerID string, now time.Time) (roster.Shift, error) {
	out, err := roster.Hand(ctx, tx, s.ID, s.HolderID, takerID, now)
	if errors.Is(err, roster.ErrHolderChanged) {
		return roster.Shift{}, fmt.Errorf("%w: %w", ErrAlreadyDecided, err)
	}
	return out, err
}

// overriding returns whether an approval of a trade with report, as d
// asks, overrides its checks, and the reason, which is d.Reason cleaned:
// a Block failure is ErrBlocked (AC-38); an Override failure needs
// d.Override (ErrOverrideRequired), d.MayOverride (ErrOverrideNotAllowed)
// and a reason (ErrReasonRequired, AC-37). Without an Override failure
// there is nothing to override, and a reason given is kept.
func overriding(report rules.Report, d Decision, reason string) (bool, string, error) {
	switch report.Outcome() {
	case rules.Blocked:
		return false, "", ErrBlocked
	case rules.NeedOverride:
		switch {
		case !d.Override:
			return false, "", ErrOverrideRequired
		case !d.MayOverride:
			return false, "", ErrOverrideNotAllowed
		case reason == "":
			return false, "", ErrReasonRequired
		}
		return true, reason, nil
	}
	return false, reason, nil
}

// tellHomeApprovers tells the approvers of taker takerID's home unit that
// they took shift s, when that unit is not the shift's (AC-35): an FYI,
// which they cannot act on. The taker, the approver who decided,
// deciderID, and the former holder are left out, and so are the approvers
// the trade was routed to, routed, who were told of the approval.
func tellHomeApprovers(ctx context.Context, tx pgx.Tx, tree *org.Tree, s roster.Shift, takerID, deciderID string,
	routed []string) error {
	taker, err := people.Get(ctx, tx, takerID)
	if err != nil {
		return err
	}
	if strings.EqualFold(taker.HomeUnitID, s.UnitID) {
		return nil
	}
	approvers, err := Approvers(ctx, tx, tree, taker.HomeUnitID, takerID, deciderID, s.HolderID)
	if err != nil {
		return err
	}
	for _, id := range routed {
		approvers = without(approvers, id)
	}
	_, err = notice.About(ctx, tx, notice.KindTradeFYI, s.ID, approvers)
	return err
}

// Reject rejects the picked request requestID of pending listing
// listingID for approver approverID at now, with an optional reason
// (AC-39): the listing returns to OPEN, its pick dropped, the other
// requests stay active, and the rejected person cannot request the listing
// again (ErrRejectedBefore). The taker and the holder are told, and so are
// the other approvers the pick was routed to. It refuses a vacancy
// (ErrWrongKind) and a reason that is not valid (ErrInvalidReason), and as
// decidable does, after the cutoff expiring the listing. It stores the
// decision and records listing.rejected.
func Reject(ctx context.Context, tx pgx.Tx, approverID, listingID, requestID, reason string, now time.Time) (Listing, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return Listing{}, err
	}
	l, s, r, err := decidable(ctx, tx, approverID, listingID, requestID, EventReject, now)
	if err != nil {
		return Listing{}, err
	}
	if _, err := closeRequest(ctx, tx, r.ID, RequestRejected, reason, now); err != nil {
		return Listing{}, err
	}
	to, err := unpick(ctx, tx, l, r.ID)
	if err != nil {
		return Listing{}, err
	}
	if err := writeDecision(ctx, tx, decided{listing: l, shift: s, request: r, outcome: outcomeRejected, by: approverID,
		reason: reason, at: now}); err != nil {
		return Listing{}, err
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return Listing{}, err
	}
	approvers, err := Approvers(ctx, tx, tree, s.UnitID, s.HolderID, r.RequesterID, approverID)
	if err != nil {
		return Listing{}, err
	}
	tell := append(nonEmpty([]string{r.RequesterID, s.HolderID}), approvers...)
	if _, err := notice.About(ctx, tx, notice.KindTradeRejected, s.ID, tell); err != nil {
		return Listing{}, err
	}
	after := map[string]string{"listingId": l.ID, "state": string(to), "requestId": r.ID}
	if reason != "" {
		after["reason"] = reason
	}
	if err := record(ctx, tx, audit.Person(approverID), "listing.rejected", s,
		map[string]string{"listingId": l.ID, "state": string(l.State), "requestId": r.ID}, after); err != nil {
		return Listing{}, err
	}
	l.State, l.PickedRequestID = to, ""
	return l, nil
}
