package db_test

import (
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

func TestVersionsListsEveryEmbeddedMigrationInOrder(t *testing.T) {
	names, err := fs.Glob(db.Migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, name := range names {
		want = append(want, strings.TrimSuffix(path.Base(name), ".sql"))
	}
	sort.Strings(want)
	got := db.Versions()
	if len(got) == 0 || !slices.Equal(got, want) || got[0] != "0001_tenancy" {
		t.Errorf("Versions = %q, want %q, from 0001_tenancy on", got, want)
	}
}
