package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestReadTLSSettingsTurnsHTTPSOnWithACacheDirectory(t *testing.T) {
	t.Run("off without VEIN_TLS_CACHE_DIR", func(t *testing.T) {
		if s, err := readTLSSettings(envOf(nil), "vein.example"); s != nil || err != nil {
			t.Errorf("readTLSSettings = %+v, %v; want nil, nil", s, err)
		}
	})
	t.Run("on, with Let's Encrypt and the standard ports by default", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "tls")
		s, err := readTLSSettings(envOf(map[string]string{"VEIN_TLS_CACHE_DIR": dir}), "vein.example")
		want := tlsSettings{cacheDir: dir, httpsAddr: ":443", httpAddr: ":80",
			directory: autocert.DefaultACMEDirectory}
		if err != nil || s == nil || *s != want {
			t.Errorf("readTLSSettings = %+v, %v; want %+v", s, err, want)
		}
	})
	t.Run("on, with every setting given", func(t *testing.T) {
		dir := t.TempDir()
		s, err := readTLSSettings(envOf(map[string]string{
			"VEIN_TLS_CACHE_DIR": dir, "VEIN_HTTPS_ADDR": ":8443", "VEIN_ADDR": ":8080",
			"VEIN_ACME_EMAIL": "ops@vein.example", "VEIN_ACME_DIRECTORY": "https://acme-staging-v02.api.letsencrypt.org/directory",
		}), "vein.example")
		want := tlsSettings{cacheDir: dir, httpsAddr: ":8443", httpAddr: ":8080", email: "ops@vein.example",
			directory: "https://acme-staging-v02.api.letsencrypt.org/directory"}
		if err != nil || s == nil || *s != want {
			t.Errorf("readTLSSettings = %+v, %v; want %+v", s, err, want)
		}
	})
	for _, tc := range []struct {
		name, domain string
		env          map[string]string
		want         string
	}{
		{"on localhost", "localhost", map[string]string{"VEIN_TLS_CACHE_DIR": "/c"}, "needs VEIN_BASE_DOMAIN"},
		{"with the dev proxy", "vein.example", map[string]string{"VEIN_TLS_CACHE_DIR": "/c", "VEIN_WEB_DEV_URL": "http://127.0.0.1:3000"},
			"cannot be set with VEIN_WEB_DEV_URL"},
		{"with a plain-HTTP directory", "vein.example", map[string]string{"VEIN_TLS_CACHE_DIR": "/c", "VEIN_ACME_DIRECTORY": "http://acme.example/dir"},
			"must be an https URL"},
	} {
		t.Run("refused "+tc.name, func(t *testing.T) {
			if s, err := readTLSSettings(envOf(tc.env), tc.domain); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("readTLSSettings = %+v, %v; want an error containing %q", s, err, tc.want)
			}
		})
	}
}

func TestServeRefusesHTTPSOnLocalhostBeforeItConnects(t *testing.T) {
	err := serveRefused(t, envOf(map[string]string{"VEIN_TLS_CACHE_DIR": t.TempDir(), "VEIN_DATABASE_URL": "postgres://unused"}))
	if err == nil || !strings.Contains(err.Error(), "needs VEIN_BASE_DOMAIN") {
		t.Errorf("serve = %v, want HTTPS on localhost refused", err)
	}
}

func TestTheHostPolicyAllowsOnlyAnOrganisationsAddress(t *testing.T) {
	exists := func(_ context.Context, slug string) error {
		if slug == "wattana" {
			return nil
		}
		return db.ErrNotFound
	}
	log, logged := captureLog()
	policy := hostPolicy("vein.example", time.Second, log, exists)
	for _, host := range []string{"wattana.vein.example", "Wattana.Vein.Example"} {
		if err := policy(context.Background(), host); err != nil {
			t.Errorf("policy(%q) = %v, want allowed", host, err)
		}
	}
	for _, host := range []string{"vein.example", "other.vein.example", "a.wattana.vein.example",
		"wattana.vein.example.evil", "wattana.other.example", ".vein.example"} {
		if err := policy(context.Background(), host); err == nil {
			t.Errorf("policy(%q) allowed it", host)
		}
	}
	if got := logged(); got != "" {
		t.Errorf("refusing names no organisation has logged %q, want nothing", got)
	}
}

