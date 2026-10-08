package org

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Errors about an organisation's address.
var (
	// ErrInvalidSlug reports a slug ValidSlug refuses.
	ErrInvalidSlug = errors.New("invalid organisation address")
	// ErrSlugTaken reports a slug another organisation has.
	ErrSlugTaken = errors.New("another organisation has this address")
)

// reservedSlugs are subdomains Vein may need for itself.
var reservedSlugs = map[string]bool{
	"admin": true, "api": true, "app": true, "assets": true, "auth": true, "docs": true,
	"help": true, "line": true, "mail": true, "static": true, "status": true, "support": true, "www": true,
}

// ValidSlug reports whether s can be a new organisation's subdomain: it is
// well formed (see wellFormedSlug) and not reserved. Migration 0006 checks
// the same, apart from the reserved slugs.
func ValidSlug(s string) bool {
	return wellFormedSlug(s) && !reservedSlugs[s]
}

// wellFormedSlug reports whether s has a subdomain's form: 3 to 40 lower-case
// ASCII letters, digits and hyphens, starting with a letter and ending with a
// letter or digit, with no "--". It does not consult the reserved slugs, so
// an organisation that holds a slug reserved after it took it stays found.
func wellFormedSlug(s string) bool {
	if len(s) < 3 || len(s) > 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z':
		case '0' <= c && c <= '9', c == '-':
			if i == 0 {
				return false
			}
			if c == '-' && (i == len(s)-1 || s[i+1] == '-') {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// IDBySlug returns the ID of the organisation whose slug is slug. It is the
// one read that crosses organisations, through the reviewed SECURITY DEFINER
// function org_by_slug, and it learns nothing else about the organisation:
// read the rest in a transaction scoped to the ID. A slug no organisation
// has, and a malformed one, return an error wrapping db.ErrNotFound; a
// malformed slug never reaches the database. Only the slug's form is
// checked, not the reserved slugs: they bind new addresses (Create, Insert),
// so reserving a name later does not hide an organisation that holds it.
// The match is exact, so the caller lowercases the host's first label before
// calling, since DNS names are case-insensitive.
func IDBySlug(ctx context.Context, pool *db.AppPool, slug string) (string, error) {
	if !wellFormedSlug(slug) {
		return "", fmt.Errorf("organisation address: %w", db.ErrNotFound)
	}
	var id *string
	if err := pool.QueryRow(ctx, "SELECT public.org_by_slug($1)::text", slug).Scan(&id); err != nil {
		return "", fmt.Errorf("find organisation by address: %w", err)
	}
	if id == nil {
		return "", fmt.Errorf("organisation address: %w", db.ErrNotFound)
	}
	return *id, nil
}

// Get returns the organisation tx is scoped to, with its root unit. Without
// one, it returns an error wrapping db.ErrNotFound.
func Get(ctx context.Context, tx pgx.Tx) (Org, error) {
	var o Org
	err := tx.QueryRow(ctx, `
		SELECT o.id::text, o.name, coalesce(o.slug, ''), o.time_zone, u.id::text
		FROM orgs o JOIN units u ON u.org_id = o.id AND u.parent_id IS NULL
		WHERE o.id = current_org_id()`,
	).Scan(&o.ID, &o.Name, &o.Slug, &o.TimeZone, &o.RootUnitID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Org{}, fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	if err != nil {
		return Org{}, fmt.Errorf("get organisation: %w", err)
	}
	return o, nil
}
