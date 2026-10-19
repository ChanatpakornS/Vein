// Command vein-api runs the Vein HTTP API.
//
// Usage:
//
//	vein-api          serve the API on VEIN_ADDR (default :8080), connecting
//	                  as the application role from VEIN_DATABASE_URL; each
//	                  organisation is served at <slug>.<VEIN_BASE_DOMAIN>
//	                  (default localhost, where the session cookie is not
//	                  marked Secure, for development over plain HTTP); LINE
//	                  linking uses the LINE Login channel in
//	                  VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET, if set;
//	                  the app is served from VEIN_WEB_DIR (src/web/out after
//	                  pnpm build, read at startup, so restart after a
//	                  rebuild) or, in development, proxied to the Next dev
//	                  server on this machine at VEIN_WEB_DEV_URL, if either
//	                  is set; with the dev proxy, VEIN_ADDR must be a
//	                  loopback address and defaults to 127.0.0.1:8080;
//	                  with VEIN_TLS_CACHE_DIR set, it serves HTTPS on
//	                  VEIN_HTTPS_ADDR (default :443) with Let's Encrypt
//	                  certificates for each organisation's address, and
//	                  VEIN_ADDR (default :80) only answers the certificate
//	                  challenges and redirects to HTTPS; it expires listings
//	                  at their cutoff every VEIN_SWEEP_INTERVAL, and does the
//	                  notification work (reminders, digests, LINE pushes)
//	                  every VEIN_NOTIFY_INTERVAL, pushing to LINE only with
//	                  VEIN_LINE_PUSH=on; and it anonymises the staff
//	                  deactivated a year ago, and deletes the sessions and
//	                  LINE link requests that expired a day ago, every
//	                  VEIN_ANONYMISE_INTERVAL
//	vein-api migrate  apply the database migrations, connecting as the
//	                  schema owner from VEIN_MIGRATE_URL
//	vein-api version  print the build's version
//	vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R] [-time-zone Z]
//	                  create an organisation at <S>.<VEIN_BASE_DOMAIN> with its
//	                  first Org Admin, and print their one-time code; connects
//	                  as the application role from VEIN_DATABASE_URL
//
// Every setting can also come from a YAML file, config.yaml in the working
// directory or the file VEIN_CONFIG names, whose key vein:base_domain (or
// vein: then base_domain: nested under it) sets VEIN_BASE_DOMAIN; and from an
// env file of NAME=value lines, .env in the working directory or the file
// VEIN_ENV_FILE names. The environment overrides the env file, which
// overrides the YAML file. A file VEIN_CONFIG or VEIN_ENV_FILE names must
// exist; a default one is skipped when it does not. See package config.
//
// Migrations never run on serve, because the application role cannot change
// the schema. Serving refuses a role that row-level security does not
// restrict, and a database that has not been migrated (see db.OpenApp).
//
// Logs go to stderr, as text lines or, with VEIN_LOG_FORMAT=json, one JSON
// object per line. The error vein-api exits 1 on is, with
// VEIN_LOG_FORMAT=json, one JSON object at level ERROR with the error in
// "err"; otherwise, and for an invalid VEIN_LOG_FORMAT, a plain
// "vein-api: <error>" line. VEIN_LOG_LEVEL sets the least level logged, and
// VEIN_LOG_REDACT_KEYS adds keys to the denylist (see package logging).
//
// On SIGINT or SIGTERM the server stops accepting connections and waits up
// to 10 seconds for requests in flight. A second signal ends it at once.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/config"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// shutdownTimeout bounds how long serve waits for requests in flight once
// its context ends.
const shutdownTimeout = 10 * time.Second

// defaultAddr is the address serve listens on when VEIN_ADDR is unset.
const defaultAddr = ":8080"

// defaultDevAddr is the address serve listens on when VEIN_ADDR is unset
// and the dev proxy is on: this machine only.
const defaultDevAddr = "127.0.0.1:8080"