// captureLog returns a logger and a function giving what it has logged so
// far; it is safe for the goroutines a server runs.
func captureLog() (*slog.Logger, func() string) {
	var mu sync.Mutex
	var buf strings.Builder
	w := writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return buf.Write(p)
	})
	return slog.New(slog.NewTextHandler(w, nil)), func() string {
		mu.Lock()
		defer mu.Unlock()
		return buf.String()
	}
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// Regression (round 1, item 1): a lookup that fails for any reason but
// "no such organisation" is logged, and the name is refused.
func TestTheHostPolicyLogsAndRefusesAFailedLookup(t *testing.T) {
	log, logged := captureLog()
	policy := hostPolicy("vein.example", time.Second, log,
		func(context.Context, string) error { return errors.New("database down") })
	if err := policy(context.Background(), "wattana.vein.example"); err == nil || !strings.Contains(err.Error(), "database down") {
		t.Errorf("policy with a failing lookup = %v, want the failure", err)
	}
	if got := logged(); !strings.Contains(got, "level=ERROR") || !strings.Contains(got, "database down") ||
		!strings.Contains(got, "wattana.vein.example") {
		t.Errorf("logged %q, want an error naming the host and the failure", got)
	}
}

// Regression (round 1, item 1): a lookup that hangs is cut off at the
// policy's timeout, so a stranger's handshake cannot hold a database
// connection for long.
func TestTheHostPolicyCutsOffALookupThatHangs(t *testing.T) {
	log, logged := captureLog()
	const timeout = 50 * time.Millisecond
	policy := hostPolicy("vein.example", timeout, log, func(ctx context.Context, _ string) error {
		<-ctx.Done() // a database that never answers, honouring cancellation as pgx does
		return ctx.Err()
	})
	result := make(chan error, 1)
	start := time.Now()
	go func() { result <- policy(context.Background(), "wattana.vein.example") }()
	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("policy with a hanging lookup = %v, want it cut off by the deadline", err)
		}
		if d := time.Since(start); d < timeout {
			t.Errorf("policy returned after %v, before its %v timeout", d, timeout)
		}
	case <-time.After(waitLimit):
		t.Fatalf("policy with a hanging lookup did not return within %v", waitLimit)
	}
	if got := logged(); !strings.Contains(got, "level=ERROR") {
		t.Errorf("logged %q, want the timed-out lookup logged as an error", got)
	}
}

// Regression (round 1, item 2): a cache directory serve cannot create or
// write to is refused at startup, not at the first certificate.
func TestReadTLSSettingsRefusesACacheDirectoryItCannotWrite(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, dir string }{
		{"a file, not a directory", file},
		{"below a file", filepath.Join(file, "tls")},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, err := readTLSSettings(envOf(map[string]string{"VEIN_TLS_CACHE_DIR": c.dir}), "vein.example")
			if err == nil || !strings.Contains(err.Error(), "VEIN_TLS_CACHE_DIR") || !strings.Contains(err.Error(), c.dir) {
				t.Errorf("readTLSSettings = %+v, %v; want an error naming VEIN_TLS_CACHE_DIR and %s", s, err, c.dir)
			}
		})
	}
	t.Run("through serve, before it connects", func(t *testing.T) {
		err := serveRefused(t, envOf(map[string]string{
			"VEIN_DATABASE_URL": "postgres://unused@127.0.0.1:1/unused", "VEIN_BASE_DOMAIN": "vein.example",
			"VEIN_TLS_CACHE_DIR": filepath.Join(file, "tls"),
		}))
		if err == nil || !strings.Contains(err.Error(), "VEIN_TLS_CACHE_DIR") {
			t.Errorf("serve = %v, want the cache directory refused", err)
		}
	})
}

