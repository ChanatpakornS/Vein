package org_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// sampleTree is Hospital → Surgery (boundary) → Ward 5A, Ward 5B → Team 5B-1,
// and Hospital → Medicine (not a boundary) → Ward 3A.
func sampleTree(t *testing.T) *org.Tree {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital", Boundary: true},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery", Boundary: true},
		{ID: "ward-5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "ward-5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "team-5b1", ParentID: "ward-5b", Name: "Team 5B-1"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
		{ID: "ward-3a", ParentID: "medicine", Name: "Ward 3A"},
	})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	return tree
}

func TestAC01NewTreeRejectsInvalidShapes(t *testing.T) {
	tests := []struct {
		name  string
		units []org.Unit
	}{
		{"no root", []org.Unit{{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}},
		{"two roots", []org.Unit{{ID: "a"}, {ID: "b"}}},
		{"unknown parent", []org.Unit{{ID: "root"}, {ID: "a", ParentID: "missing"}}},
		{"duplicate id", []org.Unit{{ID: "root"}, {ID: "a", ParentID: "root"}, {ID: "a", ParentID: "root"}}},
		{"cycle below root", []org.Unit{{ID: "root"}, {ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := org.NewTree(tt.units); !errors.Is(err, org.ErrInvalidTree) {
				t.Errorf("NewTree error = %v, want ErrInvalidTree", err)
			}
		})
	}
}

func TestAC01Depth(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		unit string
		want int
	}{
		{"hospital", 0},
		{"surgery", 1},
		{"ward-5a", 2},
		{"team-5b1", 3},
		{"ward-3a", 2},
	}
	for _, tt := range tests {
		t.Run(tt.unit, func(t *testing.T) {
			got, err := tree.Depth(tt.unit)
			if err != nil {
				t.Fatalf("Depth: %v", err)
			}
			if got != tt.want {
				t.Errorf("Depth(%s) = %d, want %d", tt.unit, got, tt.want)
			}
		})
	}
	if _, err := tree.Depth("missing"); !errors.Is(err, org.ErrUnknownUnit) {
		t.Errorf("Depth(missing) error = %v, want ErrUnknownUnit", err)
	}
}

func TestAC02NearestBoundary(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		name, unit, want string
	}{
		{"boundary is its own nearest", "surgery", "surgery"},
		{"ward uses its department", "ward-5a", "surgery"},
		{"team two levels down uses its department", "team-5b1", "surgery"},
		{"no boundary below the root falls back to the root", "ward-3a", "hospital"},
		{"root", "hospital", "hospital"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tree.NearestBoundary(tt.unit)
			if err != nil {
				t.Fatalf("NearestBoundary: %v", err)
			}
			if got != tt.want {
				t.Errorf("NearestBoundary(%s) = %s, want %s", tt.unit, got, tt.want)
			}
		})
	}
}

func TestAC02NearestBoundaryTreatsRootAsBoundaryWithoutFlag(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{{ID: "root"}, {ID: "a", ParentID: "root"}})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	got, err := tree.NearestBoundary("a")
	if err != nil || got != "root" {
		t.Errorf("NearestBoundary(a) = %q, %v; want root", got, err)
	}
}

func TestContains(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		name, ancestor, unit string
		want                 bool
	}{
		{"unit contains itself", "ward-5a", "ward-5a", true},
		{"department contains its ward", "surgery", "ward-5a", true},
		{"department contains a grandchild team", "surgery", "team-5b1", true},
		{"ward does not contain its parent", "ward-5a", "surgery", false},
		{"sibling departments are disjoint", "surgery", "ward-3a", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tree.Contains(tt.ancestor, tt.unit)
			if err != nil {
				t.Fatalf("Contains: %v", err)
			}
			if got != tt.want {
				t.Errorf("Contains(%s, %s) = %v, want %v", tt.ancestor, tt.unit, got, tt.want)
			}
		})
	}
}

func TestAC01CheckMove(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		name, unit, newParent string
		want                  error
	}{
		{"ward to another department", "ward-5a", "medicine", nil},
		{"team up to its department", "team-5b1", "surgery", nil},
		{"same parent is a no-op", "ward-5a", "surgery", nil},
		{"root cannot move", "hospital", "surgery", org.ErrMoveRoot},
		{"not under itself", "surgery", "surgery", org.ErrCycle},
		{"not under its descendant", "surgery", "team-5b1", org.ErrCycle},
		{"unknown unit", "missing", "surgery", org.ErrUnknownUnit},
		{"unknown parent", "ward-5a", "missing", org.ErrUnknownUnit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tree.CheckMove(tt.unit, tt.newParent); !errors.Is(err, tt.want) {
				t.Errorf("CheckMove(%s, %s) = %v, want %v", tt.unit, tt.newParent, err, tt.want)
			}
		})
	}
}

