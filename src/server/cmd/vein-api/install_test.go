package main

// Regression tests for install.sh (VEIN-068, round 2). They run the real
// script, unchanged, in a private mount namespace in which /opt and
// /var/backups are scratch directories and /etc is an overlay whose
// writes land in a scratch directory, so the host's /opt, /etc and
// /var/backups are never written. systemctl, useradd and sleep are stubs
// on PATH: no unit is installed into the host's systemd, started or
// enabled, and no user is added to the host.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// installHost is one scratch server for install.sh.
type installHost struct {
	dir string // the scratch root
}

// installStubs are the commands install.sh would otherwise run on the host.
var installStubs = map[string]string{
	// systemctl logs each call. Starting vein-migrate also logs where
	// /opt/vein/current points then, and exits STUB_MIGRATE_RC;
	// is-active exits STUB_API_ACTIVE_RC.
	"systemctl": `#!/bin/sh
echo "$*" >> "$STUB_LOG"
case "$1 $2" in
"start vein-migrate.service")
	echo "migrate-current $(readlink /opt/vein/current)" >> "$STUB_LOG"
	exit "${STUB_MIGRATE_RC:-0}"
	;;
"is-active "*) exit "${STUB_API_ACTIVE_RC:-0}" ;;
esac
exit 0
`,
	// useradd adds the user, and its group, to the overlay's /etc.
	"useradd": `#!/bin/sh
for name; do :; done
uid=$((61000 + $(wc -l < /etc/passwd)))
echo "$name:x:$uid:$uid::/nonexistent:/usr/sbin/nologin" >> /etc/passwd
echo "$name:x:$uid:" >> /etc/group
echo "useradd $*" >> "$STUB_LOG"
`,
	"sleep": "#!/bin/sh\nexit 0\n",
}

// installWrapper enters the scratch server, checks that it did, and runs
// the rest of its arguments there. INSTALL_UMASK, if set, is the umask
// install.sh starts with.
const installWrapper = `set -eu
s=$1
shift
mount --bind "$s/opt" /opt
mount --bind "$s/backups" /var/backups
mount -t overlay overlay -o "lowerdir=/etc,upperdir=$s/etc-upper,workdir=$s/etc-work" /etc
[ -e /opt/.vein-scratch ] && [ -e /var/backups/.vein-scratch ] && [ -e /etc/.vein-scratch ] || exit 99
[ -z "${INSTALL_UMASK:-}" ] || umask "$INSTALL_UMASK"
exec "$@"
`

