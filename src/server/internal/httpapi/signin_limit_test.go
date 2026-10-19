package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// withSignInLimit returns f with a server that refuses a client address
// after limit failed sign-ins in 15 minutes, behind the trusted proxies.
func withSignInLimit(f orgFixture, limit int, trusted ...netip.Prefix) orgFixture {
	f.srv = newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now,
		SignInLimit: limit, SignInWindow: 15 * time.Minute, TrustedProxies: trusted}, routes)
	return f
}

// clientAt returns a browser whose requests come from remote, an
// address and port.
func (f orgFixture) clientAt(t *testing.T, remote string) *client {
	c := f.client(t)
	c.remote = remote
	return c
}

// failedAttempts returns person personID's count of failed sign-ins.
func (f orgFixture) failedAttempts(t *testing.T, personID string) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT failed_attempts FROM credentials WHERE person_id = $1", personID).Scan(&n)
	})
	return n
}

// signInAttempt is one sign-in a browser sends.
type signInAttempt struct {
	path string
	body map[string]string
}

func passwordAttempt(staffID, password string) signInAttempt {
	return signInAttempt{"/api/v1/session", map[string]string{"staffId": staffID, "password": password}}
}

func codeAttempt(staffID, code string) signInAttempt {
	return signInAttempt{"/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}}
}

// AC-68: failed sign-ins from one address, across any staff IDs, count
// together; past the limit every sign-in from the address is refused, with
// one answer whether or not the staff ID exists, until the window ends.
// Another address is not refused.
func TestAC68SignInIsRefusedFromAnAddressPastTheLimit(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 5)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	f.signedIn(t, ann)
	bee := f.addPerson(t, "N0002", "Bee", f.ward.ID)
	beeCode := f.invite(t, bee.ID)
	ward := f.clientAt(t, "203.0.113.7:50000")
	until := f.clock.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)

	t.Run("AC-68/failed sign-ins across staff IDs and both routes count together", func(t *testing.T) {
		for _, a := range []signInAttempt{
			passwordAttempt("N0001", "wrong password"), passwordAttempt("NOBODY1", "wrong password"),
			codeAttempt("N0002", "00000-00000"), passwordAttempt("NOBODY2", "wrong password"), codeAttempt("NOBODY3", "00000-00000"),
		} {
			expectError(t, ward.do(http.MethodPost, a.path, a.body), http.StatusUnauthorized, "invalid_credentials")
		}
	})
	annFailed := f.failedAttempts(t, ann.ID)
	t.Run("AC-68/then every sign-in from the address is refused alike, whether or not the staff ID exists", func(t *testing.T) {
		var first string
		for i, a := range []signInAttempt{
			passwordAttempt("N0001", testPassword), passwordAttempt("NOBODY4", testPassword),
			codeAttempt("N0002", beeCode), codeAttempt("NOBODY5", beeCode),
		} {
			resp := ward.do(http.MethodPost, a.path, a.body)
			b := string(readBody(t, resp))
			if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(b, `"code":"locked"`) || !strings.Contains(b, `"until":"`+until+`"`) {
				t.Errorf("attempt %d = %d %s, want 429 locked until %s", i, resp.StatusCode, b, until)
			}
			if i == 0 {
				first = b
			} else if b != first {
				t.Errorf("attempt %d answered %s, attempt 0 %s; want one answer", i, b, first)
			}
		}
		if len(ward.cookies) != 0 {
			t.Errorf("refused sign-ins set cookies %v", ward.cookies)
		}
	})
	t.Run("AC-68/a refused attempt never reaches the person's credentials", func(t *testing.T) {
		if got := f.failedAttempts(t, ann.ID); got != annFailed {
			t.Errorf("Ann's failed attempts = %d after the refusals, want %d as before them", got, annFailed)
		}
	})
	t.Run("AC-68/another address signs in", func(t *testing.T) {
		f.clientAt(t, "198.51.100.9:40000").mustDo(http.MethodPost, "/api/v1/session",
			map[string]string{"staffId": "N0001", "password": testPassword}, http.StatusOK)
	})
	t.Run("AC-68/once the window ends the address signs in again, the refused code unused", func(t *testing.T) {
		f.clock.advance(15 * time.Minute)
		ward.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "N0002", "code": beeCode}, http.StatusOK)
	})
}

