package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// preparedBody counts the calls to its prepare.
type preparedBody struct {
	File []byte `json:"file"`
}

// prepares counts preparedBody.prepare calls across a test's requests.
var prepares atomic.Int64

func (b *preparedBody) prepare() { prepares.Add(1) }

// preparingRoutes is one member route whose body has work to prepare.
var preparingRoutes = []route{
	{method: http.MethodPost, path: "/api/v1/prepared", access: member, body: bodyOf[preparedBody],
		handle: func(*call) (int, any, error) { return http.StatusNoContent, nil, nil }},
}

// An upload is read only for a caller who sends a session, and only a few
// at a time, so anonymous or piled-up requests cannot spend the server's
// CPU and memory on parsing workbooks.
func TestAC05AnUploadIsPreparedOnlyWithASessionAndAFewAtATime(t *testing.T) {
	f := newOrgFixture(t, testdb.New(t), preparingRoutes)
	srv := f.srv.(*server)
	body := map[string]any{"file": []byte("workbook")}

	t.Run("AC-05/no session cookie is refused before the upload is read", func(t *testing.T) {
		prepares.Store(0)
		expectError(t, f.client(t).do(http.MethodPost, "/api/v1/prepared", body), http.StatusUnauthorized, "no_session")
		if n := prepares.Load(); n != 0 {
			t.Errorf("prepare ran %d times for a request with no session", n)
		}
	})
	t.Run("AC-05/the real import refuses no session before reading", func(t *testing.T) {
		g := newOrgFixture(t, f.pool, nil)
		resp := g.client(t).do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": []byte("not a workbook")})
		expectError(t, resp, http.StatusUnauthorized, "no_session")
	})
	t.Run("AC-05/a session cookie lets the upload be read", func(t *testing.T) {
		prepares.Store(0)
		c := f.client(t)
		c.cookies[devSessionCookie] = &http.Cookie{Name: devSessionCookie, Value: "stale"}
		expectError(t, c.do(http.MethodPost, "/api/v1/prepared", body), http.StatusUnauthorized, "no_session")
		if n := prepares.Load(); n != 1 {
			t.Errorf("prepare ran %d times, want 1", n)
		}
	})
	t.Run("AC-05/a request waiting for a slot gives up when it ends", func(t *testing.T) {
		prepares.Store(0)
		for range cap(srv.prepareSlots) {
			srv.prepareSlots <- struct{}{}
		}
		defer func() {
			for range cap(srv.prepareSlots) {
				<-srv.prepareSlots
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/prepared", strings.NewReader(`{"file":""}`))
		req.Host = f.host
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: devSessionCookie, Value: "stale"})
		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() { srv.ServeHTTP(rec, req); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the request still waits for a slot after its context ended")
		}
		expectError(t, rec.Result(), http.StatusServiceUnavailable, "unavailable")
		if n := prepares.Load(); n != 0 {
			t.Errorf("prepare ran %d times with every slot taken", n)
		}
	})
	t.Run("AC-05/a slot is given back after each upload", func(t *testing.T) {
		if cap(srv.prepareSlots) == 0 {
			t.Fatal("prepare is not bounded")
		}
		c := f.client(t)
		c.cookies[devSessionCookie] = &http.Cookie{Name: devSessionCookie, Value: "stale"}
		for range cap(srv.prepareSlots) + 1 {
			c.cookies[devSessionCookie] = &http.Cookie{Name: devSessionCookie, Value: "stale"}
			expectError(t, c.do(http.MethodPost, "/api/v1/prepared", body), http.StatusUnauthorized, "no_session")
		}
		if n := len(srv.prepareSlots); n != 0 {
			t.Errorf("%d slots still taken", n)
		}
	})
}
