package httpapi

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-09: an invited person signs in with their staff ID and one-time code,
// sets a password, and from then on signs in with it.
func TestAC09SignInOverTheAPI(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)

	t.Run("AC-09/the invited person signs in with staff ID and code, with no password yet", func(t *testing.T) {
		p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
		c := f.client(t)
		resp := c.do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)})
		b := readBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST /session/code = %d %s, want 200", resp.StatusCode, b)
		}
		s := decodeBody[sessionBody](t, b)
		if s.Person.ID != p.ID || s.Person.Name != "Ann" || s.PasswordSet {
			t.Errorf("session = %+v, want Ann with no password set", s)
		}
		ck := c.cookies[devSessionCookie]
		if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.Domain != "" || ck.Secure {
			t.Errorf("cookie = %+v, want a host-only HttpOnly SameSite=Lax cookie on / (not Secure: SecureCookies is off)", ck)
		}
		if ck != nil && ck.MaxAge != int(auth.SessionLifetime.Seconds()) {
			t.Errorf("cookie MaxAge = %d, want the session lifetime", ck.MaxAge)
		}
		got := decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK))
		if got.Person.ID != p.ID || got.PasswordSet {
			t.Errorf("GET /session = %+v, want the same person with no password", got)
		}
	})

	t.Run("AC-09/then they set a password, and sign in with it", func(t *testing.T) {
		p := f.addPerson(t, "N0002", "Bee", f.ward.ID)
		c := f.client(t)
		c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)}, http.StatusOK)
		s := decodeBody[sessionBody](t, c.mustDo(http.MethodPut, "/api/v1/session/password", map[string]string{"password": testPassword}, http.StatusOK))
		if !s.PasswordSet {
			t.Errorf("after setting a password, session = %+v, want passwordSet", s)
		}
		c.mustDo(http.MethodDelete, "/api/v1/session", nil, http.StatusNoContent)
		if _, ok := c.cookies[devSessionCookie]; ok {
			t.Error("signing out left the cookie set")
		}
		expectError(t, c.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
		c.mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": p.StaffID, "password": testPassword}, http.StatusOK)
		if got := decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)); !got.PasswordSet {
			t.Errorf("GET /session = %+v, want passwordSet", got)
		}
	})

	t.Run("AC-09/a code works once", func(t *testing.T) {
		p := f.addPerson(t, "N0003", "Cat", f.ward.ID)
		code := f.invite(t, p.ID)
		f.client(t).mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": code}, http.StatusOK)
		expectError(t, f.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": code}),
			http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("AC-09/a wrong code and an unknown staff ID read alike", func(t *testing.T) {
		p := f.addPerson(t, "N0004", "Dee", f.ward.ID)
		f.invite(t, p.ID)
		wrong := f.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": "00000-00000"})
		unknown := f.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "NOBODY", "code": "00000-00000"})
		wb, ub := readBody(t, wrong), readBody(t, unknown)
		if wrong.StatusCode != http.StatusUnauthorized || unknown.StatusCode != wrong.StatusCode || !bytes.Equal(wb, ub) {
			t.Errorf("wrong code = %d %s, unknown staff ID = %d %s; want the same 401", wrong.StatusCode, wb, unknown.StatusCode, ub)
		}
	})

	t.Run("AC-09/ten wrong passwords lock sign-in for 15 minutes", func(t *testing.T) {
		p := f.addPerson(t, "N0005", "Eve", f.ward.ID)
		f.signedIn(t, p)
		c := f.client(t)
		for range auth.MaxFailedAttempts {
			expectError(t, c.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": p.StaffID, "password": "wrong password"}),
				http.StatusUnauthorized, "invalid_credentials")
		}
		d := expectError(t, c.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": p.StaffID, "password": testPassword}),
			http.StatusTooManyRequests, "locked")
		if want := f.clock.Now().Add(auth.LockoutDuration).UTC().Format(time.RFC3339); d.Params["until"] != want {
			t.Errorf("locked until %v, want %s", d.Params["until"], want)
		}
	})

	t.Run("AC-09/a new password needs the current one, and the rules", func(t *testing.T) {
		p := f.addPerson(t, "N0006", "Fay", f.ward.ID)
		c := f.signedIn(t, p)
		expectError(t, c.do(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "another horse"}),
			http.StatusForbidden, "wrong_password")
		d := expectError(t, c.do(http.MethodPut, "/api/v1/session/password", map[string]string{"currentPassword": testPassword, "password": "short"}),
			http.StatusUnprocessableEntity, "password_too_short")
		if d.Params["min"] != float64(auth.MinPasswordLength) {
			t.Errorf("params = %v, want min %d", d.Params, auth.MinPasswordLength)
		}
		c.mustDo(http.MethodPut, "/api/v1/session/password", map[string]string{"currentPassword": testPassword, "password": "another horse"}, http.StatusOK)
	})

	t.Run("AC-09/wrong current passwords count toward the lock and are kept", func(t *testing.T) {
		p := f.addPerson(t, "N0007", "Gus", f.ward.ID)
		c := f.signedIn(t, p)
		for range auth.MaxFailedAttempts {
			expectError(t, c.do(http.MethodPut, "/api/v1/session/password", map[string]string{"currentPassword": "wrong password", "password": "another horse"}),
				http.StatusForbidden, "wrong_password")
		}
		want := f.clock.Now().Add(auth.LockoutDuration).UTC().Format(time.RFC3339)
		d := expectError(t, c.do(http.MethodPut, "/api/v1/session/password", map[string]string{"currentPassword": testPassword, "password": "another horse"}),
			http.StatusTooManyRequests, "locked")
		if d.Params["until"] != want {
			t.Errorf("set password locked until %v, want %s", d.Params["until"], want)
		}
		d = expectError(t, f.client(t).do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": p.StaffID, "password": testPassword}),
			http.StatusTooManyRequests, "locked")
		if d.Params["until"] != want {
			t.Errorf("sign-in locked until %v, want %s", d.Params["until"], want)
		}
	})

	t.Run("AC-09/wrong codes count toward the lock and are kept", func(t *testing.T) {
		p := f.addPerson(t, "N0008", "Hal", f.ward.ID)
		code := f.invite(t, p.ID)
		for range auth.MaxFailedAttempts {
			expectError(t, f.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": "00000-00000"}),
				http.StatusUnauthorized, "invalid_credentials")
		}
		expectError(t, f.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": code}),
			http.StatusTooManyRequests, "locked")
	})
}

