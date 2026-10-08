package db_test

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58: 0001 must leave the app role with data access only, even where the
// database gave it more first. Before PostgreSQL 15 every role could create
// in schema public, and schema_migrations exists before 0001 runs. The test
// applies 0001's SQL to a scratch schema inside an admin transaction that is
// always rolled back, so no other test or package sees any of it.
func TestAC58Migration0001RevokesPrivilegesGrantedBeforeIt(t *testing.T) {
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	ctx := context.Background()
	migration, err := fs.ReadFile(db.Migrations, "migrations/0001_tenancy.sql")
	if err != nil {
		t.Fatal(err)
	}
	scratch := pgx.Identifier{"migration_scratch_" + randomSuffix(t)}.Sanitize()

	err = rolledBack(t, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			GRANT CREATE ON SCHEMA public TO PUBLIC;
			CREATE SCHEMA `+scratch+`;
			SET LOCAL search_path = `+scratch+`;
			CREATE TABLE schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
			GRANT SELECT, INSERT, UPDATE, DELETE ON schema_migrations TO `+pgx.Identifier{appRole}.Sanitize()); err != nil {
			t.Fatalf("set up an older database: %v", err)
		}
		canCreate, migrationsAccess := appPrivileges(t, tx, appRole)
		if !canCreate || !migrationsAccess {
			t.Fatalf("precondition: app role may create in public = %v, holds a privilege on schema_migrations = %v; want both",
				canCreate, migrationsAccess)
		}

		if _, err := tx.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("apply 0001: %v", err)
		}
		canCreate, migrationsAccess = appPrivileges(t, tx, appRole)
		t.Run("AC-58/the app role cannot create in schema public, even where every role could before PostgreSQL 15", func(t *testing.T) {
			if canCreate {
				t.Error("app role may create in schema public after 0001, want not")
			}
		})
		t.Run("AC-58/the app role holds no privilege on schema_migrations, even one granted before 0001", func(t *testing.T) {
			if migrationsAccess {
				t.Error("app role holds a privilege on schema_migrations after 0001, want none")
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// appPrivileges reports whether role may create in schema public, and
// whether it holds any privilege on the schema_migrations table that
// search_path finds.
func appPrivileges(t *testing.T, q querier, role string) (canCreate, migrationsAccess bool) {
	t.Helper()
	if err := q.QueryRow(context.Background(), `
		SELECT has_schema_privilege($1::name, 'public', 'CREATE'),
		       has_table_privilege($1::name, 'schema_migrations', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
		         OR has_any_column_privilege($1::name, 'schema_migrations', 'SELECT, INSERT, UPDATE, REFERENCES')`,
		role,
	).Scan(&canCreate, &migrationsAccess); err != nil {
		t.Fatal(err)
	}
	return canCreate, migrationsAccess
}

// invisibleSpaces are the Unicode spaces beyond ASCII and the zero-width
// characters, none of which shows on its own: U+0085, U+00A0, U+1680,
// U+180E, U+2000 to U+200B, U+2028, U+2029, U+202F, U+205F, U+2060, U+3000
// and U+FEFF. Which of them [:space:] matches depends on the locale.
var invisibleSpaces = []rune{
	0x0085, 0x00A0, 0x1680, 0x180E,
	0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x200B,
	0x2028, 0x2029, 0x202F, 0x205F, 0x2060, 0x3000, 0xFEFF,
}

// orgs.name's check must not depend on the database's locale. Under the C
// collation [:space:] matches only ASCII whitespace, so the test copies the
// check onto a scratch table whose name column uses that collation, in an
// admin transaction that is always rolled back.
func TestOrgNameCheckRefusesInvisibleSpacesWhateverTheLocale(t *testing.T) {
	admin := testdb.Admin(t)
	ctx := context.Background()
	scratch := pgx.Identifier{"name_scratch_" + randomSuffix(t)}.Sanitize()
	for _, r := range invisibleSpaces {
		t.Run(fmt.Sprintf("U+%04X alone is refused under COLLATE \"C\"", r), func(t *testing.T) {
			err := rolledBack(t, admin, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `
					CREATE TABLE `+scratch+` (LIKE orgs INCLUDING DEFAULTS INCLUDING CONSTRAINTS);
					ALTER TABLE `+scratch+` ALTER COLUMN name TYPE text COLLATE "C"`); err != nil {
					t.Fatalf("set up: %v", err)
				}
				var space bool
				if err := tx.QueryRow(ctx, `SELECT $1::text COLLATE "C" ~ '[[:space:]]'`, string(r)).Scan(&space); err != nil {
					t.Fatal(err)
				}
				if space {
					t.Fatalf("precondition: [:space:] matches U+%04X under COLLATE \"C\"", r)
				}
				_, err := tx.Exec(ctx, "INSERT INTO "+scratch+" (id, name) VALUES (gen_random_uuid(), $1)", string(r))
				return err
			})
			if sqlState(err) != stateCheck || !db.ConstraintViolated(err, "orgs_name_check") {
				t.Errorf("insert U+%04X: error = %v, want a check violation (23514) of orgs_name_check", r, err)
			}
		})
	}
}

// A name of only whitespace shows as blank, so orgs.name needs a visible
// character; btrim only removed spaces. Later tables copy this check.
func TestOrgNameNeedsAVisibleCharacter(t *testing.T) {
	app := testdb.New(t)
	type nameCase struct {
		name    string
		orgName string
		refused bool
	}
	tests := []nameCase{
		{"empty is refused", "", true},
		{"tabs only are refused", "\t\t", true},
		{"newlines only are refused", "\n\n", true},
		{"a carriage return and newline are refused", "\r\n", true},
		{"every ASCII whitespace character is refused", " \t\n\v\f\r", true},
		{"every invisible space with ASCII whitespace is refused", " \t" + string(invisibleSpaces) + "\n", true},
		{"a name between tabs and newlines is accepted", "\tWard 5A\n", false},
		{"a name with a no-break space inside is accepted", "Ward\u00a05A", false},
		{"a name between zero-width spaces is accepted", "\u200bWard 5A\ufeff", false},
		{"a Thai name is accepted", "โรงพยาบาลศิริราช", false},
	}
	for _, r := range invisibleSpaces {
		tests = append(tests,
			nameCase{fmt.Sprintf("U+%04X alone is refused", r), string(r), true},
			nameCase{fmt.Sprintf("U+%04X three times is refused", r), strings.Repeat(string(r), 3), true})
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := newOrgID(t, app)
			err := inOrgRolledBack(t, app, id, func(tx pgx.Tx) error {
				_, err := tx.Exec(context.Background(), "INSERT INTO orgs (id, name) VALUES ($1, $2)", id, tc.orgName)
				return err
			})
			if tc.refused {
				if sqlState(err) != stateCheck || !db.ConstraintViolated(err, "orgs_name_check") {
					t.Errorf("insert %q: error = %v, want a check violation (23514) of orgs_name_check", tc.orgName, err)
				}
				return
			}
			if err != nil {
				t.Errorf("insert %q: %v, want it accepted", tc.orgName, err)
			}
		})
	}
}
