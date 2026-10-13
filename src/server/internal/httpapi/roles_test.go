package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// staffed is an organisation with a signed-in person for each kind of
// caller the role matrix checks.
type staffed struct {
	orgFixture
	admin, wardAdmin, approver, staff, nobody *client
	adminID                                   string
	adminAssignment                           rbac.Assignment
}

// setUpStaffed signs in, in organisation f:
//   - admin: Org Admin at the root;
//   - wardAdmin: a custom "Ward admin" at Surgery, with roles.manage,
//     people.manage, roster.view and trade.participate;
//   - approver: Approver at Surgery;
//   - staff: Staff at Ward 5A;
//   - nobody: no role at all.
func setUpStaffed(t *testing.T, f orgFixture) staffed {
	t.Helper()
	s := staffed{orgFixture: f}
	admin := f.addPerson(t, "A0001", "Admin", f.org.RootUnitID)
	s.adminID = admin.ID
	s.adminAssignment = f.assign(t, admin.ID, f.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	s.admin = f.signedIn(t, admin)
	var wardAdminRole rbac.Role
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		wardAdminRole, err = rbac.CreateRole(context.Background(), tx, "Ward admin",
			[]rbac.Permission{rbac.ManageRoles, rbac.ManagePeople, rbac.ViewRoster, rbac.Trade})
		return err
	})
	for _, p := range []struct {
		to      **client
		staffID string
		unit    string
		role    *rbac.RoleRef
	}{
		{&s.wardAdmin, "W0001", f.surgery.ID, &rbac.RoleRef{CustomID: wardAdminRole.Ref.CustomID}},
		{&s.approver, "P0001", f.surgery.ID, &rbac.RoleRef{Builtin: rbac.Approver}},
		{&s.staff, "S0001", f.ward.ID, &rbac.RoleRef{Builtin: rbac.Staff}},
		{&s.nobody, "X0001", "", nil},
	} {
		person := f.addPerson(t, p.staffID, p.staffID, f.ward.ID)
		if p.role != nil {
			f.assign(t, person.ID, p.unit, *p.role)
		}
		*p.to = f.signedIn(t, person)
	}
	return s
}

