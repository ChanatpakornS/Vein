package httpapi

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// bootstrap is an inline script as Next writes one into every exported
// page, and bootstrapHash its CSP hash, worked out with
// printf '%s' "$script" | openssl dgst -sha256 -binary | base64.
const (
	bootstrap     = `(self.__next_f=self.__next_f||[]).push([0])`
	bootstrapHash = "sha256-OBTN3RiyCV4Bq7dFqZ5a2pAXjnCcCYeTJMO2I/LYKeo="
	// "a\nb", which a browser hashes for a script written "a\r\nb".
	crlfHash = "sha256-fhj3NzEbLcOy8mndeDlrA1HxT7Zu+oefdoyyMYGIPHg="
)

// exported is what `pnpm build` writes to src/web/out, in miniature.
var exported = fstest.MapFS{
	"index.html":                          {Data: []byte(`<!DOCTYPE html><html lang="th"><script src="/_next/static/chunks/app.js" async=""></script><script>` + bootstrap + `</script>home</html>`)},
	"index.txt":                           {Data: []byte(`0:home`)},
	"sign-in.html":                        {Data: []byte(`<!DOCTYPE html><html lang="th"><script>` + bootstrap + `</script><SCRIPT id="_R_">a` + "\r\n" + `b</SCRIPT>sign-in</html>`)},
	"sign-in.txt":                         {Data: []byte(`0:sign-in`)},
	"sign-in/__next.sign-in.__PAGE__.txt": {Data: []byte(`0:segment`)},
	"link-line.html":                      {Data: []byte(`<!DOCTYPE html><html lang="th">link-line</html>`)},
	"404.html":                            {Data: []byte(`<!DOCTYPE html><html lang="th"><script>` + bootstrap + `</script>not found</html>`)},
	"_next/static/chunks/app.js":          {Data: []byte(`console.log("vein")`)},
	"_next/static/chunks/app.css":         {Data: []byte(`body{}`)},
	"_not-found.html":                     {Data: []byte(`<!DOCTYPE html><html lang="th"><script>` + bootstrap + `</script>not found</html>`)},
	".well-known/security.txt":            {Data: []byte(`Contact: mailto:security@vein.example`)},
	".env":                                {Data: []byte(`SECRET=1`)},
	"assets/.hidden/x.txt":                {Data: []byte(`hidden`)},
	"pipe":                                {Mode: fs.ModeNamedPipe},
	"favicon.ico":                         {Data: []byte{0, 0, 1, 0}},
}

