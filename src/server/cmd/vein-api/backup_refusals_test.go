package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// exitCode is the exit code of a script run by runScript, or fails the test
// when the script could not be run at all.
func exitCode(t *testing.T, err error) int {
	t.Helper()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	default:
		t.Fatalf("run script: %v", err)
		return -1
	}
}

// dirNames lists dir's entry names, sorted.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names
}

// touch creates empty files named names in dir.
func touch(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// fakePgBin makes a directory whose pg_dump is the shell script body and
// whose pg_restore is the real one, and returns it.
func fakePgBin(t *testing.T, pgBin, body string) string {
	t.Helper()
	fake := t.TempDir()
	if err := os.WriteFile(filepath.Join(fake, "pg_dump"), []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(pgBin, "pg_restore"), filepath.Join(fake, "pg_restore")); err != nil {
		t.Fatal(err)
	}
	return fake
}

// The fake pg_dump's way to find the file it is told to write.
const fakeDumpFile = "for a; do case $a in --file=*) f=${a#--file=};; esac; done\n"

// AC-60: backup.sh keeps only whole dumps, so a bad night's run never
// counts toward VEIN_BACKUP_KEEP or pushes a good dump out.
func TestAC60BackupKeepsOnlyWholeDumps(t *testing.T) {
	admin := testdb.Admin(t)
	pgBin := filepath.Dir(pgTool(t, admin, "pg_dump"))
	olds := []string{"vein-20260101T000000Z.dump", "vein-20260102T000000Z.dump"}

	// refused runs backup.sh over olds and asserts it fails with code (or
	// any non-zero code when code is 0), says want, prints no path, and
	// leaves only the older dumps.
	refused := func(t *testing.T, code int, want string, env ...string) {
		t.Helper()
		dir := t.TempDir()
		touch(t, dir, olds...)
		out, errOut, err := runScript(t, backupScript, append([]string{"VEIN_BACKUP_DIR=" + dir, "VEIN_PG_BIN=" + pgBin}, env...))
		got := exitCode(t, err)
		switch {
		case code == 0 && got == 0:
			t.Error("backup.sh = exit 0, want it to fail")
		case code != 0 && got != code:
			t.Errorf("backup.sh = exit %d, want %d", got, code)
		}
		if !strings.Contains(errOut, want) {
			t.Errorf("backup.sh said %q, want it to mention %q", errOut, want)
		}
		if strings.TrimSpace(out) != "" {
			t.Errorf("a failed backup printed %q", out)
		}
		if names := dirNames(t, dir); !slices.Equal(names, olds) {
			t.Errorf("backup dir holds %q, want only %q", names, olds)
		}
	}

	for _, keep := range []string{"00", "01", "08"} {
		t.Run("AC-60/VEIN_BACKUP_KEEP="+keep+" with a leading zero is refused", func(t *testing.T) {
			refused(t, 2, "VEIN_BACKUP_KEEP", "VEIN_MIGRATE_URL=postgres://vein@127.0.0.1:1/vein", "VEIN_BACKUP_KEEP="+keep)
		})
	}

	t.Run("AC-60/a dump that pg_restore cannot list is not promoted", func(t *testing.T) {
		fake := fakePgBin(t, pgBin, fakeDumpFile+"printf 'PGDMP not a dump' > \"$f\"\n")
		refused(t, 0, "backup:", "VEIN_MIGRATE_URL=postgres://vein@127.0.0.1:1/vein", "VEIN_BACKUP_KEEP=1", "VEIN_PG_BIN="+fake)
	})

	t.Run("AC-60/a backup stopped by SIGTERM leaves no partial dump", func(t *testing.T) {
		dir := t.TempDir()
		fake := fakePgBin(t, pgBin, fakeDumpFile+"printf 'PGDMP partial' > \"$f\"\nexec sleep 30\n")
		cmd := exec.Command(backupScript)
		cmd.Env = append(os.Environ(), "VEIN_MIGRATE_URL=postgres://vein@127.0.0.1:1/vein", "VEIN_BACKUP_DIR="+dir, "VEIN_PG_BIN="+fake)
		// systemd stops a unit by signalling its whole control group, as
		// signalling the process group does here.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(10 * time.Second)
		for len(dirNames(t, dir)) == 0 && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err == nil {
			t.Error("backup.sh stopped by SIGTERM exited 0")
		}
		if names := dirNames(t, dir); len(names) != 0 {
			t.Errorf("a stopped backup left %q", names)
		}
	})

	p := newProduction(t, admin, testdb.New(t))
	source := p.database(t, admin)
	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(source)})); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	env := []string{"VEIN_MIGRATE_URL=" + p.ownerURL(source), "VEIN_PG_BIN=" + pgBin}

	t.Run("AC-60/a partial dump a stopped run left is swept before the next backup", func(t *testing.T) {
		dir := t.TempDir()
		touch(t, dir, append([]string{"vein-20260103T000000Z.dump.partial", "notes.partial"}, olds...)...)
		out, errOut, err := runScript(t, backupScript, append(env, "VEIN_BACKUP_DIR="+dir, "VEIN_BACKUP_KEEP=3"))
		if err != nil {
			t.Fatalf("backup.sh: %v\n%s", err, errOut)
		}
		want := append(append([]string{}, olds...), "notes.partial", filepath.Base(strings.TrimSpace(out)))
		slices.Sort(want)
		if names := dirNames(t, dir); !slices.Equal(names, want) {
			t.Errorf("backup dir holds %q, want %q", names, want)
		}
	})

	t.Run("AC-60/a failed upload names the dump it kept", func(t *testing.T) {
		dir := t.TempDir()
		upload := filepath.Join(t.TempDir(), "upload")
		if err := os.WriteFile(upload, []byte("#!/bin/sh\nexit 3\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		out, errOut, err := runScript(t, backupScript, append(env, "VEIN_BACKUP_DIR="+dir, "VEIN_BACKUP_UPLOAD="+upload))
		if code := exitCode(t, err); code != 3 {
			t.Errorf("backup.sh with an upload that exits 3 = exit %d, want 3", code)
		}
		if strings.TrimSpace(out) != "" {
			t.Errorf("a failed upload printed %q on stdout", out)
		}
		names := dirNames(t, dir)
		if len(names) != 1 || !strings.Contains(errOut, filepath.Join(dir, names[0])) {
			t.Errorf("backup dir holds %q and backup.sh said %q; want the kept dump named", names, errOut)
		}
	})
}

// AC-60: restore.sh refuses a target that holds any object, not only a
// table, so a dump is never merged in beside something else.
func TestAC60RestoreRefusesATargetHoldingAnything(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	p := newProduction(t, admin, testdb.New(t))
	pgBin := filepath.Dir(pgTool(t, admin, "pg_dump"))
	source := p.database(t, admin)
	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(source)})); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	out, errOut, err := runScript(t, backupScript, []string{"VEIN_MIGRATE_URL=" + p.ownerURL(source),
		"VEIN_BACKUP_DIR=" + t.TempDir(), "VEIN_PG_BIN=" + pgBin})
	if err != nil {
		t.Fatalf("backup.sh: %v\n%s", err, errOut)
	}
	dump := strings.TrimSpace(out)

	for _, tc := range []struct{ name, stmt string }{
		{"a type", "CREATE TYPE public.stray AS ENUM ('a')"},
		{"a domain", "CREATE DOMAIN public.stray AS int"},
		{"an empty schema of its own", "CREATE SCHEMA stray"},
		{"a function in a schema of its own", "CREATE SCHEMA stray; CREATE FUNCTION stray.f() RETURNS int LANGUAGE sql AS 'SELECT 1'"},
	} {
		t.Run("AC-60/a database holding only "+tc.name+" is refused", func(t *testing.T) {
			target := p.database(t, admin)
			owner, err := db.Open(ctx, p.ownerURL(target))
			if err != nil {
				t.Fatal(err)
			}
			defer owner.Close()
			if _, err := owner.Exec(ctx, tc.stmt); err != nil {
				t.Fatal(err)
			}
			_, errOut, err := runScript(t, restoreScript, []string{"VEIN_RESTORE_URL=" + p.ownerURL(target), "VEIN_PG_BIN=" + pgBin}, dump)
			if exitCode(t, err) == 0 || !strings.Contains(errOut, "not empty") {
				t.Errorf("restore.sh = %v, %s; want it refused as not empty", err, errOut)
			}
			var migrations *string
			if err := owner.QueryRow(ctx, "SELECT to_regclass('public.schema_migrations')::text").Scan(&migrations); err != nil || migrations != nil {
				t.Errorf("schema_migrations after the refusal = %v, %v; want none", migrations, err)
			}
		})
	}
}
