package rbac_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// stored is an organisation with Hospital → Surgery → Ward 5A, and two
// people at home in Ward 5A.
type stored struct {
	org           org.Org
	surgery, ward org.Unit
	ann, bee      people.Person
}

func newStored(t *testing.T, pool *db.AppPool) stored {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	s := stored{org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if s.surgery, err = org.AddUnit(ctx, tx, o.RootUnitID, "Surgery"); err != nil {
			return err
		}
		if s.ward, err = org.AddUnit(ctx, tx, s.surgery.ID, "Ward 5A"); err != nil {
			return err
		}
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		for _, p := range []struct {
			to            *people.Person
			staffID, name string
		}{{&s.ann, "N001", "Ann"}, {&s.bee, "N002", "Bee"}} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{
				StaffID: p.staffID, Name: p.name, TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: s.ward.ID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return s
}

func TestAC06CustomRoles(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)

	t.Run("AC-06/an admin creates a role from any set of permissions", func(t *testing.T) {
		var created rbac.Role
		var listed []rbac.Role
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			// Repeats and catalogue order do not matter.
			created, err = rbac.CreateRole(ctx, tx, "  Charge nurse ", []rbac.Permission{rbac.PostVacancy, rbac.ViewRoster, rbac.PostVacancy})
			if err != nil {
				return err
			}
			listed, err = rbac.ListRoles(ctx, tx)
			return err
		})
		want := []rbac.Permission{rbac.ViewRoster, rbac.PostVacancy}
		if created.Name != "Charge nurse" || created.Ref.CustomID == "" || !slices.Equal(created.Permissions, want) {
			t.Errorf("CreateRole = %+v, want Charge nurse with %v", created, want)
		}
		if len(listed) != len(rbac.BuiltinRoles)+1 {
			t.Fatalf("ListRoles = %+v, want the five built-in roles and the custom one", listed)
		}
		for i, b := range rbac.BuiltinRoles {
			if listed[i].Ref.Builtin != b {
				t.Errorf("ListRoles[%d] = %+v, want built-in %s", i, listed[i], b)
			}
		}
		if last := listed[len(listed)-1]; last.Ref != created.Ref || !slices.Equal(last.Permissions, want) {
			t.Errorf("ListRoles last = %+v, want %+v", last, created)
		}
	})

	refusals := []struct {
		name  string
		role  string
		perms []rbac.Permission
		want  error
	}{
		{"AC-06/no permissions", "Empty", nil, rbac.ErrNoPermissions},
		{"AC-06/a permission outside the catalogue", "Super", []rbac.Permission{"org.everything"}, rbac.ErrUnknownPermission},
		{"AC-06/a blank name", " ​ ", []rbac.Permission{rbac.ViewRoster}, names.ErrEmpty},
		{"AC-06/a name another custom role has", "Charge nurse", []rbac.Permission{rbac.ViewRoster}, rbac.ErrDuplicateRoleName},
	}
	for _, tc := range refusals {
		t.Run(tc.name+" is refused", func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
				_, err := rbac.CreateRole(ctx, tx, tc.role, tc.perms)
				if err == nil {
					return nil
				}
				// The transaction stays usable after a refusal.
				if _, err2 := rbac.ListRoles(ctx, tx); err2 != nil {
					t.Errorf("transaction unusable after the refusal: %v", err2)
				}
				return err
			})
			if !errors.Is(err, tc.want) {
				t.Errorf("CreateRole = %v, want %v", err, tc.want)
			}
			testdb.NoDatabaseError(t, err)
		})
	}
}

