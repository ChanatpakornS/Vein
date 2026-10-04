package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// waitLimit bounds every wait in these tests: for serve to listen or to
// return, and for a child process to print or to end.
const waitLimit = 30 * time.Second

// runLimit bounds a call of run that must return on its own, because it is
// refused or its database URL must fail. If the command serves instead, the
// test fails after runLimit rather than hanging until the go test timeout.
const runLimit = 15 * time.Second

// giveUpLimit bounds how long serveOn may take to give up on a request that
// outlasts the 50ms timeout it is given: far longer than that timeout, and
// far shorter than shutdownTimeout, so serveOn cannot pass by waiting for
// shutdownTimeout instead of the timeout it was given.
const giveUpLimit = 5 * time.Second

// signalChildEnv, set to a mode signalChild knows, makes the test binary run
// signalChild in that mode instead of the tests.
const signalChildEnv = "VEIN_API_TEST_SIGNAL_CHILD"

// The modes of signalChild.
const (
	// childAwaitsASignal takes the first signal through notifyContext.
	childAwaitsASignal = "await-signal"
	// childStopsAtOnce calls notifyContext's stop before any signal.
	childStopsAtOnce = "stop"
)

// scratchName matches the names scratchDatabase gives:
// vein_scratch_<unix seconds>_<12 hex digits>. internal/db names its own
// scratch databases vein_scratch_<12 hex digits>, which never match.
var scratchName = regexp.MustCompile(`^vein_scratch_([0-9]+)_[0-9a-f]{12}$`)

// scratchMaxAge is the age past which a scratch database counts as left
// behind by a run killed before its cleanup.
const scratchMaxAge = time.Hour

func TestMain(m *testing.M) {
	if mode := os.Getenv(signalChildEnv); mode != "" {
		os.Exit(signalChild(mode))
	}
	if os.Getenv(mainChildEnv) == "1" {
		// main exits 1 itself on an error.
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRunRefusesUnknownCommandsAndExtraArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"an unknown command", []string{"bogus"}, `unknown command "bogus"`},
		{"serve spelled out, which serving takes no argument for", []string{"serve"}, `unknown command "serve"`},
		{"a flag, which serving takes none of", []string{"--addr=:9090"}, `unknown command "--addr=:9090"`},
		{"an empty argument", []string{""}, `unknown command ""`},
		{"migrate in another case", []string{"Migrate"}, `unknown command "Migrate"`},
		{"an argument after migrate", []string{"migrate", "now"}, `unexpected argument "now" after migrate`},
		{"several arguments after migrate", []string{"migrate", "up", "--all"}, `unexpected argument "up" after migrate`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// A refused command reads no setting, so it never connects.
			err := runBounded(t, tc.args, noEnv(t))
			if err == nil || err.Error() != tc.want {
				t.Errorf("run(%q) = %v, want the error %q", tc.args, err, tc.want)
			}
		})
	}
}

func TestRunRequiresTheConnectionVariableOfItsCommand(t *testing.T) {
	// Each command is also given the other command's variable, so it passes
	// only if it reads its own and never falls back to the other. The URL
	// would fail to connect, with another error, if it were used.
	const unused = "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=2"
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"serve with no variables", nil, nil, "VEIN_DATABASE_URL is required"},
		{"serve given only the migrate URL", nil, map[string]string{"VEIN_MIGRATE_URL": unused}, "VEIN_DATABASE_URL is required"},
		{"migrate with no variables", []string{"migrate"}, nil, "VEIN_MIGRATE_URL is required"},
		{"migrate given only the app URL", []string{"migrate"}, map[string]string{"VEIN_DATABASE_URL": unused}, "VEIN_MIGRATE_URL is required"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := runBounded(t, tc.args, envOf(tc.env))
			if err == nil || err.Error() != tc.want {
				t.Errorf("run(%q) = %v, want the error %q", tc.args, err, tc.want)
			}
		})
	}
}

