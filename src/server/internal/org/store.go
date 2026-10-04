package org

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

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

// ErrInvalidName reports a name that cannot be stored: one with a NUL byte,
// one that is not valid UTF-8, or one longer than MaxNameLength characters.
var ErrInvalidName = errors.New("invalid name")

// MaxNameLength is the most characters (Unicode code points) an organisation
// or unit name may have once trimmed. Migration 0002 caps orgs.name and
// units.name at the same number, in orgs_name_length and units_name_length.
const MaxNameLength = 200

// unitColumns are the columns scanUnit reads, in its order.
const unitColumns = "id::text, COALESCE(parent_id::text, ''), name, is_trading_boundary"

// CreateOrg creates an organisation and its root unit in one transaction. The
// root takes the organisation's name and is a trading boundary. The name is
// trimmed of whitespace and invisible spaces at both ends; if nothing is
// left, CreateOrg returns an error wrapping ErrEmptyName. A name with a NUL
// byte, one that is not valid UTF-8, or one longer than MaxNameLength once
// trimmed returns an error wrapping ErrInvalidName.
func CreateOrg(ctx context.Context, pool *pgxpool.Pool, name string) (Org, error) {
	name, err := cleanName(name)
	if err != nil {
		return Org{}, fmt.Errorf("create organisation: %w", err)
	}
	// The ID comes first: InOrg scopes the transaction to it, and the orgs
	// policy accepts only the row whose ID is the transaction's organisation.
	var id string
	if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		return Org{}, fmt.Errorf("create organisation: generate ID: %w", err)
	}
	o := Org{ID: id, Name: name}
	err = db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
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
	if err := checkUnitID(id); err != nil {
		return Unit{}, fmt.Errorf("unit: %w", err)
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

// cleanName returns name trimmed (see trimName), or an error: ErrEmptyName if
// nothing is left, and one wrapping ErrInvalidName if PostgreSQL cannot store
// name as text, which holds no NUL byte and only valid UTF-8, or if it is
// longer than MaxNameLength once trimmed. No error quotes the name.
func cleanName(name string) (string, error) {
	switch {
	case !utf8.ValidString(name):
		return "", fmt.Errorf("name is not valid UTF-8: %w", ErrInvalidName)
	case strings.IndexByte(name, 0) >= 0:
		return "", fmt.Errorf("name contains a NUL character: %w", ErrInvalidName)
	}
	name = trimName(name)
	if name == "" {
		return "", ErrEmptyName
	}
	if utf8.RuneCountInString(name) > MaxNameLength {
		return "", fmt.Errorf("name is longer than %d characters: %w", MaxNameLength, ErrInvalidName)
	}
	return name, nil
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

// checkUnitID returns nil if id is a UUID in canonical text form (see isUUID),
// and otherwise an error wrapping db.ErrNotFound, because such an ID names no
// unit. It answers without asking PostgreSQL, whose failure to cast the ID
// would abort the caller's transaction, and its error does not quote the ID,
// which may be any caller's text, of any length.
func checkUnitID(id string) error {
	if !isUUID(id) {
		return fmt.Errorf("malformed ID: %w", db.ErrNotFound)
	}
	return nil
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
