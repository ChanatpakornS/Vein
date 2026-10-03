package org_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// AC-01: a tree holding only the organisation is valid. The organisation is
// the root at depth 0, cannot move, and (AC-02) is its own boundary even when
// its flag is unset.
func TestAC01TreeOfOnlyTheOrganisation(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{{ID: "org", Name: "General Hospital"}})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	want := org.Unit{ID: "org", Name: "General Hospital", Boundary: true}
	if got := tree.Root(); got != want {
		t.Errorf("Root() = %+v, want %+v", got, want)
	}
	if got, err := tree.Depth("org"); err != nil || got != 0 {
		t.Errorf("Depth(org) = %d, %v; want 0", got, err)
	}
	if err := tree.CheckMove("org", "org"); !errors.Is(err, org.ErrMoveRoot) {
		t.Errorf("CheckMove(org, org) = %v, want ErrMoveRoot", err)
	}
	t.Run("AC-02/the lone root is its own boundary", func(t *testing.T) {
		if got, err := tree.NearestBoundary("org"); err != nil || got != "org" {
			t.Errorf("NearestBoundary(org) = %q, %v; want org", got, err)
		}
	})
}

// AC-01: the root is the one unit without a parent, wherever it sits in the
// input, and every other unit keeps exactly the parent it was given.
func TestAC01RootIsTheUnitWithoutAParent(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "team", ParentID: "ward", Name: "Team"},
		{ID: "ward", ParentID: "dept", Name: "Ward"},
		{ID: "dept", ParentID: "org", Name: "Department"},
		{ID: "org", Name: "Organisation"},
	})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	if got := tree.Root(); got.ID != "org" || got.ParentID != "" || got.Name != "Organisation" {
		t.Errorf("Root() = %+v, want the parentless unit org", got)
	}
	for id, parent := range map[string]string{"team": "ward", "ward": "dept", "dept": "org", "org": ""} {
		if u, ok := tree.Unit(id); !ok || u.ParentID != parent {
			t.Errorf("Unit(%s) = %+v, %v; want parent %q", id, u, ok, parent)
		}
	}
}

// AC-01: every unit except the root has exactly one parent, so any cycle,
// whatever its length or position in the input, is refused.
func TestAC01NewTreeRejectsEveryCycle(t *testing.T) {
	longCycle := []org.Unit{{ID: "root"}}
	const n = 1000
	for i := range n {
		longCycle = append(longCycle, org.Unit{ID: fmt.Sprintf("c%d", i), ParentID: fmt.Sprintf("c%d", (i+1)%n)})
	}
	tests := []struct {
		name  string
		units []org.Unit
	}{
		{"three-unit cycle below the root", []org.Unit{
			{ID: "root"}, {ID: "a", ParentID: "c"}, {ID: "b", ParentID: "a"}, {ID: "c", ParentID: "b"},
		}},
		{"tail leading into a cycle", []org.Unit{
			{ID: "root"}, {ID: "tail", ParentID: "a"}, {ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"},
		}},
		{"cycle listed before the root", []org.Unit{
			{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}, {ID: "x", ParentID: "root"}, {ID: "root"},
		}},
		{"cycle beside a valid branch", []org.Unit{
			{ID: "root"}, {ID: "dept", ParentID: "root"}, {ID: "ward", ParentID: "dept"},
			{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"},
		}},
		{"cycle of 1000 units below the root", longCycle},
		{"child of a unit with an unknown parent", []org.Unit{
			{ID: "root"}, {ID: "a", ParentID: "missing"}, {ID: "b", ParentID: "a"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, err := org.NewTree(tt.units)
			if !errors.Is(err, org.ErrInvalidTree) {
				t.Errorf("NewTree error = %v, want ErrInvalidTree", err)
			}
			if tree != nil {
				t.Errorf("NewTree returned a tree alongside error %v", err)
			}
		})
	}
}

// AC-01: move checks at the edges of the cycle and root rules, and a check
// never changes the tree it reads.
func TestAC01CheckMoveBoundaries(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		name, unit, newParent string
		want                  error
	}{
		{"ward up to the root", "ward-5a", "hospital", nil},
		{"ward under a sibling's child", "ward-5a", "team-5b1", nil},
		{"department under another department's ward", "surgery", "ward-3a", nil},
		{"leaf under the root", "team-5b1", "hospital", nil},
		{"root under itself", "hospital", "hospital", org.ErrMoveRoot},
		{"root under a leaf", "hospital", "team-5b1", org.ErrMoveRoot},
		{"parent under its direct child", "ward-5b", "team-5b1", org.ErrCycle},
		{"leaf under itself", "team-5b1", "team-5b1", org.ErrCycle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tree.CheckMove(tt.unit, tt.newParent); !errors.Is(err, tt.want) {
				t.Errorf("CheckMove(%s, %s) = %v, want %v", tt.unit, tt.newParent, err, tt.want)
			}
		})
	}
	for id, parent := range map[string]string{"ward-5a": "surgery", "surgery": "hospital", "team-5b1": "ward-5b"} {
		if u, _ := tree.Unit(id); u.ParentID != parent {
			t.Errorf("after CheckMove, Unit(%s).ParentID = %q, want %q", id, u.ParentID, parent)
		}
	}
	if got, _ := tree.Depth("team-5b1"); got != 3 {
		t.Errorf("after CheckMove, Depth(team-5b1) = %d, want 3", got)
	}
}

// AC-02: the nearest boundary at or above a unit wins, so a boundary inside
// another boundary governs its own subtree, and a boundary never governs its
// ancestors or siblings.
func TestAC02NestedBoundaries(t *testing.T) {
	// org (flag unset) → surgery (B) → ward-5a
	//                               → ward-5b (B) → team-5b1 → pool-5b1 (B)
	//                  → medicine → ward-3a → icu (B)
	tree, err := org.NewTree([]org.Unit{
		{ID: "org"},
		{ID: "surgery", ParentID: "org", Boundary: true},
		{ID: "ward-5a", ParentID: "surgery"},
		{ID: "ward-5b", ParentID: "surgery", Boundary: true},
		{ID: "team-5b1", ParentID: "ward-5b"},
		{ID: "pool-5b1", ParentID: "team-5b1", Boundary: true},
		{ID: "medicine", ParentID: "org"},
		{ID: "ward-3a", ParentID: "medicine"},
		{ID: "icu", ParentID: "ward-3a", Boundary: true},
	})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	tests := []struct {
		name, unit, want string
	}{
		{"AC-02/inner boundary wins over the outer one", "team-5b1", "ward-5b"},
		{"AC-02/inner boundary is its own nearest", "ward-5b", "ward-5b"},
		{"AC-02/sibling of an inner boundary uses the outer one", "ward-5a", "surgery"},
		{"AC-02/leaf boundary is its own nearest", "pool-5b1", "pool-5b1"},
		{"AC-02/boundary under non-boundaries is its own nearest", "icu", "icu"},
		{"AC-02/parent of a boundary does not use it", "ward-3a", "org"},
		{"AC-02/grandparent of a boundary does not use it", "medicine", "org"},
		{"AC-02/root without the flag is a boundary", "org", "org"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tree.NearestBoundary(tt.unit)
			if err != nil || got != tt.want {
				t.Errorf("NearestBoundary(%s) = %q, %v; want %q", tt.unit, got, err, tt.want)
			}
		})
	}
}

