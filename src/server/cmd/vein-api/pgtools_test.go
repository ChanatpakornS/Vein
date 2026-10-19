package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// requirePGToolsEnv, set to 1, makes a test that needs PostgreSQL's client
// programs fail rather than skip without them. CI sets it (Plan 6, Task 6).
const requirePGToolsEnv = "VEIN_TEST_REQUIRE_PG_TOOLS"

// toolVersion finds the major version in a client program's --version line,
// such as "pg_dump (PostgreSQL) 17.6 (Ubuntu 17.6-1.pgdg24.04+1)".
var toolVersion = regexp.MustCompile(`\(PostgreSQL\) ([0-9]+)`)

// pgTool returns the path of PostgreSQL's client program name, such as psql
// or pg_dump, from the directory VEIN_PG_BIN names or else from PATH, if its
// major version is at least the server's, as pg_dump needs. Without one, it
// skips the test, or fails it when VEIN_TEST_REQUIRE_PG_TOOLS is 1.
func pgTool(t *testing.T, admin *pgxpool.Pool, name string) string {
	t.Helper()
	missing := func(why string) {
		t.Helper()
		if os.Getenv(requirePGToolsEnv) == "1" {
			t.Fatalf("%s: %s, and %s=1", name, why, requirePGToolsEnv)
		}
		t.Skipf("%s: %s; set VEIN_PG_BIN or install PostgreSQL's client programs", name, why)
	}
	path := name
	if dir := os.Getenv("VEIN_PG_BIN"); dir != "" {
		path = filepath.Join(dir, name)
	}
	path, err := exec.LookPath(path)
	if err != nil {
		missing("not found")
	}
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		missing("--version failed: " + err.Error())
	}
	m := toolVersion.FindSubmatch(out)
	if m == nil {
		missing("cannot read the version in " + strconv.Quote(string(out)))
	}
	major, _ := strconv.Atoi(string(m[1])) // the pattern matched digits only
	var server int
	if err := admin.QueryRow(context.Background(), "SELECT current_setting('server_version_num')::int / 10000").Scan(&server); err != nil {
		t.Fatal(err)
	}
	if major < server {
		missing("version " + string(m[1]) + " is older than the server's " + strconv.Itoa(server))
	}
	return path
}

// rolesScript is src/deploy/sql/roles.sql, from this package's directory.
const rolesScript = "../../../deploy/sql/roles.sql"

// production is a server set up as production is: a scratch admin with
// only CREATEROLE and CREATEDB, as a managed server's admin user is, which
// runs roles.sql, and the owner that roles.sql creates, who is no
// superuser.
type production struct {
	psql                 string
	server               *url.URL // the test server, with no user or database
	admin, adminPassword string
	owner, ownerPassword string
	appPassword          string // vein_app's, from VEIN_TEST_APP_URL
}

// newProduction creates the scratch admin and picks the owner's name, and
// drops both when the test ends, after every database made with it.
func newProduction(t *testing.T, admin *pgxpool.Pool, app *db.AppPool) *production {
	t.Helper()
	p := &production{psql: pgTool(t, admin, "psql"), server: parseURL(t, admin.Config().ConnString())}
	p.server.User, p.server.Path = nil, ""
	p.admin, p.adminPassword = scratchRole(t, admin, "admin", "NOSUPERUSER CREATEROLE CREATEDB")
	p.owner, p.ownerPassword = freshName(t, "owner")
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{p.owner}.Sanitize()); err != nil {
			t.Errorf("drop scratch role %s: %v", p.owner, err)
		}
	})
	p.appPassword, _ = parseURL(t, app.Config().ConnString()).User.Password()
	return p
}

// roles runs roles.sql as the admin for database, with env added to the
// environment, and returns psql's output. The admin's password goes in
// PGPASSWORD, not psql's command line, and the passwords roles.sql reads
// come from env only, never from the shell that runs the tests.
func (p *production) roles(database string, env ...string) (string, error) {
	u := *p.server
	u.User, u.Path = url.User(p.admin), "/postgres"
	cmd := exec.Command(p.psql, u.String(), "-X", "-q", "-v", "ON_ERROR_STOP=1",
		"-v", "owner="+p.owner, "-v", "database="+database, "-f", rolesScript)
	for _, kv := range os.Environ() {
		switch strings.SplitN(kv, "=", 2)[0] {
		case "VEIN_OWNER_PASSWORD", "VEIN_APP_PASSWORD", "PGPASSWORD":
		default:
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(append(cmd.Env, "PGPASSWORD="+p.adminPassword), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// passwords is the environment roles.sql takes the passwords from.
func (p *production) passwords() []string {
	return []string{"VEIN_OWNER_PASSWORD=" + p.ownerPassword, "VEIN_APP_PASSWORD=" + p.appPassword}
}

// database makes a new database with roles.sql, owned by the owner, and
// drops it when the test ends. It returns its name.
func (p *production) database(t *testing.T, admin *pgxpool.Pool) string {
	t.Helper()
	name, _ := freshName(t, "db")
	dropDatabase(t, admin, name)
	if out, err := p.roles(name, p.passwords()...); err != nil {
		t.Fatalf("roles.sql: %v\n%s", err, out)
	}
	return name
}

// ownerURL is the owner's URL for database.
func (p *production) ownerURL(database string) string {
	u := *p.server
	u.User, u.Path = url.UserPassword(p.owner, p.ownerPassword), "/"+database
	return u.String()
}

// appURL is vein_app's URL for database.
func (p *production) appURL(database string) string {
	u := *p.server
	u.User, u.Path = url.UserPassword("vein_app", p.appPassword), "/"+database
	return u.String()
}

// freshName returns a fresh scratch name of kind (testdb.ScratchName), and a
// random password.
func freshName(t *testing.T, kind string) (name, password string) {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return testdb.ScratchName(t, kind), hex.EncodeToString(b)
}

// scratchRole creates, as admin, a login role with a name from freshName
// and the attributes attrs, such as "CREATEROLE CREATEDB", and drops it when
// the test ends, after the cleanups registered later. It returns the name
// and the password.
func scratchRole(t *testing.T, admin *pgxpool.Pool, kind, attrs string) (name, password string) {
	t.Helper()
	name, password = freshName(t, kind)
	// CREATE ROLE takes no parameters; the name and password are hex.
	if _, err := admin.Exec(context.Background(),
		"CREATE ROLE "+pgx.Identifier{name}.Sanitize()+" LOGIN "+attrs+" PASSWORD '"+password+"'"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{name}.Sanitize()); err != nil {
			t.Errorf("drop scratch role %s: %v", name, err)
		}
	})
	return name, password
}
