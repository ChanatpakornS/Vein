package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// roleRefBody names a role: a built-in one by code, or a custom one by ID.
type roleRefBody struct {
	Builtin  rbac.BuiltinRole `json:"builtin,omitempty"`
	CustomID string           `json:"customId,omitempty"`
}

func (b roleRefBody) ref() rbac.RoleRef {
	return rbac.RoleRef{Builtin: b.Builtin, CustomID: b.CustomID}
}

func roleRefOf(r rbac.RoleRef) roleRefBody {
	return roleRefBody{Builtin: r.Builtin, CustomID: r.CustomID}
}

// roleBody is a role as the API shows it. A built-in role has no name: the
// app names it in the reader's language from its code.
type roleBody struct {
	Role        roleRefBody       `json:"role"`
	Name        string            `json:"name,omitempty"`
	Permissions []rbac.Permission `json:"permissions"`
}

func roleOf(r rbac.Role) roleBody {
	perms := r.Permissions
	if perms == nil {
		perms = []rbac.Permission{}
	}
	return roleBody{Role: roleRefOf(r.Ref), Name: r.Name, Permissions: perms}
}

// listRoles lists the built-in and custom roles to whoever holds
// roles.manage at any unit.
func listRoles(c *call) (int, any, error) {
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	roles, err := rbac.ListRoles(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	out := make([]roleBody, 0, len(roles))
	for _, r := range roles {
		out = append(out, roleOf(r))
	}
	return http.StatusOK, out, nil
}

type newRoleBody struct {
	Name        string            `json:"name"`
	Permissions []rbac.Permission `json:"permissions"`
}

// createRole adds a custom role (AC-06). A role applies wherever it is
// assigned, so creating one needs roles.manage at the root, and every
// permission it bundles there: nobody bundles what they do not hold.
func createRole(c *call) (int, any, error) {
	in := c.body.(*newRoleBody)
	root, err := c.root()
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(root); err != nil {
		return 0, nil, err
	}
	// An unknown permission is a mistake in the request, not an escalation;
	// it is checked only once the caller may manage roles.
	for _, p := range in.Permissions {
		if !rbac.Known(p) {
			return 0, nil, rbac.ErrUnknownPermission
		}
	}
	if err := c.grants.CheckGrantable(c.tree, root, in.Permissions); err != nil {
		return 0, nil, err
	}
	r, err := rbac.CreateRole(c.ctx, c.tx, in.Name, in.Permissions)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "role.created", TargetType: "role", TargetID: r.Ref.CustomID, TargetLabel: r.Name,
		ScopeUnitID: root, After: map[string]string{"name": r.Name, "permissions": permissionList(r.Permissions)}}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, roleOf(r), nil
}

// permissionList returns perms as a JSON array, for an audit value.
func permissionList(perms []rbac.Permission) string {
	if perms == nil {
		perms = []rbac.Permission{}
	}
	// The error is ignored because a []Permission always marshals.
	b, _ := json.Marshal(perms)
	return string(b)
}

type newAssignmentBody struct {
	PersonID string      `json:"personId"`
	UnitID   string      `json:"unitId"`
	Role     roleRefBody `json:"role"`
}

type assignmentBody struct {
	ID       string      `json:"id"`
	PersonID string      `json:"personId"`
	UnitID   string      `json:"unitId"`
	Role     roleRefBody `json:"role"`
}

func assignmentOf(a rbac.Assignment) assignmentBody {
	return assignmentBody{ID: a.ID, PersonID: a.PersonID, UnitID: a.UnitID, Role: roleRefOf(a.Role)}
}

// assignmentValues returns a as the flat values of an audit event: its role
// is a built-in role's code or a custom role's ID.
func assignmentValues(a rbac.Assignment) map[string]string {
	role := string(a.Role.Builtin)
	if role == "" {
		role = a.Role.CustomID
	}
	return map[string]string{"id": a.ID, "personId": a.PersonID, "unitId": a.UnitID, "role": role}
}

// assignRole gives a person a role at a unit (AC-06). It needs roles.manage
// at the unit and every permission of the role there (no escalation). The
// person is found first, so another organisation's reads as missing.
func assignRole(c *call) (int, any, error) {
	in := c.body.(*newAssignmentBody)
	p, err := people.Get(c.ctx, c.tx, in.PersonID)
	if err != nil {
		return 0, nil, err
	}
	unitID := strings.ToLower(in.UnitID)
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	// A UUID may come in either case; the response and the event carry it
	// as the store does.
	ref := in.Role.ref()
	ref.CustomID = strings.ToLower(ref.CustomID)
	perms, err := rbac.RolePermissions(c.ctx, c.tx, ref)
	if err != nil {
		return 0, nil, err
	}
	if err := c.grants.CheckGrantable(c.tree, unitID, perms); err != nil {
		return 0, nil, err
	}
	a, err := rbac.Assign(c.ctx, c.tx, p.ID, unitID, ref)
	if err != nil {
		return 0, nil, err
	}
	if err := c.recordAssignment("role.assigned", a, p.Name, nil, assignmentValues(a)); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, assignmentOf(a), nil
}