// AC-06 and AC-58: a role × action matrix. Each cell acts on a person of its
// own, so no cell depends on another.
func TestAC06TheRoleMatrix(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	type action struct {
		name string
		do   func(t *testing.T, c *client, target people.Person) *http.Response
	}
	actions := []action{
		{"list roles", func(t *testing.T, c *client, _ people.Person) *http.Response {
			return c.do(http.MethodGet, "/api/v1/roles", nil)
		}},
		{"create a role", func(t *testing.T, c *client, target people.Person) *http.Response {
			return c.do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Viewer " + target.StaffID, "permissions": []string{"roster.view"}})
		}},
		{"assign Staff in Ward 5A", func(t *testing.T, c *client, target people.Person) *http.Response {
			return c.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": target.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "staff"}})
		}},
		{"assign Approver in Ward 5A", func(t *testing.T, c *client, target people.Person) *http.Response {
			return c.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": target.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "approver"}})
		}},
		{"invite a person of Ward 5A", func(t *testing.T, c *client, target people.Person) *http.Response {
			return c.do(http.MethodPost, "/api/v1/people/"+target.ID+"/invite", map[string]any{})
		}},
		// The root person's invite needs people.manage at the root.
		{"invite a person of the root", func(t *testing.T, c *client, _ people.Person) *http.Response {
			ron := s.addPerson(t, "R"+randomHex(t, 4), "Ron", s.org.RootUnitID)
			return c.do(http.MethodPost, "/api/v1/people/"+ron.ID+"/invite", map[string]any{})
		}},
	}

	const ok, created, forbidden = http.StatusOK, http.StatusCreated, http.StatusForbidden
	matrix := []struct {
		caller string
		c      *client
		want   []int // one per action, in order
	}{
		{"Org Admin at the root", s.admin, []int{ok, created, created, created, created, created}},
		{"a custom ward admin at Surgery", s.wardAdmin, []int{ok, forbidden, created, forbidden, created, forbidden}},
		{"an Approver at Surgery", s.approver, []int{forbidden, forbidden, forbidden, forbidden, forbidden, forbidden}},
		{"Staff in Ward 5A", s.staff, []int{forbidden, forbidden, forbidden, forbidden, forbidden, forbidden}},
		{"a person with no role", s.nobody, []int{forbidden, forbidden, forbidden, forbidden, forbidden, forbidden}},
	}
	for _, row := range matrix {
		for i, a := range actions {
			t.Run("AC-06/"+row.caller+"/"+a.name, func(t *testing.T) {
				target := s.addPerson(t, "T"+randomHex(t, 4), "Tara", s.ward.ID)
				resp := a.do(t, row.c, target)
				if row.want[i] == forbidden {
					expectError(t, resp, forbidden, "forbidden")
					return
				}
				if b := readBody(t, resp); resp.StatusCode != row.want[i] {
					t.Errorf("%s = %d %s, want %d", a.name, resp.StatusCode, b, row.want[i])
				}
			})
		}
	}

	t.Run("AC-06/an assigned role's permissions apply to the unit's whole subtree", func(t *testing.T) {
		bee := s.addPerson(t, "B"+randomHex(t, 4), "Bee", s.ward.ID)
		beeClient := s.signedIn(t, bee)
		s.admin.mustDo(http.MethodPost, "/api/v1/role-assignments",
			map[string]any{"personId": bee.ID, "unitId": s.surgery.ID, "role": map[string]string{"customId": customRoleID(t, s, "People admin", rbac.ManagePeople)}},
			http.StatusCreated)
		below := s.addPerson(t, "C"+randomHex(t, 4), "Cat", s.ward.ID)
		beeClient.mustDo(http.MethodPost, "/api/v1/people/"+below.ID+"/invite", map[string]any{}, http.StatusCreated)
		above := s.addPerson(t, "D"+randomHex(t, 4), "Dee", s.org.RootUnitID)
		expectError(t, beeClient.do(http.MethodPost, "/api/v1/people/"+above.ID+"/invite", map[string]any{}), forbidden, "forbidden")
	})

	t.Run("AC-06/no one removes a role they could not give", func(t *testing.T) {
		tara := s.addPerson(t, "E"+randomHex(t, 4), "Tara", s.ward.ID)
		a := s.assign(t, tara.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
		expectError(t, s.wardAdmin.do(http.MethodDelete, "/api/v1/role-assignments/"+a.ID, nil), forbidden, "forbidden")
		s.admin.mustDo(http.MethodDelete, "/api/v1/role-assignments/"+a.ID, nil, http.StatusNoContent)
	})

	t.Run("AC-06/a ward admin removes a role they could give", func(t *testing.T) {
		tara := s.addPerson(t, "F"+randomHex(t, 4), "Tara", s.ward.ID)
		a := s.assign(t, tara.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		s.wardAdmin.mustDo(http.MethodDelete, "/api/v1/role-assignments/"+a.ID, nil, http.StatusNoContent)
	})

	t.Run("AC-06/the last Org Admin at the root cannot be removed", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodDelete, "/api/v1/role-assignments/"+s.adminAssignment.ID, nil),
			http.StatusConflict, "last_org_admin")
	})

	t.Run("AC-06/a custom role is made only of catalogue permissions", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Root", "permissions": []string{"org.everything"}}),
			http.StatusUnprocessableEntity, "unknown_permission")
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Empty", "permissions": []string{}}),
			http.StatusUnprocessableEntity, "no_permissions")
	})

	t.Run("AC-06/a person without roles.manage learns nothing of the catalogue from a bad permission", func(t *testing.T) {
		expectError(t, s.nobody.do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Root", "permissions": []string{"org.everything"}}),
			forbidden, "forbidden")
	})

	t.Run("AC-06/the store's refusals answer with their codes", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Ward admin", "permissions": []string{"roster.view"}}),
			http.StatusConflict, "role_name_taken")
		tara := s.addPerson(t, "G"+randomHex(t, 4), "Tara", s.ward.ID)
		assign := map[string]any{"personId": tara.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "staff"}}
		s.admin.mustDo(http.MethodPost, "/api/v1/role-assignments", assign, http.StatusCreated)
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/role-assignments", assign), http.StatusConflict, "already_assigned")
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/role-assignments",
			map[string]any{"personId": tara.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "emperor"}}),
			http.StatusUnprocessableEntity, "unknown_role")
	})
}

