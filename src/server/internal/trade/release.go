package trade

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// MaxOnTop is the most baht a holder may offer on top of a shift's pay, as
// listings_on_top_check bounds it.
const MaxOnTop = 100000

// MaxReason is the most characters a reason may have, as the tables'
// reason checks bound it.
const MaxReason = 500

// Errors of the actions, besides ErrAlreadyDecided, ErrWrongKind and
// db.ErrNotFound.
var (
	// ErrNotHolder reports someone acting on a shift as its holder who is
	// not: only the holder releases, cancels and picks (AC-26, AC-29,
	// AC-30).
	ErrNotHolder = errors.New("only the shift's holder may do this")
	// ErrInactive reports a person who is not active: they can neither
	// trade nor be traded with (AC-54).
	ErrInactive = errors.New("the person is not active")
	// ErrCutoffPassed reports a shift whose trade cutoff has been reached
	// (AC-08, AC-26): trading on it has stopped.
	ErrCutoffPassed = errors.New("the shift's trade cutoff has passed")
	// ErrAlreadyListed reports a shift that already has an active listing
	// (AC-27).
	ErrAlreadyListed = errors.New("the shift already has an active listing")
	// ErrOnTopOff reports an on-top amount where the on-top field is off
	// (AC-26, AC-44).
	ErrOnTopOff = errors.New("the on-top field is off for this shift")
	// ErrInvalidOnTop reports an on-top amount below 0 or above MaxOnTop.
	ErrInvalidOnTop = errors.New("an on-top amount is a whole number of baht from 0 to 100000")
	// ErrReasonRequired reports a release with no reason where one is
	// required (AC-26, AC-44), or an override or reassignment with none
	// (AC-37, AC-40).
	ErrReasonRequired = errors.New("a reason is required")
	// ErrInvalidReason reports a reason of more than MaxReason characters,
	// or one that is not text a person can read.
	ErrInvalidReason = errors.New("a reason is at most 500 characters of visible text")
)

// Offer is what a holder adds when they release a shift (AC-26).
type Offer struct {
	// OnTop is the whole baht offered on top of the shift's pay; 0 for
	// none.
	OnTop int
	// Reason is why they release it; empty for none.
	Reason string
}

// Toggles are the two toggles of AC-44 for a shift, resolved at its unit
// for its track (Plan 7, D5): whether a release needs a reason, and
// whether the on-top field is shown.
type Toggles struct {
	ReasonRequired bool
	OnTop          bool
}

// TogglesFor returns the toggles of shift s's track at its unit.
func TogglesFor(ctx context.Context, tx pgx.Tx, tree *org.Tree, s roster.Shift) (Toggles, error) {
	profile, err := rules.TrackProfile(ctx, tx, s.TrackID)
	if err != nil {
		return Toggles{}, err
	}
	rows, err := rules.Rows(ctx, tx, s.TrackID)
	if err != nil {
		return Toggles{}, err
	}
	resolved, err := rules.Resolve(tree, profile, rows, s.UnitID)
	if err != nil {
		return Toggles{}, err
	}
	return Toggles{ReasonRequired: resolved[rules.Reason].Setting.On, OnTop: resolved[rules.OnTop].Setting.On}, nil
}

// cleanReason returns reason trimmed as a name is (names.Trim): empty when
// it has no visible character, and ErrInvalidReason when it is not valid
// UTF-8, holds a NUL or is longer than MaxReason characters.
func cleanReason(reason string) (string, error) {
	if !utf8.ValidString(reason) || strings.IndexByte(reason, 0) >= 0 {
		return "", ErrInvalidReason
	}
	reason = names.Trim(reason)
	if utf8.RuneCountInString(reason) > MaxReason {
		return "", ErrInvalidReason
	}
	return reason, nil
}

