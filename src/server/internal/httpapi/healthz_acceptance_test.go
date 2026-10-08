package httpapi_test

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

// VEIN-001 round 2: every 503 records its cause. The ping error goes to the
// default slog logger at ERROR, under the request's context, before the
// status is written, and the body stays {"status":"unavailable"}.
//
// These subtests swap the process-wide slog default, so they must not call
// t.Parallel.
func TestHealthzLogsTheCauseOfEvery503(t *testing.T) {
	const reqID = "req-42"
	refused := errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")
	tests := []struct {
		name      string
		db        httpapi.Pinger
		deadline  time.Duration // 0: the request carries no deadline of its own
		wantCause error
	}{
		{"ping fails", fakePinger{err: refused}, 0, refused},
		{"ping times out", hangingPinger{}, 50 * time.Millisecond, context.DeadlineExceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := recordDefaultLog(t)
			ctx := context.WithValue(context.Background(), reqIDKey{}, reqID)
			if tt.deadline > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.deadline)
				t.Cleanup(cancel)
			}
			w := &orderWriter{ResponseRecorder: httptest.NewRecorder(), logs: logs, atFirstWrite: -1}
			req := httptest.NewRequest(http.MethodGet, "/healthz", nil).WithContext(ctx)

			httpapi.New(tt.db).ServeHTTP(w, req)

			if w.Code != http.StatusServiceUnavailable {
				t.Errorf("status = %d, want %d", w.Code, http.StatusServiceUnavailable)
			}
			if got := strings.TrimSpace(w.Body.String()); got != `{"status":"unavailable"}` {
				t.Errorf("body = %s, want %s with the cause kept out of it", got, `{"status":"unavailable"}`)
			}
			records := logs.snapshot()
			if len(records) != 1 {
				t.Fatalf("logged %d records, want 1: %+v", len(records), records)
			}
			r := records[0]
			if r.level != slog.LevelError {
				t.Errorf("level = %s, want %s", r.level, slog.LevelError)
			}
			if !r.mentions(tt.wantCause.Error()) {
				t.Errorf("record = %+v, want it to carry the cause %q", r, tt.wantCause)
			}
			if w.atFirstWrite != 1 {
				t.Errorf("records logged before the status was written = %d, want 1", w.atFirstWrite)
			}
			if r.reqID != reqID {
				t.Errorf("request ID seen by the log handler = %v, want %q: log under the request's context", r.reqID, reqID)
			}
		})
	}
}

// reqIDKey carries a request-scoped value, such as a request ID, that a
// context-aware log handler would attach to the record.
type reqIDKey struct{}

// loggedRecord is one slog record as the default handler received it.
type loggedRecord struct {
	level slog.Level
	msg   string
	attrs map[string]string
	reqID any // the reqIDKey value in the context the record was logged under
}

// mentions reports whether the message or any attribute contains s.
func (r loggedRecord) mentions(s string) bool {
	if strings.Contains(r.msg, s) {
		return true
	}
	for _, v := range r.attrs {
		if strings.Contains(v, s) {
			return true
		}
	}
	return false
}

// recordingHandler is a slog.Handler that keeps every record it handles.
type recordingHandler struct {
	mu      sync.Mutex
	records []loggedRecord
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordingHandler) Handle(ctx context.Context, r slog.Record) error {
	rec := loggedRecord{level: r.Level, msg: r.Message, attrs: map[string]string{}, reqID: ctx.Value(reqIDKey{})}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.String()
		return true
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, rec)
	return nil
}

// WithAttrs and WithGroup complete the slog.Handler interface; the code under
// test logs through the default logger without either.
func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordingHandler) WithGroup(string) slog.Handler      { return h }

func (h *recordingHandler) snapshot() []loggedRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]loggedRecord(nil), h.records...)
}

// recordDefaultLog installs a recordingHandler as the process-wide slog
// default for the rest of the test, then restores slog and the log package,
// which slog.SetDefault also redirects. The caller must not run in parallel.
func recordDefaultLog(t *testing.T) *recordingHandler {
	t.Helper()
	prevLogger, prevWriter, prevFlags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(prevLogger)
		log.SetOutput(prevWriter)
		log.SetFlags(prevFlags)
	})
	h := &recordingHandler{}
	slog.SetDefault(slog.New(h))
	return h
}

// orderWriter notes how many records had been logged when the handler first
// wrote any part of the response.
type orderWriter struct {
	*httptest.ResponseRecorder
	logs         *recordingHandler
	atFirstWrite int // -1 until the first WriteHeader or Write
}

func (w *orderWriter) mark() {
	if w.atFirstWrite < 0 {
		w.atFirstWrite = len(w.logs.snapshot())
	}
}

func (w *orderWriter) WriteHeader(code int) {
	w.mark()
	w.ResponseRecorder.WriteHeader(code)
}

func (w *orderWriter) Write(b []byte) (int, error) {
	w.mark()
	return w.ResponseRecorder.Write(b)
}

func (w *orderWriter) WriteString(s string) (int, error) {
	w.mark()
	return w.ResponseRecorder.WriteString(s)
}