// AC-58: the host names the organisation; nothing of another organisation is
// reachable, and an unknown one reads as missing.
func TestAC58TheHostNamesTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	a, b := newOrgFixture(t, pool, nil), newOrgFixture(t, pool, nil)

	t.Run("AC-58/GET /org answers with the host's organisation only", func(t *testing.T) {
		got := decodeBody[orgBody](t, a.client(t).mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK))
		if got.Name != a.org.Name || got.Slug != a.org.Slug {
			t.Errorf("GET /org = %+v, want %s", got, a.org.Name)
		}
	})

	for _, host := range []string{
		"nobody-" + randomHex(t, 4) + "." + testBaseDomain, // no organisation has this slug
		a.org.Slug + ".evil.example",                       // outside the base domain
		"x." + a.org.Slug + "." + testBaseDomain,           // two labels
		testBaseDomain,                                     // no slug
		a.org.Slug + "." + testBaseDomain + ".evil.example",
		a.org.Slug + "." + testBaseDomain + "..", // more than one trailing dot
	} {
		t.Run("AC-58/host "+host+" answers not found", func(t *testing.T) {
			c := a.client(t)
			c.host = host
			expectError(t, c.do(http.MethodGet, "/api/v1/org", nil), http.StatusNotFound, "not_found")
		})
	}
	t.Run("AC-58/the host may carry a port and any case", func(t *testing.T) {
		c := a.client(t)
		c.host = strings.ToUpper(a.host) + ":8443"
		c.mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK)
	})
	t.Run("AC-58/the host may end in one dot, the root", func(t *testing.T) {
		c := a.client(t)
		c.host = a.host + ".:8443"
		got := decodeBody[orgBody](t, c.mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK))
		if got.Slug != a.org.Slug {
			t.Errorf("GET /org at %s = %+v, want %s", c.host, got, a.org.Slug)
		}
	})

	t.Run("AC-58/a session of one organisation is no session at another", func(t *testing.T) {
		ann := a.addPerson(t, "N0001", "Ann", a.ward.ID)
		c := a.signedIn(t, ann)
		c.host = b.host
		expectError(t, c.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
	})

	t.Run("AC-58/another organisation's staff ID and code sign no one in", func(t *testing.T) {
		bee := b.addPerson(t, "N0002", "Bee", b.ward.ID)
		code := b.invite(t, bee.ID)
		expectError(t, a.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "N0002", "code": code}),
			http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("AC-58/an unknown API path answers not found", func(t *testing.T) {
		resp := a.client(t).do(http.MethodGet, "/api/v1/nothing-here", nil)
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", got)
		}
		expectError(t, resp, http.StatusNotFound, "not_found")
	})
}