func main() {
	getenv, err := loadConfig(os.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "vein-api:", err)
		os.Exit(1)
	}
	logger, err := newLogger(getenv, os.Stderr)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "vein-api:", err)
		os.Exit(1)
	}
	slog.SetDefault(logger)
	ctx, stop := notifyContext()
	err = run(ctx, os.Args[1:], getenv)
	stop()
	if err != nil {
		// With VEIN_LOG_FORMAT=json, through the logger, so the failure is
		// one JSON object like every other line; as text, a plain line. If
		// stderr cannot be written, the exit status still reports the
		// failure.
		if jsonLogs(getenv) {
			logging.Error(context.Background(), "vein-api: exiting", err)
		} else {
			_, _ = fmt.Fprintln(os.Stderr, "vein-api:", err)
		}
		os.Exit(1)
	}
}

// defaultConfigFile and defaultEnvFile are the files loadConfig reads, in
// the working directory, when VEIN_CONFIG or VEIN_ENV_FILE is unset.
const (
	defaultConfigFile = "config.yaml"
	defaultEnvFile    = ".env"
)

// loadConfig returns a function that reads a setting from env, then from the
// env file VEIN_ENV_FILE names, then from the YAML file VEIN_CONFIG names (see
// package config). A file named in env must exist; when one is unset, the
// default file is read if it exists.
func loadConfig(env func(string) string) (func(string) string, error) {
	yamlPath, envPath := env("VEIN_CONFIG"), env("VEIN_ENV_FILE")
	v, err := config.Load(
		cmp.Or(yamlPath, defaultConfigFile), yamlPath != "",
		cmp.Or(envPath, defaultEnvFile), envPath != "",
	)
	if err != nil {
		return nil, err
	}
	return v.Getenv(env), nil
}

// notifyContext returns a context that ends at the first SIGINT or SIGTERM,
// and a function that ends it and releases the signals. Both restore the
// handling the process started with before the context ends, so a second
// signal ends the process at once instead of waiting for the shutdown,
// unless the process started with that signal ignored, as a background job
// of a non-interactive shell starts with SIGINT: signal.Stop then restores
// the ignoring, and the second signal is ignored too. The function is safe
// to call more than once, and at the same time as a signal.
func notifyContext() (context.Context, context.CancelFunc) {
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
	// Once Stop returns no signal reaches sigc, so no signal sent after the
	// context ends can be taken and dropped.
	return notifyContextWith(sigc, signal.Stop)
}

// notifyContextWith returns a context that ends at the first value sigc
// delivers, and a function that ends it. Both call release with sigc, and
// wait for it to return, before the context ends. The function is safe to
// call more than once, and at the same time as a value arrives; release must
// be too.
func notifyContextWith(sigc chan os.Signal, release func(chan<- os.Signal)) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	stop := func() {
		release(sigc)
		cancel()
	}
	go func() {
		select {
		case <-sigc:
		case <-ctx.Done():
		}
		stop()
	}()
	return ctx, stop
}

// run runs the command args names, reading its settings with getenv. No
// argument serves; "migrate" migrates; "create-org" creates an organisation
// (see createOrg); "version" prints the build's version. It refuses any
// other command, and any argument after "migrate" or "version", before it
// reads a setting, naming the argument's position and never the argument
// (AC-71).
func run(ctx context.Context, args []string, getenv func(string) string) error {
	if len(args) == 0 {
		return serve(ctx, getenv, new(net.ListenConfig).Listen, nil)
	}
	switch args[0] {
	case "create-org":
		return createOrg(ctx, args[1:], getenv, os.Stdout, time.Now())
	case "migrate", "version":
	default:
		return errors.New("argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves")
	}
	if len(args) > 1 {
		return unexpectedArg(args[0], 2, "is unexpected; "+args[0]+" takes no arguments")
	}
	if args[0] == "version" {
		return printVersion(os.Stdout)
	}
	return migrate(ctx, getenv)
}

// listenFunc opens a listener, as net.ListenConfig.Listen does. serve takes
// one, so a test can see the address and context it listens with without
// binding the address.
type listenFunc func(ctx context.Context, network, address string) (net.Listener, error)

// migrate applies the pending migrations, connecting as the schema owner
// from VEIN_MIGRATE_URL.
func migrate(ctx context.Context, getenv func(string) string) error {
	url, err := requireEnv(getenv, "VEIN_MIGRATE_URL")
	if err != nil {
		return err
	}
	// db.Open, not db.OpenApp: the schema owner is not restricted by
	// row-level security, and must not be, to change the schema.
	pool, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.Migrate(ctx, pool)
}