// publishedShift returns shift id if its roster is published; a Draft's
// shift reads as missing, as it does to everyone but its Roster Managers
// (Plan 4, D14).
func publishedShift(ctx context.Context, tx pgx.Tx, id string) (roster.Shift, error) {
	return readPublishedShift(ctx, tx, id, noLock)
}

// lockPublishedShift returns what publishedShift does, with the shift
// locked until tx ends, so that a change of its holder or content waits
// for tx, or tx waits for it and then sees it (D20).
func lockPublishedShift(ctx context.Context, tx pgx.Tx, id string) (roster.Shift, error) {
	return readPublishedShift(ctx, tx, id, forUpdate)
}

// readPublishedShift returns published shift id, read as mode says.
func readPublishedShift(ctx context.Context, tx pgx.Tx, id string, mode lockMode) (roster.Shift, error) {
	get := roster.GetShift
	if mode == forUpdate {
		get = roster.LockShift
	}
	s, err := get(ctx, tx, id)
	if err != nil {
		return roster.Shift{}, err
	}
	r, err := roster.Get(ctx, tx, s.RosterID)
	if err != nil {
		return roster.Shift{}, err
	}
	if r.Status != roster.StatusPublished {
		return roster.Shift{}, fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
	}
	return s, nil
}

// beforeCutoff returns ErrCutoffPassed unless more than the organisation's
// cutoff is left at now before shift s starts (Plan 7, D6).
func beforeCutoff(ctx context.Context, tx pgx.Tx, s roster.Shift, now time.Time) error {
	settings, err := org.GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	if cutoffPassed(s, settings.TradeCutoffHours, now) {
		return ErrCutoffPassed
	}
	return nil
}

// cutoffPassed reports whether shift s is cutoffHours or fewer from
// starting at now: whether its trade cutoff has been reached.
func cutoffPassed(s roster.Shift, cutoffHours int, now time.Time) bool {
	return s.StartsAt.Sub(now) <= time.Duration(cutoffHours)*time.Hour
}

// active returns person id, or ErrInactive unless they are active.
func active(ctx context.Context, tx pgx.Tx, id string) (people.Person, error) {
	p, err := people.Get(ctx, tx, id)
	if err != nil {
		return people.Person{}, err
	}
	if !p.Active {
		return people.Person{}, ErrInactive
	}
	return p, nil
}

// Release lists shift shiftID, of a published roster, for its holder,
// holderID, at now (AC-26): a listing in OPEN, with offer's on-top amount
// and reason. The holder stays responsible for the shift until a trade is
// approved. It refuses someone who is not the holder (ErrNotHolder) or not
// active (ErrInactive), a shift whose cutoff has passed (ErrCutoffPassed),
// a shift with an active listing (ErrAlreadyListed, AC-27), an on-top
// amount where the field is off (ErrOnTopOff) or out of bounds
// (ErrInvalidOnTop), and a missing reason where one is required
// (ErrReasonRequired) or a bad one (ErrInvalidReason). A Draft's shift, and
// another organisation's, read as missing (AC-14). It locks the shift, so
// a change of its holder waits for tx or is seen by it (D20). It writes in
// a savepoint, so a refusal leaves tx usable, and records listing.released.
func Release(ctx context.Context, tx pgx.Tx, holderID, shiftID string, offer Offer, now time.Time) (Listing, error) {
	s, err := lockPublishedShift(ctx, tx, shiftID)
	if err != nil {
		return Listing{}, err
	}
	if !isHolder(s, holderID) {
		return Listing{}, ErrNotHolder
	}
	if _, err := active(ctx, tx, holderID); err != nil {
		return Listing{}, err
	}
	if err := beforeCutoff(ctx, tx, s, now); err != nil {
		return Listing{}, err
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return Listing{}, err
	}
	toggles, err := TogglesFor(ctx, tx, tree, s)
	if err != nil {
		return Listing{}, err
	}
	switch {
	case offer.OnTop < 0 || offer.OnTop > MaxOnTop:
		return Listing{}, ErrInvalidOnTop
	case offer.OnTop > 0 && !toggles.OnTop:
		return Listing{}, ErrOnTopOff
	}
	reason, err := cleanReason(offer.Reason)
	if err != nil {
		return Listing{}, err
	}
	if reason == "" && toggles.ReasonRequired {
		return Listing{}, ErrReasonRequired
	}
	l, err := insertListing(ctx, tx, s.ID, KindRelease, holderID, offer.OnTop, reason)
	if err != nil {
		return Listing{}, err
	}
	after := map[string]string{"listingId": l.ID, "state": string(Open)}
	if l.OnTop > 0 {
		after["onTop"] = strconv.Itoa(l.OnTop)
	}
	if l.Reason != "" {
		after["reason"] = l.Reason
	}
	if err := record(ctx, tx, audit.Person(holderID), "listing.released", s, nil, after); err != nil {
		return Listing{}, err
	}
	return l, nil
}