// A request that changes something must come from Vein's own pages.
func TestUnsafeRequestsMustComeFromVeinsOwnPages(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	body := `{"staffId":"N1","password":"x"}`
	tests := []struct {
		name    string
		headers map[string]string
		status  int
		code    string
	}{
		{"a body that is not JSON", map[string]string{"Content-Type": "text/plain"}, http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"a form post", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"another site's Origin", map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}, http.StatusForbidden, "bad_origin"},
		{"another organisation's Origin", map[string]string{"Content-Type": "application/json", "Origin": "https://other." + testBaseDomain}, http.StatusForbidden, "bad_origin"},
		{"a cross-site fetch", map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden, "bad_origin"},
		{"a fetch from a sibling subdomain, another organisation", map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "same-site"}, http.StatusForbidden, "bad_origin"},
		{"a same-origin fetch", map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}, http.StatusUnauthorized, "invalid_credentials"},
		{"JSON from the same origin, refused only for its secret", map[string]string{"Content-Type": "application/json; charset=utf-8", "Origin": "https://" + f.host}, http.StatusUnauthorized, "invalid_credentials"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, "/api/v1/session", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Host = f.host
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec := newRecorder()
			f.srv.ServeHTTP(rec, req)
			expectError(t, rec.Result(), tc.status, tc.code)
		})
	}
	t.Run("a body that is not one JSON object is a bad request", func(t *testing.T) {
		for _, b := range []string{`{"staffId":"N1","password":"x","admin":true}`, `{"staffId":"N1"} {}`, `[`} {
			req, _ := http.NewRequest(http.MethodPost, "/api/v1/session", strings.NewReader(b))
			req.Host = f.host
			req.Header.Set("Content-Type", "application/json")
			rec := newRecorder()
			f.srv.ServeHTTP(rec, req)
			expectError(t, rec.Result(), http.StatusBadRequest, "bad_request")
		}
	})
}

// AC-09: a session that ends while a password is being set, such as by a
// sign-in with a new code, sets no password, answers no_session and clears
// the cookie.
func TestAC09SetPasswordOnAnEndedSessionAnswersNoSession(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, testRoutes(route{method: http.MethodPut, path: "/api/v1/test/password-after-sign-out", access: signedIn,
		body: bodyOf[setPasswordBody], handle: func(c *call) (int, any, error) {
			// End the session after the dispatcher looked it up, as a
			// concurrent sign-in with a new code would.
			if err := auth.SignOut(c.ctx, c.tx, c.principal.SessionID); err != nil {
				return 0, nil, err
			}
			return setPassword(c)
		}}))
	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.client(t)
	c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)}, http.StatusOK)

	t.Run("AC-09/the refusal is no_session and clears the cookie", func(t *testing.T) {
		expectError(t, c.do(http.MethodPut, "/api/v1/test/password-after-sign-out", map[string]string{"password": testPassword}),
			http.StatusUnauthorized, "no_session")
		if _, ok := c.cookies[devSessionCookie]; ok {
			t.Error("the cookie is still set")
		}
	})
	t.Run("AC-09/no password was set", func(t *testing.T) {
		expectError(t, f.client(t).do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": p.StaffID, "password": testPassword}),
			http.StatusUnauthorized, "invalid_credentials")
	})
}

func TestTheSessionCookieIsSecureWhenAsked(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	f.srv = newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, SecureCookies: true, Hasher: fastHasher, Now: f.clock.Now}, routes)
	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.client(t)
	c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)}, http.StatusOK)
	if ck := c.cookies[hostSessionCookie]; ck == nil || !ck.Secure {
		t.Errorf("cookie = %+v, want Secure", ck)
	}
}
