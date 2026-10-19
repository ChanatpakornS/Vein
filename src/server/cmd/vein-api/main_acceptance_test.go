package main

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// mainChildEnv, set to 1, makes the test binary run main instead of the
// tests, with the arguments and environment the test gives it.
const mainChildEnv = "VEIN_API_TEST_MAIN_CHILD"

// Shutting down cleanly means a request the server is already handling is
// answered before serve returns. The request is kept in flight by holding
// back its /healthz ping on the way to the database until shutdown has begun.
//
// The gate holds back only the ping. The pool also sends queries of its own
// in the background, such as the check it runs on each connection released
// to it, which may still be running from the ping OpenApp makes; holding one
// of those back would report the request in flight before it reached the
// server.
func TestServeAnswersARequestInFlightBeforeItReturns(t *testing.T) {
	appURL := parseURL(t, testdb.New(t).Config().ConnString())
	gate := newDBGate(t, appURL.Host, pingQuery)
	viaGate := *appURL
	viaGate.Host = gate.addr()
	// The gate reads what the pool sends, which TLS would hide.
	q := viaGate.Query()
	q.Set("sslmode", "disable")
	viaGate.RawQuery = q.Encode()
	addr, stop, done := startServe(t, envOf(map[string]string{
		"VEIN_DATABASE_URL": viaGate.String(),
		"VEIN_ADDR":         "127.0.0.1:0",
	}))

	client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	answered := make(chan answer, 1)
	gate.hold()
	go func() { answered <- get(client, "http://"+addr+"/healthz") }()

	// The handler's ping has reached the database connection, so the request
	// is in flight. The handler gives its ping 2 seconds, so everything up to
	// the release below must take less than that.
	var heldAt time.Time
	select {
	case <-gate.heldc():
		heldAt = time.Now()
	case a := <-answered:
		t.Fatalf("GET /healthz was answered (%d %q, error %v) before its ping reached the database", a.status, a.body, a.err)
	case <-time.After(waitLimit):
		t.Fatalf("GET /healthz did not reach the database within %v", waitLimit)
	}

	stop()
	waitUntilRefused(t, addr) // shutdown has begun: the listener is closed
	select {
	case err := <-done:
		t.Fatalf("serve returned %v while a request was in flight, want it to wait for the request", err)
	default:
	}
	gate.release()
	heldFor := time.Since(heldAt)

	select {
	case a := <-answered:
		if a.err != nil || a.status != http.StatusOK || a.body != `{"status":"ok"}` {
			t.Errorf("the request in flight got %d %q (error %v), want 200 {\"status\":\"ok\"} (its ping was held %v of the 2s the handler gives it)", a.status, a.body, a.err, heldFor)
		}
	case <-time.After(waitLimit):
		t.Fatalf("the request in flight was not answered within %v of the release", waitLimit)
	}
	if err := waitServe(t, done); err != nil {
		t.Errorf("serve after the request in flight was answered = %v, want nil", err)
	}
}

// Serving refuses a role row-level security cannot restrict, and a database
// not migrated yet, before it binds VEIN_ADDR. Given an address already in
// use, it reports the refusal, not the address.
func TestServeRefusesTheConnectionBeforeItBindsTheAddress(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	scratch := scratchDatabase(t, admin)
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() }) // it only held the port
	tests := []struct {
		name string
		url  string
		want error
	}{
		{"the schema owner, a superuser", admin.Config().ConnString(), db.ErrRoleBypassesRLS},
		{"the app role on a database not migrated yet", withDatabase(t, app.Config().ConnString(), scratch), db.ErrNotMigrated},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := serveRefused(t, envOf(map[string]string{"VEIN_DATABASE_URL": tc.url, "VEIN_ADDR": taken.Addr().String()}))
			if errors.Is(err, syscall.EADDRINUSE) {
				t.Fatalf("serve = %v: it bound VEIN_ADDR before it checked the connection", err)
			}
			if !errors.Is(err, tc.want) {
				t.Errorf("serve = %v, want %v", err, tc.want)
			}
		})
	}
}

