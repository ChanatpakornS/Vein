package rules

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// Lookaround is how far either side of a shift Check reads a schedule: more
// than the longest run of days Days allows, the 168-hour window, and the
// shift's whole month (D9).
const Lookaround = 64 * 24 * time.Hour

// ErrOwnShift reports a taker who already holds the shift.
var ErrOwnShift = errors.New("the person already holds the shift")

// Request is one trade to check: TakerID taking shift ShiftID, of a
// published roster, from its holder, or a vacancy.
type Request struct {
	ShiftID, TakerID string
	// TakerTrades and HolderTrades are the trades each gave or took,
	// approved or pending, in the calendar month the shift starts in, in
	// the organisation's zone, before this one (AC-45). Trading counts
	// them; the rules only compare.
	TakerTrades, HolderTrades int
	// Now is when the check runs. It must not be zero.
	Now time.Time
}

// Check runs the rules for req in the organisation tx is scoped to
// (AC-41, AC-42, D14): it reads the unit tree, the time zone and the
// cutoff, the shift, the taker and the holder, each one's settings for the
// trade (ForParty: the stricter of the shift's unit and their home unit,
// AC-43) and the taker's schedule of published shifts in every unit within
// Lookaround of the shift, and evaluates them. Each check fails only where
// the trade adds to it (Evaluate, D8).
//
// A zero Now returns ErrInvalidInput, and a TakerID that is empty or not a
// UUID an error wrapping db.ErrNotFound, before anything is read. A shift
// of a Draft, and a shift or person of another organisation, return an
// error wrapping db.ErrNotFound; a taker who holds the shift, ErrOwnShift.
// A vacancy has no holder, so it has no holder results and is never the
// taker's own shift. Errors of Resolve (ErrUnknownProfile,
// ErrInvalidSetting) and of Evaluate (ErrInvalidSetting) are returned
// wrapped. Check only reads, so it takes no lock.
//
// Check does not read whether the taker or the holder is active: the
// caller, trading (Plan 8), refuses a trade by or with a person who is not.
func Check(ctx context.Context, tx pgx.Tx, req Request) (Report, error) {
	if req.Now.IsZero() {
		return Report{}, fmt.Errorf("check: now is zero: %w", ErrInvalidInput)
	}
	if err := db.CheckID(req.TakerID); err != nil {
		return Report{}, fmt.Errorf("check: taker: %w", err)
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	o, err := org.Get(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return Report{}, err
	}
	settings, err := org.GetSettings(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	s, err := roster.GetScheduled(ctx, tx, req.ShiftID)
	if err != nil {
		return Report{}, err
	}
	if s.HolderID != "" && strings.EqualFold(s.HolderID, req.TakerID) {
		return Report{}, ErrOwnShift
	}
	taker, err := party(ctx, tx, tree, req.TakerID, s.UnitID, req.TakerTrades)
	if err != nil {
		return Report{}, fmt.Errorf("taker: %w", err)
	}
	busy, err := roster.ScheduleOf(ctx, tx, req.TakerID, s.StartsAt.Add(-Lookaround), s.EndsAt.Add(Lookaround))
	if err != nil {
		return Report{}, err
	}
	for _, b := range busy {
		taker.Schedule = append(taker.Schedule, shiftOf(b))
	}
	in := Input{Tree: tree, Shift: shiftOf(s), Taker: taker, Now: req.Now, CutoffHours: settings.TradeCutoffHours, Zone: loc}
	if s.HolderID != "" {
		holder, err := party(ctx, tx, tree, s.HolderID, s.UnitID, req.HolderTrades)
		if err != nil {
			return Report{}, fmt.Errorf("holder: %w", err)
		}
		in.Holder = &holder
	}
	return Evaluate(in)
}

// shiftOf returns the part of s the rules need. The quotas and Days take
// its day and month from Start, in the organisation's zone, not from its
// stored date: Start is the instant the other rules measure, and the
// taker's schedule will hold shifts of trades (Plan 8) that carry no roster
// date. The two agree, because roster.Build works Start out from the date
// in that zone, and no code changes an organisation's time_zone once it is
// created (org.Insert takes the column's default; org.UpdateSettings
// writes only the cutoff and the language). A feature that lets the zone
// change must decide which of the two is authoritative.
func shiftOf(s roster.Scheduled) Shift {
	return Shift{ID: s.ID, UnitID: s.UnitID, TrackID: s.TrackID, MinRankLevel: s.MinRankLevel, Code: s.Code,
		Start: s.StartsAt, End: s.EndsAt}
}

// party reads person personID, a party to a trade of a shift of unit
// shiftUnitID, with their settings for it and trades before it.
//
// A person always has a home unit, so party does not guard against an
// empty p.HomeUnitID: migration 0004's persons_home_required refuses, at
// commit, a person added without a home membership and a change or delete
// that leaves one without, and memberships_unit_fk keeps a unit with
// members from being deleted.
func party(ctx context.Context, tx pgx.Tx, tree *org.Tree, personID, shiftUnitID string, trades int) (Party, error) {
	p, err := people.Get(ctx, tx, personID)
	if err != nil {
		return Party{}, err
	}
	profile, err := TrackProfile(ctx, tx, p.TrackID)
	if err != nil {
		return Party{}, err
	}
	rows, err := Rows(ctx, tx, p.TrackID)
	if err != nil {
		return Party{}, err
	}
	settings, err := ForParty(tree, profile, rows, shiftUnitID, p.HomeUnitID)
	if err != nil {
		return Party{}, err
	}
	return Party{Person: eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: p.UnitIDs()},
		Trades: trades, Settings: settings}, nil
}
