package main

// QA acceptance tests for VEIN-068 (AC-60, in part): the release archive,
// the systemd units and the configuration templates, judged against the
// plan (Plan 6, Task 5). Nothing here installs a unit, runs install.sh or
// starts a service: the release is built into a scratch directory, and the
// units are checked by systemd-analyze against a scratch root.

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa068RepoRoot is the repository's root, from this package's directory.
func qa068RepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		t.Fatalf("repository root %s: %v", root, err)
	}
	return root
}

// qa068Release is a release build-release.sh built into a scratch root.
type qa068Release struct {
	version  string                // git describe's, read before the build
	dist     string                // the scratch root's dist/
	archive  string                // dist/vein-<version>-linux-<arch>.tar.gz
	top      string                // vein-<version>-linux-<arch>
	entries  map[string]tar.Header // by path below top, "" for top itself
	files    map[string][]byte     // regular files' contents, by path below top
	unpacked string                // the archive unpacked, top included
	webOut   []string              // the files src/web/out held right after the build
}

// qa068Build runs build-release.sh for arch the way a maintainer does, but
// with its root in a scratch directory, so dist/ is written there and not
// in the repository: the scratch root holds a copy of src/deploy and links
// to src/web and src/server, and git reads the real repository through
// GIT_DIR and GIT_WORK_TREE. The web build itself writes src/web/out, which
// git ignores, as the real script does.
func qa068Build(t *testing.T, arch string) *qa068Release {
	t.Helper()
	repo := qa068RepoRoot(t)
	gitEnv := []string{"GIT_DIR=" + filepath.Join(repo, ".git"), "GIT_WORK_TREE=" + repo}
	describe := exec.Command("git", "-C", repo, "describe", "--tags", "--always", "--dirty")
	out, err := describe.Output()
	if err != nil {
		t.Fatalf("git describe: %v", err)
	}
	version := strings.TrimSpace(string(out))

	scratch := t.TempDir()
	if err := os.MkdirAll(filepath.Join(scratch, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(scratch, "src", "deploy"), os.DirFS(filepath.Join(repo, "src", "deploy"))); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"web", "server"} {
		if err := os.Symlink(filepath.Join(repo, "src", d), filepath.Join(scratch, "src", d)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", filepath.Join(scratch, "src", "deploy", "build-release.sh"), arch)
	cmd.Dir = scratch
	cmd.Env = append(os.Environ(), gitEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build-release.sh %s: %v\nstdout:\n%s\nstderr:\n%s", arch, err, stdout.String(), stderr.String())
	}
	r := &qa068Release{
		version: version,
		dist:    filepath.Join(scratch, "dist"),
		top:     "vein-" + version + "-linux-" + arch,
	}
	r.archive = filepath.Join(r.dist, r.top+".tar.gz")
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if last := lines[len(lines)-1]; last != r.archive {
		t.Errorf("build-release.sh's last line = %q, want the archive's path %q", last, r.archive)
	}
	r.webOut = qa068Files(t, filepath.Join(repo, "src", "web", "out"))
	r.read(t)
	return r
}

// qa068Files lists the regular files below dir, slash-separated and sorted.
func qa068Files(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(dir, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	return files
}

// read reads the archive's entries and unpacks it into a scratch directory.
func (r *qa068Release) read(t *testing.T) {
	t.Helper()
	f, err := os.Open(r.archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("%s is not gzip: %v", r.archive, err)
	}
	tr := tar.NewReader(gz)
	r.entries, r.files = map[string]tar.Header{}, map[string][]byte{}
	r.unpacked = t.TempDir()
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("%s: %v", r.archive, err)
		}
		name := strings.TrimSuffix(h.Name, "/")
		rel, ok := strings.CutPrefix(name, r.top)
		if !ok || (rel != "" && !strings.HasPrefix(rel, "/")) || strings.Contains(name, "..") {
			t.Errorf("entry %q is not below %s/", h.Name, r.top)
			continue
		}
		rel = strings.TrimPrefix(rel, "/")
		r.entries[rel] = *h
		dst := filepath.Join(r.unpacked, filepath.FromSlash(name))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o755); err != nil {
				t.Fatal(err)
			}
		case tar.TypeReg:
			body, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			r.files[rel] = body
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dst, body, fs.FileMode(h.Mode)&0o777|0o200); err != nil {
				t.Fatal(err)
			}
		default:
			t.Errorf("entry %q has type %q, want only directories and regular files", h.Name, h.Typeflag)
		}
	}
}

