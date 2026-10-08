package db_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestOpenKeepsTheConnectionStringOutOfErrors(t *testing.T) {
	const password = "s3cret-Pa55"
	tests := []struct {
		name string
		url  string
	}{
		{"malformed URL", "postgres://vein:" + password + "@127.0.0.1:notaport/vein_test"},
		{"invalid setting", "postgres://vein:" + password + "@127.0.0.1:55432/vein_test?sslmode=bogus"},
		{"malformed keyword/value", "host=127.0.0.1 port=notaport user=vein password=" + password},
		{"malformed IPv6 host", "postgres://vein:" + password + "@[::1/vein_test"},
		{"unreachable server", "postgres://vein:" + password + "@127.0.0.1:1/vein_test?sslmode=disable&connect_timeout=2"},
		{"wrong password", "postgres://vein:" + password + "@localhost:55432/vein_test?sslmode=disable&connect_timeout=5"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := db.Open(context.Background(), tc.url)
			if err == nil {
				pool.Close()
				t.Fatal("Open succeeded, want an error")
			}
			msg := err.Error()
			for _, secret := range []string{password, "postgres://", "password="} {
				if strings.Contains(msg, secret) {
					t.Errorf("error %q contains %q", msg, secret)
				}
			}
		})
	}
}

// An empty URL would make pgx fall back to the PG* environment variables,
// which may name a superuser that row-level security does not apply to. The
// variables name the test database's schema owner, so Open("") would connect
// without its check, and the test asserts the check's own message.
func TestOpenRejectsAnEmptyURL(t *testing.T) {
	ctx := context.Background()
	cfg := testdb.Admin(t).Config().ConnConfig
	sslmode := "disable"
	if cfg.TLSConfig != nil {
		sslmode = "require"
	}
	t.Setenv("PGHOST", cfg.Host)
	t.Setenv("PGPORT", strconv.Itoa(int(cfg.Port)))
	t.Setenv("PGUSER", cfg.User)
	t.Setenv("PGPASSWORD", cfg.Password)
	t.Setenv("PGDATABASE", cfg.Database)
	t.Setenv("PGSSLMODE", sslmode)

	// The premise: a URL that names nothing connects through the variables.
	pool, err := db.Open(ctx, "postgres://")
	if err != nil {
		t.Fatalf("precondition: Open(\"postgres://\") did not connect through the PG* variables: %v", err)
	}
	pool.Close()

	pool, err = db.Open(ctx, "")
	if err == nil {
		pool.Close()
		t.Fatal("Open(\"\") connected through the PG* environment, want an error")
	}
	if !strings.Contains(err.Error(), "empty connection string") {
		t.Errorf("Open(\"\") error = %v, want the empty connection string refusal", err)
	}
}

func TestConstraintViolated(t *testing.T) {
	violation := fmt.Errorf("insert unit: %w",
		&pgconn.PgError{Code: "23505", ConstraintName: "units_sibling_name_unique"})
	// A row-level security refusal, like many errors, names no constraint.
	unnamed := fmt.Errorf("insert unit: %w", &pgconn.PgError{Code: "42501"})
	tests := []struct {
		name       string
		err        error
		constraint string
		want       bool
	}{
		{"wrapped violation of that constraint", violation, "units_sibling_name_unique", true},
		{"violation of another constraint", violation, "units_one_root", false},
		{"error from elsewhere", errors.New("boom"), "units_sibling_name_unique", false},
		{"no error", nil, "units_sibling_name_unique", false},
		{"empty name against an error that names no constraint", unnamed, "", false},
		{"empty name against a constraint violation", violation, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := db.ConstraintViolated(tc.err, tc.constraint); got != tc.want {
				t.Errorf("ConstraintViolated(%v, %q) = %v, want %v", tc.err, tc.constraint, got, tc.want)
			}
		})
	}
}
