package main

// QA acceptance tests for VEIN-067 (serve HTTPS with automatic
// certificates). The ticket maps no AC; these tests prove the promises of
// the plan's Task 4 and decision D6. No test contacts Let's Encrypt or any
// outside network: VEIN_ACME_DIRECTORY points at a local listener that
// counts the connections it gets and drops them, and certificates the
// tests need are self-signed ones placed in the cache directory.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// fakeACME is a local stand-in for an ACME directory: it counts the
// connections it accepts and closes each at once, so a certificate request
// fails fast and is visible.
type fakeACME struct {
	ln    net.Listener
	conns atomic.Int64
}

func startFakeACME(t *testing.T) *fakeACME {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeACME{ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			f.conns.Add(1)
			_ = c.Close()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return f
}

func (f *fakeACME) directory() string { return "https://" + f.ln.Addr().String() + "/directory" }

// recordingListen opens real local listeners and remembers the addresses
// serve asked for and got.
type recordingListen struct {
	mu        sync.Mutex
	requested []string
	actual    []string
}

func (r *recordingListen) listen(ctx context.Context, network, addr string) (net.Listener, error) {
	ln, err := new(net.ListenConfig).Listen(ctx, network, addr)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requested = append(r.requested, addr)
	if err == nil {
		r.actual = append(r.actual, ln.Addr().String())
	}
	return ln, err
}

func (r *recordingListen) snapshot() (requested, actual []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.requested...), append([]string(nil), r.actual...)
}

// startServeRecording runs serve with getenv and rec's listen, and returns
// once serve has called ready, with a stop function and the result channel.
func startServeRecording(t *testing.T, getenv func(string) string, rec *recordingListen) (stop context.CancelFunc, done <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	readyc := make(chan struct{}, 1)
	result := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		result <- serve(ctx, getenv, rec.listen, func(string) { readyc <- struct{}{} })
	}()
	t.Cleanup(func() { cancel(); awaitReturn(t, "serve", finished) })
	select {
	case <-readyc:
	case err := <-result:
		t.Fatalf("serve returned before it listened: %v", err)
	case <-time.After(waitLimit):
		t.Fatalf("serve did not listen within %v", waitLimit)
	}
	return cancel, result
}

// seedCachedCertificate writes a self-signed certificate for host into the
// autocert cache directory, in autocert's format (key PEM, then
// certificates), and returns a pool that trusts it.
func seedCachedCertificate(t *testing.T, dir, host string) *x509.CertPool {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(67), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(90 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	if err := os.WriteFile(filepath.Join(dir, host), data, 0o600); err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return pool
}

// handshake dials addr with TLS for serverName (empty: no SNI) and reports
// whether the handshake succeeded.
func handshake(addr, serverName string) error {
	cfg := &tls.Config{ServerName: serverName, InsecureSkipVerify: true} //nolint:gosec // only whether a certificate is served matters
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: waitLimit}, "tcp", addr, cfg)
	if err == nil {
		_ = conn.Close()
	}
	return err
}

func TestVEIN067HostPolicyAsksTheDatabaseBeforeAnyACMECall(t *testing.T) {
	pool := testdb.New(t)
	slug := "qa67-" + randomHexString(t, 5)
	// A second organisation for the upper-case name: autocert remembers a
	// failed issuance for a name for a minute, so each name tried on to the
	// authority must be a different organisation.
	slug2 := "qa67-" + randomHexString(t, 5)
	for _, s := range []string{slug, slug2} {
		if _, err := org.Create(context.Background(), pool, org.NewOrg{Name: "QA 067 Hospital", Slug: s}); err != nil {
			t.Fatal(err)
		}
	}
	acme := startFakeACME(t)
	rec := &recordingListen{}
	stop, done := startServeRecording(t, envOf(map[string]string{
		"VEIN_DATABASE_URL":   pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":    "vein.example",
		"VEIN_TLS_CACHE_DIR":  t.TempDir(),
		"VEIN_HTTPS_ADDR":     "127.0.0.1:0",
		"VEIN_ADDR":           "127.0.0.1:0",
		"VEIN_ACME_DIRECTORY": acme.directory(),
	}), rec)
	_, actual := rec.snapshot()
	httpsAddr := actual[0]

	for _, name := range []string{
		"nobody-" + randomHexString(t, 4) + ".vein.example", // well formed, no such organisation
		"vein.example",                // the base domain itself
		"a." + slug + ".vein.example", // below an organisation's address
		slug + ".vein.example.evil",   // the base domain as a prefix
		slug + ".other.example",       // another domain
		"",                            // no server name at all
		"www.vein.example",            // a common guess
		strings.Repeat("x", 63) + ".vein.example", // too long for a slug
	} {
		t.Run("refused "+name, func(t *testing.T) {
			before := acme.conns.Load()
			if err := handshake(httpsAddr, name); err == nil {
				t.Fatalf("the handshake for %q succeeded", name)
			}
			if got := acme.conns.Load() - before; got != 0 {
				t.Errorf("the handshake for %q made %d connections to the ACME directory, want 0", name, got)
			}
		})
	}

	// An existing organisation's address passes the policy, so the manager
	// goes on to the authority: the fake directory sees it. This proves the
	// refusals above were the policy's and not a broken ACME setup.
	for _, name := range []string{slug + ".vein.example", strings.ToUpper(slug2) + ".VEIN.EXAMPLE"} {
		t.Run("allowed on to the authority "+name, func(t *testing.T) {
			before := acme.conns.Load()
			_ = handshake(httpsAddr, name) // fails: the fake authority issues nothing
			if acme.conns.Load() == before {
				t.Errorf("the handshake for %q never reached the ACME directory; want the policy to allow it", name)
			}
		})
	}

	stop()
	if err := waitServe(t, done); err != nil {
		t.Errorf("serve after its context ended = %v, want nil", err)
	}
}

