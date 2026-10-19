package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// browser is a client for one organisation's host that sends what a
// browser's same-origin fetch sends. It keeps the session cookie itself: the
// cookie is Secure off localhost, and the test speaks plain HTTP to
// 127.0.0.1, where a cookie jar would never send it back.
type browser struct {
	t      *testing.T
	client *http.Client
	addr   string
	host   string
	cookie *http.Cookie
}

// do sends a request with body as JSON, if not nil, and returns the response
// and its body. It does not follow redirects.
func (b *browser) do(method, path string, body any) (*http.Response, []byte) {
	b.t.Helper()
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			b.t.Fatal(err)
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, "http://"+b.addr+path, r)
	if err != nil {
		b.t.Fatal(err)
	}
	req.Host = b.host
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Origin", "https://"+b.host)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if b.cookie != nil {
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
	}
	resp, err := b.client.Do(req)
	if err != nil {
		b.t.Fatalf("%s %s: %v", method, path, err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // read in full above, or failed reading, reported here
	if err != nil {
		b.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "__Host-vein_session" {
			if c.MaxAge < 0 {
				b.cookie = nil
			} else {
				b.cookie = c
			}
		}
	}
	return resp, raw
}

// expect sends a request and fails the test unless it gets status.
func (b *browser) expect(method, path string, body any, status int) (*http.Response, []byte) {
	b.t.Helper()
	resp, raw := b.do(method, path, body)
	if resp.StatusCode != status {
		b.t.Fatalf("%s %s = %d %s, want %d", method, path, resp.StatusCode, raw, status)
	}
	return resp, raw
}

// writeExport writes a stand-in for src/web/out, the app's static export:
// one page per route, each naming itself, with an inline script as Next
// writes one.
func writeExport(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, page := range []string{"index", "404", "sign-in", "first-sign-in", "set-password", "link-line"} {
		html := `<!DOCTYPE html><html lang="th"><script>(self.__next_f=self.__next_f||[]).push([0])</script>page:` + page + `</html>`
		if err := os.WriteFile(filepath.Join(dir, page+".html"), []byte(html), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// AC-09, end to end: an invited person signs in to the app at their
// organisation's subdomain, through the real vein-api server and database.
// vein-api create-org invites them; the subdomain serves each screen's page;
// they sign in with their staff ID and code, set a password, are asked to
// link LINE, and linking needs their consent. The app's files are a
// stand-in for src/web/out; Vitest checks the screens, and internal/httpapi
// the LINE callback with a fake LINE.
func TestAC09AnInvitedPersonSignsInToTheApp(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "jrn-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL":        pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":         "vein.example",
		"VEIN_ADDR":                "127.0.0.1:0",
		"VEIN_LINE_CHANNEL_ID":     "1660000000",
		"VEIN_LINE_CHANNEL_SECRET": "journey-secret",
		"VEIN_WEB_DIR":             writeExport(t),
	}
	if err := createOrg(ctx, []string{"-name", "Journey Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	m := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	addr, _, _ := startServe(t, envOf(env))
	b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{
		Timeout: waitLimit, Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	t.Cleanup(b.client.CloseIdleConnections)

	t.Run("AC-09/the subdomain serves each screen's page, under the security headers", func(t *testing.T) {
		for path, page := range map[string]string{
			"/": "index", "/first-sign-in": "first-sign-in", "/set-password": "set-password",
			"/link-line?result=linked": "link-line", "/sign-in": "sign-in",
		} {
			resp, raw := b.expect(http.MethodGet, path, nil, http.StatusOK)
			if !strings.HasSuffix(string(raw), "page:"+page+"</html>") {
				t.Errorf("GET %s = %s, want the %s page", path, raw, page)
			}
			if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self' 'sha256-") || strings.Contains(csp, "unsafe-inline") {
				t.Errorf("GET %s: CSP %q, want the page's inline script by its hash", path, csp)
			}
		}
		if _, raw := b.expect(http.MethodGet, "/no-such-screen", nil, http.StatusNotFound); !strings.Contains(string(raw), "page:404") {
			t.Errorf("GET /no-such-screen = %s, want the 404 page", raw)
		}
		resp, raw := b.expect(http.MethodGet, "/api/v1/org", nil, http.StatusOK)
		if !strings.Contains(string(raw), `"name":"Journey Hospital"`) || resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("GET /api/v1/org = %s, Cache-Control %q", raw, resp.Header.Get("Cache-Control"))
		}
	})

	var s struct {
		PasswordSet bool `json:"passwordSet"`
		LineLinked  bool `json:"lineLinked"`
	}
	t.Run("AC-09/the invited person signs in with staff ID and code, and has no password yet", func(t *testing.T) {
		_, raw := b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "A0001", "code": strings.ToLower(m[1])}, http.StatusOK)
		if err := json.Unmarshal(raw, &s); err != nil || s.PasswordSet {
			t.Fatalf("session = %s, want no password set", raw)
		}
		if b.cookie == nil || !b.cookie.Secure || !b.cookie.HttpOnly || b.cookie.Domain != "" {
			t.Fatalf("cookie = %+v, want a host-only Secure HttpOnly session cookie", b.cookie)
		}
	})
	t.Run("AC-70/off localhost, vein-api names the session cookie __Host-vein_session, on / and host-only", func(t *testing.T) {
		if b.cookie == nil || b.cookie.Name != "__Host-vein_session" || b.cookie.Path != "/" || b.cookie.Domain != "" || !b.cookie.Secure {
			t.Errorf("cookie = %+v, want __Host-vein_session, Secure, on / with no Domain", b.cookie)
		}
	})
	t.Run("AC-09/until they set a password, member routes refuse them", func(t *testing.T) {
		b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusForbidden)
	})
	t.Run("AC-09/then they set a password, and are asked to link LINE", func(t *testing.T) {
		_, raw := b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
		if err := json.Unmarshal(raw, &s); err != nil || !s.PasswordSet || s.LineLinked {
			t.Fatalf("session = %s, want a password set and LINE not linked, so the app asks", raw)
		}
	})
	t.Run("AC-09/linking LINE needs explicit consent, then goes to LINE's consent screen", func(t *testing.T) {
		b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": false}, http.StatusUnprocessableEntity)
		_, raw := b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK)
		var body struct {
			AuthorizeURL string `json:"authorizeUrl"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(body.AuthorizeURL)
		if err != nil || u.Host != "access.line.me" || u.Query().Get("client_id") != "1660000000" ||
			u.Query().Get("redirect_uri") != "https://"+b.host+"/api/v1/line/callback" || u.Query().Get("state") == "" {
			t.Errorf("authorize URL = %s, want LINE's, for the channel, back to this host's callback over HTTPS", body.AuthorizeURL)
		}
		if strings.Contains(body.AuthorizeURL, "journey-secret") {
			t.Error("the authorize URL carries the channel secret")
		}
	})
	t.Run("AC-09/another site cannot start a link for them", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodPost, "http://"+b.addr+"/api/v1/line/link", strings.NewReader(`{"consent":true}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = b.host
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
		if a := do(b.client, req); a.status != http.StatusForbidden || !strings.Contains(a.body, "bad_origin") {
			t.Errorf("cross-site POST /api/v1/line/link = %d %s, want 403 bad_origin", a.status, a.body)
		}
	})
	t.Run("AC-09/after signing out, they sign in with the password", func(t *testing.T) {
		b.expect(http.MethodDelete, "/api/v1/session", nil, http.StatusNoContent)
		b.expect(http.MethodGet, "/api/v1/session", nil, http.StatusUnauthorized)
		b.expect(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "A0001", "password": "correct horse 1"}, http.StatusOK)
	})
	t.Run("AC-09/LINE sending back a browser with no session lands on the app's LINE page", func(t *testing.T) {
		b.cookie = nil
		resp, _ := b.expect(http.MethodGet, "/api/v1/line/callback?state=x&code=y", nil, http.StatusSeeOther)
		to := resp.Header.Get("Location")
		if to != "/link-line?result=failed" {
			t.Fatalf("callback without a session sent the browser to %q, want /link-line?result=failed", to)
		}
		if _, raw := b.expect(http.MethodGet, to, nil, http.StatusOK); !strings.Contains(string(raw), "page:link-line") {
			t.Errorf("GET %s = %s, want the LINE page", to, raw)
		}
	})
}
