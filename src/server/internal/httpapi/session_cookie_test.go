package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// setCookie returns the one Set-Cookie line of resp, split into the
// cookie's name=value and its attributes in lower case, failing the test
// unless there is exactly one.
func setCookie(t *testing.T, resp *http.Response) (nameValue string, attrs []string) {
	t.Helper()
	lines := resp.Header.Values("Set-Cookie")
	if len(lines) != 1 {
		t.Fatalf("Set-Cookie = %q, want one cookie", lines)
	}
	parts := strings.Split(lines[0], "; ")
	for _, a := range parts[1:] {
		attrs = append(attrs, strings.ToLower(a))
	}
	return parts[0], attrs
}

// hasAttr reports whether attrs holds want, or, for want ending in "=",
// an attribute with that name.
func hasAttr(attrs []string, want string) bool {
	for _, a := range attrs {
		if a == want || (strings.HasSuffix(want, "=") && strings.HasPrefix(a, want)) {
			return true
		}
	}
	return false
}

// AC-70: over HTTPS the session cookie is __Host-vein_session, Secure,
// HttpOnly, on Path=/ and with no Domain, so only the organisation's exact
// host can set or read it; it is cleared with the same attributes, without
// which a browser ignores the clearing; and a cookie under the old name is
// not honoured.
func TestAC70OverHTTPSTheSessionCookieIsHostOnly(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	f.srv = newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, SecureCookies: true, Hasher: fastHasher, Now: f.clock.Now}, routes)
	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.client(t)
	resp := c.do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sign-in = %d %s", resp.StatusCode, readBody(t, resp))
	}
	nameValue, attrs := setCookie(t, resp)
	token := strings.TrimPrefix(nameValue, "__Host-vein_session=")

	t.Run("AC-70/the cookie is __Host-vein_session, Secure, HttpOnly, on / and with no Domain", func(t *testing.T) {
		if !strings.HasPrefix(nameValue, "__Host-vein_session=") || token == "" {
			t.Errorf("cookie %q, want __Host-vein_session with the token", nameValue)
		}
		for _, want := range []string{"secure", "httponly", "path=/", "samesite=lax"} {
			if !hasAttr(attrs, want) {
				t.Errorf("attributes %q lack %s", attrs, want)
			}
		}
		if hasAttr(attrs, "domain=") {
			t.Errorf("attributes %q name a Domain", attrs)
		}
	})
	t.Run("AC-70/the session works under it", func(t *testing.T) {
		c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
	})
	t.Run("AC-70/a cookie under the old name, or the development name, is not honoured", func(t *testing.T) {
		for _, name := range []string{"vein_session", devSessionCookie} {
			old := &client{t: t, h: f.srv, host: f.host, cookies: map[string]*http.Cookie{name: {Name: name, Value: token}}}
			expectError(t, old.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
		}
	})
	t.Run("AC-70/signing out clears it with the same name and attributes", func(t *testing.T) {
		resp := c.do(http.MethodDelete, "/api/v1/session", nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("sign out = %d", resp.StatusCode)
		}
		nameValue, attrs := setCookie(t, resp)
		if nameValue != "__Host-vein_session=" || !hasAttr(attrs, "secure") || !hasAttr(attrs, "path=/") ||
			!hasAttr(attrs, "max-age=0") || hasAttr(attrs, "domain=") {
			t.Errorf("clearing cookie %q %q, want __Host-vein_session emptied, Secure, on / with no Domain", nameValue, attrs)
		}
	})
}

// AC-70: over plain HTTP on a development host the cookie keeps working,
// under a name the browser accepts without Secure: vein_dev_session, with
// no __Host- or __Secure- prefix. The old name is not honoured there
// either.
func TestAC70OverPlainHTTPTheCookieKeepsWorking(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil) // SecureCookies off, as on localhost
	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.client(t)
	resp := c.do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sign-in = %d %s", resp.StatusCode, readBody(t, resp))
	}
	nameValue, attrs := setCookie(t, resp)
	token := strings.TrimPrefix(nameValue, "vein_dev_session=")
	t.Run("AC-70/the cookie is vein_dev_session, HttpOnly, on / with no Domain, and not Secure", func(t *testing.T) {
		if !strings.HasPrefix(nameValue, "vein_dev_session=") || token == "" || hasAttr(attrs, "secure") ||
			!hasAttr(attrs, "httponly") || !hasAttr(attrs, "path=/") || hasAttr(attrs, "domain=") {
			t.Errorf("cookie %q %q, want vein_dev_session, HttpOnly, on / with no Domain, not Secure", nameValue, attrs)
		}
	})
	t.Run("AC-70/the session works under it", func(t *testing.T) {
		c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
	})
	t.Run("AC-70/a cookie under the old name is not honoured", func(t *testing.T) {
		old := &client{t: t, h: f.srv, host: f.host, cookies: map[string]*http.Cookie{"vein_session": {Name: "vein_session", Value: token}}}
		expectError(t, old.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
	})
}
