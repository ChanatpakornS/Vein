package trade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Offered is a listing as Open for me shows it to one person (AC-20,
// AC-25): the listing, its shift, the rules' results for the person taking
// it, whether they have a live request for it, and why they may not ask
// for it whatever the rules say. Listing carries the holder's reason,
// which is not the person's to read: a caller that shows Offered leaves it
// out.
type Offered struct {
	Listing Listing
	Shift   roster.Listed
	// Checked says the rules ran (OpenFor); OpenUnchecked leaves Report
	// empty.
	Checked bool
	// Report is every result, both sides; the holder's passing results
	// describe the holder's schedule.
	Report rules.Report
	// Requested says the person has a live request for the listing.
	Requested bool
	// Refused is the refusal MakeRequest would give before the rules run
	// (RequestRefused), such as ErrRejectedBefore or ErrAlreadyRequested;
	// nil when the rules decide.
	Refused error
}

// CanRequest reports whether the person may request the listing now: the
// rules ran, nothing refuses them before the rules, and no check blocks
// them (AC-25, AC-28).
func (o Offered) CanRequest() bool { return o.Checked && o.Refused == nil && o.Report.CanRequest() }

// OpenFor returns the open listings of shifts dated from from to to, both
// YYYY-MM-DD and inclusive, that person personID may see in Open for me at
// now (AC-20, AC-25, decision D15): of their track, not their own, in a
// published roster, whose unit is inside the nearest trading boundary of
// one of their units (InReach); eligible or not, each with their results,
// by start, then shift ID. A pending listing is not shown. Each is refused
// as Preview refuses it (refusal). One rules.Checker serves them all,
// reading the person's schedule once, and the shifts, their holders and
// the holders' trades at once (checker.prepareOpen), so the statements it
// runs do not grow with the listings (AC-59). Dates are checked as
// roster.CheckRange checks them; a person ID that is not a UUID, or of no
// one, returns an error wrapping db.ErrNotFound. It reads without locking.
func OpenFor(ctx context.Context, tx pgx.Tx, personID, from, to string, now time.Time) ([]Offered, error) {
	return openFor(ctx, tx, personID, from, to, now, true)
}

// OpenUnchecked returns what OpenFor does without running the rules: each
// Offered has an empty Report, and CanRequest false. It is Open for me for
// someone who may not trade, who can request nothing (AC-25).
func OpenUnchecked(ctx context.Context, tx pgx.Tx, personID, from, to string, now time.Time) ([]Offered, error) {
	return openFor(ctx, tx, personID, from, to, now, false)
}

// openFor is OpenFor, running the rules only if check is set.
func openFor(ctx context.Context, tx pgx.Tx, personID, from, to string, now time.Time, check bool) ([]Offered, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, fmt.Errorf("open shifts: person: %w", err)
	}
	if err := roster.CheckRange(from, to); err != nil {
		return nil, fmt.Errorf("open shifts: %w", err)
	}
	me, err := people.Get(ctx, tx, personID)
	if err != nil {
		return nil, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	tree := c.rules.Tree()
	reach := boundaryCache{ReachTree: tree, nearest: map[string]string{}}
	var units []string
	for _, u := range tree.Units() {
		in, err := InReach(reach, me.UnitIDs(), u.ID)
		if err != nil {
			return nil, err
		}
		if in {
			units = append(units, u.ID)
		}
	}
	if len(units) == 0 {
		return nil, nil
	}
	// The shifts are found through their units' rosters of the months
	// the range covers, so the read does not grow with the months of
	// rosters kept (AC-59).
	rows, err := tx.Query(ctx, `
		SELECT `+listingColumns+` FROM listings
		WHERE state = 'open' AND shift_id IN (
		    SELECT s.id FROM rosters ro
		    JOIN shifts s ON s.org_id = ro.org_id AND s.roster_id = ro.id
		    WHERE ro.unit_id = ANY ($5::uuid[]) AND ro.status = 'published'
		      AND ro.month BETWEEN date_trunc('month', $3::date)::date AND $4::date
		      AND s.shift_date BETWEEN $3::date AND $4::date AND s.track_id = $1 AND s.holder_id IS DISTINCT FROM $2)`,
		me.TrackID, personID, from, to, units)
	if err != nil {
		return nil, fmt.Errorf("open shifts: %w", err)
	}
	listings, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return nil, fmt.Errorf("open shifts: %w", err)
	}
	if len(listings) == 0 {
		return nil, nil
	}
	byShift := make(map[string]Listing, len(listings))
	ids := make([]string, 0, len(listings))
	for _, l := range listings {
		byShift[strings.ToLower(l.ShiftID)] = l
		ids = append(ids, l.ShiftID)
	}
	shifts, err := roster.ListedIn(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	var reached []roster.Listed
	for _, s := range shifts {
		in, err := InReach(reach, me.UnitIDs(), s.UnitID)
		if err != nil {
			return nil, err
		}
		if in {
			reached = append(reached, s)
		}
	}
	if len(reached) == 0 {
		return nil, nil
	}
	ls, err := listingsOf(reached, byShift)
	if err != nil {
		return nil, err
	}
	listingIDs := make([]string, 0, len(ls))
	for _, l := range ls {
		listingIDs = append(listingIDs, l.ID)
	}
	mine, err := askedFor(ctx, tx, personID, listingIDs)
	if err != nil {
		return nil, err
	}
	if check {
		if err := c.prepareOpen(ctx, personID, reached); err != nil {
			return nil, err
		}
	}
	out := make([]Offered, 0, len(reached))
	for i, s := range reached {
		l := ls[i]
		a := mine[strings.ToLower(l.ID)]
		o := Offered{Listing: l, Shift: s, Checked: check, Requested: a.live,
			Refused: refusal(l, s.Shift, me, c.rules.CutoffHours(), now, a)}
		if check {
			// An open listing is in neither side's trade count nor any
			// pending take, so checking it as no listing ("") gives what
			// Preview gives, from counts read once per person and month.
			if o.Report, err = c.check(ctx, s.Shift, personID, ""); err != nil {
				return nil, err
			}
		}
		out = append(out, o)
	}
	return out, nil
}

// listingsOf returns the listing of each of shifts, in their order, from
// byShift, keyed by lower-cased shift ID; a shift with none is an error
// naming it.
func listingsOf(shifts []roster.Listed, byShift map[string]Listing) ([]Listing, error) {
	out := make([]Listing, 0, len(shifts))
	for _, s := range shifts {
		l, ok := byShift[strings.ToLower(s.ID)]
		if !ok {
			return nil, fmt.Errorf("open shifts: no listing for shift %s", s.ID)
		}
		out = append(out, l)
	}
	return out, nil
}

// boundaryCache is a ReachTree that looks up each unit's nearest boundary
// once.
type boundaryCache struct {
	ReachTree
	nearest map[string]string
}

// NearestBoundary returns the tree's answer for id, read once.
func (b boundaryCache) NearestBoundary(id string) (string, error) {
	if n, ok := b.nearest[id]; ok {
		return n, nil
	}
	n, err := b.ReachTree.NearestBoundary(id)
	if err != nil {
		return "", err
	}
	b.nearest[id] = n
	return n, nil
}

// ReachTree is what InReach reads of the unit tree.
type ReachTree interface {
	NearestBoundary(id string) (string, error)
	Contains(ancestorID, id string) (bool, error)
}

// InReach reports whether unit unitID is inside the nearest trading
// boundary of one of units (AC-22 check 1): where a person sees a shift's
// listing, eligible or not (AC-25). A unit the tree does not know
// (org.ErrUnknownUnit) is out of reach; any other error from tree is
// returned.
func InReach(tree ReachTree, units []string, unitID string) (bool, error) {
	for _, u := range units {
		b, err := tree.NearestBoundary(u)
		if errors.Is(err, org.ErrUnknownUnit) {
			continue
		}
		if err != nil {
			return false, err
		}
		in, err := tree.Contains(b, unitID)
		if err != nil && !errors.Is(err, org.ErrUnknownUnit) {
			return false, err
		}
		if in {
			return true, nil
		}
	}
	return false, nil
}

// askedFor returns, by lower-cased listing ID, what person personID has
// asked for each of listingIDs that they have asked for at all.
func askedFor(ctx context.Context, tx pgx.Tx, personID string, listingIDs []string) (map[string]asked, error) {
	rows, err := tx.Query(ctx, `
		SELECT listing_id::text, bool_or(state = 'rejected'), bool_or(state IN ('active', 'picked'))
		FROM trade_requests WHERE requester_id = $1 AND listing_id = ANY ($2::uuid[])
		GROUP BY listing_id`, personID, listingIDs)
	if err != nil {
		return nil, fmt.Errorf("asked for: %w", err)
	}
	out := map[string]asked{}
	var id string
	var a asked
	if _, err := pgx.ForEachRow(rows, []any{&id, &a.rejected, &a.live}, func() error {
		out[strings.ToLower(id)] = a
		return nil
	}); err != nil {
		return nil, fmt.Errorf("asked for: %w", err)
	}
	return out, nil
}
