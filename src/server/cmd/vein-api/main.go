// Command vein-api runs the Vein HTTP API.
//
// Usage:
//
//	vein-api          serve the API on VEIN_ADDR (default :8080), connecting
//	                  as the application role from VEIN_DATABASE_URL
//	vein-api migrate  apply the database migrations, connecting as the
//	                  schema owner from VEIN_MIGRATE_URL
//
// Migrations never run on serve, because the application role cannot change
// the schema. Serving refuses a role that row-level security does not
// restrict, and a database that has not been migrated (see db.OpenApp).
//
// On SIGINT or SIGTERM the server stops accepting connections and waits up
// to 10 seconds for requests in flight. A second signal ends it at once.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
)

// shutdownTimeout bounds how long serve waits for requests in flight once
// its context ends.
const shutdownTimeout = 10 * time.Second

// defaultAddr is the address serve listens on when VEIN_ADDR is unset.
const defaultAddr = ":8080"

func main() {
	ctx, stop := notifyContext()
	err := run(ctx, os.Args[1:], os.Getenv)
	stop()
	if err != nil {
		// If stderr cannot be written, the exit status still reports the
		// failure.
		_, _ = fmt.Fprintln(os.Stderr, "vein-api:", err)
		os.Exit(1)
	}
}

// notifyContext returns a context that ends at the first SIGINT or SIGTERM,
// and a function that ends it and releases the signals. Both restore the
// default handling of the signals before the context ends, so a second
// signal ends the process at once instead of waiting for the shutdown. The
// function is safe to call more than once, and at the same time as a signal.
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
// argument serves; "migrate" migrates. It refuses any other argument, and
// any argument after "migrate", before it reads a setting.
func run(ctx context.Context, args []string, getenv func(string) string) error {
	if len(args) == 0 {
		return serve(ctx, getenv, nil)
	}
	if args[0] != "migrate" {
		return fmt.Errorf("unknown command %q", args[0])
	}
	if len(args) > 1 {
		return fmt.Errorf("unexpected argument %q after migrate", args[1])
	}
	return migrate(ctx, getenv)
}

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
// shutdown.
//
// If ready is not nil, serve calls it with the address it listens on before
// it accepts connections, so a test can find the port the system picked for
// VEIN_ADDR 127.0.0.1:0.
func serve(ctx context.Context, getenv func(string) string, ready func(addr string)) error {
	url, err := requireEnv(getenv, "VEIN_DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := db.OpenApp(ctx, url)
	if err != nil {
		return err
	}
	// Deferred before serveOn runs, so the pool outlives the shutdown that
	// waits for requests using it.
	defer pool.Close()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", listenAddr(getenv))
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	if ready != nil {
		ready(ln.Addr().String())
	}
	return serveOn(ctx, ln, httpapi.New(pool), shutdownTimeout)
}

// serveOn serves h on ln until ctx ends, and closes ln. Once ctx ends it
// stops accepting connections and waits up to timeout for the requests in
// flight; it returns nil once they are answered. If timeout passes first, it
// closes their connections and returns an error wrapping
// context.DeadlineExceeded. If serving fails before ctx ends, it closes the
// connections it accepted and returns that failure. It never returns with a
// connection open.
func serveOn(ctx context.Context, ln net.Listener, h http.Handler, timeout time.Duration) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
	}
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

// listenAddr returns the address VEIN_ADDR names, or defaultAddr if getenv
// reports it unset or empty.
func listenAddr(getenv func(string) string) string {
	if addr := getenv("VEIN_ADDR"); addr != "" {
		return addr
	}
	return defaultAddr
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
