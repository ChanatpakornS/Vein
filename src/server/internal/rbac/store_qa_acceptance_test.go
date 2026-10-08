package rbac_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestAC06CustomRolesThroughTheStore(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)

	var auditor, approverLike rbac.Role
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if auditor, err = rbac.CreateRole(ctx, tx, "Zeta auditor", []rbac.Permission{rbac.ViewAudit}); err != nil {
			return err
		}
		approverLike, err = rbac.CreateRole(ctx, tx, "Alpha approver", []rbac.Permission{rbac.ApproveTrade, rbac.ViewRoster})
		return err
	})

	t.Run("AC-06/ListRoles lists custom roles by name after the built-in ones", func(t *testing.T) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			roles, err := rbac.ListRoles(ctx, tx)
			if err != nil {
				return err
			}
			if len(roles) != 7 || roles[5].Ref != approverLike.Ref || roles[6].Ref != auditor.Ref {
				t.Errorf("ListRoles = %+v, want five built-in, then Alpha approver, then Zeta auditor", roles)
			}
			return nil
		})
	})

	t.Run("AC-06/RolePermissions reads a custom and a built-in role", func(t *testing.T) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			got, err := rbac.RolePermissions(ctx, tx, approverLike.Ref)
			if err != nil {
				return err
			}
			if want := []rbac.Permission{rbac.ViewRoster, rbac.ApproveTrade}; !slices.Equal(got, want) {
				t.Errorf("RolePermissions(custom) = %v, want %v", got, want)
			}
			got, err = rbac.RolePermissions(ctx, tx, rbac.RoleRef{Builtin: rbac.RuleOverride})
			if err != nil {
				return err
			}
			if want := []rbac.Permission{rbac.OverrideRule}; !slices.Equal(got, want) {
				t.Errorf("RolePermissions(rule_override) = %v, want %v", got, want)
			}
			return nil
		})
	})

	for _, tc := range []struct {
		name string
		ref  rbac.RoleRef
	}{
		{"no role at all", rbac.RoleRef{}},
		{"an unknown built-in name", rbac.RoleRef{Builtin: "owner"}},
		{"both a built-in and a custom role", rbac.RoleRef{Builtin: rbac.Staff, CustomID: auditor.Ref.CustomID}},
		{"a custom ID that is not a UUID", rbac.RoleRef{CustomID: "not-a-uuid"}},
	} {
		t.Run("AC-06/"+tc.name+" names no role", func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
				if _, err := rbac.RolePermissions(ctx, tx, tc.ref); !errors.Is(err, rbac.ErrUnknownRole) {
					t.Errorf("RolePermissions = %v, want ErrUnknownRole", err)
				}
				_, err := rbac.Assign(ctx, tx, s.ann.ID, s.ward.ID, tc.ref)
				return err
			})
			if !errors.Is(err, rbac.ErrUnknownRole) {
				t.Errorf("Assign = %v, want ErrUnknownRole", err)
			}
			testdb.NoDatabaseError(t, err)
		})
	}

	t.Run("AC-06/a name of 200 characters is accepted, 201 refused", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.CreateRole(ctx, tx, strings.Repeat("ก", 200), []rbac.Permission{rbac.ViewRoster})
			return err
		})
		if err != nil {
			t.Errorf("CreateRole with 200 characters = %v, want nil", err)
		}
		err = testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.CreateRole(ctx, tx, strings.Repeat("ก", 201), []rbac.Permission{rbac.ViewRoster})
			return err
		})
		if !errors.Is(err, names.ErrInvalid) {
			t.Errorf("CreateRole with 201 characters = %v, want names.ErrInvalid", err)
		}
		testdb.NoDatabaseError(t, err)
	})

	t.Run("AC-06/a custom role at Surgery applies to Ward 5A below it, not to the root", func(t *testing.T) {
		testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := rbac.Assign(ctx, tx, s.bee.ID, s.surgery.ID, auditor.Ref); err != nil {
				t.Fatal(err)
			}
			g, err := rbac.GrantsOf(ctx, tx, s.bee.ID)
			if err != nil {
				t.Fatal(err)
			}
			tr, err := org.LoadTree(ctx, tx)
			if err != nil {
				t.Fatal(err)
			}
			for unit, want := range map[string]bool{s.surgery.ID: true, s.ward.ID: true, s.org.RootUnitID: false} {
				if got, err := g.Allows(tr, rbac.ViewAudit, unit); err != nil || got != want {
					t.Errorf("Allows(audit.view, %s) = %v, %v; want %v", unit, got, err, want)
				}
			}
			return nil
		})
	})

	t.Run("AC-06/a ward admin cannot give a custom role holding a permission they lack", func(t *testing.T) {
		testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			wardAdmin, err := rbac.CreateRole(ctx, tx, "Ward admin", []rbac.Permission{rbac.ManageRoles, rbac.ViewRoster, rbac.Trade})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := rbac.Assign(ctx, tx, s.bee.ID, s.surgery.ID, wardAdmin.Ref); err != nil {
				t.Fatal(err)
			}
			g, err := rbac.GrantsOf(ctx, tx, s.bee.ID)
			if err != nil {
				t.Fatal(err)
			}
			tr, err := org.LoadTree(ctx, tx)
			if err != nil {
				t.Fatal(err)
			}
			perms, err := rbac.RolePermissions(ctx, tx, approverLike.Ref)
			if err != nil {
				t.Fatal(err)
			}
			if err := g.CheckGrantable(tr, s.ward.ID, perms); !errors.Is(err, rbac.ErrEscalation) {
				t.Errorf("CheckGrantable(Alpha approver) = %v, want ErrEscalation", err)
			}
			if err := g.CheckGrantable(tr, s.ward.ID, rbac.Staff.Permissions()); err != nil {
				t.Errorf("CheckGrantable(Staff) = %v, want nil", err)
			}
			if err := g.CheckGrantable(tr, s.ward.ID, wardAdmin.Permissions); err != nil {
				t.Errorf("CheckGrantable(its own role) = %v, want nil", err)
			}
			if err := g.CheckGrantable(tr, s.org.RootUnitID, rbac.Staff.Permissions()); !errors.Is(err, rbac.ErrEscalation) {
				t.Errorf("CheckGrantable at the root = %v, want ErrEscalation", err)
			}
			return nil
		})
	})
}

