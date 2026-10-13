package org_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func some[T any](v T) *T { return &v }

// AC-01: a rename and a move sent together are one change, so the sibling
// name rule sees only where the unit ends up.
func TestAC01UpdateUnitRenamesAndMovesInOneStep(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		ward := addUnit(t, tx, surgery.ID, "Ward 5A")
		x := addUnit(t, tx, ward.ID, "X")
		addUnit(t, tx, ward.ID, "Y")

		got, err := org.UpdateUnit(ctx, tx, x.ID, org.UnitChange{Name: some(" Y "), ParentID: some(surgery.ID), Boundary: some(true)})
		if err != nil {
			t.Fatalf("UpdateUnit: %v", err)
		}
		want := org.Unit{ID: x.ID, ParentID: surgery.ID, Name: "Y", Boundary: true}
		if got != want {
			t.Errorf("UpdateUnit = %+v, want %+v", got, want)
		}
		return nil
	})
}

func TestUpdateUnitWithNothingSetReturnsTheUnit(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		got, err := org.UpdateUnit(context.Background(), tx, surgery.ID, org.UnitChange{})
		if err != nil || got != surgery {
			t.Errorf("UpdateUnit = %+v, %v, want %+v", got, err, surgery)
		}
		return nil
	})
}

func TestAC01UpdateUnitRefusals(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital A")
	other := createOrg(t, pool, "Hospital B")
	ctx := context.Background()
	var surgery, ward org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, o.RootUnitID, "Surgery")
		ward = addUnit(t, tx, surgery.ID, "Ward 5A")
		addUnit(t, tx, o.RootUnitID, "Medicine")
		return nil
	})
	tests := []struct {
		name string
		id   string
		ch   org.UnitChange
		want error
	}{
		{"AC-01/the root cannot move", o.RootUnitID, org.UnitChange{ParentID: some(ward.ID)}, org.ErrMoveRoot},
		{"AC-01/no move under the unit's own subtree", surgery.ID, org.UnitChange{Name: some("Surgical"), ParentID: some(ward.ID)}, org.ErrCycle},
		{"AC-01/siblings differ in name", surgery.ID, org.UnitChange{Name: some("Medicine")}, org.ErrDuplicateName},
		{"AC-01/a move cannot duplicate a name", ward.ID, org.UnitChange{Name: some("Medicine"), ParentID: some(o.RootUnitID)}, org.ErrDuplicateName},
		{"AC-01/a name needs a visible character", ward.ID, org.UnitChange{Name: some(" ")}, org.ErrEmptyName},
		{"AC-02/the root stays a boundary", o.RootUnitID, org.UnitChange{Boundary: some(false)}, org.ErrRootBoundary},
		{"an unknown unit", testdb.NewID(t, pool), org.UnitChange{Name: some("X")}, db.ErrNotFound},
		{"an unknown new parent", ward.ID, org.UnitChange{ParentID: some(testdb.NewID(t, pool))}, db.ErrNotFound},
		{"a new parent that is not an ID", ward.ID, org.UnitChange{ParentID: some("not-a-uuid")}, db.ErrNotFound},
		{"AC-58/another organisation's unit", other.RootUnitID, org.UnitChange{Name: some("X")}, db.ErrNotFound},
		{"AC-58/another organisation's parent", ward.ID, org.UnitChange{ParentID: some(other.RootUnitID)}, db.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := org.UpdateUnit(ctx, tx, tt.id, tt.ch)
				if !errors.Is(err, tt.want) {
					t.Errorf("UpdateUnit error = %v, want %v", err, tt.want)
				}
				// The refusal leaves tx usable and the unit unchanged.
				got, err := org.GetUnit(ctx, tx, ward.ID)
				if err != nil || got != ward {
					t.Errorf("Ward 5A = %+v, %v after a refusal, want %+v", got, err, ward)
				}
				return nil
			})
		})
	}
}

// LockOrg is what an edit that reads the tree before it writes takes first.
func TestLockOrgOutsideAnOrganisationFindsNoUnit(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if err := org.LockOrg(context.Background(), tx); err != nil {
			t.Errorf("LockOrg = %v", err)
		}
		return nil
	})
	err := db.InOrg(context.Background(), pool, testdb.NewID(t, pool), func(tx pgx.Tx) error {
		return org.LockOrg(context.Background(), tx)
	})
	if !errors.Is(err, db.ErrNotFound) {
		t.Errorf("LockOrg for an organisation that does not exist = %v, want db.ErrNotFound", err)
	}
}