func TestRunKeepsTheConnectionURLOutOfErrors(t *testing.T) {
	const password = "s3cret-Pa55"
	wrongPassword := parseURL(t, testdb.Admin(t).Config().ConnString())
	wrongPassword.User = url.UserPassword(wrongPassword.User.Username(), password)
	q := wrongPassword.Query()
	q.Set("connect_timeout", "5")
	wrongPassword.RawQuery = q.Encode()

	urls := []struct {
		name string
		url  string
		// want is part of the error the URL must cause, so the case cannot
		// pass on an error that never used the URL.
		want string
	}{
		{"wrong password", wrongPassword.String(), "password authentication failed"},
		{"malformed URL", "postgres://vein:" + password + "@127.0.0.1:notaport/vein_test", "invalid connection string"},
		{"unreachable server", "postgres://vein:" + password + "@127.0.0.1:1/vein_test?sslmode=disable&connect_timeout=2", "failed to connect"},
	}
	commands := []struct {
		name string
		args []string
		key  string
	}{
		{"serve", nil, "VEIN_DATABASE_URL"},
		{"migrate", []string{"migrate"}, "VEIN_MIGRATE_URL"},
	}
	for _, c := range commands {
		for _, u := range urls {
			t.Run(c.name+"/"+u.name, func(t *testing.T) {
				env := envOf(map[string]string{c.key: u.url, "VEIN_ADDR": "127.0.0.1:0"})
				err := runBounded(t, c.args, env)
				if err == nil || !strings.Contains(err.Error(), u.want) {
					t.Fatalf("run = %v, want an error containing %q", err, u.want)
				}
				for _, secret := range []string{password, "postgres://", "@127.0.0.1"} {
					if strings.Contains(err.Error(), secret) {
						t.Errorf("error %q contains %q", err, secret)
					}
				}
			})
		}
	}
}

func TestMigrateAppliesEveryMigrationAsTheSchemaOwner(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	scratch := scratchDatabase(t, admin)
	ownerURL := withDatabase(t, admin.Config().ConnString(), scratch)
	appURL := withDatabase(t, app.Config().ConnString(), scratch)

	// The premise: the fresh database has no table with row-level security,
	// so the app role cannot connect to it yet.
	if pool, err := db.OpenApp(ctx, appURL); !errors.Is(err, db.ErrNotMigrated) {
		if pool != nil {
			pool.Close()
		}
		t.Fatalf("precondition: OpenApp on the fresh database = %v, want ErrNotMigrated", err)
	}

	env := envOf(map[string]string{"VEIN_MIGRATE_URL": ownerURL})
	if err := runBounded(t, []string{"migrate"}, env); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// The test database was migrated by db.Migrate in this test binary, so
	// it lists every embedded migration.
	want := appliedVersions(t, admin)
	scratchOwner, err := db.Open(ctx, ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scratchOwner.Close)
	if got := appliedVersions(t, scratchOwner); len(got) == 0 || !slices.Equal(got, want) {
		t.Fatalf("migrations applied = %q, want %q", got, want)
	}

	pool, err := db.OpenApp(ctx, appURL)
	if err != nil {
		t.Fatalf("OpenApp as the app role after migrate: %v", err)
	}
	pool.Close()

	t.Run("a second migrate applies nothing and succeeds", func(t *testing.T) {
		if err := runBounded(t, []string{"migrate"}, env); err != nil {
			t.Fatalf("second migrate: %v", err)
		}
		if got := appliedVersions(t, scratchOwner); !slices.Equal(got, want) {
			t.Errorf("migrations applied = %q, want %q", got, want)
		}
	})
}

