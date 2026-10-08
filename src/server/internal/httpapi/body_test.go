package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// A client trickling a request body holds no database connection while it
// does, and is cut off once the body's read deadline passes, so slow clients
// cannot starve the pool every organisation shares.
func TestASlowBodyHoldsNoDatabaseConnection(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	cfg := pool.Config()
	cfg.MaxConns = 1
	one, err := db.OpenAppConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(one.Close)
	ts := httptest.NewServer(newServer(Deps{Pool: one, BaseDomain: testBaseDomain, Hasher: fastHasher,
		BodyTimeout: 500 * time.Millisecond}, routes))
	t.Cleanup(ts.Close)
	logs := captureLog(t)

	slow, err := net.Dial("tcp", ts.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = slow.Close() }) // closed only to clean up
	start := time.Now()
	_, err = fmt.Fprintf(slow, "POST /api/v1/session HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: 64\r\n\r\n{\"staffId\":", f.host)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)

	t.Run("another request is answered while the body trickles", func(t *testing.T) {
		client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
		t.Cleanup(client.CloseIdleConnections)
		req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/org", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = f.host
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET /org while a body trickles: %v; the slow request holds the only connection", err)
		}
		_ = resp.Body.Close() // only the status matters
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET /org = %d, want 200", resp.StatusCode)
		}
	})
	t.Run("the slow request is cut off at its read deadline", func(t *testing.T) {
		if err := slow.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(slow), nil)
		if err != nil {
			t.Fatalf("no answer within 5s: %v", err)
		}
		_ = resp.Body.Close() // only the status matters
		if resp.StatusCode < 400 {
			t.Errorf("the slow request = %d, want a refusal", resp.StatusCode)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("cut off after %v, want soon after the 500ms deadline", took)
		}
		if !strings.Contains(logs.String(), "/api/v1/session") {
			t.Errorf("log = %q, want the failed read logged with its route", logs.String())
		}
	})
}

// failingBody reads some bytes, then fails, as a connection reset does.
type failingBody struct{ r io.Reader }

func (b failingBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if errors.Is(err, io.EOF) {
		return n, errors.New("read tcp: connection reset by peer (marker 4711)")
	}
	return n, err
}

// The body of a request is a JSON object of at most maxBodyBytes: an oversize
// body is too large, a malformed one a bad request, and a failure to read it
// is the server's, logged.
func TestDecodeTellsTheBodysRefusalsApart(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	post := func(body io.Reader) *http.Response {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/session", body)
		req.Host = f.host
		req.Header.Set("Content-Type", "application/json")
		rec := newRecorder()
		f.srv.ServeHTTP(rec, req)
		return rec.Result()
	}
	t.Run("a 70 KiB body is too large", func(t *testing.T) {
		big := `{"staffId":"N1","password":"` + strings.Repeat("x", 70<<10) + `"}`
		expectError(t, post(strings.NewReader(big)), http.StatusRequestEntityTooLarge, "payload_too_large")
	})
	t.Run("a body of exactly maxBodyBytes is read", func(t *testing.T) {
		prefix := `{"staffId":"N1","password":"`
		body := prefix + strings.Repeat("x", maxBodyBytes-len(prefix)-2) + `"}`
		expectError(t, post(strings.NewReader(body)), http.StatusUnauthorized, "invalid_credentials")
	})
	t.Run("malformed JSON is a bad request", func(t *testing.T) {
		for _, b := range []string{``, `{"staffId":`, `{"staffId":1}`, `null x`} {
			expectError(t, post(strings.NewReader(b)), http.StatusBadRequest, "bad_request")
		}
	})
	t.Run("a failed read is internal and logged", func(t *testing.T) {
		logs := captureLog(t)
		expectError(t, post(failingBody{strings.NewReader(`{"staffId":`)}), http.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "marker 4711") {
			t.Errorf("log = %q, want the read error", logs.String())
		}
	})
}

// A request whose deadline passes answers unavailable and is logged, since a
// slow database is the server's to fix; one whose client went away is not.
func TestAnExpiredDeadlineIsLoggedACancelledRequestIsNot(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, testRoutes(route{method: http.MethodGet, path: "/api/v1/test/slow", access: public,
		handle: func(c *call) (int, any, error) {
			_, err := c.tx.Exec(c.ctx, "SELECT pg_sleep(30)")
			return http.StatusOK, nil, err
		}}))
	for _, tc := range []struct {
		name   string
		end    func() (context.Context, context.CancelFunc)
		logged bool
	}{
		{"deadline exceeded", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 300*time.Millisecond)
		}, true},
		{"cancelled", func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(300*time.Millisecond, cancel)
			return ctx, cancel
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLog(t)
			ctx, cancel := tc.end()
			defer cancel()
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/test/slow", nil)
			req.Host = f.host
			rec := newRecorder()
			f.srv.ServeHTTP(rec, req)
			expectError(t, rec.Result(), http.StatusServiceUnavailable, "unavailable")
			if got := strings.Contains(logs.String(), "/api/v1/test/slow"); got != tc.logged {
				t.Errorf("logged = %v, want %v; log %q", got, tc.logged, logs.String())
			}
		})
	}
}

// Every operation that reads a body says so in the contract and lists 400
// and 413, and setPassword lists 429 for the sign-in lock.
func TestTheContractListsTheBodysRefusals(t *testing.T) {
	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string                     `json:"operationId"`
			RequestBody json.RawMessage            `json:"requestBody"`
			Responses   map[string]json.RawMessage `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	for _, rt := range routes {
		op, ok := doc.Paths[strings.TrimPrefix(rt.path, "/api/v1")][strings.ToLower(rt.method)]
		if !ok {
			continue // TestRoutesMatchTheContract reports it
		}
		if reads, documented := rt.body != nil, op.RequestBody != nil; reads != documented {
			t.Errorf("%s %s: reads a body %v, contract has a requestBody %v", rt.method, rt.path, reads, documented)
		}
		if rt.body == nil {
			continue
		}
		for _, status := range []string{"400", "413"} {
			if _, ok := op.Responses[status]; !ok {
				t.Errorf("%s %s reads a body; the contract lists no %s", rt.method, rt.path, status)
			}
		}
	}
	ops := doc.Paths["/session/password"]["put"].Responses
	if _, ok := ops["429"]; !ok {
		t.Errorf("setPassword lists %v, want 429", slices.Sorted(maps.Keys(ops)))
	}
}

// The body's read deadline ends with the body: a handler that runs past it
// keeps its request, since net/http clears the deadline once the body is
// read, before its background read of the connection, whose timing out
// would cancel the request.
func TestAHandlerMayRunPastTheBodysReadDeadline(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	ts := httptest.NewServer(newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher,
		BodyTimeout: 200 * time.Millisecond}, testRoutes(route{method: http.MethodPost, path: "/api/v1/test/slow-after-body",
		access: public, body: bodyOf[map[string]string], handle: func(c *call) (int, any, error) {
			_, err := c.tx.Exec(c.ctx, "SELECT pg_sleep(0.8)")
			return http.StatusNoContent, nil, err
		}})))
	t.Cleanup(ts.Close)
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/test/slow-after-body", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = f.host
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b := readBody(t, resp)
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("response = %d %s, want 204", resp.StatusCode, b)
	}
}
