package trade

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// ShiftsChanged cancels the active listing of each of shiftIDs, which
// Roster Manager actorID is about to change or remove, at now (AC-17): its
// live requests are declined as shift_changed, each with a
// request.declined record, and everyone involved but the actor is told.
// It runs before the change, so the holder before a change is told, and so
// are a removed shift's people: its listings go with it, and the notices
// stay, without the shift. It returns how many listings it cancelled.
//
// It takes the package's lock order: the organisation's lock, then each
// shift's, which it holds until tx ends, so that the change the caller
// makes next serialises with a Release or a decision (D20), then its
// listing's. A shift that is not the organisation's returns an error
// wrapping db.ErrNotFound. Its errors carry no writes to keep: the caller
// rolls tx back.
func ShiftsChanged(ctx context.Context, tx pgx.Tx, actorID string, shiftIDs []string, now time.Time) (int, error) {
	if err := db.CheckID(actorID); err != nil {
		return 0, fmt.Errorf("shifts changed: actor: %w", err)
	}
	if len(shiftIDs) == 0 {
		return 0, nil
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return 0, err
	}
	n := 0
	for _, id := range shiftIDs {
		s, err := roster.LockShift(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		cancelled, err := cancelActive(ctx, tx, audit.Person(actorID), s, DeclinedShiftChanged, now)
		if err != nil {
			return 0, err
		}
		if cancelled {
			n++
		}
	}
	return n, nil
}

// BackToDraft cancels the active listings of roster rosterID's shifts,
// which actorID is about to put back to Draft, at now, as ShiftsChanged
// does for a change (AC-17): a Draft's shifts are not traded, and Approve
// and Reject read them as missing, so a listing left active could never be
// decided. Whatever puts a published roster back to Draft calls it first,
// in the same transaction. It returns how many listings it cancelled.
func BackToDraft(ctx context.Context, tx pgx.Tx, actorID, rosterID string, now time.Time) (int, error) {
	if err := db.CheckID(rosterID); err != nil {
		return 0, fmt.Errorf("back to draft: roster: %w", err)
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `
		SELECT s.id::text FROM shifts s
		WHERE s.roster_id = $1 AND EXISTS (
		    SELECT 1 FROM listings l WHERE l.org_id = s.org_id AND l.shift_id = s.id AND l.state IN ('open', 'pending'))
		ORDER BY s.starts_at, s.id`, rosterID)
	if err != nil {
		return 0, fmt.Errorf("back to draft: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("back to draft: %w", err)
	}
	return ShiftsChanged(ctx, tx, actorID, ids, now)
}

// cancelActive cancels shift s's active listing, if it has one, for actor
// at now, its live requests declined with reason (closeFor). The caller
// holds s's lock, so the unlocked read finds the listing to lock next; one
// closed in between is no longer active once locked, and is left. No one
// of leftOut is told. It reports whether it cancelled one.
func cancelActive(ctx context.Context, tx pgx.Tx, actor audit.Actor, s roster.Shift, reason string, now time.Time,
	leftOut ...string) (bool, error) {
	l, ok, err := ActiveFor(ctx, tx, s.ID)
	if err != nil || !ok {
		return false, err
	}
	if l, err = lock(ctx, tx, l.ID); err != nil {
		return false, err
	}
	if !l.State.Active() {
		return false, nil
	}
	if err := closeFor(ctx, tx, actor, l, s, EventCancel, reason, now, leftOut...); err != nil {
		return false, err
	}
	return true, nil
}

// Deactivation is what deactivating a person did to trading (AC-54).
type Deactivation struct {
	// Withdrawn is how many of their requests were withdrawn.
	Withdrawn int
	// Cancelled is how many listings of shifts they hold were cancelled.
	Cancelled int
	// Flagged is how many of their shifts yet to start were flagged to
	// a Roster Manager: a shift no one but the actor manages is not.
	Flagged int
}

// Deactivated settles trading for person personID, whom actorID is
// deactivating in tx, at now (AC-54):
//
//   - their live requests are withdrawn with the reason
//     requester_inactive, the holder, or a vacancy's approvers, told, and a
//     picked one's listing returns to OPEN (as Withdraw does);
//   - the active listings of shifts they hold are cancelled, their requests
//     declined as holder_inactive, and everyone involved but the actor told;
//   - each shift they hold that has yet to start, in a Draft or a published
//     roster, is flagged to the Roster Managers of its unit, the nearest
//     who manage it, as approvers are routed (Route), who decide who works
//     it. The shifts keep their holder.
//
// The person is told nothing of any of it, whether or not tx has yet
// marked them inactive.
//
// It takes the package's lock order: the organisation's lock, then, for
// each listing, read unlocked, its shift's and then the listing's. Its
// errors carry no writes to keep: the caller rolls tx back.
//
// Call it before the UPDATE that marks the person inactive
// (people.SetActive), holding only the person's FOR NO KEY UPDATE lock
// (rbac.CheckNotLastOrgAdmin) meanwhile. persons has a BEFORE UPDATE
// trigger and a generated key column (staff_id_key), so Postgres locks the
// row of every UPDATE of it as FOR UPDATE does, which blocks the key-share
// lock that a notice's or a request's reference to the person takes. A
// trade action holding a listing this waits for, and telling the person
// something, would then deadlock with it.
func Deactivated(ctx context.Context, tx pgx.Tx, actorID, personID string, now time.Time) (Deactivation, error) {
	for _, id := range []string{actorID, personID} {
		if err := db.CheckID(id); err != nil {
			return Deactivation{}, fmt.Errorf("deactivated: %w", err)
		}
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return Deactivation{}, err
	}
	actor := audit.Person(actorID)
	var out Deactivation
	var err error
	if out.Withdrawn, err = withdrawAll(ctx, tx, actor, personID, now); err != nil {
		return Deactivation{}, err
	}
	if out.Cancelled, err = cancelHeld(ctx, tx, actor, personID, now); err != nil {
		return Deactivation{}, err
	}
	if out.Flagged, err = flagHeld(ctx, tx, actorID, personID, now); err != nil {
		return Deactivation{}, err
	}
	return out, nil
}

// withdrawAll withdraws person personID's live requests for actor at now,
// as requester_inactive, and returns how many it withdrew. The caller
// holds the organisation's lock.
func withdrawAll(ctx context.Context, tx pgx.Tx, actor audit.Actor, personID string, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT r.id::text, l.shift_id::text FROM trade_requests r JOIN listings l ON l.org_id = r.org_id AND l.id = r.listing_id
		WHERE r.requester_id = $1 AND r.state IN ('active', 'picked') ORDER BY r.created_at, r.id`, personID)
	if err != nil {
		return 0, fmt.Errorf("deactivated: requests: %w", err)
	}
	type live struct{ id, shiftID string }
	requests, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (live, error) {
		var x live
		err := row.Scan(&x.id, &x.shiftID)
		return x, err
	})
	if err != nil {
		return 0, fmt.Errorf("deactivated: requests: %w", err)
	}
	n := 0
	for _, x := range requests {
		// A listing's shift never changes, so the unlocked read names the
		// shift to lock first.
		s, err := roster.LockShift(ctx, tx, x.shiftID)
		if err != nil {
			return 0, err
		}
		r, err := GetRequest(ctx, tx, x.id)
		if err != nil {
			return 0, err
		}
		l, err := lock(ctx, tx, r.ListingID)
		if err != nil {
			return 0, err
		}
		// Every change to a listing's requests holds the listing's lock, so
		// this read sees the last one.
		if r, err = GetRequest(ctx, tx, x.id); err != nil {
			return 0, err
		}
		if !r.State.Live() {
			continue
		}
		if _, err := withdrawRequest(ctx, tx, actor, l, s, r, DeclinedInactive, now); err != nil {
			return 0, err
		}
		n++
	}
	return n, nil
}

// cancelHeld cancels the active listings of the shifts person personID
// holds for actor at now, as holder_inactive, and returns how many it
// cancelled. The caller holds the organisation's lock, which every change
// of a shift's holder takes, so the shifts found stay theirs.
func cancelHeld(ctx context.Context, tx pgx.Tx, actor audit.Actor, personID string, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT s.id::text FROM shifts s
		WHERE s.holder_id = $1 AND EXISTS (
		    SELECT 1 FROM listings l WHERE l.org_id = s.org_id AND l.shift_id = s.id AND l.state IN ('open', 'pending'))
		ORDER BY s.starts_at, s.id`, personID)
	if err != nil {
		return 0, fmt.Errorf("deactivated: listings: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("deactivated: listings: %w", err)
	}
	n := 0
	for _, id := range ids {
		s, err := roster.LockShift(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if !isHolder(s, personID) {
			continue
		}
		// The holder is leaving, and is told nothing of it.
		cancelled, err := cancelActive(ctx, tx, actor, s, DeclinedHolderInactive, now, personID)
		if err != nil {
			return 0, err
		}
		if cancelled {
			n++
		}
	}
	return n, nil
}

// flagHeld tells the Roster Managers of each shift person personID holds
// that starts after now that its holder was deactivated (KindShiftFlagged),
// and returns how many shifts it flagged: those of which someone was told.
// The nearest Roster Managers of the shift's unit are told, found as
// approvers are (Route), from the holders of roster.manage, the person and
// actorID, who deactivates them and is told nothing, left out.
func flagHeld(ctx context.Context, tx pgx.Tx, actorID, personID string, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `SELECT id::text, unit_id::text FROM shifts WHERE holder_id = $1 AND starts_at > $2
		ORDER BY starts_at, id`, personID, now)
	if err != nil {
		return 0, fmt.Errorf("deactivated: shifts: %w", err)
	}
	type held struct{ id, unitID string }
	shifts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (held, error) {
		var h held
		err := row.Scan(&h.id, &h.unitID)
		return h, err
	})
	if err != nil {
		return 0, fmt.Errorf("deactivated: shifts: %w", err)
	}
	if len(shifts) == 0 {
		return 0, nil
	}
	flagged := 0
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return 0, err
	}
	managers := map[string][]string{} // unit → its nearest Roster Managers
	for _, s := range shifts {
		unit := strings.ToLower(s.unitID)
		to, ok := managers[unit]
		if !ok {
			if to, err = routeBy(ctx, tx, tree, rbac.ManageRoster, unit, personID, actorID); err != nil {
				return 0, err
			}
			managers[unit] = to
		}
		told, err := notice.About(ctx, tx, notice.KindShiftFlagged, s.id, to)
		if err != nil {
			return 0, err
		}
		if told > 0 {
			flagged++
		}
	}
	return flagged, nil
}
