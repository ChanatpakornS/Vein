package org_test

import (
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// AC-01: Units lists the whole tree depth first from the root, children by
// name, so a screen can draw it as it stands.
func TestAC01UnitsListsTheTreeDepthFirst(t *testing.T) {
	var got []string
	for _, u := range sampleTree(t).Units() {
		got = append(got, u.ID)
	}
	want := []string{"hospital", "medicine", "ward-3a", "surgery", "ward-5a", "ward-5b", "team-5b1"}
	if !slices.Equal(got, want) {
		t.Errorf("Units = %v, want %v", got, want)
	}
	var none *org.Tree
	if us := none.Units(); us != nil {
		t.Errorf("nil Tree's Units = %v, want nil", us)
	}
}
