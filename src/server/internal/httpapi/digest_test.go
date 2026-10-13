package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-49: a person opts in to the daily digest, changes its time, and opts
// out, over the API.
func TestAC49APersonChoosesTheirDigestOverTheAPI(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.signedIn(t, ann)
	for _, step := range []struct {
		name string
		put  any
		want digestBody
	}{
		{"AC-49/no one is opted in at first, at 18:00", nil, digestBody{SendAt: "18:00"}},
		{"AC-49/opting in", digestBody{Subscribed: true, SendAt: "18:00"}, digestBody{Subscribed: true, SendAt: "18:00"}},
		{"AC-49/changing the time", digestBody{Subscribed: true, SendAt: "07:30"}, digestBody{Subscribed: true, SendAt: "07:30"}},
		{"AC-49/opting out", digestBody{SendAt: "07:30"}, digestBody{SendAt: "18:00"}},
	} {
		t.Run(step.name, func(t *testing.T) {
			if step.put != nil {
				if got := decodeBody[digestBody](t, c.mustDo(http.MethodPut, "/api/v1/digest", step.put, http.StatusOK)); got != step.want {
					t.Errorf("PUT = %+v, want %+v", got, step.want)
				}
			}
			if got := decodeBody[digestBody](t, c.mustDo(http.MethodGet, "/api/v1/digest", nil, http.StatusOK)); got != step.want {
				t.Errorf("GET = %+v, want %+v", got, step.want)
			}
		})
	}
	for _, bad := range []digestBody{{Subscribed: true, SendAt: "25:00"}, {Subscribed: true}, {Subscribed: true, SendAt: "6pm"}} {
		t.Run("AC-49/refuses "+bad.SendAt, func(t *testing.T) {
			expectError(t, c.do(http.MethodPut, "/api/v1/digest", bad), http.StatusUnprocessableEntity, "digest_time_invalid")
		})
	}
	t.Run("AC-49/a body without subscribed is refused, and opts no one out", func(t *testing.T) {
		c.mustDo(http.MethodPut, "/api/v1/digest", digestBody{Subscribed: true, SendAt: "07:30"}, http.StatusOK)
		for _, body := range []any{
			map[string]any{"sendAt": "07:30"},
			map[string]any{"subscribed": nil, "sendAt": "07:30"},
		} {
			expectError(t, c.do(http.MethodPut, "/api/v1/digest", body), http.StatusBadRequest, "bad_request")
		}
		want := digestBody{Subscribed: true, SendAt: "07:30"}
		if got := decodeBody[digestBody](t, c.mustDo(http.MethodGet, "/api/v1/digest", nil, http.StatusOK)); got != want {
			t.Errorf("GET = %+v, want %+v", got, want)
		}
	})
	t.Run("AC-49/opting out needs no time", func(t *testing.T) {
		for _, body := range []any{
			map[string]any{"subscribed": false},
			map[string]any{"subscribed": false, "sendAt": "6pm"},
		} {
			c.mustDo(http.MethodPut, "/api/v1/digest", digestBody{Subscribed: true, SendAt: "07:30"}, http.StatusOK)
			want := digestBody{SendAt: "18:00"}
			if got := decodeBody[digestBody](t, c.mustDo(http.MethodPut, "/api/v1/digest", body, http.StatusOK)); got != want {
				t.Errorf("PUT %v = %+v, want %+v", body, got, want)
			}
		}
	})
	t.Run("AC-49/without a session", func(t *testing.T) {
		expectError(t, f.client(t).do(http.MethodGet, "/api/v1/digest", nil), http.StatusUnauthorized, "no_session")
	})
}

// AC-49: a digest in the app says how many listings it names.
func TestAC49ADigestNoticeCountsItsListings(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	r := setUpRostered(t, f)
	s := r.addShift(t, r.ann, r.morning, 3)
	t2 := r.addShift(t, r.ann, r.morning, 4)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := notice.Digest(context.Background(), tx, r.ann.ID, []string{s.ID, t2.ID})
		return err
	})
	got := decodeBody[noticesBody](t, f.signedIn(t, r.ann).mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
	if len(got.Notices) != 1 || got.Notices[0].Kind != notice.KindDigest || got.Notices[0].Count != 2 || got.Notices[0].ShiftID != "" {
		t.Errorf("notices = %+v, want one digest of 2", got.Notices)
	}
}