func TestServeAnswersHealthzUntilItsContextIsCancelled(t *testing.T) {
	env := envOf(map[string]string{
		"VEIN_DATABASE_URL": testdb.New(t).Config().ConnString(),
		"VEIN_ADDR":         "127.0.0.1:0",
	})
	addr, stop, done := startServe(t, env)

	// The server is up before the cancel: it answers from the database.
	client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // read in full above, or failed reading, reported below
	if err != nil {
		t.Fatalf("read /healthz body: %v", err)
	}
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != `{"status":"ok"}` {
		t.Fatalf("GET /healthz = %d %s, want 200 {\"status\":\"ok\"}", resp.StatusCode, body)
	}

	stop()
	if err := waitServe(t, done); err != nil {
		t.Fatalf("serve after its context was cancelled = %v, want nil", err)
	}

	// It shut down rather than returning while still serving.
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err == nil {
		_ = conn.Close() // the connection only proved the listener open
		t.Fatalf("%s still accepts connections after serve returned", addr)
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Errorf("dial %s after serve returned = %v, want connection refused", addr, err)
	}
}

func TestListenAddrIsVEIN_ADDROrPort8080(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"VEIN_ADDR unset", nil, ":8080"},
		{"VEIN_ADDR empty", map[string]string{"VEIN_ADDR": ""}, ":8080"},
		{"VEIN_ADDR a port", map[string]string{"VEIN_ADDR": ":9090"}, ":9090"},
		{"VEIN_ADDR a host and port", map[string]string{"VEIN_ADDR": "127.0.0.1:0"}, "127.0.0.1:0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := listenAddr(envOf(tc.env)); got != tc.want {
				t.Errorf("listenAddr = %q, want %q", got, tc.want)
			}
		})
	}
}

// Once its context ends, serveOn stops accepting connections, but returns
// only once the request it is handling has been answered.
func TestServeOnAnswersARequestInFlightBeforeItReturns(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseHandler := func() { releaseOnce.Do(func() { close(release) }) }
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		_, _ = io.WriteString(w, "answered") // a failed write shows as the client's error
	})
	// The timeout is far past every wait below, so a clean return cannot
	// come from it running out.
	s := startServeOn(t, h, time.Hour)
	t.Cleanup(releaseHandler) // runs before startServeOn's cleanup waits for serveOn

	client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	answered := make(chan answer, 1)
	go func() { answered <- get(client, "http://"+s.addr+"/") }()

	select {
	case <-entered:
	case a := <-answered:
		t.Fatalf("GET / was answered (%d %q, error %v) before its handler ran", a.status, a.body, a.err)
	case <-time.After(waitLimit):
		t.Fatalf("the handler did not run within %v", waitLimit)
	}

	s.stop()
	select {
	case <-s.lnClosed:
	case <-time.After(waitLimit):
		t.Fatalf("serveOn did not close its listener within %v of its context ending", waitLimit)
	}
	// Shutdown has begun. Only a wait can show serveOn does not return while
	// the handler runs; the handler is held until after it.
	select {
	case err := <-s.done:
		t.Fatalf("serveOn returned %v while its handler still ran, want it to wait for the request", err)
	case <-time.After(100 * time.Millisecond):
	}
	releaseHandler()

	select {
	case a := <-answered:
		if a.err != nil || a.status != http.StatusOK || a.body != "answered" {
			t.Errorf("the request in flight got %d %q (error %v), want 200 \"answered\"", a.status, a.body, a.err)
		}
	case <-time.After(waitLimit):
		t.Fatalf("the request in flight was not answered within %v of its release", waitLimit)
	}
	select {
	case err := <-s.done:
		if err != nil {
			t.Errorf("serveOn after the request in flight was answered = %v, want nil", err)
		}
	case <-time.After(waitLimit):
		t.Fatalf("serveOn did not return within %v of the request in flight being answered", waitLimit)
	}
}