// AC-60: build-release.sh builds, for amd64 and for arm64 (the planned
// server, a t4g, is arm64), one archive holding the app's export, a static
// vein-api stamped with git describe's version, deploy/ (aws/ included,
// Plan 6, Task 7) and VERSION, with its SHA-256 beside it.
func TestAC60QA068TheReleaseArchive(t *testing.T) {
	repo := qa068RepoRoot(t)
	for _, tc := range []struct {
		arch    string
		machine elf.Machine
	}{{"amd64", elf.EM_X86_64}, {"arm64", elf.EM_AARCH64}} {
		t.Run("AC-60/"+tc.arch, func(t *testing.T) {
			r := qa068Build(t, tc.arch)

			t.Run("AC-60/dist holds the archive and its checksum, and nothing else", func(t *testing.T) {
				entries, err := os.ReadDir(r.dist)
				if err != nil {
					t.Fatal(err)
				}
				var names []string
				for _, e := range entries {
					names = append(names, e.Name())
				}
				want := []string{r.top + ".tar.gz", r.top + ".tar.gz.sha256"}
				if !slices.Equal(names, want) {
					t.Errorf("dist/ = %q, want %q (the staging directory removed)", names, want)
				}
				if out, err := exec.Command("git", "-C", repo, "check-ignore", "-q", "dist/"+r.top+".tar.gz").CombinedOutput(); err != nil {
					t.Errorf("git does not ignore dist/: %v %s", err, out)
				}
			})

			t.Run("AC-60/the checksum file is sha256sum's line for the archive, and sha256sum -c accepts it", func(t *testing.T) {
				body, err := os.ReadFile(r.archive)
				if err != nil {
					t.Fatal(err)
				}
				sum := sha256.Sum256(body)
				want := hex.EncodeToString(sum[:]) + "  " + r.top + ".tar.gz\n"
				got, err := os.ReadFile(r.archive + ".sha256")
				if err != nil || string(got) != want {
					t.Errorf("%s.sha256 = %q, %v; want %q", r.top, got, err, want)
				}
				check := exec.Command("sha256sum", "-c", r.top+".tar.gz.sha256")
				check.Dir = r.dist
				if out, err := check.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != r.top+".tar.gz: OK" {
					t.Errorf("sha256sum -c = %q, %v; want OK", out, err)
				}
			})

			t.Run("AC-60/the archive holds bin/vein-api, web/, deploy/ and VERSION, the scripts executable", func(t *testing.T) {
				want := map[string]fs.FileMode{
					"VERSION":                             0,
					"bin/vein-api":                        0o111,
					"deploy/backup.sh":                    0o111,
					"deploy/restore.sh":                   0o111,
					"deploy/install.sh":                   0o111,
					"deploy/vein.env.example":             0,
					"deploy/owner.env.example":            0,
					"deploy/README.md":                    0,
					"deploy/sql/roles.sql":                0,
					"deploy/systemd/vein-api.service":     0,
					"deploy/systemd/vein-migrate.service": 0,
					"deploy/systemd/vein-backup.service":  0,
					"deploy/systemd/vein-backup.timer":    0,
					// Plan 6, Task 7: the release carries aws/ (VEIN-070).
					"deploy/aws/pilot.json":       0,
					"deploy/aws/deploy-stack.sh":  0o111,
					"deploy/aws/upload-backup.sh": 0o111,
				}
				for name, exe := range want {
					h, ok := r.entries[name]
					if !ok || h.Typeflag != tar.TypeReg {
						t.Errorf("%s is missing or not a regular file", name)
						continue
					}
					if fs.FileMode(h.Mode)&exe != exe {
						t.Errorf("%s has mode %o, want it executable", name, h.Mode)
					}
				}
				var extra []string
				for name, h := range r.entries {
					if _, ok := want[name]; ok || h.Typeflag != tar.TypeReg || strings.HasPrefix(name, "web/") {
						continue
					}
					extra = append(extra, name)
				}
				if len(extra) > 0 {
					t.Errorf("unexpected files in the archive: %q", extra)
				}
				for name := range want {
					if !strings.HasPrefix(name, "deploy/") {
						continue
					}
					src, err := os.ReadFile(filepath.Join(repo, "src", filepath.FromSlash(name)))
					if err != nil || !bytes.Equal(src, r.files[name]) {
						t.Errorf("%s differs from src/%s (%v)", name, name, err)
					}
				}
				var web []string
				for name := range r.files {
					if rest, ok := strings.CutPrefix(name, "web/"); ok {
						web = append(web, rest)
					}
				}
				slices.Sort(web)
				if len(web) == 0 || !slices.Contains(web, "index.html") || !slices.Equal(web, r.webOut) {
					t.Errorf("web/ holds %d files (index.html %v), want src/web/out's %d", len(web), slices.Contains(web, "index.html"), len(r.webOut))
				}
			})

			t.Run("AC-60/VERSION is git describe's version", func(t *testing.T) {
				if got := string(r.files["VERSION"]); got != r.version+"\n" {
					t.Errorf("VERSION = %q, want %q", got, r.version+"\n")
				}
			})

			t.Run("AC-60/vein-api is a static, stripped Linux "+tc.arch+" binary built with CGO off and -trimpath", func(t *testing.T) {
				bin := filepath.Join(r.unpacked, r.top, "bin", "vein-api")
				f, err := elf.Open(bin)
				if err != nil {
					t.Fatalf("bin/vein-api is not ELF: %v", err)
				}
				defer f.Close()
				if f.Machine != tc.machine || f.Class != elf.ELFCLASS64 {
					t.Errorf("machine %v class %v, want %v 64-bit", f.Machine, f.Class, tc.machine)
				}
				for _, p := range f.Progs {
					if p.Type == elf.PT_INTERP || p.Type == elf.PT_DYNAMIC {
						t.Errorf("has a %v program header: not static", p.Type)
					}
				}
				if f.Section(".symtab") != nil {
					t.Error("has a .symtab: not stripped (-s)")
				}
				info, err := buildinfo.ReadFile(bin)
				if err != nil {
					t.Fatal(err)
				}
				settings := map[string]string{}
				for _, s := range info.Settings {
					settings[s.Key] = s.Value
				}
				for k, v := range map[string]string{"GOOS": "linux", "GOARCH": tc.arch, "CGO_ENABLED": "0", "-trimpath": "true"} {
					if settings[k] != v {
						t.Errorf("build setting %s = %q, want %q", k, settings[k], v)
					}
				}
				if info.Path != "github.com/ChanatpakornS/Vein/src/server/cmd/vein-api" {
					t.Errorf("main package = %q", info.Path)
				}
				body := r.files["bin/vein-api"]
				if bytes.Contains(body, []byte(repo)) {
					t.Errorf("the binary holds the build machine's path %s: -trimpath did not apply", repo)
				}
			})

			t.Run("AC-60/the binary is stamped with git describe's version", func(t *testing.T) {
				// go build leaves -ldflags out of the build info under -trimpath,
				// so the stamp is read from the binary itself.
				if !bytes.Contains(r.files["bin/vein-api"], []byte(r.version)) {
					t.Errorf("the binary does not hold the string %q", r.version)
				}
				if runtime.GOOS != "linux" || runtime.GOARCH != tc.arch {
					t.Logf("not running the %s binary on %s/%s; checked its build settings only", tc.arch, runtime.GOOS, runtime.GOARCH)
					return
				}
				out, err := exec.Command(filepath.Join(r.unpacked, r.top, "bin", "vein-api"), "version").Output()
				if err != nil || string(out) != "vein-api "+r.version+"\n" {
					t.Errorf("vein-api version = %q, %v; want %q", out, err, "vein-api "+r.version+"\n")
				}
			})

			if runtime.GOOS == "linux" {
				t.Run("AC-60/systemd-analyze verify accepts the units against the release's layout", func(t *testing.T) {
					qa068VerifyUnits(t, filepath.Join(r.unpacked, r.top))
				})
			}

			if runtime.GOOS == "linux" && runtime.GOARCH == tc.arch {
				t.Run("AC-60/the release serves the app and the API with the shipped settings", func(t *testing.T) {
					qa068ServeRelease(t, filepath.Join(r.unpacked, r.top), r.version)
				})
			}
		})
	}
}

