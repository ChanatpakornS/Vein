package db_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): OpenApp checks the role on the connection it opens
// first, but the pool opens more later, and a configuration's hooks run for
// each one: a BeforeConnect, AfterConnect or DialFunc could put a later
// connection on another role. So the pool checks every connection it opens,
// after the configuration's own AfterConnect, and closes one the check
// refuses, which fails the acquire that needed it.
func TestAC58ThePoolChecksEveryConnectionItOpens(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	appRole := currentUser(t, app)

	t.Run("AC-58/a BeforeConnect that puts later connections on the schema owner fails the next acquire, and InOrg never runs as the owner", func(t *testing.T) {
		owner := admin.Config().ConnConfig
		// The tag finds the pool's backends in pg_stat_activity.
		tag := "vein_ac58_" + randomSuffix(t)
		var toOwner atomic.Bool
		cfg := app.Config()
		cfg.MaxConns = 1
		if cfg.ConnConfig.RuntimeParams == nil {
			cfg.ConnConfig.RuntimeParams = map[string]string{}
		}
		cfg.ConnConfig.RuntimeParams["application_name"] = tag
		cfg.BeforeConnect = func(_ context.Context, cc *pgx.ConnConfig) error {
			if toOwner.Load() {
				cc.User, cc.Password = owner.User, owner.Password
			}
			return nil
		}

		// ownerBackends counts the pool's backends that are the owner's.
		ownerBackends := func() int {
			t.Helper()
			var n int
			if err := admin.QueryRow(ctx,
				"SELECT count(*)::int FROM pg_catalog.pg_stat_activity WHERE application_name = $1 AND usename = $2", tag, owner.User,
			).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		// waitForNoOwnerBackend fails the test unless no backend of the pool
		// is the owner's within 10 seconds; the server ends a backend shortly
		// after its client closes it.
		waitForNoOwnerBackend := func(after string) {
			t.Helper()
			deadline := time.Now().Add(10 * time.Second)
			for {
				n := ownerBackends()
				if n == 0 {
					return
				}
				if time.Now().After(deadline) {
					t.Fatalf("%d of the pool's backends are still the owner's 10s after %s; want them closed", n, after)
				}
				time.Sleep(50 * time.Millisecond)
			}
		}

		// The premise: the hook does put a pool's connections on the owner,
		// a superuser, and the count above sees such a backend while it is
		// open, and none once it is closed.
		toOwner.Store(true)
		plain, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
		if err != nil {
			t.Fatal(err)
		}
		var role string
		var super bool
		err = plain.QueryRow(ctx, "SELECT current_user::text, rolsuper FROM pg_catalog.pg_roles WHERE rolname = current_user").Scan(&role, &super)
		if err != nil || role != owner.User || !super {
			plain.Close()
			t.Fatalf("premise: a plain pool with the hook connects as %q (superuser %v, error %v), want the owner %q, a superuser", role, super, err, owner.User)
		}
		if n := ownerBackends(); n < 1 {
			plain.Close()
			t.Fatalf("premise: while a plain pool with the hook is open, %d of its backends are the owner's in pg_stat_activity, want at least one", n)
		}
		plain.Close()
		waitForNoOwnerBackend("the plain pool closed")
		toOwner.Store(false)

		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		// The pool's one connection is the app role's. Close it, so that the
		// next caller needs a new one, which the hook now puts on the owner.
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Conn().Close(ctx); err != nil {
			t.Fatal(err)
		}
		conn.Release()
		toOwner.Store(true)

		if _, err := pool.Exec(ctx, "SELECT 1"); !errors.Is(err, db.ErrRoleBypassesRLS) {
			t.Errorf("a statement on a new connection the hook put on the owner: error = %v, want ErrRoleBypassesRLS", err)
		}
		ran := false
		err = db.InOrg(ctx, pool, testdb.NewID(t, app), func(tx pgx.Tx) error {
			ran = true
			return tx.QueryRow(ctx, "SELECT current_user::text").Scan(&role)
		})
		if ran {
			t.Errorf("InOrg ran fn as %q on a connection the hook put on the owner", role)
		}
		if !errors.Is(err, db.ErrRoleBypassesRLS) {
			t.Errorf("InOrg on a new connection the hook put on the owner: error = %v, want ErrRoleBypassesRLS", err)
		}

		// The refused connections are closed, not kept: no backend of the
		// pool is the owner's for long.
		waitForNoOwnerBackend("the check refused them")

		// Once the hook stops, the pool connects as the app role again.
		toOwner.Store(false)
		testdb.InOrg(t, pool, testdb.NewID(t, app), func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, "SELECT current_user::text").Scan(&role); err != nil {
				return err
			}
			if role != appRole {
				t.Errorf("InOrg ran as %q after the hook stopped, want %q", role, appRole)
			}
			return nil
		})
	})

	t.Run("AC-58/the check runs on each connection the pool opens, after the configuration's own AfterConnect", func(t *testing.T) {
		const own = "the configuration's own AfterConnect"
		var log eventLog
		cfg := app.Config()
		cfg.MaxConns = 2
		cfg.ConnConfig.Tracer = &log
		cfg.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
			log.add(conn, own)
			return nil
		}
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		// Holding two connections makes the pool open two.
		var pids []uint32
		for range 2 {
			c, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Release()
			pids = append(pids, c.Conn().PgConn().PID())
		}
		if pids[0] == pids[1] {
			t.Fatalf("premise: the two connections held are one backend, %d", pids[0])
		}
		for _, pid := range pids {
			events := log.of(pid)
			if len(events) == 0 || events[0] != own {
				t.Errorf("backend %d: the first thing on it was %q, want %s", pid, events, own)
				continue
			}
			if !slices.Contains(events[1:], db.AppRoleCheck) {
				t.Errorf("backend %d: the role check did not run after %s; what ran: %q", pid, own, events)
			}
		}
	})

	// The check finds the role that logged a connection in through its own
	// backend's row in pg_stat_activity, and refuses a connection whose row
	// it cannot find; the app role must therefore see its login role there,
	// whichever role it runs the check as.
	t.Run("AC-58/the app role reads its own backend's login role in pg_stat_activity, also while it acts as a member role", func(t *testing.T) {
		memberRole := scratchRole(t, admin, "NOLOGIN")
		if _, err := admin.Exec(ctx, "GRANT "+memberRole+" TO "+pgx.Identifier{appRole}.Sanitize()); err != nil {
			t.Fatal(err)
		}
		const login = `SELECT current_user::text, (SELECT r.rolname::text FROM pg_catalog.pg_roles r WHERE r.oid = a.usesysid)
			FROM pg_catalog.pg_stat_activity a WHERE a.pid = pg_catalog.pg_backend_pid()`
		for _, role := range []string{"", memberRole} {
			err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
				if role != "" {
					if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
						return err
					}
				}
				var current, loggedIn string
				if err := tx.QueryRow(ctx, login).Scan(&current, &loggedIn); err != nil {
					return err
				}
				if loggedIn != appRole {
					t.Errorf("acting as %q, the app role read its backend's login role as %q, want %q", current, loggedIn, appRole)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("AC-58/Config returns the configuration's own AfterConnect, not the check", func(t *testing.T) {
		own := func(context.Context, *pgx.Conn) error { return nil }
		cfg := app.Config()
		cfg.AfterConnect = own
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		if got := pool.Config().AfterConnect; got == nil || reflect.ValueOf(got).Pointer() != reflect.ValueOf(own).Pointer() {
			t.Error("AppPool.Config returns another AfterConnect than the configuration's own: the check, which OpenAppConfig would then run twice")
		}
		// testdb.New opens its pool from a URL, with no AfterConnect.
		if app.Config().AfterConnect != nil {
			t.Error("AppPool.Config returns an AfterConnect hook for a pool opened with none")
		}
	})
}

// AC-58 (VEIN-013): the configuration's own AfterConnect runs on each new
// connection before any caller has it, so session state it leaves would
// reach the first caller before any release check ran. Once the hook has
// run and the pool has recorded the roles the connection starts with, the
// pool checks the connection for session state, as the release check does,
// and refuses one that holds some: opening fails, and so does a call that
// needs such a connection later, whose unscoped read never sees the
// organisation the hook set for the session.
func TestAC58ThePoolRefusesAConnectionItsAfterConnectLeftSessionStateOn(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	// orgID's row is what app.org_id set for the session shows a caller
	// outside InOrg.
	orgID := testdb.NewID(t, app)
	deleteOrgWhenDone(t, admin, orgID)
	testdb.InOrg(t, app, orgID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgID)
		return err
	})
	// orgID is a UUID, so it can stand in the statement as a literal.
	setOrg := "SELECT pg_catalog.set_config('app.org_id', '" + orgID + "', false)"
	const unscoped = "SELECT id::text FROM orgs"
	leave := func(stmt string) func(context.Context, *pgx.Conn) error {
		return func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, stmt)
			return err
		}
	}

	// The premise: a plain pool whose AfterConnect sets app.org_id shows its
	// first caller, outside InOrg, that organisation's row.
	cfg := app.Config()
	cfg.AfterConnect = leave(setOrg)
	plain, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var seen string
	err = plain.QueryRow(ctx, unscoped).Scan(&seen)
	plain.Close()
	if err != nil || seen != orgID {
		t.Fatalf("premise: a plain pool's first caller read %q (error %v), want organisation %s, which its AfterConnect set", seen, err, orgID)
	}

	for _, tc := range []struct{ name, stmt string }{
		{"AC-58/OpenAppConfig refuses a first connection its AfterConnect left with app.org_id set for the session", setOrg},
		{"AC-58/OpenAppConfig refuses a first connection its AfterConnect left with a temporary table", "CREATE TEMP TABLE leak (id text)"},
		{"AC-58/OpenAppConfig refuses a first connection its AfterConnect left listening on a channel", "LISTEN leak"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := app.Config()
			cfg.AfterConnect = leave(tc.stmt)
			pool, err := db.OpenAppConfig(ctx, cfg)
			if err == nil {
				var seen string
				readErr := pool.QueryRow(ctx, unscoped).Scan(&seen)
				pool.Close()
				t.Fatalf("OpenAppConfig accepted a connection its AfterConnect left with %q; a caller outside InOrg then read %q (error %v)",
					tc.stmt, seen, readErr)
			}
			if !errors.Is(err, db.ErrStateAtConnect) {
				t.Errorf("OpenAppConfig = %v, want an error wrapping %v", err, db.ErrStateAtConnect)
			}
		})
	}

	t.Run("AC-58/a later connection its AfterConnect leaves with app.org_id set for the session fails the call that needed it, and InOrg never runs fn on it", func(t *testing.T) {
		var leaving atomic.Bool
		cfg := app.Config()
		cfg.MaxConns = 1
		cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			if leaving.Load() {
				return leave(setOrg)(ctx, conn)
			}
			return nil
		}
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		// Close the pool's one connection, so that the next caller needs a
		// new one, which the hook now leaves with app.org_id set.
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Conn().Close(ctx); err != nil {
			t.Fatal(err)
		}
		conn.Release()
		leaving.Store(true)

		var seen string
		if err := pool.QueryRow(ctx, unscoped).Scan(&seen); !errors.Is(err, db.ErrStateAtConnect) {
			t.Errorf("a caller outside InOrg on a new connection the hook left with app.org_id read %q, error %v; want an error wrapping %v",
				seen, err, db.ErrStateAtConnect)
		}
		ran := false
		err = db.InOrg(ctx, pool, testdb.NewID(t, app), func(pgx.Tx) error {
			ran = true
			return nil
		})
		if ran || !errors.Is(err, db.ErrStateAtConnect) {
			t.Errorf("InOrg on a new connection the hook left with app.org_id: fn ran %v, error %v; want fn not run, and an error wrapping %v",
				ran, err, db.ErrStateAtConnect)
		}
	})
}

