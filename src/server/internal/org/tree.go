// Package org models a tenant organisation as a tree of units with trading
// boundaries (AC-01, AC-02) and stores it in PostgreSQL.
package org

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Unit is one node of an organisation's tree: a hospital, department, ward or team.
type Unit struct {
	ID       string
	ParentID string // empty for the root
	Name     string
	Boundary bool // a trading boundary; the root is always one
}

// Errors returned by Tree.
var (
	ErrInvalidTree = errors.New("invalid unit tree")
	ErrUnknownUnit = errors.New("unknown unit")
	ErrMoveRoot    = errors.New("the root unit cannot be moved")
	ErrCycle       = errors.New("a unit cannot move under itself or its descendants")
)

// Tree is an immutable snapshot of an organisation's units. Build one with
// NewTree. A nil or zero Tree has no units, so every lookup on it reports
// ErrUnknownUnit.
type Tree struct {
	rootID string
	units  map[string]Unit
	depth  map[string]int
}

// NewTree builds a tree from units. It requires a non-empty, unique ID on
// every unit, exactly one root, a known parent for every other unit, and no
// cycles. The root is stored as a trading boundary whatever its flag says.
// NewTree copies units, so later changes to the slice do not reach the tree.
func NewTree(units []Unit) (*Tree, error) {
	t := &Tree{units: make(map[string]Unit, len(units))}
	for _, u := range units {
		if u.ID == "" {
			return nil, fmt.Errorf("%w: unit with an empty ID", ErrInvalidTree)
		}
		if _, dup := t.units[u.ID]; dup {
			return nil, fmt.Errorf("%w: duplicate unit %q", ErrInvalidTree, u.ID)
		}
		if u.ParentID == "" {
			if t.rootID != "" {
				return nil, fmt.Errorf("%w: two roots %q and %q", ErrInvalidTree, t.rootID, u.ID)
			}
			t.rootID = u.ID
			u.Boundary = true
		}
		t.units[u.ID] = u
	}
	if t.rootID == "" {
		return nil, fmt.Errorf("%w: no root", ErrInvalidTree)
	}
	// Walk the input rather than the map, so the unit an error names is stable.
	for _, u := range units {
		if _, ok := t.units[u.ParentID]; u.ParentID != "" && !ok {
			return nil, fmt.Errorf("%w: unit %q has unknown parent %q", ErrInvalidTree, u.ID, u.ParentID)
		}
	}
	if err := t.computeDepths(units); err != nil {
		return nil, err
	}
	return t, nil
}

// computeDepths walks each unit up to the root or to the first unit with a
// known depth, then assigns depths back down the path. Every unit on a
// finished path gets a depth, so a unit seen before that still has none is on
// the current path, and meeting it again means a cycle. Each unit joins one
// path only, so the work is linear in the number of units.
func (t *Tree) computeDepths(units []Unit) error {
	t.depth = make(map[string]int, len(t.units))
	seen := make(map[string]bool, len(t.units))
	var path []string
	for _, start := range units {
		path = path[:0]
		base := -1
		for cur := start.ID; ; {
			if d, ok := t.depth[cur]; ok {
				base = d
				break
			}
			if seen[cur] {
				return fmt.Errorf("%w: cycle through unit %q", ErrInvalidTree, cur)
			}
			seen[cur] = true
			path = append(path, cur)
			if cur == t.rootID {
				break
			}
			cur = t.units[cur].ParentID
		}
		for i := len(path) - 1; i >= 0; i-- {
			base++
			t.depth[path[i]] = base
		}
	}
	return nil
}

// Root returns the root unit, or the zero Unit for a nil or zero Tree.
func (t *Tree) Root() Unit {
	if t == nil {
		return Unit{}
	}
	return t.units[t.rootID]
}

// Unit returns the unit with the given ID and whether the tree has it.
func (t *Tree) Unit(id string) (Unit, bool) {
	if t == nil {
		return Unit{}, false
	}
	u, ok := t.units[id]
	return u, ok
}

// lookup returns the unit with the given ID, or an error wrapping ErrUnknownUnit.
func (t *Tree) lookup(id string) (Unit, error) {
	u, ok := t.Unit(id)
	if !ok {
		return Unit{}, fmt.Errorf("%w: %q", ErrUnknownUnit, id)
	}
	return u, nil
}

// Depth returns a unit's distance from the root; the root has depth 0.
func (t *Tree) Depth(id string) (int, error) {
	if _, err := t.lookup(id); err != nil {
		return 0, err
	}
	return t.depth[id], nil
}

// NearestBoundary returns the ID of the nearest trading boundary at or above
// the unit. The root counts as a boundary even if its flag was unset.
func (t *Tree) NearestBoundary(id string) (string, error) {
	u, err := t.lookup(id)
	if err != nil {
		return "", err
	}
	for !u.Boundary && u.ID != t.rootID {
		u = t.units[u.ParentID]
	}
	return u.ID, nil
}

// Contains reports whether id is ancestorID itself or one of its descendants.
func (t *Tree) Contains(ancestorID, id string) (bool, error) {
	if _, err := t.lookup(ancestorID); err != nil {
		return false, err
	}
	u, err := t.lookup(id)
	if err != nil {
		return false, err
	}
	for {
		if u.ID == ancestorID {
			return true, nil
		}
		if u.ID == t.rootID {
			return false, nil
		}
		u = t.units[u.ParentID]
	}
}

// CheckMove reports whether unit id may move under newParentID. Both units
// must exist, the root cannot move, and no unit can move under itself or one
// of its descendants. Moving a unit under its current parent is allowed.
func (t *Tree) CheckMove(id, newParentID string) error {
	if _, err := t.lookup(id); err != nil {
		return err
	}
	if _, err := t.lookup(newParentID); err != nil {
		return err
	}
	if id == t.rootID {
		return fmt.Errorf("%w: %q", ErrMoveRoot, id)
	}
	inside, err := t.Contains(id, newParentID)
	if err != nil {
		return err
	}
	if inside {
		return fmt.Errorf("%w: %q under %q", ErrCycle, id, newParentID)
	}
	return nil
}

// Units returns every unit of the tree, depth first from the root, with the
// children of each unit ordered by name, then by ID. A nil or zero Tree has
// none.
func (t *Tree) Units() []Unit {
	if t == nil || t.rootID == "" {
		return nil
	}
	children := make(map[string][]Unit, len(t.units))
	for _, u := range t.units {
		if u.ParentID != "" {
			children[u.ParentID] = append(children[u.ParentID], u)
		}
	}
	out := make([]Unit, 0, len(t.units))
	var walk func(u Unit)
	walk = func(u Unit) {
		out = append(out, u)
		kids := children[u.ID]
		slices.SortFunc(kids, func(a, b Unit) int {
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
		})
		for _, k := range kids {
			walk(k)
		}
	}
	walk(t.units[t.rootID])
	return out
}
