package people_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: a staff ID matches another that differs only in the case of A to
// Z, so an organisation cannot hold both.
func TestAC05StaffIDsDifferingOnlyInCaseAreOnePerson(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	if err := createThenCommit(t, pool, f.org.ID, f.rn("N001", f.ward5A.ID)); err != nil {
		t.Fatal(err)
	}
	err := createThenCommit(t, pool, f.org.ID, f.rn("n001", f.ward5B.ID))
	if !errors.Is(err, people.ErrDuplicateStaffID) {
		t.Errorf("create n001 beside N001: error = %v, want ErrDuplicateStaffID", err)
	}
	// The staff ID is kept as typed.
	if got := staffIDsOf(t, pool, f.org.ID); len(got) != 1 || got[0] != "N001" {
		t.Errorf("staff IDs = %q, want [N001]", got)
	}
}

// AC-05: StaffIDKey lowers A to Z and nothing else, as the database's
// staff_id_key does, whatever the database's locale.
func TestAC05StaffIDKeyMatchesTheDatabase(t *testing.T) {
	pool := testdb.Admin(t)
	for _, id := range []string{"N001", "n001", "AbC-12", "ÉCOLE", "พยาบาล01", "ǅ", "İ1", "ß"} {
		var want string
		if err := pool.QueryRow(context.Background(), `SELECT lower($1::text COLLATE "C")`, id).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if got := people.StaffIDKey(id); got != want {
			t.Errorf("StaffIDKey(%q) = %q, the database's key is %q", id, got, want)
		}
	}
}

// AC-05: migration 0011 refuses a database where two people of one
// organisation have staff IDs that differ only in case, naming the
// problem, and passes one where none do.
func TestAC05TheCaseMigrationRefusesCaseDuplicates(t *testing.T) {
	app := testdb.New(t)
	f := newFixture(t, app)
	if err := createThenCommit(t, app, f.org.ID, f.rn("N001", f.ward5A.ID)); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../db/migrations/0011_staff_id_case.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, other string
		refused     bool
	}{
		{"a case duplicate", "n001", true},
		{"no duplicate", "N002", false},
	} {
		t.Run("AC-05/"+c.name, func(t *testing.T) {
			ctx := context.Background()
			tx, err := testdb.Admin(t).Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			// Back to the schema before 0011, in this transaction only. The
			// row below needs no home unit: replica mode runs no trigger,
			// so no check is queued for the migration's ALTER to trip on.
			for _, sql := range []string{"ALTER TABLE persons DROP COLUMN staff_id_key", "SET LOCAL session_replication_role = replica"} {
				if _, err := tx.Exec(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ($1, $2, 'Other', $3, $4)`,
				f.org.ID, c.other, f.nursing.ID, f.nursing.Ranks[0].ID); err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx, string(migration), pgx.QueryExecModeSimpleProtocol)
			switch {
			case c.refused && !db.ConstraintViolated(err, "persons_staff_id_key_unique"):
				t.Errorf("migrate with %s beside N001: error = %v, want persons_staff_id_key_unique", c.other, err)
			case !c.refused && err != nil:
				t.Errorf("migrate with %s beside N001: %v", c.other, err)
			}
		})
	}
}