// When a request outlasts the timeout, serveOn closes its connection and
// returns an error wrapping context.DeadlineExceeded.
func TestServeOnClosesARequestThatOutlastsTheTimeout(t *testing.T) {
	const timeout = 50 * time.Millisecond
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	h := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release // only the end of the test releases it; it ignores the shutdown
	})
	s := startServeOn(t, h, timeout)
	t.Cleanup(func() { close(release) }) // runs before startServeOn's cleanup waits for serveOn

	conn, err := net.DialTimeout("tcp", s.addr, waitLimit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() }) // already closed by the server, if the test passes
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: vein-api\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case err := <-s.done:
		t.Fatalf("serveOn returned %v before the handler ran", err)
	case <-time.After(waitLimit):
		t.Fatalf("the handler did not run within %v", waitLimit)
	}

	s.stop()
	select {
	case err = <-s.done:
	case <-time.After(giveUpLimit):
		t.Fatalf("serveOn did not return within %v of its context ending, given a %v timeout", giveUpLimit, timeout)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("serveOn = %v, want an error wrapping context.DeadlineExceeded", err)
	}

	// serveOn closed the connection before it returned, without a response.
	if err := conn.SetReadDeadline(time.Now().Add(giveUpLimit)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	switch {
	case n > 0:
		t.Errorf("the request got %q, want its connection closed without a response", buf[:n])
	case errors.Is(err, os.ErrDeadlineExceeded):
		t.Errorf("the request's connection was still open %v after serveOn returned", giveUpLimit)
	case !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET):
		t.Errorf("read from the request's connection = %v, want it closed", err)
	}
}

// If its listener fails, serveOn returns the failure without waiting for its
// context to end.
func TestServeOnReturnsWhenItsListenerFails(t *testing.T) {
	errAccept := errors.New("accept failed")
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		result <- serveOn(ctx, failingListener{err: errAccept}, http.NotFoundHandler(), time.Hour)
	}()
	t.Cleanup(func() { cancel(); awaitReturn(t, "serveOn", finished) })

	select {
	case err := <-result:
		if !errors.Is(err, errAccept) {
			t.Errorf("serveOn = %v, want an error wrapping %v", err, errAccept)
		}
	case <-time.After(waitLimit):
		t.Fatalf("serveOn did not return within %v of its listener failing", waitLimit)
	}
}

func TestServeRefusesAConnectionRowLevelSecurityCannotRestrict(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	scratch := scratchDatabase(t, admin)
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
			err := serveRefused(t, envOf(map[string]string{"VEIN_DATABASE_URL": tc.url, "VEIN_ADDR": "127.0.0.1:0"}))
			if !errors.Is(err, tc.want) {
				t.Errorf("serve = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestServeReportsAnAddressAlreadyInUse(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() }) // it only held the port
	err = serveRefused(t, envOf(map[string]string{
		"VEIN_DATABASE_URL": testdb.New(t).Config().ConnString(),
		"VEIN_ADDR":         taken.Addr().String(),
	}))
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("serve = %v, want it to report the address in use", err)
	}
}

// signals are the signals that end serving.
var signals = []struct {
	name string
	sig  syscall.Signal
}{
	{"SIGINT", syscall.SIGINT},
	{"SIGTERM", syscall.SIGTERM},
}

// A second SIGINT or SIGTERM must end the process at once, even while serve
// waits for requests in flight. notifyContext restores the default handling
// before its context ends, so the first signal after the child sees the end
// must kill it. signalChild stands in for main: it takes the first signal
// through notifyContext and then sleeps on, so only the default handling can
// end it.
func TestASecondSignalEndsTheProcess(t *testing.T) {
	for _, tc := range signals {
		t.Run(tc.name, func(t *testing.T) {
			c := startSignalChild(t, childAwaitsASignal)
			expectLine(t, c.lines, "handling signals")
			c.send(t, tc.sig)
			expectLine(t, c.lines, "first signal")
			c.send(t, tc.sig)
			c.expectKilledBy(t, tc.sig)
		})
	}
}

// notifyContext's stop, called before any signal, also restores the default
// handling, as main relies on once run returns.
func TestStoppingTheSignalContextRestoresTheDefaultHandling(t *testing.T) {
	for _, tc := range signals {
		t.Run(tc.name, func(t *testing.T) {
			c := startSignalChild(t, childStopsAtOnce)
			expectLine(t, c.lines, "stopped")
			c.send(t, tc.sig)
			c.expectKilledBy(t, tc.sig)
		})
	}
}

// main calls stop once run returns, perhaps while notifyContext calls it
// on a signal.
func TestNotifyContextStopEndsItsContextAndIsSafeToRepeat(t *testing.T) {
	ctx, stop := notifyContext()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			stop()
		}()
	}
	wg.Wait()
	stop()
	if err := ctx.Err(); !errors.Is(err, context.Canceled) {
		t.Errorf("ctx.Err() after stop = %v, want context.Canceled", err)
	}
}