// insertListing writes an open listing of shift shiftID in a savepoint.
func insertListing(ctx context.Context, tx pgx.Tx, shiftID string, kind Kind, by string, onTop int, reason string) (Listing, error) {
	var l Listing
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		l, err = scanListing(sp.QueryRow(ctx, `
			INSERT INTO listings (shift_id, kind, listed_by, on_top, reason)
			VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, ''))
			RETURNING `+listingColumns, shiftID, kind, by, onTop, reason))
		return err
	})
	if db.ConstraintViolated(err, "listings_one_active") {
		return Listing{}, ErrAlreadyListed
	}
	if err != nil {
		return Listing{}, fmt.Errorf("list shift: %w", err)
	}
	return l, nil
}

// lock returns listing id locked until tx ends, so that of two actions on
// one listing the second waits and then sees what the first did (AC-52).
func lock(ctx context.Context, tx pgx.Tx, id string) (Listing, error) {
	return getListing(ctx, tx, id, forUpdate)
}

// Cancel cancels listing listingID for the holder of its shift, holderID,
// at now (AC-30): an OPEN or PENDING listing moves to CANCELLED, its live
// requests are declined, and everyone involved is told. It refuses someone
// who is not the holder of a released shift (ErrNotHolder), and a listing
// that is no longer active (ErrAlreadyDecided, AC-52), which it checks
// before the holder. Another
// organisation's listing reads as missing. It records listing.cancelled.
func Cancel(ctx context.Context, tx pgx.Tx, holderID, listingID string, now time.Time) (Listing, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return Listing{}, err
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return Listing{}, err
	}
	if l.Kind != KindRelease {
		return Listing{}, ErrNotHolder
	}
	// The state first: when an approval has moved the shift on, the old
	// holder's cancel is the second action, and is told so (AC-52).
	if _, err := Next(l.Kind, l.State, EventCancel); err != nil {
		return Listing{}, err
	}
	if !isHolder(s, holderID) {
		return Listing{}, ErrNotHolder
	}
	return closeListing(ctx, tx, audit.Person(holderID), l, s, EventCancel, DeclinedCancelled, now)
}

