package rbac

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// Role is a role an organisation can assign. A built-in role has no ID and
// no stored name: the app shows it by its code, Ref.Builtin, in the reader's
// language. A custom role has the ID and name its admin gave it.
type Role struct {
	Ref         RoleRef
	Name        string
	Permissions []Permission
}

// Assignment gives a person one role at a unit and its subtree.
type Assignment struct {
	ID       string
	PersonID string
	UnitID   string
	Role     RoleRef
}

// CreateRole adds a custom role with perms to the organisation tx is scoped
// to (AC-06). The name is cleaned as every name is (names.Clean). perms must
// be catalogue permissions, at least one; repeats count once. A name another
// custom role has returns an error wrapping ErrDuplicateRoleName. A
// transaction no organisation scopes returns one wrapping db.ErrNotFound. The
// role is written in a savepoint, so a refusal leaves tx usable.
func CreateRole(ctx context.Context, tx pgx.Tx, name string, perms []Permission) (Role, error) {
	name, err := names.Clean(name)
	if err != nil {
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	set, err := permissionSet(perms)
	if err != nil {
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	r := Role{Name: name, Permissions: set}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		err := sp.QueryRow(ctx,
			"INSERT INTO roles (name) SELECT $1 FROM orgs WHERE id = current_org_id() RETURNING id::text", name,
		).Scan(&r.Ref.CustomID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("organisation: %w", db.ErrNotFound)
		}
		if err != nil {
			return writeError(err)
		}
		texts := make([]string, len(set))
		for i, p := range set {
			texts[i] = string(p)
		}
		if _, err := sp.Exec(ctx,
			"INSERT INTO role_permissions (role_id, permission) SELECT $1::uuid, unnest($2::text[])", r.Ref.CustomID, texts,
		); err != nil {
			return writeError(err)
		}
		return nil
	})
	if err != nil {
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	return r, nil
}

// permissionSet returns perms in catalogue order without repeats, or an
// error: ErrNoPermissions for none, and one wrapping ErrUnknownPermission for
// a permission the catalogue does not have.
func permissionSet(perms []Permission) ([]Permission, error) {
	if len(perms) == 0 {
		return nil, ErrNoPermissions
	}
	for _, p := range perms {
		if !Known(p) {
			return nil, fmt.Errorf("%w: %q", ErrUnknownPermission, p)
		}
	}
	var set []Permission
	for _, p := range Permissions {
		if slices.Contains(perms, p) {
			set = append(set, p)
		}
	}
	return set, nil
}

// ListRoles returns the roles of the organisation tx is scoped to: the
// built-in roles in BuiltinRoles order, then the custom roles by name, each
// with its permissions in catalogue order.
func ListRoles(ctx context.Context, tx pgx.Tx) ([]Role, error) {
	roles := make([]Role, 0, len(BuiltinRoles))
	for _, b := range BuiltinRoles {
		roles = append(roles, Role{Ref: RoleRef{Builtin: b}, Permissions: b.Permissions()})
	}
	rows, err := tx.Query(ctx, `
		SELECT r.id::text, r.name, coalesce(array_agg(p.permission) FILTER (WHERE p.permission IS NOT NULL), '{}')
		FROM roles r
		LEFT JOIN role_permissions p ON p.org_id = r.org_id AND p.role_id = r.id
		GROUP BY r.id, r.name
		ORDER BY r.name, r.id`)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	custom, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Role, error) {
		var r Role
		var perms []string
		if err := row.Scan(&r.Ref.CustomID, &r.Name, &perms); err != nil {
			return Role{}, err
		}
		r.Permissions = known(perms)
		return r, nil
	})
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	return append(roles, custom...), nil
}

// RolePermissions returns the permissions of the role ref names in the
// organisation tx is scoped to. A custom role that is not the organisation's
// returns an error wrapping ErrUnknownRole, as does a ref that names no role.
func RolePermissions(ctx context.Context, tx pgx.Tx, ref RoleRef) ([]Permission, error) {
	switch {
	case ref.Builtin != "" && ref.CustomID == "":
		if !ref.Builtin.Valid() {
			return nil, fmt.Errorf("role permissions: %w", ErrUnknownRole)
		}
		return ref.Builtin.Permissions(), nil
	case ref.Builtin == "" && db.CheckID(ref.CustomID) == nil:
	default:
		return nil, fmt.Errorf("role permissions: %w", ErrUnknownRole)
	}
	var perms []string
	err := tx.QueryRow(ctx, `
		SELECT coalesce(array_agg(p.permission) FILTER (WHERE p.permission IS NOT NULL), '{}')
		FROM roles r
		LEFT JOIN role_permissions p ON p.org_id = r.org_id AND p.role_id = r.id
		WHERE r.id = $1
		GROUP BY r.id`, ref.CustomID).Scan(&perms)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("role permissions: %w", ErrUnknownRole)
	}
	if err != nil {
		return nil, fmt.Errorf("role permissions: %w", err)
	}
	return known(perms), nil
}

