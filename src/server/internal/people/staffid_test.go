package people_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"unicode"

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
// staff_id_key does, whatever the database's locale. Every code point
// PostgreSQL can hold, all but NUL and the surrogates, is compared: the
// database lists the ones its key changes, and Go must change exactly those,
// in the same way.
func TestAC05StaffIDKeyMatchesTheDatabase(t *testing.T) {
	ctx := context.Background()
	rows, err := testdb.Admin(t).Query(ctx, `
		SELECT i, lower(chr(i) COLLATE "C")
		FROM generate_series(1, 1114111) AS i
		WHERE i NOT BETWEEN 55296 AND 57343 AND lower(chr(i) COLLATE "C") <> chr(i)`)
	if err != nil {
		t.Fatal(err)
	}
	changed := map[rune]string{}
	for rows.Next() {
		var r int32
		var key string
		if err := rows.Scan(&r, &key); err != nil {
			t.Fatal(err)
		}
		changed[r] = key
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(changed) != 26 {
		t.Errorf("the database's key changes %d code points, want the 26 of A to Z", len(changed))
	}
	for r := rune(1); r <= unicode.MaxRune; r++ {
		if 0xD800 <= r && r <= 0xDFFF {
			continue
		}
		want, ok := changed[r]
		if !ok {
			want = string(r)
		}
		if got := people.StaffIDKey(string(r)); got != want {
			t.Errorf("StaffIDKey(%q) = %q, the database's key is %q", r, got, want)
		}
	}
	for _, id := range []string{"N001", "AbC-12", "ÉCOLE", "พยาบาล01", "İ1"} {
		var want string
		if err := testdb.Admin(t).QueryRow(ctx, `SELECT lower($1::text COLLATE "C")`, id).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if got := people.StaffIDKey(id); got != want {
			t.Errorf("StaffIDKey(%q) = %q, the database's key is %q", id, got, want)
		}
	}
}

// AC-05: StaffIDKey lowers A to Z byte by byte and keeps every other byte,
// so two different strings that are not valid UTF-8 never share a key; a
// bad byte is not replaced by U+FFFD.
func TestAC05StaffIDKeyKeepsBytesThatAreNotUTF8(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"N\xff1", "n\xff1"},
		{"\xfe", "\xfe"},
		{"A\xc3", "a\xc3"},
	} {
		if got := people.StaffIDKey(c.in); got != c.want {
			t.Errorf("StaffIDKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if people.StaffIDKey("\xff") == people.StaffIDKey("\xfe") {
		t.Errorf("StaffIDKey gives \\xff and \\xfe one key")
	}
}

// AC-05: migration 0011 refuses a database where two people of one
// organisation have staff IDs that differ only in case, naming the
// problem, and passes one where none do. It runs on a scratch database
// (testdb.Scratch): taking persons back to before 0011 on the shared one
// would hold that table against every other test binary while 0011
// rewrites it.
func TestAC05TheCaseMigrationRefusesCaseDuplicates(t *testing.T) {
	migration, err := os.ReadFile("../db/migrations/0011_staff_id_case.sql")
	if err != nil {
		t.Fatal(err)
	}
	pool := testdb.Scratch(t)
	for _, c := range []struct {
		name, other string
		refused     bool
	}{
		{"a case duplicate", "n001", true},
		{"no duplicate", "N002", false},
	} {
		t.Run("AC-05/"+c.name, func(t *testing.T) {
			ctx := context.Background()
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			// Back to the schema before 0011, in this transaction only, with
			// N001 and the other person in one organisation. The rows need
			// no home unit: replica mode runs no trigger, so no check is
			// queued for the migration's ALTER to trip on.
			for _, sql := range []string{
				"ALTER TABLE persons DROP COLUMN staff_id_key",
				"SET LOCAL session_replication_role = replica",
				"INSERT INTO orgs (id, name) VALUES ('0a050000-0000-4000-8000-000000000001', 'Hospital')",
				`INSERT INTO tracks (id, org_id, name) VALUES ('0a050000-0000-4000-8000-000000000002',
					'0a050000-0000-4000-8000-000000000001', 'Nursing')`,
				`INSERT INTO ranks (id, org_id, track_id, name, level) VALUES ('0a050000-0000-4000-8000-000000000003',
					'0a050000-0000-4000-8000-000000000001', '0a050000-0000-4000-8000-000000000002', 'RN', 1)`,
			} {
				if _, err := tx.Exec(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			for _, staffID := range []string{"N001", c.other} {
				if _, err := tx.Exec(ctx, `
					INSERT INTO persons (org_id, staff_id, name, track_id, rank_id)
					VALUES ('0a050000-0000-4000-8000-000000000001', $1, 'Person', '0a050000-0000-4000-8000-000000000002',
					        '0a050000-0000-4000-8000-000000000003')`, staffID); err != nil {
					t.Fatal(err)
				}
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

// AC-05: migration 0011 locks persons against writes before it looks for
// case duplicates, so none can be added between its check and its unique
// constraint, where the refusal would be the constraint's, quoting a staff
// ID. It runs on a scratch database, as the test above does.
func TestAC05TheCaseMigrationLocksPersonsBeforeItsCheck(t *testing.T) {
	migration, err := os.ReadFile("../db/migrations/0011_staff_id_case.sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx, err := testdb.Scratch(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "ALTER TABLE persons DROP COLUMN staff_id_key"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(migration), pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatal(err)
	}
	var locked bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM pg_locks
		               WHERE pid = pg_backend_pid() AND relation = 'persons'::regclass
		                 AND mode = 'ShareRowExclusiveLock' AND granted)`).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	if !locked {
		t.Error("0011 took no SHARE ROW EXCLUSIVE lock on persons")
	}
	// The lock comes before the check.
	sql := string(migration)
	if lock, check := strings.Index(sql, "LOCK TABLE"), strings.Index(sql, "IF EXISTS"); lock < 0 || lock > check {
		t.Error("0011 locks persons after it looks for case duplicates")
	}
}
