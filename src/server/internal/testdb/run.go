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
	"strconv"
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
// database, holds the run's lock while it runs, and drops neither.
const runEnv = "VEIN_TESTDB_RUN"

// The advisory locks testdb takes on the maintenance database, by their first
// key. A run's lock has the run's ID, as an int32, for its second key: every
// binary of a live run holds it shared, so another binary can take it alone
// only once the run has ended. The template's lock has 0: building or
// dropping a template takes it alone, copying one takes it shared.
//
// Advisory locks are each database's own, and testdb does not look for the
// template's lock in pg_locks as it does for a run's: the template's lock is
// per maintenance database. Runs on the same maintenance database never build,
// drop and copy a template at once; runs on different ones can. Once the
// template exists, every run only copies it, which is safe. But two runs on
// different maintenance databases that find it missing may both build it, and
// one fails to create it; and a run built for other migrations may drop the
// template another run copies. Give every run of a server, of one build's
// migrations, the same maintenance database.
const (
	runLock      int32 = 0x7665696e // "vein"
	templateLock int32 = 0x76656974 // "veit"
)

// templatePrefix starts the template's name; the first 12 hex digits of
// db.MigrationsSum end it, so a change to the migrations gets a new one.
const templatePrefix = "vein_test_template_"

// A run's database is vein_test_ and the run's ID. Every other database and
// role a run makes is named by ScratchName: vein_scratch_, the run's ID, a
// kind and 12 hex digits.
var (
	runDatabaseName = regexp.MustCompile(`^vein_test_([0-9a-f]{8})$`)
	runScratchName  = regexp.MustCompile(`^vein_scratch_([0-9a-f]{8})_[a-z]{1,12}_[0-9a-f]{12}$`)
	runID           = regexp.MustCompile(`^[0-9a-f]{8}$`)
	scratchKind     = regexp.MustCompile(`^[a-z]{1,12}$`)
)

// finishTimeout bounds dropping the run's database once the tests end.
const finishTimeout = 30 * time.Second

// A run is this test binary's use of the server: the database its tests use,
// and the session whose lock tells other binaries the run is live.
type run struct {
	id       string        // 8 hex digits
	database string        // vein_test_<id>
	own      bool          // made by this binary, which drops it when its tests end
	admin    *url.URL      // VEIN_TEST_ADMIN_URL
	app      *url.URL      // VEIN_TEST_APP_URL
	template string        // vein_test_template_<12 hex digits>
	server   *pgxpool.Pool // the schema owner on the maintenance database
	lock     *pgx.Conn     // holds the run's lock until the binary ends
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
// A binary killed before Run returns leaves its database, and the scratch
// databases and roles its tests had not dropped yet; the next binary to
// start drops them.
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

// finish drops the run's database, if this binary made it, and ends the
// session that holds the run's lock.
func finish() error {
	r := current.Load()
	if r == nil {
		return nil // no test used the database
	}
	ctx, cancel := context.WithTimeout(context.Background(), finishTimeout)
	defer cancel()
	var err error
	if e := r.lock.Ping(ctx); e != nil {
		// Another start may have taken the run for ended, and dropped what
		// it made, while its tests ran.
		warn("the session holding run %s's lock was lost before the run ended: %v", r.id, e)
	}
	if r.own {
		if _, e := r.server.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(r.database)+" WITH (FORCE)"); e != nil {
			err = fmt.Errorf("drop the test database %s: %w", r.database, e)
		}
	}
	r.server.Close()
	// Ending the session releases the run's lock; the server ends it even
	// when Close reports an error.
	_ = r.lock.Close(ctx)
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
	lock, err := pgx.Connect(ctx, admin.String())
	if err != nil {
		server.Close()
		return nil, err
	}
	r := &run{admin: admin, app: app, template: templatePrefix + db.MigrationsSum()[:12], server: server, lock: lock}
	if err := r.begin(ctx); err != nil {
		server.Close()
		_ = lock.Close(ctx) // the error above is the one to report
		return nil, err
	}
	return r, nil
}