func TestReadTLSSettingsCreatesTheCacheDirectoryPrivateAndLeavesItEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "var", "tls")
	if _, err := readTLSSettings(envOf(map[string]string{"VEIN_TLS_CACHE_DIR": dir}), "vein.example"); err != nil {
		t.Fatalf("readTLSSettings = %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("cache directory mode = %v, want 0700", perm)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("cache directory holds %v (%v), want the probe file removed", entries, err)
	}
}

// Regression (round 1, item 3): plain HTTP sends only an organisation's
// address on to HTTPS; any other Host header gets 404.
func TestHTTPSRedirectSendsOnlyAnOrganisationsAddress(t *testing.T) {
	log, _ := captureLog()
	policy := hostPolicy("vein.example", time.Second, log, func(_ context.Context, slug string) error {
		if slug == "wattana" {
			return nil
		}
		return db.ErrNotFound
	})
	h := httpsRedirect(policy)
	for _, c := range []struct{ host, want string }{
		{"wattana.vein.example", "https://wattana.vein.example/shifts?date=2026-11-02&unit=a%20b"},
		{"Wattana.Vein.Example:80", "https://Wattana.Vein.Example/shifts?date=2026-11-02&unit=a%20b"},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			r := httptest.NewRequest(method, "http://"+c.host+"/shifts?date=2026-11-02&unit=a%20b", nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusFound || w.Header().Get("Location") != c.want {
				t.Errorf("%s http (Host %s) = %d, Location %q; want 302 to %s", method, c.host, w.Code, w.Header().Get("Location"), c.want)
			}
		}
	}
	for _, host := range []string{"evil.example", "nobody.vein.example", "vein.example", "a.wattana.vein.example",
		"wattana.vein.example.evil", "127.0.0.1", "[::1]:80"} {
		r := httptest.NewRequest(http.MethodGet, "http://placeholder/x", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Errorf("GET http (Host %q) = %d, Location %q; want 404 and no redirect", host, w.Code, w.Header().Get("Location"))
		}
	}
	r := httptest.NewRequest(http.MethodPost, "http://wattana.vein.example/api/v1/auth/login", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("POST http = %d, want 400: a body is not resent to HTTPS", w.Code)
	}
}

func TestTLSConfigRefusesVersionsBelowTLS12(t *testing.T) {
	if v := tlsConfig(&autocert.Manager{}).MinVersion; v != tls.VersionTLS12 {
		t.Errorf("MinVersion = %#x, want TLS 1.2 (%#x)", v, tls.VersionTLS12)
	}
}

// selfSigned returns a TLS configuration with a certificate for host that
// pool trusts.
func selfSigned(t *testing.T, host string) (*tls.Config, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, pool
}

