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
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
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

// inlineScript matches a script element and its content, which ends, as in
// a browser, at the first "</script" followed by a space, "/" or ">". React
// escapes "<" in every attribute value and text it renders, and Next
// escapes "</script" inside the scripts it writes, so a match is one
// element.
var inlineScript = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script[\s/>]`)

// hasSrc matches a script element's src attribute.
var hasSrc = regexp.MustCompile(`(?i)\ssrc\s*=`)

// scriptType matches a script element's type attribute, quoted or not.
var scriptType = regexp.MustCompile(`(?i)\stype\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>]+))`)

// javaScriptTypes are the type attributes, lower-cased and trimmed, with
// which a browser runs a script element's text: the JavaScript MIME types
// HTML lists, and module. Any other type is data, which the policy need
// not allow.
var javaScriptTypes = map[string]bool{
	"": true, "module": true,
	"application/ecmascript": true, "application/javascript": true, "application/x-ecmascript": true,
	"application/x-javascript": true, "text/ecmascript": true, "text/javascript": true,
	"text/javascript1.0": true, "text/javascript1.1": true, "text/javascript1.2": true,
	"text/javascript1.3": true, "text/javascript1.4": true, "text/javascript1.5": true,
	"text/jscript": true, "text/livescript": true, "text/x-ecmascript": true, "text/x-javascript": true,
}

// runsAsJavaScript reports whether a script element with attrs runs its
// text as JavaScript, by its type attribute.
func runsAsJavaScript(attrs []byte) bool {
	m := scriptType.FindSubmatch(attrs)
	if m == nil {
		return true
	}
	t := string(m[1]) + string(m[2]) + string(m[3])
	return javaScriptTypes[strings.ToLower(strings.TrimSpace(t))]
}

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
// without repeats; scripts with a src, and data scripts such as
// application/json, are left out. A browser hashes a script's text after turning each CR LF
// and lone CR into LF, so the hash is taken the same way.
func scriptHashes(html []byte) []string {
	var hashes []string
	for _, m := range inlineScript.FindAllSubmatch(html, -1) {
		if hasSrc.Match(m[1]) || !runsAsJavaScript(m[1]) {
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
// index.html), as the regular file it names, or as 404.html with status
// 404. The not-found page asked for by name (/404, /404.html, /_not-found)
// has status 404 too. A path with a hidden segment, one starting with ".",
// names nothing, except under /.well-known/. A missing file under _next/,
// which only a script or style element asks for, is a 404 with no body.
// Files under _next/static/ have content-hashed names, so browsers keep
// them for a year; everything else is sent with no-cache. Every response
// carries the security headers, and every page the Content-Security-Policy
// for its own inline scripts.
//
// NewWebApp reads every HTML file once, now, so a new build is served only
// once the server restarts. It returns an error if files has no index.html
// or no 404.html, which every `next build` with output 'export' writes.
func NewWebApp(files fs.FS) (http.Handler, error) {
	a := &webApp{files: files, pages: map[string]webPage{}}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || path.Ext(name) != ".html" {
			return nil
		}
		if info, err := fs.Stat(files, name); err != nil || !info.Mode().IsRegular() {
			return nil // not a page: a link to nothing, or no regular file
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
	notFound := a.pages["404.html"]
	if hidden(name) {
		a.servePage(w, r, http.StatusNotFound, notFound)
		return
	}
	for _, page := range []string{name + ".html", name + "/index.html", name} {
		if p, ok := a.pages[page]; ok {
			status := http.StatusOK
			if notFoundPages[page] {
				status, p = http.StatusNotFound, notFound
			}
			a.servePage(w, r, status, p)
			return
		}
	}
	switch a.serveFile(w, r, name) {
	case fileServed:
	case fileMissing:
		if strings.HasPrefix(name, "_next/") {
			// A script or style element asked for it; a page would be
			// read as neither.
			h.Set("Content-Security-Policy", contentSecurityPolicy(nil))
			h.Set("Cache-Control", "no-cache")
			w.WriteHeader(http.StatusNotFound)
			return
		}
		a.servePage(w, r, http.StatusNotFound, notFound)
	default:
		a.servePage(w, r, http.StatusNotFound, notFound)
	}
}

// notFoundPages are the export's names for its not-found page, which is
// never served with status 200.
var notFoundPages = map[string]bool{
	"404.html": true, "404/index.html": true, "_not-found.html": true, "_not-found/index.html": true,
}

// hidden reports whether the cleaned path name has a segment starting with
// ".", other than .well-known: no such file is part of the app.
func hidden(name string) bool {
	for seg := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(seg, ".") && seg != ".well-known" {
			return true
		}
	}
	return false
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

// fileResult is what serveFile did.
type fileResult int

const (
	fileServed     fileResult = iota // it answered, with the file or a 503
	fileMissing                      // nothing has the name
	fileNotRegular                   // the name is a directory or another non-regular file
)

// serveFile sends the regular file name, if there is one. Any error
// resolving the name means there is none (ENOTDIR, ENAMETOOLONG and EINVAL
// among them, which any client can cause), except a permission error: the
// build is unreadable, which is logged and answered 503.
func (a *webApp) serveFile(w http.ResponseWriter, r *http.Request, name string) fileResult {
	// Stat first, so a FIFO or device is never opened.
	info, err := fs.Stat(a.files, name)
	if err != nil {
		return a.fileError(w, r, name, err)
	}
	if !info.Mode().IsRegular() {
		return fileNotRegular
	}
	f, err := a.files.Open(name)
	if err != nil {
		return a.fileError(w, r, name, err)
	}
	defer func() { _ = f.Close() }() // read-only; a close error loses nothing
	content, ok := f.(io.ReadSeeker)
	if !ok {
		b, err := io.ReadAll(f)
		if err != nil {
			logging.Error(r.Context(), "web: read the app's file", err, "name", name)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return fileServed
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
	return fileServed
}

// fileError answers err from finding or opening the file name: a
// permission error is logged and answered 503; any other means the file is
// missing.
func (a *webApp) fileError(w http.ResponseWriter, r *http.Request, name string, err error) fileResult {
	if !errors.Is(err, fs.ErrPermission) {
		return fileMissing
	}
	logging.Error(r.Context(), "web: the app's file cannot be read", err, "name", name)
	http.Error(w, "unavailable", http.StatusServiceUnavailable)
	return fileServed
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
			logging.Warn(r.Context(), "web: the app's dev server did not answer", "target", target.String(), "err", err)
			http.Error(w, "the app's dev server at "+target.String()+" did not answer; run pnpm dev in src/web",
				http.StatusBadGateway)
		},
	}
}
