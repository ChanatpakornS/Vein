package org

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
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
)

// AddUnit creates a unit under parentID in the organisation tx is scoped to,
// and returns it (AC-01). The new unit is not a trading boundary. The name is
// cleaned as CreateOrg cleans an organisation's name, and an error wraps
// ErrEmptyName or ErrInvalidName if it cannot be used. A parent that is not a
// unit of this organisation, whether another organisation's, one that exists
// nowhere or an ID that is not a UUID, returns an error wrapping
// db.ErrNotFound, as does a transaction that no organisation scopes. A name
// that a sibling already has returns an error wrapping ErrDuplicateName.
// Every refusal leaves tx usable: nothing is added, and what tx did before
// is kept. Like every unit edit, AddUnit first takes the organisation's lock;
// see MoveUnit for what that means for concurrent edits.
func AddUnit(ctx context.Context, tx pgx.Tx, parentID, name string) (Unit, error) {
	name, err := names.Clean(name)
	if err != nil {
		return Unit{}, fmt.Errorf("add unit: %w", err)
	}
	if err := db.CheckID(parentID); err != nil {
		return Unit{}, fmt.Errorf("add unit: parent unit: %w", err)
	}
	if err := LockOrg(ctx, tx); errors.Is(err, db.ErrNotFound) {
		return Unit{}, fmt.Errorf("add unit: parent unit %q: %w", parentID, err)
	} else if err != nil {
		return Unit{}, fmt.Errorf("add unit: %w", err)
	}
	// The parent is selected, so row-level security decides whether it
	// exists: another organisation's unit selects no row, and nothing is
	// inserted.
	var u Unit
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		u, err = scanUnit(sp.QueryRow(ctx,
			"INSERT INTO units (parent_id, name) SELECT id, $2 FROM units WHERE id = $1 RETURNING "+unitColumns,
			parentID, name))
		if err != nil {
			return unitWriteError(err)
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Unit{}, fmt.Errorf("add unit: parent unit %q: %w", parentID, db.ErrNotFound)
	}
	if err != nil {
		return Unit{}, fmt.Errorf("add unit: %w", err)
	}
	return u, nil
}

// RenameUnit changes the name of unit id in the organisation tx is scoped to
// (AC-01). The name is cleaned and checked as AddUnit does. A unit that is not
// this organisation's returns an error wrapping db.ErrNotFound, and a name
// that a sibling already has, one wrapping ErrDuplicateName. Every refusal
// leaves tx usable: the unit keeps its name, and what tx did before is kept.
// Like every unit edit, RenameUnit first takes the organisation's lock; see
// MoveUnit for what that means for concurrent edits.
func RenameUnit(ctx context.Context, tx pgx.Tx, id, name string) error {
	name, err := names.Clean(name)
	if err != nil {
		return fmt.Errorf("rename unit: %w", err)
	}
	if err := db.CheckID(id); err != nil {
		return fmt.Errorf("rename unit: %w", err)
	}
	if err := LockOrg(ctx, tx); errors.Is(err, db.ErrNotFound) {
		return fmt.Errorf("rename unit %q: %w", id, err)
	} else if err != nil {
		return fmt.Errorf("rename unit: %w", err)
	}
	if err := execUnitWrite(ctx, tx, "UPDATE units SET name = $2 WHERE id = $1", id, name); err != nil {
		return fmt.Errorf("rename unit %q: %w", id, err)
	}
	return nil
}

