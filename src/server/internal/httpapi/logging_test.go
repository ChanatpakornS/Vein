package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// Every line logged for a request carries the request's own ID, sent back
// in X-Request-ID, its organisation, and once signed in the caller's
// internal ID and their session's ID, which stays the same across the
// session's requests. A client's own X-Request-ID is ignored.
func TestRequestLinesCarryTheRequestAndSessionIDs(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, testRoutes(route{method: http.MethodGet, path: "/api/v1/test/log", access: signedIn,
		handle: func(c *call) (int, any, error) {
			logging.Info(c.ctx, "test: probe")
			return http.StatusNoContent, nil, nil
		}}))
	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.signedIn(t, p)
	c.header = http.Header{logging.RequestIDHeader: {"client-chosen"}}
	logs := recordJSONLog(t)

	first, second := c.do(http.MethodGet, "/api/v1/test/log", nil), c.do(http.MethodGet, "/api/v1/test/log", nil)
	var probes []map[string]any
	for _, line := range logs() {
		if line["msg"] == "test: probe" {
			probes = append(probes, line)
		}
	}
	if len(probes) != 2 {
		t.Fatalf("probe lines = %d, want 2", len(probes))
	}
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	for i, resp := range []*http.Response{first, second} {
		id := resp.Header.Get(logging.RequestIDHeader)
		if !uuid.MatchString(id) {
			t.Errorf("request %d: X-Request-ID = %q, want a server-made UUID", i, id)
		}
		got := probes[i]
		if got[logging.RequestIDKey] != id {
			t.Errorf("request %d: request_id = %q, want the header's %q", i, got[logging.RequestIDKey], id)
		}
		if got[logging.OrgKey] != f.org.ID || got[logging.UserKey] != p.ID {
			t.Errorf("request %d: org, user = %q, %q; want %q, %q", i, got[logging.OrgKey], got[logging.UserKey], f.org.ID, p.ID)
		}
		corr, _ := got[logging.CorrelationIDKey].(string)
		if !uuid.MatchString(corr) || corr == c.cookies[devSessionCookie].Value {
			t.Errorf("request %d: correlation_id = %q, want the session's row ID", i, got[logging.CorrelationIDKey])
		}
		for k, v := range got {
			if s, _ := v.(string); k != "time" && (strings.Contains(s, p.StaffID) || strings.Contains(s, p.Name)) {
				t.Errorf("request %d: line %v holds the person's staff ID or name", i, got)
			}
		}
	}
	if probes[0][logging.RequestIDKey] == probes[1][logging.RequestIDKey] {
		t.Error("two requests share a request_id")
	}
	if probes[0][logging.CorrelationIDKey] != probes[1][logging.CorrelationIDKey] {
		t.Error("two requests of one session have different correlation_ids")
	}
}

// recordJSONLog makes the process-wide slog default a JSON logger, as
// vein-api builds it, for the rest of the test, and returns a function that
// decodes its lines. The caller must not run in parallel.
func recordJSONLog(t *testing.T) func() []map[string]any {
	t.Helper()
	var mu sync.Mutex
	var buf bytes.Buffer
	l, err := logging.New(lockedWriter{&mu, &buf}, logging.Options{Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	prev := slog.Default()
	slog.SetDefault(l)
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func() []map[string]any {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		var lines []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			var m map[string]any
			if err := json.Unmarshal([]byte(line), &m); err != nil {
				t.Fatalf("line %q is not JSON: %v", line, err)
			}
			lines = append(lines, m)
		}
		return lines
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
