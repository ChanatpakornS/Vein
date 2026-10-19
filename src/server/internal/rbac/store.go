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
// wrapping ErrUnknownRole; a person who is not active, one wrapping
// ErrInactivePerson; and a role the person already holds at the unit, one
// wrapping ErrAlreadyAssigned. The assignment is written in a savepoint, so
// a refusal leaves tx usable.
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
		var personFound, personActive, unitFound, roleFound bool
		if err := sp.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM persons WHERE id = $1::uuid),
			       EXISTS (SELECT 1 FROM persons WHERE id = $1::uuid AND active),
			       EXISTS (SELECT 1 FROM units WHERE id = $2::uuid),
			       $3 = '' OR EXISTS (SELECT 1 FROM roles WHERE id = NULLIF($3, '')::uuid)`,
			personID, unitID, custom,
		).Scan(&personFound, &personActive, &unitFound, &roleFound); err != nil {
			return fmt.Errorf("check references: %w", err)
		}
		switch {
		case !personFound:
			return fmt.Errorf("person %q: %w", personID, db.ErrNotFound)
		case !personActive:
			return fmt.Errorf("person %q: %w", personID, ErrInactivePerson)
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
// db.ErrNotFound. Removing an active person's Org Admin assignment at the
// root when no other active person holds one returns ErrLastOrgAdmin, so the
// organisation always has someone who can manage it. An inactive person's
// assignment can always go: they were never counted.
//
// Unassign takes the Org Admin locks (see CheckNotLastOrgAdmin) before it
// counts, so it waits for any transaction removing or deactivating another
// Org Admin, sees what that one did, and is refused if it left too few. It
// deletes in a savepoint, so a refusal leaves tx usable.
func Unassign(ctx context.Context, tx pgx.Tx, id string) (Assignment, error) {
	if err := db.CheckID(id); err != nil {
		return Assignment{}, fmt.Errorf("unassign role: %w", err)
	}
	var a Assignment
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		// The holders' persons rows first, then the assignments, as
		// CheckNotLastOrgAdmin takes them.
		if _, err := sp.Exec(ctx, `
			SELECT p.id FROM persons p
			WHERE p.id IN (SELECT person_id FROM role_assignments WHERE builtin_role = 'org_admin')
			ORDER BY p.id FOR NO KEY UPDATE`); err != nil {
			return fmt.Errorf("lock Org Admins: %w", err)
		}
		if err := lockOrgAdminAssignments(ctx, sp); err != nil {
			return err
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
			// Only an active person's assignment at the root counts.
			var counts bool
			if err := sp.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM units WHERE id = $1::uuid AND parent_id IS NULL)
				   AND EXISTS (SELECT 1 FROM persons WHERE id = $2::uuid AND active)`,
				a.UnitID, a.PersonID).Scan(&counts); err != nil {
				return err
			}
			if counts {
				if err := checkOthers(ctx, sp, a.PersonID); err != nil {
					return err
				}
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

// CheckNotLastOrgAdmin returns ErrLastOrgAdmin if person personID holds Org
// Admin at the root of the organisation tx is scoped to and no other active
// person does, and nil otherwise. Deactivating a person (AC-05) calls it in
// the same transaction, before or after its UPDATE of persons, and refuses on
// an error; it counts the person as leaving whether or not the update has run.
//
// It locks personID's persons row, then every Org Admin assignment in ID
// order, and holds them to the end of tx. Unassign locks every Org Admin's
// persons row in ID order, then the same assignments. So of two transactions
// removing or deactivating the last two Org Admins, the second waits for the
// first, sees what it did, and is refused; and neither deadlocks the other,
// because whoever holds the assignments' locks already holds every persons
// row it needs. The persons rows are locked FOR NO KEY UPDATE, which still
// excludes these locks and people.SetActive's, and lets through the
// key-share lock that a foreign key to the person, such as a notice's,
// takes: a trade action that holds a listing and tells the person
// something never waits on a deactivation that waits for that listing.
func CheckNotLastOrgAdmin(ctx context.Context, tx pgx.Tx, personID string) error {
	if err := db.CheckID(personID); err != nil {
		return fmt.Errorf("check last Org Admin: %w", err)
	}
	if _, err := tx.Exec(ctx, "SELECT id FROM persons WHERE id = $1 FOR NO KEY UPDATE", personID); err != nil {
		return fmt.Errorf("check last Org Admin: lock person: %w", err)
	}
	if err := lockOrgAdminAssignments(ctx, tx); err != nil {
		return fmt.Errorf("check last Org Admin: %w", err)
	}
	var holds bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM role_assignments ra
		               JOIN units u ON u.org_id = ra.org_id AND u.id = ra.unit_id AND u.parent_id IS NULL
		               WHERE ra.builtin_role = 'org_admin' AND ra.person_id = $1)`, personID).Scan(&holds); err != nil {
		return fmt.Errorf("check last Org Admin: %w", err)
	}
	if !holds {
		return nil
	}
	if err := checkOthers(ctx, tx, personID); err != nil {
		return fmt.Errorf("check last Org Admin: %w", err)
	}
	return nil
}

// lockOrgAdminAssignments locks every Org Admin assignment of the
// organisation tx is scoped to, in ID order.
func lockOrgAdminAssignments(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx,
		"SELECT id FROM role_assignments WHERE builtin_role = 'org_admin' ORDER BY id FOR UPDATE"); err != nil {
		return fmt.Errorf("lock Org Admin assignments: %w", err)
	}
	return nil
}

// checkOthers returns ErrLastOrgAdmin unless an active person other than
// personID holds Org Admin at the root. Only there does the role cover the
// whole organisation. Callers hold the Org Admin locks, so the count, taken
// after them, sees every committed change to those rows.
func checkOthers(ctx context.Context, tx pgx.Tx, personID string) error {
	var others bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM role_assignments ra
		               JOIN units u ON u.org_id = ra.org_id AND u.id = ra.unit_id AND u.parent_id IS NULL
		               JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id AND p.active
		               WHERE ra.builtin_role = 'org_admin' AND ra.person_id <> $1)`, personID).Scan(&others); err != nil {
		return err
	}
	if !others {
		return ErrLastOrgAdmin
	}
	return nil
}