func TestServeTLSOnServesHTTPSWithHSTSAndSendsHTTPThere(t *testing.T) {
	const host = "wattana.vein.example"
	config, roots := selfSigned(t, host)
	httpsLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	httpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "app "+r.URL.Path) })
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serveTLSOn(ctx, httpLn, httpsLn, (&autocert.Manager{}).HTTPHandler(nil), app, config, time.Second)
	}()

	// Every name goes to the listener it names by port, as DNS would send it.
	dialer := &net.Dialer{Timeout: waitLimit}
	client := &http.Client{
		Timeout: waitLimit,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots},
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if strings.HasSuffix(addr, ":443") {
					return dialer.DialContext(ctx, network, httpsLn.Addr().String())
				}
				return dialer.DialContext(ctx, network, httpLn.Addr().String())
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Cleanup(client.CloseIdleConnections)

	t.Run("HTTPS answers with the app and the HSTS header", func(t *testing.T) {
		resp, err := client.Get("https://" + host + "/calendar")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body) // a short body; a read error shows as a wrong body
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != "app /calendar" || resp.Header.Get("Strict-Transport-Security") != hstsValue {
			t.Errorf("GET https = %d %q, HSTS %q", resp.StatusCode, body, resp.Header.Get("Strict-Transport-Security"))
		}
	})
	t.Run("HTTP sends the browser to HTTPS, path and query kept", func(t *testing.T) {
		resp, err := client.Get("http://" + host + "/shifts?date=2026-11-02")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "https://"+host+"/shifts?date=2026-11-02" {
			t.Errorf("GET http = %d, Location %q", resp.StatusCode, resp.Header.Get("Location"))
		}
	})

	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveTLSOn after its context ended = %v, want nil", err)
		}
	case <-time.After(waitLimit):
		t.Fatal("serveTLSOn did not return after its context ended")
	}
	for _, ln := range []net.Listener{httpsLn, httpLn} {
		if conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
			_ = conn.Close()
			t.Errorf("%s still accepts connections", ln.Addr())
		}
	}
}

func TestServeTLSOnStopsBothWhenOneFails(t *testing.T) {
	config, _ := selfSigned(t, "wattana.vein.example")
	httpsLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("accept failed")
	done := make(chan error, 1)
	go func() {
		done <- serveTLSOn(context.Background(), failingListener{err: failure}, httpsLn, http.NotFoundHandler(),
			http.NotFoundHandler(), config, time.Second)
	}()
	select {
	case err := <-done:
		if !errors.Is(err, failure) {
			t.Errorf("serveTLSOn = %v, want the HTTP listener's failure", err)
		}
	case <-time.After(waitLimit):
		t.Fatal("serveTLSOn kept serving HTTPS after the HTTP listener failed")
	}
	if conn, err := net.DialTimeout("tcp", httpsLn.Addr().String(), time.Second); err == nil {
		_ = conn.Close()
		t.Errorf("the HTTPS listener still accepts connections")
	}
}

// serve with HTTPS on asks the database whether a name is an
// organisation's address before it asks for a certificate, so a name that
// is not one fails the handshake at once, with no call to the authority.
func TestServeOverHTTPSRefusesACertificateForAnUnknownAddress(t *testing.T) {
	// A local stand-in for the authority that counts connections and drops
	// them: a name the policy let through would reach it.
	authority, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = authority.Close() })
	var asked atomic.Int64
	go func() {
		for {
			c, err := authority.Accept()
			if err != nil {
				return
			}
			asked.Add(1)
			_ = c.Close()
		}
	}()
	addr, stop, done := startServe(t, envOf(map[string]string{
		"VEIN_DATABASE_URL":   testdb.New(t).Config().ConnString(),
		"VEIN_BASE_DOMAIN":    "vein.example",
		"VEIN_TLS_CACHE_DIR":  t.TempDir(),
		"VEIN_HTTPS_ADDR":     "127.0.0.1:0",
		"VEIN_ADDR":           "127.0.0.1:0",
		"VEIN_ACME_DIRECTORY": "https://" + authority.Addr().String() + "/directory",
	}))
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: waitLimit}, "tcp", addr,
		&tls.Config{ServerName: "nobody.vein.example", InsecureSkipVerify: true}) // it must fail before any check
	if err == nil {
		_ = conn.Close()
		t.Fatal("the handshake for nobody.vein.example succeeded")
	}
	// The server ended the handshake with an alert, not the dial or the
	// client, and the authority was never asked: the policy refused it.
	var opErr *net.OpError
	if !errors.As(err, &opErr) || opErr.Op != "remote error" {
		t.Errorf("handshake for nobody.vein.example = %v, want an alert from the server refusing it", err)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the handshake for nobody.vein.example made %d connections to the authority, want 0", n)
	}
	stop()
	if err := waitServe(t, done); err != nil {
		t.Errorf("serve after its context ended = %v, want nil", err)
	}
}
