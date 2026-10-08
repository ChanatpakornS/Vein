package rbac_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// tree is Hospital → Surgery → Ward 5A, Ward 5B, and Hospital → Medicine.
func tree(t *testing.T) *org.Tree {
	t.Helper()
	tr, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital", Boundary: true},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestAC06BuiltinRoles(t *testing.T) {
	tests := []struct {
		role rbac.BuiltinRole
		has  []rbac.Permission
		lack []rbac.Permission
	}{
		{rbac.Staff, []rbac.Permission{rbac.ViewRoster, rbac.Trade}, []rbac.Permission{rbac.ApproveTrade, rbac.ManageRoles}},
		{rbac.Approver, []rbac.Permission{rbac.ApproveTrade, rbac.PostVacancy, rbac.ReassignShift, rbac.ViewAudit}, []rbac.Permission{rbac.OverrideRule, rbac.ManageRoles}},
		{rbac.RuleOverride, []rbac.Permission{rbac.OverrideRule}, []rbac.Permission{rbac.ApproveTrade}},
		{rbac.RosterManager, []rbac.Permission{rbac.ManageRoster, rbac.ViewRoster}, []rbac.Permission{rbac.ApproveTrade}},
		{rbac.OrgAdmin, rbac.Permissions, nil},
	}
	for _, tc := range tests {
		t.Run("AC-06/"+string(tc.role), func(t *testing.T) {
			got := tc.role.Permissions()
			for _, p := range tc.has {
				if !slices.Contains(got, p) {
					t.Errorf("%s lacks %s", tc.role, p)
				}
			}
			for _, p := range tc.lack {
				if slices.Contains(got, p) {
					t.Errorf("%s has %s", tc.role, p)
				}
			}
		})
	}
	if len(rbac.BuiltinRoles) != 5 {
		t.Errorf("BuiltinRoles = %v, want the five of AC-06", rbac.BuiltinRoles)
	}
}

func TestAC06AGrantAppliesToTheUnitAndItsWholeSubtree(t *testing.T) {
	tr := tree(t)
	g := rbac.Grants{{UnitID: "surgery", Permissions: rbac.Approver.Permissions()}}
	tests := []struct {
		unit string
		want bool
	}{
		{"surgery", true},
		{"5a", true},
		{"5b", true},
		{"hospital", false}, // above the assignment
		{"medicine", false}, // another branch
	}
	for _, tc := range tests {
		t.Run("AC-06/approver at surgery, at "+tc.unit, func(t *testing.T) {
			got, err := g.Allows(tr, rbac.ApproveTrade, tc.unit)
			if err != nil || got != tc.want {
				t.Errorf("Allows(approve, %s) = %v, %v; want %v", tc.unit, got, err, tc.want)
			}
		})
	}
	t.Run("AC-58/a unit the tree does not hold is an error, not a refusal", func(t *testing.T) {
		if _, err := g.Allows(tr, rbac.ApproveTrade, "other-org-unit"); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("Allows on an unknown unit = %v, want org.ErrUnknownUnit", err)
		}
	})
	t.Run("AC-06/grants add up across assignments", func(t *testing.T) {
		g := rbac.Grants{
			{UnitID: "5a", Permissions: rbac.Staff.Permissions()},
			{UnitID: "hospital", Permissions: rbac.RuleOverride.Permissions()},
		}
		got, err := g.At(tr, "5a")
		want := []rbac.Permission{rbac.ViewRoster, rbac.Trade, rbac.OverrideRule}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("At(5a) = %v, %v; want %v", got, err, want)
		}
	})
}

func TestCheckGrantableRefusesEscalation(t *testing.T) {
	tr := tree(t)
	// A custom "ward admin" at Surgery may manage roles but cannot approve.
	wardAdmin := rbac.Grants{{UnitID: "surgery", Permissions: []rbac.Permission{rbac.ManageRoles, rbac.ViewRoster, rbac.Trade}}}
	tests := []struct {
		name  string
		g     rbac.Grants
		unit  string
		perms []rbac.Permission
		want  error
	}{
		{"AC-06/may give Staff inside its subtree", wardAdmin, "5a", rbac.Staff.Permissions(), nil},
		{"AC-06/may not give Approver, which it does not hold", wardAdmin, "5a", rbac.Approver.Permissions(), rbac.ErrEscalation},
		{"AC-06/may not give anything above its subtree", wardAdmin, "hospital", rbac.Staff.Permissions(), rbac.ErrEscalation},
		{"AC-06/without roles.manage gives nothing", rbac.Grants{{UnitID: "hospital", Permissions: rbac.Approver.Permissions()}}, "5a", rbac.RuleOverride.Permissions(), rbac.ErrEscalation},
		{"AC-06/Org Admin at the root may give any role anywhere", rbac.Grants{{UnitID: "hospital", Permissions: rbac.OrgAdmin.Permissions()}}, "5b", rbac.OrgAdmin.Permissions(), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.g.CheckGrantable(tr, tc.unit, tc.perms); !errors.Is(err, tc.want) {
				t.Errorf("CheckGrantable = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCheckCoversRefusesActingAsSomeoneWhoHoldsMore(t *testing.T) {
	tr := tree(t)
	// A "people admin" at Surgery who holds what Staff holds, and no
	// roles.manage.
	peopleAdmin := rbac.Grants{{UnitID: "surgery", Permissions: []rbac.Permission{rbac.ManagePeople, rbac.ViewRoster, rbac.Trade}}}
	tests := []struct {
		name  string
		g     rbac.Grants
		other rbac.Grants
		want  error
	}{
		{"AC-06/covers someone with no role", peopleAdmin, nil, nil},
		{"AC-06/covers Staff inside its subtree", peopleAdmin, rbac.Grants{{UnitID: "5a", Permissions: rbac.Staff.Permissions()}}, nil},
		{"AC-06/does not cover Staff above its subtree", peopleAdmin, rbac.Grants{{UnitID: "hospital", Permissions: rbac.Staff.Permissions()}}, rbac.ErrEscalation},
		{"AC-06/does not cover an Org Admin", peopleAdmin, rbac.Grants{{UnitID: "5a", Permissions: rbac.OrgAdmin.Permissions()}}, rbac.ErrEscalation},
		{"AC-06/does not cover one grant of several it lacks", peopleAdmin, rbac.Grants{
			{UnitID: "5a", Permissions: rbac.Staff.Permissions()}, {UnitID: "5a", Permissions: rbac.Approver.Permissions()},
		}, rbac.ErrEscalation},
		{"AC-06/Org Admin at the root covers anyone", rbac.Grants{{UnitID: "hospital", Permissions: rbac.OrgAdmin.Permissions()}},
			rbac.Grants{{UnitID: "hospital", Permissions: rbac.OrgAdmin.Permissions()}}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.g.CheckCovers(tr, tc.other); !errors.Is(err, tc.want) {
				t.Errorf("CheckCovers = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestKnownAndValid(t *testing.T) {
	if !rbac.Known(rbac.ManageRoles) || rbac.Known("roles.everything") {
		t.Error("Known does not match the catalogue")
	}
	if !rbac.OrgAdmin.Valid() || rbac.BuiltinRole("owner").Valid() {
		t.Error("Valid does not match the built-in roles")
	}
}