// qa068VerifyUnits runs systemd-analyze verify on the release's units in a
// scratch root that holds the system's own units and the release at
// /opt/vein/current, as install.sh lays it out. It installs nothing.
func qa068VerifyUnits(t *testing.T, release string) {
	t.Helper()
	if _, err := exec.LookPath("systemd-analyze"); err != nil {
		t.Fatal("systemd-analyze is not installed")
	}
	root := t.TempDir()
	for _, d := range []string{"usr/lib/systemd", "etc/systemd/system", "opt/vein", "etc/vein"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("cp", "-a", "/usr/lib/systemd/system", filepath.Join(root, "usr/lib/systemd/")).CombinedOutput(); err != nil {
		t.Fatalf("copy the system's units: %v %s", err, out)
	}
	if err := os.CopyFS(filepath.Join(root, "opt/vein/releases/v"), os.DirFS(release)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/opt/vein/releases/v", filepath.Join(root, "opt/vein/current")); err != nil {
		t.Fatal(err)
	}
	var units []string
	for _, name := range []string{"vein-api.service", "vein-migrate.service", "vein-backup.service", "vein-backup.timer"} {
		body, err := os.ReadFile(filepath.Join(release, "deploy", "systemd", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "etc/systemd/system", name), body, 0o644); err != nil {
			t.Fatal(err)
		}
		units = append(units, "/etc/systemd/system/"+name)
	}
	for _, f := range []string{"vein.env", "owner.env"} {
		if err := os.WriteFile(filepath.Join(root, "etc/vein", f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	verify := func(units ...string) (string, error) {
		out, err := exec.Command("systemd-analyze", append([]string{"verify", "--root=" + root}, units...)...).CombinedOutput()
		return string(out), err
	}
	if out, err := verify(units...); err != nil || out != "" {
		t.Errorf("systemd-analyze verify = %v, output %q; want exit 0 and no output", err, out)
	}
	// A control, so a clean run means something: a value systemd cannot
	// read is reported.
	broken, err := os.ReadFile(filepath.Join(root, "etc/systemd/system/vein-api.service"))
	if err != nil {
		t.Fatal(err)
	}
	broken = bytes.Replace(broken, []byte("Restart=always"), []byte("Restart=sometimes"), 1)
	if err := os.WriteFile(filepath.Join(root, "etc/systemd/system/qa068-broken.service"), broken, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, _ := verify("/etc/systemd/system/qa068-broken.service"); !strings.Contains(out, "sometimes") {
		t.Errorf("systemd-analyze verify did not report a bad Restart= value (output %q): a clean run proves nothing", out)
	}
}

// qa068ServeRelease runs the release's vein-api with vein.env.example
// filled in as the README says, serving plain HTTP until Let's Encrypt is
// approved (VEIN_TLS_CACHE_DIR and VEIN_ACME_EMAIL commented out), against
// the test database as the template's role, vein_app, with its password in
// a PGPASSFILE and none in the URL. Only what cannot work on this machine
// is changed: the database's host, port, name and TLS, and the address.
func qa068ServeRelease(t *testing.T, release, version string) {
	t.Helper()
	app := readEnvFile(t, "vein.env.example")
	cc := testdb.New(t).Config().ConnConfig
	tmpl, err := url.Parse(strings.ReplaceAll(app["VEIN_DATABASE_URL"], "<database host>", "db.vein.example"))
	if err != nil {
		t.Fatal(err)
	}
	if tmpl.User.Username() != cc.User {
		t.Fatalf("vein.env's role %q is not the test database's app role %q", tmpl.User.Username(), cc.User)
	}
	pgpass := filepath.Join(t.TempDir(), "app.pgpass")
	line := cc.Host + ":" + strconv.Itoa(int(cc.Port)) + ":" + cc.Database + ":" + cc.User + ":" + cc.Password + "\n"
	if err := os.WriteFile(pgpass, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	dbURL := &url.URL{Scheme: tmpl.Scheme, User: url.User(tmpl.User.Username()), Host: cc.Host + ":" + strconv.Itoa(int(cc.Port)),
		Path: "/" + cc.Database, RawQuery: "sslmode=disable"}

	env := map[string]string{}
	r := strings.NewReplacer("<database host>", "db.vein.example", "<base domain>", "vein.example", "<operations email>", "ops@vein.example")
	for k, v := range app {
		env[k] = r.Replace(v)
	}
	if env["VEIN_WEB_DIR"] != "/opt/vein/current/web" {
		t.Errorf("VEIN_WEB_DIR = %q, want the release's web/", env["VEIN_WEB_DIR"])
	}
	env["VEIN_WEB_DIR"] = filepath.Join(release, "web")
	env["VEIN_DATABASE_URL"] = dbURL.String()
	env["PGPASSFILE"] = pgpass
	delete(env, "VEIN_TLS_CACHE_DIR")
	delete(env, "VEIN_ACME_EMAIL")
	addr := freeAddr(t)
	env["VEIN_ADDR"] = addr

	var vars []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "VEIN_") && !strings.HasPrefix(kv, "PG") {
			vars = append(vars, kv)
		}
	}
	for k, v := range env {
		vars = append(vars, k+"="+v)
	}
	cmd := exec.Command(filepath.Join(release, "bin", "vein-api"))
	cmd.Env = vars
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	deadline := time.Now().Add(waitLimit)
	var health answer
	for {
		health = get(client, "http://"+addr+"/healthz")
		if health.status != 0 || time.Now().After(deadline) {
			break
		}
		select {
		case err := <-exited:
			t.Fatalf("the release's vein-api exited (%v) before serving; stderr %q", err, stderr.String())
		case <-time.After(20 * time.Millisecond):
		}
	}
	if health.status != http.StatusOK || health.body != `{"status":"ok"}` {
		t.Fatalf("GET /healthz = %d %q (%v), want 200 {\"status\":\"ok\"}; stderr %q", health.status, health.body, health.err, stderr.String())
	}
	resp, err := client.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	index, _ := os.ReadFile(filepath.Join(release, "web", "index.html"))
	if resp.StatusCode != http.StatusOK || !bytes.Equal(page, index) {
		t.Errorf("GET / = %d (%d bytes), want 200 and the release's web/index.html (%d bytes)", resp.StatusCode, len(page), len(index))
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Errorf("vein-api ended with %v on SIGTERM, want exit 0; stderr %q", err, stderr.String())
		}
	case <-time.After(shutdownTimeout + 5*time.Second):
		t.Fatalf("vein-api did not exit within %v of SIGTERM", shutdownTimeout+5*time.Second)
	}
	starts := 0
	for _, l := range strings.Split(strings.TrimSpace(stderr.String()), "\n") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(l), &obj); err != nil {
			t.Errorf("stderr line %q is not JSON, though VEIN_LOG_FORMAT=json", l)
			continue
		}
		if obj["msg"] == "vein-api: serving" {
			starts++
			if obj["version"] != version {
				t.Errorf("start-up line version = %v, want %s", obj["version"], version)
			}
		}
	}
	if starts != 1 {
		t.Errorf("%d start-up lines in %q, want 1", starts, stderr.String())
	}
	if cc.Password != "" && strings.Contains(stderr.String(), cc.Password) {
		t.Errorf("stderr holds the database password: %q", stderr.String())
	}
}

// AC-60: the API runs as vein, sandboxed, with vein_app's settings; the
// migrations and the backup run as vein-owner with the owner's; each
// one-shot is what install.sh and the timer start.
func TestAC60QA068TheUnits(t *testing.T) {
	api := readUnit(t, "vein-api.service")
	migrate := readUnit(t, "vein-migrate.service")
	backup := readUnit(t, "vein-backup.service")
	app := readEnvFile(t, "vein.env.example")
	owner := readEnvFile(t, "owner.env.example")

	t.Run("AC-60/vein-api restarts 2 seconds after any stop, with no start limit, and waits 20 seconds on a stop", func(t *testing.T) {
		for _, kv := range [][3]string{
			{"Unit", "StartLimitIntervalSec", "0"},
			{"Service", "Type", "simple"},
			{"Service", "Restart", "always"},
			{"Service", "RestartSec", "2"},
			{"Service", "TimeoutStopSec", "20"},
			{"Service", "KillSignal", "SIGTERM"},
		} {
			if got := api.one(t, kv[0], kv[1]); got != kv[2] {
				t.Errorf("[%s] %s = %s, want %s", kv[0], kv[1], got, kv[2])
			}
		}
		if _, ok := api["Service"]["StartLimitIntervalSec"]; ok {
			t.Error("StartLimitIntervalSec in [Service]: systemd reads it in [Unit]")
		}
		if _, ok := api["Service"]["StartLimitBurst"]; ok {
			t.Error("StartLimitBurst is set")
		}
	})

	t.Run("AC-60/vein-api holds only CAP_NET_BIND_SERVICE under systemd's sandboxing", func(t *testing.T) {
		for _, kv := range [][2]string{
			{"User", "vein"}, {"Group", "vein"},
			{"AmbientCapabilities", "CAP_NET_BIND_SERVICE"},
			{"CapabilityBoundingSet", "CAP_NET_BIND_SERVICE"},
			{"NoNewPrivileges", "yes"}, {"ProtectSystem", "strict"}, {"ProtectHome", "yes"},
			{"PrivateTmp", "yes"}, {"PrivateDevices", "yes"}, {"ProtectKernelTunables", "yes"},
			{"ProtectKernelModules", "yes"}, {"ProtectControlGroups", "yes"}, {"UMask", "0077"},
			{"StateDirectory", "vein"},
		} {
			if got := api.one(t, "Service", kv[0]); got != kv[1] {
				t.Errorf("%s = %s, want %s", kv[0], got, kv[1])
			}
		}
		fams := strings.Fields(api.one(t, "Service", "RestrictAddressFamilies"))
		for _, f := range []string{"AF_INET", "AF_INET6"} {
			if !slices.Contains(fams, f) {
				t.Errorf("RestrictAddressFamilies = %q, want %s for serving and the database", fams, f)
			}
		}
		if _, ok := api["Service"]["ReadWritePaths"]; ok {
			t.Errorf("ReadWritePaths = %q: under ProtectSystem=strict vein-api should write only its StateDirectory", api["Service"]["ReadWritePaths"])
		}
		// The one place vein-api writes, the certificate cache, is in the
		// StateDirectory, the one place ProtectSystem=strict leaves writable.
		if dir := app["VEIN_TLS_CACHE_DIR"]; !strings.HasPrefix(dir, "/var/lib/"+api.one(t, "Service", "StateDirectory")+"/") {
			t.Errorf("VEIN_TLS_CACHE_DIR = %q, not below the StateDirectory", dir)
		}
	})

	t.Run("AC-60/vein-api reads vein.env and connects as vein_app; the owner's file and role are not its", func(t *testing.T) {
		if got := api["Service"]["EnvironmentFile"]; !slices.Equal(got, []string{"/etc/vein/vein.env"}) {
			t.Errorf("EnvironmentFile = %q, want only /etc/vein/vein.env", got)
		}
		u, err := url.Parse(strings.ReplaceAll(app["VEIN_DATABASE_URL"], "<database host>", "db.vein.example"))
		if err != nil || u.User.Username() != "vein_app" {
			t.Fatalf("VEIN_DATABASE_URL's role = %v (%v), want vein_app", u, err)
		}
		if app["PGPASSFILE"] != "/etc/vein/app.pgpass" {
			t.Errorf("vein.env PGPASSFILE = %q", app["PGPASSFILE"])
		}
	})

	t.Run("AC-60/vein-migrate runs vein-api migrate once, as vein-owner, with the owner's settings", func(t *testing.T) {
		for _, kv := range [][2]string{
			{"Type", "oneshot"}, {"User", "vein-owner"}, {"Group", "vein-owner"},
			{"EnvironmentFile", "/etc/vein/owner.env"}, {"ExecStart", "/opt/vein/current/bin/vein-api migrate"},
			{"NoNewPrivileges", "yes"}, {"ProtectSystem", "strict"}, {"ProtectHome", "yes"}, {"PrivateTmp", "yes"},
		} {
			if got := migrate.one(t, "Service", kv[0]); got != kv[1] {
				t.Errorf("%s = %s, want %s", kv[0], got, kv[1])
			}
		}
		if _, ok := migrate["Install"]; ok {
			t.Error("vein-migrate.service has [Install]: only install.sh should start it")
		}
	})

	t.Run("AC-60/vein-backup runs backup.sh once, as vein-owner, sandboxed, with the owner's settings", func(t *testing.T) {
		for _, kv := range [][2]string{
			{"Type", "oneshot"}, {"User", "vein-owner"}, {"Group", "vein-owner"},
			{"NoNewPrivileges", "yes"}, {"ProtectSystem", "strict"}, {"ProtectHome", "yes"}, {"PrivateTmp", "yes"},
		} {
			if got := backup.one(t, "Service", kv[0]); got != kv[1] {
				t.Errorf("%s = %s, want %s", kv[0], got, kv[1])
			}
		}
		if got := backup["Service"]["EnvironmentFile"]; !slices.Equal(got, []string{"/etc/vein/owner.env"}) {
			t.Errorf("EnvironmentFile = %q, want only /etc/vein/owner.env", got)
		}
	})

	t.Run("AC-60/the owner's settings connect as vein_owner, roles.sql's default owner", func(t *testing.T) {
		u, err := url.Parse(strings.ReplaceAll(owner["VEIN_MIGRATE_URL"], "<database host>", "db.vein.example"))
		if err != nil || u.User.Username() != "vein_owner" {
			t.Fatalf("VEIN_MIGRATE_URL's role = %v (%v), want vein_owner", u, err)
		}
		roles, err := os.ReadFile(filepath.Join(deployDir, "sql", "roles.sql"))
		if err != nil || !regexp.MustCompile(`(?m)^\s*\\set owner vein_owner\s*$`).Match(roles) {
			t.Errorf("roles.sql does not default the owner to vein_owner (%v)", err)
		}
		if owner["PGPASSFILE"] != "/etc/vein/owner.pgpass" {
			t.Errorf("owner.env PGPASSFILE = %q", owner["PGPASSFILE"])
		}
		if u.Query().Get("sslmode") != "verify-full" {
			t.Errorf("VEIN_MIGRATE_URL sslmode = %q", u.Query().Get("sslmode"))
		}
	})

	t.Run("AC-60/install.sh creates the users the units run as, and the backup directory as vein-owner's", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(deployDir, "install.sh"))
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?m)^for user in ([a-z -]+); do$`).FindSubmatch(raw)
		if m == nil {
			t.Fatal("install.sh has no `for user in ...` loop")
		}
		users := strings.Fields(string(m[1]))
		for _, u := range []unit{api, migrate, backup} {
			if user := u.one(t, "Service", "User"); !slices.Contains(users, user) {
				t.Errorf("User=%s is not among the users install.sh creates, %q", user, users)
			}
		}
		dir := owner["VEIN_BACKUP_DIR"]
		if !regexp.MustCompile(`(?m)^install -d -m 0700 -o vein-owner -g vein-owner ` + regexp.QuoteMeta(dir) + `$`).Match(raw) {
			t.Errorf("install.sh does not create VEIN_BACKUP_DIR %s as vein-owner's, mode 0700", dir)
		}
		for _, f := range []string{"vein.env", "owner.env"} {
			if !strings.Contains(string(raw), `install -m 0600 -o root -g root "$release/deploy/$f.example" "/etc/vein/$f"`) {
				t.Errorf("install.sh does not install %s as root's, mode 0600", f)
			}
		}
	})
}

// AC-60: the backup runs every night at 02:30 in Bangkok, whatever the
// server's time zone, and a missed night runs at the next boot.
func TestAC60QA068TheBackupTimer(t *testing.T) {
	timer := readUnit(t, "vein-backup.timer")
	const want = "*-*-* 02:30:00 Asia/Bangkok"
	if got := timer.one(t, "Timer", "OnCalendar"); got != want {
		t.Errorf("OnCalendar = %s, want %s", got, want)
	}
	if got := timer.one(t, "Timer", "Persistent"); got != "true" {
		t.Errorf("Persistent = %s, want true", got)
	}
	if runtime.GOOS != "linux" {
		return
	}
	t.Run("AC-60/systemd fires it at 02:30 Bangkok time on consecutive days, read from a UTC server", func(t *testing.T) {
		if _, err := exec.LookPath("systemd-analyze"); err != nil {
			t.Fatal("systemd-analyze is not installed")
		}
		cmd := exec.Command("systemd-analyze", "calendar", "--iterations=3", timer.one(t, "Timer", "OnCalendar"))
		cmd.Env = append(os.Environ(), "TZ=UTC")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("systemd-analyze calendar: %v %s", err, out)
		}
		bkk, err := time.LoadLocation("Asia/Bangkok")
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(`(?m)(?:Next elapse|Iteration #\d+): \w+ (\d{4}-\d\d-\d\d \d\d:\d\d:\d\d) UTC$`)
		var times []time.Time
		for _, m := range re.FindAllStringSubmatch(string(out), -1) {
			at, err := time.ParseInLocation("2006-01-02 15:04:05", m[1], time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			times = append(times, at)
		}
		if len(times) != 3 {
			t.Fatalf("read %d elapses from %q, want 3", len(times), out)
		}
		for i, at := range times {
			local := at.In(bkk)
			if local.Hour() != 2 || local.Minute() != 30 || local.Second() != 0 {
				t.Errorf("elapse %v is %v in Bangkok, want 02:30:00", at, local)
			}
			if i > 0 && at.Sub(times[i-1]) != 24*time.Hour {
				t.Errorf("elapses %v and %v are not a day apart", times[i-1], at)
			}
		}
	})
}

