package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
)

// countingPinger reports success and counts how often the handler pinged it.
type countingPinger struct{ calls atomic.Int32 }

func (p *countingPinger) Ping(context.Context) error {
	p.calls.Add(1)
	return nil
}

// hangingPinger models a database that never answers: it returns only when
// the context it was given ends.
type hangingPinger struct{}

func (hangingPinger) Ping(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// VEIN-001 goal: methods other than GET are refused on /healthz, and a
// refused request does not reach the database.
func TestHealthzRefusesEveryNonGetMethod(t *testing.T) {
	methods := []string{
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
		http.MethodOptions,
		http.MethodTrace,
	}
	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			db := &countingPinger{}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(method, "/healthz", nil)

			httpapi.New(db).ServeHTTP(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
			}
			if allow := rec.Header().Get("Allow"); !strings.Contains(allow, http.MethodGet) {
				t.Errorf("Allow = %q, want it to list GET", allow)
			}
			if n := db.calls.Load(); n != 0 {
				t.Errorf("database pinged %d times for a refused %s, want 0", n, method)
			}
		})
	}
}

// VEIN-001 goal: a GET answers from a fresh database ping, so the 200 is
// earned by the ping rather than returned unconditionally.
func TestHealthzGetPingsTheDatabase(t *testing.T) {
	db := &countingPinger{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	httpapi.New(db).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if n := db.calls.Load(); n != 1 {
		t.Errorf("database pinged %d times, want 1", n)
	}
}

// VEIN-001 goal: 503 {"status":"unavailable"} when the database does not
// ping, including a database that never answers. The request context has no
// deadline, so only the handler can bound the ping.
func TestHealthzAnswers503WhenTheDatabaseNeverAnswers(t *testing.T) {
	const budget = 10 * time.Second

	reqCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel) // releases the handler goroutine if the test fails
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil).WithContext(reqCtx)

	// Buffered, so the handler goroutine never blocks if the test has given up.
	done := make(chan struct{}, 1)
	go func() {
		httpapi.New(hangingPinger{}).ServeHTTP(rec, req)
		done <- struct{}{}
	}()

	select {
	case <-done:
	case <-time.After(budget):
		t.Fatalf("no answer within %s while the database hangs; want 503", budget)
	}

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"unavailable"}` {
		t.Errorf("body = %s, want %s", got, `{"status":"unavailable"}`)
	}
}