// begin joins the run that started this binary, if one did; otherwise it
// claims a run ID, drops what ended runs left, and makes the run's database
// from the template.
func (r *run) begin(ctx context.Context) error {
	if id := os.Getenv(runEnv); runID.MatchString(id) {
		if _, err := r.lock.Exec(ctx, "SELECT pg_advisory_lock_shared($1, $2)", runLock, runKey(id)); err != nil {
			return fmt.Errorf("join run %s: %w", id, err)
		}
		r.id, r.database = id, "vein_test_"+id
		return nil
	}
	if err := r.claim(ctx); err != nil {
		return err
	}
	if err := r.dropLeftovers(ctx); err != nil {
		return err
	}
	r.database, r.own = "vein_test_"+r.id, true
	if err := r.clone(ctx, r.database); err != nil {
		return err
	}
	// The binaries this run's tests start share it (see runEnv).
	return os.Setenv(runEnv, r.id)
}

// claim picks a run ID no live run holds and holds its lock, shared, as
// every binary of a run does.
func (r *run) claim(ctx context.Context) error {
	for range 10 {
		b := make([]byte, 4)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		id := hex.EncodeToString(b)
		free, err := r.free(ctx, id)
		if err != nil {
			return fmt.Errorf("claim a run ID: %w", err)
		}
		if !free {
			continue // a live run has it
		}
		if _, err := r.lock.Exec(ctx, "SELECT pg_advisory_lock_shared($1, $2)", runLock, runKey(id)); err != nil {
			return fmt.Errorf("claim a run ID: %w", err)
		}
		if _, err := r.lock.Exec(ctx, "SELECT pg_advisory_unlock($1, $2)", runLock, runKey(id)); err != nil {
			return fmt.Errorf("claim a run ID: %w", err)
		}
		r.id = id
		return nil
	}
	return errors.New("claim a run ID: 10 tries found none free")
}

// free reports whether no live run holds run id's lock, and if so holds it
// alone, on the lock session, until the caller unlocks it. A run's lock is
// its maintenance database's, so a lock on any database counts: pg_locks
// shows them all.
func (r *run) free(ctx context.Context, id string) (bool, error) {
	held, err := runLockHeld(ctx, r.lock, id, r.lock.PgConn().PID())
	if err != nil {
		return false, err
	}
	if held {
		return false, nil
	}
	// Still taken, as a live run on this maintenance database may take the
	// lock between the two queries.
	var free bool
	if err := r.lock.QueryRow(ctx, "SELECT pg_try_advisory_lock($1, $2)", runLock, runKey(id)).Scan(&free); err != nil {
		return false, err
	}
	return free, nil
}

