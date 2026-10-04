package org

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Org is a tenant: one hospital, or a group of hospitals.
type Org struct {
	ID         string
	Name       string
	TimeZone   string
	RootUnitID string
}

// ErrEmptyName reports a name with no visible character.
var ErrEmptyName = errors.New("name is required")

// unitColumns are the columns scanUnit reads, in its order.
const unitColumns = "id::text, COALESCE(parent_id::text, ''), name, is_trading_boundary"

// CreateOrg creates an organisation and its root unit in one transaction. The
// root takes the organisation's name and is a trading boundary. The name is
// trimmed of whitespace and invisible spaces at both ends; if nothing is
// left, CreateOrg returns ErrEmptyName.
func CreateOrg(ctx context.Context, pool *pgxpool.Pool, name string) (Org, error) {
	name = trimName(name)
	if name == "" {
		return Org{}, ErrEmptyName
	}
	// The ID comes first: InOrg scopes the transaction to it, and the orgs
	// policy accepts only the row whose ID is the transaction's organisation.
	var id string
	if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		return Org{}, fmt.Errorf("create organisation: generate ID: %w", err)
	}
	o := Org{ID: id, Name: name}
	err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			"INSERT INTO orgs (id, name) VALUES ($1, $2) RETURNING time_zone", id, name,
		).Scan(&o.TimeZone); err != nil {
			return fmt.Errorf("insert organisation: %w", err)
		}
		if err := tx.QueryRow(ctx,
			"INSERT INTO units (name, is_trading_boundary) VALUES ($1, true) RETURNING id::text", name,
		).Scan(&o.RootUnitID); err != nil {
			return fmt.Errorf("insert root unit: %w", err)
		}
		return nil
	})
	if err != nil {
		return Org{}, fmt.Errorf("create organisation: %w", err)
	}
	return o, nil
}

// GetUnit returns a unit of the organisation tx is scoped to. A unit of
// another organisation, an unknown ID and an ID that is not a UUID all return
// an error wrapping db.ErrNotFound.
func GetUnit(ctx context.Context, tx pgx.Tx, id string) (Unit, error) {
	// PostgreSQL would fail to cast a malformed ID and abort tx, so answer
	// here: such an ID names no unit.
	if !isUUID(id) {
		return Unit{}, fmt.Errorf("unit %q: %w", id, db.ErrNotFound)
	}
	u, err := scanUnit(tx.QueryRow(ctx, "SELECT "+unitColumns+" FROM units WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Unit{}, fmt.Errorf("unit %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Unit{}, fmt.Errorf("get unit %q: %w", id, err)
	}
	return u, nil
}

// LoadTree returns the whole unit tree of the organisation tx is scoped to.
// If tx sees no unit, as when no organisation scopes it, LoadTree returns an
// error wrapping db.ErrNotFound.
func LoadTree(ctx context.Context, tx pgx.Tx) (*Tree, error) {
	// Ordered so that NewTree names the same unit in an error every time.
	rows, err := tx.Query(ctx, "SELECT "+unitColumns+" FROM units ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	units, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Unit, error) { return scanUnit(row) })
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	if len(units) == 0 {
		return nil, fmt.Errorf("load tree: no units: %w", db.ErrNotFound)
	}
	tree, err := NewTree(units)
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	return tree, nil
}

func scanUnit(row pgx.Row) (Unit, error) {
	var u Unit
	err := row.Scan(&u.ID, &u.ParentID, &u.Name, &u.Boundary)
	return u, err
}

// trimName removes from both ends of name every character the name checks in
// the migrations treat as blank: Unicode white space, which takes in ASCII
// whitespace and the no-break spaces, and the zero-width characters U+180E,
// U+200B, U+2060 and U+FEFF.
func trimName(name string) string {
	return strings.TrimFunc(name, func(r rune) bool {
		switch r {
		case 0x180E, 0x200B, 0x2060, 0xFEFF:
			return true
		}
		return unicode.IsSpace(r)
	})
}

// isUUID reports whether s is a UUID in canonical text form: 8-4-4-4-12 hex
// digits in either case.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case '0' <= c && c <= '9', 'a' <= c && c <= 'f', 'A' <= c && c <= 'F':
		default:
			return false
		}
	}
	return true
}
