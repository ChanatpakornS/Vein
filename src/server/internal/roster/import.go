package roster

import "strings"

// Import is what writing a file's shifts into a roster does: the file is
// the roster, so a shift the file names that the roster already has is
// kept, one it does not have is added, and one the roster has that the file
// does not name is removed, except a protected or a held one.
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
	// Held are the roster's shifts the file does not name that stay as
	// they are because the file's row or cell for them has a problem, and
	// so is left out rather than read as empty (AC-13).
	Held []Shift
}

// Hold is a person's shifts an import must leave as they are because the
// file's row or cell for them has a problem: those on Date, or, with no
// Date, the whole month's.
type Hold struct {
	HolderID string
	Date     string
}

// Protected reports whether an import must leave s as it is: a shift a
// trade or reassignment gave to someone else, one an approved trade or a
// reassignment decision records, which migration 0023 refuses to delete
// (AC-63), or one with no holder (AC-16).
func (s Shift) Protected() bool { return s.Traded || s.ChangedHands || s.HolderID == "" }

// slotKey is what sameSlot compares: the date, the type and the holder the
// roster gave the shift to, with IDs in lower case, as UUIDs compare in any
// case. A kept shift keeps its stored times and minimum rank.
type slotKey struct{ date, typeID, holderID string }

func slotOf(s Shift) slotKey {
	return slotKey{s.Date, strings.ToLower(s.TypeID), strings.ToLower(s.RosteredHolderID)}
}

func slotOfNew(w NewShift) slotKey {
	return slotKey{w.Date, strings.ToLower(w.TypeID), strings.ToLower(w.HolderID)}
}

// holds is a set of Holds, by holder in lower case: "" in a holder's set
// holds the whole month.
type holds map[string]map[string]bool

func (h holds) add(holderID, date string) bool {
	k := strings.ToLower(holderID)
	if h[k] == nil {
		h[k] = map[string]bool{}
	}
	if h[k][date] {
		return false
	}
	h[k][date] = true
	return true
}

func (h holds) has(s Shift) bool {
	days := h[strings.ToLower(s.HolderID)]
	return days[""] || days[s.Date]
}

// PlanImport works out what writing wanted, the shifts a file asks for in
// its order, into a roster whose shifts are current does. others are the
// shifts of the same people in other rosters around the month, and held
// the people and days whose rows or cells of the file have a problem. A
// shift of the file the roster has is kept; a protected shift the file does
// not name stays, and is reported; a held one stays; any other shift the
// file does not name is removed. A new shift of the file that shares a
// moment with a shift that stays, with one in another roster or with an
// earlier shift of the file is left out and reported, so that what is added
// never trips Add's own overlap check; its cell then has a problem, so its
// holder's shifts that day are held too, and the plan worked out again
// until no more are.
func PlanImport(current []Shift, wanted []NewShift, others []Shift, held []Hold) Import {
	h := holds{}
	for _, x := range held {
		h.add(x.HolderID, x.Date)
	}
	for {
		im := planImport(current, wanted, others, h)
		removed := holds{}
		for _, s := range im.Remove {
			removed.add(s.HolderID, s.Date)
		}
		grew := false
		for _, i := range im.Overlaps {
			w := wanted[i]
			if removed[strings.ToLower(w.HolderID)][w.Date] && h.add(w.HolderID, w.Date) {
				grew = true
			}
		}
		// Each round holds one more of the roster's shifts at least, so
		// there are at most as many rounds as it has shifts.
		if !grew {
			return im
		}
	}
}

// planImport is one round of PlanImport, with the holds as they are.
func planImport(current []Shift, wanted []NewShift, others []Shift, h holds) Import {
	var im Import
	bySlot := make(map[slotKey][]int, len(current))
	for j, s := range current {
		if s.RosteredHolderID != "" {
			bySlot[slotOf(s)] = append(bySlot[slotOf(s)], j)
		}
	}
	matched := make([]bool, len(current))
	kept := make([]bool, len(wanted))
	for i, w := range wanted {
		k := slotOfNew(w)
		if js := bySlot[k]; len(js) > 0 {
			matched[js[0]], kept[i] = true, true
			bySlot[k] = js[1:]
			im.Kept++
		}
	}
	busy := make(map[string][]Shift)
	busyWith := func(s Shift) {
		k := strings.ToLower(s.HolderID)
		busy[k] = append(busy[k], s)
	}
	for _, s := range others {
		busyWith(s)
	}
	for j, s := range current {
		switch {
		case matched[j]:
			busyWith(s)
		case s.Protected():
			im.Protected = append(im.Protected, s)
			busyWith(s)
		case h.has(s):
			im.Held = append(im.Held, s)
			busyWith(s)
		default:
			im.Remove = append(im.Remove, s)
		}
	}
	for i, w := range wanted {
		if kept[i] {
			continue
		}
		if _, ok := FirstOverlap(busy[strings.ToLower(w.HolderID)], w, ""); ok {
			im.Overlaps = append(im.Overlaps, i)
			continue
		}
		im.Add = append(im.Add, i)
		busyWith(Shift{HolderID: w.HolderID, StartsAt: w.StartsAt, EndsAt: w.EndsAt})
	}
	return im
}
