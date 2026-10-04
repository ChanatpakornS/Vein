package org

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// Org is a tenant: one hospital, or a group of hospitals.
type Org struct {
	ID         string
	Name       string
	TimeZone   string
	RootUnitID string
}

// ErrEmptyName reports a name with no visible character. It is
// names.ErrEmpty, which every store returns for such a name.
var ErrEmptyName = names.ErrEmpty

// ErrInvalidName reports a name that cannot be stored: one with a NUL byte,
// one that is not valid UTF-8, or one longer than MaxNameLength characters.
// It is names.ErrInvalid, which every store returns for such a name.
var ErrInvalidName = names.ErrInvalid

// MaxNameLength is the most characters (Unicode code points) an organisation
// or unit name may have once trimmed. Migration 0002 caps orgs.name and
// units.name at the same number, in orgs_name_length and units_name_length.
const MaxNameLength = names.MaxLength

// unitColumns are the columns scanUnit reads, in its order.
const unitColumns = "id::text, COALESCE(parent_id::text, ''), name, is_trading_boundary"

// CreateOrg creates an organisation and its root unit in one transaction. The
// root takes the organisation's name and is a trading boundary. The name is
// trimmed of whitespace and invisible spaces at both ends; if nothing is
// left, CreateOrg returns an error wrapping ErrEmptyName. A name with a NUL
// byte, one that is not valid UTF-8, or one longer than MaxNameLength once
// trimmed returns an error wrapping ErrInvalidName.
func CreateOrg(ctx context.Context, pool *pgxpool.Pool, name string) (Org, error) {
	name, err := names.Clean(name)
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
	if err := db.CheckID(id); err != nil {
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
