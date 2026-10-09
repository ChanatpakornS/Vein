package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// serve answers the API at each organisation's subdomain of
// VEIN_BASE_DOMAIN, and marks the session cookie Secure off localhost.
func TestServeAnswersTheAPIAtAnOrganisationsSubdomain(t *testing.T) {
	pool := testdb.New(t)
	slug := "srv-" + randomHexString(t, 5)
	o, err := org.Create(context.Background(), pool, org.NewOrg{Name: "Serve Hospital", Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	addr, _, _ := startServe(t, envOf(map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_ADDR":         "127.0.0.1:0",
		"VEIN_BASE_DOMAIN":  "vein.example",
	}))
	client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/v1/org", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = slug + ".vein.example"
	a := do(client, req)
	if a.err != nil || a.status != http.StatusOK || a.body != `{"name":"Serve Hospital","slug":"`+slug+`","defaultLanguage":"th","timeZone":"Asia/Bangkok"}` {
		t.Errorf("GET /api/v1/org at %s = %d %q (error %v), want %s", req.Host, a.status, a.body, a.err, o.Name)
	}
	req.Host = slug + ".localhost"
	if a := do(client, req); a.status != http.StatusNotFound {
		t.Errorf("GET /api/v1/org at %s = %d %q, want 404: the base domain is vein.example", req.Host, a.status, a.body)
	}
}

func TestServerDepsMarksCookiesSecureOffLocalhost(t *testing.T) {
	for _, tc := range []struct {
		env    map[string]string
		domain string
		secure bool
	}{
		{nil, "localhost", false},
		{map[string]string{"VEIN_BASE_DOMAIN": "vein.example"}, "vein.example", true},
		{map[string]string{"VEIN_BASE_DOMAIN": " LocalHost. "}, "localhost", false},
	} {
		d, err := serverDeps(nil, envOf(tc.env))
		if err != nil || d.BaseDomain != tc.domain || d.SecureCookies != tc.secure {
			t.Errorf("serverDeps(%v) = domain %q, secure %v, error %v; want %q, %v", tc.env, d.BaseDomain, d.SecureCookies, err, tc.domain, tc.secure)
		}
	}
}

// AC-09: LINE linking uses the LINE Login channel in VEIN_LINE_CHANNEL_ID
// and VEIN_LINE_CHANNEL_SECRET; without both it is unavailable, and with
// only one serve refuses to start, naming the variables but never their
// values.
func TestAC09ServerDepsReadsTheLINEChannel(t *testing.T) {
	t.Run("AC-09/a channel gives a LINE Login client for it", func(t *testing.T) {
		d, err := serverDeps(nil, envOf(map[string]string{"VEIN_LINE_CHANNEL_ID": "1660000000", "VEIN_LINE_CHANNEL_SECRET": "s3cret"}))
		c, ok := d.LINE.(*line.LoginClient)
		if err != nil || !ok || c.ChannelID != "1660000000" || c.ChannelSecret != "s3cret" {
			t.Errorf("serverDeps with a channel = %+v, %v; want a LoginClient for it", d.LINE, err)
		}
	})
	t.Run("AC-09/no channel leaves linking unavailable", func(t *testing.T) {
		if d, err := serverDeps(nil, envOf(nil)); err != nil || d.LINE != nil {
			t.Errorf("serverDeps without a channel = %+v, %v; want no LINE provider", d.LINE, err)
		}
	})
	t.Run("AC-09/half a channel is refused without its value", func(t *testing.T) {
		for _, half := range []map[string]string{{"VEIN_LINE_CHANNEL_ID": "1660000000"}, {"VEIN_LINE_CHANNEL_SECRET": "s3cret"}} {
			_, err := serverDeps(nil, envOf(half))
			if err == nil || strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "1660000000") {
				t.Errorf("serverDeps(%v) = %v, want a refusal that names the variables only", half, err)
			}
		}
	})
}

