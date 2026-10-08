package httpapi_test

// QA acceptance tests for VEIN-025 (enabler, no ACs of its own): the app's
// static export served by vein-api beside the API, judged by the ticket's
// Goal and Design notes and by AC-58 (the app must not weaken tenant
// isolation or the API's rules).

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qaSecret is the content of a file beside the build, which no request may
// read.
const qaSecret = "QA-SECRET-OUTSIDE-THE-BUILD"

// qaWebPages are the HTML files of the QA build.
var qaWebPages = map[string]string{
	"index.html":   `<!DOCTYPE html><html><script>self.home=1</script>home page</html>`,
	"404.html":     `<!DOCTYPE html><html><script>self.nf=1</script>not found page</html>`,
	"sign-in.html": `<!DOCTYPE html><html><script>self.signIn=1</script>sign-in page</html>`,
}

// qaBuild writes a build of the app to <tmp>/out, with a secret file at
// <tmp>/secret.txt, and returns the out directory.
func qaBuild(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"secret.txt":                     qaSecret,
		"out/index.txt":                  "0:home",
		"out/favicon.ico":                "ico",
		"out/_next/static/chunks/app.js": `console.log("vein")`,
	}
	for name, body := range qaWebPages {
		files["out/"+name] = body
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(root, "out")
}

// qaRaw sends target exactly as written, with no client-side cleaning or
// escaping, to the server at addr for host, and returns the response.
func qaRaw(t *testing.T, addr, host, target string) (*http.Response, string) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", target, host); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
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

// Path traversal and odd paths: no request reads outside the build, a
// directory is never listed, and a path that names nothing in the build is
// the 404 page with status 404, as the Goal and Design notes say ("then the
// file, then 404.html").
func TestVEIN025PathsStayInsideTheBuild(t *testing.T) {
	pool := testdb.New(t)
	q := newQAOrg(t, pool)
	web, err := httpapi.NewWebApp(os.DirFS(qaBuild(t)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher, Web: web}))
	t.Cleanup(srv.Close)
	addr := strings.TrimPrefix(srv.URL, "http://")

	// follow sends target and follows ServeMux's cleaning redirects, which
	// must stay on the same host.
	follow := func(t *testing.T, target string) (*http.Response, string) {
		t.Helper()
		for range 5 {
			resp, body := qaRaw(t, addr, q.host, target)
			if resp.StatusCode < 300 || resp.StatusCode > 399 {
				return resp, body
			}
			loc, err := url.Parse(resp.Header.Get("Location"))
			if err != nil || (loc.Host != "" && loc.Host != q.host) {
				t.Fatalf("GET %s redirects to %q, off the host", target, resp.Header.Get("Location"))
			}
			target = loc.RequestURI()
		}
		t.Fatalf("GET %s: too many redirects", target)
		return nil, ""
	}

	notFound := []string{
		"/../secret.txt",
		"/../../secret.txt",
		"/%2e%2e/secret.txt",
		"/%2E%2E%2Fsecret.txt",
		"/..%2Fsecret.txt",
		"/.%2e/secret.txt",
		"/_next/../../secret.txt",
		"/_next/%2e%2e/%2e%2e/secret.txt",
		"/_next%2F..%2F..%2Fsecret.txt",
		"/_next/static/..%2F..%2F..%2Fsecret.txt",
		"/%5c..%5csecret.txt",
		"//secret.txt",
		"/_next",
		"/_next/",
		"/_next/static",
		"/_next/static/chunks/",
		"/out/index.html",
		// Paths that name nothing in the build, though the operating system
		// answers them with errors other than "does not exist".
		"/favicon.ico/x",
		"/index.txt/anything",
		"/%00",
		"/" + strings.Repeat("a", 300),
	}
	for _, target := range notFound {
		name := target
		if len(name) > 40 {
			name = name[:40] + "..."
		}
		t.Run("a path outside the build or naming nothing is the 404 page: "+name, func(t *testing.T) {
			resp, body := follow(t, target)
			if strings.Contains(body, qaSecret) {
				t.Fatalf("GET %s read the file outside the build: %d %q", target, resp.StatusCode, body)
			}
			if resp.StatusCode != http.StatusNotFound || !strings.Contains(body, "not found page") {
				t.Errorf("GET %s = %d %q, want 404 with the 404 page", target, resp.StatusCode, body)
			}
			if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("GET %s: X-Content-Type-Options %q, want nosniff", target, got)
			}
		})
	}
	t.Run("a climb back into the build is the page it names", func(t *testing.T) {
		resp, body := follow(t, "/_next/../sign-in")
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, "sign-in page") {
			t.Errorf("GET /_next/../sign-in = %d %q, want the sign-in page", resp.StatusCode, body)
		}
	})
	t.Run("the app cleans paths itself, without ServeMux", func(t *testing.T) {
		for _, p := range []string{"../secret.txt", "/../secret.txt", "/_next/../../secret.txt", "/a/../../../secret.txt"} {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.URL.Path = p
			rec := httptest.NewRecorder()
			web.ServeHTTP(rec, req)
			if strings.Contains(rec.Body.String(), qaSecret) || rec.Code != http.StatusNotFound {
				t.Errorf("app GET %q = %d %q, want the 404 page", p, rec.Code, rec.Body.String())
			}
		}
	})
}

