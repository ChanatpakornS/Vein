package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Defaults match compose.yaml and dev/initdb/01-roles.sql. The database each
// names is the maintenance database: testdb connects to it to make and drop
// the databases the tests use, and never writes to it.
const (
	defaultAdminURL = "postgres://vein:vein@localhost:55432/vein_test?sslmode=disable"
	defaultAppURL   = "postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable"
)

// runEnv carries a run's ID to the test binaries its tests start, such as
// their own binary run again with -test.run. Such a binary uses the run's
// database and does not drop it.
const runEnv = "VEIN_TESTDB_RUN"

// templateLock is the first key of the advisory lock testdb takes on the
// maintenance database for the template; the second is 0. Building or
// dropping a template takes it alone, copying one takes it shared.
const templateLock int32 = 0x76656974 // "veit"

// templatePrefix starts the template's name; the first 12 hex digits of
// db.MigrationsSum end it, so a change to the migrations gets a new one.
const templatePrefix = "vein_test_template_"

// A run's ID is 8 hex digits, and its database is vein_test_ and the ID.
var (
	runDatabaseName = regexp.MustCompile(`^vein_test_([0-9a-f]{8})$`)
	runID           = regexp.MustCompile(`^[0-9a-f]{8}$`)
)

// finishTimeout bounds dropping the run's database once the tests end.
const finishTimeout = 30 * time.Second

// A run is this test binary's use of the server: the database its tests use.
type run struct {
	id       string        // 8 hex digits
	database string        // vein_test_<id>
	own      bool          // made by this binary, which drops it when its tests end
	admin    *url.URL      // VEIN_TEST_ADMIN_URL
	app      *url.URL      // VEIN_TEST_APP_URL
	template string        // vein_test_template_<12 hex digits>
	server   *pgxpool.Pool // the schema owner on the maintenance database
}

var (
	// wrapped is set once Run runs the binary's tests.
	wrapped   atomic.Bool
	startOnce sync.Once
	current   atomic.Pointer[run]
	startErr  error
)

// Run runs the tests of m, then drops the database they used, and returns
// the code to pass to os.Exit. Every package whose tests use testdb calls it
// from its TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
//
// A binary killed before Run returns leaves its database behind.
func Run(m *testing.M) int {
	wrapped.Store(true)
	code := m.Run()
	if err := finish(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "testdb:", err) // nowhere else to report it
		if code == 0 {
			code = 1
		}
	}
	return code
}

// finish drops the run's database, if this binary made it.
func finish() error {
	r := current.Load()
	if r == nil {
		return nil // no test used the database
	}
	ctx, cancel := context.WithTimeout(context.Background(), finishTimeout)
	defer cancel()
	var err error
	if r.own {
		if _, e := r.server.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(r.database)+" WITH (FORCE)"); e != nil {
			err = fmt.Errorf("drop the test database %s: %w", r.database, e)
		}
	}
	r.server.Close()
	return err
}

// started returns the binary's run, starting it on the first call. It fails
// the test if Run does not run the binary's tests, so nothing would drop
// the run's database, or if the run cannot start.
func started(t *testing.T) *run {
	t.Helper()
	if !wrapped.Load() {
		t.Fatal("testdb: run this package's tests through testdb.Run, which drops their database when they end: " +
			"func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }")
	}
	startOnce.Do(func() {
		r, err := start(context.Background())
		current.Store(r)
		startErr = err
	})
	if startErr != nil {
		t.Fatalf("test database: %v (is PostgreSQL up on localhost:55432? see compose.yaml, or set VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL)", startErr)
	}
	return current.Load()
}

// start connects to the maintenance database and begins the run.
func start(ctx context.Context) (*run, error) {
	admin, err := testURL("VEIN_TEST_ADMIN_URL", defaultAdminURL)
	if err != nil {
		return nil, err
	}
	app, err := testURL("VEIN_TEST_APP_URL", defaultAppURL)
	if err != nil {
		return nil, err
	}
	server, err := db.Open(ctx, admin.String())
	if err != nil {
		return nil, err
	}
	r := &run{admin: admin, app: app, template: templatePrefix + db.MigrationsSum()[:12], server: server}
	if err := r.begin(ctx); err != nil {
		server.Close()
		return nil, err
	}
	return r, nil
}

// begin joins the run that started this binary, if one did; otherwise it
// picks a run ID and makes the run's database from the template.
func (r *run) begin(ctx context.Context) error {
	if id := os.Getenv(runEnv); runID.MatchString(id) {
		r.id, r.database = id, "vein_test_"+id
		return nil
	}
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	r.id = hex.EncodeToString(b)
	r.database, r.own = "vein_test_"+r.id, true
	if err := r.clone(ctx, r.database); err != nil {
		return err
	}
	// The binaries this run's tests start share it (see runEnv).
	return os.Setenv(runEnv, r.id)
}