// orgAdmins assigns Org Admin to ann and bee at the root of s.
func orgAdmins(t *testing.T, pool *db.AppPool, s stored) (ann, bee rbac.Assignment) {
	t.Helper()
	ctx := context.Background()
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if ann, err = rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		bee, err = rbac.Assign(ctx, tx, s.bee.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		return err
	})
	return ann, bee
}

// activeRootAdmins counts the active people holding Org Admin at the root.
func activeRootAdmins(t *testing.T, pool *db.AppPool, s stored) int {
	t.Helper()
	var n int
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT count(*) FROM role_assignments ra
			JOIN units u ON u.org_id = ra.org_id AND u.id = ra.unit_id AND u.parent_id IS NULL
			JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id AND p.active
			WHERE ra.builtin_role = 'org_admin'`).Scan(&n)
	})
	return n
}

func TestAC06AlwaysAnActiveOrgAdminAtTheRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	t.Run("AC-06/the only Org Admin at the root cannot be removed", func(t *testing.T) {
		s := newStored(t, pool)
		var only rbac.Assignment
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			only, err = rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
			return err
		})
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Unassign(ctx, tx, only.ID)
			return err
		})
		if !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign = %v, want ErrLastOrgAdmin", err)
		}
		testdb.NoDatabaseError(t, err)
	})

	t.Run("AC-06/an Org Admin below the root does not stand in for the last one at the root", func(t *testing.T) {
		s := newStored(t, pool)
		var root rbac.Assignment
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			if root, err = rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
				return err
			}
			_, err = rbac.Assign(ctx, tx, s.bee.ID, s.surgery.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
			return err
		})
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Unassign(ctx, tx, root.ID)
			return err
		})
		if !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign = %v, want ErrLastOrgAdmin", err)
		}
	})

	t.Run("AC-06/another role of the last Org Admin can be removed", func(t *testing.T) {
		s := newStored(t, pool)
		var staff rbac.Assignment
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
				return err
			}
			var err error
			staff, err = rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.Staff})
			return err
		})
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Unassign(ctx, tx, staff.ID)
			return err
		})
		if err != nil {
			t.Errorf("Unassign Staff = %v, want nil", err)
		}
	})

	t.Run("AC-06/removing the last two at once in the other order: the second is refused", func(t *testing.T) {
		s := newStored(t, pool)
		ann, bee := orgAdmins(t, pool, s)
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if _, err := rbac.Unassign(ctx, first, bee.ID); err != nil {
			t.Fatal(err)
		}
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		go func() { _, err := rbac.Unassign(ctx, second, ann.ID); done <- err }()
		testdb.WaitUntilBlockedBy(t, pool, secondPID, firstPID, done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("second Unassign = %v, want ErrLastOrgAdmin", err)
		}
		if err := second.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if n := activeRootAdmins(t, pool, s); n != 1 {
			t.Errorf("active Org Admins at the root = %d, want 1", n)
		}
	})

	t.Run("AC-06/when the first removal rolls back, the second goes through", func(t *testing.T) {
		s := newStored(t, pool)
		ann, bee := orgAdmins(t, pool, s)
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if _, err := rbac.Unassign(ctx, first, ann.ID); err != nil {
			t.Fatal(err)
		}
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		go func() { _, err := rbac.Unassign(ctx, second, bee.ID); done <- err }()
		testdb.WaitUntilBlockedBy(t, pool, secondPID, firstPID, done)
		if err := first.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Errorf("second Unassign = %v, want nil", err)
		}
		if err := second.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if n := activeRootAdmins(t, pool, s); n != 1 {
			t.Errorf("active Org Admins at the root = %d, want 1", n)
		}
	})

	t.Run("AC-06/two removals started together on separate connections: one wins, no deadlock", func(t *testing.T) {
		for i := 0; i < 10; i++ {
			s := newStored(t, pool)
			ann, bee := orgAdmins(t, pool, s)
			txs := []pgx.Tx{
				testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted),
				testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted),
			}
			ids := []string{ann.ID, bee.ID}
			errs := make([]error, 2)
			var start, wg sync.WaitGroup
			start.Add(1)
			for j := range txs {
				wg.Add(1)
				go func() {
					defer wg.Done()
					start.Wait()
					_, errs[j] = rbac.Unassign(ctx, txs[j], ids[j])
					// End at once, so a waiting removal can go on and the
					// connection returns to the pool.
					if errs[j] == nil {
						errs[j] = txs[j].Commit(ctx)
					} else {
						_ = txs[j].Rollback(ctx)
					}
				}()
			}
			start.Done()
			wg.Wait()
			var ok, refused int
			for _, err := range errs {
				switch {
				case err == nil:
					ok++
				case errors.Is(err, rbac.ErrLastOrgAdmin):
					refused++
				default:
					t.Errorf("round %d: Unassign = %v (deadlock or other failure)", i, err)
				}
			}
			if ok != 1 || refused != 1 {
				t.Errorf("round %d: %d removed and %d refused, want 1 and 1", i, ok, refused)
			}
			if n := activeRootAdmins(t, pool, s); n != 1 {
				t.Errorf("round %d: active Org Admins at the root = %d, want 1", i, n)
			}
		}
	})

	t.Run("AC-06/with three Org Admins, two removals at once both go through", func(t *testing.T) {
		s := newStored(t, pool)
		ann, bee := orgAdmins(t, pool, s)
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			// A third person holding Org Admin at the root.
			var third string
			if err := tx.QueryRow(ctx, `
				INSERT INTO persons (staff_id, name, track_id, rank_id)
				SELECT 'N003', 'Cee', track_id, rank_id FROM persons WHERE id = $1
				RETURNING id::text`, s.ann.ID).Scan(&third); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				"INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, true)", third, s.ward.ID); err != nil {
				return err
			}
			_, err := rbac.Assign(ctx, tx, third, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
			return err
		})
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if _, err := rbac.Unassign(ctx, first, ann.ID); err != nil {
			t.Fatal(err)
		}
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		go func() { _, err := rbac.Unassign(ctx, second, bee.ID); done <- err }()
		testdb.WaitUntilBlockedBy(t, pool, secondPID, firstPID, done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Errorf("second Unassign = %v, want nil", err)
		}
		if err := second.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if n := activeRootAdmins(t, pool, s); n != 1 {
			t.Errorf("active Org Admins at the root = %d, want 1", n)
		}
	})
}

func TestAC58RolesAndAssignmentsOfAnotherOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newStored(t, pool), newStored(t, pool)
	aOnly := func() rbac.Assignment {
		var x rbac.Assignment
		testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
			var err error
			x, err = rbac.Assign(ctx, tx, a.ann.ID, a.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
			return err
		})
		return x
	}()
	bAnn, _ := orgAdmins(t, pool, b)
	var bRole rbac.Role
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		var err error
		bRole, err = rbac.CreateRole(ctx, tx, "Shared name", []rbac.Permission{rbac.ManageRoles})
		return err
	})

	t.Run("AC-58/ListRoles does not show another organisation's custom roles", func(t *testing.T) {
		testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
			roles, err := rbac.ListRoles(ctx, tx)
			if err != nil {
				return err
			}
			for _, r := range roles {
				if r.Ref == bRole.Ref || r.Name == bRole.Name {
					t.Errorf("ListRoles in A shows B's role %+v", r)
				}
			}
			if len(roles) != len(rbac.BuiltinRoles) {
				t.Errorf("ListRoles in A = %+v, want only the built-in roles", roles)
			}
			return nil
		})
	})

	t.Run("AC-58/a name another organisation's role has is free here", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, a.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.CreateRole(ctx, tx, "Shared name", []rbac.Permission{rbac.ViewRoster})
			return err
		})
		if err != nil {
			t.Errorf("CreateRole = %v, want nil", err)
		}
	})

	t.Run("AC-58/another organisation's Org Admins do not count toward this one's", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, a.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Unassign(ctx, tx, aOnly.ID)
			return err
		})
		if !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign A's only Org Admin = %v, want ErrLastOrgAdmin", err)
		}
	})

	t.Run("AC-58/removing another organisation's Org Admin reads as missing and changes nothing", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, a.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Unassign(ctx, tx, bAnn.ID)
			return err
		})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Unassign B's assignment from A = %v, want db.ErrNotFound", err)
		}
		testdb.NoDatabaseError(t, err)
		if n := activeRootAdmins(t, pool, b); n != 2 {
			t.Errorf("B's active Org Admins at the root = %d, want 2", n)
		}
	})

	t.Run("AC-58/another organisation's Org Admin has no grants here", func(t *testing.T) {
		testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
			g, err := rbac.GrantsOf(ctx, tx, b.ann.ID)
			if err != nil {
				return err
			}
			if len(g) != 0 {
				t.Errorf("GrantsOf B's Org Admin in A = %+v, want none", g)
			}
			return nil
		})
	})

	t.Run("AC-58/a transaction no organisation scopes creates no role", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = rbac.CreateRole(ctx, tx, "Nowhere", []rbac.Permission{rbac.ViewRoster})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("CreateRole unscoped = %v, want db.ErrNotFound", err)
		}
		testdb.NoDatabaseError(t, err)
		roles, err := rbac.ListRoles(ctx, tx)
		if err != nil || len(roles) != len(rbac.BuiltinRoles) {
			t.Errorf("ListRoles unscoped = %+v, %v; want only the built-in roles", roles, err)
		}
	})
}