// serve serves the API on the address listenAddr gives, connecting as the
// application role from VEIN_DATABASE_URL, until ctx ends; then it shuts
// down within shutdownTimeout (see serveOn). It returns nil after a clean
// shutdown. Once it listens, and until it returns, it expires listings at
// their cutoff every sweepInterval, does the notification work every
// notifyInterval, and anonymises the staff deactivated a year ago, and
// deletes the sessions and LINE link requests that expired a day ago,
// every anonymiseInterval, unless one is 0.
//
// serve opens its listener with listen, given ctx. If ready is not nil,
// serve calls it with the address it listens on before it accepts
// connections, so a test can find the port the system picked for VEIN_ADDR
// 127.0.0.1:0.
func serve(ctx context.Context, getenv func(string) string, listen listenFunc, ready func(addr string)) error {
	// Read the settings first, so a bad one is refused before serve
	// connects; the pool is filled in once open.
	deps, err := serverDeps(nil, getenv)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	tlsOn, err := readTLSSettings(getenv, deps.BaseDomain)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	addr, err := listenAddr(getenv)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	every, err := sweepInterval(getenv)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	notifyEvery, err := notifyInterval(getenv)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	anonymiseEvery, err := anonymiseInterval(getenv)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	messenger, err := linePush(getenv)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	url, err := requireEnv(getenv, "VEIN_DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := db.OpenApp(ctx, url)
	if err != nil {
		return err
	}
	deps.Pool = pool
	// Deferred before serveOn runs, so the pool outlives the shutdown that
	// waits for requests using it.
	defer pool.Close()
	// The cutoff sweep (AC-31), the notifier (AC-47 to AC-49) and the
	// anonymiser (AC-61) start once serve listens and run until serve
	// returns; stopping them and waiting for them, deferred after the
	// pool's Close, come first.
	cfg := notify.Config{Messenger: messenger, AppURL: appURLFor(deps.BaseDomain, addr)}
	sweep := func() (stop func()) {
		jobsCtx, cancel := context.WithCancel(ctx)
		var waits []func()
		if every != 0 {
			waits = append(waits, trade.StartSweeper(jobsCtx, pool, every, time.Now, nil, slog.Default()))
		}
		if notifyEvery != 0 {
			waits = append(waits, notify.Start(jobsCtx, pool, notifyEvery, time.Now, cfg, nil, slog.Default()))
		}
		if anonymiseEvery != 0 {
			waits = append(waits, pdpa.StartAnonymiser(jobsCtx, pool, anonymiseEvery, time.Now, nil, slog.Default()))
		}
		return func() {
			cancel()
			for _, wait := range waits {
				wait()
			}
		}
	}

	if tlsOn != nil {
		return serveTLS(ctx, tlsOn, deps, listen, ready, sweep)
	}
	ln, err := listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	defer sweep()()
	if ready != nil {
		ready(ln.Addr().String())
	}
	logging.Info(ctx, "vein-api: serving", "version", version, logging.Addr(ln.Addr().String()))
	return serveOn(ctx, ln, httpapi.NewServer(deps), shutdownTimeout)
}

// serveTLS serves deps over HTTPS on s's addresses, with certificates for
// each organisation's address (see hostPolicy), until ctx ends. ready, if
// not nil, gets the HTTPS address. Once both addresses listen, it calls
// sweep, and the function sweep returns when it returns.
func serveTLS(ctx context.Context, s *tlsSettings, deps httpapi.Deps, listen listenFunc, ready func(addr string),
	sweep func() (stop func())) error {
	policy := hostPolicy(deps.BaseDomain, hostLookupTimeout, slog.Default(), func(ctx context.Context, slug string) error {
		_, err := org.IDBySlug(ctx, deps.Pool, slug)
		return err
	})
	m := s.manager(policy)
	if s.email == "" {
		logging.Warn(ctx, "vein-api: VEIN_ACME_EMAIL is empty; the certificate authority has no contact to warn about expiring certificates")
	}
	httpsLn, err := listen(ctx, "tcp", s.httpsAddr)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	httpLn, err := listen(ctx, "tcp", s.httpAddr)
	if err != nil {
		_ = httpsLn.Close() // never served; the listen error is the one to report
		return fmt.Errorf("serve: %w", err)
	}
	defer sweep()()
	if ready != nil {
		ready(httpsLn.Addr().String())
	}
	logging.Info(ctx, "vein-api: serving", "version", version,
		"https", httpsLn.Addr().String(), "http", httpLn.Addr().String())
	return serveTLSOn(ctx, httpLn, httpsLn, m.HTTPHandler(httpsRedirect(policy)), httpapi.NewServer(deps), tlsConfig(m), shutdownTimeout)
}

// serverDeps returns the server's settings: the pool, the base domain from
// VEIN_BASE_DOMAIN, and Secure session cookies everywhere but on the default
// base domain, localhost, which development reaches over plain HTTP, and the
// LINE Login channel from VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET;
// without both, LINE linking answers that it is unavailable; the app (see
// webApp); and the sign-in limit per client address and the trusted proxies
// (see signInLimit and trustedProxies). It returns an error if
// VEIN_BASE_DOMAIN is not a bare domain (see baseDomain), if only one of the
// LINE variables is set, naming them and never their values, or if the
// app's, the limit's or the proxies' setting is refused.
func serverDeps(pool *db.AppPool, getenv func(string) string) (httpapi.Deps, error) {
	domain, err := baseDomain(getenv)
	if err != nil {
		return httpapi.Deps{}, err
	}
	d := httpapi.Deps{
		Pool:          pool,
		BaseDomain:    domain,
		SecureCookies: domain != defaultBaseDomain,
		Hasher:        auth.DefaultHasher,
	}
	id := strings.TrimSpace(getenv("VEIN_LINE_CHANNEL_ID"))
	secret := strings.TrimSpace(getenv("VEIN_LINE_CHANNEL_SECRET"))
	switch {
	case id != "" && secret != "":
		d.LINE = &line.LoginClient{ChannelID: id, ChannelSecret: secret}
	case id != "" || secret != "":
		return httpapi.Deps{}, errors.New("VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET must be set together")
	}
	if d.Web, err = webApp(getenv, domain); err != nil {
		return httpapi.Deps{}, err
	}
	if d.SignInLimit, d.SignInWindow, err = signInLimit(getenv); err != nil {
		return httpapi.Deps{}, err
	}
	if d.TrustedProxies, err = trustedProxies(getenv); err != nil {
		return httpapi.Deps{}, err
	}
	return d, nil
}

// signInLimit returns how many failed sign-ins a client address may make
// within how long before its sign-ins are refused until that time is over
// (AC-68): VEIN_SIGNIN_ADDRESS_LIMIT, a whole number of at least 1, and
// VEIN_SIGNIN_ADDRESS_WINDOW, a Go duration from 1m to 24h, or addrlimit's
// defaults when unset. It returns an error naming the variable, not its
// value, for any other value.
func signInLimit(getenv func(string) string) (int, time.Duration, error) {
	limit, window := addrlimit.DefaultLimit, addrlimit.DefaultWindow
	if v := strings.TrimSpace(getenv("VEIN_SIGNIN_ADDRESS_LIMIT")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return 0, 0, errors.New("VEIN_SIGNIN_ADDRESS_LIMIT must be a whole number of failed sign-ins, at least 1, such as 100")
		}
		limit = n
	}
	if v := strings.TrimSpace(getenv("VEIN_SIGNIN_ADDRESS_WINDOW")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Minute || d > 24*time.Hour {
			return 0, 0, errors.New("VEIN_SIGNIN_ADDRESS_WINDOW must be a duration from 1m to 24h, such as 15m")
		}
		window = d
	}
	return limit, window, nil
}