// The vein-api process serves the app role from VEIN_DATABASE_URL on
// VEIN_ADDR until SIGTERM or SIGINT, and then exits with status 0.
func TestTheProcessServesUntilASignalThenExitsZero(t *testing.T) {
	appURL := testdb.New(t).Config().ConnString()
	for _, tc := range signals {
		t.Run(tc.name, func(t *testing.T) {
			c := startServingProcess(t, appURL)
			if err := c.cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			select {
			case <-c.exited:
				if c.waitErr != nil {
					t.Errorf("vein-api after %s ended with %v (stderr %q), want exit status 0", tc.name, c.waitErr, c.stderr.String())
				}
			case <-time.After(waitLimit):
				t.Fatalf("vein-api did not exit within %v of %s", waitLimit, tc.name)
			}
		})
	}
}

// The vein-api migrate process applies every migration as the schema owner
// from VEIN_MIGRATE_URL, and then exits with status 0.
func TestTheMigrateProcessMigratesAsTheSchemaOwnerThenExitsZero(t *testing.T) {
	admin := testdb.Admin(t)
	scratch := scratchDatabase(t, admin)
	ownerURL := withDatabase(t, admin.Config().ConnString(), scratch)

	c := startMainChild(t, []string{"migrate"}, map[string]string{"VEIN_MIGRATE_URL": ownerURL})
	select {
	case <-c.exited:
	case <-time.After(waitLimit):
		t.Fatalf("vein-api migrate did not exit within %v", waitLimit)
	}
	if c.waitErr != nil {
		t.Fatalf("vein-api migrate ended with %v (stderr %q), want exit status 0", c.waitErr, c.stderr.String())
	}

	owner, err := db.Open(t.Context(), ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	want := db.Versions() // the binary's own list; the shared test database's may hold another package's scratch version
	if got := appliedVersions(t, owner); len(got) == 0 || !slices.Equal(got, want) {
		t.Errorf("migrations applied = %q, want %q", got, want)
	}
}

// The vein-api process exits with status 1, and prints the reason on stderr
// without the connection URL, when it refuses its arguments or its database.
func TestTheProcessExitsOneWithTheReasonOnStderrWhenItRefuses(t *testing.T) {
	ownerURL := testdb.Admin(t).Config().ConnString()
	tests := []struct {
		name string
		args []string
		vars map[string]string
		want string
	}{
		{"an unknown command", []string{"bogus"}, nil, "vein-api: argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves\n"},
		{"an argument after migrate", []string{"migrate", "now"}, nil, "vein-api: migrate: argument 2 is unexpected; migrate takes no arguments\n"},
		{"VEIN-015/a connection URL pasted as the command", []string{"postgres://vein:s3cret@db.example/vein"}, nil, "vein-api: argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves\n"},
		{"VEIN-015/a connection URL pasted after migrate", []string{"migrate", "postgresql://vein:s3cret@db.example/vein"}, nil, "vein-api: migrate: argument 2 is unexpected; migrate takes no arguments\n"},
		{"VEIN-015/a user and password without a scheme", []string{"vein:s3cret@db.example"}, nil, "vein-api: argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves\n"},
		{"serving with no VEIN_DATABASE_URL", nil, nil, "vein-api: VEIN_DATABASE_URL is required\n"},
		{"migrating with no VEIN_MIGRATE_URL", []string{"migrate"}, nil, "vein-api: VEIN_MIGRATE_URL is required\n"},
		{"serving as the schema owner", nil, map[string]string{"VEIN_DATABASE_URL": ownerURL, "VEIN_ADDR": "127.0.0.1:0"}, "database role bypasses row-level security\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := startMainChild(t, tc.args, tc.vars)
			select {
			case <-c.exited:
			case <-time.After(waitLimit):
				t.Fatalf("vein-api %q did not exit within %v", tc.args, waitLimit)
			}
			var exitErr *exec.ExitError
			if !errors.As(c.waitErr, &exitErr) || exitErr.ExitCode() != 1 {
				t.Errorf("vein-api %q ended with %v, want exit status 1", tc.args, c.waitErr)
			}
			stderr := c.stderr.String()
			if !strings.HasPrefix(stderr, "vein-api: ") || !strings.HasSuffix(stderr, tc.want) {
				t.Errorf("vein-api %q printed %q on stderr, want a line ending %q", tc.args, stderr, tc.want)
			}
			if strings.Contains(stderr, "postgres://") || strings.Contains(stderr, "s3cret") {
				t.Errorf("vein-api %q printed a connection URL on stderr: %q", tc.args, stderr)
			}
		})
	}
}

