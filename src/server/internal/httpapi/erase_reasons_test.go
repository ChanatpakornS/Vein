package httpapi

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// loggedEvent is an audit event as it was written, all but after, which
// trail returns apart.
type loggedEvent struct {
	Action, ActorName, TargetLabel, Before string
	At                                     time.Time
}

// trail returns the organisation's audit events by ID, and each one's
// after.
func (tr trading) trail(t *testing.T) (map[string]loggedEvent, map[string]map[string]string) {
	t.Helper()
	events, afters := map[string]loggedEvent{}, map[string]map[string]string{}
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT id::text, action, actor_name, target_label, coalesce(before::text, ''), occurred_at, coalesce(after, '{}')
			FROM audit_events`)
		if err != nil {
			return err
		}
		var id, after string
		var e loggedEvent
		_, err = pgx.ForEachRow(rows, []any{&id, &e.Action, &e.ActorName, &e.TargetLabel, &e.Before, &e.At, &after}, func() error {
			events[id] = e
			var a map[string]string
			if err := json.Unmarshal([]byte(after), &a); err != nil {
				return err
			}
			afters[id] = a
			return nil
		})
		return err
	})
	return events, afters
}

// text returns the one text column query, with args, selects in the
// organisation.
func (tr trading) text(t *testing.T, query string, args ...any) string {
	t.Helper()
	var s string
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), query, args...).Scan(&s)
	})
	return s
}

// AC-65: erasing a holder and an approver leaves every free-text reason
// they wrote reading "(erased)": the holder's listing's and the one in her
// listing.released event, and the approver's decline reason on the
// request she rejected and in her listing.rejected event. The events, their
// kinds and times, are kept, and what someone else wrote stays.
func TestAC65ErasureClearsTheReasonsThePersonWrote(t *testing.T) {
	tr := setUpTrading(t)
	paula := tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver)
	paulaC := tr.signedIn(t, paula)
	annListing := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{"reason": "my mother is in hospital"}, http.StatusCreated))
	cat := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+annListing.ID+"/requests", nil,
		http.StatusCreated)).Request
	tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+annListing.ID+"/pick", map[string]string{"requestId": cat.ID}, http.StatusOK)
	paulaC.mustDo(http.MethodPost, "/api/v1/listings/"+annListing.ID+"/reject",
		map[string]string{"requestId": cat.ID, "reason": "Cat is over her hours"}, http.StatusOK)
	catListing := decodeBody[listingBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.catShift.ID+"/release",
		map[string]any{"reason": "a wedding"}, http.StatusCreated))
	before, beforeAfters := tr.trail(t)
	for _, id := range []string{tr.ann.ID, paula.ID} {
		tr.admin.mustDo(http.MethodPut, "/api/v1/people/"+id+"/active", map[string]bool{"active": false}, http.StatusOK)
		tr.admin.mustDo(http.MethodPost, "/api/v1/people/"+id+"/erase", nil, http.StatusOK)
	}
	after, afterAfters := tr.trail(t)

	t.Run("AC-65/the holder's listing's reason reads (erased)", func(t *testing.T) {
		if got := tr.text(t, "SELECT reason FROM listings WHERE id = $1", annListing.ID); got != pdpa.ErasedReason {
			t.Errorf("reason = %q", got)
		}
	})
	t.Run("AC-65/the approver's decline reason on the request she rejected reads (erased)", func(t *testing.T) {
		if got := tr.text(t, "SELECT state || ' ' || reason FROM trade_requests WHERE id = $1", cat.ID); got != "rejected "+pdpa.ErasedReason {
			t.Errorf("request = %q", got)
		}
	})
	t.Run("AC-65/the reasons in their audit events read (erased), and only those changed", func(t *testing.T) {
		erased := map[string]bool{}
		for id, e := range before {
			if after[id] != e {
				t.Errorf("event %s = %+v, was %+v", id, after[id], e)
			}
			want := beforeAfters[id]
			if (e.Action == "listing.released" && e.ActorName == "Ann") || (e.Action == "listing.rejected" && e.ActorName == "Paula") {
				want = maps.Clone(want)
				want["reason"] = pdpa.ErasedReason
				erased[e.Action] = true
			}
			if !maps.Equal(afterAfters[id], want) {
				t.Errorf("%s after = %v, want %v", e.Action, afterAfters[id], want)
			}
		}
		if !erased["listing.released"] || !erased["listing.rejected"] {
			t.Errorf("events with a reason of theirs: %v, want listing.released and listing.rejected", erased)
		}
	})
	t.Run("AC-65/what someone else wrote stays", func(t *testing.T) {
		if got := tr.text(t, "SELECT reason FROM listings WHERE id = $1", catListing.ID); got != "a wedding" {
			t.Errorf("Cat's reason = %q", got)
		}
		if got := tr.text(t, "SELECT after->>'reason' FROM audit_events WHERE action = 'listing.released' AND actor_name = 'Cat'"); got != "a wedding" {
			t.Errorf("Cat's event's reason = %q", got)
		}
	})
}
