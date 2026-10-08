package db_test

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// A migration that ends the migrator's transaction is applied in part, or in
// a transaction of its own, so the migrator must fail instead of recording it.
// The files commit nothing but SELECT 1, so they leave no trace beyond the
// version row a broken migrator would record, which cleanup deletes.
func TestMigrateFailsWhenAMigrationEndsItsTransaction(t *testing.T) {
	admin := testdb.Admin(t)
	ctx := context.Background()

	tests := []struct{ name, sql string }{
		{"a COMMIT", "SELECT 1;\nCOMMIT;"},
		{"a ROLLBACK", "SELECT 1;\nROLLBACK;"},
		{"a COMMIT and a new transaction", "SELECT 1;\nCOMMIT;\nBEGIN;\nSELECT 1;"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			version := "9999_ends_transaction_" + randomSuffix(t)
			t.Cleanup(func() {
				if _, err := admin.Exec(context.Background(),
					"DELETE FROM schema_migrations WHERE version = $1", version); err != nil {
					t.Errorf("clean up %s: %v", version, err)
				}
			})

			err := db.MigrateFS(ctx, admin, migrationFS(version, tc.sql))
			file := "migrations/" + version + ".sql"
			if err == nil || !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "transaction") {
				t.Errorf("error = %v, want a failure naming %s and its transaction", err, file)
			}
			var recorded bool
			if err := admin.QueryRow(ctx,
				"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", version,
			).Scan(&recorded); err != nil {
				t.Fatal(err)
			}
			if recorded {
				t.Errorf("%s recorded as applied, want not recorded", version)
			}
			waitForLockRelease(t, admin)
		})
	}
}

// The runtime check above catches a migration that ends its transaction only
// when it runs; this keeps such a statement out of the embedded files.
func TestEmbeddedMigrationsHaveNoTransactionControl(t *testing.T) {
	names, err := fs.Glob(db.Migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no embedded migrations found")
	}
	for _, name := range names {
		sql, err := fs.ReadFile(db.Migrations, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range transactionControl(string(sql)) {
			t.Errorf("%s: %q controls the transaction; the migrator runs each file in a transaction of its own", name, stmt)
		}
	}
}

func TestTransactionControlFindsOnlyTopLevelStatements(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{"COMMIT", "SELECT 1;\nCOMMIT;", []string{"COMMIT"}},
		{"lower case without a final semicolon", "select 1;\ncommit", []string{"commit"}},
		{"BEGIN", "BEGIN;\nSELECT 1;", []string{"BEGIN"}},
		{"START TRANSACTION", "START TRANSACTION ISOLATION LEVEL SERIALIZABLE;", []string{"START TRANSACTION ISOLATION LEVEL SERIALIZABLE"}},
		{"ROLLBACK", "ROLLBACK;", []string{"ROLLBACK"}},
		{"END and ABORT", "END;\nABORT;", []string{"END", "ABORT"}},
		{"PREPARE TRANSACTION", "PREPARE TRANSACTION 'x';", []string{"PREPARE TRANSACTION 'x'"}},
		{"after a block comment", "SELECT 1;\n/* done */ COMMIT;", []string{"COMMIT"}},
		{"in a line comment", "-- COMMIT;\nSELECT 1;", nil},
		{"in a nested block comment", "/* a /* COMMIT; */ ROLLBACK; */ SELECT 1;", nil},
		{"in a string", "SELECT 'x; COMMIT';", nil},
		{"in a string with a doubled quote", "SELECT 'it''s; COMMIT';", nil},
		{"in an escape string", `SELECT E'it\'s; COMMIT';`, nil},
		{"in a quoted identifier", `SELECT 1 AS "x; COMMIT";`, nil},
		{"in a PL/pgSQL body", "CREATE FUNCTION f() RETURNS int LANGUAGE plpgsql AS $$\nBEGIN\n  RETURN 1;\nEND\n$$;", nil},
		{"in a tagged dollar-quoted body", "DO $body$ BEGIN COMMIT; END $body$;", nil},
		{"a CASE ... END expression", "SELECT CASE WHEN true THEN 1 END;", nil},
		{"a positional parameter", "PREPARE p AS SELECT $1; EXECUTE p(1);", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := transactionControl(tc.sql); !slices.Equal(got, tc.want) {
				t.Errorf("transactionControl(%q) = %q, want %q", tc.sql, got, tc.want)
			}
		})
	}
}

// transactionControl returns the statements in sql that start, end or
// prepare a transaction, trimmed. It skips comments, quoted strings and
// identifiers, and dollar-quoted bodies such as PL/pgSQL blocks, whose BEGIN
// and END are not transaction control.
func transactionControl(sql string) []string {
	var found []string
	for _, stmt := range splitStatements(sql) {
		words := strings.Fields(strings.ToUpper(stmt))
		if len(words) == 0 {
			continue
		}
		switch words[0] {
		case "BEGIN", "START", "COMMIT", "END", "ROLLBACK", "ABORT":
			found = append(found, stmt)
		case "PREPARE":
			if len(words) > 1 && words[1] == "TRANSACTION" {
				found = append(found, stmt)
			}
		}
	}
	return found
}

// splitStatements splits sql at semicolons outside comments, quotes and
// dollar quotes, replaces comments with a space, and trims each statement.
func splitStatements(sql string) []string {
	var stmts []string
	var cur strings.Builder
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			stmts = append(stmts, s)
		}
		cur.Reset()
	}
	for i := 0; i < len(sql); {
		rest := sql[i:]
		switch {
		case strings.HasPrefix(rest, "--"):
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				end = len(rest)
			}
			cur.WriteByte(' ')
			i += end
		case strings.HasPrefix(rest, "/*"):
			cur.WriteByte(' ')
			i += blockCommentLen(rest)
		case rest[0] == '\'' || rest[0] == '"':
			// In an E'...' string a backslash escapes the next character.
			escapes := rest[0] == '\'' && i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e')
			n := quotedLen(rest, escapes)
			cur.WriteString(rest[:n])
			i += n
		case rest[0] == '$':
			n := 1
			if tag := dollarTag(rest); tag != "" {
				if end := strings.Index(rest[len(tag):], tag); end >= 0 {
					n = len(tag) + end + len(tag)
				} else {
					n = len(rest)
				}
			}
			cur.WriteString(rest[:n])
			i += n
		case rest[0] == ';':
			flush()
			i++
		default:
			cur.WriteByte(rest[0])
			i++
		}
	}
	flush()
	return stmts
}

// blockCommentLen returns the length of the possibly nested /* */ comment at
// the start of s, or len(s) if it never closes.
func blockCommentLen(s string) int {
	depth := 0
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			depth++
			i += 2
		case strings.HasPrefix(s[i:], "*/"):
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(s)
}

// quotedLen returns the length of the string or identifier quoted by s[0] at
// the start of s, where a doubled quote stands for one, or len(s) if it never
// closes.
func quotedLen(s string, backslashEscapes bool) int {
	q := s[0]
	for i := 1; i < len(s); i++ {
		switch {
		case backslashEscapes && s[i] == '\\':
			i++
		case s[i] == q && i+1 < len(s) && s[i+1] == q:
			i++
		case s[i] == q:
			return i + 1
		}
	}
	return len(s)
}

// dollarTag returns the $tag$ or $$ opening a dollar quote at the start of s,
// or "" if s starts with some other $, such as a positional parameter.
func dollarTag(s string) string {
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '$':
			return s[:i+1]
		case c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c >= 0x80:
		case '0' <= c && c <= '9' && i > 1:
		default:
			return ""
		}
	}
	return ""
}
