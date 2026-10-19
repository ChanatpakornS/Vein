package testdb

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// runChildEnv makes the test binary, run again by a test below, do what its
// value names instead of the test as usual.
const runChildEnv = "VEIN_TESTDB_RUN_CHILD"

// childLine is what a child prints of the run it started.
var childLine = regexp.MustCompile(`(?m)^child: database=(\S+) orgs=(\d+) migrations=(\d+) scratch=(\S+) role=(\S+)$`)

// startChild runs this test binary again as a run of its own, the next
// start of a go test run, running test with runChildEnv set to mode. env, as
// key=value, overrides the environment the child would get.
func startChild(t *testing.T, test, mode string, env ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^"+test+"$", "-test.count=1", "-test.v")
	set := map[string]bool{runEnv: true} // not this run's: the child starts one of its own
	for _, kv := range env {
		set[strings.SplitN(kv, "=", 2)[0]] = true
	}
	for _, kv := range os.Environ() {
		if !set[strings.SplitN(kv, "=", 2)[0]] {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	cmd.Env = append(cmd.Env, runChildEnv+"="+mode)
	return cmd
}

// Child modes that make a scratch database and role, print them, and then
// end without Run's finish: waiting to be killed, panicking in the test,
// panicking in a goroutine, so no cleanup runs, or waiting for the binary's
// -test.timeout.
const (
	childLingers         = "linger"
	childPanics          = "panic"
	childPanicsElsewhere = "panic-goroutine"
	childWaitsForTimeout = "timeout"
	childTimeout         = 15 * time.Second // the child's -test.timeout: long enough for it to start under load
)

// child does, in a child, what mode names: it uses the database and prints
// what it used; with any of the modes above it also makes a scratch database
// and role and then ends as the mode says.
func child(t *testing.T, mode string) {
	ctx := context.Background()
	pool := New(t)
	var database string
	var orgs int
	if err := pool.QueryRow(ctx, "SELECT current_database(), (SELECT count(*) FROM orgs)").Scan(&database, &orgs); err != nil {
		t.Fatal(err)
	}
	var migrations int
	if err := Admin(t).QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	scratch, role := "-", "-"
	leaves := mode == childLingers || mode == childPanics || mode == childPanicsElsewhere || mode == childWaitsForTimeout
	if leaves {
		if err := Scratch(t).QueryRow(ctx, "SELECT current_database()").Scan(&scratch); err != nil {
			t.Fatal(err)
		}
		role = ScratchName(t, "role")
		// CREATE ROLE takes no parameters; the name is letters, digits and '_'.
		if _, err := Admin(t).Exec(ctx, "CREATE ROLE "+ident(role)+" NOLOGIN"); err != nil {
			t.Fatal(err)
		}
	}
	fmt.Printf("child: database=%s orgs=%d migrations=%d scratch=%s role=%s\n", database, orgs, migrations, scratch, role)
	if leaves {
		// The test that started the child holds the run too before it lets
		// the child end, so no other start drops what it made before the
		// test has seen it. With no one on stdin, it reads EOF and goes on.
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n') // a line or EOF: either lets it go on
	}
	switch mode {
	case childLingers, childWaitsForTimeout:
		time.Sleep(2 * time.Minute) // killed, or timed out, long before
	case childPanics:
		panic("the child panics in its test") // the test's cleanups run, Run's finish does not
	case childPanicsElsewhere:
		go func() { panic("the child panics in a goroutine") }() // no cleanup runs
		time.Sleep(2 * time.Minute)
	}
}

// exists reports whether catalog, pg_database or pg_roles, has a row whose
// column is name.
func exists(t *testing.T, catalog, column, name string) bool {
	t.Helper()
	var found bool
	// The catalog and column are this file's constants.
	if err := current.Load().server.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM "+catalog+" WHERE "+column+" = $1)", name).Scan(&found); err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt(t *testing.T) {
	if mode := os.Getenv(runChildEnv); mode != "" {
		child(t, mode)
		return
	}
	ctx := context.Background()
	maintenance := strings.TrimPrefix(started(t).admin.Path, "/")

	t.Run("AC-76/the tests' pools are on the run's database, never the maintenance database", func(t *testing.T) {
		r := current.Load()
		for name, q := range map[string]Querier{"New": New(t), "Admin": Admin(t), "Scratch": Scratch(t)} {
			var database string
			if err := q.QueryRow(ctx, "SELECT current_database()").Scan(&database); err != nil {
				t.Fatal(err)
			}
			if database == maintenance {
				t.Errorf("%s is on the maintenance database %s", name, maintenance)
			}
			if name != "Scratch" && database != r.database {
				t.Errorf("%s is on %s, want the run's database %s", name, database, r.database)
			}
		}
		if !runDatabaseName.MatchString(r.database) || r.database != "vein_test_"+r.id {
			t.Errorf("the run's database is %q, want vein_test_ and the run's ID %s", r.database, r.id)
		}
	})

	t.Run("AC-76/the template is migrated, named for the migrations, and takes no connection", func(t *testing.T) {
		name := templatePrefix + db.MigrationsSum()[:12]
		var template, connect bool
		var collate, encoding string
		if err := current.Load().server.QueryRow(ctx, `SELECT datistemplate, datallowconn, datcollate, pg_encoding_to_char(encoding)
			FROM pg_database WHERE datname = $1`, name).Scan(&template, &connect, &collate, &encoding); err != nil {
			t.Fatalf("the template %s: %v", name, err)
		}
		if !template || connect || collate != "C" || encoding != "UTF8" {
			t.Errorf("%s: template %t, connections %t, collation %s, encoding %s; want a template taking no connection, C and UTF8",
				name, template, connect, collate, encoding)
		}
	})

	t.Run("AC-76/a run starts on a fresh copy of the template and drops it when it ends", func(t *testing.T) {
		out, err := startChild(t, "TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt", "fresh").CombinedOutput()
		if err != nil {
			t.Fatalf("the child run failed: %v\n%s", err, out)
		}
		m := childLine.FindStringSubmatch(string(out))
		if m == nil {
			t.Fatalf("the child printed no database:\n%s", out)
		}
		database, orgs, migrations := m[1], m[2], m[3]
		if !runDatabaseName.MatchString(database) || database == current.Load().database {
			t.Errorf("the child ran on %s, want a run database of its own", database)
		}
		if orgs != "0" {
			t.Errorf("the child's database started with %s organisations, want none", orgs)
		}
		if migrations != fmt.Sprint(len(db.Versions())) {
			t.Errorf("the child's database has %s migrations, want all %d", migrations, len(db.Versions()))
		}
		if exists(t, "pg_database", "datname", database) {
			t.Errorf("the child's database %s is still there after its run ended", database)
		}
	})
}

func TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart(t *testing.T) {
	const test = "TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart"
	if mode := os.Getenv(runChildEnv); mode != "" {
		child(t, mode)
		return
	}
	ctx := context.Background()
	// This run is live, and so is what it made: the next start keeps both.
	mine := Scratch(t)
	var myScratch string
	if err := mine.QueryRow(ctx, "SELECT current_database()").Scan(&myScratch); err != nil {
		t.Fatal(err)
	}

	left := endRun(t, test, childLingers)
	nextStart(t, test)
	t.Run("AC-76/the next start drops the killed run's database, scratch database and role", func(t *testing.T) {
		left.gone(t)
	})
	t.Run("AC-76/it keeps what a live run made", func(t *testing.T) {
		for _, name := range []string{current.Load().database, myScratch} {
			if !exists(t, "pg_database", "datname", name) {
				t.Errorf("the live run's database %s was dropped", name)
			}
		}
	})
}

// A run that panics or passes its -test.timeout skips Run's finish, as a
// killed one does; its process ends all the same, so the server ends the
// session that holds its lock, and the next start drops what it left.
func TestAC76WhatAPanickedOrTimedOutRunLeftIsDroppedAtTheNextStart(t *testing.T) {
	const test = "TestAC76WhatAPanickedOrTimedOutRunLeftIsDroppedAtTheNextStart"
	if mode := os.Getenv(runChildEnv); mode != "" {
		child(t, mode)
		return
	}
	started(t) // exists and endRun ask the server through this run
	for _, c := range []struct{ name, mode string }{
		{"a panic in the test", childPanics},
		{"a panic in a goroutine", childPanicsElsewhere},
		{"its -test.timeout", childWaitsForTimeout},
	} {
		t.Run("AC-76/the next start drops what a run ended by "+c.name+" left", func(t *testing.T) {
			left := endRun(t, test, c.mode)
			nextStart(t, test)
			left.gone(t)
		})
	}
}

// leftovers are what a child run that ended without Run's finish left.
type leftovers struct {
	database, scratch, role string
}

// gone fails the test if any of l is still there once waitLimit has passed.
// It waits, as the next start may skip the ended run while another binary's
// start, holding the run's lock alone, drops what it left.
func (l leftovers) gone(t *testing.T) {
	t.Helper()
	for _, name := range []string{l.database, l.scratch} {
		if !eventually(t, func() bool { return !exists(t, "pg_database", "datname", name) }) {
			t.Errorf("the database %s the ended run left is still there after %v", name, waitLimit)
		}
	}
	if !eventually(t, func() bool { return !exists(t, "pg_roles", "rolname", l.role) }) {
		t.Errorf("the role %s the ended run left is still there after %v", l.role, waitLimit)
	}
}

// eventually reports whether cond holds within waitLimit, asking every 20 ms.
func eventually(t *testing.T, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !cond() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
	return true
}

// childOutput collects what a child writes to stdout and stderr, and hands
// over its childLine once the child has written the whole line.
type childOutput struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	line chan []string // gets the child's line once; buffered
	sent bool
}

