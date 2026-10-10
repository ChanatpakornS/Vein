package rules

import (
	"errors"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// AC-43: the walk reaches the root or fails; a unit whose parent is
// missing does not stop short and skip the rows above it.
func TestAC43PathToAMissingParentIsUnknown(t *testing.T) {
	units := map[string]org.Unit{
		"hospital": {ID: "hospital"},
		"5a":       {ID: "5a", ParentID: "surgery"},
	}
	unit := func(id string) (org.Unit, bool) { u, ok := units[id]; return u, ok }
	t.Run("AC-43/a missing parent is an unknown unit", func(t *testing.T) {
		if _, err := walk(unit, "5a"); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("err = %v, want org.ErrUnknownUnit", err)
		}
	})
	t.Run("AC-43/the root's path is the root", func(t *testing.T) {
		if p, err := walk(unit, "hospital"); err != nil || len(p) != 1 || p[0] != "hospital" {
			t.Errorf("walk = %v, %v, want [hospital]", p, err)
		}
	})
}