// child is a run of main in a child process.
type child struct {
	cmd     *exec.Cmd
	stderr  *bytes.Buffer // read only once exited is closed
	exited  chan struct{}
	waitErr error // set before exited is closed
}

// startMainChild starts the test binary as a child that runs main with args,
// with this process's environment less every VEIN_ variable, plus
// VEIN_SWEEP_INTERVAL=0, VEIN_NOTIFY_INTERVAL=0, VEIN_ANONYMISE_INTERVAL=0
// and vars. The child is killed when the test ends, if it still runs.
func startMainChild(t *testing.T, args []string, vars map[string]string) *child {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "VEIN_") {
			env = append(env, kv)
		}
	}
	// As envOf does, the child does not sweep, notify or anonymise in the
	// shared database unless vars turns one on.
	env = append(env, "VEIN_SWEEP_INTERVAL=0", "VEIN_NOTIFY_INTERVAL=0", "VEIN_ANONYMISE_INTERVAL=0")
	for k, v := range vars {
		env = append(env, k+"="+v)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(env, mainChildEnv+"=1")
	c := &child{cmd: cmd, stderr: new(bytes.Buffer), exited: make(chan struct{})}
	cmd.Stderr = c.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		c.waitErr = cmd.Wait()
		close(c.exited)
	}()
	t.Cleanup(func() {
		// Ends the child if the test failed while it ran; after it exited,
		// Kill only reports that.
		_ = cmd.Process.Kill()
		<-c.exited
	})
	return c
}

// startServingProcess starts vein-api serving as the app role from appURL
// on a free local port, and returns it once GET /healthz answers 200
// {"status":"ok"}. It picks another port if another process took the first
// before the child bound it.
func startServingProcess(t *testing.T, appURL string) *child {
	t.Helper()
	for attempt := 1; ; attempt++ {
		addr := freeAddr(t)
		c := startMainChild(t, nil, map[string]string{"VEIN_DATABASE_URL": appURL, "VEIN_ADDR": addr})
		if waitServing(t, c, addr) {
			return c
		}
		if attempt == 3 || !strings.Contains(c.stderr.String(), "address already in use") {
			t.Fatalf("vein-api exited (%v, stderr %q) before it answered on %s", c.waitErr, c.stderr.String(), addr)
		}
		t.Logf("another process took %s before vein-api bound it; trying another port", addr)
	}
}

