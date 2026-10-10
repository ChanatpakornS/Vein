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
	"math/big"
	"net"
	"net/http"
	"strings"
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
		s, err := readTLSSettings(envOf(map[string]string{"VEIN_TLS_CACHE_DIR": "/var/lib/vein/tls"}), "vein.example")
		want := tlsSettings{cacheDir: "/var/lib/vein/tls", httpsAddr: ":443", httpAddr: ":80",
			directory: autocert.DefaultACMEDirectory}
		if err != nil || s == nil || *s != want {
			t.Errorf("readTLSSettings = %+v, %v; want %+v", s, err, want)
		}
	})
	t.Run("on, with every setting given", func(t *testing.T) {
		s, err := readTLSSettings(envOf(map[string]string{
			"VEIN_TLS_CACHE_DIR": "/c", "VEIN_HTTPS_ADDR": ":8443", "VEIN_ADDR": ":8080",
			"VEIN_ACME_EMAIL": "ops@vein.example", "VEIN_ACME_DIRECTORY": "https://acme-staging-v02.api.letsencrypt.org/directory",
		}), "vein.example")
		want := tlsSettings{cacheDir: "/c", httpsAddr: ":8443", httpAddr: ":8080", email: "ops@vein.example",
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
	policy := hostPolicy("vein.example", exists)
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
	failing := hostPolicy("vein.example", func(context.Context, string) error { return errors.New("database down") })
	if err := failing(context.Background(), "wattana.vein.example"); err == nil || !strings.Contains(err.Error(), "database down") {
		t.Errorf("policy with a failing lookup = %v, want the failure", err)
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
	addr, stop, done := startServe(t, envOf(map[string]string{
		"VEIN_DATABASE_URL":   testdb.New(t).Config().ConnString(),
		"VEIN_BASE_DOMAIN":    "vein.example",
		"VEIN_TLS_CACHE_DIR":  t.TempDir(),
		"VEIN_HTTPS_ADDR":     "127.0.0.1:0",
		"VEIN_ADDR":           "127.0.0.1:0",
		"VEIN_ACME_DIRECTORY": "https://acme.invalid/directory",
	}))
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: waitLimit}, "tcp", addr,
		&tls.Config{ServerName: "nobody.vein.example", InsecureSkipVerify: true}) // it must fail before any check
	if err == nil {
		_ = conn.Close()
		t.Fatal("the handshake for nobody.vein.example succeeded")
	}
	stop()
	if err := waitServe(t, done); err != nil {
		t.Errorf("serve after its context ended = %v, want nil", err)
	}
}