// AC-58 (VEIN-013): the checks the pool runs on a new connection have a
// deadline, so that a server that does not answer them cannot hold for ever
// the caller who needed the connection. The configuration's own AfterConnect
// runs first, with the context the pool gives it, to which the pool adds no
// deadline.
func TestAC58TheConnectCheckHasADeadlineButNotTheConfigurationsAfterConnect(t *testing.T) {
	ctx := context.Background()
	app := testdb.New(t)
	const own = "the configuration's own AfterConnect"
	// first is the first statement the test runs on the pool.
	const first = "SELECT pg_catalog.pg_backend_pid() AS first_after_opening"
	var log deadlineLog
	cfg := app.Config()
	cfg.MaxConns = 1
	cfg.ConnConfig.Tracer = &log
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		log.add(ctx, conn, own)
		return nil
	}
	pool, err := db.OpenAppConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var pid uint32
	if err := pool.QueryRow(ctx, first).Scan(&pid); err != nil {
		t.Fatal(err)
	}

	events := log.of(pid)
	end := slices.IndexFunc(events, func(e deadlineEvent) bool { return e.what == first })
	if len(events) == 0 || events[0].what != own || end < 0 {
		t.Fatalf("premise: backend %d ran %v; want %s first, and later the test's first statement", pid, events, own)
	}
	if events[0].deadline {
		t.Errorf("the pool gave %s a context with a deadline; want none of its own", own)
	}
	checks := events[1:end]
	if !slices.ContainsFunc(checks, func(e deadlineEvent) bool { return e.what == db.AppRoleCheck }) {
		t.Fatalf("premise: the role check is not among the statements backend %d ran after %s: %v", pid, own, checks)
	}
	for _, e := range checks {
		if !e.deadline {
			t.Errorf("backend %d ran the check %q with no deadline", pid, e.what)
			continue
		}
		// The deadline is the pool's own, set when the checks began: no
		// later than ConnectCheckTimeout from when the statement started,
		// and not yet past.
		if e.left <= 0 || e.left > db.ConnectCheckTimeout {
			t.Errorf("backend %d ran the check %q with %v left before its deadline; want more than 0 and at most %v",
				pid, e.what, e.left, db.ConnectCheckTimeout)
		}
	}
}