// customRoleID creates a custom role with perms through the store and
// returns its ID.
func customRoleID(t *testing.T, s staffed, name string, perms ...rbac.Permission) string {
	t.Helper()
	var r rbac.Role
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		r, err = rbac.CreateRole(context.Background(), tx, name+" "+randomHex(t, 3), perms)
		return err
	})
	return r.Ref.CustomID
}

// AC-58: what belongs to another organisation reads exactly as missing.
func TestAC58RolesOfAnotherOrganisationAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	otherPerson := other.addPerson(t, "O0001", "Olga", other.ward.ID)
	otherAssignment := other.assign(t, otherPerson.ID, other.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	mine := s.addPerson(t, "M0001", "Mia", s.ward.ID)
	missing := "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"

	tests := []struct {
		name          string
		other, absent func() *http.Response
		status        int
		code          string
	}{
		{"AC-58/assigning another organisation's person",
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": otherPerson.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "staff"}})
			},
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": missing, "unitId": s.ward.ID, "role": map[string]string{"builtin": "staff"}})
			},
			http.StatusNotFound, "not_found"},
		{"AC-58/assigning at another organisation's unit",
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": mine.ID, "unitId": other.ward.ID, "role": map[string]string{"builtin": "staff"}})
			},
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": mine.ID, "unitId": missing, "role": map[string]string{"builtin": "staff"}})
			},
			http.StatusNotFound, "not_found"},
		{"AC-58/removing another organisation's assignment",
			func() *http.Response {
				return s.admin.do(http.MethodDelete, "/api/v1/role-assignments/"+otherAssignment.ID, nil)
			},
			func() *http.Response { return s.admin.do(http.MethodDelete, "/api/v1/role-assignments/"+missing, nil) },
			http.StatusNotFound, "not_found"},
		{"AC-58/inviting another organisation's person",
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/people/"+otherPerson.ID+"/invite", map[string]any{})
			},
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/people/"+missing+"/invite", map[string]any{})
			},
			http.StatusNotFound, "not_found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, a := tc.other(), tc.absent()
			ob, ab := readBody(t, o), readBody(t, a)
			if o.StatusCode != tc.status || a.StatusCode != tc.status || !bytes.Equal(ob, ab) ||
				!strings.Contains(string(ob), `"code":"`+tc.code+`"`) {
				t.Errorf("other organisation's = %d %s, missing = %d %s; want the same %d %s", o.StatusCode, ob, a.StatusCode, ab, tc.status, tc.code)
			}
		})
	}
	t.Run("AC-58/another organisation's assignment is untouched", func(t *testing.T) {
		testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.GetAssignment(context.Background(), tx, otherAssignment.ID)
			return err
		})
	})
}

