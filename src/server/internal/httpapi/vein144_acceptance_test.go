package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa144Cookie is one Set-Cookie line, parsed by hand so the test sees the
// attributes exactly as a browser receives them.
type qa144Cookie struct {
	raw, name, value string
	attrs            map[string]string // lower-case attribute name to value
}

func qa144Parse(line string) qa144Cookie {
	parts := strings.Split(line, ";")
	nv := strings.TrimSpace(parts[0])
	name, value, _ := strings.Cut(nv, "=")
	c := qa144Cookie{raw: line, name: name, value: value, attrs: map[string]string{}}
	for _, p := range parts[1:] {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		c.attrs[strings.ToLower(k)] = v
	}
	return c
}

func (c qa144Cookie) has(attr string) bool { _, ok := c.attrs[attr]; return ok }

// qa144Cookies returns every Set-Cookie line of resp.
func qa144Cookies(resp *http.Response) []qa144Cookie {
	var out []qa144Cookie
	for _, l := range resp.Header.Values("Set-Cookie") {
		out = append(out, qa144Parse(l))
	}
	return out
}

// qa144BrowserKeeps applies the cookie-prefix rules a browser applies
// (RFC 6265bis §4.1.3): a __Host- cookie is kept only from a secure origin,
// Secure, Path=/ and with no Domain; a __Secure- cookie only Secure from a
// secure origin.
func qa144BrowserKeeps(c qa144Cookie, secureOrigin bool) bool {
	switch {
	case strings.HasPrefix(c.name, "__Host-"):
		return secureOrigin && c.has("secure") && c.attrs["path"] == "/" && !c.has("domain")
	case strings.HasPrefix(c.name, "__Secure-"):
		return secureOrigin && c.has("secure")
	case c.has("secure"):
		return secureOrigin
	}
	return true
}

// qa144Req sends method path to url for host, with the given cookies.
func qa144Req(t *testing.T, client *http.Client, url, method, host, path, body string, cookies ...*http.Cookie) (*http.Response, string) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url+path, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