// trustedProxies returns the proxies in front of the server whose
// X-Forwarded-For names the client (see addrlimit.ClientAddr), from
// VEIN_TRUSTED_PROXIES: IP addresses and CIDR prefixes separated by commas,
// or none when unset, as when vein-api serves HTTPS itself (src/deploy). It
// returns an error naming the variable and the position of a bad item.
func trustedProxies(getenv func(string) string) ([]netip.Prefix, error) {
	p, err := addrlimit.ParseTrusted(getenv("VEIN_TRUSTED_PROXIES"))
	if err != nil {
		return nil, fmt.Errorf("VEIN_TRUSTED_PROXIES: %w", err)
	}
	return p, nil
}

// webApp returns the handler for the app: the static export in VEIN_WEB_DIR,
// read now, or, in development, a proxy to the Next dev server at
// VEIN_WEB_DEV_URL; nil, serving no app, when neither is set. It returns an
// error if both are set, if VEIN_WEB_DIR is not a build of the app, or if
// VEIN_WEB_DEV_URL is not a plain http or https address on this machine
// (see loopbackHost) or is set with a base domain other than localhost: the
// dev server is for development only. The build is read once, so a new one
// is served only after a restart.
func webApp(getenv func(string) string, domain string) (http.Handler, error) {
	dir := strings.TrimSpace(getenv("VEIN_WEB_DIR"))
	dev := strings.TrimSpace(getenv("VEIN_WEB_DEV_URL"))
	switch {
	case dir != "" && dev != "":
		return nil, errors.New("set VEIN_WEB_DIR or VEIN_WEB_DEV_URL, not both")
	case dir != "":
		h, err := httpapi.NewWebApp(os.DirFS(dir))
		if err != nil {
			return nil, fmt.Errorf("VEIN_WEB_DIR: %w", err)
		}
		return h, nil
	case dev != "":
		u, err := url.Parse(dev)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("VEIN_WEB_DEV_URL must be the dev server's address, such as http://127.0.0.1:3000")
		}
		if !loopbackHost(u.Hostname()) {
			return nil, errors.New("VEIN_WEB_DEV_URL must be a dev server on this machine: localhost, 127.0.0.1 or [::1]")
		}
		if domain != defaultBaseDomain {
			return nil, errors.New("VEIN_WEB_DEV_URL is for development only; it needs VEIN_BASE_DOMAIN unset or localhost")
		}
		return httpapi.NewWebDevProxy(u), nil
	}
	return nil, nil
}

