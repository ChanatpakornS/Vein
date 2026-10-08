package org_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (QA): the slug is the one thing reachable across organisations, so
// the migration's own check must refuse every address org.ValidSlug refuses,
// apart from the reserved ones only Go knows, and accept every one it
// accepts, up to each boundary. A Go-only check would let a write that does
// not go through org.Create store an address no Go code would. The cases
// write to orgs as the schema owner, whom row-level security does not
// restrict, each in a savepoint of a transaction that rolls back, so nothing
// of them reaches another test.
func TestAC58TheDatabasesSlugCheckAgreesWithValidSlug(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	appRole := currentUser(t, app)

	// Each stored slug is a fresh one, so no case meets a slug another test
	// left; each refused one is written out, since the check refuses it
	// whatever else the table holds.
	short := "q" + randomHex(t, 1)                     // 3, the shortest
	long := "qa" + strings.Repeat(randomHex(t, 1), 19) // 40, the longest
	cases := []struct {
		name string
		slug *string
		// want is the constraint the database names, or "" for a slug it
		// stores.
		want string
		// goOnly marks a slug the database stores although ValidSlug refuses
		// it, which only the reserved subdomains are.
		goOnly bool
	}{
		{name: "3 characters, the shortest", slug: &short},
		{name: "40 characters, the longest", slug: &long},
		{name: "digits inside", slug: ptr("qa1" + randomHex(t, 3))},
		{name: "a hyphen inside", slug: ptr("qa-" + randomHex(t, 3))},
		{name: "no slug at all", slug: nil},
		{name: "www, which Vein keeps for itself", slug: ptr("www"), goOnly: true},

		{name: "2 characters", slug: ptr("qa"), want: "orgs_slug_format"},
		{name: "1 character", slug: ptr("q"), want: "orgs_slug_format"},
		{name: "41 characters", slug: ptr("qa" + strings.Repeat("b", 39)), want: "orgs_slug_format"},
		{name: "100 characters", slug: ptr(strings.Repeat("b", 100)), want: "orgs_slug_format"},
		{name: "empty", slug: ptr(""), want: "orgs_slug_format"},
		{name: "a leading digit", slug: ptr("1qa"), want: "orgs_slug_format"},
		{name: "a leading hyphen", slug: ptr("-qa"), want: "orgs_slug_format"},
		{name: "a trailing hyphen", slug: ptr("qab-"), want: "orgs_slug_format"},
		{name: "hyphens only", slug: ptr("---"), want: "orgs_slug_format"},
		{name: "two hyphens inside", slug: ptr("ab--cd"), want: "orgs_slug_format"},
		{name: "two hyphens inside four characters", slug: ptr("a--b"), want: "orgs_slug_format"},
		{name: "an encoded name, which DNS reserves", slug: ptr("xn--abc"), want: "orgs_slug_format"},
		{name: "upper case", slug: ptr("Qab"), want: "orgs_slug_format"},
		{name: "all upper case", slug: ptr("TEST-ORG-A"), want: "orgs_slug_format"},
		{name: "an underscore", slug: ptr("qa_bc"), want: "orgs_slug_format"},
		{name: "a dot", slug: ptr("qa.bc"), want: "orgs_slug_format"},
		{name: "a host name", slug: ptr("qab.vein.example"), want: "orgs_slug_format"},
		{name: "a slash", slug: ptr("qab/cd"), want: "orgs_slug_format"},
		{name: "a space inside", slug: ptr("qa bc"), want: "orgs_slug_format"},
		{name: "a leading space", slug: ptr(" qab"), want: "orgs_slug_format"},
		{name: "a trailing space", slug: ptr("qab "), want: "orgs_slug_format"},
		{name: "a trailing newline", slug: ptr("qab\n"), want: "orgs_slug_format"},
		{name: "non-ASCII", slug: ptr("wát-na"), want: "orgs_slug_format"},
		{name: "Thai", slug: ptr("วัฒนา"), want: "orgs_slug_format"},
	}

	tx := rolledBackTx(t, admin)
	for _, tc := range cases {
		t.Run("AC-58/"+tc.name, func(t *testing.T) {
			inSavepoint(t, tx, func(sp pgx.Tx) {
				_, err := sp.Exec(ctx,
					"INSERT INTO public.orgs (id, name, slug) VALUES (gen_random_uuid(), 'QA VEIN-016', $1)", tc.slug)
				switch {
				case tc.want == "" && err != nil:
					t.Errorf("the database refused the slug %s: %v; want it stored", show(tc.slug), err)
				case tc.want != "" && !db.ConstraintViolated(err, tc.want):
					t.Errorf("the database answered %v for the slug %s; want a violation of %s", err, show(tc.slug), tc.want)
				}
			})
			// Go and the database agree, apart from the reserved slugs,
			// which the database does not know.
			if tc.slug == nil {
				return
			}
			if got, want := org.ValidSlug(*tc.slug), tc.want == "" && !tc.goOnly; got != want {
				t.Errorf("ValidSlug(%s) = %v; the database stores it: %v", show(tc.slug), got, tc.want == "")
			}
		})
	}

	t.Run("AC-58/a slug another organisation has is refused", func(t *testing.T) {
		inSavepoint(t, tx, func(sp pgx.Tx) {
			taken := "qa" + randomHex(t, 4)
			if _, err := sp.Exec(ctx,
				"INSERT INTO public.orgs (id, name, slug) VALUES (gen_random_uuid(), 'QA VEIN-016', $1)", taken); err != nil {
				t.Fatalf("premise: the first organisation with the slug: %v", err)
			}
			inSavepoint(t, sp, func(sp2 pgx.Tx) {
				_, err := sp2.Exec(ctx,
					"INSERT INTO public.orgs (id, name, slug) VALUES (gen_random_uuid(), 'QA VEIN-016', $1)", taken)
				if !db.ConstraintViolated(err, "orgs_slug_unique") {
					t.Errorf("a second organisation with the slug %q: error = %v, want a violation of orgs_slug_unique", taken, err)
				}
			})
			// An organisation has no address until an operator gives it one,
			// so the unique constraint must accept every one without a slug.
			for range 3 {
				if _, err := sp.Exec(ctx,
					"INSERT INTO public.orgs (id, name, slug) VALUES (gen_random_uuid(), 'QA VEIN-016', NULL)"); err != nil {
					t.Errorf("another organisation without a slug: %v", err)
				}
			}
		})
	})

	t.Run("AC-58/an update of a slug is held to the same rules", func(t *testing.T) {
		inSavepoint(t, tx, func(sp pgx.Tx) {
			taken, mine := "qa"+randomHex(t, 4), "qa"+randomHex(t, 4)
			if _, err := sp.Exec(ctx,
				"INSERT INTO public.orgs (id, name, slug) VALUES (gen_random_uuid(), 'QA VEIN-016', $1)", taken); err != nil {
				t.Fatalf("premise: another organisation's slug: %v", err)
			}
			var id string
			if err := sp.QueryRow(ctx,
				"INSERT INTO public.orgs (id, name, slug) VALUES (gen_random_uuid(), 'QA VEIN-016', $1) RETURNING id::text",
				mine).Scan(&id); err != nil {
				t.Fatalf("premise: an organisation to update: %v", err)
			}
			updates := []struct{ name, slug, want string }{
				{"to a slug another organisation has", taken, "orgs_slug_unique"},
				{"to an invalid slug", "Not A Slug", "orgs_slug_format"},
				{"to its own slug", mine, ""},
			}
			for _, u := range updates {
				inSavepoint(t, sp, func(sp2 pgx.Tx) {
					_, err := sp2.Exec(ctx, "UPDATE public.orgs SET slug = $1 WHERE id = $2", u.slug, id)
					switch {
					case u.want == "" && err != nil:
						t.Errorf("an update %s: %v, want it stored", u.name, err)
					case u.want != "" && !db.ConstraintViolated(err, u.want):
						t.Errorf("an update %s: error = %v, want a violation of %s", u.name, err, u.want)
					}
				})
			}
			inSavepoint(t, sp, func(sp2 pgx.Tx) {
				if _, err := sp2.Exec(ctx, "UPDATE public.orgs SET slug = NULL WHERE id = $1", id); err != nil {
					t.Errorf("an update to no slug: %v", err)
				}
			})
		})
	})

	t.Run("AC-58/only the application role may find an organisation by slug", func(t *testing.T) {
		inSavepoint(t, tx, func(sp pgx.Tx) {
			other := "qa_vein016_" + randomHex(t, 6)
			if _, err := sp.Exec(ctx, "CREATE ROLE "+pgx.Identifier{other}.Sanitize()+" NOLOGIN"); err != nil {
				t.Fatalf("premise: a role without the grant: %v", err)
			}
			lookup := func(role string) error {
				return asRole(t, sp, role, func(q pgx.Tx) error {
					var id *string
					return q.QueryRow(ctx, "SELECT public.org_by_slug($1)::text", "qa-nobody").Scan(&id)
				})
			}
			if err := lookup(other); !testdb.SQLState(err, "42501") {
				t.Errorf("org_by_slug as a role without the grant: error = %v, want permission denied (42501)", err)
			}
			if err := lookup(appRole); err != nil {
				t.Errorf("org_by_slug as %s: %v, want it allowed", appRole, err)
			}
		})
	})
}

