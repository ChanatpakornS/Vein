package testdb_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// SQLState and Violated read the PostgreSQL error an error wraps: SQLState
// its SQLSTATE, and Violated the SQLSTATE and the constraint together.
func TestSQLStateAndViolatedReadThePostgreSQLError(t *testing.T) {
	unique := fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505", ConstraintName: "persons_staff_id_unique"})
	cases := []struct {
		name               string
		err                error
		code, constraint   string
		sqlState, violated bool
	}{
		{"the code and the constraint", unique, "23505", "persons_staff_id_unique", true, true},
		{"the code, another constraint", unique, "23505", "persons_pkey", true, false},
		{"another code, the constraint", unique, "23514", "persons_staff_id_unique", false, false},
		{"the code, and an empty constraint, which names none", unique, "23505", "", true, false},
		{"an error that is not PostgreSQL's", errors.New("23505 persons_staff_id_unique"), "23505", "persons_staff_id_unique", false, false},
		{"no error", nil, "23505", "persons_staff_id_unique", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := testdb.SQLState(c.err, c.code); got != c.sqlState {
				t.Errorf("SQLState(%v, %s) = %v, want %v", c.err, c.code, got, c.sqlState)
			}
			if got := testdb.Violated(c.err, c.code, c.constraint); got != c.violated {
				t.Errorf("Violated(%v, %s, %q) = %v, want %v", c.err, c.code, c.constraint, got, c.violated)
			}
		})
	}
}

// RowLevelSecurityRefused tells a row-level security refusal from a missing
// privilege, which has the same SQLSTATE, 42501, on the errors PostgreSQL
// itself returns.
func TestRowLevelSecurityRefusedTellsAPolicyFromAPrivilege(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgID := testdb.NewID(t, pool)
	statements := map[string]struct {
		sql     string
		refused bool
	}{
		"a row of another organisation": {"INSERT INTO orgs (id, name) VALUES (gen_random_uuid(), 'Hospital')", true},
		"a missing privilege":           {"ALTER TABLE orgs DISABLE TRIGGER ALL", false},
		"a refused constraint":          {"INSERT INTO orgs (id, name) VALUES (current_org_id(), ' ')", false},
	}
	for what, s := range statements {
		t.Run(what, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, s.sql)
				return err
			})
			if err == nil {
				t.Fatalf("%s: no error, want PostgreSQL to refuse it", s.sql)
			}
			if got := testdb.RowLevelSecurityRefused(err); got != s.refused {
				t.Errorf("RowLevelSecurityRefused(%v) = %v, want %v", err, got, s.refused)
			}
		})
	}
	if testdb.RowLevelSecurityRefused(nil) {
		t.Error("RowLevelSecurityRefused(nil) = true, want false")
	}
}

// DescribeError renders an error with every field of the PostgreSQL error it
// wraps, and the ID it names in any case replaced, so two errors compare equal
// only if they differ in nothing but the ID.
func TestDescribeErrorComparesErrorsApartFromTheID(t *testing.T) {
	const a, b = "0f8fad5b-d9cb-469f-a165-70867728950e", "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	// refusal returns a PostgreSQL error with every field set, naming id in
	// each that can repeat a row's values.
	refusal := func(id string) pgconn.PgError {
		return pgconn.PgError{
			Severity:            "ERROR",
			SeverityUnlocalized: "ERROR",
			Code:                "23503",
			Message:             `insert or update on table "units" violates foreign key constraint "units_parent_fk"`,
			Detail:              `Key (org_id, parent_id)=(` + id + `) is not present in table "units".`,
			Hint:                "Check unit " + id + ".",
			Position:            42,
			InternalPosition:    7,
			InternalQuery:       "SELECT 1 FROM units WHERE id = '" + id + "'",
			Where:               `SQL statement "SELECT 1 FROM units WHERE id = '` + id + `'"`,
			SchemaName:          "public",
			TableName:           "units",
			ColumnName:          "parent_id",
			DataTypeName:        "uuid",
			ConstraintName:      "units_parent_fk",
			File:                "ri_triggers.c",
			Line:                2610,
			Routine:             "ri_ReportViolation",
		}
	}
	// describe describes an error whose text names id, wrapping pgErr.
	describe := func(id string, pgErr pgconn.PgError) string {
		return testdb.DescribeError(fixedText{"unit " + id + ": refused", &pgErr}, id)
	}

	t.Run("errors that differ only in the ID, written in any case, describe the same", func(t *testing.T) {
		upper := strings.ToUpper(b)
		if x, y := describe(a, refusal(a)), describe(upper, refusal(upper)); x != y {
			t.Errorf("errors that differ only in the ID describe differently:\n%s\n%s", x, y)
		}
		mixed := refusal(b)
		mixed.Detail = strings.Replace(mixed.Detail, b, upper, 1)
		if x, y := describe(a, refusal(a)), describe(b, mixed); x != y {
			t.Errorf("errors that differ only in the ID, in upper case in one field, describe differently:\n%s\n%s", x, y)
		}
	})

	// The text of each error is the same, so only the field can tell them
	// apart.
	base := refusal(a)
	fields := reflect.TypeOf(base)
	for i := range fields.NumField() {
		name := fields.Field(i).Name
		changes := map[string]func(v reflect.Value){}
		switch kind := fields.Field(i).Type.Kind(); kind {
		case reflect.String:
			changes["another value"] = func(v reflect.Value) { v.SetString(v.String() + " (changed)") }
			// A value with letters, which a code of digits has none of.
			if s := reflect.ValueOf(base).Field(i).String(); strings.ToUpper(s) != strings.ToLower(s) {
				changes["another letter case"] = func(v reflect.Value) {
					if s := v.String(); strings.ToUpper(s) != s {
						v.SetString(strings.ToUpper(s))
					} else {
						v.SetString(strings.ToLower(s))
					}
				}
			}
		case reflect.Int32:
			changes["another value"] = func(v reflect.Value) { v.SetInt(v.Int() + 1) }
		default:
			t.Fatalf("PgError.%s is a %s: add a way to change it", name, kind)
		}
		for how, change := range changes {
			t.Run(fmt.Sprintf("errors that differ in %s alone, in %s, describe differently", name, how), func(t *testing.T) {
				changed := base
				change(reflect.ValueOf(&changed).Elem().Field(i))
				if reflect.DeepEqual(changed, base) {
					t.Fatalf("the change left PgError.%s as it was", name)
				}
				if x, y := describe(a, base), describe(a, changed); x == y {
					t.Errorf("both describe as %s", x)
				}
			})
		}
	}

	differ := map[string][2]error{
		"in the text":     {fmt.Errorf("unit %s: %w", a, db.ErrNotFound), fmt.Errorf("parent %s: %w", b, db.ErrNotFound)},
		"one is no error": {nil, fmt.Errorf("unit %s: %w", b, db.ErrNotFound)},
	}
	for what, errs := range differ {
		if x, y := testdb.DescribeError(errs[0], a), testdb.DescribeError(errs[1], b); x == y {
			t.Errorf("errors that differ %s describe the same: %s", what, x)
		}
	}
	if got := testdb.DescribeError(nil, a); got != "<nil>" {
		t.Errorf("DescribeError(nil) = %q, want <nil>", got)
	}
	if got, want := testdb.DescribeError(errors.New("unit "+a+": refused"), ""), "unit "+a+": refused"; got != want {
		t.Errorf("DescribeError with no ID = %q, want the text unchanged, %q", got, want)
	}
}