// AC-02 with AC-01's any depth: boundaries deep in a 10,000-unit chain are
// found, and units above the deepest boundary fall back to the next one up.
func TestAC02NearestBoundaryAtAnyDepth(t *testing.T) {
	const n = 10000
	id := func(i int) string { return fmt.Sprintf("u%d", i) }
	units := make([]org.Unit, n)
	for i := range n {
		u := org.Unit{ID: id(i), Boundary: i == n/2 || i == n-2}
		if i > 0 {
			u.ParentID = id(i - 1)
		}
		units[n-1-i] = u // leaf first
	}
	tree, err := org.NewTree(units)
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	tests := []struct{ unit, want string }{
		{id(n - 1), id(n - 2)},
		{id(n - 2), id(n - 2)},
		{id(n - 3), id(n / 2)},
		{id(n/2 + 1), id(n / 2)},
		{id(n / 2), id(n / 2)},
		{id(n/2 - 1), id(0)},
		{id(1), id(0)},
	}
	for _, tt := range tests {
		if got, err := tree.NearestBoundary(tt.unit); err != nil || got != tt.want {
			t.Errorf("NearestBoundary(%s) = %q, %v; want %q", tt.unit, got, err, tt.want)
		}
	}
}

// randomTree is a deterministic tree of n units with a mix of long chains and
// wide fan-outs, listed in shuffled order, together with the parent and
// boundary flag each unit was given, so tests can compute expectations
// without the code under test.
type randomTree struct {
	units    []org.Unit
	ids      []string // ids[0] is the root
	parent   map[string]string
	boundary map[string]bool
}

func newRandomTree(seed uint64, n int) randomTree {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	rt := randomTree{parent: make(map[string]string, n), boundary: make(map[string]bool, n)}
	for i := range n {
		id := fmt.Sprintf("s%d-u%d", seed, i)
		u := org.Unit{ID: id, Name: id}
		if i > 0 {
			p := i - 1 // extend a chain
			if r.IntN(10) >= 3 {
				p = r.IntN(i) // or fan out from any earlier unit
			}
			u.ParentID = rt.ids[p]
			u.Boundary = r.IntN(5) == 0
		}
		rt.ids = append(rt.ids, id)
		rt.parent[id] = u.ParentID
		rt.boundary[id] = u.Boundary
		rt.units = append(rt.units, u)
	}
	r.Shuffle(len(rt.units), func(i, j int) { rt.units[i], rt.units[j] = rt.units[j], rt.units[i] })
	return rt
}