func TestAC06AssignmentsGrantTheirPermissionsOverTheSubtree(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)

	var custom rbac.Role
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if custom, err = rbac.CreateRole(ctx, tx, "Auditor", []rbac.Permission{rbac.ViewAudit}); err != nil {
			return err
		}
		if _, err = rbac.Assign(ctx, tx, s.ann.ID, s.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver}); err != nil {
			return err
		}
		_, err = rbac.Assign(ctx, tx, s.ann.ID, s.ward.ID, rbac.RoleRef{CustomID: custom.Ref.CustomID})
		return err
	})

	var grants rbac.Grants
	var tree *org.Tree
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if grants, err = rbac.GrantsOf(ctx, tx, s.ann.ID); err != nil {
			return err
		}
		tree, err = org.LoadTree(ctx, tx)
		return err
	})
	if len(grants) != 2 {
		t.Fatalf("GrantsOf = %+v, want two grants", grants)
	}
	for _, tc := range []struct {
		name string
		p    rbac.Permission
		unit string
		want bool
	}{
		{"AC-06/Approver at Surgery approves in Ward 5A, below it", rbac.ApproveTrade, s.ward.ID, true},
		{"AC-06/Approver at Surgery approves at Surgery", rbac.ApproveTrade, s.surgery.ID, true},
		{"AC-06/Approver at Surgery does not approve at the root", rbac.ApproveTrade, s.org.RootUnitID, false},
		{"AC-06/the custom role's permission applies at its unit", rbac.ViewAudit, s.ward.ID, true},
		{"AC-06/no role gives what none of them holds", rbac.ManageRoles, s.ward.ID, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := grants.Allows(tree, tc.p, tc.unit)
			if err != nil || got != tc.want {
				t.Errorf("Allows(%s) = %v, %v; want %v", tc.p, got, err, tc.want)
			}
		})
	}

	t.Run("AC-06/a person holds a role at a unit once", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Assign(ctx, tx, s.ann.ID, s.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
			return err
		})
		if !errors.Is(err, rbac.ErrAlreadyAssigned) {
			t.Errorf("Assign twice = %v, want ErrAlreadyAssigned", err)
		}
		testdb.NoDatabaseError(t, err)
	})

	t.Run("AC-06/an inactive person holds no grants", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE persons SET active = false WHERE id = $1", s.ann.ID); err != nil {
				return err
			}
			g, err := rbac.GrantsOf(ctx, tx, s.ann.ID)
			if err != nil {
				return err
			}
			if len(g) != 0 {
				t.Errorf("GrantsOf an inactive person = %+v, want none", g)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("AC-06/an inactive person's assignments still give their grants", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			active, err := rbac.GrantsOf(ctx, tx, s.ann.ID)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "UPDATE persons SET active = false WHERE id = $1", s.ann.ID); err != nil {
				return err
			}
			g, err := rbac.AssignedGrantsOf(ctx, tx, s.ann.ID)
			if err != nil {
				return err
			}
			if len(active) == 0 || fmt.Sprint(g) != fmt.Sprint(active) {
				t.Errorf("AssignedGrantsOf an inactive person = %+v, want %+v", g, active)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// AC-58: another organisation's people, units, roles and assignments read
// exactly as missing ones.
func TestAC58RolesStayInsideTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newStored(t, pool), newStored(t, pool)
	var bRole rbac.Role
	var bAssignment rbac.Assignment
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		var err error
		if bRole, err = rbac.CreateRole(ctx, tx, "B role", []rbac.Permission{rbac.ViewRoster}); err != nil {
			return err
		}
		bAssignment, err = rbac.Assign(ctx, tx, b.ann.ID, b.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		return err
	})
	missing := testdb.NewID(t, pool)

	tests := []struct {
		name          string
		other, absent func(tx pgx.Tx) error
		want          error
	}{
		{"AC-58/assigning another organisation's person",
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, b.ann.ID, a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
				return err
			},
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, missing, a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
				return err
			},
			db.ErrNotFound},
		{"AC-58/assigning at another organisation's unit",
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, a.ann.ID, b.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
				return err
			},
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, a.ann.ID, missing, rbac.RoleRef{Builtin: rbac.Staff})
				return err
			},
			db.ErrNotFound},
		{"AC-58/assigning another organisation's custom role",
			func(tx pgx.Tx) error { _, err := rbac.Assign(ctx, tx, a.ann.ID, a.ward.ID, bRole.Ref); return err },
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, a.ann.ID, a.ward.ID, rbac.RoleRef{CustomID: missing})
				return err
			},
			rbac.ErrUnknownRole},
		{"AC-58/removing another organisation's assignment",
			func(tx pgx.Tx) error { _, err := rbac.Unassign(ctx, tx, bAssignment.ID); return err },
			func(tx pgx.Tx) error { _, err := rbac.Unassign(ctx, tx, missing); return err },
			db.ErrNotFound},
		{"AC-58/reading another organisation's assignment",
			func(tx pgx.Tx) error { _, err := rbac.GetAssignment(ctx, tx, bAssignment.ID); return err },
			func(tx pgx.Tx) error { _, err := rbac.GetAssignment(ctx, tx, missing); return err },
			db.ErrNotFound},
		{"AC-58/reading another organisation's role's permissions",
			func(tx pgx.Tx) error { _, err := rbac.RolePermissions(ctx, tx, bRole.Ref); return err },
			func(tx pgx.Tx) error {
				_, err := rbac.RolePermissions(ctx, tx, rbac.RoleRef{CustomID: missing})
				return err
			},
			rbac.ErrUnknownRole},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			other := testdb.InOrgRolledBack(t, pool, a.org.ID, tc.other)
			absent := testdb.InOrgRolledBack(t, pool, a.org.ID, tc.absent)
			if !errors.Is(other, tc.want) || !errors.Is(absent, tc.want) {
				t.Fatalf("other organisation's = %v, missing = %v; want both %v", other, absent, tc.want)
			}
			// The same error, apart from the ID each names.
			otherID, absentID := idIn(tc.name, b, bRole, bAssignment), missing
			if got, want := testdb.DescribeError(other, otherID), testdb.DescribeError(absent, absentID); got != want {
				t.Errorf("errors differ:\nother:   %s\nmissing: %s", got, want)
			}
			testdb.NoDatabaseError(t, other)
		})
	}

	t.Run("AC-58/another organisation's person has no grants here", func(t *testing.T) {
		testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
			g, err := rbac.GrantsOf(ctx, tx, b.ann.ID)
			if err != nil {
				return err
			}
			if len(g) != 0 {
				t.Errorf("GrantsOf another organisation's person = %+v, want none", g)
			}
			return nil
		})
	})
}

