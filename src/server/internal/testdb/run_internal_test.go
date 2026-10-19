package testdb

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// runChildEnv makes the test binary, run again by a test below, do what its
// value names instead of the test as usual.
const runChildEnv = "VEIN_TESTDB_RUN_CHILD"

// childLine is what a child prints of the run it started.
var childLine = regexp.MustCompile(`(?m)^child: database=(\S+) orgs=(\d+) migrations=(\d+) scratch=(\S+) role=(\S+)$`)

// startChild runs this test binary again as a run of its own, the next
// start of a go test run, running test with runChildEnv set to mode.
func startChild(t *testing.T, test, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^"+test+"$", "-test.count=1", "-test.v")
	for _, kv := range os.Environ() {
		// Not this run's: the child starts one of its own.
		if !strings.HasPrefix(kv, runEnv+"=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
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
	childTimeout         = 8 * time.Second // the child's -test.timeout: long enough for it to start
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

// gone fails the test if any of l is still there.
func (l leftovers) gone(t *testing.T) {
	t.Helper()
	for _, name := range []string{l.database, l.scratch} {
		if exists(t, "pg_database", "datname", name) {
			t.Errorf("the database %s the ended run left is still there", name)
		}
	}
	if exists(t, "pg_roles", "rolname", l.role) {
		t.Errorf("the role %s the ended run left is still there", l.role)
	}
}

// endRun starts a child run of test in mode, one of the modes that make a
// scratch database and role, and reads what it made. It kills a child that
// lingers and waits for any other to end itself. It returns once the server
// has ended the child's session, and so released the run's lock.
func endRun(t *testing.T, test, mode string) leftovers {
	t.Helper()
	ctx := context.Background()
	cmd := startChild(t, test, mode)
	if mode == childWaitsForTimeout {
		cmd.Args = append(cmd.Args, "-test.timeout="+childTimeout.String())
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() }) // if the test fails before the child ends
	lines := make(chan []string, 1)
	go func() {
		scan := bufio.NewScanner(stdout)
		for scan.Scan() {
			if m := childLine.FindStringSubmatch(scan.Text()); m != nil {
				lines <- m
				_, _ = io.Copy(io.Discard, stdout) // so the child never blocks on its output; Wait ends the copy
				return
			}
		}
		close(lines)
	}()
	var m []string
	select {
	case m = <-lines:
	case <-time.After(waitLimit):
		t.Fatalf("the child did not say what it made within %v", waitLimit)
	}
	if m == nil {
		t.Fatal("the child ended without saying what it made")
	}
	l := leftovers{database: m[1], scratch: m[4], role: m[5]}
	if mode == childLingers {
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		if err == nil {
			t.Fatalf("premise: the child in mode %s ended without failing", mode)
		}
	case <-time.After(childTimeout + waitLimit):
		t.Fatalf("the child in mode %s did not end within %v", mode, childTimeout+waitLimit)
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
				t.Fatalf("premise: the child in mode %s left %s", mode, name)
			}
		}
	}
	// The server ends the child's session, and so its lock, once it sees the
	// connection close.
	id := strings.TrimPrefix(l.database, "vein_test_")
	deadline := time.Now().Add(waitLimit)
	for {
		var held bool
		if err := current.Load().server.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory'
			AND classid::int8 = $1 AND objid::int8 = $2 AND objsubid = 2)`,
			int64(uint32(runLock)), int64(uint32(runKey(id)))).Scan(&held); err != nil {
			t.Fatal(err)
		}
		if !held {
			return l
		}
		if time.Now().After(deadline) {
			t.Fatalf("the ended run's lock is still held after %v", waitLimit)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// nextStart starts another child run of test, which drops what ended runs
// left as it starts.
func nextStart(t *testing.T, test string) {
	t.Helper()
	if out, err := startChild(t, test, "start").CombinedOutput(); err != nil {
		t.Fatalf("the next run failed: %v\n%s", err, out)
	}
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
