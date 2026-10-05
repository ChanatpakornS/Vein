package db_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// clip shortens s for a failure message, as a statement's text may be long.
func clip(s string) string {
	const most = 400
	if len(s) <= most {
		return s
	}
	return s[:most] + fmt.Sprintf("… (%d bytes)", len(s))
}

// AC-58 (VEIN-013, QA round 4): the release check keeps a prepared statement
// only under the exact name pgx derives from the statement's own text. A name
// that is that derivation for a slightly different text, or the right digits
// in upper case, or one PostgreSQL cuts to 63 bytes, is not pgx's: a user of
// organisation B whose request runs next on the pooled connection does not
// see the statement organisation A's request left, whose text is A's ID, and
// neither does an unscoped caller after B.
//
// Each pool has one connection, so B's callers run on A's connection unless
// the pool destroyed it. The premise runs the same steps on a pool without
// the release check and shows that the statement then reaches B.
func TestAC58TheNextOrganisationSeesNoStatementUnderANameNearPgxsOwn(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	// long is a comment of 1 MiB, so that a statement's text is that long.
	long := " /* " + strings.Repeat("x", 1<<20) + " */"
	// prepare prepares, through A's transaction, the statement text(orgA)
	// under the name name(text).
	prepare := func(text func(orgA string) string, name func(text string) string) func(pgx.Tx, string) error {
		return func(tx pgx.Tx, orgA string) error {
			sql := text(orgA)
			_, err := tx.Conn().Prepare(ctx, name(sql), sql)
			return err
		}
	}
	idText := func(orgA string) string { return "SELECT '" + orgA + "'::text" }
	carriers := []struct {
		name  string
		leave func(pgx.Tx, string) error
	}{
		{name: "AC-58/a statement whose text ends in a space, under the name pgx's cache gives the text without it",
			leave: prepare(func(orgA string) string { return idText(orgA) + " " },
				func(text string) string { return pgxStatementName("stmtcache_", strings.TrimSuffix(text, " ")) })},
		{name: "AC-58/a statement under the name pgx's cache gives its text, with the hex digits in upper case",
			leave: prepare(idText, func(text string) string {
				name := pgxStatementName("stmtcache_", text)
				return "stmtcache_" + strings.ToUpper(strings.TrimPrefix(name, "stmtcache_"))
			})},
		{name: "AC-58/a statement whose text has a decomposed é, under the name pgx's Prepare gives the text with the é composed",
			leave: prepare(func(orgA string) string { return "SELECT '" + orgA + " café'::text" },
				func(text string) string { return pgxStatementName("stmt_", strings.ReplaceAll(text, "é", "é")) })},
		{name: "AC-58/a statement under a name PostgreSQL cuts to 63 bytes, which starts with the name pgx's cache gives its text",
			leave: prepare(idText, func(text string) string { return pgxStatementName("stmtcache_", text) + "0123456789" })},
		{name: "AC-58/a statement of over 1 MiB, under the name pgx's cache gives its text with one more space",
			leave: prepare(func(orgA string) string { return idText(orgA) + long },
				func(text string) string { return pgxStatementName("stmtcache_", text+" ") })},
	}

	type seen struct {
		orgA          string
		leftPID, bPID int32
		inB, after    string
	}
	run := func(t *testing.T, open func(context.Context, *pgxpool.Config) (*db.AppPool, error), leave func(pgx.Tx, string) error) seen {
		t.Helper()
		cfg := app.Config()
		cfg.MaxConns = 1
		pool, err := open(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		var s seen
		s.orgA = testdb.NewID(t, app)
		deleteOrgWhenDone(t, admin, s.orgA)
		testdb.InOrg(t, pool, s.orgA, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", s.orgA); err != nil {
				return err
			}
			s.leftPID = testdb.BackendPID(t, tx)
			return leave(tx, s.orgA)
		})
		if err := db.InOrg(ctx, pool, testdb.NewID(t, app), func(tx pgx.Tx) error {
			s.bPID = testdb.BackendPID(t, tx)
			return tx.QueryRow(ctx, sessionView).Scan(&s.inB)
		}); err != nil {
			t.Fatalf("B's InOrg: %v", err)
		}
		if err := pool.QueryRow(ctx, sessionView).Scan(&s.after); err != nil {
			t.Fatalf("the unscoped call after B: %v", err)
		}
		return s
	}

	for _, c := range carriers {
		t.Run(c.name, func(t *testing.T) {
			premise := run(t, db.OpenAppConfigWithoutReleaseCheck, c.leave)
			if premise.bPID != premise.leftPID || !strings.Contains(premise.inB, premise.orgA) {
				t.Fatalf("premise: without the release check, B ran on backend %d (A left the statement on %d) and saw %q; want the same backend, seeing A's ID %s",
					premise.bPID, premise.leftPID, clip(premise.inB), premise.orgA)
			}
			for _, o := range appOpeners(t, app) {
				t.Run(o.name, func(t *testing.T) {
					s := run(t, o.open, c.leave)
					if strings.Contains(s.inB, s.orgA) {
						t.Errorf("B's InOrg on backend %d (A left the statement on %d) saw A's ID %s: %q", s.bPID, s.leftPID, s.orgA, clip(s.inB))
					}
					if strings.Contains(s.after, s.orgA) {
						t.Errorf("the unscoped call after B saw A's ID %s: %q", s.orgA, clip(s.after))
					}
					if s.bPID == s.leftPID {
						t.Errorf("B ran on backend %d, the one A left the statement on; want it destroyed", s.bPID)
					}
				})
			}
		})
	}
}

