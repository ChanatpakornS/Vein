package trade

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Errors of emergency reassignment.
var (
	// ErrNotUrgent reports a reassignment of a shift whose cutoff has not
	// been reached: until then it is traded (AC-40).
	ErrNotUrgent = errors.New("the shift is not inside the trade cutoff yet")
	// ErrStarted reports a reassignment of a shift that has started.
	ErrStarted = errors.New("the shift has started")
)

// Candidate is a person an approver may reassign a shift to, with their
// rule results (AC-40).
type Candidate struct {
	Person people.Person
	Report rules.Report
}

// urgentShift returns shift shiftID, of a published roster, read as mode
// says, if at now it is inside its trade cutoff and has not started
// (AC-40): ErrStarted and ErrNotUrgent otherwise.
func urgentShift(ctx context.Context, tx pgx.Tx, shiftID string, now time.Time, mode lockMode) (roster.Shift, error) {
	s, err := readPublishedShift(ctx, tx, shiftID, mode)
	if err != nil {
		return roster.Shift{}, err
	}
	if !now.Before(s.StartsAt) {
		return roster.Shift{}, ErrStarted
	}
	if err := beforeCutoff(ctx, tx, s, now); err == nil {
		return roster.Shift{}, ErrNotUrgent
	} else if !errors.Is(err, ErrCutoffPassed) {
		return roster.Shift{}, err
	}
	return s, nil
}

// reassignCheck runs the rules for takerID taking shift s by reassignment,
// leaving out listing listingID, the shift's active listing ("" for none),
// which expires first: every check but the cutoff, which a reassignment is
// past by definition, and the trade quota, which reassignments do not
// count in (decision D7).
func reassignCheck(ctx context.Context, c *checker, s roster.Shift, takerID, listingID string) (rules.Report, error) {
	report, err := c.check(ctx, s, takerID, listingID)
	if err != nil {
		return rules.Report{}, err
	}
	report.Results = slices.DeleteFunc(report.Results, func(r rules.Result) bool {
		return r.Rule == rules.Cutoff || r.Rule == rules.TradeQuota
	})
	return report, nil
}

// withinReach reports whether report's taker is of the shift's track and
// has a membership whose boundary holds the shift and that the shift is
// not above (AC-22 checks 1 and 2): a person an approver may reassign to,
// whose other failures an override may pass. Package eligibility reports a
// boundary or level failure only when no membership reaches the shift.
func withinReach(report rules.Report) bool {
	return !slices.ContainsFunc(report.Results, func(r rules.Result) bool {
		if r.Rule != rules.Eligibility || r.Passed {
			return false
		}
		switch eligibility.Check(r.Detail) {
		case eligibility.CheckBoundary, eligibility.CheckLevel, eligibility.CheckTrack:
			return true
		}
		return false
	})
}

// overlaps reports whether report fails the overlap check: no override
// puts a person on two shifts at once.
func overlaps(report rules.Report) bool {
	return slices.ContainsFunc(report.Results, func(r rules.Result) bool { return r.Rule == rules.Overlap && !r.Passed })
}

// outcomeOrder ranks outcomes from the best, for sorting candidates.
var outcomeOrder = map[rules.Outcome]int{rules.Pass: 0, rules.Warned: 1, rules.NeedOverride: 2, rules.Blocked: 3}

// Candidates returns the people approver approverID may reassign shift
// shiftID to at now, each with their rule results (AC-40): every active
// person of the shift's track whose membership reaches the shift
// (withinReach), but its holder and the approver, whom Reassign refuses
// as taker (ErrConflict), best outcome first, then by name. Their results
// leave out the cutoff and the trade quota, and the shift's active
// listing, which a reassignment expires. It refuses a shift whose cutoff has not been
// reached (ErrNotUrgent) or that has started (ErrStarted). It reads
// without locking.
func Candidates(ctx context.Context, tx pgx.Tx, approverID, shiftID string, now time.Time) ([]Candidate, error) {
	if err := db.CheckID(approverID); err != nil {
		return nil, fmt.Errorf("approver: %w", err)
	}
	s, err := urgentShift(ctx, tx, shiftID, now, noLock)
	if err != nil {
		return nil, err
	}
	l, listed, err := ActiveFor(ctx, tx, s.ID)
	if err != nil {
		return nil, err
	}
	except := ""
	if listed {
		except = l.ID
	}
	persons, err := people.List(ctx, tx)
	if err != nil {
		return nil, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	var out []Candidate
	for _, p := range persons {
		if !p.Active || !strings.EqualFold(p.TrackID, s.TrackID) || isHolder(s, p.ID) || strings.EqualFold(p.ID, approverID) {
			continue
		}
		report, err := reassignCheck(ctx, c, s, p.ID, except)
		if err != nil {
			return nil, err
		}
		if withinReach(report) {
			out = append(out, Candidate{Person: p, Report: report})
		}
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if d := outcomeOrder[a.Report.Outcome()] - outcomeOrder[b.Report.Outcome()]; d != 0 {
			return d
		}
		return strings.Compare(a.Person.Name, b.Person.Name)
	})
	return out, nil
}