// fixedText is an error with the given text that wraps err.
type fixedText struct {
	text string
	err  error
}

func (e fixedText) Error() string { return e.text }
func (e fixedText) Unwrap() error { return e.err }

// noDatabaseErrorEnv makes the test binary, run again by the test below, call
// NoDatabaseError on a PostgreSQL error instead of running the test as usual.
const noDatabaseErrorEnv = "VEIN_TESTDB_NO_DATABASE_ERROR"

// NoDatabaseError fails the test if the error passes a PostgreSQL error on,
// and only then.
func TestNoDatabaseErrorFailsATestWhoseErrorPassesTheDatabasesOn(t *testing.T) {
	if os.Getenv(noDatabaseErrorEnv) == "1" {
		testdb.NoDatabaseError(t, fmt.Errorf("create person: %w", &pgconn.PgError{Code: "23505", Detail: "Key (staff_id)=(N001) already exists."}))
		return // the call failed this run of the test
	}
	for _, err := range []error{nil, db.ErrNotFound, fmt.Errorf("create person: %w", context.Canceled)} {
		testdb.NoDatabaseError(t, err) // fails this test if it reads err as PostgreSQL's
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestNoDatabaseErrorFailsATestWhoseErrorPassesTheDatabasesOn$", "-test.count=1")
	cmd.Env = append(os.Environ(), noDatabaseErrorEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("NoDatabaseError passed a test whose error passes the database's on:\n%s", out)
	}
	if !strings.Contains(string(out), "passes the database's error on (SQLSTATE 23505)") {
		t.Errorf("NoDatabaseError failed the test for another reason:\n%s", out)
	}
}

// A DeadRollbackTx is a real transaction whose savepoints cannot be rolled
// back: each attempt closes the connection, then fails with an error wrapping
// ErrSavepointRollback, so the transaction is over and cannot commit. It
// counts the attempts, and reports none as a fixture error.
func TestDeadRollbackTxsSavepointsCannotBeRolledBack(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgID := testdb.NewID(t, pool)
	tx := testdb.NewDeadRollbackTx(testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted))
	if n := tx.Rollbacks(); n != 0 {
		t.Fatalf("Rollbacks before any = %d, want 0", n)
	}

	errWrite := errors.New("test: the write failed")
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		if _, err := sp.Exec(ctx, "SELECT 1"); err != nil {
			return err
		}
		return errWrite
	})
	if !errors.Is(err, testdb.ErrSavepointRollback) {
		t.Errorf("error = %v, want the failed rollback", err)
	}
	if err := tx.FixtureErr(); err != nil {
		t.Errorf("FixtureErr = %v, want none", err)
	}
	if n := tx.Rollbacks(); n != 1 {
		t.Errorf("Rollbacks = %d, want 1", n)
	}
	if !tx.Conn().IsClosed() {
		t.Error("the connection is open after the failed rollback, want it closed")
	}
	if err := tx.Commit(ctx); err == nil {
		t.Error("the transaction committed after its savepoint could not be rolled back, want it over")
	}
}