// AC-58 (VEIN-013, QA round 4): a statement pgx caches itself is kept
// however long its text: a pool of one connection keeps the same backend
// after an InOrg whose statement is over 1 MiB long, across two ordinary
// queries, with the statement still prepared under pgx's own name.
func TestAC58APoolKeepsAConnectionHoldingAVeryLongStatementPgxCached(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	// The suffix makes the text new to every connection.
	long := "SELECT count(*)::int FROM orgs /* " + strings.Repeat("x", 1<<20) + " " + randomSuffix(t) + " */"
	for _, o := range appOpeners(t, app) {
		t.Run("AC-58/"+o.name+" keeps a connection holding a cached statement over 1 MiB long", func(t *testing.T) {
			cfg := app.Config()
			cfg.MaxConns = 1
			pool, err := o.open(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			orgID := testdb.NewID(t, pool)
			deleteOrgWhenDone(t, admin, orgID)
			var inOrgPID int32
			testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
				inOrgPID = testdb.BackendPID(t, tx)
				if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgID); err != nil {
					return err
				}
				var n int
				return tx.QueryRow(ctx, long).Scan(&n)
			})
			const query = `SELECT pg_catalog.pg_backend_pid(), ARRAY(SELECT s.name::text FROM pg_catalog.pg_prepared_statements s
				WHERE NOT s.from_sql AND s.statement = $1)`
			want := []string{pgxStatementName("stmtcache_", long)}
			var pids [2]int32
			var names []string
			for i := range pids {
				if err := pool.QueryRow(ctx, query, long).Scan(&pids[i], &names); err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(names, want) {
				t.Fatalf("premise: the connection holds %q for the long text, want %q", names, want)
			}
			if pids[0] != inOrgPID || pids[1] != inOrgPID {
				t.Errorf("after InOrg on backend %d, the two queries ran on backends %d and %d; want the same connection kept throughout",
					inOrgPID, pids[0], pids[1])
			}
		})
	}
}