func TestAC01NewTreeRejectsDegenerateInput(t *testing.T) {
	tests := []struct {
		name  string
		units []org.Unit
	}{
		{"nil slice", nil},
		{"empty slice", []org.Unit{}},
		{"blank id on the only unit", []org.Unit{{ID: ""}}},
		{"blank id on a child", []org.Unit{{ID: "root"}, {ID: "", ParentID: "root"}}},
		{"blank id on a root with a child", []org.Unit{{ID: ""}, {ID: "a", ParentID: ""}}},
		{"unit is its own parent", []org.Unit{{ID: "root"}, {ID: "a", ParentID: "a"}}},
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

func TestAC01NewTreeAcceptsAnyDepth(t *testing.T) {
	const n = 10000
	id := func(i int) string { return fmt.Sprintf("u%d", i) }
	// One chain u0 → u1 → … → u9999, listed leaf first so that building the
	// tree walks the whole chain from the first unit it sees.
	units := make([]org.Unit, n)
	for i := range n {
		u := org.Unit{ID: id(i)}
		if i > 0 {
			u.ParentID = id(i - 1)
		}
		units[n-1-i] = u
	}
	tree, err := org.NewTree(units)
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	leaf := id(n - 1)
	if got, err := tree.Depth(leaf); err != nil || got != n-1 {
		t.Errorf("Depth(%s) = %d, %v; want %d", leaf, got, err, n-1)
	}
	if got, err := tree.Depth(id(n / 2)); err != nil || got != n/2 {
		t.Errorf("Depth(%s) = %d, %v; want %d", id(n/2), got, err, n/2)
	}
	if got, err := tree.NearestBoundary(leaf); err != nil || got != "u0" {
		t.Errorf("NearestBoundary(%s) = %q, %v; want u0", leaf, got, err)
	}
	if got, err := tree.Contains("u0", leaf); err != nil || !got {
		t.Errorf("Contains(u0, %s) = %v, %v; want true", leaf, got, err)
	}
	if got, err := tree.Contains(leaf, "u0"); err != nil || got {
		t.Errorf("Contains(%s, u0) = %v, %v; want false", leaf, got, err)
	}
	if err := tree.CheckMove("u1", leaf); !errors.Is(err, org.ErrCycle) {
		t.Errorf("CheckMove(u1, %s) = %v, want ErrCycle", leaf, err)
	}
}

func TestAC02RootReportsAsBoundaryWithoutFlag(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{{ID: "root"}, {ID: "a", ParentID: "root"}})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	if !tree.Root().Boundary {
		t.Errorf("Root().Boundary = false, want true")
	}
	if u, ok := tree.Unit("root"); !ok || !u.Boundary {
		t.Errorf("Unit(root) = %+v, %v; want a boundary", u, ok)
	}
	if u, ok := tree.Unit("a"); !ok || u.Boundary {
		t.Errorf("Unit(a) = %+v, %v; want a non-boundary", u, ok)
	}
}

func TestNewTreeCopiesItsInput(t *testing.T) {
	units := []org.Unit{{ID: "root"}, {ID: "a", ParentID: "root", Name: "A"}}
	tree, err := org.NewTree(units)
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	units[1].Name = "changed"
	units[1].ParentID = "elsewhere"
	if u, _ := tree.Unit("a"); u.Name != "A" || u.ParentID != "root" {
		t.Errorf("Unit(a) = %+v after the input changed; want Name A under root", u)
	}
}

// lookups calls each Tree method that takes a unit ID with id in one argument
// and a unit of sampleTree in the other.
var lookups = []struct {
	name string
	call func(tree *org.Tree, id string) error
}{
	{"Depth", func(tree *org.Tree, id string) error {
		_, err := tree.Depth(id)
		return err
	}},
	{"NearestBoundary", func(tree *org.Tree, id string) error {
		_, err := tree.NearestBoundary(id)
		return err
	}},
	{"Contains ancestor", func(tree *org.Tree, id string) error {
		_, err := tree.Contains(id, "ward-5a")
		return err
	}},
	{"Contains unit", func(tree *org.Tree, id string) error {
		_, err := tree.Contains("surgery", id)
		return err
	}},
	{"CheckMove unit", func(tree *org.Tree, id string) error {
		return tree.CheckMove(id, "surgery")
	}},
	{"CheckMove new parent", func(tree *org.Tree, id string) error {
		return tree.CheckMove("ward-5a", id)
	}},
	{"CheckMove root to unknown parent", func(tree *org.Tree, id string) error {
		return tree.CheckMove("hospital", id)
	}},
}

func TestLookupsRejectUnknownUnits(t *testing.T) {
	trees := []struct {
		name string
		tree *org.Tree
	}{
		{"sample tree", sampleTree(t)},
		{"nil tree", nil},
		{"zero tree", &org.Tree{}},
	}
	for _, tr := range trees {
		for _, id := range []string{"missing", ""} {
			for _, l := range lookups {
				t.Run(fmt.Sprintf("%s/%s/id=%q", tr.name, l.name, id), func(t *testing.T) {
					if err := l.call(tr.tree, id); !errors.Is(err, org.ErrUnknownUnit) {
						t.Errorf("error = %v, want ErrUnknownUnit", err)
					}
				})
			}
			t.Run(fmt.Sprintf("%s/Unit/id=%q", tr.name, id), func(t *testing.T) {
				if u, ok := tr.tree.Unit(id); ok {
					t.Errorf("Unit(%q) = %+v, true; want false", id, u)
				}
			})
		}
	}
}

func TestNilAndZeroTreesHaveNoRoot(t *testing.T) {
	trees := []struct {
		name string
		tree *org.Tree
	}{
		{"nil tree", nil},
		{"zero tree", &org.Tree{}},
	}
	for _, tr := range trees {
		t.Run(tr.name, func(t *testing.T) {
			if got := tr.tree.Root(); got != (org.Unit{}) {
				t.Errorf("Root() = %+v, want the zero Unit", got)
			}
		})
	}
}