// depth counts the parent links from id to the root.
func (rt randomTree) depth(id string) int {
	d := 0
	for rt.parent[id] != "" {
		id = rt.parent[id]
		d++
	}
	return d
}

// nearestBoundary walks up from id to the first flagged unit or the root.
func (rt randomTree) nearestBoundary(id string) string {
	for !rt.boundary[id] && rt.parent[id] != "" {
		id = rt.parent[id]
	}
	return id
}

// within reports whether id is ancestor or one of its descendants.
func (rt randomTree) within(ancestor, id string) bool {
	for {
		if id == ancestor {
			return true
		}
		if rt.parent[id] == "" {
			return false
		}
		id = rt.parent[id]
	}
}

var randomSeeds = []uint64{1, 2, 3, 4, 5}

// AC-01: on trees of any shape and input order, the root is the parentless
// unit at depth 0, and every other unit has exactly one known parent one level
// above it.
func TestAC01EveryOtherUnitHasOneParentOneLevelUp(t *testing.T) {
	for _, seed := range randomSeeds {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			rt := newRandomTree(seed, 2000)
			tree, err := org.NewTree(rt.units)
			if err != nil {
				t.Fatalf("NewTree: %v", err)
			}
			if got := tree.Root(); got.ID != rt.ids[0] || got.ParentID != "" {
				t.Errorf("Root() = %+v, want %s", got, rt.ids[0])
			}
			for _, id := range rt.ids {
				u, ok := tree.Unit(id)
				if !ok || u.ParentID != rt.parent[id] {
					t.Fatalf("Unit(%s) = %+v, %v; want parent %q", id, u, ok, rt.parent[id])
				}
				d, err := tree.Depth(id)
				if err != nil || d != rt.depth(id) {
					t.Fatalf("Depth(%s) = %d, %v; want %d", id, d, err, rt.depth(id))
				}
				if id == rt.ids[0] {
					continue
				}
				pd, err := tree.Depth(u.ParentID)
				if err != nil || pd != d-1 {
					t.Fatalf("Depth(parent of %s) = %d, %v; want %d", id, pd, err, d-1)
				}
			}
		})
	}
}

// AC-02: on trees of any shape, NearestBoundary agrees with a walk up to the
// first flagged unit, falling back to the root.
func TestAC02NearestBoundaryOnAnyShape(t *testing.T) {
	for _, seed := range randomSeeds {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			rt := newRandomTree(seed, 2000)
			tree, err := org.NewTree(rt.units)
			if err != nil {
				t.Fatalf("NewTree: %v", err)
			}
			for _, id := range rt.ids {
				want := rt.nearestBoundary(id)
				if got, err := tree.NearestBoundary(id); err != nil || got != want {
					t.Fatalf("NearestBoundary(%s) = %q, %v; want %q", id, got, err, want)
				}
			}
		})
	}
}

// AC-01: on trees of any shape, CheckMove refuses the root and any move under
// the unit itself or one of its descendants, and allows every other move.
func TestAC01CheckMoveOnAnyShape(t *testing.T) {
	for _, seed := range randomSeeds {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			rt := newRandomTree(seed, 2000)
			tree, err := org.NewTree(rt.units)
			if err != nil {
				t.Fatalf("NewTree: %v", err)
			}
			r := rand.New(rand.NewPCG(seed, 7))
			var cycles, allowed int
			for range 4000 {
				unit := rt.ids[r.IntN(len(rt.ids))]
				newParent := rt.ids[r.IntN(len(rt.ids))]
				if r.IntN(2) == 0 {
					// Pick a unit on the path from newParent to the root, so that
					// half the moves would put a unit under its own subtree.
					steps := r.IntN(rt.depth(newParent) + 1)
					unit = newParent
					for range steps {
						unit = rt.parent[unit]
					}
				}
				var want error
				switch {
				case unit == rt.ids[0]:
					want = org.ErrMoveRoot
				case rt.within(unit, newParent):
					want = org.ErrCycle
					cycles++
				default:
					allowed++
				}
				err := tree.CheckMove(unit, newParent)
				if !errors.Is(err, want) {
					t.Fatalf("CheckMove(%s, %s) = %v, want %v", unit, newParent, err, want)
				}
			}
			if cycles == 0 || allowed == 0 {
				t.Fatalf("sample covered %d cycle and %d allowed moves; want both", cycles, allowed)
			}
		})
	}
}