// AC-68: a sign-in that works does not clear the address's count, so
// knowing one password does not let a spray go on.
func TestAC68ASuccessDoesNotClearTheAddressCount(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 3)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	f.signedIn(t, ann)
	ward := f.clientAt(t, "203.0.113.7:50000")
	for _, staffID := range []string{"NOBODY1", "NOBODY2"} {
		expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": staffID, "password": "guess 1"}),
			http.StatusUnauthorized, "invalid_credentials")
	}
	ward.mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}, http.StatusOK)
	expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY3", "password": "guess 1"}),
		http.StatusUnauthorized, "invalid_credentials")
	expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}),
		http.StatusTooManyRequests, "locked")
}

// AC-68: a person's own lockout works as before when each wrong password
// comes from another address, none of them near the address limit.
func TestAC68APersonsOwnLockoutKeepsWorking(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil) // the default limit
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	f.signedIn(t, ann)
	for i := range auth.MaxFailedAttempts {
		expectError(t, f.clientAt(t, fmt.Sprintf("203.0.113.%d:1", i+1)).do(http.MethodPost, "/api/v1/session",
			map[string]string{"staffId": "N0001", "password": "wrong password"}), http.StatusUnauthorized, "invalid_credentials")
	}
	d := expectError(t, f.clientAt(t, "198.51.100.9:1").do(http.MethodPost, "/api/v1/session",
		map[string]string{"staffId": "N0001", "password": testPassword}), http.StatusTooManyRequests, "locked")
	if want := f.clock.Now().Add(auth.LockoutDuration).UTC().Format(time.RFC3339); d.Params["until"] != want {
		t.Errorf("AC-68: Ann locked until %v, want %s, her own lock", d.Params["until"], want)
	}
}

// AC-68: behind a trusted proxy each client counts under its own address,
// which X-Forwarded-For gives; a client cannot change the address it
// counts under by writing the header itself, behind a proxy or not.
func TestAC68BehindATrustedProxyEachClientCountsApart(t *testing.T) {
	pool := testdb.New(t)
	base := newOrgFixture(t, pool, nil)
	ann := base.addPerson(t, "N0001", "Ann", base.ward.ID)
	base.signedIn(t, ann)
	fail := func(c *client, forwardedFor string) *http.Response {
		c.header = http.Header{"X-Forwarded-For": {forwardedFor}}
		return c.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY", "password": "guess 1"})
	}

	t.Run("AC-68/behind the proxy, one client's failures refuse that client only", func(t *testing.T) {
		f := withSignInLimit(base, 2, netip.MustParsePrefix("10.0.0.0/8"))
		proxy := f.clientAt(t, "10.0.0.1:443")
		for range 2 {
			expectError(t, fail(proxy, "203.0.113.7"), http.StatusUnauthorized, "invalid_credentials")
		}
		expectError(t, fail(proxy, "203.0.113.7"), http.StatusTooManyRequests, "locked")
		expectError(t, fail(proxy, "198.51.100.1, 203.0.113.7"), http.StatusTooManyRequests, "locked")
		proxy.header = http.Header{"X-Forwarded-For": {"198.51.100.9"}}
		proxy.mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}, http.StatusOK)
	})
	t.Run("AC-68/with no proxy trusted, the header changes nothing", func(t *testing.T) {
		f := withSignInLimit(base, 2)
		ward := f.clientAt(t, "203.0.113.7:50000")
		expectError(t, fail(ward, "198.51.100.1"), http.StatusUnauthorized, "invalid_credentials")
		expectError(t, fail(ward, "198.51.100.2"), http.StatusUnauthorized, "invalid_credentials")
		expectError(t, fail(ward, "198.51.100.3"), http.StatusTooManyRequests, "locked")
	})
}