// The app is the static export, served on the same origin as the API, with
// the API under /api/v1: one host, no CORS (decision A0).
func TestTheAppIsServedBesideTheAPI(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	web, err := NewWebApp(exported)
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Web: web}, routes)
	send := func(method, target string, header http.Header) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		req.Host = f.host
		for k, v := range header {
			req.Header[k] = v
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	pageCSP := contentSecurityPolicy([]string{bootstrapHash})
	for _, tc := range []struct {
		name, target string
		status       int
		body, cache  string
		csp          string
	}{
		{"the root is the home page", "/", 200, "<!DOCTYPE html>", "no-cache", pageCSP},
		{"a route is its own page", "/sign-in", 200, "<!DOCTYPE html>", "no-cache", contentSecurityPolicy([]string{bootstrapHash, crlfHash})},
		{"with a trailing slash too", "/sign-in/", 200, "<!DOCTYPE html>", "no-cache", contentSecurityPolicy([]string{bootstrapHash, crlfHash})},
		{"a route with a query, as LINE sends people back", "/link-line?result=linked", 200, "<!DOCTYPE html>", "no-cache", contentSecurityPolicy(nil)},
		{"a route's payload, for client navigation", "/sign-in.txt", 200, "0:sign-in", "no-cache", contentSecurityPolicy(nil)},
		{"the root's payload", "/index.txt", 200, "0:home", "no-cache", contentSecurityPolicy(nil)},
		{"a segment's payload", "/sign-in/__next.sign-in.__PAGE__.txt", 200, "0:segment", "no-cache", contentSecurityPolicy(nil)},
		{"a built script, kept for a year", "/_next/static/chunks/app.js", 200, `console.log("vein")`, "public, max-age=31536000, immutable", contentSecurityPolicy(nil)},
		{"another file is itself", "/favicon.ico", 200, "\x00\x00\x01\x00", "no-cache", contentSecurityPolicy(nil)},
		{"an unknown path is the 404 page", "/nothing/here", 404, "<!DOCTYPE html>", "no-cache", pageCSP},
		{"an unknown built file is a bare 404, not a page", "/_next/static/chunks/gone.js", 404, "", "no-cache", contentSecurityPolicy(nil)},
		{"the 404 page by name is still not found", "/404", 404, "<!DOCTYPE html>", "no-cache", pageCSP},
		{"its file name too", "/404.html", 404, "<!DOCTYPE html>", "no-cache", pageCSP},
		{"Next's own name for it too", "/_not-found", 404, "<!DOCTYPE html>", "no-cache", pageCSP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(http.MethodGet, tc.target, nil)
			if rec.Code != tc.status || !strings.HasPrefix(rec.Body.String(), tc.body) {
				t.Fatalf("GET %s = %d %q, want %d starting %q", tc.target, rec.Code, rec.Body.String(), tc.status, tc.body)
			}
			for header, want := range map[string]string{
				"Cache-Control": tc.cache, "Content-Security-Policy": tc.csp,
				"X-Content-Type-Options": "nosniff", "Referrer-Policy": "same-origin",
			} {
				if got := rec.Header().Get(header); got != want {
					t.Errorf("%s = %q, want %q", header, got, want)
				}
			}
		})
	}
	t.Run("a path that climbs out stays inside", func(t *testing.T) {
		// ServeMux redirects such a path before the app sees it; the app
		// cleans it anyway.
		rec := httptest.NewRecorder()
		web.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/../../etc/passwd", nil))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "not found") {
			t.Errorf("GET /../../etc/passwd = %d %q, want the 404 page", rec.Code, rec.Body.String())
		}
	})
	t.Run("pages and payloads have their content types", func(t *testing.T) {
		for target, want := range map[string]string{
			"/sign-in": "text/html; charset=utf-8", "/nothing": "text/html; charset=utf-8",
			"/sign-in.txt": "text/plain; charset=utf-8", "/_next/static/chunks/app.css": "text/css; charset=utf-8",
		} {
			if got := send(http.MethodGet, target, nil).Header().Get("Content-Type"); got != want {
				t.Errorf("GET %s: Content-Type %q, want %q", target, got, want)
			}
		}
	})
	t.Run("the policy allows only the page's own inline scripts", func(t *testing.T) {
		csp := send(http.MethodGet, "/", nil).Header().Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "script-src 'self' '" + bootstrapHash + "';", "style-src 'self';", "frame-ancestors 'none'", "object-src 'none'", "base-uri 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("CSP %q lacks %q", csp, want)
			}
		}
		if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
			t.Errorf("CSP %q allows unsafe scripts", csp)
		}
	})
	t.Run("a page the browser has is not sent again", func(t *testing.T) {
		etag := send(http.MethodGet, "/sign-in", nil).Header().Get("ETag")
		if rec := send(http.MethodGet, "/sign-in", http.Header{"If-None-Match": {etag}}); etag == "" || rec.Code != http.StatusNotModified {
			t.Errorf("GET /sign-in with If-None-Match %q = %d, want 304", etag, rec.Code)
		}
	})
	t.Run("the API keeps its paths", func(t *testing.T) {
		if rec := send(http.MethodGet, "/api/v1/org", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), f.org.Name) {
			t.Errorf("GET /api/v1/org = %d %s, want the organisation", rec.Code, rec.Body.String())
		}
		if rec := send(http.MethodGet, "/api/v1/nothing", nil); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"not_found"`) {
			t.Errorf("GET /api/v1/nothing = %d %s, want the API's 404, not the app", rec.Code, rec.Body.String())
		}
		if rec := send(http.MethodGet, "/healthz", nil); rec.Code != http.StatusOK {
			t.Errorf("GET /healthz = %d, want 200", rec.Code)
		}
	})
	t.Run("only GET and HEAD reach the app", func(t *testing.T) {
		if rec := send(http.MethodPost, "/sign-in", nil); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("POST /sign-in = %d, Allow %q; want 405, GET, HEAD", rec.Code, rec.Header().Get("Allow"))
		}
		if rec := send(http.MethodHead, "/", nil); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Errorf("HEAD / = %d with %d bytes, want 200 and no body", rec.Code, rec.Body.Len())
		}
		if rec := send(http.MethodHead, "/nothing", nil); rec.Code != http.StatusNotFound || rec.Body.Len() != 0 {
			t.Errorf("HEAD /nothing = %d with %d bytes, want 404 and no body", rec.Code, rec.Body.Len())
		}
	})
	t.Run("without the app, there is no app", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = f.host
		rec := httptest.NewRecorder()
		f.srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET / without Web = %d, want 404", rec.Code)
		}
	})
}

// A directory that is not a build of the app is refused when the server
// starts, not on the first request.
func TestNewWebAppNeedsABuild(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files fstest.MapFS
		want  string
	}{
		{"no files", fstest.MapFS{}, "index.html"},
		{"no 404 page", fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html>")}}, "404.html"},
		{"no home page", fstest.MapFS{"404.html": {Data: []byte("<!DOCTYPE html>")}}, "index.html"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewWebApp(tc.files); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("NewWebApp = %v, want an error naming %s", err, tc.want)
			}
		})
	}
}

// In development the browser talks to vein-api at an organisation's
// subdomain, and vein-api passes every request the API does not take to the
// Next dev server, keeping the host, so the organisation, the session cookie
// and the CSRF check are as in production.
func TestTheDevProxyKeepsTheHost(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	var gotHost, gotPath string
	dev := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost, gotPath = r.Host, r.URL.RequestURI()
		_, _ = io.WriteString(w, "from next dev")
	}))
	t.Cleanup(dev.Close)
	target, err := url.Parse(dev.URL)
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Web: NewWebDevProxy(target)}, routes)
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = f.host
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	if rec := get("/link-line?result=linked"); rec.Code != http.StatusOK || rec.Body.String() != "from next dev" || gotHost != f.host || gotPath != "/link-line?result=linked" {
		t.Errorf("GET /link-line = %d %q, dev server saw host %q path %q; want its answer, for %s", rec.Code, rec.Body.String(), gotHost, gotPath, f.host)
	}
	gotPath = ""
	if rec := get("/api/v1/org"); rec.Code != http.StatusOK || gotPath != "" {
		t.Errorf("GET /api/v1/org = %d, dev server saw %q; want the API to answer it", rec.Code, gotPath)
	}
	dev.Close()
	if rec := get("/"); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "pnpm dev") {
		t.Errorf("GET / with the dev server down = %d %q, want 502 saying to run pnpm dev", rec.Code, rec.Body.String())
	}
}

// failingFS answers an open or stat of favicon.ico, or of any path under
// it, with err, as the operating system does for paths it cannot resolve
// or a file the server's user may not read.
type failingFS struct {
	fs.FS
	err error
}

func (f failingFS) Open(name string) (fs.File, error) {
	if strings.HasPrefix(name, "favicon.ico") {
		return nil, &fs.PathError{Op: "open", Path: name, Err: f.err}
	}
	return f.FS.Open(name)
}

// A path that names nothing in the build is the 404 page, whatever error
// the file system gives for it; only a build the server may not read is
// its own fault, logged and answered 503. Hidden files and anything that
// is not a regular file are never served.
func TestTheAppAnswersNotFoundForWhatItCannotServe(t *testing.T) {
	get := func(h http.Handler, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec
	}
	for _, err := range []error{syscall.ENOTDIR, syscall.ENAMETOOLONG, syscall.EINVAL, syscall.ELOOP, errors.New("odd")} {
		t.Run(err.Error(), func(t *testing.T) {
			var logged bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })
			web, nerr := NewWebApp(failingFS{exported, err})
			if nerr != nil {
				t.Fatal(nerr)
			}
			if rec := get(web, "/favicon.ico/x"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "not found") {
				t.Errorf("GET with open error %v = %d %q, want the 404 page", err, rec.Code, rec.Body.String())
			}
			if strings.Contains(logged.String(), "level=ERROR") {
				t.Errorf("open error %v logged at ERROR: %s", err, logged.String())
			}
		})
	}
	t.Run("a build the server may not read", func(t *testing.T) {
		web, err := NewWebApp(failingFS{exported, fs.ErrPermission})
		if err != nil {
			t.Fatal(err)
		}
		if rec := get(web, "/favicon.ico"); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET /favicon.ico unreadable = %d, want 503", rec.Code)
		}
	})
	web, err := NewWebApp(exported)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/.env", "/assets/.hidden/x.txt", "/pipe"} {
		if rec := get(web, target); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "not found") {
			t.Errorf("GET %s = %d %q, want the 404 page", target, rec.Code, rec.Body.String())
		}
	}
	if rec := get(web, "/.well-known/security.txt"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Contact") {
		t.Errorf("GET /.well-known/security.txt = %d %q, want the file", rec.Code, rec.Body.String())
	}
}

// Only JavaScript is hashed into the policy, and a script element ends at
// any closing tag the browser accepts.
func TestScriptHashesTakeOnlyInlineJavaScript(t *testing.T) {
	hash := func(s string) string {
		return scriptHashes([]byte("<script>" + s + "</script>"))[0]
	}
	for _, tc := range []struct {
		name, html string
		want       []string
	}{
		{"a closing tag with a space", `<script>self.a=1</script >`, []string{hash("self.a=1")}},
		{"a closing tag with a slash", `<script>self.a=1</script/>`, []string{hash("self.a=1")}},
		{"a module", `<script type="module">self.a=1</script>`, []string{hash("self.a=1")}},
		{"a JavaScript type", `<script type='text/javascript'>self.a=1</script>`, []string{hash("self.a=1")}},
		{"JSON data", `<script type="application/json">{"a":1}</script>`, nil},
		{"an unquoted data type", `<script type=application/ld+json>{"a":1}</script>`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scriptHashes([]byte(tc.html)); !slices.Equal(got, tc.want) {
				t.Errorf("scriptHashes(%q) = %q, want %q", tc.html, got, tc.want)
			}
		})
	}
}