// idIn returns the ID of organisation B's object that the named case uses.
func idIn(name string, b stored, role rbac.Role, a rbac.Assignment) string {
	switch name {
	case "AC-58/assigning another organisation's person":
		return b.ann.ID
	case "AC-58/assigning at another organisation's unit":
		return b.ward.ID
	case "AC-58/assigning another organisation's custom role", "AC-58/reading another organisation's role's permissions":
		return role.Ref.CustomID
	}
	return a.ID
}

func TestAnOrganisationKeepsAnOrgAdminAtItsRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)
	var annAdmin, beeAdmin, wardAdmin rbac.Assignment
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if annAdmin, err = rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		if beeAdmin, err = rbac.Assign(ctx, tx, s.bee.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		wardAdmin, err = rbac.Assign(ctx, tx, s.bee.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		return err
	})

	t.Run("one of two Org Admins at the root can be removed", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Unassign(ctx, tx, beeAdmin.ID)
			return err
		})
		if err != nil {
			t.Fatalf("Unassign = %v, want nil", err)
		}
	})
	t.Run("an Org Admin below the root never counts as the last", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := rbac.Unassign(ctx, tx, beeAdmin.ID); err != nil {
				return err
			}
			_, err := rbac.Unassign(ctx, tx, wardAdmin.ID)
			return err
		})
		if err != nil {
			t.Fatalf("Unassign = %v, want nil", err)
		}
	})
	t.Run("the last one is refused, and the transaction stays usable", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := rbac.Unassign(ctx, tx, beeAdmin.ID); err != nil {
				return err
			}
			_, err := rbac.Unassign(ctx, tx, annAdmin.ID)
			if _, err2 := rbac.GetAssignment(ctx, tx, annAdmin.ID); err2 != nil {
				t.Errorf("after the refusal: %v", err2)
			}
			return err
		})
		if !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign the last Org Admin = %v, want ErrLastOrgAdmin", err)
		}
	})
	t.Run("an inactive Org Admin does not count", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE persons SET active = false WHERE id = $1", s.bee.ID); err != nil {
				return err
			}
			_, err := rbac.Unassign(ctx, tx, annAdmin.ID)
			return err
		})
		if !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign with only an inactive other admin = %v, want ErrLastOrgAdmin", err)
		}
	})
	t.Run("removing the last two at once: the second waits, then is refused", func(t *testing.T) {
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if _, err := rbac.Unassign(ctx, first, annAdmin.ID); err != nil {
			t.Fatal(err)
		}
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		go func() { _, err := rbac.Unassign(ctx, second, beeAdmin.ID); done <- err }()
		testdb.WaitUntilWaitingOn(t, pool, secondPID, firstPID, done) // see TestAC06CheckNotLastOrgAdmin
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("second Unassign = %v, want ErrLastOrgAdmin", err)
		}
	})
}

