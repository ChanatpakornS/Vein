package org_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestValidSlug(t *testing.T) {
	tests := []struct {
		slug string
		want bool
	}{
		{"wattana", true},
		{"rama-9", true},
		{"a1b", true},
		{"abcdefghij0123456789abcdefghij0123456789", true}, // 40
		{"ab", false},
		{"abcdefghij0123456789abcdefghij0123456789a", false}, // 41
		{"Wattana", false},
		{"9lives", false},
		{"-acme", false},
		{"acme-", false},
		{"xn--acme", false},
		{"ac_me", false},
		{"ac.me", false},
		{"วัฒนา", false},
		{"www", false},
		{"api", false},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			if got := org.ValidSlug(tt.slug); got != tt.want {
				t.Errorf("ValidSlug(%q) = %v, want %v", tt.slug, got, tt.want)
			}
		})
	}
}

// AC-58: the subdomain lookup is the one read that crosses organisations, and
// it gives the ID and nothing else.
func TestAC58IDBySlugGivesOnlyTheOrganisationsID(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createWithSlug(t, pool, "Hospital A")
	b := createWithSlug(t, pool, "Hospital B")

	t.Run("AC-58/finds each organisation by its slug", func(t *testing.T) {
		for _, o := range []org.Org{a, b} {
			got, err := org.IDBySlug(ctx, pool, o.Slug)
			if err != nil || got != o.ID {
				t.Errorf("IDBySlug(%q) = %q, %v; want %q", o.Slug, got, err, o.ID)
			}
		}
	})
	t.Run("AC-58/an unknown slug and a malformed one are not found alike", func(t *testing.T) {
		for _, slug := range []string{"nobody-" + a.Slug[len(a.Slug)-6:], "Not A Slug", ""} {
			if _, err := org.IDBySlug(ctx, pool, slug); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("IDBySlug(%q) error = %v, want ErrNotFound", slug, err)
			}
		}
	})
	t.Run("AC-58/the ID another organisation's slug gives shows none of its rows", func(t *testing.T) {
		testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
			id, err := org.IDBySlug(ctx, pool, b.Slug)
			if err != nil {
				return err
			}
			var visible int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM orgs WHERE id = $1", id).Scan(&visible); err != nil {
				return err
			}
			if visible != 0 {
				t.Errorf("organisation A sees %d rows of B's orgs row, want 0", visible)
			}
			return nil
		})
	})
}

// AC-58: the reserved slugs bind only new addresses. An organisation that
// already holds one, such as a name reserved after it took it, is still found.
func TestAC58IDBySlugFindsAnOrganisationWhoseSlugIsReserved(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	const slug = "status"
	if org.ValidSlug(slug) {
		t.Fatalf("premise: ValidSlug(%q) = true, want a reserved slug", slug)
	}
	// Written as the schema owner and deleted when the test ends.
	o := committedOrg(t, testdb.Admin(t), slug)
	t.Run("AC-58/a stored reserved slug is found", func(t *testing.T) {
		got, err := org.IDBySlug(ctx, pool, slug)
		if err != nil || got != o.ID {
			t.Errorf("IDBySlug(%q) = %q, %v; want %q", slug, got, err, o.ID)
		}
	})
}

func TestCreateMapsEveryRefusal(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	taken := createWithSlug(t, pool, "Hospital")

	tests := []struct {
		name string
		in   org.NewOrg
		want error
	}{
		{"a slug another organisation has", org.NewOrg{Name: "Other", Slug: taken.Slug}, org.ErrSlugTaken},
		{"no slug", org.NewOrg{Name: "Other"}, org.ErrInvalidSlug},
		{"a reserved slug", org.NewOrg{Name: "Other", Slug: "www"}, org.ErrInvalidSlug},
		{"an empty name", org.NewOrg{Name: " ‌ ", Slug: newSlug(t)}, org.ErrEmptyName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := org.Create(ctx, pool, tt.in)
			if !errors.Is(err, tt.want) {
				t.Errorf("Create error = %v, want %v", err, tt.want)
			}
			testdb.NoDatabaseError(t, err)
		})
	}
}

func TestGetReturnsTheScopedOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createWithSlug(t, pool, "Hospital")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		got, err := org.Get(ctx, tx)
		if err != nil {
			return err
		}
		if got != o {
			t.Errorf("Get = %+v, want %+v", got, o)
		}
		return nil
	})
	if err := testdb.InOrgRolledBack(t, pool, testdb.NewID(t, pool), func(tx pgx.Tx) error {
		_, err := org.Get(ctx, tx)
		return err
	}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Get in an organisation that does not exist = %v, want ErrNotFound", err)
	}
}

// Insert maps a refusal the database makes to the package's error, inside a
// savepoint, so the caller's transaction goes on; and without an
// organisation scoping the transaction, it writes nothing.
func TestInsertMapsARefusalAndLeavesTheTransactionUsable(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	taken := createWithSlug(t, pool, "Hospital")

	err := testdb.InOrgRolledBack(t, pool, testdb.NewID(t, pool), func(tx pgx.Tx) error {
		_, err := org.Insert(ctx, tx, org.NewOrg{Name: "Other", Slug: taken.Slug})
		if !errors.Is(err, org.ErrSlugTaken) {
			t.Errorf("Insert with a taken slug = %v, want ErrSlugTaken", err)
		}
		testdb.NoDatabaseError(t, err)
		o, err := org.Insert(ctx, tx, org.NewOrg{Name: "Other", Slug: newSlug(t)})
		if err != nil {
			t.Errorf("Insert after a refusal in the same transaction = %v, want it to succeed", err)
		}
		if got, err := org.Get(ctx, tx); err != nil || got != o {
			t.Errorf("Get after Insert = %+v, %v; want %+v", got, err, o)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // the test keeps nothing
	if _, err := org.Insert(ctx, tx, org.NewOrg{Name: "Nobody's", Slug: newSlug(t)}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Insert in a transaction no organisation scopes = %v, want ErrNotFound", err)
	}
}

// createWithSlug creates an organisation with a fresh slug.
func createWithSlug(t *testing.T, pool *db.AppPool, name string) org.Org {
	t.Helper()
	o, err := org.Create(context.Background(), pool, org.NewOrg{Name: name, Slug: newSlug(t)})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// newSlug returns a slug no other test uses.
func newSlug(t *testing.T) string {
	t.Helper()
	return "test-" + randomHex(t, 6)
}

// randomHex returns n random bytes in hex.
func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