// TestAC70QAOverHTTPSTheSessionCookieIsHostOnly drives the exported server
// over real TLS, with SecureCookies on as vein-api sets it off localhost.
func TestAC70QAOverHTTPSTheSessionCookieIsHostOnly(t *testing.T) {
	pool := testdb.New(t)
	a, b := newQAOrg(t, pool), newQAOrg(t, pool)
	srv := httptest.NewTLSServer(httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, SecureCookies: true, Hasher: qaHasher}))
	defer srv.Close()
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	signIn := func(t *testing.T, o qaOrg, staffID string) (qa144Cookie, *http.Response) {
		t.Helper()
		code := o.invited(t, staffID)
		resp, body := qa144Req(t, client, srv.URL, http.MethodPost, o.host, "/api/v1/session/code", `{"staffId":"`+staffID+`","code":"`+code+`"}`)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("sign-in = %d %s", resp.StatusCode, body)
		}
		cs := qa144Cookies(resp)
		if len(cs) != 1 {
			t.Fatalf("Set-Cookie = %q, want exactly one cookie", resp.Header.Values("Set-Cookie"))
		}
		return cs[0], resp
	}
	host := func(v string) *http.Cookie { return &http.Cookie{Name: "__Host-vein_session", Value: v} }

	t.Run("AC-70/over HTTPS sign-in sets only __Host-vein_session: Secure, HttpOnly, Path=/, SameSite=Lax, no Domain, a live Max-Age", func(t *testing.T) {
		c, _ := signIn(t, a, "H0001")
		if c.name != "__Host-vein_session" || c.value == "" {
			t.Fatalf("cookie %q, want __Host-vein_session with a token", c.raw)
		}
		if !c.has("secure") || !c.has("httponly") || c.attrs["path"] != "/" || c.has("domain") || !strings.EqualFold(c.attrs["samesite"], "lax") {
			t.Errorf("cookie %q, want Secure; HttpOnly; Path=/; SameSite=Lax; no Domain", c.raw)
		}
		if ma := c.attrs["max-age"]; ma == "" || ma == "0" || strings.HasPrefix(ma, "-") {
			t.Errorf("cookie %q, want a positive Max-Age", c.raw)
		}
		if !qa144BrowserKeeps(c, true) {
			t.Errorf("a browser would drop %q under the __Host- prefix rules", c.raw)
		}
	})

	t.Run("AC-70/the session works under __Host-vein_session", func(t *testing.T) {
		c, _ := signIn(t, a, "H0002")
		if resp, body := qa144Req(t, client, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", host(c.value)); resp.StatusCode != http.StatusOK {
			t.Errorf("session = %d %s, want 200", resp.StatusCode, body)
		}
	})

	t.Run("AC-70/a live token under the old name vein_session is not honoured, on any route", func(t *testing.T) {
		c, _ := signIn(t, a, "H0003")
		old := &http.Cookie{Name: "vein_session", Value: c.value}
		resp, body := qa144Req(t, client, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", old)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		resp, body = qa144Req(t, client, srv.URL, http.MethodPut, a.host, "/api/v1/session/password", `{"password":"correct horse 1"}`, old)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		// The upload gate in serve refuses a caller with no session before
		// reading the body: the old name is no session there either.
		resp, body = qa144Req(t, client, srv.URL, http.MethodPost, a.host, "/api/v1/people/import", `{"file":"bm90IGEgd29ya2Jvb2s="}`, old)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		// Signing out under the old name does not end the real session.
		qa144Req(t, client, srv.URL, http.MethodDelete, a.host, "/api/v1/session", "", old)
		if resp, body := qa144Req(t, client, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", host(c.value)); resp.StatusCode != http.StatusOK {
			t.Errorf("after a sign-out under the old name, session = %d %s, want still live", resp.StatusCode, body)
		}
	})

	t.Run("AC-70/a live token under the development name vein_dev_session is not honoured over HTTPS", func(t *testing.T) {
		c, _ := signIn(t, a, "H0004")
		resp, body := qa144Req(t, client, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", &http.Cookie{Name: "vein_dev_session", Value: c.value})
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})

	t.Run("AC-70/another organisation's host does not honour the cookie", func(t *testing.T) {
		c, _ := signIn(t, a, "H0005")
		resp, body := qa144Req(t, client, srv.URL, http.MethodGet, b.host, "/api/v1/session", "", host(c.value))
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})

	t.Run("AC-70/sign-out clears __Host-vein_session with the attributes a browser needs to accept the clearing", func(t *testing.T) {
		c, _ := signIn(t, a, "H0006")
		resp, body := qa144Req(t, client, srv.URL, http.MethodDelete, a.host, "/api/v1/session", "", host(c.value))
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("sign out = %d %s", resp.StatusCode, body)
		}
		cs := qa144Cookies(resp)
		if len(cs) != 1 {
			t.Fatalf("Set-Cookie = %q, want one clearing cookie", resp.Header.Values("Set-Cookie"))
		}
		clr := cs[0]
		if clr.name != "__Host-vein_session" || clr.value != "" || clr.attrs["max-age"] != "0" {
			t.Errorf("clearing cookie %q, want __Host-vein_session emptied with Max-Age=0", clr.raw)
		}
		if !qa144BrowserKeeps(clr, true) || !clr.has("httponly") {
			t.Errorf("clearing cookie %q lacks Secure, Path=/, HttpOnly or has a Domain: a browser ignores it", clr.raw)
		}
		resp, body = qa144Req(t, client, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", host(c.value))
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})

	t.Run("AC-70/a stale __Host-vein_session is refused and cleared with the same attributes", func(t *testing.T) {
		resp, body := qa144Req(t, client, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", host("stale-token"))
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		cs := qa144Cookies(resp)
		if len(cs) != 1 || cs[0].name != "__Host-vein_session" || cs[0].attrs["max-age"] != "0" || !qa144BrowserKeeps(cs[0], true) {
			t.Errorf("Set-Cookie = %q, want __Host-vein_session cleared, Secure, Path=/, no Domain", resp.Header.Values("Set-Cookie"))
		}
	})
}

// TestAC70QAOverPlainHTTPTheDevCookieKeepsWorking drives the exported server
// over plain HTTP, SecureCookies off, as vein-api runs on localhost.
func TestAC70QAOverPlainHTTPTheDevCookieKeepsWorking(t *testing.T) {
	pool := testdb.New(t)
	a := newQAOrg(t, pool)
	srv := httptest.NewServer(httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher}))
	defer srv.Close()
	client := http.DefaultClient

	code := a.invited(t, "D0001")
	resp, body := qa144Req(t, client, srv.URL, http.MethodPost, a.host, "/api/v1/session/code", `{"staffId":"D0001","code":"`+code+`"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sign-in = %d %s", resp.StatusCode, body)
	}
	cs := qa144Cookies(resp)
	if len(cs) != 1 {
		t.Fatalf("Set-Cookie = %q, want one cookie", resp.Header.Values("Set-Cookie"))
	}
	c := cs[0]

	t.Run("AC-70/over plain HTTP the cookie is vein_dev_session, which a browser keeps on an insecure origin", func(t *testing.T) {
		if c.name != "vein_dev_session" || c.value == "" || c.has("secure") || !c.has("httponly") || c.attrs["path"] != "/" || c.has("domain") {
			t.Errorf("cookie %q, want vein_dev_session, HttpOnly, Path=/, no Domain, not Secure", c.raw)
		}
		if !qa144BrowserKeeps(c, false) {
			t.Errorf("a browser on plain HTTP would drop %q", c.raw)
		}
	})
	t.Run("AC-70/the session works under vein_dev_session", func(t *testing.T) {
		if resp, body := qa144Req(t, client, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", &http.Cookie{Name: "vein_dev_session", Value: c.value}); resp.StatusCode != http.StatusOK {
			t.Errorf("session = %d %s, want 200", resp.StatusCode, body)
		}
	})
	t.Run("AC-70/over plain HTTP neither the old vein_session nor __Host-vein_session is honoured", func(t *testing.T) {
		for _, name := range []string{"vein_session", "__Host-vein_session"} {
			resp, body := qa144Req(t, client, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", &http.Cookie{Name: name, Value: c.value})
			qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		}
	})
	t.Run("AC-70/sign-out clears vein_dev_session", func(t *testing.T) {
		resp, body := qa144Req(t, client, srv.URL, http.MethodDelete, a.host, "/api/v1/session", "", &http.Cookie{Name: "vein_dev_session", Value: c.value})
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("sign out = %d %s", resp.StatusCode, body)
		}
		cs := qa144Cookies(resp)
		if len(cs) != 1 || cs[0].name != "vein_dev_session" || cs[0].value != "" || cs[0].attrs["max-age"] != "0" || cs[0].attrs["path"] != "/" || cs[0].has("secure") {
			t.Errorf("Set-Cookie = %q, want vein_dev_session cleared on /", resp.Header.Values("Set-Cookie"))
		}
	})
}
