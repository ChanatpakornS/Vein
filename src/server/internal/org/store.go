package org

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// Org is a tenant: one hospital, or a group of hospitals.
type Org struct {
	ID   string
	Name string
	// Slug is the organisation's subdomain, such as wattana in
	// wattana.vein.example, or empty for an organisation without an address.
	Slug       string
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

// DefaultTimeZone is the time zone of an organisation created without one:
// migration 0001's default.
const DefaultTimeZone = "Asia/Bangkok"

// ErrInvalidTimeZone reports a time zone that is not an IANA zone
// PostgreSQL knows (migration 0026, AC-66).
var ErrInvalidTimeZone = errors.New("the time zone is not an IANA time zone")

// MaxNameLength is the most characters (Unicode code points) an organisation
// or unit name may have once trimmed. Migration 0002 caps orgs.name and
// units.name at the same number, in orgs_name_length and units_name_length.
const MaxNameLength = names.MaxLength

// unitColumns are the columns scanUnit reads, in its order.
const unitColumns = "id::text, COALESCE(parent_id::text, ''), name, is_trading_boundary"

// CreateOrg creates an organisation and its root unit in one transaction. The
// root takes the organisation's name and is a trading boundary. The name is
// trimmed of whitespace and invisible spaces at both ends; if no visible
// character is left (see names.Visible), CreateOrg returns an error wrapping
// ErrEmptyName. A name with a NUL byte, one that is not valid UTF-8, or one
// longer than MaxNameLength once trimmed returns an error wrapping
// ErrInvalidName.
func CreateOrg(ctx context.Context, pool *db.AppPool, name string) (Org, error) {
	return create(ctx, pool, NewOrg{Name: name}, false)
}

// NewOrg is the input to Create and Insert.
type NewOrg struct {
	Name string
	// Slug is the organisation's subdomain (see ValidSlug); Create requires
	// one, and Insert stores none if it is empty.
	Slug string
	// TimeZone is its IANA time zone, such as Asia/Bangkok; empty is
	// DefaultTimeZone.
	TimeZone string
}

// Create creates an organisation with its address and its root unit, as
// CreateOrg does, in one transaction of its own. A slug ValidSlug refuses
// returns an error wrapping ErrInvalidSlug, one another organisation has,
// one wrapping ErrSlugTaken, and a time zone the database does not know,
// one wrapping ErrInvalidTimeZone.
func Create(ctx context.Context, pool *db.AppPool, in NewOrg) (Org, error) {
	return create(ctx, pool, in, true)
}

// create is Create, which needs a slug, and CreateOrg, which takes none.
func create(ctx context.Context, pool *db.AppPool, in NewOrg, needSlug bool) (Org, error) {
	// Every refusal that needs no database comes before the database is
	// reached.
	if _, err := names.Clean(in.Name); err != nil {
		return Org{}, fmt.Errorf("create organisation: %w", err)
	}
	if needSlug && !ValidSlug(in.Slug) {
		return Org{}, fmt.Errorf("create organisation: %w", ErrInvalidSlug)
	}
	// The ID comes first: InOrg scopes the transaction to it, and the orgs
	// policy accepts only the row whose ID is the transaction's organisation.
	var id string
	if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		return Org{}, fmt.Errorf("create organisation: generate ID: %w", err)
	}
	var o Org
	err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
		var err error
		o, err = Insert(ctx, tx, in)
		return err
	})
	if err != nil {
		return Org{}, fmt.Errorf("create organisation: %w", err)
	}
	return o, nil
}

// Insert creates the organisation tx is scoped to, with its root unit, and
// returns it. Its ID is the one db.InOrg scoped tx to. The name is cleaned as
// CreateOrg cleans it. An empty slug stores none; any other is checked as
// Create checks it. A time zone the database does not know (migration
// 0026) is refused; an empty one is DefaultTimeZone. A refusal returns the
// package's error, never the database's: ErrEmptyName, ErrInvalidName,
// ErrInvalidSlug, ErrSlugTaken, ErrInvalidTimeZone, or one wrapping
// db.ErrNotFound when no organisation scopes tx. Insert writes in a
// savepoint, so a refusal leaves tx usable.
func Insert(ctx context.Context, tx pgx.Tx, in NewOrg) (Org, error) {
	name, err := names.Clean(in.Name)
	if err != nil {
		return Org{}, fmt.Errorf("insert organisation: %w", err)
	}
	if in.Slug != "" && !ValidSlug(in.Slug) {
		return Org{}, fmt.Errorf("insert organisation: %w", ErrInvalidSlug)
	}
	zone := in.TimeZone
	if zone == "" {
		zone = DefaultTimeZone
	}
	o := Org{Name: name, Slug: in.Slug}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		err := sp.QueryRow(ctx, `
			INSERT INTO orgs (id, name, slug, time_zone) SELECT current_org_id(), $1, NULLIF($2, ''), $3
			WHERE current_org_id() IS NOT NULL RETURNING id::text, time_zone`,
			name, in.Slug, zone,
		).Scan(&o.ID, &o.TimeZone)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("organisation: %w", db.ErrNotFound)
		}
		if err != nil {
			return orgWriteError(err)
		}
		if err := sp.QueryRow(ctx,
			"INSERT INTO units (name, is_trading_boundary) VALUES ($1, true) RETURNING id::text", name,
		).Scan(&o.RootUnitID); err != nil {
			return orgWriteError(err)
		}
		return nil
	})
	if err != nil {
		return Org{}, fmt.Errorf("insert organisation: %w", err)
	}
	return o, nil
}

// orgWriteError returns the package's error for a write to orgs or units that
// one of their constraints refused, and err itself for any other failure,
// which callers log and never show. It does not pass the database's error on,
// because its detail repeats the row's values.
func orgWriteError(err error) error {
	switch {
	case db.ConstraintViolated(err, "orgs_slug_unique"):
		return ErrSlugTaken
	case db.ConstraintViolated(err, "orgs_slug_format"):
		return ErrInvalidSlug
	case db.ConstraintViolated(err, "orgs_name_check"), db.ConstraintViolated(err, "units_name_check"):
		return ErrEmptyName
	case db.ConstraintViolated(err, "orgs_name_length"), db.ConstraintViolated(err, "units_name_length"):
		return ErrInvalidName
	case db.ConstraintViolated(err, "orgs_time_zone_check"):
		return ErrInvalidTimeZone
	}
	return err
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
