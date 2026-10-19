package trade

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// QueueKey is where a listing sorts in an approver's queue: by its shift's
// start, then its ID (AC-72). A page of the queue starts after one.
type QueueKey struct {
	StartsAt  time.Time
	ListingID string
}

// Queued is a listing of an approver's queue as the queue shows it (AC-18,
// AC-72): its shift, with the holder's name; for a release, the picked
// requester, when there is one; and how many live requests it has.
type Queued struct {
	Listing  Listing
	Shift    roster.Listed
	Picked   *people.Person
	Requests int
	// key is where the read that ordered the page put it.
	key QueueKey
}

// Key returns where q sorts in the queue: where the read that ordered its
// page put it, so the next page starts after it even if its shift has
// moved since.
func (q Queued) Key() QueueKey { return q.key }

// maxQueueChunk bounds how many candidates QueuePage reads in one
// statement.
const maxQueueChunk = 800

// QueuePage returns up to limit of the listings awaiting a decision that
// are routed to approver approverID, after key after (nil for the first
// page), soonest shift first, then by listing ID, and whether more follow
// (AC-18's approvals queue, AC-33, AC-34, AC-72). A listing is routed as
// Approve routes its decision: a pending release whose routing, leaving
// out its holder and its picked requester, reaches the approver; and an
// open vacancy with an active request whose routing, leaving out that
// request's requester, does. Only listings of published rosters are
// queued, as only those can be decided.
//
// It reads only the listings of units at or under one where the approver
// holds trade.approve (approverUnits), in chunks that double from limit+1
// until the page is full, so its reads grow with the page, not with the
// organisation's queue. A page starts after a key, not at an offset: a
// listing decided between pages moves no other, and one that joins the
// queue after the key comes in a later page, so none is repeated or
// skipped. It reads without locking. A limit below 1 returns nothing; an
// approver or listing ID that is not a UUID returns an error wrapping
// db.ErrNotFound.
func QueuePage(ctx context.Context, tx pgx.Tx, approverID string, after *QueueKey, limit int) ([]Queued, bool, error) {
	if err := db.CheckID(approverID); err != nil {
		return nil, false, fmt.Errorf("queue: %w", err)
	}
	if after != nil {
		if err := db.CheckID(after.ListingID); err != nil {
			return nil, false, fmt.Errorf("queue: after: %w", err)
		}
	}
	if limit < 1 {
		return nil, false, nil
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	holders, err := rbac.HoldersOf(ctx, tx, rbac.ApproveTrade)
	if err != nil {
		return nil, false, err
	}
	units, err := approverUnits(tree, holders, approverID)
	if err != nil || len(units) == 0 {
		return nil, false, err
	}
	var routed []candidate
	for chunk, at := limit+1, after; ; chunk = min(chunk*2, maxQueueChunk) {
		read, err := candidatesAfter(ctx, tx, units, at, chunk)
		if err != nil {
			return nil, false, err
		}
		for _, d := range read {
			ok, err := d.routedTo(tree, holders, approverID)
			if err != nil {
				return nil, false, err
			}
			if ok {
				routed = append(routed, d)
			}
			if len(routed) > limit {
				break
			}
		}
		if len(routed) > limit || len(read) < chunk {
			break
		}
		last := read[len(read)-1]
		at = &QueueKey{StartsAt: last.startsAt, ListingID: last.l.ID}
	}
	more := len(routed) > limit
	routed = routed[:min(len(routed), limit)]
	out, err := queued(ctx, tx, routed)
	if err != nil {
		return nil, false, err
	}
	if len(out) == 0 && more {
		// Every listing of the page lost its shift between the reads: the
		// page starts after them instead, as an empty page cannot say
		// where the next one starts.
		last := routed[len(routed)-1]
		return QueuePage(ctx, tx, approverID, &QueueKey{StartsAt: last.startsAt, ListingID: last.l.ID}, limit)
	}
	return out, more, nil
}

// approverUnits returns the units a decision may be routed from to
// approverID (Route): those at or under a unit where they hold
// trade.approve, as Org Admin or not. An assignment at a unit the tree
// does not hold, such as one made after it was read, covers nothing.
func approverUnits(tree *org.Tree, holders []rbac.Holder, approverID string) ([]string, error) {
	var at []string
	for _, h := range holders {
		if strings.EqualFold(h.PersonID, approverID) {
			at = append(at, strings.ToLower(h.UnitID))
		}
	}
	var out []string
	for _, u := range tree.Units() {
		for _, a := range at {
			in, err := tree.Contains(a, u.ID)
			if errors.Is(err, org.ErrUnknownUnit) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if in {
				out = append(out, u.ID)
				break
			}
		}
	}
	return out, nil
}

// candidate is a listing awaiting a decision, with what routing it needs.
type candidate struct {
	l              Listing
	startsAt       time.Time
	unitID, holder string
	// takers is the picked requester of a release, or the requester of
	// each active request of a vacancy.
	takers []string
}

// routedTo reports whether d's decision is routed to approverID.
func (d candidate) routedTo(tree *org.Tree, holders []rbac.Holder, approverID string) (bool, error) {
	takers := d.takers
	if len(takers) == 0 {
		takers = []string{""} // a pending release whose pick is gone: routed as no one's
	}
	for _, taker := range takers {
		to, err := Route(tree, holders, d.unitID, d.holder, taker)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(to, func(id string) bool { return strings.EqualFold(id, approverID) }) {
			return true, nil
		}
	}
	return false, nil
}

// candidatesAfter returns up to limit listings awaiting a decision of
// shifts of units, in published rosters, after key after (nil for the
// first), in the queue's order. It finds the shifts through the listings
// awaiting a decision (listings_active), whose shifts it then reads by ID,
// so it grows with the organisation's active listings, not with the shifts
// or listings kept; a shift has one active listing at most
// (listings_one_active), so l is the one found.
func candidatesAfter(ctx context.Context, tx pgx.Tx, units []string, after *QueueKey, limit int) ([]candidate, error) {
	var at *time.Time
	var id *string
	if after != nil {
		at, id = &after.StartsAt, &after.ListingID
	}
	rows, err := tx.Query(ctx, `
		SELECT l.id::text, l.shift_id::text, l.kind, l.listed_by::text, coalesce(l.on_top, 0), coalesce(l.reason, ''), l.state,
		       coalesce(l.picked_request_id::text, ''), l.created_at,
		       s.starts_at, s.unit_id::text, coalesce(s.holder_id::text, ''),
		       CASE WHEN l.kind = 'vacancy' THEN ARRAY(
		           SELECT q.requester_id::text FROM trade_requests q
		           WHERE q.org_id = l.org_id AND q.listing_id = l.id AND q.state = 'active' ORDER BY q.created_at, q.id)
		       ELSE ARRAY(
		           SELECT r.requester_id::text FROM trade_requests r WHERE r.org_id = l.org_id AND r.id = l.picked_request_id)
		       END
		FROM shifts s
		JOIN listings l ON l.org_id = s.org_id AND l.shift_id = s.id AND l.state IN ('open', 'pending')
		JOIN rosters ro ON ro.org_id = s.org_id AND ro.id = s.roster_id AND ro.status = 'published'
		WHERE s.id = ANY (ARRAY(
		          SELECT d.shift_id FROM listings d
		          WHERE d.state = 'pending' OR (d.state = 'open' AND d.kind = 'vacancy' AND EXISTS (
		              SELECT 1 FROM trade_requests q WHERE q.org_id = d.org_id AND q.listing_id = d.id AND q.state = 'active'))))
		  AND s.unit_id = ANY ($1::uuid[])
		  AND ($2::timestamptz IS NULL OR (s.starts_at, l.id) > ($2::timestamptz, $3::uuid))
		ORDER BY s.starts_at, l.id
		LIMIT $4`, units, at, id, limit)
	if err != nil {
		return nil, fmt.Errorf("queue: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
		var d candidate
		err := row.Scan(&d.l.ID, &d.l.ShiftID, &d.l.Kind, &d.l.ListedBy, &d.l.OnTop, &d.l.Reason, &d.l.State,
			&d.l.PickedRequestID, &d.l.CreatedAt, &d.startsAt, &d.unitID, &d.holder, &d.takers)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("queue: %w", err)
	}
	return list, nil
}

// queued returns routed as the queue shows them, reading their shifts,
// live requests and picked requesters at once: three statements for any
// page (queuedOf).
func queued(ctx context.Context, tx pgx.Tx, routed []candidate) ([]Queued, error) {
	if len(routed) == 0 {
		return nil, nil
	}
	var shiftIDs, listingIDs, pickedIDs []string
	for _, d := range routed {
		shiftIDs, listingIDs = append(shiftIDs, d.l.ShiftID), append(listingIDs, d.l.ID)
		if d.l.Kind == KindRelease && len(d.takers) > 0 {
			pickedIDs = append(pickedIDs, d.takers[0])
		}
	}
	listed, err := roster.ListedIn(ctx, tx, shiftIDs)
	if err != nil {
		return nil, err
	}
	shifts := make(map[string]roster.Listed, len(listed))
	for _, s := range listed {
		shifts[strings.ToLower(s.ID)] = s
	}
	live, err := liveCounts(ctx, tx, listingIDs)
	if err != nil {
		return nil, err
	}
	picked, err := people.ByIDs(ctx, tx, pickedIDs)
	if err != nil {
		return nil, err
	}
	persons := make(map[string]people.Person, len(picked))
	for _, p := range picked {
		persons[strings.ToLower(p.ID)] = p
	}
	return queuedOf(routed, shifts, live, persons), nil
}

// queuedOf returns routed as the queue shows them, given their shifts, live
// request counts and picked requesters, keyed by lower-case ID, each keyed
// where routed's read ordered it. A listing whose shift is not among
// shifts, as when it went between the reads, is left out.
func queuedOf(routed []candidate, shifts map[string]roster.Listed, live map[string]int, persons map[string]people.Person) []Queued {
	out := make([]Queued, 0, len(routed))
	for _, d := range routed {
		s, ok := shifts[strings.ToLower(d.l.ShiftID)]
		if !ok {
			continue
		}
		q := Queued{Listing: d.l, Shift: s, Requests: live[strings.ToLower(d.l.ID)],
			key: QueueKey{StartsAt: d.startsAt, ListingID: d.l.ID}}
		if d.l.Kind == KindRelease && len(d.takers) > 0 {
			if p, ok := persons[strings.ToLower(d.takers[0])]; ok {
				q.Picked = &p
			}
		}
		out = append(out, q)
	}
	return out
}