func TestStaleScratchDatabasesAreScratchDatabasesOverAnHourOld(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	scratch := func(made time.Time) string {
		return fmt.Sprintf("vein_scratch_%d_0123456789ab", made.Unix())
	}
	old := scratch(now.Add(-scratchMaxAge - time.Second))
	ancient := scratch(time.Unix(1, 0))
	names := []string{
		"vein", "vein_test", "postgres", "template0", "template1",
		old,
		scratch(now.Add(-scratchMaxAge + time.Minute)),
		scratch(now),
		scratch(now.Add(time.Hour)), // a clock set back since
		ancient,
		"vein_scratch_0123456789ab", // internal/db's, which carry no time
		"vein_scratch_1_0123456789ab_x",
		"vein_scratch_1_0123456789AB",
		"vein_scratch_1_0123456789a",
		"xvein_scratch_1_0123456789ab",
		"vein_scratch__0123456789ab",
		"vein_scratch_99999999999999999999_0123456789ab", // past int64
	}
	got := staleScratchDatabases(names, now)
	if want := []string{old, ancient}; !slices.Equal(got, want) {
		t.Errorf("staleScratchDatabases = %q, want %q", got, want)
	}
}

// signalChildProcess is the test binary running signalChild.
type signalChildProcess struct {
	cmd     *exec.Cmd
	lines   <-chan string
	exited  chan struct{}
	waitErr error // set before exited is closed
}

// startSignalChild starts the test binary running signalChild in mode, and
// kills it when the test ends if it still runs.
func startSignalChild(t *testing.T, mode string) *signalChildProcess {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// Closing the read end only stops the line reader below.
	t.Cleanup(func() { _ = r.Close() })
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), signalChildEnv+"="+mode)
	cmd.Stdout = w
	cmd.Stderr = os.Stderr
	err = cmd.Start()
	// The child has its own copy of the write end; closing this one lets the
	// reader see the end of its output.
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	c := &signalChildProcess{cmd: cmd, exited: make(chan struct{})}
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
	lines := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	c.lines = lines
	return c
}

// send sends sig to the child.
func (c *signalChildProcess) send(t *testing.T, sig syscall.Signal) {
	t.Helper()
	if err := c.cmd.Process.Signal(sig); err != nil {
		t.Fatalf("send %v to the child: %v", sig, err)
	}
}

// expectKilledBy fails the test unless the child ends, killed by sig, within
// waitLimit.
func (c *signalChildProcess) expectKilledBy(t *testing.T, sig syscall.Signal) {
	t.Helper()
	select {
	case <-c.exited:
	case <-time.After(waitLimit):
		t.Fatalf("the child took the %v and lived on for %v, want the default handling to end it", sig, waitLimit)
	}
	var exitErr *exec.ExitError
	if !errors.As(c.waitErr, &exitErr) {
		t.Fatalf("child ended with %v, want it killed by %v", c.waitErr, sig)
	}
	if ws, ok := exitErr.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != sig {
		t.Fatalf("child ended with %v, want it killed by %v", c.waitErr, sig)
	}
}

// signalChild is the child process of the signal tests. In mode
// childAwaitsASignal it prints a line once it handles signals and another
// once the first signal has arrived; in mode childStopsAtOnce it releases the
// signals at once and prints a line. Then it sleeps until a signal ends it.
// It returns the exit status: 3 if no signal ends it within a minute, 4 if it
// cannot print, 5 for a mode it does not know.
func signalChild(mode string) int {
	ctx, stop := notifyContext()
	defer stop()
	switch mode {
	case childAwaitsASignal:
		if _, err := fmt.Println("handling signals"); err != nil {
			return 4
		}
		<-ctx.Done()
		if _, err := fmt.Println("first signal"); err != nil {
			return 4
		}
	case childStopsAtOnce:
		stop()
		<-ctx.Done()
		if _, err := fmt.Println("stopped"); err != nil {
			return 4
		}
	default:
		return 5
	}
	time.Sleep(time.Minute)
	return 3
}