// deactivate marks person id inactive in tx, as deactivation will.
func deactivate(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, "UPDATE persons SET active = false WHERE id = $1", id)
	return err
}

func TestAC06RemovingAnInactiveOrgAdminsAssignmentIsAllowed(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)
	ann, _ := orgAdmins(t, pool, s)
	err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
		if err := deactivate(ctx, tx, s.ann.ID); err != nil {
			return err
		}
		if err := deactivate(ctx, tx, s.bee.ID); err != nil {
			return err
		}
		// No active Org Admin remains, but Ann was never counted.
		_, err := rbac.Unassign(ctx, tx, ann.ID)
		return err
	})
	if err != nil {
		t.Errorf("Unassign an inactive Org Admin's assignment = %v, want nil", err)
	}
}

func TestAC06AssignRefusesAnInactivePerson(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)
	err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
		if err := deactivate(ctx, tx, s.ann.ID); err != nil {
			return err
		}
		_, err := rbac.Assign(ctx, tx, s.ann.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		if _, err2 := rbac.ListRoles(ctx, tx); err2 != nil {
			t.Errorf("transaction unusable after the refusal: %v", err2)
		}
		return err
	})
	if !errors.Is(err, rbac.ErrInactivePerson) {
		t.Errorf("Assign an inactive person = %v, want ErrInactivePerson", err)
	}
	testdb.NoDatabaseError(t, err)
}