// waitServing polls GET /healthz on addr until c answers, and reports true,
// or until c exits, and reports false. It fails the test if the answer is not
// 200 {"status":"ok"}, or if neither happens within waitLimit.
func waitServing(t *testing.T, c *child, addr string) bool {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	deadline := time.After(waitLimit)
	for {
		a := get(client, "http://"+addr+"/healthz")
		// get gives no status when the request got no response.
		if a.status != 0 {
			if a.err != nil || a.status != http.StatusOK || a.body != `{"status":"ok"}` {
				t.Fatalf("GET /healthz from vein-api = %d %q (error %v), want 200 {\"status\":\"ok\"}", a.status, a.body, a.err)
			}
			return true
		}
		select {
		case <-c.exited:
			return false
		case <-deadline:
			t.Fatalf("vein-api did not answer on %s within %v (last error %v)", addr, waitLimit, a.err)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// freeAddr returns a local address with a port no process listens on now.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

// waitUntilRefused returns once addr refuses connections, as it does once
// serve has closed its listener. It fails the test after waitLimit.
func waitUntilRefused(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if errors.Is(err, syscall.ECONNREFUSED) {
			return
		}
		// A probe that reaches the listener as it closes is reset, or its
		// SYN dropped; the next one is refused.
		if err == nil {
			_ = conn.Close() // the connection only probed the listener
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s still did not refuse connections %v after serve's context ended (last dial: %v)", addr, waitLimit, err)
		}
		time.Sleep(time.Millisecond)
	}
}

// pingQuery is the message pgx sends the database to ping it: a simple
// Query message, 'Q' and its length 12, which counts itself, then the query
// "-- ping" ending in a zero byte.
var pingQuery = append([]byte{'Q', 0, 0, 0, 12}, "-- ping\x00"...)

// dbGate is a TCP proxy to the database that can hold back a message a client
// sends, to keep a query in flight for as long as a test needs.
type dbGate struct {
	ln     net.Listener
	target string
	msg    []byte // the message the gate holds back while it holds
	wg     sync.WaitGroup

	mu       sync.Mutex
	closed   bool
	conns    []net.Conn
	holding  bool
	held     chan struct{} // closed once bytes are held
	released chan struct{} // closed to let held bytes through
}

// newDBGate starts a dbGate to target that can hold back msg, which forwards
// everything until hold is called. It stops when the test ends.
func newDBGate(t *testing.T, target string, msg []byte) *dbGate {
	t.Helper()
	if len(msg) == 0 {
		t.Fatal("newDBGate: no message to hold back")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g := &dbGate{ln: ln, target: target, msg: msg, held: make(chan struct{}), released: make(chan struct{})}
	g.wg.Add(1)
	go g.accept()
	t.Cleanup(func() {
		_ = ln.Close() // ends accept
		g.mu.Lock()
		g.closed = true
		if g.holding {
			close(g.released)
			g.holding = false
		}
		for _, c := range g.conns {
			_ = c.Close() // ends the copies; their errors say nothing
		}
		g.mu.Unlock()
		g.wg.Wait()
	})
	return g
}

func (g *dbGate) addr() string { return g.ln.Addr().String() }

// hold makes the gate hold back, from now on, the bytes that complete its
// message on a client's connection, and so everything that client sends
// after them. It forwards all else.
func (g *dbGate) hold() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.holding = true
	g.held = make(chan struct{})
	g.released = make(chan struct{})
}

// heldc returns a channel closed once the gate holds bytes back.
func (g *dbGate) heldc() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.held
}

// release lets the bytes held back through, and forwards everything again.
func (g *dbGate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.holding {
		close(g.released)
		g.holding = false
	}
}

func (g *dbGate) accept() {
	defer g.wg.Done()
	for {
		c, err := g.ln.Accept()
		if err != nil {
			return // the listener was closed
		}
		s, err := net.DialTimeout("tcp", g.target, waitLimit)
		if err != nil {
			_ = c.Close() // the client sees the failure as a closed connection
			continue
		}
		g.mu.Lock()
		if g.closed {
			g.mu.Unlock()
			_ = c.Close()
			_ = s.Close()
			return
		}
		g.conns = append(g.conns, c, s)
		g.wg.Add(2)
		g.mu.Unlock()
		go g.forward(s, c)
		go func() {
			defer g.wg.Done()
			_, _ = io.Copy(c, s) // ends when either side closes
			_ = c.Close()
			_ = s.Close()
		}()
	}
}

// forward copies what the client src sends to the server dst, holding back
// the bytes that complete the message the gate holds, while it holds.
func (g *dbGate) forward(dst, src net.Conn) {
	defer g.wg.Done()
	defer func() {
		_ = dst.Close()
		_ = src.Close()
	}()
	buf := make([]byte, 32<<10)
	// tail is the last bytes src sent, one fewer than the message has: enough
	// to find a message split across reads, too few to hold a whole one that
	// went through already.
	var tail []byte
	for {
		n, err := src.Read(buf)
		if n > 0 {
			seen := append(slices.Clone(tail), buf[:n]...)
			g.wait(seen)
			if _, err := dst.Write(buf[:n]); err != nil {
				return
			}
			tail = slices.Clone(seen[len(seen)-min(len(seen), len(g.msg)-1):])
		}
		if err != nil {
			return
		}
	}
}

// wait returns at once unless the gate holds and seen, the end of what a
// client sent, completes its message; then it reports the hold and returns
// once the gate releases.
func (g *dbGate) wait(seen []byte) {
	g.mu.Lock()
	if !g.holding || !bytes.Contains(seen, g.msg) {
		g.mu.Unlock()
		return
	}
	select {
	case <-g.held:
	default:
		close(g.held)
	}
	released := g.released
	g.mu.Unlock()
	<-released
}