// cspScriptSources returns the script-src sources of policy other than
// 'self'.
func cspScriptSources(t *testing.T, policy string) []string {
	t.Helper()
	for _, d := range strings.Split(policy, ";") {
		f := strings.Fields(d)
		if len(f) > 0 && f[0] == "script-src" {
			var out []string
			for _, s := range f[1:] {
				if s != "'self'" {
					out = append(out, s)
				}
			}
			slices.Sort(out)
			return out
		}
	}
	t.Fatalf("policy %q has no script-src", policy)
	return nil
}

func qaHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// Each page's CSP lists exactly the hashes of its own inline scripts: no
// external script's body, no other page's script, no repeat, and never
// 'unsafe-inline' or 'unsafe-eval'; every other response's script-src is
// 'self' alone.
func TestVEIN025EachPageAllowsExactlyItsInlineScripts(t *testing.T) {
	a, b := "self.a=1", "self.b=2"
	files := map[string]string{
		"index.html": `<!DOCTYPE html><html><head><script src="/_next/static/chunks/x.js" async=""></script>` +
			`<script src="/_next/static/chunks/y.js">self.notRun=1</script></head><body><script>` + a +
			`</script><script id="_R_">` + b + `</script><script>` + a + `</script></body></html>`,
		"404.html":                 `<!DOCTYPE html><html><script>self.nf=1</script></html>`,
		"plain.html":               `<!DOCTYPE html><html><p>no scripts</p></html>`,
		"other.html":               `<!DOCTYPE html><html><script>self.other=1</script></html>`,
		"payload.txt":              "0:x",
		"_next/static/chunks/x.js": "self.x=1",
	}
	fsys := os.DirFS(func() string {
		dir := t.TempDir()
		for name, body := range files {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}())
	web, err := httpapi.NewWebApp(fsys)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"/":                         {qaHash(a), qaHash(b)},
		"/other":                    {qaHash("self.other=1")},
		"/plain":                    nil,
		"/missing":                  {qaHash("self.nf=1")},
		"/payload.txt":              nil,
		"/_next/static/chunks/x.js": nil,
	}
	for target, hashes := range want {
		t.Run(target, func(t *testing.T) {
			rec := httptest.NewRecorder()
			web.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
			policy := rec.Header().Get("Content-Security-Policy")
			slices.Sort(hashes)
			if got := cspScriptSources(t, policy); !slices.Equal(got, hashes) {
				t.Errorf("GET %s script-src extra sources %q, want exactly %q", target, got, hashes)
			}
			for _, bad := range []string{"unsafe-inline", "unsafe-eval", "*"} {
				if strings.Contains(policy, bad) {
					t.Errorf("GET %s: CSP %q contains %s", target, policy, bad)
				}
			}
			for _, d := range []string{"style-src 'self'", "object-src 'none'", "base-uri 'none'", "frame-ancestors 'none'"} {
				if !strings.Contains(policy, d) {
					t.Errorf("GET %s: CSP %q lacks %s", target, policy, d)
				}
			}
		})
	}
}

