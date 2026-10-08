package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func newRecorder() *httptest.ResponseRecorder { return httptest.NewRecorder() }

// testRoutes are the API's routes plus routes that exercise the dispatcher.
func testRoutes(extra ...route) []route {
	return append(slices.Clone(routes), extra...)
}

// AC-58: permissions are enforced on the server, by the dispatcher, for
// every route by its declared access.
func TestAC58TheDispatcherEnforcesEachRoutesAccess(t *testing.T) {
	pool := testdb.New(t)
	ok := func(*call) (int, any, error) { return http.StatusOK, map[string]bool{"ok": true}, nil }
	var unit string // the unit the permitted route acts on, set per case
	f := newOrgFixture(t, pool, testRoutes(
		route{method: http.MethodGet, path: "/api/v1/test/member", access: member, handle: ok},
		route{method: http.MethodGet, path: "/api/v1/test/permitted", access: permitted, perm: rbac.ManageRoles,
			handle: func(c *call) (int, any, error) {
				if err := c.authorize(unit); err != nil {
					return 0, nil, err
				}
				return http.StatusOK, map[string]bool{"ok": true}, nil
			}},
		route{method: http.MethodGet, path: "/api/v1/test/forgets", access: permitted, perm: rbac.ManageRoles, handle: ok},
	))
	other := newOrgFixture(t, pool, nil)

	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	annClient := f.signedIn(t, ann)
	f.assign(t, ann.ID, f.surgery.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})

	t.Run("AC-58/no session is refused before the handler runs", func(t *testing.T) {
		expectError(t, f.client(t).do(http.MethodGet, "/api/v1/test/member", nil), http.StatusUnauthorized, "no_session")
	})
	t.Run("AC-09/a person who must still set a password reaches only the session routes", func(t *testing.T) {
		bee := f.addPerson(t, "N0002", "Bee", f.ward.ID)
		c := f.client(t)
		c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": bee.StaffID, "code": f.invite(t, bee.ID)}, http.StatusOK)
		expectError(t, c.do(http.MethodGet, "/api/v1/test/member", nil), http.StatusForbidden, "password_required")
		c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
	})
	t.Run("AC-58/a member route answers a member", func(t *testing.T) {
		annClient.mustDo(http.MethodGet, "/api/v1/test/member", nil, http.StatusOK)
	})
	for _, tc := range []struct {
		name   string
		unit   *string
		status int
		code   string
	}{
		{"AC-06/the permission held at an ancestor applies below it", &f.ward.ID, http.StatusOK, ""},
		{"AC-06/the permission held below does not apply above", &f.org.RootUnitID, http.StatusForbidden, "forbidden"},
		{"AC-58/a unit of another organisation is not found", &other.ward.ID, http.StatusNotFound, "not_found"},
		{"AC-58/a malformed unit ID is not found", new(string), http.StatusNotFound, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unit = *tc.unit
			if tc.code == "" {
				annClient.mustDo(http.MethodGet, "/api/v1/test/permitted", nil, tc.status)
				return
			}
			expectError(t, annClient.do(http.MethodGet, "/api/v1/test/permitted", nil), tc.status, tc.code)
		})
	}
	t.Run("AC-58/a permitted route that never calls authorize answers 500 and logs it", func(t *testing.T) {
		logs := captureLog(t)
		expectError(t, annClient.do(http.MethodGet, "/api/v1/test/forgets", nil), http.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "returned without calling authorize") {
			t.Errorf("log = %q, want the missing authorize named", logs.String())
		}
	})
}

// An error the API does not know is logged and never shown (README rule 10).
func TestUnmappedErrorsAreLoggedNeverShown(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, testRoutes(route{method: http.MethodGet, path: "/api/v1/test/broken", access: public,
		handle: func(*call) (int, any, error) {
			return 0, nil, errors.New(`insert: duplicate key value (staff_id)=(N0001 Somchai)`)
		}}))
	logs := captureLog(t)
	resp := f.client(t).do(http.MethodGet, "/api/v1/test/broken", nil)
	b := readBody(t, resp)
	if resp.StatusCode != http.StatusInternalServerError || string(bytes.TrimSpace(b)) != `{"error":{"code":"internal"}}` {
		t.Errorf("response = %d %s, want 500 with only the code internal", resp.StatusCode, b)
	}
	if !strings.Contains(logs.String(), "N0001 Somchai") || !strings.Contains(logs.String(), "/api/v1/test/broken") {
		t.Errorf("log = %q, want the error and the route", logs.String())
	}
}

// A handler works under its request's context, so a request whose client
// has gone, or whose deadline has passed, stops waiting on the database, and
// serve's deferred pool close is never held up (VEIN-011).
func TestAHandlerStopsWhenItsRequestEnds(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, testRoutes(route{method: http.MethodGet, path: "/api/v1/test/slow", access: public,
		handle: func(c *call) (int, any, error) {
			_, err := c.tx.Exec(c.ctx, "SELECT pg_sleep(30)")
			return http.StatusOK, nil, err
		}}))
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/test/slow", nil)
	req.Host = f.host
	rec := newRecorder()
	done := make(chan struct{})
	start := time.Now()
	go func() { defer close(done); f.srv.ServeHTTP(rec, req) }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the handler was still waiting 10s after its request was cancelled")
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	expectError(t, rec.Result(), http.StatusServiceUnavailable, "unavailable")
}

// The route table and openapi.json, the contract the app's types are
// generated from, name the same routes with the same access (A6).
func TestRoutesMatchTheContract(t *testing.T) {
	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Servers []struct {
			URL string `json:"url"`
		} `json:"servers"`
		Paths map[string]map[string]struct {
			Access     string `json:"x-vein-access"`
			Permission string `json:"x-vein-permission"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	if len(doc.Servers) != 1 || doc.Servers[0].URL != "/api/v1" {
		t.Fatalf("openapi.json servers = %+v, want one, /api/v1", doc.Servers)
	}
	var documented, served []string
	for path, ops := range doc.Paths {
		for method, op := range ops {
			documented = append(documented, strings.ToUpper(method)+" /api/v1"+path+" "+op.Access+" "+op.Permission)
		}
	}
	for _, rt := range routes {
		if rt.access == permitted && rt.perm == "" || rt.access != permitted && rt.perm != "" {
			t.Errorf("route %s %s: access %s with permission %q; want a permission exactly when permitted", rt.method, rt.path, rt.access, rt.perm)
		}
		served = append(served, rt.method+" "+rt.path+" "+string(rt.access)+" "+string(rt.perm))
	}
	sort.Strings(documented)
	sort.Strings(served)
	if !slices.Equal(documented, served) {
		t.Errorf("openapi.json documents\n  %s\nthe route table serves\n  %s", strings.Join(documented, "\n  "), strings.Join(served, "\n  "))
	}
}

// captureLog routes the default slog logger into a buffer for the rest of
// the test, then restores slog and log.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	prevLogger, prevWriter, prevFlags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(prevLogger)
		log.SetOutput(prevWriter)
		log.SetFlags(prevFlags)
	})
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	return &buf
}