// AC-50: every change the role and invite endpoints make writes an audit
// event in the same transaction; a refused change writes none.
func TestAC50RoleAndInviteChangesAreAudited(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	tara := s.addPerson(t, "T0001", "Tara", s.ward.ID)

	count := func() int {
		var n int
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), "SELECT count(*) FROM audit_events").Scan(&n)
		})
		return n
	}
	type event struct {
		ActorKind, ActorPersonID, ActorName, Action, TargetType, TargetID, TargetLabel, ScopeUnitID string
		Before, After                                                                               map[string]string
	}
	last := func() event {
		var e event
		var before, after []byte
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), `
				SELECT actor_kind, coalesce(actor_person_id::text, ''), actor_name, action, target_type,
				       coalesce(target_id::text, ''), target_label, coalesce(scope_unit_id::text, ''),
				       coalesce(before, 'null'), coalesce(after, 'null')
				FROM audit_events ORDER BY occurred_at DESC LIMIT 1`,
			).Scan(&e.ActorKind, &e.ActorPersonID, &e.ActorName, &e.Action, &e.TargetType, &e.TargetID, &e.TargetLabel,
				&e.ScopeUnitID, &before, &after)
		})
		e.Before, e.After = decodeBody[map[string]string](t, before), decodeBody[map[string]string](t, after)
		return e
	}

	t.Run("AC-50/assigning a role records who, what, where and the new value", func(t *testing.T) {
		b := s.admin.mustDo(http.MethodPost, "/api/v1/role-assignments",
			map[string]any{"personId": tara.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "approver"}}, http.StatusCreated)
		a := decodeBody[assignmentBody](t, b)
		if a.ID == "" || a.PersonID != tara.ID || a.UnitID != s.ward.ID || a.Role != (roleRefBody{Builtin: rbac.Approver}) {
			t.Errorf("response = %+v, want Tara's Approver assignment in Ward 5A", a)
		}
		e := last()
		if e.ActorKind != "person" || e.ActorPersonID != s.adminID || e.ActorName != "Admin" || e.Action != "role.assigned" ||
			e.TargetType != "role_assignment" || e.TargetID != a.ID || e.TargetLabel != "Tara" || e.ScopeUnitID != s.ward.ID || e.Before != nil {
			t.Errorf("event = %+v, want Admin's role.assigned of Tara in Ward 5A", e)
		}
		want := map[string]string{"id": a.ID, "personId": tara.ID, "unitId": s.ward.ID, "role": "approver"}
		if !maps.Equal(e.After, want) {
			t.Errorf("after = %v, want %v", e.After, want)
		}
	})
	t.Run("AC-50/assigning a custom role records its ID", func(t *testing.T) {
		roleID := customRoleID(t, s, "Viewer", rbac.ViewRoster)
		b := s.admin.mustDo(http.MethodPost, "/api/v1/role-assignments",
			map[string]any{"personId": tara.ID, "unitId": s.ward.ID, "role": map[string]string{"customId": roleID}}, http.StatusCreated)
		a := decodeBody[assignmentBody](t, b)
		if e := last(); e.Action != "role.assigned" || e.After["role"] != roleID || e.After["id"] != a.ID {
			t.Errorf("event = %+v, want role.assigned of the custom role %s", e, roleID)
		}
		s.admin.mustDo(http.MethodDelete, "/api/v1/role-assignments/"+a.ID, nil, http.StatusNoContent)
	})
	t.Run("AC-50/removing it records the old value", func(t *testing.T) {
		var id string
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), "SELECT id::text FROM role_assignments WHERE person_id = $1", tara.ID).Scan(&id)
		})
		s.admin.mustDo(http.MethodDelete, "/api/v1/role-assignments/"+id, nil, http.StatusNoContent)
		want := map[string]string{"id": id, "personId": tara.ID, "unitId": s.ward.ID, "role": "approver"}
		if e := last(); e.Action != "role.unassigned" || e.TargetID != id || e.TargetLabel != "Tara" || e.After != nil || !maps.Equal(e.Before, want) {
			t.Errorf("event = %+v, want role.unassigned with %v as before", e, want)
		}
	})
	t.Run("AC-50/creating a role and inviting are recorded, without the code", func(t *testing.T) {
		r := decodeBody[roleBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/roles",
			map[string]any{"name": "Rosterer", "permissions": []string{"roster.manage", "roster.view"}}, http.StatusCreated))
		e := last()
		want := map[string]string{"name": "Rosterer", "permissions": `["roster.view","roster.manage"]`}
		if e.Action != "role.created" || e.TargetType != "role" || e.TargetID != r.Role.CustomID || e.TargetLabel != "Rosterer" ||
			e.ScopeUnitID != s.org.RootUnitID || !maps.Equal(e.After, want) {
			t.Errorf("event = %+v, want role.created of Rosterer with %v", e, want)
		}
		inv := decodeBody[inviteBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/"+tara.ID+"/invite", map[string]any{}, http.StatusCreated))
		e = last()
		if e.Action != "person.invited" || e.TargetType != "person" || e.TargetID != tara.ID || e.TargetLabel != "Tara" ||
			e.ScopeUnitID != s.ward.ID || inv.Code == "" {
			t.Errorf("event = %+v, want person.invited of Tara", e)
		}
		if want := map[string]string{"codeExpiresAt": inv.ExpiresAt.Format(time.RFC3339)}; !maps.Equal(e.After, want) {
			t.Errorf("after = %v, want %v", e.After, want)
		}
		raw, _ := json.Marshal(e)
		if strings.Contains(string(raw), inv.Code) {
			t.Errorf("event = %s, has the code %s", raw, inv.Code)
		}
	})
	t.Run("AC-50/a refused change records nothing", func(t *testing.T) {
		before := count()
		expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/role-assignments",
			map[string]any{"personId": tara.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "approver"}}),
			http.StatusForbidden, "forbidden")
		expectError(t, s.admin.do(http.MethodDelete, "/api/v1/role-assignments/"+s.adminAssignment.ID, nil),
			http.StatusConflict, "last_org_admin")
		expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/roles",
			map[string]any{"name": "Mine", "permissions": []string{"roster.view"}}),
			http.StatusForbidden, "forbidden")
		expectError(t, s.staff.do(http.MethodPost, "/api/v1/people/"+tara.ID+"/invite", map[string]any{}),
			http.StatusForbidden, "forbidden")
		if after := count(); after != before {
			t.Errorf("audit events went from %d to %d on refused changes", before, after)
		}
	})
}

