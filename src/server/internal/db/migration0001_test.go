package db_test

import (
	"context"
	"io/fs"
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

// A name of only whitespace shows as blank, so orgs.name needs a visible
// character; btrim only removed spaces. Later tables copy this check.
func TestOrgNameNeedsAVisibleCharacter(t *testing.T) {
	app := testdb.New(t)
	tests := []struct {
		name    string
		orgName string
		refused bool
	}{
		{"empty is refused", "", true},
		{"tabs only are refused", "\t\t", true},
		{"newlines only are refused", "\n\n", true},
		{"a carriage return and newline are refused", "\r\n", true},
		{"every ASCII whitespace character is refused", " \t\n\v\f\r", true},
		{"a name between tabs and newlines is accepted", "\tWard 5A\n", false},
		{"a Thai name is accepted", "โรงพยาบาลศิริราช", false},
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