// closeListing moves listing l, of shift s, to the state event e leads
// to, cancelled or expired; declines its live requests with declineReason;
// tells everyone involved but the actor and leftOut, that the roster
// changed when declineReason is DeclinedShiftChanged (AC-64); and records
// listing.<state> as actor did it, with declineReason. A listing no longer active, or no
// longer in the state l was read in, returns ErrAlreadyDecided and changes
// nothing, so a caller that read l without lock cannot undo what another
// action did since (AC-52). Requests are declined only with a reason: an
// empty declineReason returns ErrReasonRequired and changes nothing.
func closeListing(ctx context.Context, tx pgx.Tx, actor audit.Actor, l Listing, s roster.Shift, e Event, declineReason string,
	now time.Time, leftOut ...string) (Listing, error) {
	to, err := Next(l.Kind, l.State, e)
	if err != nil {
		return Listing{}, err
	}
	if declineReason, err = cleanReason(declineReason); err != nil {
		return Listing{}, err
	}
	if declineReason == "" {
		return Listing{}, ErrReasonRequired
	}
	involved, err := involvedIn(ctx, tx, l, s)
	if err != nil {
		return Listing{}, err
	}
	before := l.State
	l, err = scanListing(tx.QueryRow(ctx, `
		UPDATE listings SET state = $2, picked_request_id = NULL, closed_at = $3 WHERE id = $1 AND state = $4
		RETURNING `+listingColumns, l.ID, to, now, before))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, ErrAlreadyDecided
	}
	if err != nil {
		return Listing{}, fmt.Errorf("close listing: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE trade_requests SET state = 'declined', reason = $2, closed_at = $3
		WHERE listing_id = $1 AND state IN ('active', 'picked')`, l.ID, declineReason, now); err != nil {
		return Listing{}, fmt.Errorf("decline requests: %w", err)
	}
	kind := notice.KindTradeCancelled
	if to == Expired {
		kind = notice.KindTradeExpired
	}
	involved = without(involved, actor.PersonID)
	for _, id := range leftOut {
		involved = without(involved, id)
	}
	if kind == notice.KindTradeCancelled && declineReason == DeclinedShiftChanged {
		// A Roster Manager changed or removed the shift (AC-17): the
		// notice says the roster changed and keeps the shift as it is now,
		// before the change, or the removal, that follows (AC-64).
		_, err = notice.RosterChanged(ctx, tx, s.ID, involved)
	} else {
		_, err = notice.About(ctx, tx, kind, s.ID, involved)
	}
	if err != nil {
		return Listing{}, err
	}
	err = record(ctx, tx, actor, "listing."+string(to), s, map[string]string{"listingId": l.ID, "state": string(before)},
		map[string]string{"listingId": l.ID, "state": string(to), "reason": declineReason})
	if err != nil {
		return Listing{}, err
	}
	return l, nil
}

// isHolder reports whether personID holds shift s: no one holds a vacancy,
// so an empty ID never does.
func isHolder(s roster.Shift, personID string) bool {
	return personID != "" && strings.EqualFold(s.HolderID, personID)
}

// involvedIn returns everyone involved in listing l of shift s: its holder,
// the people with a live request, and, for a vacancy or a pending listing,
// the approvers it is routed to (AC-30, AC-31, AC-56).
func involvedIn(ctx context.Context, tx pgx.Tx, l Listing, s roster.Shift) ([]string, error) {
	var out []string
	if s.HolderID != "" {
		out = append(out, s.HolderID)
	}
	requests, err := Requests(ctx, tx, l.ID)
	if err != nil {
		return nil, err
	}
	var picked string
	for _, r := range requests {
		if r.State.Live() {
			out = append(out, r.RequesterID)
		}
		if r.State == RequestPicked {
			picked = r.RequesterID
		}
	}
	if l.Kind == KindVacancy || l.State == Pending {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return nil, err
		}
		approvers, err := Approvers(ctx, tx, tree, s.UnitID, s.HolderID, picked)
		if err != nil {
			return nil, err
		}
		out = append(out, approvers...)
	}
	return out, nil
}

// without returns ids without id, in a new slice.
func without(ids []string, id string) []string {
	out := make([]string, 0, len(ids))
	for _, x := range ids {
		if !strings.EqualFold(x, id) {
			out = append(out, x)
		}
	}
	return out
}

// record records action on shift s, under its unit, as actor did it: a
// shift's history shows every trade event (AC-21, AC-50).
func record(ctx context.Context, tx pgx.Tx, actor audit.Actor, action string, s roster.Shift, before, after map[string]string) error {
	return audit.Record(ctx, tx, actor, audit.Event{Action: action, TargetType: "shift", TargetID: s.ID,
		TargetLabel: s.Date, ScopeUnitID: s.UnitID, Before: before, After: after})
}
