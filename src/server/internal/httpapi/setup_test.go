package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-07: admin home's checklist runs tree, tracks and ranks, shift types,
// people, roles, rules, settings, each with its completion state; an Org
// Admin marks a step done and reopens it, and both are audited.
func TestAC07AnOrgAdminWorksThroughTheChecklist(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	got := decodeBody[setupBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/setup", nil, http.StatusOK))
	var order []string
	for _, st := range got.Steps {
		order = append(order, st.Step)
		if st.Done || st.DoneAt != nil {
			t.Errorf("new organisation's step %+v, want open", st)
		}
	}
	if want := []string{"tree", "tracks", "shift_types", "people", "roles", "rules", "settings"}; !slices.Equal(order, want) {
		t.Errorf("steps = %v, want %v", order, want)
	}
	got = decodeBody[setupBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/setup/steps/tracks", map[string]any{"done": true}, http.StatusOK))
	if st := got.Steps[1]; !st.Done || st.DoneAt == nil {
		t.Errorf("tracks after marking = %+v, want done with its time", st)
	}
	s.admin.mustDo(http.MethodPut, "/api/v1/setup/steps/tracks", map[string]any{"done": true}, http.StatusOK)
	got = decodeBody[setupBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/setup/steps/tracks", map[string]any{"done": false}, http.StatusOK))
	if st := got.Steps[1]; st.Done || st.DoneAt != nil {
		t.Errorf("tracks after reopening = %+v, want open", st)
	}
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/setup/steps/payroll", map[string]any{"done": true}), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/setup/steps/tree", map[string]any{}), http.StatusBadRequest, "bad_request")
	// An approver of a unit does not set the organisation up.
	expectError(t, s.approver.do(http.MethodGet, "/api/v1/setup", nil), http.StatusForbidden, "forbidden")
	if done, reopened := s.events(t, "org.setup_step_done"), s.events(t, "org.setup_step_reopened"); len(done) != 1 ||
		done[0].After["step"] != "tracks" || len(reopened) != 1 || reopened[0].After["step"] != "tracks" {
		t.Errorf("events = %+v and %+v, want one done and one reopened, both of tracks", done, reopened)
	}
}
