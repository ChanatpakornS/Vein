// Package trade is Stage 2's trading (AC-25 to AC-40, AC-52 to AC-56): a
// holder releases a shift or an approver posts a vacancy, people request
// it, the holder picks one, and an approver of the shift's unit decides,
// with every M1 rule checked at each step (package rules). Approvers also
// reassign a shift inside the cutoff. A listing that reaches its cutoff
// expires.
//
// Lock order: the organisation (org.LockOrg), then the shift
// (roster.LockShift), then the listing. Every action that takes more than
// one of these takes them in that order, so that no two of them deadlock
// (D20): Approve and Reassign take all three, Reject and Release the shift
// and then the listing. An action that starts from a listing or a request,
// such as an expiry sweep or a deactivation (Deactivated), reads it
// unlocked to find its shift, locks the shift, and only then locks the
// listing, as decidable does. A roster change (ShiftsChanged, BackToDraft)
// takes the organisation's lock and each shift's before it cancels the
// shift's listing, and holds them for the change. Every change of a
// shift's holder (roster.Hand) holds the organisation's lock first. Actions that lock only the listing, such as
// Pick, Cancel, Withdraw and MakeRequest, read the shift unlocked.
//
// Those actions tell people about the shift while they hold the listing,
// and each notice's foreign keys take a key-share lock on the shift and on
// the person. So roster.LockShift, and the person locks a deactivation
// takes (rbac.CheckNotLastOrgAdmin, people.SetActive), are FOR NO KEY
// UPDATE, which lets those through; and a deactivation settles trading
// (Deactivated) before the UPDATE that marks the person inactive, which
// locks their row as FOR UPDATE does.
package trade

import (
	"errors"
	"fmt"
)

// State is where a listing is (the story's listing states).
type State string

// The listing states.
const (
	Open      State = "open"      // offered; people may request it
	Pending   State = "pending"   // the holder picked a request; an approver decides
	Approved  State = "approved"  // the taker holds the shift
	Cancelled State = "cancelled" // the holder cancelled it, or its shift changed
	Expired   State = "expired"   // the trade cutoff came first
)

// Active reports whether a listing in state s is still open or pending.
func (s State) Active() bool { return s == Open || s == Pending }

// Kind is what a listing offers.
type Kind string

// The kinds of listing.
const (
	// KindRelease is a holder's own shift (AC-26).
	KindRelease Kind = "release"
	// KindVacancy is an unassigned shift an approver posted (AC-32): the
	// approver's pick is the approval, so it is never pending.
	KindVacancy Kind = "vacancy"
)

// RequestState is where a request is: active, then picked and approved,
// or withdrawn, rejected or declined.
type RequestState string

// The request states.
const (
	RequestActive    RequestState = "active"
	RequestPicked    RequestState = "picked"
	RequestApproved  RequestState = "approved"
	RequestWithdrawn RequestState = "withdrawn" // by the requester (AC-28)
	RequestRejected  RequestState = "rejected"  // by an approver (AC-39)
	RequestDeclined  RequestState = "declined"  // by Vein: another taker, a closed listing, or no longer eligible (AC-53)
)

// Live reports whether a request in state s may still become the trade.
func (s RequestState) Live() bool { return s == RequestActive || s == RequestPicked }

// Closed reports whether s is a state a request ends in: approved,
// withdrawn, rejected or declined.
func (s RequestState) Closed() bool {
	switch s {
	case RequestApproved, RequestWithdrawn, RequestRejected, RequestDeclined:
		return true
	}
	return false
}

// Event is what happens to a listing.
type Event string

// The events that move a listing.
const (
	EventPick    Event = "pick"    // the holder picks a request (AC-29)
	EventApprove Event = "approve" // an approver approves, or picks a vacancy's request (AC-32, AC-36)
	EventReject  Event = "reject"  // an approver rejects the picked request (AC-39)
	EventDrop    Event = "drop"    // the picked request is withdrawn, or declined as no longer eligible (AC-28, AC-53)
	EventCancel  Event = "cancel"  // the holder cancels, or the shift changes (AC-17, AC-30)
	EventExpire  Event = "expire"  // the cutoff is reached (AC-31, AC-56)
)

// Errors of the state machine.
var (
	// ErrAlreadyDecided reports an event a listing's state no longer allows
	// because someone acted first: the second of two conflicting actions
	// (AC-52).
	ErrAlreadyDecided = errors.New("the listing has already been decided")
	// ErrWrongKind reports an event a listing of its kind never allows:
	// picking, rejecting or dropping on a vacancy, whose pick is the
	// approval.
	ErrWrongKind = errors.New("the listing's kind does not allow this")
	// ErrUnknownKind reports a kind the state machine does not know, such
	// as the zero Listing's: a programming error, not a conflict.
	ErrUnknownKind = errors.New("trade: unknown listing kind")
)

// transitions are the allowed moves, by kind, then state, then event.
var transitions = map[Kind]map[State]map[Event]State{
	KindRelease: {
		Open:    {EventPick: Pending, EventCancel: Cancelled, EventExpire: Expired},
		Pending: {EventApprove: Approved, EventReject: Open, EventDrop: Open, EventCancel: Cancelled, EventExpire: Expired},
	},
	KindVacancy: {
		Open: {EventApprove: Approved, EventCancel: Cancelled, EventExpire: Expired},
	},
}

// Next returns the state a listing of kind k in state s moves to on e. A
// kind the machine does not know returns an error wrapping ErrUnknownKind.
// An event its kind never allows (picking, rejecting or dropping a picked
// request of a vacancy) returns
// ErrWrongKind; any other move the state does not allow returns
// ErrAlreadyDecided, since only another action can have put the listing
// there (AC-52).
func Next(k Kind, s State, e Event) (State, error) {
	byState, known := transitions[k]
	if !known {
		return "", fmt.Errorf("%w %q", ErrUnknownKind, k)
	}
	if k == KindVacancy && (e == EventPick || e == EventReject || e == EventDrop) {
		return "", ErrWrongKind
	}
	next, ok := byState[s][e]
	if !ok {
		return "", ErrAlreadyDecided
	}
	return next, nil
}