// The app comes from VEIN_WEB_DIR, a build of src/web, or in development
// from the Next dev server at VEIN_WEB_DEV_URL; a bad setting stops serve
// at startup.
func TestServerDepsReadsTheApp(t *testing.T) {
	built := t.TempDir()
	for _, name := range []string{"index.html", "404.html"} {
		if err := os.WriteFile(filepath.Join(built, name), []byte("<!DOCTYPE html>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name   string
		env    map[string]string
		web    bool
		refuse string // part of the error, if serverDeps refuses
	}{
		{"no app", nil, false, ""},
		{"a build", map[string]string{"VEIN_WEB_DIR": built}, true, ""},
		{"a directory that is not a build", map[string]string{"VEIN_WEB_DIR": t.TempDir()}, false, "index.html"},
		{"the dev server", map[string]string{"VEIN_WEB_DEV_URL": "http://127.0.0.1:3000"}, true, ""},
		{"both", map[string]string{"VEIN_WEB_DIR": built, "VEIN_WEB_DEV_URL": "http://127.0.0.1:3000"}, false, "not both"},
		{"a dev address that is not one", map[string]string{"VEIN_WEB_DEV_URL": "127.0.0.1:3000"}, false, "VEIN_WEB_DEV_URL"},
		{"a dev address with a path", map[string]string{"VEIN_WEB_DEV_URL": "http://127.0.0.1:3000/app"}, false, "VEIN_WEB_DEV_URL"},
		{"the dev server off localhost", map[string]string{"VEIN_WEB_DEV_URL": "http://127.0.0.1:3000", "VEIN_BASE_DOMAIN": "vein.example"}, false, "development only"},
		{"the dev server at localhost", map[string]string{"VEIN_WEB_DEV_URL": "http://localhost:3000"}, true, ""},
		{"the dev server at [::1]", map[string]string{"VEIN_WEB_DEV_URL": "http://[::1]:3000"}, true, ""},
		{"the dev server on another machine", map[string]string{"VEIN_WEB_DEV_URL": "http://192.168.1.5:3000"}, false, "this machine"},
		{"the dev server at a name", map[string]string{"VEIN_WEB_DEV_URL": "http://dev.example:3000"}, false, "this machine"},
		{"the dev server at a name under localhost", map[string]string{"VEIN_WEB_DEV_URL": "http://localhost.evil.example:3000"}, false, "this machine"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := serverDeps(nil, envOf(tc.env))
			switch {
			case tc.refuse != "" && (err == nil || !strings.Contains(err.Error(), tc.refuse)):
				t.Errorf("serverDeps = %v, want an error naming %q", err, tc.refuse)
			case tc.refuse == "" && (err != nil || (d.Web != nil) != tc.web):
				t.Errorf("serverDeps = app %v, %v; want an app: %v", d.Web != nil, err, tc.web)
			}
		})
	}
}

// VEIN_BASE_DOMAIN is normalised as DNS reads it, and a value that is not a
// bare domain is refused, since every request would otherwise answer 404.
func TestTheBaseDomainIsABareDomain(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"", "localhost"},
		{"vein.example", "vein.example"},
		{"  Vein.Example  ", "vein.example"},
		{"vein.example.", "vein.example"},
		{"xn--vein-8qa.example", "xn--vein-8qa.example"},
		{"a-b.c1", "a-b.c1"},
	} {
		got, err := baseDomain(envOf(map[string]string{"VEIN_BASE_DOMAIN": tc.value}))
		if err != nil || got != tc.want {
			t.Errorf("baseDomain(%q) = %q, %v; want %q", tc.value, got, err, tc.want)
		}
	}
	for _, bad := range []string{
		"localhost:8080", "vein.example/", "https://vein.example", "admin@vein.example", "vein example",
		".vein.example", "vein.example..", "vein..example", "   ", ".", "-vein.example", "vein-.example",
		"vein_ex.example", strings.Repeat("a", 64) + ".example", strings.Repeat("abcdefghi.", 26) + "example",
	} {
		got, err := baseDomain(envOf(map[string]string{"VEIN_BASE_DOMAIN": bad}))
		if err == nil || !strings.Contains(err.Error(), "VEIN_BASE_DOMAIN") {
			t.Errorf("baseDomain(%q) = %q, %v; want an error naming VEIN_BASE_DOMAIN", bad, got, err)
		}
	}
}

// serve and create-org refuse a bad VEIN_BASE_DOMAIN before they connect to
// the database or listen.
func TestABadBaseDomainIsRefusedAtStartup(t *testing.T) {
	env := envOf(map[string]string{"VEIN_DATABASE_URL": "postgres://nobody@127.0.0.1:1/none", "VEIN_BASE_DOMAIN": "localhost:8080"})
	listen := func(context.Context, string, string) (net.Listener, error) {
		t.Error("serve listened")
		return nil, errors.New("not listening")
	}
	if err := serve(context.Background(), env, listen, nil); err == nil || !strings.Contains(err.Error(), "VEIN_BASE_DOMAIN") {
		t.Errorf("serve = %v, want an error naming VEIN_BASE_DOMAIN", err)
	}
	var out bytes.Buffer
	err := createOrg(context.Background(), []string{
		"-name", "Wattana Hospital", "-slug", "wattana", "-admin-staff-id", "A0001", "-admin-name", "Somchai Jaidee",
	}, env, &out, createdAt)
	if err == nil || !strings.Contains(err.Error(), "VEIN_BASE_DOMAIN") || out.Len() != 0 {
		t.Errorf("create-org = %v, output %q; want an error naming VEIN_BASE_DOMAIN and no output", err, out.String())
	}
}

// The server bounds how long a request may take to arrive and how long an
// idle connection is kept, so slow or idle clients cannot hold connections.
func TestTheServerBoundsSlowAndIdleConnections(t *testing.T) {
	srv := newHTTPServer(http.NotFoundHandler())
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Errorf("ReadHeaderTimeout %v, ReadTimeout %v, IdleTimeout %v; want each bounded", srv.ReadHeaderTimeout, srv.ReadTimeout, srv.IdleTimeout)
	}
}

// do sends req with client and returns the answer, its body trimmed.
func do(client *http.Client, req *http.Request) answer {
	resp, err := client.Do(req)
	if err != nil {
		return answer{err: err}
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // read in full above, or failed reading, reported below
	return answer{status: resp.StatusCode, body: strings.TrimSpace(string(body)), err: err}
}
