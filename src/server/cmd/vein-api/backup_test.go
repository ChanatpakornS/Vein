package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The deployment's backup scripts, from this package's directory.
const (
	backupScript  = "../../../deploy/backup.sh"
	restoreScript = "../../../deploy/restore.sh"
)

// runScript runs script with args and env added to the environment, and
// returns its standard output and its standard error.
func runScript(t *testing.T, script string, env []string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(script, args...)
	cmd.Env = append(os.Environ(), env...)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// AC-60: a night's backup restores into an empty database that vein-api
// serves at once, with the organisations and audit log the backup held, so
// a lost database is recovered from the last dump.
func TestAC60ABackupRestoresIntoAnEmptyDatabase(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	p := newProduction(t, admin, testdb.New(t))
	pgBin := filepath.Dir(pgTool(t, admin, "pg_dump"))
	if filepath.Dir(pgTool(t, admin, "pg_restore")) != pgBin {
		t.Fatal("pg_dump and pg_restore come from different directories")
	}

	source := p.database(t, admin)
	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(source)})); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := runBounded(t, []string{"create-org", "-name", "Wattana Hospital", "-slug", "wattana",
		"-admin-staff-id", "A0001", "-admin-name", "Somchai Jaidee"},
		envOf(map[string]string{"VEIN_DATABASE_URL": p.appURL(source)})); err != nil {
		t.Fatalf("create-org: %v", err)
	}

	dir := t.TempDir()
	// Two older dumps, of which VEIN_BACKUP_KEEP=2 keeps only the newer.
	for _, old := range []string{"vein-20260101T000000Z.dump", "vein-20260102T000000Z.dump"} {
		if err := os.WriteFile(filepath.Join(dir, old), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	uploaded := filepath.Join(t.TempDir(), "uploaded")
	upload := filepath.Join(t.TempDir(), "upload")
	if err := os.WriteFile(upload, []byte("#!/bin/sh\necho \"$1\" > "+uploaded+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := []string{"VEIN_MIGRATE_URL=" + p.ownerURL(source), "VEIN_BACKUP_DIR=" + dir, "VEIN_BACKUP_KEEP=2",
		"VEIN_BACKUP_UPLOAD=" + upload, "VEIN_PG_BIN=" + pgBin}
	out, errOut, err := runScript(t, backupScript, env)
	if err != nil {
		t.Fatalf("backup.sh: %v\n%s", err, errOut)
	}
	dump := strings.TrimSpace(out)

	t.Run("AC-60/the dump is private, the oldest beyond the count go, and the dump is handed on", func(t *testing.T) {
		info, err := os.Stat(dump)
		if err != nil || info.Mode().Perm() != 0o600 || info.Size() == 0 {
			t.Fatalf("dump %s: %v, %v; want a non-empty file only its owner reads", dump, info, err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		if want := []string{"vein-20260102T000000Z.dump", filepath.Base(dump)}; !slices.Equal(names, want) {
			t.Errorf("backup dir holds %q, want %q", names, want)
		}
		if got, err := os.ReadFile(uploaded); err != nil || strings.TrimSpace(string(got)) != dump {
			t.Errorf("VEIN_BACKUP_UPLOAD got %q, %v; want %s", got, err, dump)
		}
	})

	t.Run("AC-60/a dump that fails leaves no file behind and says so", func(t *testing.T) {
		bad := filepath.Join(t.TempDir(), "bad")
		_, errOut, err := runScript(t, backupScript, []string{"VEIN_MIGRATE_URL=" + p.ownerURL("vein_scratch_missing"),
			"VEIN_BACKUP_DIR=" + bad, "VEIN_PG_BIN=" + pgBin})
		if err == nil || !strings.Contains(errOut, "vein_scratch_missing") {
			t.Fatalf("backup.sh of a missing database = %v, %s; want it to fail", err, errOut)
		}
		if entries, _ := os.ReadDir(bad); len(entries) != 0 {
			t.Errorf("a failed dump left %v", entries)
		}
	})

	restored := p.database(t, admin)
	restoreEnv := []string{"VEIN_RESTORE_URL=" + p.ownerURL(restored), "VEIN_PG_BIN=" + pgBin}
	if _, errOut, err := runScript(t, restoreScript, restoreEnv, dump); err != nil {
		t.Fatalf("restore.sh: %v\n%s", err, errOut)
	}

	t.Run("AC-60/vein-api serves the restored database, which holds what the backup held", func(t *testing.T) {
		if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(restored)})); err != nil {
			t.Fatalf("migrate on the restored database: %v", err)
		}
		owner, err := db.Open(ctx, p.ownerURL(restored))
		if err != nil {
			t.Fatal(err)
		}
		defer owner.Close()
		if got := appliedVersions(t, owner); !slices.Equal(got, db.Versions()) {
			t.Errorf("restored migrations = %q, want %q", got, db.Versions())
		}
		var events int
		if err := owner.QueryRow(ctx, "SELECT count(*) FROM audit_events").Scan(&events); err != nil || events == 0 {
			t.Errorf("restored audit events = %d, %v; want create-org's", events, err)
		}
		pool, err := db.OpenApp(ctx, p.appURL(restored))
		if err != nil {
			t.Fatalf("OpenApp on the restored database: %v", err)
		}
		defer pool.Close()
		if _, err := org.IDBySlug(ctx, pool, "wattana"); err != nil {
			t.Errorf("the restored database has no organisation at wattana: %v", err)
		}
	})

	t.Run("AC-60/a restore never merges into a database that holds anything", func(t *testing.T) {
		_, errOut, err := runScript(t, restoreScript, restoreEnv, dump)
		if err == nil || !strings.Contains(errOut, "not empty") {
			t.Errorf("a second restore = %v, %s; want it refused", err, errOut)
		}
	})
}