func (o *childOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.buf.Write(p)
	if !o.sent {
		whole := o.buf.Bytes()[:bytes.LastIndexByte(o.buf.Bytes(), '\n')+1]
		if m := childLine.FindStringSubmatch(string(whole)); m != nil {
			o.sent = true
			o.line <- m
		}
	}
	return len(p), nil
}

func (o *childOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

// liveChild is a child run a test started, which has said what it made.
type liveChild struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *childOutput
	ended chan error // gets Wait's error once the child ends
	left  leftovers
}

// launch starts a child run of test in mode, with env (see startChild) and
// the child's extra args, and returns once the child has said what it made.
// The test's cleanup kills the child, if it is still running, and waits for
// it.
func launch(t *testing.T, test, mode string, args []string, env ...string) *liveChild {
	t.Helper()
	cmd := startChild(t, test, mode, env...)
	cmd.Args = append(cmd.Args, args...)
	out := &childOutput{line: make(chan []string, 1)}
	cmd.Stdout, cmd.Stderr = out, out
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c := &liveChild{cmd: cmd, stdin: stdin, out: out, ended: make(chan error, 1)}
	go func() { c.ended <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill() // fails only if the child has ended already
		select {
		case err := <-c.ended:
			c.ended <- err // for anyone waiting after this
		case <-time.After(waitLimit):
			t.Errorf("the child did not end within %v of being killed", waitLimit)
		}
	})
	select {
	case m := <-out.line:
		c.left = leftovers{database: m[1], scratch: m[4], role: m[5]}
		return c
	case err := <-c.ended:
		c.ended <- err
		t.Fatalf("the child ended without saying what it made: %v\n%s", err, out)
	case <-time.After(waitLimit):
		t.Fatalf("the child did not say what it made within %v:\n%s", waitLimit, out)
	}
	return nil
}

