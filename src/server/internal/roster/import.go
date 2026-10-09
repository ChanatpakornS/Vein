package roster

import "strings"

// Import is what writing a file's shifts into a roster does: the file is
// the roster, so a shift the file names that the roster already has is
// kept, one it does not have is added, and one the roster has that the file
// does not name is removed, except a protected one.
type Import struct {
	// Add are the indexes, into the file's shifts, of those to add, in
	// order.
	Add []int
	// Kept counts the file's shifts the roster already has.
	Kept int
	// Remove are the roster's shifts the file no longer names.
	Remove []Shift
	// Overlaps are the indexes of the file's shifts left out because they
	// share a moment with another shift of their holder (AC-13): one that
	// stays, one in another roster, or an earlier one of the file, such as
	// the same code twice in one cell.
	Overlaps []int
	// Protected are the roster's shifts the file would remove or change
	// that stay as they are: a traded shift and a vacancy (AC-16).
	Protected []Shift
}

// Protected reports whether an import must leave s as it is: a shift a
// trade or reassignment gave to someone else, or one with no holder
// (AC-16).
func (s Shift) Protected() bool { return s.Traded || s.HolderID == "" }

// sameSlot reports whether the roster's shift s is the file's shift w: the
// same date and type, given to the same person by the roster. A kept shift
// keeps its stored times and minimum rank. IDs compare in any case, as
// UUIDs do.
func sameSlot(s Shift, w NewShift) bool {
	return s.Date == w.Date && strings.EqualFold(s.TypeID, w.TypeID) && s.RosteredHolderID != "" &&
		strings.EqualFold(s.RosteredHolderID, w.HolderID)
}

// PlanImport works out what writing wanted, the shifts a file asks for in
// its order, into a roster whose shifts are current does. others are the
// shifts of the same people in other rosters around the month. A shift of
// the file the roster has is kept; a protected shift the file does not name
// stays, and is reported; any other shift the file does not name is
// removed. A new shift of the file that shares a moment with a shift that
// stays, with one in another roster or with an earlier shift of the file is
// left out and reported, so that what is added never trips Add's own
// overlap check.
func PlanImport(current []Shift, wanted []NewShift, others []Shift) Import {
	var im Import
	matched := make([]bool, len(current))
	kept := make([]bool, len(wanted))
	for i, w := range wanted {
		for j, s := range current {
			if !matched[j] && sameSlot(s, w) {
				matched[j], kept[i] = true, true
				im.Kept++
				break
			}
		}
	}
	busy := append([]Shift(nil), others...)
	for j, s := range current {
		switch {
		case matched[j]:
			busy = append(busy, s)
		case s.Protected():
			im.Protected = append(im.Protected, s)
			busy = append(busy, s)
		default:
			im.Remove = append(im.Remove, s)
		}
	}
	for i, w := range wanted {
		if kept[i] {
			continue
		}
		if _, ok := FirstOverlap(busy, w, ""); ok {
			im.Overlaps = append(im.Overlaps, i)
			continue
		}
		im.Add = append(im.Add, i)
		busy = append(busy, Shift{HolderID: w.HolderID, StartsAt: w.StartsAt, EndsAt: w.EndsAt})
	}
	return im
}