// known returns the catalogue permissions among texts, in catalogue order. A
// stored permission the catalogue no longer has grants nothing.
func known(texts []string) []Permission {
	var out []Permission
	for _, p := range Permissions {
		if slices.Contains(texts, string(p)) {
			out = append(out, p)
		}
	}
	return out
}

// Assign gives person personID the role ref names at unit unitID, all of the
// organisation tx is scoped to (AC-06). It checks no permission of the
// caller's: the HTTP layer does that with Grants.CheckGrantable first.
//
// A person or unit that is not the organisation's, whether another
// organisation's, one that exists nowhere or an ID that is not a UUID,
// returns an error wrapping db.ErrNotFound, as does a transaction no
// organisation scopes; a ref that names no role of the organisation, one
// wrapping ErrUnknownRole; and a role the person already holds at the unit,
// one wrapping ErrAlreadyAssigned. The assignment is written in a savepoint,
// so a refusal leaves tx usable.
func Assign(ctx context.Context, tx pgx.Tx, personID, unitID string, ref RoleRef) (Assignment, error) {
	for _, id := range []struct{ what, id string }{{"person", personID}, {"unit", unitID}} {
		if err := db.CheckID(id.id); err != nil {
			return Assignment{}, fmt.Errorf("assign role: %s: %w", id.what, err)
		}
	}
	builtin, custom := string(ref.Builtin), ref.CustomID
	switch {
	case builtin != "" && custom == "" && ref.Builtin.Valid():
	case builtin == "" && db.CheckID(custom) == nil:
	default:
		return Assignment{}, fmt.Errorf("assign role: %w", ErrUnknownRole)
	}
	a := Assignment{PersonID: personID, UnitID: unitID, Role: ref}
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		// Row-level security shows only the organisation's rows, so each
		// EXISTS is false for another organisation's ID.
		var personFound, unitFound, roleFound bool
		if err := sp.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM persons WHERE id = $1::uuid),
			       EXISTS (SELECT 1 FROM units WHERE id = $2::uuid),
			       $3 = '' OR EXISTS (SELECT 1 FROM roles WHERE id = NULLIF($3, '')::uuid)`,
			personID, unitID, custom,
		).Scan(&personFound, &unitFound, &roleFound); err != nil {
			return fmt.Errorf("check references: %w", err)
		}
		switch {
		case !personFound:
			return fmt.Errorf("person %q: %w", personID, db.ErrNotFound)
		case !unitFound:
			return fmt.Errorf("unit %q: %w", unitID, db.ErrNotFound)
		case !roleFound:
			return ErrUnknownRole
		}
		err := sp.QueryRow(ctx, `
			INSERT INTO role_assignments (person_id, unit_id, builtin_role, role_id)
			VALUES ($1::uuid, $2::uuid, NULLIF($3, ''), NULLIF($4, '')::uuid)
			RETURNING id::text`, personID, unitID, builtin, custom,
		).Scan(&a.ID)
		if err != nil {
			return writeError(err)
		}
		return nil
	})
	if err != nil {
		return Assignment{}, fmt.Errorf("assign role: %w", err)
	}
	return a, nil
}

// GetAssignment returns assignment id of the organisation tx is scoped to. One
// that is not the organisation's returns an error wrapping db.ErrNotFound.
func GetAssignment(ctx context.Context, tx pgx.Tx, id string) (Assignment, error) {
	if err := db.CheckID(id); err != nil {
		return Assignment{}, fmt.Errorf("assignment: %w", err)
	}
	a, err := scanAssignment(tx.QueryRow(ctx, "SELECT "+assignmentColumns+" FROM role_assignments WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Assignment{}, fmt.Errorf("assignment %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Assignment{}, fmt.Errorf("get assignment %q: %w", id, err)
	}
	return a, nil
}

// Unassign removes assignment id of the organisation tx is scoped to and
// returns it. One that is not the organisation's returns an error wrapping
// db.ErrNotFound. Removing the last Org Admin assignment at the root held by
// an active person returns ErrLastOrgAdmin, so the organisation always has
// someone who can manage it.
//
// Unassign locks every Org Admin assignment of the organisation, in ID order,
// before it counts them, so two transactions removing the last two Org
// Admins take turns, and the second sees the first's removal and is refused;
// neither deadlocks the other. It deletes in a savepoint, so a refusal leaves
// tx usable.
func Unassign(ctx context.Context, tx pgx.Tx, id string) (Assignment, error) {
	if err := db.CheckID(id); err != nil {
		return Assignment{}, fmt.Errorf("unassign role: %w", err)
	}
	var a Assignment
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		if _, err := sp.Exec(ctx,
			"SELECT id FROM role_assignments WHERE builtin_role = 'org_admin' ORDER BY id FOR UPDATE"); err != nil {
			return fmt.Errorf("lock Org Admin assignments: %w", err)
		}
		var err error
		a, err = scanAssignment(sp.QueryRow(ctx,
			"SELECT "+assignmentColumns+" FROM role_assignments WHERE id = $1 FOR UPDATE", id))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("assignment %q: %w", id, db.ErrNotFound)
		}
		if err != nil {
			return err
		}
		if a.Role.Builtin == OrgAdmin {
			// Only an Org Admin at the root counts: there the role covers
			// the whole organisation.
			var atRoot bool
			var others int
			if err := sp.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM units WHERE id = $2::uuid AND parent_id IS NULL),
				       (SELECT count(*)
				        FROM role_assignments ra
				        JOIN units u ON u.org_id = ra.org_id AND u.id = ra.unit_id AND u.parent_id IS NULL
				        JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id AND p.active
				        WHERE ra.builtin_role = 'org_admin' AND ra.id <> $1::uuid)`,
				id, a.UnitID).Scan(&atRoot, &others); err != nil {
				return err
			}
			if atRoot && others == 0 {
				return ErrLastOrgAdmin
			}
		}
		_, err = sp.Exec(ctx, "DELETE FROM role_assignments WHERE id = $1", id)
		return err
	})
	if err != nil {
		return Assignment{}, fmt.Errorf("unassign role: %w", err)
	}
	return a, nil
}

