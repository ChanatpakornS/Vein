package db_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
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
// which may name a superuser that row-level security does not apply to.
func TestOpenRejectsAnEmptyURL(t *testing.T) {
	t.Setenv("PGHOST", "localhost")
	t.Setenv("PGPORT", "55432")
	t.Setenv("PGUSER", "vein")
	t.Setenv("PGPASSWORD", "vein")
	t.Setenv("PGDATABASE", "vein_test")
	t.Setenv("PGSSLMODE", "disable")

	pool, err := db.Open(context.Background(), "")
	if err == nil {
		pool.Close()
		t.Fatal("Open(\"\") connected through the PG* environment, want an error")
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
