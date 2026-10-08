// Package eligibility decides whether a person may book a shift (AC-22,
// AC-23). It covers the structural checks: trading boundary, level, track
// and rank. Rule checks are added by the rule engine.
package eligibility

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// Check names one structural eligibility check.
type Check string

// The structural checks from AC-22.
const (
	CheckBoundary Check = "boundary" // shift unit is outside the person's nearest trading boundary
	CheckLevel    Check = "level"    // shift unit is above the person's unit in the tree
	CheckTrack    Check = "track"    // shift belongs to another profession track
	CheckRank     Check = "rank"     // person's rank is below the shift's minimum rank
)

// LowestRankLevel is the level of the lowest rank in every track.
const LowestRankLevel = 1

// Errors returned by Evaluate for input it cannot judge. A missing track or
// rank is a data error, never a failed check, so it cannot reach staff as a
// reason.
var (
	ErrNoMembership = errors.New("person has no unit membership")
	ErrNoTrack      = errors.New("no track")
	ErrInvalidRank  = errors.New("rank level below the lowest rank")
)

// Person is the part of a person that eligibility needs.
type Person struct {
	TrackID   string
	RankLevel int
	UnitIDs   []string // home unit first, then secondary memberships
}

// Shift is the part of a shift that eligibility needs.
type Shift struct {
	UnitID       string
	TrackID      string
	MinRankLevel int
}

// Failure is one failing check, with the limit it broke and the actual value.
type Failure struct {
	Check  Check
	UnitID string // membership the failure belongs to; empty for track and rank
	Limit  string
	Actual string
}

// Result is the outcome of Evaluate. Failures is empty when Allowed.
type Result struct {
	Allowed  bool
	Failures []Failure
}

// Evaluate applies AC-22 checks 1–3. Each membership is evaluated on its own
// and any membership that reaches the shift is enough (AC-23). When none
// does, every failing check of every membership is reported.
//
// Evaluate returns an error, and no Result, when the person has no
// membership, either side has no track, a rank level is below
// LowestRankLevel, or a unit is not in the tree. A nil tree has no units.
func Evaluate(tree *org.Tree, p Person, s Shift) (Result, error) {
	if err := validate(p, s); err != nil {
		return Result{}, err
	}
	shiftDepth, err := tree.Depth(s.UnitID)
	if err != nil {
		return Result{}, fmt.Errorf("shift unit: %w", err)
	}

	var failures []Failure
	switch {
	case p.TrackID != s.TrackID:
		failures = append(failures, Failure{Check: CheckTrack, Limit: s.TrackID, Actual: p.TrackID})
	case p.RankLevel < s.MinRankLevel:
		failures = append(failures, Failure{
			Check:  CheckRank,
			Limit:  strconv.Itoa(s.MinRankLevel),
			Actual: strconv.Itoa(p.RankLevel),
		})
	}

	// Every membership is checked, even after one reaches the shift, so an
	// unknown unit is an error wherever it sits in the list. A unit listed
	// twice is one membership and is checked once.
	var scope []Failure
	reached := false
	checked := make(map[string]bool, len(p.UnitIDs))
	for _, unitID := range p.UnitIDs {
		if checked[unitID] {
			continue
		}
		checked[unitID] = true
		fs, err := scopeFailures(tree, unitID, s.UnitID, shiftDepth)
		if err != nil {
			return Result{}, err
		}
		if len(fs) == 0 {
			reached = true
		}
		scope = append(scope, fs...)
	}
	if !reached {
		failures = append(failures, scope...)
	}

	return Result{Allowed: len(failures) == 0, Failures: failures}, nil
}

// validate rejects a person or shift that Evaluate cannot judge. Two blank
// tracks would otherwise match, and an unset minimum rank would admit every
// rank.
func validate(p Person, s Shift) error {
	if len(p.UnitIDs) == 0 {
		return ErrNoMembership
	}
	if p.TrackID == "" {
		return fmt.Errorf("person: %w", ErrNoTrack)
	}
	if s.TrackID == "" {
		return fmt.Errorf("shift: %w", ErrNoTrack)
	}
	if p.RankLevel < LowestRankLevel {
		return fmt.Errorf("person: %w: %d", ErrInvalidRank, p.RankLevel)
	}
	if s.MinRankLevel < LowestRankLevel {
		return fmt.Errorf("shift minimum: %w: %d", ErrInvalidRank, s.MinRankLevel)
	}
	return nil
}

// scopeFailures checks whether one membership's unit reaches the shift's unit.
func scopeFailures(tree *org.Tree, memberUnitID, shiftUnitID string, shiftDepth int) ([]Failure, error) {
	boundary, err := tree.NearestBoundary(memberUnitID)
	if err != nil {
		return nil, fmt.Errorf("membership unit: %w", err)
	}
	inside, err := tree.Contains(boundary, shiftUnitID)
	if err != nil {
		return nil, fmt.Errorf("membership unit: %w", err)
	}
	memberDepth, err := tree.Depth(memberUnitID)
	if err != nil {
		return nil, fmt.Errorf("membership unit: %w", err)
	}

	var fs []Failure
	if !inside {
		fs = append(fs, Failure{Check: CheckBoundary, UnitID: memberUnitID, Limit: boundary, Actual: shiftUnitID})
	}
	if shiftDepth < memberDepth {
		fs = append(fs, Failure{
			Check:  CheckLevel,
			UnitID: memberUnitID,
			Limit:  strconv.Itoa(memberDepth),
			Actual: strconv.Itoa(shiftDepth),
		})
	}
	return fs, nil
}