// runLockHeld reports whether a session other than backend except holds run
// id's lock, shared or alone, on any database; an except of 0 excepts none.
// pg_locks shows an advisory lock's two int32 keys as the unsigned halves of
// classid and objid, and objsubid 2 marks a lock taken with two keys.
func runLockHeld(ctx context.Context, q Querier, id string, except uint32) (bool, error) {
	var held bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND granted
		AND classid::int8 = $1 AND objid::int8 = $2 AND objsubid = 2 AND pid <> $3)`,
		int64(uint32(runLock)), int64(uint32(runKey(id))), int64(except)).Scan(&held)
	return held, err
}

// dropLeftovers drops the databases and roles named for a run whose lock no
// binary holds: a run killed before Run could drop them. A name of this
// run's own ID counts too: the ID was free, so they are an ended run's. It
// drops only the databases owned by the schema owner, or by a role named for
// the same run. It writes a failure to stderr and goes on, since a leftover
// takes room but changes no test; but it fails if the session holding this
// run's lock is gone, as the next start would then take this run for ended.
func (r *run) dropLeftovers(ctx context.Context) error {
	r.sweep(ctx)
	if err := r.lock.Ping(ctx); err != nil {
		return fmt.Errorf("the session holding run %s's lock was lost: %w", r.id, err)
	}
	return nil
}

// sweep does dropLeftovers' dropping.
func (r *run) sweep(ctx context.Context) {
	databases, err := runDatabases(ctx, r.server)
	if err != nil {
		warn("list databases: %v", err)
		return
	}
	roles, err := runRoles(ctx, r.server)
	if err != nil {
		warn("list roles: %v", err)
		return
	}
	ids := map[string]bool{}
	for id := range databases {
		ids[id] = true
	}
	for id := range roles {
		ids[id] = true
	}
	for id := range ids {
		ended, err := r.free(ctx, id)
		if err != nil {
			warn("check run %s: %v", id, err)
			continue
		}
		if !ended {
			continue
		}
		// Databases first: a role cannot be dropped while it owns one.
		for _, name := range databases[id] {
			if _, err := r.server.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(name)+" WITH (FORCE)"); err != nil {
				warn("drop database %s, left by an ended run: %v", name, err)
			}
		}
		dropRoles(ctx, r.server, roles[id])
		if _, err := r.lock.Exec(ctx, "SELECT pg_advisory_unlock($1, $2)", runLock, runKey(id)); err != nil {
			warn("release run %s: %v", id, err)
		}
	}
}

// dropRoles drops the roles names, an ended run's. A role that granted
// another a membership cannot be dropped before it, so it tries the roles
// that failed again, pass after pass, until all are dropped or a pass drops
// none, and warns once of each role still left.
func dropRoles(ctx context.Context, pool *pgxpool.Pool, names []string) {
	failed := map[string]error{}
	for len(names) > 0 {
		left := names
		names, failed = nil, map[string]error{}
		for _, name := range left {
			if _, err := pool.Exec(ctx, "DROP ROLE IF EXISTS "+ident(name)); err != nil {
				names, failed[name] = append(names, name), err
			}
		}
		if len(names) == len(left) {
			break // a pass dropped none: another pass would not either
		}
	}
	for _, name := range names {
		warn("drop role %s, left by an ended run: %v", name, failed[name])
	}
}

// runDatabases returns, by run ID, the databases named for a run that the
// schema owner owns, or a role named for the same run does: what a run made.
func runDatabases(ctx context.Context, pool *pgxpool.Pool) (map[string][]string, error) {
	rows, err := pool.Query(ctx, `SELECT d.datname, o.rolname = current_user, o.rolname FROM pg_database d
		JOIN pg_roles o ON o.oid = d.datdba WHERE NOT d.datistemplate`)
	if err != nil {
		return nil, err
	}
	type database struct {
		Name  string
		Mine  bool
		Owner string
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[database])
	if err != nil {
		return nil, err
	}
	byRun := map[string][]string{}
	for _, d := range all {
		m := runScratchName.FindStringSubmatch(d.Name)
		if m == nil {
			m = runDatabaseName.FindStringSubmatch(d.Name)
		}
		if m == nil {
			continue
		}
		if o := runScratchName.FindStringSubmatch(d.Owner); d.Mine || (o != nil && o[1] == m[1]) {
			byRun[m[1]] = append(byRun[m[1]], d.Name)
		}
	}
	return byRun, nil
}

// runRoles returns, by run ID, the roles named for a run.
func runRoles(ctx context.Context, pool *pgxpool.Pool) (map[string][]string, error) {
	rows, err := pool.Query(ctx, "SELECT rolname FROM pg_roles")
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	byRun := map[string][]string{}
	for _, name := range names {
		if m := runScratchName.FindStringSubmatch(name); m != nil {
			byRun[m[1]] = append(byRun[m[1]], name)
		}
	}
	return byRun, nil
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

// ScratchName returns a fresh name for a database or role a test makes and
// drops itself: vein_scratch_, the run's ID, kind, and 12 random hex digits.
// If the run is killed before the test drops it, the next run to start drops
// it. kind is 1 to 12 lower-case letters, such as db or role.
func ScratchName(t *testing.T, kind string) string {
	t.Helper()
	if !scratchKind.MatchString(kind) {
		t.Fatalf("ScratchName(%q): the kind must be 1 to 12 lower-case letters", kind)
	}
	r := started(t)
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "vein_scratch_" + r.id + "_" + kind + "_" + hex.EncodeToString(b)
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

// runKey is the second key of run id's lock: its 8 hex digits as an int32.
func runKey(id string) int32 {
	v, _ := strconv.ParseUint(id, 16, 32) // runID matched it, or rand made it
	return int32(uint32(v))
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
