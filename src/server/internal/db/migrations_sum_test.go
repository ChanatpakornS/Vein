package db_test

import (
	"testing"
	"testing/fstest"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// The tests' template database is named for MigrationsSum, so a change to
// any migration, a new one or a renamed one must change it, and nothing
// else may.
func TestMigrationsSumChangesWithEveryMigration(t *testing.T) {
	files := func(kv ...string) fstest.MapFS {
		fsys := fstest.MapFS{"migrations/README": {Data: []byte("not a migration")}}
		for i := 0; i+1 < len(kv); i += 2 {
			fsys["migrations/"+kv[i]] = &fstest.MapFile{Data: []byte(kv[i+1])}
		}
		return fsys
	}
	base := db.MigrationsSumFS(files("0001_a.sql", "SELECT 1;", "0002_b.sql", "SELECT 2;"))
	if again := db.MigrationsSumFS(files("0002_b.sql", "SELECT 2;", "0001_a.sql", "SELECT 1;")); again != base {
		t.Errorf("the same files gave %s, then %s", base, again)
	}
	for name, fsys := range map[string]fstest.MapFS{
		"a file's content changed":    files("0001_a.sql", "SELECT 1;", "0002_b.sql", "SELECT 3;"),
		"a file added":                files("0001_a.sql", "SELECT 1;", "0002_b.sql", "SELECT 2;", "0003_c.sql", ""),
		"a file renamed":              files("0001_a.sql", "SELECT 1;", "0002_c.sql", "SELECT 2;"),
		"content moved between files": files("0001_a.sql", "SELECT 1;SELECT 2;", "0002_b.sql", ""),
	} {
		if got := db.MigrationsSumFS(fsys); got == base {
			t.Errorf("%s: the sum stayed %s", name, got)
		}
	}
	if got := db.MigrationsSum(); len(got) != 64 || got != db.MigrationsSumFS(db.Migrations) {
		t.Errorf("MigrationsSum() = %q, want the 64 hex digits of the embedded migrations' sum", got)
	}
}
