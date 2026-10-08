package rbac_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// The catalogue and the five built-in roles exactly as the plan (Task 8)
// lists them: no permission more, none less.
func TestAC06CatalogueAndBuiltinRolesAreExact(t *testing.T) {
	t.Run("AC-06/the permission catalogue", func(t *testing.T) {
		want := []rbac.Permission{
			"roster.view", "trade.participate", "trade.approve", "vacancy.post", "shift.reassign",
			"rule.override", "roster.manage", "audit.view", "org.manage", "people.manage", "roles.manage",
		}
		if !slices.Equal(rbac.Permissions, want) {
			t.Errorf("Permissions = %v, want %v", rbac.Permissions, want)
		}
	})
	t.Run("AC-06/the five built-in roles, in order", func(t *testing.T) {
		want := []rbac.BuiltinRole{"staff", "approver", "rule_override", "roster_manager", "org_admin"}
		if !slices.Equal(rbac.BuiltinRoles, want) {
			t.Errorf("BuiltinRoles = %v, want %v", rbac.BuiltinRoles, want)
		}
	})
	exact := map[rbac.BuiltinRole][]rbac.Permission{
		rbac.Staff:         {"roster.view", "trade.participate"},
		rbac.Approver:      {"roster.view", "trade.approve", "vacancy.post", "shift.reassign", "audit.view"},
		rbac.RuleOverride:  {"rule.override"},
		rbac.RosterManager: {"roster.view", "roster.manage"},
		rbac.OrgAdmin:      slices.Clone(rbac.Permissions),
	}
	for _, r := range rbac.BuiltinRoles {
		t.Run("AC-06/"+string(r)+" holds exactly the plan's permissions", func(t *testing.T) {
			got := slices.Clone(r.Permissions())
			want := slices.Clone(exact[r])
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s.Permissions() = %v, want %v", r, got, want)
			}
		})
	}
	t.Run("AC-06/a built-in role cannot be edited through what Permissions returns", func(t *testing.T) {
		p := rbac.Staff.Permissions()
		p[0] = rbac.ManageRoles
		q := rbac.OrgAdmin.Permissions()
		q[0] = rbac.ManageRoles
		if slices.Contains(rbac.Staff.Permissions(), rbac.ManageRoles) {
			t.Error("changing the returned slice changed Staff")
		}
		if !slices.Equal(rbac.OrgAdmin.Permissions(), rbac.Permissions) {
			t.Error("changing the returned slice changed Org Admin")
		}
	})
	t.Run("AC-06/a name that is not a built-in role has no permissions", func(t *testing.T) {
		for _, r := range []rbac.BuiltinRole{"", "owner", "Staff", "org-admin"} {
			if r.Valid() || r.Permissions() != nil {
				t.Errorf("%q: Valid = %v, Permissions = %v; want false, nil", r, r.Valid(), r.Permissions())
			}
		}
	})
}

// No escalation where the permissions an assigner holds come from grants at
// different units: only what they hold at the target unit counts.
func TestAC06CheckGrantableUsesOnlyWhatIsHeldAtTheUnit(t *testing.T) {
	tr := tree(t)
	tests := []struct {
		name  string
		g     rbac.Grants
		unit  string
		perms []rbac.Permission
		want  error
	}{
		{"AC-06/roles.manage at Surgery and approve at Medicine do not add up in Ward 5A",
			rbac.Grants{
				{UnitID: "surgery", Permissions: []rbac.Permission{rbac.ManageRoles}},
				{UnitID: "medicine", Permissions: rbac.Approver.Permissions()},
			}, "5a", rbac.Approver.Permissions(), rbac.ErrEscalation},
		{"AC-06/roles.manage at the root and Approver at Surgery add up in Ward 5A",
			rbac.Grants{
				{UnitID: "hospital", Permissions: []rbac.Permission{rbac.ManageRoles}},
				{UnitID: "surgery", Permissions: rbac.Approver.Permissions()},
			}, "5a", rbac.Approver.Permissions(), nil},
		{"AC-06/the same grants do not give Approver at Medicine",
			rbac.Grants{
				{UnitID: "hospital", Permissions: []rbac.Permission{rbac.ManageRoles}},
				{UnitID: "surgery", Permissions: rbac.Approver.Permissions()},
			}, "medicine", rbac.Approver.Permissions(), rbac.ErrEscalation},
		{"AC-06/a sibling's grant gives nothing in Ward 5B",
			rbac.Grants{{UnitID: "5a", Permissions: rbac.OrgAdmin.Permissions()}},
			"5b", rbac.Staff.Permissions(), rbac.ErrEscalation},
		{"AC-06/no grants give nothing", nil, "5a", rbac.Staff.Permissions(), rbac.ErrEscalation},
		{"AC-06/one permission missing of many is refused",
			rbac.Grants{{UnitID: "hospital", Permissions: []rbac.Permission{rbac.ManageRoles, rbac.ViewRoster}}},
			"5a", rbac.Staff.Permissions(), rbac.ErrEscalation},
		{"AC-06/roles.manage at Ward 5A may give its own permissions there",
			rbac.Grants{{UnitID: "5a", Permissions: []rbac.Permission{rbac.ManageRoles, rbac.ViewRoster, rbac.Trade}}},
			"5a", rbac.Staff.Permissions(), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.g.CheckGrantable(tr, tc.unit, tc.perms); !errors.Is(err, tc.want) {
				t.Errorf("CheckGrantable = %v, want %v", err, tc.want)
			}
		})
	}
	t.Run("AC-58/a unit the tree does not hold is an error, not a refusal", func(t *testing.T) {
		g := rbac.Grants{{UnitID: "hospital", Permissions: rbac.OrgAdmin.Permissions()}}
		if err := g.CheckGrantable(tr, "other-org-unit", rbac.Staff.Permissions()); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("CheckGrantable on an unknown unit = %v, want org.ErrUnknownUnit", err)
		}
	})
	t.Run("AC-58/a grant at another organisation's unit covers nothing here", func(t *testing.T) {
		g := rbac.Grants{{UnitID: "other-org-root", Permissions: rbac.OrgAdmin.Permissions()}}
		held, err := g.At(tr, "5a")
		if err != nil || len(held) != 0 {
			t.Errorf("At(5a) = %v, %v; want nothing", held, err)
		}
	})
}