// GrantsOf returns the grants of person personID in the organisation tx is
// scoped to: one per assignment, with its role's permissions. A person who is
// not active, or not the organisation's, has none, as does an ID that is not
// a UUID: it names no one, so it returns no grants and no error.
func GrantsOf(ctx context.Context, tx pgx.Tx, personID string) (Grants, error) {
	return grantsOf(ctx, tx, personID, true)
}

// AssignedGrantsOf returns the grants person personID's assignments give,
// as GrantsOf does, whether or not they are active: what acting on an
// inactive person must cover, as they keep their assignments until they
// are erased.
func AssignedGrantsOf(ctx context.Context, tx pgx.Tx, personID string) (Grants, error) {
	return grantsOf(ctx, tx, personID, false)
}

// grantsOf returns person personID's grants, none if activeOnly and they
// are not active.
func grantsOf(ctx context.Context, tx pgx.Tx, personID string, activeOnly bool) (Grants, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT ra.unit_id::text, coalesce(ra.builtin_role, ''),
		       coalesce(array_agg(rp.permission) FILTER (WHERE rp.permission IS NOT NULL), '{}')
		FROM role_assignments ra
		JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id AND (p.active OR NOT $2)
		LEFT JOIN role_permissions rp ON rp.org_id = ra.org_id AND rp.role_id = ra.role_id
		WHERE ra.person_id = $1
		GROUP BY ra.id, ra.unit_id, ra.builtin_role
		ORDER BY ra.id`, personID, activeOnly)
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

// Listed is an assignment with its person's staff ID and name, as a list of
// assignments shows it.
type Listed struct {
	Assignment
	StaffID, PersonName string
}

// AssignmentKey is where an assignment sorts in the role-assignment list:
// by unit, then the person's staff ID, then its ID (AC-73). A page of the
// list starts after one.
type AssignmentKey struct {
	UnitID, StaffID, ID string
}

// AssignmentPage returns up to limit of the assignments at units, after
// key after (nil for the first page), by unit, then the person's staff
// ID, then ID, each with its person's staff ID and name, and whether more
// follow (AC-06, AC-73). It reads the page in one statement, after a key
// rather than at an offset. A limit below 1, or no units, returns none; a
// unit or key ID that is not a UUID, or the nil UUID, returns an error
// wrapping db.ErrNotFound.
func AssignmentPage(ctx context.Context, tx pgx.Tx, units []string, after *AssignmentKey, limit int) ([]Listed, bool, error) {
	for _, id := range units {
		if err := db.CheckID(id); err != nil {
			return nil, false, fmt.Errorf("page assignments: unit: %w", err)
		}
	}
	var unitID, staffID, id *string
	if after != nil {
		for _, ref := range []string{after.UnitID, after.ID} {
			if err := db.CheckID(ref); err != nil {
				return nil, false, fmt.Errorf("page assignments: after: %w", err)
			}
		}
		unitID, staffID, id = &after.UnitID, &after.StaffID, &after.ID
	}
	if limit < 1 || len(units) == 0 {
		return nil, false, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT ra.id::text, ra.person_id::text, ra.unit_id::text, coalesce(ra.builtin_role, ''), coalesce(ra.role_id::text, ''),
		       p.staff_id, p.name
		FROM role_assignments ra
		JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id
		WHERE ra.unit_id = ANY ($1::uuid[])
		  AND ($2::uuid IS NULL OR (ra.unit_id, p.staff_id, ra.id) > ($2::uuid, $3::text, $4::uuid))
		ORDER BY ra.unit_id, p.staff_id, ra.id
		LIMIT $5`, units, unitID, staffID, id, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("page assignments: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listed, error) {
		var l Listed
		var builtin string
		err := row.Scan(&l.ID, &l.PersonID, &l.UnitID, &builtin, &l.Role.CustomID, &l.StaffID, &l.PersonName)
		l.Role.Builtin = BuiltinRole(builtin)
		return l, err
	})
	if err != nil {
		return nil, false, fmt.Errorf("page assignments: %w", err)
	}
	if len(list) > limit {
		return list[:limit], true, nil
	}
	return list, false, nil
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

