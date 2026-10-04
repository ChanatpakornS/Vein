package db_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): a transaction can leave state on its connection that
// outlives COMMIT: a cursor declared WITH HOLD, a temporary table that keeps
// its rows, or app.org_id set for the session instead of the transaction.
// Through it, the next caller on a pooled connection, scoped or not, would
// read the organisation's rows. An AppPool destroys such a connection when it
// is released, so the next caller gets a new one.
//
// Each case uses a pool of one connection: the next caller's backend can
// differ only if the pool destroyed the connection the state was left on.
// Its premise runs the same steps on a pool without the release check, and
// shows that the state then survives and hands over organisation A's row.
func TestAC58ThePoolDestroysAConnectionLeftWithSessionState(t *testing.T) {
	ctx := context.Background()
	app := testdb.New(t)

	carriers := []struct {
		name string
		// leave runs in organisation A's transaction, after A's row is
		// inserted, and leaves the state on the connection.
		leave func(tx pgx.Tx, orgID string) error
		// read runs outside any organisation's transaction, as the next
		// caller, and returns organisation A's ID through the state.
		read string
		// gone is the SQLSTATE read fails with once the state is gone, or
		// "" if it then finds no row.
		gone string
	}{
		{name: "AC-58/a cursor declared WITH HOLD",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "DECLARE leak CURSOR WITH HOLD FOR SELECT id::text FROM orgs")
				return err
			},
			read: "FETCH NEXT FROM leak",
			gone: "34000"}, // invalid_cursor_name
		{name: "AC-58/a temporary table that keeps its rows past COMMIT",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "CREATE TEMP TABLE leak ON COMMIT PRESERVE ROWS AS SELECT id::text AS id FROM orgs")
				return err
			},
			read: "SELECT id FROM pg_temp.leak",
			gone: "42P01"}, // undefined_table
		// The session's temporary schema comes first on a search_path that
		// names it first, even before pg_catalog, so the check must name the
		// catalogs it reads with their schema.
		{name: "AC-58/a temporary table behind temporary views named like the catalogs the check reads",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, `SET search_path = pg_temp, pg_catalog, public;
					CREATE TEMP VIEW pg_cursors AS SELECT false AS is_holdable WHERE false;
					CREATE TEMP VIEW pg_class AS SELECT 0::oid AS relnamespace WHERE false;
					CREATE TEMP TABLE leak ON COMMIT PRESERVE ROWS AS SELECT id::text AS id FROM public.orgs;`)
				return err
			},
			read: "SELECT id FROM pg_temp.leak",
			gone: "42P01"}, // undefined_table
		{name: "AC-58/app.org_id set for the session",
			leave: func(tx pgx.Tx, orgID string) error {
				_, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, false)", orgID)
				return err
			},
			read: "SELECT id::text FROM orgs"},
	}

	type outcome struct {
		orgA             string
		leftPID, nextPID int32
		read             string
		err              error
	}
	// run opens a pool of one connection with open, leaves the state in
	// organisation A's transaction, and then reads as the next caller.
	run := func(t *testing.T, open func(context.Context, *pgxpool.Config) (*db.AppPool, error),
		leave func(pgx.Tx, string) error, read string) outcome {
		t.Helper()
		cfg := app.Config()
		cfg.MaxConns = 1
		pool, err := open(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		var o outcome
		o.orgA = testdb.NewID(t, pool)
		testdb.InOrg(t, pool, o.orgA, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", o.orgA); err != nil {
				return err
			}
			o.leftPID = testdb.BackendPID(t, tx)
			return leave(tx, o.orgA)
		})
		if err := pool.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&o.nextPID); err != nil {
			t.Fatal(err)
		}
		o.err = pool.QueryRow(ctx, read).Scan(&o.read)
		return o
	}

	// Both ways to make an AppPool add the check. OpenApp takes the pool's
	// size in the URL.
	appURL := parseURL(t, app.Config().ConnString())
	openers := []struct {
		name string
		open func(context.Context, *pgxpool.Config) (*db.AppPool, error)
	}{
		{"OpenAppConfig", db.OpenAppConfig},
		{"OpenApp", func(ctx context.Context, cfg *pgxpool.Config) (*db.AppPool, error) {
			u := *appURL
			q := u.Query()
			q.Set("pool_max_conns", strconv.Itoa(int(cfg.MaxConns)))
			u.RawQuery = q.Encode()
			return db.OpenApp(ctx, u.String())
		}},
	}

	for _, c := range carriers {
		t.Run(c.name, func(t *testing.T) {
			premise := run(t, db.OpenAppConfigWithoutReleaseCheck, c.leave, c.read)
			if premise.nextPID != premise.leftPID || premise.err != nil || premise.read != premise.orgA {
				t.Fatalf("premise: without the release check, the next caller ran on backend %d (the state was left on %d) "+
					"and read %q (error %v); want the same backend, reading organisation A's ID %s",
					premise.nextPID, premise.leftPID, premise.read, premise.err, premise.orgA)
			}

			for _, o := range openers {
				t.Run(o.name, func(t *testing.T) {
					got := run(t, o.open, c.leave, c.read)
					if got.nextPID == got.leftPID {
						t.Errorf("the next caller ran on backend %d, the connection the state was left on; want it destroyed", got.nextPID)
					}
					if got.err == nil && got.read == got.orgA {
						t.Fatalf("the next caller read organisation A's ID %s through the state", got.orgA)
					}
					// The read fails only because the state is gone.
					var pgErr *pgconn.PgError
					switch {
					case c.gone == "" && !errors.Is(got.err, pgx.ErrNoRows):
						t.Errorf("the next caller's read = %q, error %v; want no row", got.read, got.err)
					case c.gone != "" && (!errors.As(got.err, &pgErr) || pgErr.Code != c.gone):
						t.Errorf("the next caller's read = %q, error %v; want SQLSTATE %s, as the state is gone", got.read, got.err, c.gone)
					}
				})
			}
		})
	}
}