// newInstallHost makes a scratch server, or skips where one cannot be
// made: it needs Linux, root and unshare.
func newInstallHost(t *testing.T) *installHost {
	t.Helper()
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		t.Skip("install.sh runs in a private mount namespace, which needs Linux and root")
	}
	if _, err := exec.LookPath("unshare"); err != nil {
		t.Skip("unshare is not installed")
	}
	h := &installHost{dir: t.TempDir()}
	for _, d := range []string{"opt", "backups", "etc-upper", "etc-work", "bin", "src"} {
		if err := os.MkdirAll(filepath.Join(h.dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []string{"opt", "backups", "etc-upper"} {
		if err := os.WriteFile(filepath.Join(h.dir, m, ".vein-scratch"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range installStubs {
		if err := os.WriteFile(filepath.Join(h.dir, "bin", name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// opt, etc and backups are the scratch server's /opt, /etc (its writes
// only) and /var/backups.
func (h *installHost) opt(p string) string     { return filepath.Join(h.dir, "opt", p) }
func (h *installHost) etc(p string) string     { return filepath.Join(h.dir, "etc-upper", p) }
func (h *installHost) backups(p string) string { return filepath.Join(h.dir, "backups", p) }

// unpack lays out a release of version, as build-release.sh's archive
// unpacks, with the real deploy/ and a stand-in vein-api that prints
// marker, and returns its directory.
func (h *installHost) unpack(t *testing.T, version, marker string) string {
	t.Helper()
	dir, err := os.MkdirTemp(filepath.Join(h.dir, "src"), "unpack")
	if err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(dir, "vein-"+version+"-linux-amd64")
	if err := os.CopyFS(filepath.Join(rel, "deploy"), os.DirFS(deployDir)); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"VERSION":        version + "\n",
		"bin/vein-api":   "#!/bin/sh\necho " + marker + "\n",
		"web/index.html": "<!doctype html>" + marker + "\n",
	} {
		p := filepath.Join(rel, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return rel
}

// installRun is one run of install.sh.
type installRun struct {
	code           int
	stdout, stderr string
	systemctl      []string // the systemctl stub's log for this run
}

// run runs script, install.sh's path as the scratch server sees it, with
// env added to the environment.
func (h *installHost) run(t *testing.T, script string, env ...string) installRun {
	t.Helper()
	log := filepath.Join(h.dir, "systemctl.log")
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("unshare", "--mount", "--propagation", "private", "sh", "-c", installWrapper, "sh", h.dir, "sh", script)
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(h.dir, "bin")+":"+os.Getenv("PATH"), "STUB_LOG="+log)
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	r := installRun{stdout: stdout.String(), stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		r.code = exit.ExitCode()
	default:
		t.Fatalf("run install.sh: %v", err)
	}
	if r.code == 99 {
		t.Fatalf("the scratch server was not entered; install.sh did not run\n%s", r.stderr)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if s := strings.TrimSpace(string(raw)); s != "" {
		r.systemctl = strings.Split(s, "\n")
	}
	return r
}

// uid is user's id on the scratch server.
func (h *installHost) uid(t *testing.T, user string) int {
	t.Helper()
	f, err := os.Open(h.etc("passwd"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) > 2 && fields[0] == user {
			id, err := strconv.Atoi(fields[2])
			if err != nil {
				t.Fatal(err)
			}
			return id
		}
	}
	t.Fatalf("no user %s on the scratch server", user)
	return 0
}

// fill fills in the env files the first run copied, as the README's
// human step does, leaving the comments as they are, and writes each
// role's password file, owned by its user, mode 0600.
func (h *installHost) fill(t *testing.T) {
	t.Helper()
	for _, f := range []string{"vein.env", "owner.env"} {
		raw, err := os.ReadFile(h.etc("vein/" + f))
		if err != nil {
			t.Fatal(err)
		}
		fill := strings.NewReplacer("<database host>", "db.vein.example", "<base domain>", "vein.example",
			"<operations email>", "ops@vein.example")
		lines := strings.SplitAfter(string(raw), "\n")
		for i, l := range lines {
			if !strings.HasPrefix(l, "#") {
				lines[i] = fill.Replace(l)
			}
		}
		if err := os.WriteFile(h.etc("vein/"+f), []byte(strings.Join(lines, "")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.pgpass(t, "app.pgpass", "vein", 0o600)
	h.pgpass(t, "owner.pgpass", "vein-owner", 0o600)
}

// pgpass writes /etc/vein/<name>, owned by user, with mode.
func (h *installHost) pgpass(t *testing.T, name, user string, mode fs.FileMode) {
	t.Helper()
	p := h.etc("vein/" + name)
	if err := os.WriteFile(p, []byte("db.vein.example:5432:vein:role:secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(p, h.uid(t, user), h.uid(t, user)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

// current is where the scratch server's /opt/vein/current points, or "".
func (h *installHost) current(t *testing.T) string {
	t.Helper()
	p, err := os.Readlink(h.opt("vein/current"))
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// served is what the installed release of version's vein-api prints.
func (h *installHost) served(t *testing.T, version string) string {
	t.Helper()
	raw, err := os.ReadFile(h.opt("vein/releases/" + version + "/bin/vein-api"))
	if err != nil {
		t.Fatalf("release %s: %v", version, err)
	}
	return strings.TrimPrefix(strings.TrimSpace(string(raw)), "#!/bin/sh\necho ")
}

// installed returns a scratch server on which release v1, printing
// marker, is installed and running, as after the human install step.
func installed(t *testing.T, marker string) *installHost {
	t.Helper()
	h := newInstallHost(t)
	rel := h.unpack(t, "v1", marker)
	if r := h.run(t, filepath.Join(rel, "deploy/install.sh")); r.code != 1 {
		t.Fatalf("first run = %d, want 1 (fill in the env files)\n%s", r.code, r.stderr)
	}
	h.fill(t)
	if r := h.run(t, filepath.Join(rel, "deploy/install.sh")); r.code != 0 {
		t.Fatalf("install v1 = %d, want 0\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
	}
	return h
}

// leftovers lists the releases directory's entries other than versions.
func (h *installHost) leftovers(t *testing.T, versions ...string) []string {
	t.Helper()
	entries, err := os.ReadDir(h.opt("vein/releases"))
	if err != nil {
		t.Fatal(err)
	}
	var extra []string
	for _, e := range entries {
		if !slices.Contains(versions, e.Name()) {
			extra = append(extra, e.Name())
		}
	}
	return extra
}

func TestAC60InstallShInstallsAndRunsARelease(t *testing.T) {
	t.Run("AC-60/a fresh install migrates, then enables the timer and restarts vein-api, and checks it is up", func(t *testing.T) {
		h := installed(t, "one")
		if got := h.current(t); got != "/opt/vein/releases/v1" {
			t.Errorf("current = %q, want /opt/vein/releases/v1", got)
		}
		if got := h.served(t, "v1"); got != "one" {
			t.Errorf("releases/v1 serves %q, want one", got)
		}
		log, _ := os.ReadFile(filepath.Join(h.dir, "systemctl.log"))
		want := "daemon-reload\nstart vein-migrate.service\nmigrate-current /opt/vein/releases/v1\n" +
			"enable --now vein-backup.timer\nenable vein-api.service\nrestart vein-api.service\nis-active --quiet vein-api.service\n"
		if string(log) != want {
			t.Errorf("systemctl calls:\n%s\nwant:\n%s", log, want)
		}
		for _, u := range []string{"vein-api.service", "vein-migrate.service", "vein-backup.service", "vein-backup.timer"} {
			if _, err := os.Stat(h.etc("systemd/system/" + u)); err != nil {
				t.Errorf("unit %s not installed: %v", u, err)
			}
		}
		if extra := h.leftovers(t, "v1"); len(extra) > 0 {
			t.Errorf("releases/ also holds %q", extra)
		}
	})

	t.Run("AC-60/vein-api not active after the restart is reported, not called running", func(t *testing.T) {
		h := installed(t, "one")
		r := h.run(t, h.unpack(t, "v2", "two")+"/deploy/install.sh", "STUB_API_ACTIVE_RC=3")
		if r.code == 0 || strings.Contains(r.stdout, "is running") {
			t.Errorf("exit %d, stdout %q: want a failure and no claim that it runs", r.code, r.stdout)
		}
		if !strings.Contains(r.stderr, "journalctl -u vein-api") {
			t.Errorf("stderr = %q, want it to point at the journal", r.stderr)
		}
	})
}

func TestAC60InstallShRollsBackAFailedMigrate(t *testing.T) {
	t.Run("AC-60/a failed migrate points current back at the previous release and leaves vein-api alone", func(t *testing.T) {
		h := installed(t, "one")
		r := h.run(t, h.unpack(t, "v2", "two")+"/deploy/install.sh", "STUB_MIGRATE_RC=1")
		if r.code != 1 {
			t.Fatalf("exit %d, want 1\n%s", r.code, r.stderr)
		}
		if !slices.Contains(r.systemctl, "migrate-current /opt/vein/releases/v2") {
			t.Errorf("migrate did not run against v2: %q", r.systemctl)
		}
		if got := h.current(t); got != "/opt/vein/releases/v1" {
			t.Errorf("current = %q after the failed migrate, want /opt/vein/releases/v1", got)
		}
		for _, c := range r.systemctl {
			if strings.Contains(c, "vein-api") || strings.Contains(c, "enable") {
				t.Errorf("systemctl %s after the failed migrate", c)
			}
		}
		if !strings.Contains(r.stderr, "/opt/vein/releases/v1") {
			t.Errorf("stderr = %q, want it to name the release current is back on", r.stderr)
		}
	})

	t.Run("AC-60/a failed migrate on a reinstall of the live version restores the live release", func(t *testing.T) {
		h := installed(t, "one")
		r := h.run(t, h.unpack(t, "v1", "one-rebuilt")+"/deploy/install.sh", "STUB_MIGRATE_RC=1")
		if r.code != 1 {
			t.Fatalf("exit %d, want 1\n%s", r.code, r.stderr)
		}
		if got := h.current(t); got != "/opt/vein/releases/v1" {
			t.Errorf("current = %q, want /opt/vein/releases/v1", got)
		}
		if got := h.served(t, "v1"); got != "one" {
			t.Errorf("releases/v1 serves %q after the failed migrate, want the live one", got)
		}
		if extra := h.leftovers(t, "v1"); len(extra) > 0 {
			t.Errorf("releases/ also holds %q", extra)
		}
	})

	t.Run("AC-60/a failed first migrate leaves no current release", func(t *testing.T) {
		h := newInstallHost(t)
		rel := h.unpack(t, "v1", "one")
		h.run(t, rel+"/deploy/install.sh")
		h.fill(t)
		if r := h.run(t, rel+"/deploy/install.sh", "STUB_MIGRATE_RC=1"); r.code != 1 {
			t.Fatalf("exit %d, want 1\n%s", r.code, r.stderr)
		}
		if got := h.current(t); got != "" {
			t.Errorf("current = %q, want none", got)
		}
	})
}

func TestAC60InstallShKeepsTheLiveRelease(t *testing.T) {
	for _, tc := range []struct{ name, script string }{
		{"AC-60/rerun from the installed release, to roll back or repeat, keeps it", "/opt/vein/releases/v1/deploy/install.sh"},
		{"AC-60/rerun through /opt/vein/current keeps the live release", "/opt/vein/current/deploy/install.sh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := installed(t, "one")
			if r := h.run(t, tc.script); r.code != 0 {
				t.Fatalf("exit %d, want 0\n%s", r.code, r.stderr)
			}
			if got := h.served(t, "v1"); got != "one" {
				t.Errorf("releases/v1 serves %q, want one", got)
			}
			if got := h.current(t); got != "/opt/vein/releases/v1" {
				t.Errorf("current = %q", got)
			}
			if extra := h.leftovers(t, "v1"); len(extra) > 0 {
				t.Errorf("releases/ also holds %q", extra)
			}
		})
	}

	t.Run("AC-60/rolling back by running an older installed release's install.sh switches current to it", func(t *testing.T) {
		h := installed(t, "one")
		if r := h.run(t, h.unpack(t, "v2", "two")+"/deploy/install.sh"); r.code != 0 {
			t.Fatalf("install v2 = %d\n%s", r.code, r.stderr)
		}
		if r := h.run(t, "/opt/vein/releases/v1/deploy/install.sh"); r.code != 0 {
			t.Fatalf("roll back = %d\n%s", r.code, r.stderr)
		}
		if got := h.current(t); got != "/opt/vein/releases/v1" {
			t.Errorf("current = %q, want /opt/vein/releases/v1", got)
		}
		if h.served(t, "v1") != "one" || h.served(t, "v2") != "two" {
			t.Errorf("releases changed: v1 %q, v2 %q", h.served(t, "v1"), h.served(t, "v2"))
		}
	})

	t.Run("AC-60/reinstalling the live version from a new unpack replaces it whole", func(t *testing.T) {
		h := installed(t, "one")
		if r := h.run(t, h.unpack(t, "v1", "one-rebuilt")+"/deploy/install.sh"); r.code != 0 {
			t.Fatalf("exit %d\n%s", r.code, r.stderr)
		}
		if got := h.served(t, "v1"); got != "one-rebuilt" {
			t.Errorf("releases/v1 serves %q, want one-rebuilt", got)
		}
		if extra := h.leftovers(t, "v1"); len(extra) > 0 {
			t.Errorf("releases/ also holds %q", extra)
		}
	})
}

func TestAC60InstallShRefusesUnfinishedSettings(t *testing.T) {
	t.Run("AC-60/env files that still hold a placeholder are refused before current moves", func(t *testing.T) {
		for _, f := range []string{"vein.env", "owner.env"} {
			t.Run(f, func(t *testing.T) {
				h := newInstallHost(t)
				rel := h.unpack(t, "v1", "one")
				h.run(t, rel+"/deploy/install.sh")
				h.fill(t)
				raw, _ := os.ReadFile(h.etc("vein/" + f))
				raw = bytes.Replace(raw, []byte("db.vein.example"), []byte("<database host>"), 1)
				if err := os.WriteFile(h.etc("vein/"+f), raw, 0o600); err != nil {
					t.Fatal(err)
				}
				r := h.run(t, rel+"/deploy/install.sh")
				if r.code != 1 || !strings.Contains(r.stderr, "/etc/vein/"+f) || !strings.Contains(r.stderr, "<...>") {
					t.Errorf("exit %d, stderr %q: want 1, naming /etc/vein/%s and its placeholders", r.code, r.stderr, f)
				}
				if got := h.current(t); got != "" {
					t.Errorf("current = %q, want none", got)
				}
				if len(r.systemctl) > 0 {
					t.Errorf("systemctl ran: %q", r.systemctl)
				}
			})
		}
	})

	t.Run("AC-60/a placeholder in a comment is not refused", func(t *testing.T) {
		h := installed(t, "one") // fill leaves the templates' comments, which hold placeholders
		raw, _ := os.ReadFile(h.etc("vein/vein.env"))
		if !bytes.Contains(raw, []byte("#   <database host>")) {
			t.Fatalf("vein.env's comments hold no placeholder:\n%s", raw)
		}
	})

	for _, tc := range []struct {
		name, file, owner string
		mode              fs.FileMode
	}{
		{"AC-60/vein_app's password file readable by others is refused", "app.pgpass", "vein", 0o644},
		{"AC-60/vein_app's password file readable by its group is refused", "app.pgpass", "vein", 0o640},
		{"AC-60/the owner's password file readable by others is refused", "owner.pgpass", "vein-owner", 0o604},
		{"AC-60/vein_app's password file owned by root is refused", "app.pgpass", "root", 0o600},
		{"AC-60/the owner's password file owned by vein is refused", "owner.pgpass", "vein", 0o600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := installed(t, "one")
			h.pgpass(t, tc.file, tc.owner, tc.mode)
			r := h.run(t, h.unpack(t, "v2", "two")+"/deploy/install.sh")
			if r.code != 1 || !strings.Contains(r.stderr, "/etc/vein/"+tc.file) {
				t.Errorf("exit %d, stderr %q: want 1, naming /etc/vein/%s", r.code, r.stderr, tc.file)
			}
			if got := h.current(t); got != "/opt/vein/releases/v1" {
				t.Errorf("current = %q, want it left on /opt/vein/releases/v1", got)
			}
			if len(r.systemctl) > 0 {
				t.Errorf("systemctl ran: %q", r.systemctl)
			}
		})
	}

	t.Run("AC-60/a missing password file is refused", func(t *testing.T) {
		h := installed(t, "one")
		if err := os.Remove(h.etc("vein/owner.pgpass")); err != nil {
			t.Fatal(err)
		}
		r := h.run(t, h.unpack(t, "v2", "two")+"/deploy/install.sh")
		if r.code != 1 || !strings.Contains(r.stderr, "/etc/vein/owner.pgpass") {
			t.Errorf("exit %d, stderr %q: want 1, naming /etc/vein/owner.pgpass", r.code, r.stderr)
		}
	})

	t.Run("AC-60/a password file mode 0400, its user's, is accepted", func(t *testing.T) {
		h := installed(t, "one")
		h.pgpass(t, "app.pgpass", "vein", 0o400)
		if r := h.run(t, h.unpack(t, "v2", "two")+"/deploy/install.sh"); r.code != 0 {
			t.Errorf("exit %d, want 0\n%s", r.code, r.stderr)
		}
	})
}

// ownerMode is p's owner and permission bits.
func ownerMode(t *testing.T, p string) string {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	uid := -1
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		uid = int(st.Uid)
	}
	return fmt.Sprintf("%d %04o", uid, fi.Mode().Perm())
}

func TestAC60InstallShIgnoresRootsUmask(t *testing.T) {
	t.Run("AC-60/under umask 077 the release and /opt/vein are readable by vein", func(t *testing.T) {
		h := newInstallHost(t)
		rel := h.unpack(t, "v1", "one")
		// A release unpacked under umask 077 by a non-root tar.
		if err := filepath.WalkDir(rel, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			switch {
			case d.IsDir(), strings.HasSuffix(p, ".sh"), strings.HasSuffix(p, "vein-api"):
				return os.Chmod(p, 0o700)
			default:
				return os.Chmod(p, 0o600)
			}
		}); err != nil {
			t.Fatal(err)
		}
		h.run(t, rel+"/deploy/install.sh", "INSTALL_UMASK=077")
		h.fill(t)
		if r := h.run(t, rel+"/deploy/install.sh", "INSTALL_UMASK=077"); r.code != 0 {
			t.Fatalf("exit %d\n%s", r.code, r.stderr)
		}
		for p, want := range map[string]string{
			h.opt("vein"):                              "0 0755",
			h.opt("vein/releases"):                     "0 0755",
			h.opt("vein/releases/v1"):                  "0 0755",
			h.opt("vein/releases/v1/bin"):              "0 0755",
			h.opt("vein/releases/v1/bin/vein-api"):     "0 0755",
			h.opt("vein/releases/v1/web/index.html"):   "0 0644",
			h.opt("vein/releases/v1/deploy/backup.sh"): "0 0755",
			h.etc("vein"):                              "0 0755",
			h.etc("systemd/system/vein-api.service"):   "0 0644",
			h.etc("vein/vein.env"):                     "0 0600",
			h.etc("vein/owner.env"):                    "0 0600",
		} {
			if got := ownerMode(t, p); got != want {
				t.Errorf("%s: owner and mode %s, want %s", p, got, want)
			}
		}
		if got, want := ownerMode(t, h.backups("vein")), fmt.Sprintf("%d 0700", h.uid(t, "vein-owner")); got != want {
			t.Errorf("/var/backups/vein: %s, want %s", got, want)
		}
	})

	t.Run("AC-60/an env file made by hand is set back to root's, mode 0600, on every run", func(t *testing.T) {
		h := installed(t, "one")
		p := h.etc("vein/vein.env")
		if err := os.Chown(p, h.uid(t, "vein"), h.uid(t, "vein")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
		if r := h.run(t, h.unpack(t, "v2", "two")+"/deploy/install.sh"); r.code != 0 {
			t.Fatalf("exit %d\n%s", r.code, r.stderr)
		}
		if got := ownerMode(t, p); got != "0 0600" {
			t.Errorf("vein.env: %s, want 0 0600", got)
		}
	})
}