// AC-58 (VEIN-013, QA round 4): the check reads the role that logged a
// connection in from the connection's own row in pg_stat_activity, and
// refuses a connection whose row it cannot find. PostgreSQL keeps that row,
// with its role, when track_activities is off for the session: a login like
// the app role's still opens a pool, and a superuser's login is still
// refused behind an AfterConnect that sets the session authorization to the
// app role. Nor does a transaction the hook leaves open hide the login role.
func TestAC58TheCheckFindsTheLoginRoleWhateverTheSessionSets(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	appRole := currentUser(t, app)
	adminURL := parseURL(t, admin.Config().ConnString())

	trackingOff := func(t *testing.T, role string) {
		t.Helper()
		// The role is a scratch role, so the setting goes with it.
		if _, err := admin.Exec(ctx, "ALTER ROLE "+role+" SET track_activities = off"); err != nil {
			t.Fatal(err)
		}
	}
	// own selects the session's track_activities, the state and login role
	// its own row in pg_stat_activity shows, and its session and current
	// roles. A role that did not log the session in sees no state.
	const own = `SELECT pg_catalog.current_setting('track_activities'), coalesce(a.state, ''),
		       coalesce((SELECT r.rolname::text FROM pg_catalog.pg_roles r WHERE r.oid = a.usesysid), ''),
		       session_user::text, current_user::text
		FROM pg_catalog.pg_stat_activity a WHERE a.pid = pg_catalog.pg_backend_pid()`
	type row struct{ tracking, state, login, session, current string }
	read := func(t *testing.T, q interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	}) row {
		t.Helper()
		var r row
		if err := q.QueryRow(ctx, own).Scan(&r.tracking, &r.state, &r.login, &r.session, &r.current); err != nil {
			t.Fatal(err)
		}
		return r
	}
	setAuthorization := "SET SESSION AUTHORIZATION " + pgx.Identifier{appRole}.Sanitize()

	t.Run("AC-58/a login like the app role's whose track_activities is off opens a pool", func(t *testing.T) {
		role, roleURL := scratchLoginRole(t, admin, adminURL, "")
		trackingOff(t, role)
		conn, err := pgx.Connect(ctx, roleURL)
		if err != nil {
			t.Fatal(err)
		}
		r := read(t, conn)
		conn.Close(ctx)
		if r.tracking != "off" || r.state != "disabled" || r.login != role {
			t.Fatalf("premise: the login's session has track_activities %q, and its row in pg_stat_activity state %q and login role %q; want off, disabled and %q",
				r.tracking, r.state, r.login, role)
		}

		pool, err := db.OpenApp(ctx, roleURL)
		if err != nil {
			t.Fatalf("OpenApp refused a login that row-level security restricts, whose track_activities is off: %v", err)
		}
		defer pool.Close()
		if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
			t.Errorf("a statement on the pool: %v", err)
		}
	})

	t.Run("AC-58/a superuser's login whose track_activities is off is refused behind an AfterConnect that sets the session authorization to the app role", func(t *testing.T) {
		role, roleURL := scratchLoginRole(t, admin, adminURL, "SUPERUSER")
		trackingOff(t, role)
		cfg, err := pgxpool.ParseConfig(roleURL)
		if err != nil {
			t.Fatal(err)
		}
		cfg.MaxConns = 1
		cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, setAuthorization)
			return err
		}
		plain, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
		if err != nil {
			t.Fatal(err)
		}
		r := read(t, plain)
		plain.Close()
		if r.tracking != "off" || r.login != role || r.session != appRole || r.current != appRole {
			t.Fatalf("premise: a plain pool's session has track_activities %q, login role %q, session role %q and current role %q; want off, %q, and %q twice",
				r.tracking, r.login, r.session, r.current, role, appRole)
		}

		pool, err := db.OpenAppConfig(ctx, cfg)
		if err == nil {
			pool.Close()
			t.Fatalf("OpenAppConfig accepted a connection the superuser %q logged in, whose track_activities is off; want ErrRoleBypassesRLS", role)
		}
		if !errors.Is(err, db.ErrRoleBypassesRLS) {
			t.Errorf("OpenAppConfig = %v, want ErrRoleBypassesRLS", err)
		}
	})

	t.Run("AC-58/a superuser's login is refused behind an AfterConnect that sets the session authorization to the app role in a transaction it leaves open", func(t *testing.T) {
		role, roleURL := scratchLoginRole(t, admin, adminURL, "SUPERUSER")
		cfg, err := pgxpool.ParseConfig(roleURL)
		if err != nil {
			t.Fatal(err)
		}
		cfg.MaxConns = 1
		cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, "BEGIN; SET LOCAL SESSION AUTHORIZATION "+pgx.Identifier{appRole}.Sanitize())
			return err
		}
		plain, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
		if err != nil {
			t.Fatal(err)
		}
		r := read(t, plain)
		plain.Close()
		if r.login != role || r.session != appRole || r.current != appRole {
			t.Fatalf("premise: a plain pool's first caller has login role %q, session role %q and current role %q; want %q, and %q twice",
				r.login, r.session, r.current, role, appRole)
		}

		pool, err := db.OpenAppConfig(ctx, cfg)
		if err == nil {
			pool.Close()
			t.Fatalf("OpenAppConfig accepted a connection the superuser %q logged in; want ErrRoleBypassesRLS", role)
		}
		if !errors.Is(err, db.ErrRoleBypassesRLS) {
			t.Errorf("OpenAppConfig = %v, want ErrRoleBypassesRLS", err)
		}
	})
}

