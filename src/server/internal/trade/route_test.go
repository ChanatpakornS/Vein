package trade_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-33 and AC-34: a decision goes to the approvers at the shift's unit,
// or at the nearest unit above it with an approver who may decide, and to
// the Org Admins when there is none.
func TestAC33AC34ADecisionGoesToTheNearestApprovers(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital"}, {ID: "surgery", ParentID: "hospital", Boundary: true},
		{ID: "ward5a", ParentID: "surgery"}, {ID: "ward5b", ParentID: "surgery"}, {ID: "team", ParentID: "ward5b"},
		{ID: "medicine", ParentID: "hospital", Boundary: true}, {ID: "ward3a", ParentID: "medicine"},
	})
	if err != nil {
		t.Fatal(err)
	}
	holders := []rbac.Holder{
		{PersonID: "pat", UnitID: "ward5a"},
		{PersonID: "sam", UnitID: "surgery"}, {PersonID: "sue", UnitID: "surgery"},
		{PersonID: "oli", UnitID: "hospital", OrgAdmin: true},
		{PersonID: "ola", UnitID: "ward5b", OrgAdmin: true}, // an Org Admin of 5B alone
		{PersonID: "ann", UnitID: "medicine", OrgAdmin: true},
	}
	for _, c := range []struct {
		name    string
		unit    string
		exclude []string
		want    []string
	}{
		{"AC-33/the approvers at the shift's unit decide", "ward5a", nil, []string{"pat"}},
		{"AC-33/a unit without one goes to the nearest unit above with one", "team", nil, []string{"sam", "sue"}},
		{"AC-33/an Org Admin assignment makes no level", "ward5b", nil, []string{"sam", "sue"}},
		{"AC-34/the holder or picked requester cannot decide, so it goes up", "ward5a", []string{"PAT"}, []string{"sam", "sue"}},
		{"AC-34/a level with someone left keeps it", "ward5b", []string{"sam"}, []string{"sue"}},
		{"AC-34/with no approver left at any level, it goes to the Org Admins over the unit", "team",
			[]string{"sam", "sue"}, []string{"ola", "oli"}},
		{"AC-34/an Org Admin who is a party cannot decide either", "ward3a", []string{"ann"}, []string{"oli"}},
		{"AC-34/with no one left at all, no one decides", "ward3a", []string{"ann", "oli"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := trade.Route(tree, holders, c.unit, c.exclude...)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("Route = %v, %v; want %v", got, err, c.want)
			}
		})
	}
	t.Run("AC-34/an Org Admin assignment at a unit the tree does not hold covers nothing", func(t *testing.T) {
		// Such as a unit made after the tree was read.
		stale := append(slices.Clone(holders), rbac.Holder{PersonID: "gil", UnitID: "newward", OrgAdmin: true})
		got, err := trade.Route(tree, stale, "ward3a", "ann")
		if err != nil || !slices.Equal(got, []string{"oli"}) {
			t.Errorf("Route = %v, %v; want [oli]", got, err)
		}
	})
	t.Run("AC-33/an unknown unit is an error", func(t *testing.T) {
		if _, err := trade.Route(tree, holders, "nowhere"); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("Route = %v, want ErrUnknownUnit", err)
		}
	})
}

// AC-33 and AC-34 on PostgreSQL: the approvers are read from the role
// assignments, built-in and custom, of active people.
func TestAC33ApproversAreReadFromTheRoleAssignments(t *testing.T) {
	f := newFixture(t)
	approvers := func(t *testing.T, unit org.Unit, exclude ...string) []string {
		t.Helper()
		var got []string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			got, err = trade.Approvers(ctx, tx, tree, unit.ID, exclude...)
			return err
		})
		return got
	}
	if got := approvers(t, f.ward); !slices.Equal(got, []string{f.pat.ID}) {
		t.Errorf("AC-33: Ward 5A's approvers = %v, want Pat", got)
	}
	if got := approvers(t, f.ward5b); !slices.Equal(got, []string{f.sam.ID}) {
		t.Errorf("AC-33: Ward 5B's approvers = %v, want Sam, at Surgery", got)
	}
	if got := approvers(t, f.ward3a); !slices.Equal(got, []string{f.oli.ID}) {
		t.Errorf("AC-34: Ward 3A's approvers = %v, want Oli, the Org Admin", got)
	}
	if got := approvers(t, f.ward, f.pat.ID); !slices.Equal(got, []string{f.sam.ID}) {
		t.Errorf("AC-34: Ward 5A's approvers without Pat = %v, want Sam", got)
	}
	var ward3aLead people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		role, err := rbac.CreateRole(ctx, tx, "Ward lead", []rbac.Permission{rbac.ApproveTrade})
		if err != nil {
			return err
		}
		if ward3aLead, err = people.Create(ctx, tx, people.NewPerson{StaffID: "L0001", Name: "Lee", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[1].ID, HomeUnitID: f.ward3a.ID}); err != nil {
			return err
		}
		if _, err := rbac.Assign(ctx, tx, ward3aLead.ID, f.ward3a.ID, role.Ref); err != nil {
			return err
		}
		_, err = people.SetActive(ctx, tx, f.pat.ID, false)
		return err
	})
	if got := approvers(t, f.ward3a); !slices.Equal(got, []string{ward3aLead.ID}) {
		t.Errorf("AC-33: Ward 3A's approvers = %v, want Lee, through a custom role", got)
	}
	if got := approvers(t, f.ward); !slices.Equal(got, []string{f.sam.ID}) {
		t.Errorf("AC-33: Ward 5A's approvers with Pat deactivated = %v, want Sam", got)
	}
}
