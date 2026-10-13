package main

// Regression tests for build-release.sh and the one-shot units (VEIN-068,
// round 2). build-release.sh runs from a scratch root whose go, pnpm and
// git are stubs, so it builds in seconds and dist/ lands in the scratch
// root, never in the repository.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// releaseStubs stand in for the tools build-release.sh builds with.
var releaseStubs = map[string]string{
	"git":  "#!/bin/sh\necho v9.9.9-test\n",
	"pnpm": "#!/bin/sh\nexit 0\n",
	// go writes a stand-in binary at -o, or fails when STUB_GO_FAIL is set.
	"go": `#!/bin/sh
[ -z "${STUB_GO_FAIL:-}" ] || exit 1
while [ $# -gt 0 ]; do
	if [ "$1" = -o ]; then printf 'vein-api\n' > "$2"; fi
	shift
done
`,
}

// releaseRoot makes a scratch repository root holding a copy of
// src/deploy, a prebuilt src/web/out and a bin/ of stubs. With
// noSHA256Sum, bin/ also links every other command on PATH except
// sha256sum, and PATH is bin/ alone, as on stock macOS.
func releaseRoot(t *testing.T, noSHA256Sum bool) (root, path string) {
	t.Helper()
	root = t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "src", "deploy"), os.DirFS(deployDir)); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"src/web/out", "src/server", "bin"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "src/web/out/index.html"), []byte("<!doctype html>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	for name, body := range releaseStubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	path = bin + ":" + os.Getenv("PATH")
	if !noSHA256Sum {
		return root, path
	}
	if _, err := exec.LookPath("shasum"); err != nil {
		t.Fatal("shasum is not installed")
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			link := filepath.Join(bin, e.Name())
			if e.Name() == "sha256sum" || e.IsDir() {
				continue
			}
			if _, err := os.Lstat(link); err == nil {
				continue // a stub, or an earlier PATH entry's
			}
			if err := os.Symlink(filepath.Join(dir, e.Name()), link); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root, bin
}

// buildRelease runs the scratch root's build-release.sh for amd64.
func buildRelease(t *testing.T, root, path string, env ...string) (code int, stdout, stderr string) {
	t.Helper()
	cmd := exec.Command("sh", filepath.Join(root, "src/deploy/build-release.sh"), "amd64")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "PATH="+path)
	cmd.Env = append(cmd.Env, env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatal(err)
	}
	return code, out.String(), errb.String()
}

// archiveModes reads an archive's regular files' modes, by path.
func archiveModes(t *testing.T, archive string) map[string]fs.FileMode {
	t.Helper()
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	modes := map[string]fs.FileMode{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return modes
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			modes[h.Name] = fs.FileMode(h.Mode).Perm()
		}
	}
}

func TestAC60BuildReleaseOnAnyMaintainersMachine(t *testing.T) {
	const name = "vein-v9.9.9-test-linux-amd64"

	t.Run("AC-60/without sha256sum, shasum writes the same checksum line, and sha256sum -c accepts it", func(t *testing.T) {
		root, path := releaseRoot(t, true)
		if _, err := exec.LookPath(filepath.Join(path, "sha256sum")); err == nil {
			t.Fatal("sha256sum is still on the scratch PATH")
		}
		code, stdout, stderr := buildRelease(t, root, path)
		if code != 0 {
			t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		body, err := os.ReadFile(filepath.Join(root, "dist", name+".tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(body)
		want := hex.EncodeToString(sum[:]) + "  " + name + ".tar.gz\n"
		got, err := os.ReadFile(filepath.Join(root, "dist", name+".tar.gz.sha256"))
		if err != nil || string(got) != want {
			t.Errorf("checksum file = %q, %v; want %q", got, err, want)
		}
		check := exec.Command("sha256sum", "-c", name+".tar.gz.sha256")
		check.Dir = filepath.Join(root, "dist")
		if out, err := check.CombinedOutput(); err != nil {
			t.Errorf("sha256sum -c = %q, %v", out, err)
		}
		entries, _ := os.ReadDir(filepath.Join(root, "dist"))
		if len(entries) != 2 {
			t.Errorf("dist/ holds %d entries, want the archive and its checksum", len(entries))
		}
	})

	t.Run("AC-60/a failed build leaves no stage directory and no archive", func(t *testing.T) {
		root, path := releaseRoot(t, false)
		code, _, _ := buildRelease(t, root, path, "STUB_GO_FAIL=1")
		if code == 0 {
			t.Fatal("build-release.sh succeeded with a failing go build")
		}
		entries, err := os.ReadDir(filepath.Join(root, "dist"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		for _, e := range entries {
			t.Errorf("dist/ still holds %s", e.Name())
		}
	})

	t.Run("AC-60/the binary and the scripts ship executable even when git lost the bit", func(t *testing.T) {
		root, path := releaseRoot(t, false)
		for _, s := range []string{"backup.sh", "restore.sh", "install.sh"} {
			if err := os.Chmod(filepath.Join(root, "src/deploy", s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if code, _, stderr := buildRelease(t, root, path); code != 0 {
			t.Fatalf("exit %d\n%s", code, stderr)
		}
		modes := archiveModes(t, filepath.Join(root, "dist", name+".tar.gz"))
		for _, f := range []string{"bin/vein-api", "deploy/backup.sh", "deploy/restore.sh", "deploy/install.sh"} {
			if got := modes[name+"/"+f]; got != 0o755 {
				t.Errorf("%s has mode %04o, want 0755", f, got)
			}
		}
	})

	t.Run("AC-60/under umask 077 the archive's files are still readable by all", func(t *testing.T) {
		root, path := releaseRoot(t, false)
		cmd := exec.Command("sh", "-c", `umask 077 && exec sh "$0" amd64`, filepath.Join(root, "src/deploy/build-release.sh"))
		cmd.Env = append(os.Environ(), "PATH="+path)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		for f, m := range archiveModes(t, filepath.Join(root, "dist", name+".tar.gz")) {
			if m&0o044 != 0o044 {
				t.Errorf("%s has mode %04o, want it readable by all", f, m)
			}
		}
	})
}

func TestAC60TheOneShotsCannotHang(t *testing.T) {
	for _, tc := range []struct{ unit, timeout string }{
		{"vein-migrate.service", "15min"},
		{"vein-backup.service", "2h"},
	} {
		t.Run("AC-60/"+tc.unit+" is stopped after "+tc.timeout+", sandboxed, with no capability", func(t *testing.T) {
			u := readUnit(t, tc.unit)
			for _, kv := range [][2]string{
				{"TimeoutStartSec", tc.timeout}, {"UMask", "0077"},
				{"CapabilityBoundingSet", ""}, {"PrivateDevices", "yes"},
				{"ProtectKernelTunables", "yes"}, {"ProtectKernelModules", "yes"}, {"ProtectControlGroups", "yes"},
				{"RestrictAddressFamilies", "AF_INET AF_INET6 AF_UNIX"},
			} {
				if got := u.one(t, "Service", kv[0]); got != kv[1] {
					t.Errorf("%s = %q, want %q", kv[0], got, kv[1])
				}
			}
		})
	}
}
