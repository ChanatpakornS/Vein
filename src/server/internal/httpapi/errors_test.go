package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
)

// A people store refusal answers with its own status and code, never as an
// internal error.
func TestPeopleRefusalsAnswerWithTheirCodes(t *testing.T) {
	for _, c := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"a membership the person already has", people.ErrAlreadyMember, http.StatusConflict, "already_member"},
		{"a rank of another track", people.ErrRankNotInTrack, http.StatusUnprocessableEntity, "rank_not_in_track"},
		{"a staff ID taken first", people.ErrDuplicateStaffID, http.StatusConflict, "staff_id_taken"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ae, known := toAPIError(fmt.Errorf("wrapped: %w", c.err))
			if !known || ae.status != c.status || ae.code != c.code {
				t.Errorf("toAPIError = %d %s (known %v), want %d %s", ae.status, ae.code, known, c.status, c.code)
			}
		})
	}
}
