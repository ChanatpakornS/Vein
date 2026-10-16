package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
)

// defaultHTTPSAddr and defaultHTTPAddr are where serve listens with HTTPS on
// when VEIN_HTTPS_ADDR and VEIN_ADDR are unset: the standard ports, which
// Let's Encrypt's challenges reach.
const (
	defaultHTTPSAddr = ":443"
	defaultHTTPAddr  = ":80"
)

// hstsValue is the Strict-Transport-Security header every HTTPS answer
// carries: browsers then use only HTTPS for the host for two years.
const hstsValue = "max-age=63072000"

// hostLookupTimeout bounds the host policy's database lookup, so a
// stranger's handshake for an unknown name, or a database outage, holds an
// app-pool connection for no longer than this.
const hostLookupTimeout = 3 * time.Second

// tlsSettings says how serve runs HTTPS, from VEIN_TLS_CACHE_DIR and the
// variables beside it. It is nil when HTTPS is off.
type tlsSettings struct {
	// cacheDir holds the account key and the certificates, so a restart
	// asks Let's Encrypt for none it already has.
	cacheDir string
	// httpsAddr serves the app and the API; httpAddr answers Let's
	// Encrypt's http-01 challenges and sends everything else to HTTPS.
	httpsAddr, httpAddr string
	// email is the contact Let's Encrypt warns about expiring certificates.
	email string
	// directory is the ACME directory: Let's Encrypt's, or its staging one.
	directory string
}

// readTLSSettings returns the HTTPS settings: nil, serving plain HTTP, when
// VEIN_TLS_CACHE_DIR is unset. With it set, serve gets certificates for
// each organisation's address from the ACME directory VEIN_ACME_DIRECTORY
// names (default Let's Encrypt), with VEIN_ACME_EMAIL as the contact, and
// listens on VEIN_HTTPS_ADDR (default :443) and VEIN_ADDR (default :80). It
// returns an error with the base domain localhost, which no certificate
// authority issues for, or with the dev proxy on. Last, it creates the cache
// directory (mode 0700) and writes and removes a probe file in it, and
// returns an error if it cannot: a cache that cannot keep certificates
// would ask the authority again on every restart and could exhaust its
// duplicate-certificate limit.
func readTLSSettings(getenv func(string) string, domain string) (*tlsSettings, error) {
	dir := strings.TrimSpace(getenv("VEIN_TLS_CACHE_DIR"))
	if dir == "" {
		return nil, nil
	}
	if domain == defaultBaseDomain {
		return nil, errors.New("VEIN_TLS_CACHE_DIR needs VEIN_BASE_DOMAIN: no certificate is issued for localhost")
	}
	if strings.TrimSpace(getenv("VEIN_WEB_DEV_URL")) != "" {
		return nil, errors.New("VEIN_TLS_CACHE_DIR is for production; it cannot be set with VEIN_WEB_DEV_URL")
	}
	s := &tlsSettings{
		cacheDir:  dir,
		httpsAddr: getenv("VEIN_HTTPS_ADDR"),
		httpAddr:  getenv("VEIN_ADDR"),
		email:     strings.TrimSpace(getenv("VEIN_ACME_EMAIL")),
		directory: strings.TrimSpace(getenv("VEIN_ACME_DIRECTORY")),
	}
	if s.httpsAddr == "" {
		s.httpsAddr = defaultHTTPSAddr
	}
	if s.httpAddr == "" {
		s.httpAddr = defaultHTTPAddr
	}
	if s.directory == "" {
		s.directory = autocert.DefaultACMEDirectory
	}
	if u, err := url.Parse(s.directory); err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("VEIN_ACME_DIRECTORY must be an https URL, such as Let's Encrypt's staging directory")
	}
	if err := probeCacheDir(s.cacheDir); err != nil {
		return nil, fmt.Errorf("VEIN_TLS_CACHE_DIR %s cannot keep certificates: %w", s.cacheDir, err)
	}
	return s, nil
}

