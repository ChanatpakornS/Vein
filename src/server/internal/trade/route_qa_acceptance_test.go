package trade_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// QA acceptance tests for VEIN-083 (AC-33, AC-34) on PostgreSQL: only an
// assignment whose role holds trade.approve counts, another organisation's
// approvers and Org Admins never decide, and an inactive Org Admin is no
// fallback.
func TestAC33AC34QARoutingReadsOnlyThisOrgsActiveApprovers(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t) // a second organisation with the same shape

	approvers := func(t *testing.T, fx fixture, unit org.Unit, exclude ...string) []string {
		t.Helper()
		var got []string
		fx.in(t, func(ctx context.Context, tx pgx.Tx) error {
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			got, err = trade.Approvers(ctx, tx, tree, unit.ID, exclude...)
			return err
		})
		return got
	}
	newPerson := func(t *testing.T, ctx context.Context, tx pgx.Tx, staffID, name string, home org.Unit) people.Person {
		t.Helper()
		p, err := people.Create(ctx, tx, people.NewPerson{StaffID: staffID, Name: name, TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[0].ID, HomeUnitID: home.ID})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	// Roles that do not hold trade.approve, at Ward 3A, which has no
	// approver: Staff, Roster Manager, Rule Override and a custom role
	// without trade.approve.
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for i, b := range []rbac.BuiltinRole{rbac.Staff, rbac.RosterManager, rbac.RuleOverride} {
			p := newPerson(t, ctx, tx, "X000"+string(rune('1'+i)), "Not an approver "+string(b), f.ward3a)
			if _, err := rbac.Assign(ctx, tx, p.ID, f.ward3a.ID, rbac.RoleRef{Builtin: b}); err != nil {
				return err
			}
		}
		role, err := rbac.CreateRole(ctx, tx, "Scheduler", []rbac.Permission{rbac.ManageRoster, rbac.ViewRoster})
		if err != nil {
			return err
		}
		p := newPerson(t, ctx, tx, "X0009", "Scheduler", f.ward3a)
		_, err = rbac.Assign(ctx, tx, p.ID, f.ward3a.ID, role.Ref)
		return err
	})

	t.Run("AC-33/a role without trade.approve makes no approver, so it falls to the Org Admins", func(t *testing.T) {
		if got := approvers(t, f, f.ward3a); !slices.Equal(got, []string{f.oli.ID}) {
			t.Errorf("Ward 3A's approvers = %v, want only Oli %v", got, f.oli.ID)
		}
	})

	t.Run("AC-33/HoldersOf lists only this org's assignments that hold the permission", func(t *testing.T) {
		var got []rbac.Holder
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			got, err = rbac.HoldersOf(ctx, tx, rbac.ApproveTrade)
			return err
		})
		want := map[rbac.Holder]bool{
			{PersonID: f.pat.ID, UnitID: f.ward.ID}:                        true,
			{PersonID: f.sam.ID, UnitID: f.surgery.ID}:                     true,
			{PersonID: f.oli.ID, UnitID: f.org.RootUnitID, OrgAdmin: true}: true,
		}
		if len(got) != len(want) {
			t.Fatalf("HoldersOf(trade.approve) = %+v, want exactly %+v", got, want)
		}
		for _, h := range got {
			if !want[h] {
				t.Errorf("HoldersOf(trade.approve) holds %+v, which is not this org's approver", h)
			}
		}
	})

	t.Run("AC-33/another organisation's approvers never decide", func(t *testing.T) {
		for _, c := range []struct {
			name string
			unit org.Unit
			want []string
		}{
			{"Ward 5A", f.ward, []string{f.pat.ID}},
			{"Ward 5B", f.ward5b, []string{f.sam.ID}},
		} {
			if got := approvers(t, f, c.unit); !slices.Equal(got, c.want) {
				t.Errorf("%s's approvers = %v, want %v", c.name, got, c.want)
			}
		}
		if got := approvers(t, other, other.ward); !slices.Equal(got, []string{other.pat.ID}) {
			t.Errorf("the other org's Ward 5A approvers = %v, want its own Pat", got)
		}
	})

	t.Run("AC-34/another organisation's Org Admins are never the fallback", func(t *testing.T) {
		got := approvers(t, f, f.ward, f.pat.ID, f.sam.ID)
		if !slices.Equal(got, []string{f.oli.ID}) {
			t.Errorf("Ward 5A's approvers without Pat and Sam = %v, want only this org's Oli %v", got, f.oli.ID)
		}
	})

	t.Run("AC-34/the holder and the picked requester at one level are both left out", func(t *testing.T) {
		// A second approver at Surgery: with Pat (holder) and Sam
		// (requester) left out, the Surgery level still has Sid.
		var sid people.Person
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			sid = newPerson(t, ctx, tx, "P0009", "Sid", f.surgery)
			_, err := rbac.Assign(ctx, tx, sid.ID, f.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
			return err
		})
		if got := approvers(t, f, f.ward, f.pat.ID, f.sam.ID); !slices.Equal(got, []string{sid.ID}) {
			t.Errorf("Ward 5A's approvers without Pat and Sam = %v, want Sid %v", got, sid.ID)
		}
		if got := approvers(t, f, f.ward5b, f.sam.ID); !slices.Equal(got, []string{sid.ID}) {
			t.Errorf("Ward 5B's approvers without Sam = %v, want Sid %v", got, sid.ID)
		}
	})

	t.Run("AC-34/an inactive Org Admin is not the fallback", func(t *testing.T) {
		var ola people.Person
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			ola = newPerson(t, ctx, tx, "A0009", "Ola", org.Unit{ID: f.org.RootUnitID})
			if _, err := rbac.Assign(ctx, tx, ola.ID, f.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
				return err
			}
			_, err := people.SetActive(ctx, tx, f.oli.ID, false)
			return err
		})
		if got := approvers(t, f, f.ward3a); !slices.Equal(got, []string{ola.ID}) {
			t.Errorf("Ward 3A's approvers with Oli deactivated = %v, want only Ola %v", got, ola.ID)
		}
	})
}