// id is the child's run ID.
func (c *liveChild) id() string {
	return strings.TrimPrefix(c.left.database, "vein_test_")
}

// hold holds run id's lock, shared, as its binaries do, on a session of the
// test's own on this run's maintenance database, so no start drops what the
// run made while the test looks at it. It returns the session, which the
// caller ends to let the run go.
func hold(t *testing.T, id string) *pgx.Conn {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, current.Load().admin.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) }) // ending the session releases the lock
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock_shared($1, $2)", runLock, runKey(id)); err != nil {
		t.Fatal(err)
	}
	return conn
}

// heldByOthers reports whether a session other than conn's holds run id's
// lock.
func heldByOthers(t *testing.T, conn *pgx.Conn, id string) bool {
	t.Helper()
	held, err := runLockHeld(context.Background(), conn, id, conn.PgConn().PID())
	if err != nil {
		t.Fatal(err)
	}
	return held
}

// endRun starts a child run of test in mode, one of the modes that make a
// scratch database and role, and reads what it made. It kills a child that
// lingers and lets any other end itself. It holds the child's run until it
// has seen what the child left, and returns once no session holds the run's
// lock any more.
func endRun(t *testing.T, test, mode string) leftovers {
	t.Helper()
	ctx := context.Background()
	var args []string
	if mode == childWaitsForTimeout {
		args = append(args, "-test.timeout="+childTimeout.String())
	}
	c := launch(t, test, mode, args)
	l, id := c.left, c.id()
	conn := hold(t, id)
	if !heldByOthers(t, conn, id) {
		// It ended before the test held its run: another start may have
		// dropped what it left already.
		t.Fatalf("premise: the child in mode %s ended before the test held its run:\n%s", mode, c.out)
	}
	if mode == childLingers {
		if err := c.cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
	} else if _, err := io.WriteString(c.stdin, "go\n"); err != nil && mode != childWaitsForTimeout {
		t.Fatalf("let the child in mode %s go on: %v\n%s", mode, err, c.out)
	}
	// The child's -test.timeout clock runs from its start, so it may end it
	// before the test lets it go on, and the write above fail: what it left
	// stays held all the same, by the test's session.
	select {
	case err := <-c.ended:
		c.ended <- err
		if err == nil {
			t.Fatalf("premise: the child in mode %s ended without failing:\n%s", mode, c.out)
		}
	case <-time.After(childTimeout + waitLimit):
		t.Fatalf("the child in mode %s did not end within %v:\n%s", mode, childTimeout+waitLimit, c.out)
	}
	if mode == childWaitsForTimeout && !strings.Contains(c.out.String(), "panic: test timed out after "+childTimeout.String()) {
		t.Fatalf("premise: the child in mode %s ended other than by its -test.timeout:\n%s", mode, c.out)
	}
	premise := map[string][]string{"pg_database": {l.database, l.scratch}, "pg_roles": {l.role}}
	if mode == childPanics {
		// The test's cleanups ran, Scratch's drop among them; Run's finish did not.
		premise["pg_database"] = []string{l.database}
	}
	for catalog, names := range premise {
		column := map[string]string{"pg_database": "datname", "pg_roles": "rolname"}[catalog]
		for _, name := range names {
			if !exists(t, catalog, column, name) {
				t.Fatalf("premise: the child in mode %s left %s:\n%s", mode, name, c.out)
			}
		}
	}
	if err := conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	// The server ends the child's session and the test's, and so their
	// locks, once it sees their connections close.
	if !eventually(t, func() bool { return !lockHeld(t, id, 0) }) {
		t.Fatalf("the ended run's lock is still held after %v", waitLimit)
	}
	return l
}