// unassignRole removes an assignment. Like assigning, it needs roles.manage
// at the assignment's unit and every permission of its role there, so no one
// removes a role they could not have given.
func unassignRole(c *call) (int, any, error) {
	a, err := rbac.GetAssignment(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(a.UnitID); err != nil {
		return 0, nil, err
	}
	perms, err := rbac.RolePermissions(c.ctx, c.tx, a.Role)
	if err != nil {
		return 0, nil, err
	}
	if err := c.grants.CheckGrantable(c.tree, a.UnitID, perms); err != nil {
		return 0, nil, err
	}
	p, err := people.Get(c.ctx, c.tx, a.PersonID)
	if err != nil {
		return 0, nil, err
	}
	removed, err := rbac.Unassign(c.ctx, c.tx, a.ID)
	if err != nil {
		return 0, nil, err
	}
	if err := c.recordAssignment("role.unassigned", removed, p.Name, assignmentValues(removed), nil); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

type inviteBody struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// invitePerson gives a person a new one-time code to sign in with (AC-09),
// for whoever holds people.manage at the person's home unit to hand over.
// Signing in with the code resets the person's password, so the caller must
// also hold every permission of each of the person's roles at its unit (no
// escalation, AC-06). The code is shown once, in this response, and never
// recorded.
func invitePerson(c *call) (int, any, error) {
	p, err := people.Get(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(p.HomeUnitID); err != nil {
		return 0, nil, err
	}
	if err := c.checkCoversPerson(p.ID); err != nil {
		return 0, nil, err
	}
	code, expires, err := auth.Invite(c.ctx, c.tx, c.srv.Hasher, p.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "person.invited", TargetType: "person", TargetID: p.ID, TargetLabel: p.Name,
		ScopeUnitID: p.HomeUnitID, After: map[string]string{"codeExpiresAt": expires.UTC().Format(time.RFC3339)}}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, inviteBody{Code: code, ExpiresAt: expires.UTC()}, nil
}

// root returns the ID of the organisation's root unit.
func (c *call) root() (string, error) {
	tree, err := c.loadTree()
	if err != nil {
		return "", err
	}
	return tree.Root().ID, nil
}

// record appends ev to the audit log, made by the signed-in person, in the
// request's transaction.
func (c *call) record(ev audit.Event) error {
	return audit.Record(c.ctx, c.tx, audit.Person(c.principal.PersonID), ev)
}

// listedAssignmentBody is an assignment with its person's staff ID and
// name.
type listedAssignmentBody struct {
	assignmentBody
	StaffID    string `json:"staffId"`
	PersonName string `json:"personName"`
}

// assignmentsBody is a page of the role-assignment list, by unit, then
// staff ID (AC-73): Next, when more follow, is the cursor ?after= takes
// to read them.
type assignmentsBody struct {
	Assignments []listedAssignmentBody `json:"assignments"`
	Next        string                 `json:"next,omitempty"`
}

// listAssignments answers a page of the assignments at the units where the
// caller holds roles.manage (AC-06, AC-73), by unit, then staff ID:
// ?limit= of them, 50 by default, after ?after=, the cursor the page
// before gave.
func listAssignments(c *call) (int, any, error) {
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	limit, key, err := c.pageOf(3)
	if err != nil {
		return 0, nil, err
	}
	var after *rbac.AssignmentKey
	if key != nil {
		if db.CheckID(key[0]) != nil || !isText(key[1]) || db.CheckID(key[2]) != nil {
			return 0, nil, errBadRequest
		}
		after = &rbac.AssignmentKey{UnitID: key[0], StaffID: key[1], ID: key[2]}
	}
	units, err := c.unitsAllowing(rbac.ManageRoles)
	if err != nil {
		return 0, nil, err
	}
	list, more, err := rbac.AssignmentPage(c.ctx, c.tx, units, after, limit)
	if err != nil {
		return 0, nil, err
	}
	b := assignmentsBody{Assignments: make([]listedAssignmentBody, 0, len(list))}
	for _, a := range list {
		b.Assignments = append(b.Assignments, listedAssignmentBody{assignmentBody: assignmentOf(a.Assignment), StaffID: a.StaffID,
			PersonName: a.PersonName})
	}
	if more {
		last := list[len(list)-1]
		b.Next = pageCursor(last.UnitID, last.StaffID, last.ID)
	}
	return http.StatusOK, b, nil
}

// recordAssignment records a change to assignment a, labelled with its
// person's name.
func (c *call) recordAssignment(action string, a rbac.Assignment, personName string, before, after map[string]string) error {
	return c.record(audit.Event{Action: action, TargetType: "role_assignment", TargetID: a.ID, TargetLabel: personName,
		ScopeUnitID: a.UnitID, Before: before, After: after})
}