// MoveUnit puts unit id, with its subtree, under newParentID in the
// organisation tx is scoped to (AC-01). If either unit is not this
// organisation's, MoveUnit returns an error wrapping db.ErrNotFound; for the
// root, one wrapping ErrMoveRoot; for a move under the unit itself or one of
// its descendants, one wrapping ErrCycle; and if a child of the new parent has
// the unit's name, one wrapping ErrDuplicateName. A move under the unit's
// current parent changes nothing. Every refusal leaves tx usable: the unit
// stays where it was, and what tx did before is kept.
//
// The database refuses to move the root, but not a cycle below it, so
// MoveUnit is what keeps the tree whole: it checks the move against the tree
// as it stands once it holds the organisation's lock.
//
// Every unit edit (AddUnit, RenameUnit, MoveUnit, SetBoundary) takes that
// lock before it reads or writes a unit, and holds it until tx ends. The
// edits of one organisation thus take turns, each taking the lock first, so
// two transactions that each stay in one organisation, as every transaction
// db.InOrg runs does, and edit units only through them never deadlock
// (SQLSTATE 40P01). A transaction re-scoped to another organisation part-way
// may: it holds the first organisation's lock while it waits for the
// second's. Edits in different organisations do not wait for each other. At
// read committed, an edit waits for a concurrent transaction that has edited
// the same organisation to end, then goes ahead against the tree as that
// transaction left it, and never fails with a serialization error. At
// repeatable read or serializable, an edit in a transaction whose snapshot
// predates an edit committed since in the same organisation fails with a
// serialization error (SQLSTATE 40001) instead of working on a stale tree;
// retry the transaction.
func MoveUnit(ctx context.Context, tx pgx.Tx, id, newParentID string) error {
	if err := db.CheckID(id); err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	if err := db.CheckID(newParentID); err != nil {
		return fmt.Errorf("move unit: new parent: %w", err)
	}
	// The tree holds IDs as PostgreSQL writes them, in lower case.
	id, newParentID = strings.ToLower(id), strings.ToLower(newParentID)

	// Two moves each checked against a tree without the other could together
	// form a cycle, so the check needs the lock.
	if err := LockOrg(ctx, tx); errors.Is(err, db.ErrNotFound) {
		return fmt.Errorf("move unit %q: %w", id, err)
	} else if err != nil {
		return fmt.Errorf("move unit: %w", err)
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
	if err := execUnitWrite(ctx, tx, "UPDATE units SET parent_id = $2 WHERE id = $1", id, newParentID); err != nil {
		return fmt.Errorf("move unit %q: %w", id, err)
	}
	return nil
}

// UnitChange is a change to a unit: each field that is not nil is changed.
type UnitChange struct {
	Name     *string
	ParentID *string // the new parent, for a move with the unit's subtree
	Boundary *bool
}

// UpdateUnit applies ch to unit id in the organisation tx is scoped to, in one
// statement, and returns the unit as it then is (AC-01, AC-02). The name is
// cleaned and checked as AddUnit does, and a move checked as MoveUnit does,
// against the tree as it stands once UpdateUnit holds the organisation's
// lock. Because the fields change together, a name need only be free under
// the parent the unit ends up under. A change with no field set changes
// nothing and returns the unit. The errors are those of RenameUnit, MoveUnit
// and SetBoundary; every refusal leaves tx usable, with the unit unchanged
// and what tx did before kept.
func UpdateUnit(ctx context.Context, tx pgx.Tx, id string, ch UnitChange) (Unit, error) {
	if err := db.CheckID(id); err != nil {
		return Unit{}, fmt.Errorf("update unit: %w", err)
	}
	id = strings.ToLower(id)
	var name, parentID *string
	if ch.Name != nil {
		n, err := names.Clean(*ch.Name)
		if err != nil {
			return Unit{}, fmt.Errorf("update unit: %w", err)
		}
		name = &n
	}
	if ch.ParentID != nil {
		if err := db.CheckID(*ch.ParentID); err != nil {
			return Unit{}, fmt.Errorf("update unit: new parent: %w", err)
		}
		p := strings.ToLower(*ch.ParentID)
		parentID = &p
	}
	if err := LockOrg(ctx, tx); errors.Is(err, db.ErrNotFound) {
		return Unit{}, fmt.Errorf("update unit %q: %w", id, err)
	} else if err != nil {
		return Unit{}, fmt.Errorf("update unit: %w", err)
	}
	if parentID != nil {
		tree, err := LoadTree(ctx, tx)
		if err != nil {
			return Unit{}, fmt.Errorf("update unit: %w", err)
		}
		if err := tree.CheckMove(id, *parentID); errors.Is(err, ErrUnknownUnit) {
			return Unit{}, fmt.Errorf("update unit: %w: %w", db.ErrNotFound, err)
		} else if err != nil {
			return Unit{}, fmt.Errorf("update unit: %w", err)
		}
	}
	var u Unit
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		u, err = scanUnit(sp.QueryRow(ctx, `
			UPDATE units SET name = coalesce($2, name), parent_id = coalesce($3::uuid, parent_id),
			                 is_trading_boundary = coalesce($4, is_trading_boundary)
			WHERE id = $1 RETURNING `+unitColumns,
			id, name, parentID, ch.Boundary))
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrNotFound
		}
		if err != nil {
			return unitWriteError(err)
		}
		return nil
	})
	if err != nil {
		return Unit{}, fmt.Errorf("update unit %q: %w", id, err)
	}
	return u, nil
}