// Reassign gives shift shiftID, inside its cutoff, to takerID for
// approver approverID at now (AC-40), with d's reason, which is required
// (ErrReasonRequired) and must be valid (ErrInvalidReason); both are
// checked before anything is locked. Any check failing at Block or
// Override, which the cutoff and the trade quota are not here, needs
// d.Override (ErrOverrideRequired) and d.MayOverride
// (ErrOverrideNotAllowed), except an overlap, which nothing overrides
// (ErrBlocked). It refuses a shift before its cutoff (ErrNotUrgent) or
// started (ErrStarted), an approver who holds the shift or is the taker
// (ErrConflict), the holder as taker (ErrOwnShift), an inactive taker
// (ErrInactive), and one the shift is out of reach of (ErrNotEligible);
// every refusal comes before any write. A Draft's shift reads as missing.
//
// It takes the organisation's lock, then the shift's, then the listing's
// (the package's lock order), so that no trade, roster edit or release
// changes the shift or the taker's schedule between the check and the
// change. An active listing of the shift expires first, by the approver
// (expireFor), its requests declined as listing_expired. The shift is handed over and the decision
// stored, with no listing or request; the old holder, the new one and the
// approvers of both home units are told, but not the approver who
// reassigned it, and shift.reassigned is recorded.
func Reassign(ctx context.Context, tx pgx.Tx, approverID, shiftID, takerID string, d Decision, now time.Time) (roster.Shift,
	rules.Report, error) {
	reason, err := cleanReason(d.Reason)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	if reason == "" {
		return roster.Shift{}, rules.Report{}, ErrReasonRequired
	}
	if err := db.CheckID(approverID); err != nil {
		return roster.Shift{}, rules.Report{}, fmt.Errorf("approver: %w", err)
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	s, err := urgentShift(ctx, tx, shiftID, now, forUpdate)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	if isHolder(s, approverID) || strings.EqualFold(approverID, takerID) {
		return roster.Shift{}, rules.Report{}, ErrConflict
	}
	if isHolder(s, takerID) {
		return roster.Shift{}, rules.Report{}, ErrOwnShift
	}
	taker, err := active(ctx, tx, takerID)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	// The shift is locked, so the unlocked read finds the listing to lock
	// next; one closed in between is no longer active once locked.
	l, listed, err := ActiveFor(ctx, tx, s.ID)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	if listed {
		if l, err = lock(ctx, tx, l.ID); err != nil {
			return roster.Shift{}, rules.Report{}, err
		}
		listed = l.State.Active()
	}
	except := ""
	if listed {
		except = l.ID
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	report, err := reassignCheck(ctx, c, s, taker.ID, except)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	if !withinReach(report) {
		return roster.Shift{}, report, ErrNotEligible
	}
	if overlaps(report) {
		return roster.Shift{}, report, ErrBlocked
	}
	override := false
	if o := report.Outcome(); o == rules.Blocked || o == rules.NeedOverride {
		switch {
		case !d.Override:
			return roster.Shift{}, report, ErrOverrideRequired
		case !d.MayOverride:
			return roster.Shift{}, report, ErrOverrideNotAllowed
		}
		override = true
	}
	// Every refusal is above. From the first write on, every error goes
	// through rollbackOnly, so the caller never commits half a reassignment.
	if listed {
		if err := expireFor(ctx, tx, audit.Person(approverID), l, s, now); err != nil {
			return roster.Shift{}, rules.Report{}, rollbackOnly("reassign: expire listing", err)
		}
	}
	after, err := hand(ctx, tx, s, taker.ID, now)
	if err != nil {
		return roster.Shift{}, rules.Report{}, rollbackOnly("reassign: hand", err)
	}
	if err := writeDecision(ctx, tx, decided{shift: s, outcome: outcomeReassigned, by: approverID, taker: taker.ID,
		reason: reason, override: override, report: report, at: now}); err != nil {
		return roster.Shift{}, rules.Report{}, rollbackOnly("reassign: write decision", err)
	}
	if err := tellReassigned(ctx, tx, c.rules.Tree(), s, taker, approverID); err != nil {
		return roster.Shift{}, rules.Report{}, rollbackOnly("reassign: tell", err)
	}
	err = record(ctx, tx, audit.Person(approverID), "shift.reassigned", s, map[string]string{"holderId": s.HolderID},
		map[string]string{"holderId": taker.ID, "reason": reason, "override": strconv.FormatBool(override)})
	if err != nil {
		return roster.Shift{}, rules.Report{}, rollbackOnly("reassign: record", err)
	}
	return after, report, nil
}

// expireFor expires listing l of shift s, locked, for actor at now: the
// approver who reassigns s (AC-40), or Vein at the cutoff (AC-31, AC-56).
// Its live requests are declined as listing_expired (closeFor).
func expireFor(ctx context.Context, tx pgx.Tx, actor audit.Actor, l Listing, s roster.Shift, now time.Time) error {
	return closeFor(ctx, tx, actor, l, s, EventExpire, DeclinedExpired, now)
}

// closeFor closes listing l of shift s, locked, on event e for actor at
// now, as closeListing does, its live requests declined with reason, each
// with a request.declined record by actor, as an approval records those it
// declines. The actor is not told, even when l was routed to them, nor
// is anyone of leftOut. A listing no longer in the state it was read in
// returns ErrAlreadyDecided and changes nothing (closeListing).
func closeFor(ctx context.Context, tx pgx.Tx, actor audit.Actor, l Listing, s roster.Shift, e Event, reason string,
	now time.Time, leftOut ...string) error {
	requests, err := Requests(ctx, tx, l.ID)
	if err != nil {
		return err
	}
	if _, err := closeListing(ctx, tx, actor, l, s, e, reason, now, leftOut...); err != nil {
		return err
	}
	for _, r := range requests {
		if !r.State.Live() {
			continue
		}
		if err := record(ctx, tx, actor, "request.declined", s,
			map[string]string{"requestId": r.ID, "state": string(r.State)},
			map[string]string{"requestId": r.ID, "state": string(RequestDeclined), "reason": reason}); err != nil {
			return err
		}
	}
	return nil
}

// tellReassigned tells the old holder of shift s, as it was before, the
// new one, taker, and the approvers of both their home units that s was
// reassigned (AC-40); the approver who did it, approverID, is left out.
func tellReassigned(ctx context.Context, tx pgx.Tx, tree *org.Tree, s roster.Shift, taker people.Person,
	approverID string) error {
	told := nonEmpty([]string{s.HolderID, taker.ID})
	homes := []string{taker.HomeUnitID}
	if s.HolderID != "" {
		old, err := people.Get(ctx, tx, s.HolderID)
		if err != nil {
			return err
		}
		homes = append(homes, old.HomeUnitID)
	}
	for _, home := range homes {
		approvers, err := Approvers(ctx, tx, tree, home, s.HolderID, taker.ID)
		if err != nil {
			return err
		}
		told = append(told, approvers...)
	}
	_, err := notice.About(ctx, tx, notice.KindShiftReassigned, s.ID, without(unique(told), approverID))
	return err
}

// rollbackOnly wraps err, from step op of a change that has already
// written, such as "approve: hand" or "reassign: hand", so that
// KeepsWrites never tells the caller to commit it: a refusal KeepsWrites
// keeps is wrapped with %v, losing its identity, and any other error, such
// as ErrAlreadyDecided, keeps it. Nil stays nil.
func rollbackOnly(op string, err error) error {
	switch {
	case err == nil:
		return nil
	case KeepsWrites(err):
		return fmt.Errorf("%s: %v", op, err) // %v on purpose: the writes before must roll back
	}
	return fmt.Errorf("%s: %w", op, err)
}