// serveOn serves h on ln until ctx ends, and closes ln. Once ctx ends it
// stops accepting connections and waits up to timeout for the requests in
// flight; it returns nil once they are answered. If timeout passes first, it
// closes their connections and returns an error wrapping
// context.DeadlineExceeded. If serving fails before ctx ends, it closes the
// connections it accepted and returns that failure. It never returns with a
// connection open.
func serveOn(ctx context.Context, ln net.Listener, h http.Handler, timeout time.Duration) error {
	srv := newHTTPServer(h)
	// Close cuts off every connection still open as serveOn returns: those
	// Serve accepted before it failed, or the requests in flight when the
	// timeout passed. After a clean Shutdown none is left. Its error, from
	// closing a listener already closed, adds nothing.
	defer func() { _ = srv.Close() }()
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }() // Serve closes ln when it returns.

	select {
	case err := <-served:
		return serveResult(err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// The timeout passed with requests still in flight; the deferred
		// Close cuts them off.
		return fmt.Errorf("shutdown: %w", err)
	}
	// Shutdown has made Serve return ErrServerClosed.
	return serveResult(<-served)
}

// The server's connection limits. A request's headers must arrive within
// readHeaderTimeout, and the whole request within readTimeout, though the
// API's handlers bound the body more tightly; a kept-alive connection is
// closed after idleTimeout with no request.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	idleTimeout       = 60 * time.Second
)

// newHTTPServer returns the server for h, with its connection limits.
func newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// listenAddr returns the address VEIN_ADDR names, or defaultAddr if getenv
// reports it unset or empty. With the dev proxy on (VEIN_WEB_DEV_URL set),
// it defaults to defaultDevAddr instead, and returns an error if VEIN_ADDR
// is not a loopback address: the Next dev server runs whatever code it is
// sent, so it must not be reachable from another machine.
func listenAddr(getenv func(string) string) (string, error) {
	addr := getenv("VEIN_ADDR")
	if strings.TrimSpace(getenv("VEIN_WEB_DEV_URL")) == "" {
		if addr == "" {
			return defaultAddr, nil
		}
		return addr, nil
	}
	if addr == "" {
		return defaultDevAddr, nil
	}
	if host, _, err := net.SplitHostPort(addr); err != nil || !loopbackHost(host) {
		return "", errors.New("VEIN_ADDR must be a loopback address, such as 127.0.0.1:8080, while VEIN_WEB_DEV_URL is set")
	}
	return addr, nil
}

