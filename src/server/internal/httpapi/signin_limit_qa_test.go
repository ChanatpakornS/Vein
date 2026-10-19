package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance tests for AC-68 (VEIN-142): the boundaries the story and
// the plan name that the developer's tests leave open.

// TestAC68QARefusalComesAfterTheOrgAndBeforeTheBody: an unknown host still
// answers 404 from a refused address, and a refused address gets 429 locked
// even for a body the route could not read.
func TestAC68QARefusalComesAfterTheOrgAndBeforeTheBody(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 2)
	ward := f.clientAt(t, "203.0.113.7:50000")
	for range 2 {
		expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY", "password": "guess"}),
			http.StatusUnauthorized, "invalid_credentials")
	}
	until := f.clock.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)

	t.Run("AC-68/an unknown organisation's host still answers 404", func(t *testing.T) {
		other := f.clientAt(t, "203.0.113.7:50001")
		other.host = "no-such-org-" + randomHex(t, 4) + "." + testBaseDomain
		resp := other.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY", "password": "guess"})
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("unknown host from a refused address = %d %s, want 404", resp.StatusCode, readBody(t, resp))
		}
	})
	t.Run("AC-68/a body the route cannot read is refused as locked, before it is read", func(t *testing.T) {
		for _, path := range []string{"/api/v1/session", "/api/v1/session/code"} {
			d := expectError(t, ward.do(http.MethodPost, path, "not an object"), http.StatusTooManyRequests, "locked")
			if d.Params["until"] != until {
				t.Errorf("%s: until = %v, want %s", path, d.Params["until"], until)
			}
		}
	})
}

// TestAC68QAOnlyRefusedSignInsCount: below the limit sign-in works; the
// attempt that reaches the limit is still answered as itself; a request the
// route cannot read is not a failed sign-in; other routes are not limited.
func TestAC68QAOnlyRefusedSignInsCount(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 3)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	annBrowser := f.signedIn(t, ann)
	ward := f.clientAt(t, "203.0.113.7:50000")

	t.Run("AC-68/unreadable sign-in bodies are not counted", func(t *testing.T) {
		for range 5 {
			resp := ward.do(http.MethodPost, "/api/v1/session", "not an object")
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("unreadable body = %d %s, want 400", resp.StatusCode, readBody(t, resp))
			}
		}
	})
	t.Run("AC-68/one below the limit the address still signs in", func(t *testing.T) {
		for _, staffID := range []string{"NOBODY1", "NOBODY2"} {
			expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": staffID, "password": "guess"}),
				http.StatusUnauthorized, "invalid_credentials")
		}
		ward.mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}, http.StatusOK)
	})
	t.Run("AC-68/the failure that reaches the limit is answered as itself, the next is locked", func(t *testing.T) {
		expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY3", "password": "guess"}),
			http.StatusUnauthorized, "invalid_credentials")
		expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY4", "password": "guess"}),
			http.StatusTooManyRequests, "locked")
	})
	t.Run("AC-68/routes other than sign-in are not refused", func(t *testing.T) {
		ward.mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK)
		// Ward is signed in from the success above; its session still works.
		ward.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
		annBrowser.remote = "203.0.113.7:50002"
		annBrowser.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
	})
}

// TestAC68QAAPersonLockedRefusalCountsAgainstTheAddress: a sign-in refused
// because the person is locked counts against the address like a wrong
// secret.
func TestAC68QAAPersonLockedRefusalCountsAgainstTheAddress(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 2)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	f.signedIn(t, ann)
	// Ann's own lock, each wrong password from its own address.
	for i := range auth.MaxFailedAttempts {
		expectError(t, f.clientAt(t, fmt.Sprintf("198.51.100.%d:1", i+1)).do(http.MethodPost, "/api/v1/session",
			map[string]string{"staffId": "N0001", "password": "wrong password"}), http.StatusUnauthorized, "invalid_credentials")
	}
	ward := f.clientAt(t, "203.0.113.7:50000")
	for range 2 {
		expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}),
			http.StatusTooManyRequests, "locked")
	}
	t.Run("AC-68/two locked answers reach the address limit of 2", func(t *testing.T) {
		expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY", "password": "guess"}),
			http.StatusTooManyRequests, "locked")
	})
	t.Run("AC-68/a fresh address with an unknown staff ID is still answered invalid_credentials", func(t *testing.T) {
		expectError(t, f.clientAt(t, "192.0.2.77:1").do(http.MethodPost, "/api/v1/session",
			map[string]string{"staffId": "NOBODY", "password": "guess"}), http.StatusUnauthorized, "invalid_credentials")
	})
}

