package rules

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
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

// margin is how much more than a check needs a Checker reads of a
// schedule it has not read yet, so that checks of the shifts of the days
// around find it read (AC-59).
const margin = 31 * 24 * time.Hour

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
	// Adds are the published shifts the taker takes in trades still
	// pending (D9, AC-45): they count in the taker's schedule as if the
	// taker held them. Trading lists them; the traded shift itself, and a
	// shift the taker holds, count once.
	Adds []string
	// Now is when the check runs. It must not be zero.
	Now time.Time
}

// Checker checks trades in the organisation one transaction is scoped to,
// reading once what its checks share: the unit tree, the time zone and the
// cutoff, each person, each track's rules, each shift, and each taker's
// published schedule (AC-59). It sees what the transaction saw when it
// first read each, so it serves one request's work, not a session's, and
// its reads are valid only until the transaction first writes: call Reset
// after a write before checking again.
type Checker struct {
	tx     pgx.Tx
	tree   *org.Tree
	loc    *time.Location
	cutoff int

	persons   map[string]people.Person
	tracks    map[string]trackRules
	shifts    map[string]roster.Scheduled
	schedules map[string]schedule
}

// trackRules are one track's defaults and the rows set for it.
type trackRules struct {
	profile Profile
	rows    []Row
}

// schedule is the part of a person's published schedule a Checker has
// read: every shift of theirs that shares a moment with [from, to).
type schedule struct {
	from, to time.Time
	shifts   []roster.Scheduled
}

// NewChecker returns a Checker for the organisation tx is scoped to, with
// its unit tree, time zone and trade cutoff read.
func NewChecker(ctx context.Context, tx pgx.Tx) (*Checker, error) {
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return nil, err
	}
	o, err := org.Get(ctx, tx)
	if err != nil {
		return nil, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return nil, err
	}
	settings, err := org.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &Checker{tx: tx, tree: tree, loc: loc, cutoff: settings.TradeCutoffHours,
		persons: map[string]people.Person{}, tracks: map[string]trackRules{}, shifts: map[string]roster.Scheduled{},
		schedules: map[string]schedule{}}, nil
}

// Reset forgets the shifts, schedules, persons and track rules the
// Checker has read, so that its next check reads what the transaction has
// written since. It keeps the unit tree, the time zone and the cutoff,
// which trading does not write.
func (c *Checker) Reset() {
	clear(c.persons)
	clear(c.tracks)
	clear(c.shifts)
	clear(c.schedules)
}

// Tree returns the unit tree the Checker read.
func (c *Checker) Tree() *org.Tree { return c.tree }

// Zone returns the organisation's time zone.
func (c *Checker) Zone() *time.Location { return c.loc }

// CutoffHours returns the organisation's trade cutoff (AC-08).
func (c *Checker) CutoffHours() int { return c.cutoff }