// expectLine fails the test unless the next line from lines is want.
func expectLine(t *testing.T, lines <-chan string, want string) {
	t.Helper()
	select {
	case got, ok := <-lines:
		if !ok {
			t.Fatalf("child closed stdout before printing %q", want)
		}
		if got != want {
			t.Fatalf("child printed %q, want %q", got, want)
		}
	case <-time.After(waitLimit):
		t.Fatalf("child did not print %q within %v", want, waitLimit)
	}
}

// envOf returns a getenv that reads vars and reports every other key unset.
func envOf(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

// noEnv returns a getenv that fails the test when called, for a command that
// must be refused before it reads any setting.
func noEnv(t *testing.T) func(string) string {
	return func(key string) string {
		t.Helper()
		t.Errorf("read %s: the command ran instead of being refused", key)
		return ""
	}
}

// runBounded calls run with args and getenv, and returns its result. It
// fails the test if run still runs after runLimit, as it would if it served.
func runBounded(t *testing.T, args []string, getenv func(string) string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runLimit)
	defer cancel()
	err := run(ctx, args, getenv)
	if ctx.Err() != nil {
		t.Fatalf("run(%q) still ran when its context ended after %v, and then returned %v; want it to return on its own", args, runLimit, err)
	}
	return err
}

// startServe runs serve with getenv in a goroutine and returns the address it
// listens on, a function that cancels its context, and a channel that
// delivers its result. It fails the test if serve returns, or has not
// listened, within waitLimit. When the test ends it cancels the context and
// fails the test unless serve returns within waitLimit, so a server a failed
// test leaves running does not run on into the next.
func startServe(t *testing.T, getenv func(string) string) (addr string, stop context.CancelFunc, done <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	addrc := make(chan string, 1)
	result := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		result <- serve(ctx, getenv, func(a string) { addrc <- a })
	}()
	// The test may have read result already, so the cleanup waits on
	// finished instead.
	t.Cleanup(func() { cancel(); awaitReturn(t, "serve", finished) })
	select {
	case addr = <-addrc:
	case err := <-result:
		t.Fatalf("serve returned before it listened: %v", err)
	case <-time.After(waitLimit):
		t.Fatalf("serve did not listen within %v", waitLimit)
	}
	return addr, cancel, result
}

// waitServe returns serve's result from done, failing the test if it has not
// returned within waitLimit.
func waitServe(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(waitLimit):
		t.Fatalf("serve did not return within %v of its context ending", waitLimit)
		return nil
	}
}

// serving is serveOn running in a goroutine of a test.
type serving struct {
	addr     string             // the address it listens on
	lnClosed <-chan struct{}    // closed once its listener is closed, as shutdown begins
	stop     context.CancelFunc // ends its context
	done     <-chan error       // delivers its result
}

// startServeOn runs serveOn with h and timeout on a new local listener, in a
// goroutine. When the test ends it ends serveOn's context and fails the test
// unless serveOn returns within waitLimit.
func startServeOn(t *testing.T, h http.Handler, timeout time.Duration) serving {
	t.Helper()
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := &closeNotifyListener{Listener: inner, closed: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		result <- serveOn(ctx, ln, h, timeout)
	}()
	t.Cleanup(func() { cancel(); awaitReturn(t, "serveOn", finished) })
	return serving{addr: inner.Addr().String(), lnClosed: ln.closed, stop: cancel, done: result}
}