func TestVEIN067HTTPSAndHTTPWithACachedCertificate(t *testing.T) {
	pool := testdb.New(t)
	slug := "qa67-" + randomHexString(t, 5)
	if _, err := org.Create(context.Background(), pool, org.NewOrg{Name: "QA 067 Hospital", Slug: slug}); err != nil {
		t.Fatal(err)
	}
	host := slug + ".vein.example"
	cache := t.TempDir()
	roots := seedCachedCertificate(t, cache, host)
	const token = "qa067token"
	if err := os.WriteFile(filepath.Join(cache, token+"+http-01"), []byte(token+".thumbprint"), 0o600); err != nil {
		t.Fatal(err)
	}
	acme := startFakeACME(t)
	rec := &recordingListen{}
	stop, done := startServeRecording(t, envOf(map[string]string{
		"VEIN_DATABASE_URL":   pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":    "vein.example",
		"VEIN_TLS_CACHE_DIR":  cache,
		"VEIN_HTTPS_ADDR":     "127.0.0.1:0",
		"VEIN_ADDR":           "127.0.0.1:0",
		"VEIN_ACME_DIRECTORY": acme.directory(),
	}), rec)
	requested, actual := rec.snapshot()
	if len(actual) != 2 || requested[0] != "127.0.0.1:0" || requested[1] != "127.0.0.1:0" {
		t.Fatalf("serve listened on %v (asked %v), want an HTTPS and an HTTP listener", actual, requested)
	}
	httpsAddr, httpAddr := actual[0], actual[1]

	dialer := &net.Dialer{Timeout: waitLimit}
	client := &http.Client{
		Timeout: waitLimit,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots},
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if strings.HasSuffix(addr, ":443") {
					return dialer.DialContext(ctx, network, httpsAddr)
				}
				return dialer.DialContext(ctx, network, httpAddr)
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Cleanup(client.CloseIdleConnections)
	send := func(t *testing.T, method, u, hostHeader string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		if hostHeader != "" {
			req.Host = hostHeader
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, u, err)
		}
		body, _ := io.ReadAll(resp.Body) // a read error shows as a wrong body
		_ = resp.Body.Close()
		return resp, strings.TrimSpace(string(body))
	}

	t.Run("HSTS on every HTTPS answer", func(t *testing.T) {
		for _, c := range []struct {
			method, path, host string
			status             int
		}{
			{http.MethodGet, "/healthz", "", http.StatusOK},
			{http.MethodGet, "/api/v1/org", "", http.StatusOK},
			{http.MethodGet, "/api/v1/people", "", http.StatusUnauthorized},
			{http.MethodGet, "/api/v1/no-such-route", "", 0},
			{http.MethodPost, "/api/v1/auth/login", "", 0},
			{http.MethodHead, "/healthz", "", 0},
			{http.MethodGet, "/api/v1/org", "other.vein.example", 0}, // SNI the org, Host another name
		} {
			resp, body := send(t, c.method, "https://"+host+c.path, c.host)
			if got := resp.Header.Get("Strict-Transport-Security"); got != "max-age=63072000" {
				t.Errorf("%s https %s (Host %q) = %d, HSTS %q; want max-age=63072000", c.method, c.path, c.host, resp.StatusCode, got)
			}
			if c.status != 0 && resp.StatusCode != c.status {
				t.Errorf("%s https %s = %d %q, want %d", c.method, c.path, resp.StatusCode, body, c.status)
			}
			if c.path == "/api/v1/org" && c.host == "" && !strings.Contains(body, `"slug":"`+slug+`"`) {
				t.Errorf("GET https /api/v1/org = %q, want the organisation %s", body, slug)
			}
			t.Logf("%s https %s (Host %q) -> %d", c.method, c.path, c.host, resp.StatusCode)
		}
	})

	t.Run("HTTP redirects GET and HEAD to HTTPS, path and query kept", func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			resp, _ := send(t, method, "http://"+host+"/shifts?date=2026-11-02&unit=a%20b", "")
			want := "https://" + host + "/shifts?date=2026-11-02&unit=a%20b"
			if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != want {
				t.Errorf("%s http = %d, Location %q; want 302 to %s", method, resp.StatusCode, resp.Header.Get("Location"), want)
			}
		}
	})

	t.Run("HTTP answers http-01 challenges only for an organisation's address", func(t *testing.T) {
		resp, body := send(t, http.MethodGet, "http://"+host+"/.well-known/acme-challenge/"+token, "")
		if resp.StatusCode != http.StatusOK || body != token+".thumbprint" {
			t.Errorf("challenge at %s = %d %q, want 200 with the key authorisation", host, resp.StatusCode, body)
		}
		resp, _ = send(t, http.MethodGet, "http://"+host+"/.well-known/acme-challenge/unknown", "")
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("unknown challenge token = %d, want 404 (not a redirect)", resp.StatusCode)
		}
		resp, _ = send(t, http.MethodGet, "http://nobody.vein.example/.well-known/acme-challenge/"+token, "")
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("challenge at an unknown organisation = %d, want 403 from the host policy", resp.StatusCode)
		}
	})

	t.Run("report: other methods and HSTS over plain HTTP", func(t *testing.T) {
		// Not defined by the ticket: recorded, not required.
		resp, _ := send(t, http.MethodPost, "http://"+host+"/api/v1/auth/login", "")
		t.Logf("POST http -> %d, Location %q", resp.StatusCode, resp.Header.Get("Location"))
		resp, _ = send(t, http.MethodGet, "http://"+host+"/", "")
		t.Logf("GET http HSTS header %q", resp.Header.Get("Strict-Transport-Security"))
		resp, _ = send(t, http.MethodGet, "http://"+host+"/x", host+":80")
		t.Logf("GET http with Host %s:80 -> %d, Location %q", host, resp.StatusCode, resp.Header.Get("Location"))
	})

	if n := acme.conns.Load(); n != 0 {
		t.Errorf("serving a cached certificate made %d connections to the ACME directory, want 0", n)
	}
	stop()
	if err := waitServe(t, done); err != nil {
		t.Errorf("serve after its context ended = %v, want nil", err)
	}
	for _, a := range []string{httpsAddr, httpAddr} {
		if conn, err := net.DialTimeout("tcp", a, time.Second); err == nil {
			_ = conn.Close()
			t.Errorf("%s still accepts connections after serve returned", a)
		}
	}
}