// AC-58 (VEIN-013): the release check keeps a connection only when it can
// tell the connection is clean, and runs after the configuration's own
// AfterRelease hook, which can refuse a connection but not keep one the
// check refuses.
func TestAC58TheReleaseCheckKeepsOnlyAConnectionItFindsClean(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	t.Run("AC-58/a connection the check cannot read is destroyed", func(t *testing.T) {
		// next ends the backend of the pool's one connection while it is out
		// of the pool, releases it, and returns the next caller's backend.
		next := func(t *testing.T, open func(context.Context, *pgxpool.Config) (*db.AppPool, error)) (endedPID, nextPID int32, err error) {
			t.Helper()
			cfg := app.Config()
			cfg.MaxConns = 1
			pool, err := open(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			conn, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := conn.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&endedPID); err != nil {
				t.Fatal(err)
			}
			// pg_terminate_backend waits, up to the timeout, for the backend
			// to exit.
			var ended bool
			if err := admin.QueryRow(ctx, "SELECT pg_terminate_backend($1, 10000)", endedPID).Scan(&ended); err != nil || !ended {
				t.Fatalf("end backend %d: %v, %v", endedPID, ended, err)
			}
			conn.Release()
			err = pool.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&nextPID)
			return endedPID, nextPID, err
		}

		// The premise: without the check, the pool keeps the connection, and
		// the next caller gets it.
		if _, _, err := next(t, db.OpenAppConfigWithoutReleaseCheck); err == nil {
			t.Fatal("premise: without the release check, the next caller's query succeeded; want it to fail on the ended connection")
		}

		endedPID, nextPID, err := next(t, db.OpenAppConfig)
		if err != nil || nextPID == endedPID {
			t.Errorf("the next caller ran on backend %d (error %v), want a new connection in place of the ended %d", nextPID, err, endedPID)
		}
	})

	// The configuration's own hook runs first, and the check after it, on the
	// connection as the hook leaves it; a connection the hook refuses is
	// destroyed without the check. Each case has a pool of one connection: the
	// statement under test holds it, so every earlier release has returned
	// when it reads the counter, and the barrier after it can take the
	// connection, or a new one in its place, only once the hooks of that one
	// release have returned.
	const ownHook = "the configuration's own AfterRelease"
	ownHookCases := []struct {
		name string
		own  bool   // what the configuration's own hook returns
		stmt string // the statement under test, which leaves the connection clean or not
		// check is whether the check runs after the own hook, and kept
		// whether the connection is lent again.
		check, kept bool
	}{
		{name: "AC-58/an own hook that returns true on a connection left with app.org_id set for the session is overruled, and the connection destroyed",
			own: true, stmt: "SELECT pg_catalog.set_config('app.org_id', pg_catalog.gen_random_uuid()::text, false)", check: true},
		{name: "AC-58/an own hook that returns false has the connection destroyed, and the check does not run",
			own: false, stmt: "SELECT 1"},
		{name: "AC-58/an own hook that returns true on a clean connection has it kept, on the same backend across two statements",
			own: true, stmt: "SELECT 1", check: true, kept: true},
	}
	for _, tc := range ownHookCases {
		t.Run(tc.name, func(t *testing.T) {
			var log eventLog
			var calls atomic.Int64
			var verdict atomic.Bool
			verdict.Store(true)
			cfg := app.Config()
			cfg.MaxConns = 1
			cfg.ConnConfig.Tracer = &log
			cfg.AfterRelease = func(conn *pgx.Conn) bool {
				calls.Add(1)
				log.add(conn, ownHook)
				return verdict.Load()
			}
			pool, err := db.OpenAppConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			conn, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			before := calls.Load()
			var pid int32
			if err := conn.QueryRow(ctx, "SELECT pg_catalog.pg_backend_pid()").Scan(&pid); err != nil {
				t.Fatal(err)
			}
			verdict.Store(tc.own)
			if _, err := conn.Exec(ctx, tc.stmt); err != nil {
				t.Fatal(err)
			}
			conn.Release()

			barrier, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer barrier.Release()
			released := calls.Load() - before
			events, ok := after(log.of(uint32(pid)), tc.stmt)
			verdict.Store(true)
			var nextPID int32
			if err := barrier.QueryRow(ctx, "SELECT pg_catalog.pg_backend_pid()").Scan(&nextPID); err != nil {
				t.Fatal(err)
			}

			if !ok {
				t.Fatalf("premise: the statement under test is not among those backend %d ran", pid)
			}
			if released != 1 {
				t.Errorf("the configuration's own hook ran %d times for the one release, want once", released)
			}
			want := []string{ownHook}
			if tc.check {
				want = append(want, db.SessionState)
			}
			if !slices.Equal(events, want) {
				t.Errorf("after the statement, backend %d ran %q, want %q", pid, events, want)
			}
			switch {
			case tc.kept && nextPID != pid:
				t.Errorf("the next statement ran on backend %d, want %d, the connection the release kept", nextPID, pid)
			case !tc.kept && nextPID == pid:
				t.Errorf("the next statement ran on backend %d, the connection released; want it destroyed", nextPID)
			}
		})
	}

	t.Run("AC-58/Config leaves the release check out, so a pool opened from it checks once", func(t *testing.T) {
		// testdb.New opens its pool from a URL, whose configuration has no
		// AfterRelease hook of its own.
		if app.Config().AfterRelease != nil {
			t.Error("AppPool.Config returns an AfterRelease hook for a pool opened with none: the release check, " +
				"which OpenAppConfig would then add a second time")
		}
	})
}
