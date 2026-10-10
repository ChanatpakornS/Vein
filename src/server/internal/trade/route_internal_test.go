package trade

import (
	"errors"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// fakeTree is a unit tree that can disagree with itself, which an
// org.Tree, checked by org.NewTree, never does.
type fakeTree struct {
	units       map[string]org.Unit
	containsErr error
}

func (f fakeTree) Unit(id string) (org.Unit, bool) {
	u, ok := f.units[id]
	return u, ok
}

func (f fakeTree) Contains(string, string) (bool, error) {
	return false, f.containsErr
}

// AC-33: Route reports a tree it cannot walk instead of routing past it.
func TestAC33RouteReportsATreeItCannotUse(t *testing.T) {
	t.Run("AC-33/a parent the tree does not hold is an error", func(t *testing.T) {
		tree := fakeTree{units: map[string]org.Unit{"ward": {ID: "ward", ParentID: "gone"}}}
		got, err := route(tree, []rbac.Holder{{PersonID: "oli", UnitID: "ward", OrgAdmin: true}}, "ward")
		if !errors.Is(err, org.ErrInvalidTree) || got != nil {
			t.Errorf("route = %v, %v; want ErrInvalidTree", got, err)
		}
	})
	t.Run("AC-33/an error from the tree other than an unknown unit is returned", func(t *testing.T) {
		broken := errors.New("broken tree")
		tree := fakeTree{units: map[string]org.Unit{"root": {ID: "root"}}, containsErr: broken}
		got, err := route(tree, []rbac.Holder{{PersonID: "oli", UnitID: "root", OrgAdmin: true}}, "root")
		if !errors.Is(err, broken) || got != nil {
			t.Errorf("route = %v, %v; want the tree's error", got, err)
		}
	})
	t.Run("AC-33/an unknown unit from the tree is skipped", func(t *testing.T) {
		tree := fakeTree{units: map[string]org.Unit{"root": {ID: "root"}}, containsErr: org.ErrUnknownUnit}
		got, err := route(tree, []rbac.Holder{{PersonID: "oli", UnitID: "gone", OrgAdmin: true}}, "root")
		if err != nil || got != nil {
			t.Errorf("route = %v, %v; want none and no error", got, err)
		}
	})
}
