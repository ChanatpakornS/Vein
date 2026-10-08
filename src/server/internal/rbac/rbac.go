// Package rbac decides who may do what (AC-06). A role is a set of
// permissions. Assigned to a person at a unit, its permissions apply to that
// unit and its whole subtree. Five roles are built in; an organisation can
// add custom roles from any set of permissions.
package rbac

import (
	"errors"
	"fmt"
	"slices"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// Permission is one thing a role allows.
type Permission string

// The permission catalogue. Later plans use most of them; Plan 2 checks
// people.manage and roles.manage.
const (
	// ViewRoster: see the rosters and shifts of the units in scope.
	ViewRoster Permission = "roster.view"
	// Trade: release, request, withdraw and pick.
	Trade Permission = "trade.participate"
	// ApproveTrade: decide trades of shifts in scope (AC-33).
	ApproveTrade Permission = "trade.approve"
	// PostVacancy: post unassigned shifts (AC-32).
	PostVacancy Permission = "vacancy.post"
	// ReassignShift: reassign a shift inside the cutoff (AC-40).
	ReassignShift Permission = "shift.reassign"
	// OverrideRule: approve despite an Override failure (AC-37).
	OverrideRule Permission = "rule.override"
	// ManageRoster: import, edit, publish and export rosters.
	ManageRoster Permission = "roster.manage"
	// ViewAudit: read the audit log of the units in scope (AC-50).
	ViewAudit Permission = "audit.view"
	// ManageOrg: units, tracks, shift types, rules and settings.
	ManageOrg Permission = "org.manage"
	// ManagePeople: import, invite and deactivate people.
	ManagePeople Permission = "people.manage"
	// ManageRoles: create custom roles and assign roles.
	ManageRoles Permission = "roles.manage"
)

// Permissions is the catalogue, in a fixed order.
var Permissions = []Permission{
	ViewRoster, Trade, ApproveTrade, PostVacancy, ReassignShift, OverrideRule,
	ManageRoster, ViewAudit, ManageOrg, ManagePeople, ManageRoles,
}

// Known reports whether p is in the catalogue.
func Known(p Permission) bool { return slices.Contains(Permissions, p) }

// BuiltinRole names one of the roles every organisation has.
type BuiltinRole string

// The built-in roles of AC-06.
const (
	Staff         BuiltinRole = "staff"
	Approver      BuiltinRole = "approver"
	RuleOverride  BuiltinRole = "rule_override"
	RosterManager BuiltinRole = "roster_manager"
	OrgAdmin      BuiltinRole = "org_admin"
)

// BuiltinRoles are the built-in roles, in a fixed order.
var BuiltinRoles = []BuiltinRole{Staff, Approver, RuleOverride, RosterManager, OrgAdmin}

// builtinPermissions are the built-in roles' permissions. Org Admin holds
// every permission, so it can assign any role and decide a trade no other
// approver can (AC-34).
var builtinPermissions = map[BuiltinRole][]Permission{
	Staff:         {ViewRoster, Trade},
	Approver:      {ViewRoster, ApproveTrade, PostVacancy, ReassignShift, ViewAudit},
	RuleOverride:  {OverrideRule},
	RosterManager: {ViewRoster, ManageRoster},
	OrgAdmin:      Permissions,
}

// Permissions returns the role's permissions, or nil for a name that is not
// a built-in role.
func (r BuiltinRole) Permissions() []Permission { return slices.Clone(builtinPermissions[r]) }

// Valid reports whether r is a built-in role.
func (r BuiltinRole) Valid() bool { _, ok := builtinPermissions[r]; return ok }

// RoleRef names a role: exactly one of Builtin and CustomID is set.
type RoleRef struct {
	Builtin  BuiltinRole
	CustomID string
}

// Errors returned by the package, besides db.ErrNotFound.
var (
	ErrUnknownPermission = errors.New("unknown permission")
	ErrNoPermissions     = errors.New("a role needs at least one permission")
	ErrUnknownRole       = errors.New("unknown role")
	ErrDuplicateRoleName = errors.New("another role has this name")
	ErrAlreadyAssigned   = errors.New("the person already holds this role at this unit")
	// ErrInactivePerson reports assigning a role to a person who is not
	// active.
	ErrInactivePerson = errors.New("the person is not active")
	// ErrLastOrgAdmin reports removing the last active person who holds Org
	// Admin at the root, which would leave no one able to manage the
	// organisation.
	ErrLastOrgAdmin = errors.New("the organisation needs at least one Org Admin at its root")
	// ErrEscalation reports assigning a role with a permission the assigner
	// does not hold at that unit.
	ErrEscalation = errors.New("a role can only be assigned by someone who holds all its permissions there")
)

// Grant is one assignment as permission checks need it: permissions held at
// a unit and its subtree.
type Grant struct {
	UnitID      string
	Permissions []Permission
}

// Grants are all of a person's grants.
type Grants []Grant

// Allows reports whether g allows p at unit unitID: whether some grant with
// p is at unitID or one of its ancestors in tree. A unit tree does not hold
// returns an error wrapping org.ErrUnknownUnit, so a unit of another
// organisation is never merely refused.
func (g Grants) Allows(tree *org.Tree, p Permission, unitID string) (bool, error) {
	held, err := g.At(tree, unitID)
	if err != nil {
		return false, err
	}
	return slices.Contains(held, p), nil
}

// At returns every permission g holds at unit unitID, in catalogue order.
func (g Grants) At(tree *org.Tree, unitID string) ([]Permission, error) {
	if _, ok := tree.Unit(unitID); !ok {
		return nil, fmt.Errorf("%w: %s", org.ErrUnknownUnit, unitID)
	}
	held := map[Permission]bool{}
	for _, gr := range g {
		covers, err := tree.Contains(gr.UnitID, unitID)
		if errors.Is(err, org.ErrUnknownUnit) {
			// A grant at a unit the tree does not hold covers nothing.
			continue
		}
		if err != nil {
			return nil, err
		}
		if covers {
			for _, p := range gr.Permissions {
				held[p] = true
			}
		}
	}
	var out []Permission
	for _, p := range Permissions {
		if held[p] {
			out = append(out, p)
		}
	}
	return out, nil
}

// Anywhere reports whether some grant of g holds p, at whatever unit.
func (g Grants) Anywhere(p Permission) bool {
	for _, gr := range g {
		if slices.Contains(gr.Permissions, p) {
			return true
		}
	}
	return false
}

// CheckGrantable returns nil if the person whose grants are g may give a role
// with perms at unit unitID: they hold ManageRoles there, and every
// permission in perms, so no one can give more than they have. Otherwise it
// returns ErrEscalation, or an error wrapping org.ErrUnknownUnit.
func (g Grants) CheckGrantable(tree *org.Tree, unitID string, perms []Permission) error {
	held, err := g.At(tree, unitID)
	if err != nil {
		return err
	}
	if !slices.Contains(held, ManageRoles) {
		return ErrEscalation
	}
	for _, p := range perms {
		if !slices.Contains(held, p) {
			return ErrEscalation
		}
	}
	return nil
}

// CheckCovers returns nil if the person whose grants are g holds, at the
// unit of each grant of other, every permission of that grant: acting as
// other's person would give them nothing they lack. Otherwise it returns
// ErrEscalation, or an error wrapping org.ErrUnknownUnit.
func (g Grants) CheckCovers(tree *org.Tree, other Grants) error {
	for _, o := range other {
		held, err := g.At(tree, o.UnitID)
		if err != nil {
			return err
		}
		for _, p := range o.Permissions {
			if !slices.Contains(held, p) {
				return ErrEscalation
			}
		}
	}
	return nil
}