// deadlineLog records, as a pool's pgx.QueryTracer, each statement a
// connection starts, with whether its context has a deadline, and the hooks
// a test adds, under the backend PID of the connection.
type deadlineLog struct {
	mu     sync.Mutex
	events map[uint32][]deadlineEvent
}

type deadlineEvent struct {
	what     string
	deadline bool
	left     time.Duration // until the deadline, when the event happened
}

// add records what under conn's backend PID, with whether ctx has a
// deadline, and how long is left until it.
func (l *deadlineLog) add(ctx context.Context, conn *pgx.Conn, what string) {
	at, deadline := ctx.Deadline()
	var left time.Duration
	if deadline {
		left = time.Until(at)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.events == nil {
		l.events = map[uint32][]deadlineEvent{}
	}
	pid := conn.PgConn().PID()
	l.events[pid] = append(l.events[pid], deadlineEvent{what: what, deadline: deadline, left: left})
}

// of returns, in order, what was recorded under backend pid.
func (l *deadlineLog) of(pid uint32) []deadlineEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.events[pid])
}

// TraceQueryStart records the statement's SQL.
func (l *deadlineLog) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	l.add(ctx, conn, data.SQL)
	return ctx
}

// TraceQueryEnd records nothing.
func (l *deadlineLog) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// AC-58 (VEIN-016): when the role the check refuses is the one that logged
// the session in, the refusal says so, since current_user and session_user
// may both name another role, as after SET SESSION AUTHORIZATION, and a
// refusal naming only the role would point at the wrong one.
func TestAC58TheRefusalNamesTheLoginRoleWhenItIsTheOneRefused(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	appRole := currentUser(t, app)
	owner := admin.Config().ConnConfig

	cfg := app.Config()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = owner.User, owner.Password
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET SESSION AUTHORIZATION "+pgx.Identifier{appRole}.Sanitize())
		return err
	}
	pool, err := db.OpenAppConfig(ctx, cfg)
	if err == nil {
		pool.Close()
		t.Fatalf("OpenAppConfig accepted a connection %q logged in behind SET SESSION AUTHORIZATION %s; want it refused", owner.User, appRole)
	}
	want := fmt.Sprintf("login role %q is a superuser", owner.User)
	if !errors.Is(err, db.ErrRoleBypassesRLS) || !strings.Contains(err.Error(), want) {
		t.Errorf("OpenAppConfig = %v, want ErrRoleBypassesRLS saying %q", err, want)
	}
}