// Every kind of response from the app carries nosniff and
// Referrer-Policy; only existing files under _next/static/ are cached for a
// year; pages, payloads, the 404 page and other files are no-cache.
func TestVEIN025HeadersOnEveryResponse(t *testing.T) {
	web, err := httpapi.NewWebApp(os.DirFS(qaBuild(t)))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, target string
		status         int
		cache          string // "" when not checked
	}{
		{http.MethodGet, "/", 200, "no-cache"},
		{http.MethodGet, "/sign-in", 200, "no-cache"},
		{http.MethodGet, "/index.txt", 200, "no-cache"},
		{http.MethodGet, "/favicon.ico", 200, "no-cache"},
		{http.MethodGet, "/_next/static/chunks/app.js", 200, "public, max-age=31536000, immutable"},
		{http.MethodHead, "/_next/static/chunks/app.js", 200, "public, max-age=31536000, immutable"},
		{http.MethodGet, "/_next/static/chunks/", 404, "no-cache"},
		{http.MethodGet, "/_next/static/chunks/gone.js", 404, "no-cache"},
		{http.MethodGet, "/nothing", 404, "no-cache"},
		{http.MethodHead, "/nothing", 404, "no-cache"},
		{http.MethodPost, "/", 405, ""},
		{http.MethodPut, "/sign-in", 405, ""},
		{http.MethodDelete, "/_next/static/chunks/app.js", 405, ""},
		{http.MethodOptions, "/", 405, ""},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			rec := httptest.NewRecorder()
			web.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.target, nil))
			if rec.Code != tc.status {
				t.Fatalf("%s %s = %d, want %d", tc.method, tc.target, rec.Code, tc.status)
			}
			h := rec.Header()
			if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "same-origin" {
				t.Errorf("%s %s: nosniff %q, Referrer-Policy %q", tc.method, tc.target, h.Get("X-Content-Type-Options"), h.Get("Referrer-Policy"))
			}
			if tc.cache != "" && h.Get("Cache-Control") != tc.cache {
				t.Errorf("%s %s: Cache-Control %q, want %q", tc.method, tc.target, h.Get("Cache-Control"), tc.cache)
			}
			if tc.method == http.MethodHead && rec.Body.Len() != 0 {
				t.Errorf("HEAD %s sent %d bytes", tc.target, rec.Body.Len())
			}
		})
	}
}