// AC-58 (VEIN-013, QA round 4): the checks of a new connection give up after
// 5 seconds, so a server that does not answer them holds the caller who
// needed the connection no longer, even when the caller's own deadline is
// further off. Here the checks wait on a lock another session holds on the
// catalog they read, in a scratch database, from just after the
// configuration's AfterConnect.
func TestAC58TheConnectCheckGivesUpAfterFiveSeconds(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	scratchAdmin, scratchAppURL := scratchDatabase(t, admin, parseURL(t, app.Config().ConnString()))

	lockConn, err := scratchAdmin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lockConn.Release()
	lockTx, err := lockConn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Ending the transaction frees the lock, and the waiting backend with it.
	defer func() { _ = lockTx.Rollback(ctx) }()

	cfg, err := pgxpool.ParseConfig(scratchAppURL.String())
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	var locked atomic.Bool
	cfg.AfterConnect = func(ctx context.Context, _ *pgx.Conn) error {
		// The connection is up by now; only the checks wait on the lock.
		if _, err := lockTx.Exec(ctx, "LOCK TABLE pg_catalog.pg_class IN ACCESS EXCLUSIVE MODE"); err != nil {
			return err
		}
		locked.Store(true)
		return nil
	}
	callerCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	start := time.Now()
	pool, err := db.OpenAppConfig(callerCtx, cfg)
	took := time.Since(start)
	if err == nil {
		pool.Close()
		t.Fatalf("OpenAppConfig opened a pool whose first connection's checks could not read pg_class, after %v; want an error", took)
	}
	if !locked.Load() {
		t.Fatalf("premise: the AfterConnect did not lock pg_class (OpenAppConfig = %v)", err)
	}
	if took < 4*time.Second || took > 9*time.Second {
		t.Errorf("OpenAppConfig gave up after %v (error %v); want about 5s, the checks' own deadline, not the caller's 20s", took, err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("OpenAppConfig = %v, want an error wrapping context.DeadlineExceeded", err)
	}
}

// AC-58 (VEIN-013, QA round 4): a new connection may hold session state
// before any caller has had it: set by a startup option in the URL OpenApp
// takes, or left by the configuration's AfterConnect. The pool refuses such a
// connection, so a caller outside InOrg never sees an organisation the
// startup option set, and no hook's statement, lock or cursor reaches the
// first caller.
func TestAC58ThePoolRefusesSessionStateANewConnectionStartsWith(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	orgID := testdb.NewID(t, app)
	deleteOrgWhenDone(t, admin, orgID)
	testdb.InOrg(t, app, orgID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgID)
		return err
	})

	t.Run("AC-58/OpenApp refuses a URL whose options set app.org_id for the session", func(t *testing.T) {
		u := parseURL(t, app.Config().ConnString())
		q := u.Query()
		q.Set("options", "-c app.org_id="+orgID)
		// pgx does not read "+" in a query value as a space.
		u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")

		// The premise: a plain pool on that URL shows its first caller,
		// outside InOrg, the organisation the option set.
		plain, err := pgxpool.New(ctx, u.String())
		if err != nil {
			t.Fatal(err)
		}
		var seen string
		err = plain.QueryRow(ctx, "SELECT id::text FROM orgs").Scan(&seen)
		plain.Close()
		if err != nil || seen != orgID {
			t.Fatalf("premise: a plain pool's first caller read %q (error %v), want organisation %s, which the option set", seen, err, orgID)
		}

		pool, err := db.OpenApp(ctx, u.String())
		if err == nil {
			readErr := pool.QueryRow(ctx, "SELECT id::text FROM orgs").Scan(&seen)
			pool.Close()
			t.Fatalf("OpenApp accepted a URL whose options set app.org_id; a caller outside InOrg then read %q (error %v)", seen, readErr)
		}
		if !errors.Is(err, db.ErrStateAtConnect) {
			t.Errorf("OpenApp = %v, want an error wrapping %v", err, db.ErrStateAtConnect)
		}
	})

	lockKeys := [2]int32{rand.Int32N(1<<30) + 1, rand.Int32N(1<<30) + 1}
	for _, tc := range []struct{ name, stmt string }{
		{"AC-58/OpenAppConfig refuses a first connection its AfterConnect left with a statement prepared with SQL PREPARE",
			"PREPARE leak AS SELECT 1"},
		{"AC-58/OpenAppConfig refuses a first connection its AfterConnect left holding a session advisory lock",
			fmt.Sprintf("SELECT pg_catalog.pg_advisory_lock(%d, %d)", lockKeys[0], lockKeys[1])},
		{"AC-58/OpenAppConfig refuses a first connection its AfterConnect left with a cursor declared WITH HOLD",
			"BEGIN; DECLARE leak CURSOR WITH HOLD FOR SELECT 1; COMMIT"},
		{"AC-58/OpenAppConfig refuses a first connection its AfterConnect left with a temporary function",
			"CREATE FUNCTION pg_temp.leak() RETURNS int LANGUAGE sql AS 'SELECT 1'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := app.Config()
			cfg.MaxConns = 1
			cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
				_, err := conn.Exec(ctx, tc.stmt)
				return err
			}
			pool, err := db.OpenAppConfig(ctx, cfg)
			if err == nil {
				pool.Close()
				t.Fatalf("OpenAppConfig accepted a connection its AfterConnect left with %q; want an error wrapping %v", tc.stmt, db.ErrStateAtConnect)
			}
			if !errors.Is(err, db.ErrStateAtConnect) {
				t.Errorf("OpenAppConfig = %v, want an error wrapping %v", err, db.ErrStateAtConnect)
			}
		})
	}

	t.Run("AC-58/OpenAppConfig refuses a first connection its AfterConnect left with a statement prepared under a name of its own", func(t *testing.T) {
		cfg := app.Config()
		cfg.MaxConns = 1
		cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Prepare(ctx, "leak", "SELECT '"+orgID+"'::text")
			return err
		}
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err == nil {
			pool.Close()
			t.Fatalf("OpenAppConfig accepted a connection its AfterConnect left with a statement named leak; want an error wrapping %v", db.ErrStateAtConnect)
		}
		if !errors.Is(err, db.ErrStateAtConnect) {
			t.Errorf("OpenAppConfig = %v, want an error wrapping %v", err, db.ErrStateAtConnect)
		}
	})
}