// AC-60: the two templates read as plain KEY=VALUE lines, as systemd's
// EnvironmentFile does, every setting is one the program, backup.sh or a
// script in aws/ reads, and they carry no secret: placeholders only.
func TestAC60QA068TheEnvTemplates(t *testing.T) {
	assign := regexp.MustCompile(`^#?([A-Z][A-Z0-9_]*)=(.*)$`)
	goSrc := qa068NonTestGo(t)
	backupSh, err := os.ReadFile(filepath.Join(deployDir, "backup.sh"))
	if err != nil {
		t.Fatal(err)
	}
	// Plan 6, Task 7: aws/upload-backup.sh reads VEIN_BACKUP_BUCKET, so the
	// scripts in aws/ count as readers too (VEIN-070).
	awsScripts, err := filepath.Glob(filepath.Join(deployDir, "aws", "*.sh"))
	if err != nil || len(awsScripts) == 0 {
		t.Fatalf("src/deploy/aws/*.sh: %q, %v", awsScripts, err)
	}
	var awsSh []byte
	for _, n := range awsScripts {
		b, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		awsSh = append(awsSh, b...)
	}
	placeholder := regexp.MustCompile(`<[a-z ]+>`)
	for _, name := range []string{"vein.env.example", "owner.env.example"} {
		t.Run("AC-60/"+name, func(t *testing.T) {
			f, err := os.Open(filepath.Join(deployDir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			seen := map[string]bool{}
			sc := bufio.NewScanner(f)
			n := 0
			for sc.Scan() {
				n++
				line := sc.Text()
				if line == "" || (strings.HasPrefix(line, "#") && !assign.MatchString(line)) {
					continue
				}
				m := assign.FindStringSubmatch(line)
				if m == nil {
					t.Errorf("line %d %q is not KEY=VALUE", n, line)
					continue
				}
				key, value, commented := m[1], m[2], strings.HasPrefix(line, "#")
				if strings.ContainsAny(placeholder.ReplaceAllString(value, "x"), "\"'`$\\ \t") {
					t.Errorf("line %d: %s's value %q has quotes, $, a backslash or a space, which systemd reads specially", n, key, value)
				}
				if !commented {
					if seen[key] {
						t.Errorf("line %d: %s is set twice", n, key)
					}
					seen[key] = true
				}
				if key != "PGPASSFILE" && !bytes.Contains(goSrc, []byte(`"`+key+`"`)) && !bytes.Contains(backupSh, []byte(key)) && !bytes.Contains(awsSh, []byte(key)) {
					t.Errorf("line %d: nothing reads %s", n, key)
				}
				// No secret: a secret-like setting is commented out and
				// empty; no URL carries a password; every host, domain and
				// address is a placeholder.
				if regexp.MustCompile(`SECRET|PASSWORD|TOKEN|_KEY$`).MatchString(key) && (!commented || value != "") {
					t.Errorf("line %d: %s carries a value", n, key)
				}
				if strings.Contains(value, "://") {
					u, err := url.Parse(value)
					if err != nil {
						// url.Parse refuses the placeholder host; read it by hand.
						u, err = url.Parse(placeholder.ReplaceAllString(value, "placeholder"))
					}
					if err != nil || u.User == nil {
						t.Errorf("line %d: %s = %q is not a URL with a role (%v)", n, key, value, err)
						continue
					}
					if _, set := u.User.Password(); set {
						t.Errorf("line %d: %s carries a password", n, key)
					}
					if !strings.Contains(value, "@<database host>:") {
						t.Errorf("line %d: %s's host is not the <database host> placeholder", n, key)
					}
				}
				if strings.Contains(value, "@") && !strings.Contains(value, "://") && !placeholder.MatchString(value) {
					t.Errorf("line %d: %s = %q looks like a real address", n, key, value)
				}
				if regexp.MustCompile(`[A-Za-z0-9+_-]{32,}`).MatchString(value) {
					t.Errorf("line %d: %s = %q has a long token", n, key, value)
				}
			}
			if err := sc.Err(); err != nil {
				t.Fatal(err)
			}
			raw, _ := os.ReadFile(filepath.Join(deployDir, name))
			for _, p := range placeholder.FindAllString(string(raw), -1) {
				if !slices.Contains([]string{"<database host>", "<base domain>", "<operations email>", "<password>"}, p) {
					t.Errorf("unknown placeholder %s", p)
				}
			}
			if regexp.MustCompile(`:vein_(app|owner):[^<\s]`).Match(raw) {
				t.Error("a pgpass example line carries something other than the <password> placeholder")
			}
		})
	}
}

// qa068NonTestGo is the text of vein-api's non-test Go files.
func qa068NonTestGo(t *testing.T) []byte {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var all []byte
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		b, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, b...)
	}
	return all
}