func TestVEIN067WithoutTheCacheDirectoryServingIsUnchanged(t *testing.T) {
	pool := testdb.New(t)
	for _, c := range []struct {
		name string
		env  map[string]string
	}{
		{"unset", map[string]string{}},
		{"blank", map[string]string{"VEIN_TLS_CACHE_DIR": "   "}},
		{"unset, with the HTTPS variables", map[string]string{"VEIN_HTTPS_ADDR": "127.0.0.1:1", "VEIN_ACME_DIRECTORY": "http://ignored"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			env := map[string]string{
				"VEIN_DATABASE_URL": pool.Config().ConnString(),
				"VEIN_ADDR":         "127.0.0.1:0",
				"VEIN_BASE_DOMAIN":  "vein.example",
			}
			for k, v := range c.env {
				env[k] = v
			}
			rec := &recordingListen{}
			stop, done := startServeRecording(t, envOf(env), rec)
			requested, actual := rec.snapshot()
			if len(requested) != 1 || requested[0] != "127.0.0.1:0" {
				t.Errorf("serve listened on %v, want only VEIN_ADDR", requested)
			}
			client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}
			t.Cleanup(client.CloseIdleConnections)
			resp, err := client.Get("http://" + actual[0] + "/healthz")
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK || resp.Header.Get("Strict-Transport-Security") != "" {
				t.Errorf("GET http /healthz = %d, HSTS %q; want 200 over plain HTTP with no HSTS",
					resp.StatusCode, resp.Header.Get("Strict-Transport-Security"))
			}
			stop()
			if err := waitServe(t, done); err != nil {
				t.Errorf("serve = %v, want nil", err)
			}
		})
	}
}