// AC-58: mounting the app changes nothing the API answers. Every request
// under /api/ and /healthz gets the same status, body and headers from a
// server with the app as from one without it: the JSON 404 for unknown API
// paths and methods, no-store, the CSRF refusals, and not found at an
// unknown organisation's host.
func TestVEIN025TheAPIIsUnchangedByTheApp(t *testing.T) {
	pool := testdb.New(t)
	q := newQAOrg(t, pool)
	web, err := httpapi.NewWebApp(os.DirFS(qaBuild(t)))
	if err != nil {
		t.Fatal(err)
	}
	with := httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher, Web: web})
	without := httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher})
	unknownHost := "nobody-here." + qaBaseDomain
	signIn := `{"staffId":"NOBODY","code":"00000-00000"}`
	for _, tc := range []struct {
		name, method, host, target, body string
		header                           http.Header
		status                           int
		code                             string // the JSON error code, if any
	}{
		{"the organisation", http.MethodGet, q.host, "/api/v1/org", "", nil, 200, ""},
		{"an unknown API path", http.MethodGet, q.host, "/api/v1/nothing", "", nil, 404, "not_found"},
		{"an unknown API path, POST", http.MethodPost, q.host, "/api/v1/nothing", "", nil, 404, "not_found"},
		{"an unknown API path, DELETE", http.MethodDelete, q.host, "/api/v1/nothing", "", nil, 404, "not_found"},
		{"a known path with a method it lacks", http.MethodDelete, q.host, "/api/v1/org", "", nil, 404, "not_found"},
		{"the API root", http.MethodGet, q.host, "/api/", "", nil, 404, "not_found"},
		{"a page name under /api/", http.MethodGet, q.host, "/api/sign-in", "", nil, 404, "not_found"},
		{"a built file name under /api/", http.MethodGet, q.host, "/api/_next/static/chunks/app.js", "", nil, 404, "not_found"},
		{"a cross-site sign-in", http.MethodPost, q.host, "/api/v1/session/code", signIn,
			http.Header{"Sec-Fetch-Site": {"cross-site"}, "Content-Type": {"application/json"}}, 403, "bad_origin"},
		{"a sign-in from another origin", http.MethodPost, q.host, "/api/v1/session/code", signIn,
			http.Header{"Origin": {"http://evil.example"}, "Content-Type": {"application/json"}}, 403, "bad_origin"},
		{"a sign-in as a form", http.MethodPost, q.host, "/api/v1/session/code", "staffId=x",
			http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, 415, "unsupported_media_type"},
		{"a cross-site sign-out", http.MethodDelete, q.host, "/api/v1/session", "",
			http.Header{"Sec-Fetch-Site": {"same-site"}}, 403, "bad_origin"},
		{"the organisation at an unknown host", http.MethodGet, unknownHost, "/api/v1/org", "", nil, 404, "not_found"},
		{"a sign-in at an unknown host", http.MethodPost, unknownHost, "/api/v1/session/code", signIn,
			http.Header{"Content-Type": {"application/json"}}, 404, "not_found"},
		{"health", http.MethodGet, q.host, "/healthz", "", nil, 200, ""},
	} {
		t.Run("AC-58/"+tc.name, func(t *testing.T) {
			send := func(h http.Handler) *httptest.ResponseRecorder {
				var body io.Reader
				if tc.body != "" {
					body = strings.NewReader(tc.body)
				}
				req := httptest.NewRequest(tc.method, tc.target, body)
				req.Host = tc.host
				for k, v := range tc.header {
					req.Header[k] = v
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				return rec
			}
			got, base := send(with), send(without)
			if got.Code != tc.status || (tc.code != "" && !strings.Contains(got.Body.String(), `"`+tc.code+`"`)) {
				t.Errorf("%s %s = %d %s, want %d %s", tc.method, tc.target, got.Code, got.Body.String(), tc.status, tc.code)
			}
			if got.Code != base.Code || got.Body.String() != base.Body.String() {
				t.Errorf("%s %s with the app = %d %q, without = %d %q", tc.method, tc.target, got.Code, got.Body.String(), base.Code, base.Body.String())
			}
			for _, k := range []string{"Cache-Control", "Content-Type", "Content-Security-Policy", "Set-Cookie"} {
				if got.Header().Get(k) != base.Header().Get(k) {
					t.Errorf("%s %s: %s with the app %q, without %q", tc.method, tc.target, k, got.Header().Get(k), base.Header().Get(k))
				}
			}
			if strings.HasPrefix(tc.target, "/api/") {
				if cc := got.Header().Get("Cache-Control"); cc != "no-store" {
					t.Errorf("%s %s: Cache-Control %q, want no-store", tc.method, tc.target, cc)
				}
				if ct := got.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
					t.Errorf("%s %s: Content-Type %q, want JSON", tc.method, tc.target, ct)
				}
				if strings.Contains(got.Body.String(), "page</html>") {
					t.Errorf("%s %s answered with an app page", tc.method, tc.target)
				}
			}
		})
	}
}

// AC-58: the app's pages carry no organisation's data, so a page is the
// same bytes at every host, an unknown organisation's host included; the
// organisation is only ever read through the API, which answers not found
// at an unknown host (TestVEIN025TheAPIIsUnchangedByTheApp). Pages at an
// unknown host are served with 200: the app, not the page request, shows
// that the organisation does not exist.
func TestVEIN025PagesAreTheSameAtEveryHost(t *testing.T) {
	pool := testdb.New(t)
	a, b := newQAOrg(t, pool), newQAOrg(t, pool)
	web, err := httpapi.NewWebApp(os.DirFS(qaBuild(t)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher, Web: web})
	for _, target := range []string{"/", "/sign-in", "/nothing", "/index.txt"} {
		t.Run("AC-58/"+target, func(t *testing.T) {
			var first *httptest.ResponseRecorder
			for _, host := range []string{a.host, b.host, "nobody-here." + qaBaseDomain, "elsewhere.example"} {
				req := httptest.NewRequest(http.MethodGet, target, nil)
				req.Host = host
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, req)
				if strings.Contains(rec.Body.String(), a.org.Name) || strings.Contains(rec.Body.String(), b.org.Name) {
					t.Errorf("GET %s at %s names an organisation: %q", target, host, rec.Body.String())
				}
				if first == nil {
					first = rec
					continue
				}
				if rec.Code != first.Code || rec.Body.String() != first.Body.String() ||
					rec.Header().Get("Content-Security-Policy") != first.Header().Get("Content-Security-Policy") {
					t.Errorf("GET %s at %s = %d, differs from at %s = %d", target, host, rec.Code, a.host, first.Code)
				}
			}
		})
	}
}