// probeCacheDir creates dir, private to this user, if it is missing, and
// writes and removes a file in it.
func probeCacheDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".vein-probe-*")
	if err != nil {
		return err
	}
	_, werr := f.Write([]byte("probe"))
	cerr := f.Close()
	rerr := os.Remove(f.Name())
	return errors.Join(werr, cerr, rerr)
}

// tlsConfig returns m's TLS configuration, refusing versions below TLS 1.2.
func tlsConfig(m *autocert.Manager) *tls.Config {
	config := m.TLSConfig()
	config.MinVersion = tls.VersionTLS12
	return config
}

// manager returns the certificate manager: it accepts the authority's terms,
// keeps what it gets in the cache directory, and asks only for the hosts
// policy allows.
func (s *tlsSettings) manager(policy autocert.HostPolicy) *autocert.Manager {
	return &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(s.cacheDir),
		HostPolicy: policy,
		Email:      s.email,
		Client:     &acme.Client{DirectoryURL: s.directory},
	}
}

// hostPolicy allows a certificate only for an organisation's address,
// <slug>.<domain>, with a slug exists finds; exists returns an error
// wrapping db.ErrNotFound for a slug no organisation has. Any other name is
// refused before the authority is asked, so a stranger cannot spend the
// domain's certificate quota on names that wildcard DNS sends here. exists
// gets at most timeout. A failure other than not-found, a timeout included,
// is logged to log, since the handshake it fails reports nothing on the
// server; the name is refused either way.
func hostPolicy(domain string, timeout time.Duration, log *slog.Logger,
	exists func(ctx context.Context, slug string) error) autocert.HostPolicy {
	return func(ctx context.Context, host string) error {
		slug, ok := strings.CutSuffix(strings.ToLower(host), "."+domain)
		if !ok || slug == "" || strings.Contains(slug, ".") {
			return fmt.Errorf("no certificate for %q: not an organisation's address", host)
		}
		ctx, cancel := context.WithTimeout(logging.WithLogger(ctx, log), timeout)
		defer cancel()
		if err := exists(ctx, slug); err != nil {
			if !errors.Is(err, db.ErrNotFound) {
				// Logged here because autocert turns the error into a bare
				// handshake failure.
				logging.Error(ctx, "vein-api: host policy lookup failed", err, logging.Host(host))
			}
			return fmt.Errorf("no certificate for %q: %w", host, err)
		}
		return nil
	}
}

// httpsRedirect answers plain HTTP that is not an http-01 challenge: GET
// and HEAD for a name policy allows (an organisation's address) get 302 to
// the same path and query over HTTPS, other methods there get 400, and any
// other Host gets 404, so the server does not send strangers' names on.
func httpsRedirect(policy autocert.HostPolicy) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if err := policy(r.Context(), host); err != nil {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Use HTTPS", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusFound)
	})
}

// withHSTS adds the Strict-Transport-Security header to every answer of h.
func withHSTS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", hstsValue)
		h.ServeHTTP(w, r)
	})
}

// serveTLSOn serves h over TLS on httpsLn, with config's certificates and
// the HSTS header, and challenge, plain, on httpLn, until ctx ends; then it
// shuts both down within timeout, as serveOn does. If either fails first,
// it shuts the other down too, and returns every failure. It closes both
// listeners.
func serveTLSOn(ctx context.Context, httpLn, httpsLn net.Listener, challenge, h http.Handler,
	config *tls.Config, timeout time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, 2)
	run := func(ln net.Listener, handler http.Handler) {
		err := serveOn(ctx, ln, handler, timeout)
		if err != nil {
			cancel()
		}
		errs <- err
	}
	go run(tls.NewListener(httpsLn, config), withHSTS(h))
	go run(httpLn, challenge)
	return errors.Join(<-errs, <-errs)
}
