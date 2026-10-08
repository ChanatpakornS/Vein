package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// webApp serves the app's static export, the files `pnpm build` writes to
// src/web/out: one HTML file per route, such as sign-in.html for /sign-in,
// and the scripts and styles under _next/.
type webApp struct {
	files fs.FS
	// pages are the export's HTML files by name, such as "sign-in.html",
	// read when the server starts.
	pages map[string]webPage
}

// webPage is one HTML file of the export.
type webPage struct {
	body []byte
	etag string
	// csp is the page's Content-Security-Policy: it allows the page's own
	// inline scripts by their hashes, and no other inline script.
	csp string
}

// inlineScript matches a script element and its content. React escapes
// "<" in every attribute value and text it renders, and Next escapes
// "</script" inside the scripts it writes, so a match is one element.
var inlineScript = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)

// hasSrc matches a script element's src attribute.
var hasSrc = regexp.MustCompile(`(?i)\ssrc\s*=`)

// contentSecurityPolicy returns the policy for a page whose inline scripts
// have the given CSP hashes: scripts from this origin and those inline
// scripts only, styles and fonts from this origin only (the export has no
// inline style), and no framing. Next's exported pages carry inline
// bootstrap scripts, and a static export has no server to give them a
// nonce, so the policy names their hashes instead of allowing
// 'unsafe-inline'.
func contentSecurityPolicy(scriptHashes []string) string {
	script := "script-src 'self'"
	for _, h := range scriptHashes {
		script += " '" + h + "'"
	}
	return "default-src 'self'; " + script + "; style-src 'self'; img-src 'self' data:; font-src 'self'; " +
		"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
}

// scriptHashes returns the CSP hashes of html's inline scripts, sorted and
// without repeats. A browser hashes a script's text after turning each CR LF
// and lone CR into LF, so the hash is taken the same way.
func scriptHashes(html []byte) []string {
	var hashes []string
	for _, m := range inlineScript.FindAllSubmatch(html, -1) {
		if hasSrc.Match(m[1]) {
			continue
		}
		text := bytes.ReplaceAll(bytes.ReplaceAll(m[2], []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
		sum := sha256.Sum256(text)
		hashes = append(hashes, "sha256-"+base64.StdEncoding.EncodeToString(sum[:]))
	}
	slices.Sort(hashes)
	return slices.Compact(hashes)
}

// NewWebApp returns the handler that serves the app's static export from
// files, for GET and HEAD; any other method answers 405. A path is served,
// in this order, as the page <path>.html or <path>/index.html ("/" is
// index.html), as the file it names, or as 404.html with status 404. Files
// under _next/static/ have content-hashed names, so browsers keep them for a
// year; everything else is sent with no-cache, so a new build is seen as
// soon as the server restarts with it. Every response carries the security
// headers, and every page the Content-Security-Policy for its own inline
// scripts.
//
// NewWebApp reads every HTML file once, now. It returns an error if files
// has no index.html or no 404.html, which every `next build` with output
// 'export' writes.
func NewWebApp(files fs.FS) (http.Handler, error) {
	a := &webApp{files: files, pages: map[string]webPage{}}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || path.Ext(name) != ".html" {
			return nil
		}
		body, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		a.pages[name] = webPage{body: body, etag: `"` + hex.EncodeToString(sum[:16]) + `"`,
			csp: contentSecurityPolicy(scriptHashes(body))}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the app's files: %w", err)
	}
	for _, required := range []string{"index.html", "404.html"} {
		if _, ok := a.pages[required]; !ok {
			return nil, fmt.Errorf("the app's files have no %s; build them with pnpm build in src/web", required)
		}
	}
	return a, nil
}

func (a *webApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index"
	}
	for _, page := range []string{name + ".html", name + "/index.html", name} {
		if p, ok := a.pages[page]; ok {
			a.servePage(w, r, http.StatusOK, p)
			return
		}
	}
	if a.serveFile(w, r, name) {
		return
	}
	a.servePage(w, r, http.StatusNotFound, a.pages["404.html"])
}

// servePage sends page p with status.
func (a *webApp) servePage(w http.ResponseWriter, r *http.Request, status int, p webPage) {
	h := w.Header()
	h.Set("Content-Security-Policy", p.csp)
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Type", "text/html; charset=utf-8")
	if status == http.StatusOK {
		h.Set("ETag", p.etag)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(p.body))
		return
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		// The status line is sent, so a failed write cannot change the
		// response; the client has gone.
		_, _ = w.Write(p.body)
	}
}

// serveFile sends the file name, if it exists, and reports whether it
// answered.
func (a *webApp) serveFile(w http.ResponseWriter, r *http.Request, name string) bool {
	f, err := a.files.Open(name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
		return false
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "web: open the app's file", "name", name, "err", err)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return true
	}
	defer func() { _ = f.Close() }() // read-only; a close error loses nothing
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	content, ok := f.(io.ReadSeeker)
	if !ok {
		b, err := io.ReadAll(f)
		if err != nil {
			slog.ErrorContext(r.Context(), "web: read the app's file", "name", name, "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return true
		}
		content = bytes.NewReader(b)
	}
	h := w.Header()
	h.Set("Content-Security-Policy", contentSecurityPolicy(nil))
	if strings.HasPrefix(name, "_next/static/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, name, info.ModTime(), content)
	return true
}

// NewWebDevProxy returns the handler that, in development, passes every
// request it gets to the Next dev server at target (`pnpm dev`), with the
// Host header unchanged, so the browser talks only to vein-api at an
// organisation's subdomain, as in production, and the dev server's pages,
// scripts and live-reload websocket come through it. It adds no security
// header: the dev server's pages need eval and inline scripts.
func NewWebDevProxy(target *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = pr.In.Host // the organisation is in the host (A1)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.WarnContext(r.Context(), "web: the app's dev server did not answer", "target", target.String(), "err", err)
			http.Error(w, "the app's dev server at "+target.String()+" did not answer; run pnpm dev in src/web",
				http.StatusBadGateway)
		},
	}
}