// AC-58 (QA): org_by_slug names public.orgs with its schema and pins its
// search_path, so a temporary table named orgs on the caller's search_path
// cannot stand in for it: a caller who could leave one behind would
// otherwise choose which organisation a slug resolves to, before anyone
// signs in. The premise shows the same table does hide public.orgs from the
// caller's own unqualified query.
func TestAC58OrgBySlugReadsPublicOrgsBehindATemporaryOrgsTable(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	tx := rolledBackTx(t, admin)

	slug := "qa" + randomHex(t, 4)
	var want string
	if err := tx.QueryRow(ctx,
		"INSERT INTO public.orgs (id, name, slug) VALUES (gen_random_uuid(), 'QA VEIN-016', $1) RETURNING id::text",
		slug).Scan(&want); err != nil {
		t.Fatalf("premise: an organisation with a slug: %v", err)
	}
	if _, err := tx.Exec(ctx, "CREATE TEMP TABLE orgs (id uuid, name text, slug text)"); err != nil {
		t.Fatalf("premise: a temporary table named orgs: %v", err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO pg_temp.orgs (id, name, slug) VALUES (gen_random_uuid(), 'QA shadow', $1)", slug); err != nil {
		t.Fatalf("premise: the shadowing row: %v", err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL search_path = pg_temp, public"); err != nil {
		t.Fatalf("premise: the search_path: %v", err)
	}
	var shadowed string
	if err := tx.QueryRow(ctx, "SELECT id::text FROM orgs WHERE slug = $1", slug).Scan(&shadowed); err != nil {
		t.Fatalf("premise: the unqualified name orgs: %v", err)
	}
	if shadowed == want {
		t.Fatalf("premise: the unqualified name orgs still reads public.orgs (%s), so the case proves nothing", want)
	}

	t.Run("AC-58/org_by_slug reads public.orgs, not the temporary table", func(t *testing.T) {
		err := asRole(t, tx, appRole, func(q pgx.Tx) error {
			var got *string
			if err := q.QueryRow(ctx, "SELECT public.org_by_slug($1)::text", slug).Scan(&got); err != nil {
				return err
			}
			if got == nil || *got != want {
				t.Errorf("org_by_slug(%q) behind a temporary orgs = %s, want public.orgs' %s", slug, show(got), want)
			}
			return nil
		})
		if err != nil {
			t.Errorf("org_by_slug behind a temporary orgs: %v", err)
		}
	})
}

// AC-58 (QA): an address no organisation has reads as missing, whatever it
// holds. A slug shaped as a LIKE wildcard, a very long one, an injection
// attempt or a host name must not match another organisation, and must not
// fail either, since a failure would tell a caller apart from a miss. A
// known slug still reads after them, so none of them left the pool's
// connection in another state.
func TestAC58IDBySlugReadsEveryOddAddressAsMissing(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	// The organisation is written as the schema owner and deleted when the
	// test ends: only its address and ID matter here, so it needs no root
	// unit, which no one may delete.
	known := committedOrg(t, testdb.Admin(t), "qa"+randomHex(t, 4))

	odd := []struct{ name, slug string }{
		{"a LIKE wildcard for every slug", "%"},
		{"a LIKE wildcard with the known slug's prefix", known.Slug[:len(known.Slug)-1] + "%"},
		{"a single-character LIKE wildcard", "_"},
		{"the known slug with its last character as a wildcard", known.Slug[:len(known.Slug)-1] + "_"},
		{"a regular expression", ".*"},
		{"the known slug in upper case", strings.ToUpper(known.Slug)},
		{"the known slug with surrounding spaces", " " + known.Slug + " "},
		{"the known slug with a trailing newline", known.Slug + "\n"},
		{"the known slug as a host name", known.Slug + ".vein.example"},
		{"an injection attempt", "'; DROP TABLE orgs; --"},
		{"an injection attempt that would widen the match", known.Slug + "' OR '1'='1"},
		{"100000 characters", strings.Repeat("a", 100000)},
		{"non-ASCII", "วัฒนา"},
		{"empty", ""},
		{"an address no organisation has", "qa-nobody-" + known.Slug[len(known.Slug)-6:]},
	}
	for _, tc := range odd {
		t.Run("AC-58/"+tc.name+" is not found", func(t *testing.T) {
			id, err := org.IDBySlug(ctx, pool, tc.slug)
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("IDBySlug(%s) = %q, %v; want an error wrapping ErrNotFound", show(&tc.slug), id, err)
			}
			if id != "" {
				t.Errorf("IDBySlug(%s) returned the ID %q with its error", show(&tc.slug), id)
			}
		})
	}
	t.Run("AC-58/the known address still reads after them", func(t *testing.T) {
		if got, err := org.IDBySlug(ctx, pool, known.Slug); err != nil || got != known.ID {
			t.Errorf("IDBySlug(%q) = %q, %v; want %q", known.Slug, got, err, known.ID)
		}
	})
}

// committedOrg writes an organisation with the address slug through admin,
// the schema owner's pool, and deletes it when the test ends, so that the
// row a pool's own connection must see does not stay in the shared test
// database.
func committedOrg(t *testing.T, admin *pgxpool.Pool, slug string) org.Org {
	t.Helper()
	ctx := context.Background()
	o := org.Org{Name: "QA VEIN-016", Slug: slug}
	if err := admin.QueryRow(ctx,
		"INSERT INTO public.orgs (id, name, slug) VALUES (gen_random_uuid(), $1, $2) RETURNING id::text",
		o.Name, o.Slug).Scan(&o.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM public.orgs WHERE id = $1", o.ID); err != nil {
			t.Errorf("delete organisation %s: %v", o.ID, err)
		}
	})
	return o
}

