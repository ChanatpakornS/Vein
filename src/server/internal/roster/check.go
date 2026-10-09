package roster

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// Errors returned by Build and FirstOverlap.
var (
	// ErrInactiveHolder reports a holder who is switched off.
	ErrInactiveHolder = errors.New("the person is not active")
	// ErrNotMember reports a holder who is not a member of the roster's
	// unit (AC-13).
	ErrNotMember = errors.New("the person is not a member of the roster's unit")
	// ErrWrongTrack reports a shift type of another track than its
	// holder's (AC-15).
	ErrWrongTrack = errors.New("the shift type is not of the person's track")
	// ErrTypeNotAtUnit reports a shift type of a unit that is not the
	// roster's unit or one of its ancestors (AC-04).
	ErrTypeNotAtUnit = errors.New("the shift type does not apply at the roster's unit")
	// ErrOverlap reports a shift that shares a moment with another shift
	// of its holder (AC-13).
	ErrOverlap = errors.New("the shift overlaps another shift of the person")
)

// Place is where a shift goes: the roster's unit and month, the unit tree,
// and the organisation's time zone.
type Place struct {
	Tree   *org.Tree
	UnitID string
	Month  Month
	Loc    *time.Location
}

// Build returns the shift holder p works on date, written YYYY-MM-DD, of
// type t at place pl, with minimum rank minRankID, or p's own rank when
// minRankID is empty (AC-15). Its track is t's, and its times are worked out
// in pl's time zone (AC-57). It refuses a date outside pl's month
// (ErrInvalidDate), a holder who is switched off (ErrInactiveHolder) or is
// not a member of pl's unit (ErrNotMember), a type of another track
// (ErrWrongTrack), and a type of a unit that is not pl's unit or one of its
// ancestors (ErrTypeNotAtUnit). A minimum rank of another track is the
// database's to refuse, with ErrRankNotInTrack. IDs compare in any case, as
// UUIDs do; a roster unit pl's tree does not have returns an error wrapping
// org.ErrUnknownUnit.
func Build(pl Place, date string, t shifttype.Type, p people.Person, minRankID string) (NewShift, error) {
	unitID := strings.ToLower(pl.UnitID)
	if _, ok := pl.Tree.Unit(unitID); !ok {
		return NewShift{}, fmt.Errorf("build shift: roster %w: %q", org.ErrUnknownUnit, pl.UnitID)
	}
	if _, err := pl.Month.Day(date); err != nil {
		return NewShift{}, err
	}
	if !p.Active {
		return NewShift{}, ErrInactiveHolder
	}
	member := func(id string) bool { return strings.EqualFold(id, unitID) }
	if !member(p.HomeUnitID) && !slices.ContainsFunc(p.SecondaryUnitIDs, member) {
		return NewShift{}, ErrNotMember
	}
	if !strings.EqualFold(t.TrackID, p.TrackID) {
		return NewShift{}, ErrWrongTrack
	}
	if t.UnitID != "" {
		// The roster's unit is in the tree, so an unknown unit is the type's.
		inside, err := pl.Tree.Contains(strings.ToLower(t.UnitID), unitID)
		if err != nil && !errors.Is(err, org.ErrUnknownUnit) {
			return NewShift{}, fmt.Errorf("build shift: %w", err)
		}
		if !inside {
			return NewShift{}, ErrTypeNotAtUnit
		}
	}
	start, end, err := Times(pl.Loc, date, t)
	if err != nil {
		return NewShift{}, err
	}
	if minRankID == "" {
		minRankID = p.RankID
	}
	return NewShift{Date: date, TypeID: t.ID, TrackID: t.TrackID, MinRankID: minRankID, HolderID: p.ID,
		StartsAt: start, EndsAt: end}, nil
}

// FirstOverlap returns the first of busy, other than the shift skipID
// names when it is not empty, that holder s.HolderID holds and that shares
// a moment with s. IDs compare in any case, as UUIDs do.
func FirstOverlap(busy []Shift, s NewShift, skipID string) (Shift, bool) {
	for _, b := range busy {
		if (skipID == "" || !strings.EqualFold(b.ID, skipID)) && strings.EqualFold(b.HolderID, s.HolderID) &&
			Overlap(b.StartsAt, b.EndsAt, s.StartsAt, s.EndsAt) {
			return b, true
		}
	}
	return Shift{}, false
}