// Holder is one assignment that gives a person a permission at a unit and
// its subtree.
type Holder struct {
	PersonID string
	UnitID   string
	// OrgAdmin reports that the assignment is the built-in Org Admin role,
	// which holds every permission and is where a decision goes when no
	// one else can take it (AC-34).
	OrgAdmin bool
}

// HoldersOf returns every assignment of an active person in the
// organisation tx is scoped to whose role, built-in or custom, holds
// permission p, by unit, then person, then whether it is Org Admin: who may
// act on p where (AC-33). A permission no role holds has none.
func HoldersOf(ctx context.Context, tx pgx.Tx, p Permission) ([]Holder, error) {
	var builtins []string
	for _, r := range BuiltinRoles {
		if slices.Contains(builtinPermissions[r], p) {
			builtins = append(builtins, string(r))
		}
	}
	rows, err := tx.Query(ctx, `
		SELECT ra.person_id::text, ra.unit_id::text, coalesce(ra.builtin_role = 'org_admin', false)
		FROM role_assignments ra
		JOIN persons pe ON pe.org_id = ra.org_id AND pe.id = ra.person_id AND pe.active
		WHERE ra.builtin_role = ANY ($1::text[])
		   OR EXISTS (SELECT 1 FROM role_permissions rp
		              WHERE rp.org_id = ra.org_id AND rp.role_id = ra.role_id AND rp.permission = $2)
		ORDER BY ra.unit_id, ra.person_id, 3`, builtins, string(p))
	if err != nil {
		return nil, fmt.Errorf("holders of %s: %w", p, err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Holder, error) {
		var h Holder
		err := row.Scan(&h.PersonID, &h.UnitID, &h.OrgAdmin)
		return h, err
	})
	if err != nil {
		return nil, fmt.Errorf("holders of %s: %w", p, err)
	}
	return out, nil
}