// awaitReturn fails the test unless finished, closed when the server called
// name returns, is closed within waitLimit.
func awaitReturn(t *testing.T, name string, finished <-chan struct{}) {
	t.Helper()
	select {
	case <-finished:
	case <-time.After(waitLimit):
		t.Errorf("%s did not return within %v of the end of the test", name, waitLimit)
	}
}

// closeNotifyListener is a net.Listener that closes closed when it is first
// closed.
type closeNotifyListener struct {
	net.Listener
	once   sync.Once
	closed chan struct{}
}

func (l *closeNotifyListener) Close() error {
	err := l.Listener.Close()
	l.once.Do(func() { close(l.closed) })
	return err
}

// failingListener is a net.Listener whose Accept always fails with err.
type failingListener struct{ err error }

func (l failingListener) Accept() (net.Conn, error) { return nil, l.err }
func (l failingListener) Close() error              { return nil }
func (l failingListener) Addr() net.Addr            { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }

// answer is what an HTTP client got for a request.
type answer struct {
	status int
	body   string
	err    error
}

// get sends GET u with client and returns the answer, its body trimmed.
func get(client *http.Client, u string) answer {
	resp, err := client.Get(u)
	if err != nil {
		return answer{err: err}
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // read in full above, or failed reading, reported below
	return answer{status: resp.StatusCode, body: strings.TrimSpace(string(body)), err: err}
}

// serveRefused runs serve with getenv and returns its error. It fails the
// test if serve listens, since every caller expects it to refuse first, and
// then stops it.
func serveRefused(t *testing.T, getenv func(string) string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	return serve(ctx, getenv, func(addr string) {
		t.Errorf("serve listened on %s, want it to refuse first", addr)
		cancel()
	})
}

// appliedVersions returns the versions schema_migrations lists on pool's
// database, in order.
func appliedVersions(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		t.Fatal(err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return versions
}

// scratchDatabase creates an empty database named
// vein_scratch_<unix seconds>_<random hex>, drops it when the test ends, and
// returns its name. It first drops the scratch databases runs killed before
// their cleanup left behind over scratchMaxAge ago.
func scratchDatabase(t *testing.T, admin *pgxpool.Pool) string {
	t.Helper()
	now := time.Now()
	dropStaleScratchDatabases(t, admin, now)
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("vein_scratch_%d_%s", now.Unix(), hex.EncodeToString(b))
	// CREATE DATABASE takes no parameters; the name is digits and hex.
	if _, err := admin.Exec(context.Background(), "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("drop scratch database %s: %v", name, err)
		}
	})
	return name
}

// dropStaleScratchDatabases drops, as admin, every scratch database
// staleScratchDatabases finds stale at now. It only logs a failure to drop
// one, since the test does not depend on it, and another test binary may be
// dropping the same database.
func dropStaleScratchDatabases(t *testing.T, admin *pgxpool.Pool, now time.Time) {
	t.Helper()
	ctx := context.Background()
	rows, err := admin.Query(ctx, "SELECT datname FROM pg_database WHERE starts_with(datname, 'vein_scratch_')")
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range staleScratchDatabases(names, now) {
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Logf("drop stale scratch database %s: %v", name, err)
		}
	}
}

// staleScratchDatabases returns, in order, the names in names that
// scratchDatabase gave more than scratchMaxAge before now. It never returns
// a name of another form, such as vein or vein_test.
func staleScratchDatabases(names []string, now time.Time) []string {
	var stale []string
	for _, name := range names {
		m := scratchName.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		made, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			continue // too many digits for a Unix time, so not one of ours
		}
		if now.Sub(time.Unix(made, 0)) > scratchMaxAge {
			stale = append(stale, name)
		}
	}
	return stale
}

// withDatabase returns the connection URL raw with its database replaced by
// name.
func withDatabase(t *testing.T, raw, name string) string {
	t.Helper()
	u := parseURL(t, raw)
	u.Path = "/" + name
	return u.String()
}

// parseURL parses a test database connection string, which must be a URL.
func parseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.User == nil {
		t.Fatal("this test needs VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL as postgres:// URLs with a user")
	}
	return u
}
