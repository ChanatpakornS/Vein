package org

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Errors returned by the unit edits, besides db.ErrNotFound, the name errors
// (ErrEmptyName, ErrInvalidName) and the move errors (ErrMoveRoot, ErrCycle).
var (
	// ErrDuplicateName reports a name that another unit under the same parent
	// already has.
	ErrDuplicateName = errors.New("another unit under the same parent has this name")
	// ErrRootBoundary reports an attempt to unmark the root as a trading
	// boundary.
	ErrRootBoundary = errors.New("the root unit is always a trading boundary")
	// ErrImmutableID reports an attempt to give a unit another ID.
	ErrImmutableID = errors.New("a unit's ID cannot change")
)

// AddUnit creates a unit under parentID in the organisation tx is scoped to,
// and returns it (AC-01). The new unit is not a trading boundary. The name is
// cleaned as CreateOrg cleans an organisation's name, and an error wraps
// ErrEmptyName or ErrInvalidName if it cannot be used. A parent that is not a
// unit of this organisation, whether another organisation's, one that exists
// nowhere or an ID that is not a UUID, returns an error wrapping
// db.ErrNotFound, as does a transaction that no organisation scopes. A name
// that a sibling already has returns an error wrapping ErrDuplicateName.
func AddUnit(ctx context.Context, tx pgx.Tx, parentID, name string) (Unit, error) {
	name, err := cleanName(name)
	if err != nil {
		return Unit{}, fmt.Errorf("add unit: %w", err)
	}
	// PostgreSQL would fail to cast a malformed ID and abort tx. The error
	// does not quote the ID, which may be any caller's text.
	if !isUUID(parentID) {
		return Unit{}, fmt.Errorf("add unit: parent unit: malformed ID: %w", db.ErrNotFound)
	}
	// The parent is selected, so row-level security decides whether it
	// exists: another organisation's unit, or any unit when no organisation
	// scopes tx, selects no row, and nothing is inserted.
	u, err := scanUnit(tx.QueryRow(ctx,
		"INSERT INTO units (parent_id, name) SELECT id, $2 FROM units WHERE id = $1 RETURNING "+unitColumns,
		parentID, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return Unit{}, fmt.Errorf("add unit: parent unit %q: %w", parentID, db.ErrNotFound)
	}
	if err != nil {
		return Unit{}, fmt.Errorf("add unit: %w", unitWriteError(err))
	}
	return u, nil
}

// RenameUnit changes the name of unit id in the organisation tx is scoped to
// (AC-01). The name is cleaned and checked as AddUnit does. A unit that is not
// this organisation's returns an error wrapping db.ErrNotFound, and a name
// that a sibling already has, one wrapping ErrDuplicateName.
func RenameUnit(ctx context.Context, tx pgx.Tx, id, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return fmt.Errorf("rename unit: %w", err)
	}
	if !isUUID(id) {
		return fmt.Errorf("rename unit: malformed ID: %w", db.ErrNotFound)
	}
	tag, err := tx.Exec(ctx, "UPDATE units SET name = $2 WHERE id = $1", id, name)
	if err != nil {
		return fmt.Errorf("rename unit %q: %w", id, unitWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("rename unit %q: %w", id, db.ErrNotFound)
	}
	return nil
}

// MoveUnit puts unit id, with its subtree, under newParentID in the
// organisation tx is scoped to (AC-01). If either unit is not this
// organisation's, MoveUnit returns an error wrapping db.ErrNotFound; for the
// root, one wrapping ErrMoveRoot; for a move under the unit itself or one of
// its descendants, one wrapping ErrCycle; and if a child of the new parent has
// the unit's name, one wrapping ErrDuplicateName. A move under the unit's
// current parent changes nothing.
//
// The database refuses to move the root, but not a cycle below it, so
// MoveUnit is what keeps the tree whole. It locks the organisation until tx
// ends, and checks the move against the tree as it stands once it holds the
// lock: a concurrent move in the same organisation waits for tx to end. Under
// repeatable read or serializable, a move in a transaction whose snapshot
// predates another, committed move fails with a serialization error (SQLSTATE
// 40001), to be retried, instead of being checked against a stale tree.
func MoveUnit(ctx context.Context, tx pgx.Tx, id, newParentID string) error {
	switch {
	case !isUUID(id):
		return fmt.Errorf("move unit: malformed unit ID: %w", db.ErrNotFound)
	case !isUUID(newParentID):
		return fmt.Errorf("move unit: malformed parent ID: %w", db.ErrNotFound)
	}
	// The tree holds IDs as PostgreSQL writes them, in lower case.
	id, newParentID = strings.ToLower(id), strings.ToLower(newParentID)

	// Two moves each checked against a tree without the other could together
	// form a cycle, so moves take turns: each first writes the organisation's
	// row, unchanged. A write, not SELECT ... FOR UPDATE: under repeatable
	// read and serializable, a row lock lets through a transaction whose
	// snapshot predates a move committed since, while writing a row that
	// another transaction wrote since the snapshot fails.
	tag, err := tx.Exec(ctx, "UPDATE orgs SET id = id WHERE id = current_org_id()")
	if err != nil {
		return fmt.Errorf("move unit: lock organisation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// No organisation scopes tx, or it names none that exists, so no
		// unit is visible.
		return fmt.Errorf("move unit %q: %w", id, db.ErrNotFound)
	}
	tree, err := LoadTree(ctx, tx)
	if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	// The tree holds only this organisation's units, so another
	// organisation's unit is unknown to it, as is one that exists nowhere.
	if err := tree.CheckMove(id, newParentID); errors.Is(err, ErrUnknownUnit) {
		return fmt.Errorf("move unit: %w: %w", db.ErrNotFound, err)
	} else if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	tag, err = tx.Exec(ctx, "UPDATE units SET parent_id = $2 WHERE id = $1", id, newParentID)
	if err != nil {
		return fmt.Errorf("move unit %q: %w", id, unitWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("move unit %q: %w", id, db.ErrNotFound)
	}
	return nil
}

// SetBoundary marks unit id as a trading boundary, or unmarks it, in the
// organisation tx is scoped to (AC-02). Unmarking the root returns an error
// wrapping ErrRootBoundary, because the root is always a boundary. A unit that
// is not this organisation's returns an error wrapping db.ErrNotFound.
func SetBoundary(ctx context.Context, tx pgx.Tx, id string, boundary bool) error {
	if !isUUID(id) {
		return fmt.Errorf("set boundary: malformed unit ID: %w", db.ErrNotFound)
	}
	tag, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = $2 WHERE id = $1", id, boundary)
	if err != nil {
		return fmt.Errorf("set boundary on unit %q: %w", id, unitWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("set boundary on unit %q: %w", id, db.ErrNotFound)
	}
	return nil
}

// unitWriteError returns the package's error for a write to units that one of
// its constraints refused, and err itself for any other failure. It does not
// pass the database's error on, because its detail repeats the row's values,
// such as the name. Several of these constraints back a check the edits make
// first, in Go; they refuse a write only if a concurrent statement got in
// between, or if the check and the schema came to disagree.
func unitWriteError(err error) error {
	switch {
	case db.ConstraintViolated(err, "units_sibling_name_unique"):
		return ErrDuplicateName
	case db.ConstraintViolated(err, "units_root_is_boundary"):
		return ErrRootBoundary
	case db.ConstraintViolated(err, "units_keep_root"):
		return ErrMoveRoot
	case db.ConstraintViolated(err, "units_not_own_parent"):
		return ErrCycle
	case db.ConstraintViolated(err, "units_id_immutable"):
		return ErrImmutableID
	case db.ConstraintViolated(err, "units_parent_fk"):
		return db.ErrNotFound
	case db.ConstraintViolated(err, "units_name_check"):
		return ErrEmptyName
	case db.ConstraintViolated(err, "units_name_length"):
		return ErrInvalidName
	}
	return err
}