// AC-58: every route the table declares checks its access: none but the
// public ones answers without a session, and none that needs a permission
// answers a person who holds none.
func TestAC58EveryRouteChecksAccess(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	id := "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"
	for _, rt := range routes {
		path := strings.ReplaceAll(rt.path, "{id}", id)
		var body any
		if rt.method == http.MethodPost || rt.method == http.MethodPut || rt.method == http.MethodPatch {
			body = map[string]any{}
		}
		if rt.access != public && rt.failTo == "" {
			t.Run("AC-58/"+rt.method+" "+rt.path+" needs a session", func(t *testing.T) {
				expectError(t, s.client(t).do(rt.method, path, body), http.StatusUnauthorized, "no_session")
			})
		}
		if rt.access != public && rt.failTo != "" {
			t.Run("AC-58/"+rt.method+" "+rt.path+" needs a session, and sends the browser to "+rt.failTo, func(t *testing.T) {
				resp := s.client(t).do(rt.method, path, body)
				if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != rt.failTo {
					t.Errorf("without a session = %d to %q, want 303 to %q", resp.StatusCode, resp.Header.Get("Location"), rt.failTo)
				}
			})
		}
		if rt.access == permitted {
			t.Run("AC-58/"+rt.method+" "+rt.path+" refuses a person without "+string(rt.perm), func(t *testing.T) {
				resp := s.nobody.do(rt.method, path, body)
				b := readBody(t, resp)
				if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound &&
					resp.StatusCode != http.StatusBadRequest {
					t.Errorf("%s %s by a person with no role = %d %s, want 403, or 404 or 400 before anything is read", rt.method, path, resp.StatusCode, b)
				}
			})
		}
	}
}