// TestAC68QAAddressKeys: an IPv6 client counts under its /64, another /64
// apart; an IPv4-mapped IPv6 peer counts as the IPv4 address.
func TestAC68QAAddressKeys(t *testing.T) {
	pool := testdb.New(t)
	base := newOrgFixture(t, pool, nil)
	ann := base.addPerson(t, "N0001", "Ann", base.ward.ID)
	base.signedIn(t, ann)
	fail := func(c *client) *http.Response {
		return c.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY", "password": "guess"})
	}
	signIn := func(c *client) *http.Response {
		return c.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword})
	}

	t.Run("AC-68/two hosts in one IPv6 /64 count together; another /64 does not", func(t *testing.T) {
		f := withSignInLimit(base, 2)
		expectError(t, fail(f.clientAt(t, "[2001:db8:1:2::a]:1")), http.StatusUnauthorized, "invalid_credentials")
		expectError(t, fail(f.clientAt(t, "[2001:db8:1:2:ffff::b]:1")), http.StatusUnauthorized, "invalid_credentials")
		expectError(t, signIn(f.clientAt(t, "[2001:db8:1:2::c]:1")), http.StatusTooManyRequests, "locked")
		if resp := signIn(f.clientAt(t, "[2001:db8:1:3::a]:1")); resp.StatusCode != http.StatusOK {
			t.Errorf("another /64 = %d %s, want 200", resp.StatusCode, readBody(t, resp))
		}
	})
	t.Run("AC-68/an IPv4-mapped IPv6 peer counts as its IPv4 address", func(t *testing.T) {
		f := withSignInLimit(base, 2)
		expectError(t, fail(f.clientAt(t, "203.0.113.9:1")), http.StatusUnauthorized, "invalid_credentials")
		expectError(t, fail(f.clientAt(t, "[::ffff:203.0.113.9]:1")), http.StatusUnauthorized, "invalid_credentials")
		expectError(t, signIn(f.clientAt(t, "203.0.113.9:2")), http.StatusTooManyRequests, "locked")
	})
}

// TestAC68QAReachingTheLimitLogsTheRoute: the one warning names the route
// and the address, and the code route logs too.
func TestAC68QAReachingTheLimitLogsTheRoute(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 1)
	logs := recordJSONLog(t)
	expectError(t, f.clientAt(t, "203.0.113.8:1").do(http.MethodPost, "/api/v1/session/code",
		map[string]string{"staffId": "SPRAYED", "code": "00000-00000"}), http.StatusUnauthorized, "invalid_credentials")
	var lines []map[string]any
	for _, line := range logs() {
		if msg, _ := line["msg"].(string); strings.HasPrefix(msg, "api: too many failed sign-ins") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 || lines[0]["route"] != "/api/v1/session/code" || lines[0]["client_addr"] != "203.0.113.8" || lines[0]["level"] != "WARN" {
		t.Fatalf("AC-68: lines = %v, want one WARN for /api/v1/session/code from 203.0.113.8", lines)
	}
	for k, v := range lines[0] {
		if s, ok := v.(string); ok && (strings.Contains(s, "SPRAYED") || strings.Contains(s, "00000-00000")) {
			t.Errorf("AC-68: field %s = %q carries the staff ID or the code", k, s)
		}
	}
}

// TestAC68QAOneClockReadingPerSignIn (round 2): a sign-in reads the clock
// once, so the window a failure opens starts at the same moment its
// refusal check ran, on both routes, whether it fails, succeeds or is
// refused.
func TestAC68QAOneClockReadingPerSignIn(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	f.signedIn(t, ann)
	start := f.clock.Now()
	var reads int
	stepping := func() time.Time {
		reads++
		now := f.clock.Now()
		f.clock.advance(10 * time.Minute)
		return now
	}
	f.srv = newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: stepping,
		SignInLimit: 1, SignInWindow: 15 * time.Minute}, routes)

	t.Run("AC-68/a success reads the clock once", func(t *testing.T) {
		reads = 0
		f.clientAt(t, "198.51.100.9:40000").mustDo(http.MethodPost, "/api/v1/session",
			map[string]string{"staffId": "N0001", "password": testPassword}, http.StatusOK)
		if reads != 1 {
			t.Errorf("clock read %d times, want 1", reads)
		}
	})
	ward := f.clientAt(t, "203.0.113.7:50000")
	failedAt := f.clock.Now()
	t.Run("AC-68/a failure on the code route reads the clock once", func(t *testing.T) {
		reads = 0
		expectError(t, ward.do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "NOBODY", "code": "00000-00000"}),
			http.StatusUnauthorized, "invalid_credentials")
		if reads != 1 {
			t.Errorf("clock read %d times, want 1", reads)
		}
	})
	t.Run("AC-68/the refusal's until is the window from the failure's one reading", func(t *testing.T) {
		reads = 0
		want := failedAt.Add(15 * time.Minute).UTC().Format(time.RFC3339)
		d := expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}),
			http.StatusTooManyRequests, "locked")
		if d.Params["until"] != want {
			t.Errorf("until = %v, want %s (start %s)", d.Params["until"], want, start.UTC().Format(time.RFC3339))
		}
		if reads != 1 {
			t.Errorf("refused sign-in read the clock %d times, want 1", reads)
		}
	})
	if n := f.failedAttempts(t, ann.ID); n != 0 {
		t.Errorf("AC-68: Ann's own failed count = %d after an address refusal, want 0", n)
	}
}