// The cases below where a second transaction waits for a first one wait
// with testdb.WaitUntilWaitingOn. Tests of other packages change the shared
// database's persons table in transactions they roll back; such a change
// queued behind the first transaction's lock on the table makes the second
// wait behind the change, so the first blocks it only through the change.
func TestAC06CheckNotLastOrgAdmin(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	t.Run("AC-06/deactivating one of two Org Admins at the root is allowed", func(t *testing.T) {
		s := newStored(t, pool)
		orgAdmins(t, pool, s)
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if err := deactivate(ctx, tx, s.bee.ID); err != nil {
				return err
			}
			return rbac.CheckNotLastOrgAdmin(ctx, tx, s.bee.ID)
		})
		if err != nil {
			t.Errorf("CheckNotLastOrgAdmin = %v, want nil", err)
		}
	})
	t.Run("AC-06/deactivating the last Org Admin at the root is refused, before or after the update", func(t *testing.T) {
		s := newStored(t, pool)
		orgAdmins(t, pool, s)
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if err := deactivate(ctx, tx, s.bee.ID); err != nil {
				return err
			}
			if err := rbac.CheckNotLastOrgAdmin(ctx, tx, s.ann.ID); !errors.Is(err, rbac.ErrLastOrgAdmin) {
				t.Errorf("CheckNotLastOrgAdmin before the update = %v, want ErrLastOrgAdmin", err)
			}
			if err := deactivate(ctx, tx, s.ann.ID); err != nil {
				return err
			}
			return rbac.CheckNotLastOrgAdmin(ctx, tx, s.ann.ID)
		})
		if !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("CheckNotLastOrgAdmin after the update = %v, want ErrLastOrgAdmin", err)
		}
		testdb.NoDatabaseError(t, err)
	})
	t.Run("AC-06/a person who is no Org Admin at the root is never the last", func(t *testing.T) {
		s := newStored(t, pool)
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
				return err
			}
			_, err := rbac.Assign(ctx, tx, s.bee.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
			return err
		})
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return rbac.CheckNotLastOrgAdmin(ctx, tx, s.bee.ID)
		})
		if err != nil {
			t.Errorf("CheckNotLastOrgAdmin = %v, want nil", err)
		}
	})

	t.Run("AC-06/an Unassign holds the holders' rows: a deactivation waits, then its check refuses", func(t *testing.T) {
		s := newStored(t, pool)
		ann, _ := orgAdmins(t, pool, s)
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if _, err := rbac.Unassign(ctx, first, ann.ID); err != nil {
			t.Fatal(err)
		}
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		// The plain update waits on its own, before any check.
		go func() { done <- deactivate(ctx, second, s.bee.ID) }()
		testdb.WaitUntilWaitingOn(t, pool, secondPID, firstPID, done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if err := rbac.CheckNotLastOrgAdmin(ctx, second, s.bee.ID); !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("CheckNotLastOrgAdmin = %v, want ErrLastOrgAdmin", err)
		}
		if err := second.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if n := activeRootAdmins(t, pool, s); n != 1 {
			t.Errorf("active Org Admins at the root = %d, want 1", n)
		}
	})

	t.Run("AC-06/a checked deactivation holds the rows: an Unassign waits, then is refused", func(t *testing.T) {
		s := newStored(t, pool)
		ann, _ := orgAdmins(t, pool, s)
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if err := deactivate(ctx, first, s.bee.ID); err != nil {
			t.Fatal(err)
		}
		if err := rbac.CheckNotLastOrgAdmin(ctx, first, s.bee.ID); err != nil {
			t.Fatal(err)
		}
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		go func() { _, err := rbac.Unassign(ctx, second, ann.ID); done <- err }()
		testdb.WaitUntilWaitingOn(t, pool, secondPID, firstPID, done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign = %v, want ErrLastOrgAdmin", err)
		}
		if err := second.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if n := activeRootAdmins(t, pool, s); n != 1 {
			t.Errorf("active Org Admins at the root = %d, want 1", n)
		}
	})

	t.Run("AC-06/an Unassign that starts between a deactivation's update and its check does not deadlock", func(t *testing.T) {
		s := newStored(t, pool)
		ann, _ := orgAdmins(t, pool, s)
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if err := deactivate(ctx, first, s.bee.ID); err != nil {
			t.Fatal(err)
		}
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		go func() { _, err := rbac.Unassign(ctx, second, ann.ID); done <- err }()
		testdb.WaitUntilWaitingOn(t, pool, secondPID, firstPID, done)
		if err := rbac.CheckNotLastOrgAdmin(ctx, first, s.bee.ID); err != nil {
			t.Fatalf("CheckNotLastOrgAdmin = %v, want nil", err)
		}
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign = %v, want ErrLastOrgAdmin", err)
		}
		if err := second.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if n := activeRootAdmins(t, pool, s); n != 1 {
			t.Errorf("active Org Admins at the root = %d, want 1", n)
		}
	})

	t.Run("AC-06/two deactivations of the last two: the second check waits, then refuses", func(t *testing.T) {
		s := newStored(t, pool)
		orgAdmins(t, pool, s)
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if err := deactivate(ctx, first, s.ann.ID); err != nil {
			t.Fatal(err)
		}
		if err := deactivate(ctx, second, s.bee.ID); err != nil {
			t.Fatal(err)
		}
		if err := rbac.CheckNotLastOrgAdmin(ctx, first, s.ann.ID); err != nil {
			t.Fatal(err)
		}
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		go func() { done <- rbac.CheckNotLastOrgAdmin(ctx, second, s.bee.ID) }()
		testdb.WaitUntilWaitingOn(t, pool, secondPID, firstPID, done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("second CheckNotLastOrgAdmin = %v, want ErrLastOrgAdmin", err)
		}
		if err := second.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if n := activeRootAdmins(t, pool, s); n != 1 {
			t.Errorf("active Org Admins at the root = %d, want 1", n)
		}
	})
}

func TestAC06AnOrgAdminAssignmentBelowTheRootCanGoWhileItsHolderIsTheLastAtTheRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)
	var ward rbac.Assignment
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		var err error
		ward, err = rbac.Assign(ctx, tx, s.ann.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		return err
	})
	// Ann is the only Org Admin at the root; her assignment at Ward 5A
	// is not the one that keeps the organisation managed.
	err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
		_, err := rbac.Unassign(ctx, tx, ward.ID)
		return err
	})
	if err != nil {
		t.Errorf("Unassign Org Admin at Ward 5A = %v, want nil", err)
	}
}