// GrantsOf returns the grants of person personID in the organisation tx is
// scoped to: one per assignment, with its role's permissions. A person who is
// not active, or not the organisation's, has none.
func GrantsOf(ctx context.Context, tx pgx.Tx, personID string) (Grants, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT ra.unit_id::text, coalesce(ra.builtin_role, ''),
		       coalesce(array_agg(rp.permission) FILTER (WHERE rp.permission IS NOT NULL), '{}')
		FROM role_assignments ra
		JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id AND p.active
		LEFT JOIN role_permissions rp ON rp.org_id = ra.org_id AND rp.role_id = ra.role_id
		WHERE ra.person_id = $1
		GROUP BY ra.id, ra.unit_id, ra.builtin_role
		ORDER BY ra.id`, personID)
	if err != nil {
		return nil, fmt.Errorf("grants: %w", err)
	}
	grants, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Grant, error) {
		var g Grant
		var builtin string
		var perms []string
		if err := row.Scan(&g.UnitID, &builtin, &perms); err != nil {
			return Grant{}, err
		}
		if builtin != "" {
			g.Permissions = BuiltinRole(builtin).Permissions()
		} else {
			g.Permissions = known(perms)
		}
		return g, nil
	})
	if err != nil {
		return nil, fmt.Errorf("grants: %w", err)
	}
	return grants, nil
}

// assignmentColumns are the columns scanAssignment reads, in its order.
const assignmentColumns = "id::text, person_id::text, unit_id::text, coalesce(builtin_role, ''), coalesce(role_id::text, '')"

func scanAssignment(row pgx.Row) (Assignment, error) {
	var a Assignment
	var builtin string
	err := row.Scan(&a.ID, &a.PersonID, &a.UnitID, &builtin, &a.Role.CustomID)
	a.Role.Builtin = BuiltinRole(builtin)
	return a, err
}

// writeError returns the package's error for a write that one of the role
// tables' constraints refused, and err itself for any other failure, which
// callers log and never show. Most of these back a check made first; they
// refuse a write only if a concurrent transaction got in between.
func writeError(err error) error {
	switch {
	case db.ConstraintViolated(err, "roles_name_unique"):
		return ErrDuplicateRoleName
	case db.ConstraintViolated(err, "roles_name_check"):
		return names.ErrEmpty
	case db.ConstraintViolated(err, "roles_name_length"):
		return names.ErrInvalid
	case db.ConstraintViolated(err, "role_assignments_builtin_unique"), db.ConstraintViolated(err, "role_assignments_custom_unique"):
		return ErrAlreadyAssigned
	case db.ConstraintViolated(err, "role_assignments_person_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "role_assignments_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "role_assignments_role_fk"), db.ConstraintViolated(err, "role_permissions_role_fk"):
		return ErrUnknownRole
	case db.ConstraintViolated(err, "roles_org_id_fkey"), db.ConstraintViolated(err, "role_permissions_org_id_fkey"),
		db.ConstraintViolated(err, "role_assignments_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
