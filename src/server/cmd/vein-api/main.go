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
// and a function that releases it. Once that signal arrives it restores the
// default handling, so a second signal ends the process at once instead of
// waiting for the shutdown.
func notifyContext() (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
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

// serve serves the API on VEIN_ADDR, connecting as the application role from
// VEIN_DATABASE_URL, until ctx ends; then it shuts down within
// shutdownTimeout. It returns nil after a clean shutdown.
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
	defer pool.Close()

	addr := getenv("VEIN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	if ready != nil {
		ready(ln.Addr().String())
	}

	srv := &http.Server{
		Handler:           httpapi.New(pool),
		ReadHeaderTimeout: 5 * time.Second,
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }() // Serve closes ln when it returns.

	select {
	case err := <-served:
		return serveResult(err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// The timeout passed with requests still in flight. Close cuts them
		// off; its own error, from closing listeners Shutdown has already
		// closed, adds nothing.
		_ = srv.Close()
		return fmt.Errorf("shutdown: %w", err)
	}
	// Shutdown has made Serve return ErrServerClosed.
	return serveResult(<-served)
}

// serveResult turns the error http.Server.Serve returned into serve's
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