// clone makes the database name, a copy of the template, building the
// template first if this build's migrations have none yet.
func (r *run) clone(ctx context.Context, name string) error {
	pooled, err := r.server.Acquire(ctx)
	if err != nil {
		return err
	}
	// The session never goes back to the pool: ending it releases the
	// template's lock on every path.
	conn := pooled.Hijack()
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1, 0)", templateLock); err != nil {
		return fmt.Errorf("lock the template: %w", err)
	}
	if err := r.ensureTemplate(ctx, conn); err != nil {
		return err
	}
	// Shared before the exclusive hold ends, so no build drops the template
	// in between.
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock_shared($1, 0)", templateLock); err != nil {
		return fmt.Errorf("lock the template: %w", err)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock($1, 0)", templateLock); err != nil {
		return fmt.Errorf("lock the template: %w", err)
	}
	// CREATE DATABASE takes no parameters; both names are quoted.
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident(name)+" TEMPLATE "+ident(r.template)); err != nil {
		return fmt.Errorf("create %s from %s: %w", name, r.template, err)
	}
	return nil
}

// ensureTemplate builds the template if it is missing or its build did not
// finish, and then drops the templates of other migrations. The caller holds
// the template's lock alone, on conn.
func (r *run) ensureTemplate(ctx context.Context, conn *pgx.Conn) error {
	var ready bool
	err := conn.QueryRow(ctx, "SELECT datistemplate FROM pg_database WHERE datname = $1", r.template).Scan(&ready)
	switch {
	case err == nil && ready:
		return nil
	case err == nil:
		// Not marked a template yet: a build that never finished.
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(r.template)+" WITH (FORCE)"); err != nil {
			return fmt.Errorf("drop the unfinished template %s: %w", r.template, err)
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("find the template: %w", err)
	}
	if err := r.build(ctx, conn); err != nil {
		return err
	}
	rows, err := conn.Query(ctx, "SELECT datname, datistemplate FROM pg_database WHERE starts_with(datname, $1) AND datname <> $2",
		templatePrefix, r.template)
	if err != nil {
		warn("list other templates: %v", err)
		return nil
	}
	type database struct {
		Name     string
		Template bool
	}
	others, err := pgx.CollectRows(rows, pgx.RowToStructByPos[database])
	if err != nil {
		warn("list other templates: %v", err)
		return nil
	}
	for _, o := range others {
		if o.Template {
			if _, err := conn.Exec(ctx, "ALTER DATABASE "+ident(o.Name)+" WITH IS_TEMPLATE false"); err != nil {
				warn("drop the template %s of other migrations: %v", o.Name, err)
				continue
			}
		}
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(o.Name)+" WITH (FORCE)"); err != nil {
			warn("drop the template %s of other migrations: %v", o.Name, err)
		}
	}
	return nil
}

// build makes the template: a UTF8 database with the C locale, as
// dev/initdb/01-roles.sql makes vein_test, migrated, then marked a template
// that no one can connect to, so copying it never waits for a session.
func (r *run) build(ctx context.Context, conn *pgx.Conn) error {
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident(r.template)+
		" ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0"); err != nil {
		return fmt.Errorf("create the template %s: %w", r.template, err)
	}
	pool, err := db.Open(ctx, at(r.admin, r.template))
	if err != nil {
		return fmt.Errorf("migrate the template %s: %w", r.template, err)
	}
	err = db.Migrate(ctx, pool)
	pool.Close()
	if err != nil {
		return fmt.Errorf("migrate the template %s: %w", r.template, err)
	}
	if _, err := conn.Exec(ctx, "ALTER DATABASE "+ident(r.template)+" WITH IS_TEMPLATE true ALLOW_CONNECTIONS false"); err != nil {
		return fmt.Errorf("mark the template %s: %w", r.template, err)
	}
	return nil
}

// testURL returns the URL in the environment variable key, or fallback if it
// is unset. It must be a postgres:// URL with a user; the error does not
// repeat it, as it may hold a password.
func testURL(key, fallback string) (*url.URL, error) {
	u, err := url.Parse(env(key, fallback))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.User == nil {
		return nil, fmt.Errorf("%s must be a postgres:// URL with a user", key)
	}
	return u, nil
}

// at returns base with its database replaced by name.
func at(base *url.URL, name string) string {
	u := *base
	u.Path, u.RawPath = "/"+name, ""
	return u.String()
}

// ident quotes name as an SQL identifier.
func ident(name string) string {
	return pgx.Identifier{name}.Sanitize()
}

// warn writes a problem that does not stop the run to stderr.
func warn(format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, "testdb: "+format+"\n", args...) // nowhere else to report it
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