// lockHeld reports whether a session other than backend except holds run
// id's lock; an except of 0 excepts none.
func lockHeld(t *testing.T, id string, except uint32) bool {
	t.Helper()
	held, err := runLockHeld(context.Background(), current.Load().server, id, except)
	if err != nil {
		t.Fatal(err)
	}
	return held
}

// nextStart starts another child run of test, with env (see startChild),
// which drops what ended runs left as it starts.
func nextStart(t *testing.T, test string, env ...string) {
	t.Helper()
	if out, err := startChild(t, test, "start", env...).CombinedOutput(); err != nil {
		t.Fatalf("the next run failed: %v\n%s", err, out)
	}
}

// Advisory locks are each database's own, but the databases and roles a run
// makes are the server's: a start on one maintenance database keeps what a
// live run on another made.
func TestAC76RunsOnDifferentMaintenanceDatabasesKeepWhatTheOtherMade(t *testing.T) {
	const test = "TestAC76RunsOnDifferentMaintenanceDatabasesKeepWhatTheOtherMade"
	if mode := os.Getenv(runChildEnv); mode != "" {
		child(t, mode)
		return
	}
	ctx := context.Background()
	r := started(t)
	var super bool
	if err := r.server.QueryRow(ctx, "SELECT rolsuper FROM pg_roles WHERE rolname = current_user").Scan(&super); err != nil {
		t.Fatal(err)
	}
	if !super {
		t.Skip("the admin role is not a superuser, so it may not connect to another maintenance database or drop what a run there made")
	}
	other := "postgres"
	if strings.TrimPrefix(r.admin.Path, "/") == other {
		other = "template1"
	}
	otherAdmin := "VEIN_TEST_ADMIN_URL=" + at(r.admin, other)

	var myScratch string
	if err := Scratch(t).QueryRow(ctx, "SELECT current_database()").Scan(&myScratch); err != nil {
		t.Fatal(err)
	}
	myRole := ScratchName(t, "role")
	t.Cleanup(func() { _, _ = r.server.Exec(context.Background(), "DROP ROLE IF EXISTS "+ident(myRole)) })
	if _, err := Admin(t).Exec(ctx, "CREATE ROLE "+ident(myRole)+" NOLOGIN"); err != nil {
		t.Fatal(err)
	}

	// A live run whose maintenance database is the other one.
	c := launch(t, test, childLingers, nil, otherAdmin)
	theirs := c.left
	t.Cleanup(func() {
		// Registered after launch's, so it runs first: kill, then drop.
		_ = c.cmd.Process.Kill() // fails only if the child has ended already
		err := <-c.ended
		c.ended <- err
		for _, name := range []string{theirs.database, theirs.scratch} {
			_, _ = r.server.Exec(context.Background(), "DROP DATABASE IF EXISTS "+ident(name)+" WITH (FORCE)")
		}
		_, _ = r.server.Exec(context.Background(), "DROP ROLE IF EXISTS "+ident(theirs.role))
	})

	t.Run("AC-76/a start on another maintenance database keeps this live run's database, scratch database and role", func(t *testing.T) {
		nextStart(t, test, otherAdmin)
		for _, name := range []string{r.database, myScratch} {
			if !exists(t, "pg_database", "datname", name) {
				t.Errorf("the live run's database %s was dropped", name)
			}
		}
		if !exists(t, "pg_roles", "rolname", myRole) {
			t.Errorf("the live run's role %s was dropped", myRole)
		}
	})
	t.Run("AC-76/a start keeps what a live run on another maintenance database made", func(t *testing.T) {
		nextStart(t, test)
		for _, name := range []string{theirs.database, theirs.scratch} {
			if !exists(t, "pg_database", "datname", name) {
				t.Errorf("the other live run's database %s was dropped", name)
			}
		}
		if !exists(t, "pg_roles", "rolname", theirs.role) {
			t.Errorf("the other live run's role %s was dropped", theirs.role)
		}
	})
}

