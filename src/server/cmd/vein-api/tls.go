package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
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
// authority issues for, or with the dev proxy on.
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
	return s, nil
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
// <slug>.<domain>, with a slug exists finds; exists returns an error for a
// slug no organisation has. Any other name is refused before the
// authority is asked, so a stranger cannot spend the domain's certificate
// quota on names that wildcard DNS sends here.
func hostPolicy(domain string, exists func(ctx context.Context, slug string) error) autocert.HostPolicy {
	return func(ctx context.Context, host string) error {
		slug, ok := strings.CutSuffix(strings.ToLower(host), "."+domain)
		if !ok || slug == "" || strings.Contains(slug, ".") {
			return fmt.Errorf("no certificate for %q: not an organisation's address", host)
		}
		if err := exists(ctx, slug); err != nil {
			return fmt.Errorf("no certificate for %q: %w", host, err)
		}
		return nil
	}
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
	run := func(ln net.Listener, h http.Handler) {
		err := serveOn(ctx, ln, h, timeout)
		if err != nil {
			cancel()
		}
		errs <- err
	}
	go run(tls.NewListener(httpsLn, config), withHSTS(h))
	go run(httpLn, challenge)
	return errors.Join(<-errs, <-errs)
}
