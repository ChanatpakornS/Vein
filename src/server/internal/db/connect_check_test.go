package db_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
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