// A run ID of 80000000 or more is a negative int32 key, which pg_locks shows
// as its unsigned value: a start still sees such a run's lock held, on
// another maintenance database too.
func TestAC76AStartSeesTheLockOfARunWhoseKeyIsNegative(t *testing.T) {
	ctx := context.Background()
	live := started(t)
	const id = "ffffffff"
	if runKey(id) != -1 {
		t.Fatalf("premise: run %s's key is %d, want -1", id, runKey(id))
	}
	other := "postgres"
	if strings.TrimPrefix(live.admin.Path, "/") == other {
		other = "template1"
	}
	connect := func(database string) *pgx.Conn {
		conn, err := pgx.Connect(ctx, at(live.admin, database))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close(context.Background()) }) // ending the session releases its locks
		return conn
	}
	holder := connect(other)
	if _, err := holder.Exec(ctx, "SELECT pg_advisory_lock_shared($1, $2)", runLock, runKey(id)); err != nil {
		t.Fatal(err)
	}
	lock := connect(strings.TrimPrefix(live.admin.Path, "/"))
	r := &run{admin: live.admin, app: live.app, template: live.template, server: live.server, lock: lock}

	t.Run("AC-76/pg_locks shows the run's lock held, by the session that holds it", func(t *testing.T) {
		if !lockHeld(t, id, 0) {
			t.Errorf("no session holds run %s's lock, want the test's", id)
		}
		if lockHeld(t, id, holder.PgConn().PID()) {
			t.Errorf("a session other than the test's holds run %s's lock", id)
		}
	})
	t.Run("AC-76/a start on another maintenance database does not take the run for ended", func(t *testing.T) {
		free, err := r.free(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if free {
			t.Errorf("run %s reads as ended while a session on %s holds its lock", id, other)
		}
	})
	t.Run("AC-76/once its lock is released, a start takes the run for ended", func(t *testing.T) {
		if _, err := holder.Exec(ctx, "SELECT pg_advisory_unlock_shared($1, $2)", runLock, runKey(id)); err != nil {
			t.Fatal(err)
		}
		free, err := r.free(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if !free {
			t.Fatalf("run %s reads as live once no session holds its lock", id)
		}
		if _, err := lock.Exec(ctx, "SELECT pg_advisory_unlock($1, $2)", runLock, runKey(id)); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAC76ScratchNamesCarryTheRunAndTheirKind(t *testing.T) {
	r := started(t)
	want := regexp.MustCompile(`^vein_scratch_` + r.id + `_role_[0-9a-f]{12}$`)
	a, b := ScratchName(t, "role"), ScratchName(t, "role")
	if !want.MatchString(a) || !want.MatchString(b) || a == b {
		t.Errorf("ScratchName gave %q and %q, want two names %s", a, b, want)
	}
	if m := runScratchName.FindStringSubmatch(a); m == nil || m[1] != r.id {
		t.Errorf("%q does not read back as run %s's", a, r.id)
	}
}

// Only the whole form ScratchName gives reads as a run's: a name that merely
// starts like one is someone else's, and the next start leaves it.
func TestAC76OnlyAWholeScratchNameReadsAsARuns(t *testing.T) {
	for name, want := range map[string]string{
		"vein_scratch_0123abcd_role_0123456789ab":          "0123abcd",
		"vein_scratch_0123abcd_db_0123456789ab":            "0123abcd",
		"vein_scratch_0123abcd_login_0123456789ab":         "0123abcd",
		"vein_scratch_0123abcd_abcdefghijkl_0123456789ab":  "0123abcd",
		"vein_scratch_0123abcd_":                           "",
		"vein_scratch_0123abcd_role":                       "",
		"vein_scratch_0123abcd_role_0123456789":            "",
		"vein_scratch_0123abcd_role_0123456789abc":         "",
		"vein_scratch_0123abcd_role_0123456789ab_mine":     "",
		"vein_scratch_0123abcd_Role_0123456789ab":          "",
		"vein_scratch_0123abcd_abcdefghijklm_0123456789ab": "",
		"vein_scratch_0123abcd__0123456789ab":              "",
		"vein_scratch_0123abcd_role_0123456789AB":          "",
		"vein_scratch_a8ff94f725d9":                        "",
		"x_vein_scratch_0123abcd_role_0123456789ab":        "",
	} {
		got := ""
		if m := runScratchName.FindStringSubmatch(name); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%q reads as run %q, want %q", name, got, want)
		}
	}
}

func TestAC76ATestOfAPackageThatDoesNotUseRunCannotReachTheDatabase(t *testing.T) {
	if os.Getenv(runChildEnv) == "unwrapped" {
		wrapped.Store(false)
		New(t) // fails this run of the test
		return
	}
	out, err := startChild(t, "TestAC76ATestOfAPackageThatDoesNotUseRunCannotReachTheDatabase", "unwrapped").CombinedOutput()
	if err == nil {
		t.Fatalf("New gave a pool to a test whose package does not use Run:\n%s", out)
	}
	if !strings.Contains(string(out), "func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }") {
		t.Errorf("New failed for another reason, want it to say how to use Run:\n%s", out)
	}
}

// The URLs keep their user, password and settings; only the database changes.
func TestAtReplacesOnlyTheDatabase(t *testing.T) {
	base, err := url.Parse("postgres://u:p%40ss@h:5/maint?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := at(base, "vein_test_0123abcd"), "postgres://u:p%40ss@h:5/vein_test_0123abcd?sslmode=disable"; got != want {
		t.Errorf("at = %s, want %s", got, want)
	}
}

// A start drops a run's databases only if the schema owner owns them, or a
// role named for the same run does; a database another role owns is not a
// run's, whatever its name.
func TestAC76AStartDropsOnlyTheDatabasesARunOwns(t *testing.T) {
	const test = "TestAC76AStartDropsOnlyTheDatabasesARunOwns"
	if mode := os.Getenv(runChildEnv); mode != "" {
		child(t, mode)
		return
	}
	ctx := context.Background()
	r := started(t)
	hex12 := func() string { return strings.TrimPrefix(ScratchName(t, "x"), "vein_scratch_"+r.id+"_x_") }
	id := hex12()[:8] // no run holds it: the tests of this run never claim one
	stranger := "vein_stranger_" + hex12()
	runsRole := "vein_scratch_" + id + "_role_" + hex12()
	strangers := []string{"vein_test_" + id, "vein_scratch_" + id + "_db_" + hex12()}
	runs := "vein_scratch_" + id + "_db_" + hex12()
	t.Cleanup(func() {
		for _, name := range append([]string{runs}, strangers...) {
			_, _ = r.server.Exec(context.Background(), "DROP DATABASE IF EXISTS "+ident(name)+" WITH (FORCE)")
		}
		for _, name := range []string{stranger, runsRole} {
			_, _ = r.server.Exec(context.Background(), "DROP ROLE IF EXISTS "+ident(name))
		}
	})
	// Held while the test makes them, so no other start drops them halfway.
	conn := hold(t, id)
	for _, name := range []string{stranger, runsRole} {
		if _, err := r.server.Exec(ctx, "CREATE ROLE "+ident(name)+" NOLOGIN"); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range strangers {
		if _, err := r.server.Exec(ctx, "CREATE DATABASE "+ident(name)+" OWNER "+ident(stranger)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.server.Exec(ctx, "CREATE DATABASE "+ident(runs)+" OWNER "+ident(runsRole)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock_shared($1, $2)", runLock, runKey(id)); err != nil {
		t.Fatal(err)
	}

	// Any start from here on, this one or another binary's, may drop the
	// run's; none may drop the stranger's.
	nextStart(t, test)
	t.Run("AC-76/a start keeps a database named for a run that another role owns", func(t *testing.T) {
		for _, name := range strangers {
			if !exists(t, "pg_database", "datname", name) {
				t.Errorf("the database %s, owned by %s, was dropped", name, stranger)
			}
		}
	})
	t.Run("AC-76/a start drops an ended run's database that the run's own role owns, and the role", func(t *testing.T) {
		// Waited for: another binary's start may drop them while the next
		// start skips the run it holds alone.
		if !eventually(t, func() bool { return !exists(t, "pg_database", "datname", runs) }) {
			t.Errorf("the database %s, owned by the ended run's role %s, is still there after %v", runs, runsRole, waitLimit)
		}
		if !eventually(t, func() bool { return !exists(t, "pg_roles", "rolname", runsRole) }) {
			t.Errorf("the ended run's role %s is still there after %v", runsRole, waitLimit)
		}
	})
}

// A start whose session holding the run's lock is lost fails before it
// makes the run's database: the next start would take the run for ended.
func TestAC76AStartThatLosesItsLockSessionFails(t *testing.T) {
	ctx := context.Background()
	live := started(t)
	lock, err := pgx.Connect(ctx, live.admin.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Close(context.Background()) })
	r := &run{admin: live.admin, app: live.app, template: live.template, server: live.server, lock: lock}
	if err := r.claim(ctx); err != nil {
		t.Fatal(err)
	}
	pid := lock.PgConn().PID()
	var signalled bool
	if err := live.server.QueryRow(ctx, "SELECT pg_terminate_backend($1)", pid).Scan(&signalled); err != nil {
		t.Fatal(err)
	}
	if !signalled {
		t.Fatalf("premise: pg_terminate_backend(%d) found no backend to end", pid)
	}
	// It only signals the backend: wait until it has ended.
	if !eventually(t, func() bool {
		var alive bool
		if err := live.server.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE pid = $1)", pid).Scan(&alive); err != nil {
			t.Fatal(err)
		}
		return !alive
	}) {
		t.Fatalf("premise: the lock session's backend %d is still there %v after it was ended", pid, waitLimit)
	}
	if err := r.dropLeftovers(ctx); err == nil || !strings.Contains(err.Error(), "lock was lost") {
		t.Errorf("dropLeftovers after the lock session ended = %v, want it to fail as the lock was lost", err)
	}
}
