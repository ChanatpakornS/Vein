package people

import (
	"slices"
	"testing"
)

// The IDs an insert returned are put in the list's order; a staff ID the
// insert returned no ID for is an error, never an empty ID written on as a
// membership's person. No test through the database can lose a row, so this
// test builds the insert's answer.
func TestAC05InsertedIDsFollowTheListOrMissingOneIsAnError(t *testing.T) {
	list := []NewPerson{{StaffID: "N001"}, {StaffID: "N002"}}
	t.Run("AC-05/every staff ID has its ID", func(t *testing.T) {
		got, err := idsInOrder(list, map[string]string{"N002": "id-2", "N001": "id-1"})
		if err != nil || !slices.Equal(got, []string{"id-1", "id-2"}) {
			t.Errorf("idsInOrder = %v, %v; want [id-1 id-2]", got, err)
		}
	})
	t.Run("AC-05/a staff ID with no ID is an error", func(t *testing.T) {
		if got, err := idsInOrder(list, map[string]string{"N001": "id-1"}); err == nil {
			t.Errorf("idsInOrder = %v, want an error for N002", got)
		}
	})
}