// AC-68: the attempt that brings an address to the limit is logged once,
// with the address and the end of the window, never the staff ID or the
// password.
func TestAC68ReachingTheLimitIsLoggedOnce(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 2)
	ward := f.clientAt(t, "203.0.113.7:50000")
	logs := recordJSONLog(t)
	for range 4 {
		ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "SPRAYED", "password": "guess one"})
	}
	var lines []map[string]any
	for _, line := range logs() {
		if strings.HasPrefix(line["msg"].(string), "api: too many failed sign-ins") {
			lines = append(lines, line)
		}
	}
	until := f.clock.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)
	if len(lines) != 1 || lines[0]["client_addr"] != "203.0.113.7" || lines[0]["until"] != until || lines[0]["level"] != "WARN" {
		t.Fatalf("AC-68: lines = %v, want one WARN naming 203.0.113.7 until %s", lines, until)
	}
	for k, v := range lines[0] {
		if s, ok := v.(string); ok && (strings.Contains(s, "SPRAYED") || strings.Contains(s, "guess one")) {
			t.Errorf("AC-68: field %s = %q carries the staff ID or the password", k, s)
		}
	}
}

// AC-68: a sign-in reads the clock once, so the limit check and the count
// fall in the same window even when time moves during the request, on both
// sign-in routes.
func TestAC68ASignInIsCheckedAndCountedAtOneMoment(t *testing.T) {
	pool := testdb.New(t)
	for _, a := range []signInAttempt{passwordAttempt("NOBODY", "guess"), codeAttempt("NOBODY", "00000-00000")} {
		t.Run("AC-68/"+a.path, func(t *testing.T) {
			f := newOrgFixture(t, pool, nil)
			start := f.clock.Now()
			stepping := func() time.Time {
				now := f.clock.Now()
				f.clock.advance(10 * time.Minute)
				return now
			}
			f.srv = newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: stepping,
				SignInLimit: 1, SignInWindow: 15 * time.Minute}, routes)
			logs := recordJSONLog(t)
			f.clientAt(t, "203.0.113.7:50000").do(http.MethodPost, a.path, a.body)
			until := start.Add(15 * time.Minute).UTC().Format(time.RFC3339)
			var got []any
			for _, line := range logs() {
				if strings.HasPrefix(line["msg"].(string), "api: too many failed sign-ins") {
					got = append(got, line["until"])
				}
			}
			if len(got) != 1 || got[0] != until {
				t.Fatalf("until = %v, want one line until %s, the window from the one reading of the clock", got, until)
			}
		})
	}
}

// eventReader records "body" in events when its body is read to the end.
type eventReader struct {
	r      io.Reader
	events *[]string
}

func (e eventReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err == io.EOF {
		*e.events = append(*e.events, "body")
	}
	return n, err
}

// AC-68: only a sign-in reads the clock before its body. Every other route
// reads it once, after the body is read, so a client that sends its body
// slowly cannot make a handler, or the session lookup, work from a time
// before the body arrived.
func TestAC68OtherRoutesReadTheClockAfterTheBody(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	ann := f.signedIn(t, f.addPerson(t, "N0001", "Ann", f.ward.ID))
	var events []string
	recording := func() time.Time {
		events = append(events, "clock")
		return f.clock.Now()
	}
	ann.h = newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: recording,
		SignInLimit: 1, SignInWindow: 15 * time.Minute}, routes)
	body := `{"currentPassword":"` + testPassword + `","password":"` + testPassword + `-new"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/session/password", eventReader{strings.NewReader(body), &events})
	req.Host = ann.host
	req.Header.Set("Content-Type", "application/json")
	for _, ck := range ann.cookies {
		req.AddCookie(&http.Cookie{Name: ck.Name, Value: ck.Value})
	}
	rec := httptest.NewRecorder()
	ann.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	if want := []string{"body", "clock"}; !slices.Equal(events, want) {
		t.Errorf("events = %v, want %v: one clock reading, after the body", events, want)
	}
}

// AC-68: a negative limit or window given to NewServer is refused by name.
func TestAC68ANegativeSignInLimitOrWindowPanics(t *testing.T) {
	for _, d := range []Deps{{SignInLimit: -1}, {SignInWindow: -time.Minute}} {
		func() {
			defer func() {
				msg := fmt.Sprint(recover())
				if !strings.Contains(msg, "httpapi.NewServer: SignInLimit and SignInWindow must not be negative") {
					t.Errorf("SignInLimit %d, SignInWindow %v: panic = %q, want it to name both", d.SignInLimit, d.SignInWindow, msg)
				}
			}()
			d.Pool, d.BaseDomain = testdb.New(t), testBaseDomain
			newServer(d, routes)
		}()
	}
}
