package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// runVein064Process runs main in a child test binary with args and vars, waits
// for it, and returns its stdout, stderr and exit code.
func runVein064Process(t *testing.T, args []string, vars map[string]string) (stdout, stderr string, code int) {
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
	for k, v := range vars {
		env = append(env, k+"="+v)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(env, mainChildEnv+"=1")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(waitLimit):
		_ = cmd.Process.Kill()
		<-done
		t.Fatalf("vein-api %q did not exit within %v", args, waitLimit)
	}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		code = 0
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	default:
		t.Fatalf("vein-api %q: %v", args, err)
	}
	return out.String(), errb.String(), code
}

func TestVEIN064QAVersionProcess(t *testing.T) {
	for _, format := range []string{"", "text", "json"} {
		t.Run("VEIN-064/version prints dev with VEIN_LOG_FORMAT="+format, func(t *testing.T) {
			stdout, stderr, code := runVein064Process(t, []string{"version"}, map[string]string{"VEIN_LOG_FORMAT": format})
			if code != 0 || stdout != "vein-api dev\n" || stderr != "" {
				t.Errorf("vein-api version = exit %d, stdout %q, stderr %q; want exit 0, %q, no stderr", code, stdout, stderr, "vein-api dev\n")
			}
		})
	}
	t.Run("VEIN-064/an argument after version exits 1", func(t *testing.T) {
		stdout, stderr, code := runVein064Process(t, []string{"version", "now"}, nil)
		if code != 1 || stdout != "" || stderr != "vein-api: version: argument 2 is unexpected; version takes no arguments\n" {
			t.Errorf("vein-api version now = exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
	t.Run("VEIN-064/a connection URL after version is not shown", func(t *testing.T) {
		stdout, stderr, code := runVein064Process(t, []string{"version", "postgres://vein:s3cret@db.example/vein"}, nil)
		if code != 1 || stdout != "" || stderr != "vein-api: version: argument 2 is unexpected; version takes no arguments\n" {
			t.Errorf("vein-api version <url> = exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
}

func TestVEIN064QAAnInvalidLogFormatStopsMainBeforeTheCommand(t *testing.T) {
	const want = `vein-api: VEIN_LOG_FORMAT must be "text" or "json"` + "\n"
	for _, format := range []string{"xml", "JSON", "Text", "json,text", "postgres://vein:s3cret@db.example/vein"} {
		t.Run("VEIN-064/VEIN_LOG_FORMAT="+format, func(t *testing.T) {
			// version would print to stdout if it ran.
			stdout, stderr, code := runVein064Process(t, []string{"version"}, map[string]string{"VEIN_LOG_FORMAT": format})
			if code != 1 || stdout != "" || stderr != want {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 1, no stdout, %q", code, stdout, stderr, want)
			}
			if strings.Contains(stderr, "s3cret") {
				t.Errorf("the invalid value was echoed: %q", stderr)
			}
		})
	}
	t.Run("VEIN-064/serving with an invalid format does not connect or listen", func(t *testing.T) {
		stdout, stderr, code := runVein064Process(t, nil, map[string]string{"VEIN_LOG_FORMAT": "xml"})
		if code != 1 || stdout != "" || stderr != want {
			t.Errorf("exit %d, stdout %q, stderr %q; want exit 1, %q", code, stdout, stderr, want)
		}
	})
	t.Run("VEIN-064/surrounding spaces are accepted", func(t *testing.T) {
		stdout, _, code := runVein064Process(t, []string{"version"}, map[string]string{"VEIN_LOG_FORMAT": " json "})
		if code != 0 || stdout != "vein-api dev\n" {
			t.Errorf("exit %d, stdout %q", code, stdout)
		}
	})
}

// serveAndStop runs vein-api serving as the app role with the format, then
// stops it with SIGTERM and returns its stderr and the address it served on.
func serveAndStop(t *testing.T, format string) (stderr, addr, password string) {
	t.Helper()
	cfg := testdb.New(t).Config()
	appURL := cfg.ConnString()
	addr = freeAddr(t)
	c := startMainChild(t, nil, map[string]string{
		"VEIN_DATABASE_URL": appURL,
		"VEIN_ADDR":         addr,
		"VEIN_LOG_FORMAT":   format,
	})
	if !waitServing(t, c, addr) {
		t.Fatalf("vein-api exited (%v, stderr %q) before it served on %s", c.waitErr, c.stderr.String(), addr)
	}
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.exited:
	case <-time.After(waitLimit):
		t.Fatalf("vein-api did not exit within %v of SIGTERM", waitLimit)
	}
	if c.waitErr != nil {
		t.Fatalf("vein-api ended with %v (stderr %q), want exit 0", c.waitErr, c.stderr.String())
	}
	return c.stderr.String(), addr, cfg.ConnConfig.Password
}

func TestVEIN064QAServingLogsItsVersionAndAddress(t *testing.T) {
	t.Run("VEIN-064/json: every line is one JSON object and the start-up line names version and addr", func(t *testing.T) {
		stderr, addr, password := serveAndStop(t, "json")
		lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
		starts := 0
		for _, l := range lines {
			var obj map[string]any
			if err := json.Unmarshal([]byte(l), &obj); err != nil {
				t.Errorf("stderr line %q is not a JSON object: %v", l, err)
				continue
			}
			if obj["msg"] == "vein-api: serving" {
				starts++
				if obj["level"] != "INFO" || obj["version"] != "dev" || obj["addr"] != addr {
					t.Errorf("start-up line = %v, want level INFO, version dev, addr %s", obj, addr)
				}
				for k := range obj {
					if k != "time" && k != "level" && k != "msg" && k != "version" && k != "addr" {
						t.Errorf("start-up line has an unexpected field %q: %v", k, obj)
					}
				}
			}
		}
		if starts != 1 {
			t.Errorf("found %d start-up lines in %q, want 1", starts, stderr)
		}
		assertNoSecret(t, stderr, password)
	})
	t.Run("VEIN-064/text: the start-up line names version and addr", func(t *testing.T) {
		stderr, addr, password := serveAndStop(t, "")
		want := `level=INFO msg="vein-api: serving" version=dev addr=` + addr
		found := 0
		for _, l := range strings.Split(strings.TrimSuffix(stderr, "\n"), "\n") {
			if _, rest, ok := strings.Cut(l, " "); ok && strings.HasPrefix(l, "time=") && rest == want {
				found++
			}
		}
		if found != 1 {
			t.Errorf("stderr %q has %d lines %q, want 1", stderr, found, want)
		}
		assertNoSecret(t, stderr, password)
	})
}

func assertNoSecret(t *testing.T, stderr, password string) {
	t.Helper()
	if strings.Contains(stderr, "postgres://") || strings.Contains(stderr, "postgresql://") {
		t.Errorf("stderr has a connection URL: %q", stderr)
	}
	if password != "" && strings.Contains(stderr, ":"+password+"@") {
		t.Errorf("stderr has the database password: %q", stderr)
	}
	if password != "" && strings.Contains(stderr, "password") {
		t.Errorf("stderr mentions a password: %q", stderr)
	}
}