// AC-06: an invite replaces a person's code, and signing in with it resets
// their password, so it is checked for escalation: the caller must hold, at
// each of the person's assignments, every permission of its role.
func TestAC06AnInviteIsCheckedForEscalation(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	auditCount := func() int {
		var n int
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), "SELECT count(*) FROM audit_events").Scan(&n)
		})
		return n
	}
	invite := func(c *client, p people.Person) *http.Response {
		return c.do(http.MethodPost, "/api/v1/people/"+p.ID+"/invite", nil)
	}

	t.Run("AC-06/a ward admin cannot invite an Org Admin homed in their ward", func(t *testing.T) {
		olga := s.addPerson(t, "O"+randomHex(t, 4), "Olga", s.ward.ID)
		s.assign(t, olga.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		code := s.invite(t, olga.ID)
		before := auditCount()
		expectError(t, invite(s.wardAdmin, olga), http.StatusForbidden, "forbidden")
		if n := auditCount(); n != before {
			t.Errorf("audit events went from %d to %d on a refused invite", before, n)
		}
		// Olga's own code still signs her in: the refused invite replaced
		// nothing.
		s.client(t).mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": olga.StaffID, "code": code}, http.StatusOK)
	})
	t.Run("AC-06/a ward admin cannot invite an Org Admin of their own ward", func(t *testing.T) {
		olga := s.addPerson(t, "O"+randomHex(t, 4), "Olga", s.ward.ID)
		s.assign(t, olga.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		expectError(t, invite(s.wardAdmin, olga), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-06/a ward admin cannot invite someone holding a role above their scope", func(t *testing.T) {
		rob := s.addPerson(t, "R"+randomHex(t, 4), "Rob", s.ward.ID)
		s.assign(t, rob.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.Staff})
		expectError(t, invite(s.wardAdmin, rob), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-06/a ward admin invites someone holding nothing beyond them", func(t *testing.T) {
		tara := s.addPerson(t, "T"+randomHex(t, 4), "Tara", s.ward.ID)
		s.assign(t, tara.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		s.assign(t, tara.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Viewer", rbac.ViewRoster)})
		if resp := invite(s.wardAdmin, tara); resp.StatusCode != http.StatusCreated {
			t.Errorf("invite = %d %s, want 201", resp.StatusCode, readBody(t, resp))
		}
	})
	t.Run("AC-06/a people admin without roles.manage invites someone holding nothing beyond them", func(t *testing.T) {
		pam := s.addPerson(t, "P"+randomHex(t, 4), "Pam", s.ward.ID)
		s.assign(t, pam.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "People admin", rbac.ManagePeople, rbac.ViewRoster, rbac.Trade)})
		pamClient := s.signedIn(t, pam)
		tara := s.addPerson(t, "T"+randomHex(t, 4), "Tara", s.ward.ID)
		s.assign(t, tara.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		if resp := invite(pamClient, tara); resp.StatusCode != http.StatusCreated {
			t.Errorf("invite = %d %s, want 201", resp.StatusCode, readBody(t, resp))
		}
		// Approver adds trade.approve and more, which Pam does not hold.
		s.assign(t, tara.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
		expectError(t, invite(pamClient, tara), http.StatusForbidden, "forbidden")
	})
}

// AC-06: a custom role's ID is a UUID in any case; the assignment, its
// response and its audit event carry it in lower case, as the store does.
func TestAC06ACustomRoleIDIsLowerCased(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	roleID := customRoleID(t, s, "Viewer", rbac.ViewRoster)
	tara := s.addPerson(t, "T0001", "Tara", s.ward.ID)
	a := decodeBody[assignmentBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/role-assignments",
		map[string]any{"personId": tara.ID, "unitId": s.ward.ID, "role": map[string]string{"customId": strings.ToUpper(roleID)}}, http.StatusCreated))
	if a.Role.CustomID != roleID {
		t.Errorf("response role = %q, want %q", a.Role.CustomID, roleID)
	}
	var role string
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			"SELECT after->>'role' FROM audit_events WHERE action = 'role.assigned' AND target_id = $1", a.ID).Scan(&role)
	})
	if role != roleID {
		t.Errorf("audited role = %q, want %q", role, roleID)
	}
}

// A route that reads no body takes an empty request without a
// Content-Type; a route that reads one still needs JSON.
func TestABodylessRouteTakesAnEmptyRequest(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	tara := s.addPerson(t, "T0001", "Tara", s.ward.ID)
	if resp := s.admin.do(http.MethodPost, "/api/v1/people/"+tara.ID+"/invite", nil); resp.StatusCode != http.StatusCreated {
		t.Errorf("invite with no body = %d %s, want 201", resp.StatusCode, readBody(t, resp))
	}
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/roles", nil), http.StatusUnsupportedMediaType, "unsupported_media_type")
	s.admin.header = http.Header{"Content-Type": {"application/json"}}
	defer func() { s.admin.header = nil }()
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/roles", nil), http.StatusBadRequest, "bad_request")
}