// Check runs the rules for req in the organisation tx is scoped to (AC-41,
// AC-42, D14), with a Checker of its own. See Checker.Check.
func Check(ctx context.Context, tx pgx.Tx, req Request) (Report, error) {
	if err := req.valid(); err != nil {
		return Report{}, err
	}
	c, err := NewChecker(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	return c.Check(ctx, req)
}

// valid refuses a zero Now with ErrInvalidInput, and a TakerID that is
// empty or not a UUID with an error wrapping db.ErrNotFound.
func (req Request) valid() error {
	if req.Now.IsZero() {
		return fmt.Errorf("check: now is zero: %w", ErrInvalidInput)
	}
	if err := db.CheckID(req.TakerID); err != nil {
		return fmt.Errorf("check: taker: %w", err)
	}
	return nil
}

// Check runs the rules for req (AC-41, AC-42, D14): it reads the shift,
// the taker and the holder, each one's settings for the trade (ForParty:
// the stricter of the shift's unit and their home unit, AC-43) and the
// taker's schedule of published shifts in every unit within Lookaround of
// the shift, with req.Adds, and evaluates them. Each check fails only
// where the trade adds to it (Evaluate, D8).
//
// A zero Now returns ErrInvalidInput, and a TakerID that is empty or not a
// UUID an error wrapping db.ErrNotFound, before anything is read. A shift
// of a Draft, a shift or person of another organisation, and a shift of
// Adds that is any of these, return an error wrapping db.ErrNotFound; a
// taker who holds the shift, ErrOwnShift. A vacancy has no holder, so it
// has no holder results and is never the taker's own shift. Errors of
// Resolve (ErrUnknownProfile, ErrInvalidSetting) and of Evaluate
// (ErrInvalidSetting) are returned wrapped. Check only reads, so it takes
// no lock.
//
// Check does not read whether the taker or the holder is active: the
// caller, trading, refuses a trade by or with a person who is not.
func (c *Checker) Check(ctx context.Context, req Request) (Report, error) {
	if err := req.valid(); err != nil {
		return Report{}, err
	}
	s, err := c.shift(ctx, req.ShiftID)
	if err != nil {
		return Report{}, err
	}
	if s.HolderID != "" && strings.EqualFold(s.HolderID, req.TakerID) {
		return Report{}, ErrOwnShift
	}
	taker, err := c.party(ctx, req.TakerID, s.UnitID, req.TakerTrades)
	if err != nil {
		return Report{}, fmt.Errorf("taker: %w", err)
	}
	busy, err := c.scheduleOf(ctx, req.TakerID, s.StartsAt.Add(-Lookaround), s.EndsAt.Add(Lookaround))
	if err != nil {
		return Report{}, err
	}
	for _, b := range busy {
		taker.Schedule = append(taker.Schedule, shiftOf(b))
	}
	added := map[string]bool{}
	for _, id := range req.Adds {
		a, err := c.shift(ctx, id)
		if err != nil {
			return Report{}, fmt.Errorf("pending trade: %w", err)
		}
		if !strings.EqualFold(a.HolderID, req.TakerID) && !added[a.ID] {
			added[a.ID] = true
			taker.Schedule = append(taker.Schedule, shiftOf(a))
		}
	}
	in := Input{Tree: c.tree, Shift: shiftOf(s), Taker: taker, Now: req.Now, CutoffHours: c.cutoff, Zone: c.loc}
	if s.HolderID != "" {
		holder, err := c.party(ctx, s.HolderID, s.UnitID, req.HolderTrades)
		if err != nil {
			return Report{}, fmt.Errorf("holder: %w", err)
		}
		in.Holder = &holder
	}
	return Evaluate(in)
}

// shift returns published shift id, read once.
func (c *Checker) shift(ctx context.Context, id string) (roster.Scheduled, error) {
	key := strings.ToLower(id)
	if s, ok := c.shifts[key]; ok {
		return s, nil
	}
	s, err := roster.GetScheduled(ctx, c.tx, id)
	if err != nil {
		return roster.Scheduled{}, err
	}
	c.shifts[key] = s
	return s, nil
}

// scheduleOf returns the shifts of published rosters person personID holds
// that share a moment with [from, to), as roster.ScheduleOf does, from what
// the Checker has read: when it has not read all of [from, to) yet, it
// reads that, with the part it has, and margin either side.
func (c *Checker) scheduleOf(ctx context.Context, personID string, from, to time.Time) ([]roster.Scheduled, error) {
	key := strings.ToLower(personID)
	have, ok := c.schedules[key]
	if !ok || from.Before(have.from) || to.After(have.to) {
		lo, hi := from.Add(-margin), to.Add(margin)
		if ok {
			lo, hi = earlier(lo, have.from), later(hi, have.to)
		}
		shifts, err := roster.ScheduleOf(ctx, c.tx, personID, lo, hi)
		if err != nil {
			return nil, err
		}
		have = schedule{from: lo, to: hi, shifts: shifts}
		c.schedules[key] = have
	}
	var out []roster.Scheduled
	for _, s := range have.shifts {
		if s.StartsAt.Before(to) && s.EndsAt.After(from) {
			out = append(out, s)
		}
	}
	return out, nil
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Preload reads person personID's published schedule for [from, to), with
// Lookaround either side, so that the checks of every shift starting in
// it, such as a month of open shifts (AC-59), read it once.
func (c *Checker) Preload(ctx context.Context, personID string, from, to time.Time) error {
	return c.PreloadSchedules(ctx, []string{personID}, from, to)
}

// PreloadSchedules reads, in one statement, the published schedules for
// [from, to), with Lookaround either side, of those of personIDs whose
// schedules the Checker has not read that far, so that the checks of many
// takers of the shifts starting in it, such as a listing's requesters
// (AC-74), read none again. An ID that is not a UUID returns an error
// wrapping db.ErrNotFound.
func (c *Checker) PreloadSchedules(ctx context.Context, personIDs []string, from, to time.Time) error {
	from, to = from.Add(-Lookaround), to.Add(Lookaround)
	lo, hi := from.Add(-margin), to.Add(margin)
	var want []string
	for _, id := range personIDs {
		if err := db.CheckID(id); err != nil {
			return fmt.Errorf("preload: person: %w", err)
		}
		key := strings.ToLower(id)
		have, ok := c.schedules[key]
		if (ok && !from.Before(have.from) && !to.After(have.to)) || slices.Contains(want, key) {
			continue
		}
		if ok {
			lo, hi = earlier(lo, have.from), later(hi, have.to)
		}
		want = append(want, key)
	}
	if len(want) == 0 {
		return nil
	}
	got, err := roster.SchedulesOf(ctx, c.tx, want, lo, hi)
	if err != nil {
		return err
	}
	for _, key := range want {
		c.schedules[key] = schedule{from: lo, to: hi, shifts: got[key]}
	}
	return nil
}

// PreloadShifts reads, in one statement, those of shifts ids the Checker
// has not read, so that checks of them read none again (AC-74). A shift
// that is not a published one of the organisation is left for its check to
// find missing; an ID that is not a UUID returns an error wrapping
// db.ErrNotFound.
func (c *Checker) PreloadShifts(ctx context.Context, ids []string) error {
	var want []string
	for _, id := range ids {
		if _, ok := c.shifts[strings.ToLower(id)]; !ok {
			want = append(want, id)
		}
	}
	if len(want) == 0 {
		return nil
	}
	got, err := roster.ScheduledIn(ctx, c.tx, want)
	if err != nil {
		return err
	}
	maps.Copy(c.shifts, got)
	return nil
}

// PreloadPeople reads, in one statement, those of people ids the Checker
// has not read, then the rules of each of their tracks it has not read, so
// that checks with them as taker or holder read none again (AC-74). An ID
// that is no one's is left for its check to find missing; one that is not
// a UUID returns an error wrapping db.ErrNotFound.
func (c *Checker) PreloadPeople(ctx context.Context, ids []string) error {
	var want []string
	for _, id := range ids {
		if _, ok := c.persons[strings.ToLower(id)]; !ok {
			want = append(want, id)
		}
	}
	if len(want) > 0 {
		list, err := people.ByIDs(ctx, c.tx, want)
		if err != nil {
			return err
		}
		for _, p := range list {
			c.persons[strings.ToLower(p.ID)] = p
		}
	}
	for _, id := range ids {
		if p, ok := c.persons[strings.ToLower(id)]; ok {
			if _, err := c.rulesOf(ctx, p.TrackID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Person returns person id as the Checker read them, reading them first if
// it has not: a caller that checks a taker also asks whether they are
// active, which Check does not. A person of another organisation, an
// unknown ID and one that is not a UUID return an error wrapping
// db.ErrNotFound.
func (c *Checker) Person(ctx context.Context, id string) (people.Person, error) {
	key := strings.ToLower(id)
	if p, ok := c.persons[key]; ok {
		return p, nil
	}
	p, err := people.Get(ctx, c.tx, id)
	if err != nil {
		return people.Person{}, err
	}
	c.persons[key] = p
	return p, nil
}

// shiftOf returns the part of s the rules need. The quotas and Days take
// its day and month from Start, in the organisation's zone, not from its
// stored date: Start is the instant the other rules measure, and the
// taker's schedule holds shifts of pending trades (Request.Adds) that are
// not on the taker's own rosters. The two agree, because roster.Build
// works Start out from the date in that zone, and no code changes an
// organisation's time_zone once it is created (org.Insert takes the
// column's default; org.UpdateSettings writes only the cutoff and the
// language). A feature that lets the zone change must decide which of the
// two is authoritative.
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
func (c *Checker) party(ctx context.Context, personID, shiftUnitID string, trades int) (Party, error) {
	p, err := c.Person(ctx, personID)
	if err != nil {
		return Party{}, err
	}
	tr, err := c.rulesOf(ctx, p.TrackID)
	if err != nil {
		return Party{}, err
	}
	settings, err := ForParty(c.tree, tr.profile, tr.rows, shiftUnitID, p.HomeUnitID)
	if err != nil {
		return Party{}, err
	}
	return Party{Person: eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: p.UnitIDs()},
		Trades: trades, Settings: settings}, nil
}

// rulesOf returns track trackID's defaults and rows, read once.
func (c *Checker) rulesOf(ctx context.Context, trackID string) (trackRules, error) {
	if tr, ok := c.tracks[trackID]; ok {
		return tr, nil
	}
	profile, err := TrackProfile(ctx, c.tx, trackID)
	if err != nil {
		return trackRules{}, err
	}
	rows, err := Rows(ctx, c.tx, trackID)
	if err != nil {
		return trackRules{}, err
	}
	tr := trackRules{profile: profile, rows: rows}
	c.tracks[trackID] = tr
	return tr, nil
}