// AC-60: build-release.sh refuses any architecture but amd64 and arm64 with
// its usage, exit 2, before it builds or writes anything.
func TestAC60QA068BuildReleaseRefusesABadArchitecture(t *testing.T) {
	repo := qa068RepoRoot(t)
	script := filepath.Join(repo, "src", "deploy", "build-release.sh")
	_, distBefore := os.Stat(filepath.Join(repo, "dist"))
	for _, args := range [][]string{nil, {""}, {"386"}, {"x86_64"}, {"aarch64"}, {"ARM64"}, {"arm"}, {" amd64"}, {"amd64 "}, {"amd64;true"}, {"../amd64"}} {
		t.Run("AC-60/"+strings.Join(append([]string{"args"}, args...), " "), func(t *testing.T) {
			cmd := exec.Command(script, args...)
			cmd.Dir = t.TempDir()
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
				t.Errorf("exit = %v, want 2", err)
			}
			if stdout.String() != "" || stderr.String() != "usage: build-release.sh amd64|arm64\n" {
				t.Errorf("stdout %q, stderr %q; want only the usage on stderr", stdout.String(), stderr.String())
			}
		})
	}
	if _, err := os.Stat(filepath.Join(repo, "dist")); errors.Is(distBefore, fs.ErrNotExist) && err == nil {
		t.Error("a refused build created dist/")
	}
}