func TestVEIN067BadTLSSettingsFailBeforeServeConnects(t *testing.T) {
	base := func(extra map[string]string) func(string) string {
		env := map[string]string{
			"VEIN_DATABASE_URL":  "postgres://unused@127.0.0.1:1/unused",
			"VEIN_BASE_DOMAIN":   "vein.example",
			"VEIN_TLS_CACHE_DIR": "/nonexistent/vein-tls",
		}
		for k, v := range extra {
			if v == "<unset>" {
				delete(env, k)
				continue
			}
			env[k] = v
		}
		return envOf(env)
	}
	for _, c := range []struct {
		name  string
		extra map[string]string
		want  string
	}{
		{"localhost by default", map[string]string{"VEIN_BASE_DOMAIN": "<unset>"}, "VEIN_TLS_CACHE_DIR needs VEIN_BASE_DOMAIN"},
		{"localhost given", map[string]string{"VEIN_BASE_DOMAIN": "LocalHost."}, "VEIN_TLS_CACHE_DIR needs VEIN_BASE_DOMAIN"},
		// serverDeps refuses the dev proxy off localhost before the TLS check runs.
		{"the dev proxy", map[string]string{"VEIN_WEB_DEV_URL": "http://127.0.0.1:3000"}, "VEIN_WEB_DEV_URL"},
		{"the dev proxy on localhost", map[string]string{"VEIN_BASE_DOMAIN": "<unset>", "VEIN_WEB_DEV_URL": "http://127.0.0.1:3000"}, "VEIN_TLS_CACHE_DIR"},
		{"a plain-HTTP directory", map[string]string{"VEIN_ACME_DIRECTORY": "http://acme.example/directory"}, "VEIN_ACME_DIRECTORY must be an https URL"},
		{"a directory with no host", map[string]string{"VEIN_ACME_DIRECTORY": "https://"}, "VEIN_ACME_DIRECTORY must be an https URL"},
		{"a directory that is not a URL", map[string]string{"VEIN_ACME_DIRECTORY": "letsencrypt"}, "VEIN_ACME_DIRECTORY must be an https URL"},
		{"a directory with a bad escape", map[string]string{"VEIN_ACME_DIRECTORY": "https://acme.example/%zz"}, "VEIN_ACME_DIRECTORY must be an https URL"},
	} {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			err := serveRefused(t, base(c.extra))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("serve = %v, want an error containing %q", err, c.want)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("serve took %v to refuse, want it to fail fast", d)
			}
		})
	}
}

func TestVEIN067AnAddressInUseIsReportedAndNothingIsLeftListening(t *testing.T) {
	pool := testdb.New(t)
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = busy.Close() })
	for _, c := range []struct{ name, https, http string }{
		{"the HTTPS address", busy.Addr().String(), "127.0.0.1:0"},
		{"the HTTP address", "127.0.0.1:0", busy.Addr().String()},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := &recordingListen{}
			ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
			defer cancel()
			err := serve(ctx, envOf(map[string]string{
				"VEIN_DATABASE_URL":   pool.Config().ConnString(),
				"VEIN_BASE_DOMAIN":    "vein.example",
				"VEIN_TLS_CACHE_DIR":  t.TempDir(),
				"VEIN_HTTPS_ADDR":     c.https,
				"VEIN_ADDR":           c.http,
				"VEIN_ACME_DIRECTORY": "https://acme.invalid/directory",
			}), rec.listen, func(a string) { t.Errorf("serve called ready(%s), want it to fail first", a) })
			if err == nil || !strings.Contains(err.Error(), busy.Addr().String()) {
				t.Errorf("serve = %v, want an error naming %s", err, busy.Addr())
			}
			_, actual := rec.snapshot()
			for _, a := range actual {
				if conn, err := net.DialTimeout("tcp", a, time.Second); err == nil {
					_ = conn.Close()
					t.Errorf("%s still accepts connections after serve failed", a)
				}
			}
		})
	}
}