// sweepInterval returns how often serve expires listings at their cutoff
// (AC-31), from VEIN_SWEEP_INTERVAL: a Go duration, such as 30s or 1m,
// trade.SweepEvery when unset, and 0 to turn the sweep off. It returns an
// error naming the variable if it is not a duration or is negative.
func sweepInterval(getenv func(string) string) (time.Duration, error) {
	return interval(getenv, "VEIN_SWEEP_INTERVAL", trade.SweepEvery, 0,
		"VEIN_SWEEP_INTERVAL must be a duration, such as 1m, or 0 to turn the sweep off")
}

// notifyInterval returns how often serve does the notification work
// (AC-47 to AC-49), from VEIN_NOTIFY_INTERVAL: a Go duration, notify.Every
// when unset, and 0 to turn the notifier off. It returns an error naming
// the variable if it is not a duration or is negative.
func notifyInterval(getenv func(string) string) (time.Duration, error) {
	return interval(getenv, "VEIN_NOTIFY_INTERVAL", notify.Every, 0,
		"VEIN_NOTIFY_INTERVAL must be a duration, such as 30s, or 0 to turn the notifier off")
}

// anonymiseInterval returns how often serve anonymises the staff
// deactivated a year ago (AC-61), and deletes the expired sign-ins
// (AC-67), from VEIN_ANONYMISE_INTERVAL: a Go
// duration of at least a second, pdpa.Every when unset, and 0 to turn the
// anonymiser off. It returns an error naming the variable if it is not a
// duration, is negative, or is under a second, which would run the
// anonymiser's rounds back to back.
func anonymiseInterval(getenv func(string) string) (time.Duration, error) {
	return interval(getenv, "VEIN_ANONYMISE_INTERVAL", pdpa.Every, time.Second,
		"VEIN_ANONYMISE_INTERVAL must be a duration of at least 1s, such as 1h, or 0 to turn the anonymiser off")
}

// interval returns how often serve runs a job, from the variable name: a
// Go duration, def when unset, and 0 to turn the job off. It returns an
// error with msg if the value is not a duration, is negative, or is
// positive but under least.
func interval(getenv func(string) string, name string, def, least time.Duration, msg string) (time.Duration, error) {
	v := strings.TrimSpace(getenv(name))
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 || (d > 0 && d < least) {
		return 0, errors.New(msg)
	}
	return d, nil
}

// linePush returns what the notifier pushes to LINE with, from
// VEIN_LINE_PUSH: LINE's Messaging API for on, and nil, which pushes
// nothing and leaves every notice in the app, when unset or off. Pushing
// is off unless asked for, so no test or development server ever sends
// LINE a message. It returns an error naming the variable for any other
// value.
func linePush(getenv func(string) string) (line.Messenger, error) {
	switch strings.TrimSpace(getenv("VEIN_LINE_PUSH")) {
	case "", "off":
		return nil, nil
	case "on":
		return &line.MessagingClient{}, nil
	}
	return nil, errors.New("VEIN_LINE_PUSH must be on or off")
}

// appURLFor returns the app's address at an organisation's subdomain of
// domain, which LINE messages link to: HTTPS, except on the development
// domain localhost, which is plain HTTP on addr's port.
func appURLFor(domain, addr string) func(slug string) string {
	if domain != defaultBaseDomain {
		return func(slug string) string { return "https://" + slug + "." + domain }
	}
	port := ""
	if _, p, err := net.SplitHostPort(addr); err == nil && p != "" && p != "80" {
		port = ":" + p
	}
	return func(slug string) string { return "http://" + slug + "." + domain + port }
}

// loopbackHost reports whether host, from a URL or a listen address, is
// this machine by name or loopback address: localhost, 127.0.0.1 or ::1.
func loopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// serveResult turns the error http.Server.Serve returned into serveOn's
// result. ErrServerClosed means the server was shut down, which is no
// failure.
func serveResult(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return fmt.Errorf("serve: %w", err)
}

// requireEnv returns the value getenv gives key, or an error naming key if
// it is empty. The error never quotes the value, which may be a connection
// URL with a password.
func requireEnv(getenv func(string) string, key string) (string, error) {
	v := getenv(key)
	if v == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return v, nil
}