// SetBoundary marks unit id as a trading boundary, or unmarks it, in the
// organisation tx is scoped to (AC-02). Unmarking the root returns an error
// wrapping ErrRootBoundary, because the root is always a boundary. A unit that
// is not this organisation's returns an error wrapping db.ErrNotFound. Every
// refusal leaves tx usable: the unit keeps its mark, and what tx did before is
// kept. Like every unit edit, SetBoundary first takes the organisation's lock;
// see MoveUnit for what that means for concurrent edits.
func SetBoundary(ctx context.Context, tx pgx.Tx, id string, boundary bool) error {
	if err := db.CheckID(id); err != nil {
		return fmt.Errorf("set boundary: %w", err)
	}
	if err := LockOrg(ctx, tx); errors.Is(err, db.ErrNotFound) {
		return fmt.Errorf("set boundary on unit %q: %w", id, err)
	} else if err != nil {
		return fmt.Errorf("set boundary: %w", err)
	}
	if err := execUnitWrite(ctx, tx, "UPDATE units SET is_trading_boundary = $2 WHERE id = $1", id, boundary); err != nil {
		return fmt.Errorf("set boundary on unit %q: %w", id, err)
	}
	return nil
}

// LockOrg takes the organisation's lock for tx: it writes the row of the
// organisation tx is scoped to, unchanged, so that the row stays locked until
// tx ends. A write, not SELECT ... FOR UPDATE: under repeatable read and
// serializable, a row lock lets through a transaction whose snapshot predates
// an edit committed since, while writing a row that another transaction
// wrote since the snapshot fails with a serialization error. LockOrg returns
// db.ErrNotFound itself if no organisation scopes tx, or tx names one that
// does not exist: tx then sees no unit, so the unit an edit names is not
// found. Any other error says the lock failed.
//
// The edits take the lock outside the savepoint their write runs in, so a
// refused write, which rolls back only that savepoint, does not release it.
//
// Every unit edit takes the lock itself. A caller takes it first when it
// reads the tree to decide whether to edit, as an authorisation check does,
// so that it decides on the tree the edit will change; taking it again in
// the same transaction is harmless.
func LockOrg(ctx context.Context, tx pgx.Tx) error {
	tag, err := tx.Exec(ctx, "UPDATE orgs SET id = id WHERE id = current_org_id()")
	if err != nil {
		return fmt.Errorf("lock organisation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return db.ErrNotFound
	}
	return nil
}

// execUnitWrite runs one statement that writes units in a savepoint of tx (see
// db.InSavepoint). It returns db.ErrNotFound itself if the statement wrote no
// row, as when the unit it names is not one of the organisation's, and the
// error unitWriteError makes of a failure.
func execUnitWrite(ctx context.Context, tx pgx.Tx, sql string, args ...any) error {
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, sql, args...)
		if err != nil {
			return unitWriteError(err)
		}
		if tag.RowsAffected() == 0 {
			return db.ErrNotFound
		}
		return nil
	})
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
	case db.ConstraintViolated(err, "units_parent_fk"):
		return db.ErrNotFound
	case db.ConstraintViolated(err, "units_name_check"):
		return ErrEmptyName
	case db.ConstraintViolated(err, "units_name_length"):
		return ErrInvalidName
	}
	return err
}