// rolledBackTx begins a transaction on admin and rolls it back when the test
// ends, so its cases leave nothing in the shared test database.
func rolledBackTx(t *testing.T, admin *pgxpool.Pool) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("roll the cases back: %v", err)
		}
	})
	return tx
}

// inSavepoint runs fn in a savepoint of tx and rolls it back, so a statement
// the database refuses leaves tx usable for the next case.
func inSavepoint(t *testing.T, tx pgx.Tx, fn func(pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := sp.Rollback(ctx); err != nil {
			t.Errorf("roll the case back: %v", err)
		}
	}()
	fn(sp)
}

// asRole runs fn with the role set to role, in a savepoint of tx, so the
// role and anything the database refuses are both rolled back.
func asRole(t *testing.T, tx pgx.Tx, role string, fn func(pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	var err error
	inSavepoint(t, tx, func(sp pgx.Tx) {
		if _, setErr := sp.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize()); setErr != nil {
			t.Fatalf("set the role to %s: %v", role, setErr)
		}
		err = fn(sp)
	})
	return err
}

// currentUser returns the role pool's connections run as.
func currentUser(t *testing.T, pool *db.AppPool) string {
	t.Helper()
	var role string
	if err := pool.QueryRow(context.Background(), "SELECT current_user::text").Scan(&role); err != nil {
		t.Fatal(err)
	}
	return role
}

// ptr returns a pointer to s, for a slug a case writes out.
func ptr(s string) *string { return &s }

// show writes a slug as a case names it, with a long one shortened.
func show(s *string) string {
	switch {
	case s == nil:
		return "NULL"
	case len(*s) > 40:
		return fmt.Sprintf("%q… (%d characters)", (*s)[:40], len(*s))
	}
	return fmt.Sprintf("%q", *s)
}
