package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// runChildEnv makes the test binary, run again by a test below, do what its
// value names instead of the test as usual.
const runChildEnv = "VEIN_TESTDB_RUN_CHILD"

// childLine is what a child prints of the run it started.
var childLine = regexp.MustCompile(`(?m)^child: database=(\S+) orgs=(\d+) migrations=(\d+)$`)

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

// child uses the database, in a child, and prints what it used.
func child(t *testing.T) {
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
	fmt.Printf("child: database=%s orgs=%d migrations=%d\n", database, orgs, migrations)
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
	if os.Getenv(runChildEnv) == "fresh" {
		child(t)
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
