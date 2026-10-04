package org_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func addUnit(t *testing.T, tx pgx.Tx, parentID, name string) org.Unit {
	t.Helper()
	u, err := org.AddUnit(context.Background(), tx, parentID, name)
	if err != nil {
		t.Fatalf("AddUnit(%s): %v", name, err)
	}
	return u
}

func TestAC01AddUnitBuildsAnyDepth(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		ward := addUnit(t, tx, surgery.ID, "Ward 5A")
		team := addUnit(t, tx, ward.ID, "Team 5A-1")
		bed := addUnit(t, tx, team.ID, "Bay 1")

		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		if d, _ := tree.Depth(bed.ID); d != 4 {
			t.Errorf("depth of Bay 1 = %d, want 4", d)
		}
		if bed.Boundary {
			t.Error("new unit is a boundary, want not")
		}
		return nil
	})
}

func TestAddUnitErrors(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital A")
	other := createOrg(t, pool, "Hospital B")
	ctx := context.Background()
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		addUnit(t, tx, o.RootUnitID, "Surgery")
		return nil
	})

	tests := []struct {
		name, parent, unit string
		want               error
	}{
		{"empty name", o.RootUnitID, " ", org.ErrEmptyName},
		{"duplicate sibling name", o.RootUnitID, "Surgery", org.ErrDuplicateName},
		{"AC-58/parent in another organisation", other.RootUnitID, "Ward", db.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
				_, err := org.AddUnit(ctx, tx, tt.parent, tt.unit)
				return err
			})
			if !errors.Is(err, tt.want) {
				t.Errorf("AddUnit error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAC01RenameUnit(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()
	var surgery, medicine org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, o.RootUnitID, "Surgery")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		return nil
	})

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if err := org.RenameUnit(ctx, tx, surgery.ID, "General Surgery"); err != nil {
			return err
		}
		got, err := org.GetUnit(ctx, tx, surgery.ID)
		if err != nil {
			return err
		}
		if got.Name != "General Surgery" {
			t.Errorf("name = %q, want General Surgery", got.Name)
		}
		return nil
	})

	err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		return org.RenameUnit(ctx, tx, medicine.ID, "General Surgery")
	})
	if !errors.Is(err, org.ErrDuplicateName) {
		t.Errorf("rename to a sibling's name: error = %v, want ErrDuplicateName", err)
	}
}

func TestAC01MoveUnit(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()
	var surgery, medicine, ward org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, o.RootUnitID, "Surgery")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		ward = addUnit(t, tx, surgery.ID, "Ward 5A")
		return nil
	})

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if err := org.MoveUnit(ctx, tx, ward.ID, medicine.ID); err != nil {
			return err
		}
		got, err := org.GetUnit(ctx, tx, ward.ID)
		if err != nil {
			return err
		}
		if got.ParentID != medicine.ID {
			t.Errorf("parent = %s, want Medicine %s", got.ParentID, medicine.ID)
		}
		return nil
	})

	tests := []struct {
		name, unit, parent string
		want               error
	}{
		{"root", o.RootUnitID, surgery.ID, org.ErrMoveRoot},
		{"under its own descendant", medicine.ID, ward.ID, org.ErrCycle},
		{"unknown parent", ward.ID, "00000000-0000-0000-0000-000000000000", db.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
				return org.MoveUnit(ctx, tx, tt.unit, tt.parent)
			})
			if !errors.Is(err, tt.want) {
				t.Errorf("MoveUnit error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAC02SetBoundary(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		ward := addUnit(t, tx, surgery.ID, "Ward 5A")
		if err := org.SetBoundary(ctx, tx, surgery.ID, true); err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		if got, _ := tree.NearestBoundary(ward.ID); got != surgery.ID {
			t.Errorf("nearest boundary of Ward 5A = %s, want Surgery %s", got, surgery.ID)
		}
		return nil
	})

	err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		return org.SetBoundary(ctx, tx, o.RootUnitID, false)
	})
	if !errors.Is(err, org.ErrRootBoundary) {
		t.Errorf("unset root boundary: error = %v, want ErrRootBoundary", err)
	}
}

// AC-01: AddUnit returns the unit as stored, and sibling names are unique
// under each parent, not across the tree.
func TestAC01AddUnitReturnsTheStoredUnit(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		medicine := addUnit(t, tx, o.RootUnitID, "Medicine")
		t.Run("AC-01/the new unit comes back as stored, under its parent and not a boundary", func(t *testing.T) {
			ward := addUnit(t, tx, surgery.ID, "\u00a0Ward 5A\n")
			want := org.Unit{ID: ward.ID, ParentID: surgery.ID, Name: "Ward 5A"}
			if ward != want {
				t.Errorf("AddUnit = %+v, want %+v", ward, want)
			}
			if got, err := org.GetUnit(ctx, tx, ward.ID); err != nil || got != want {
				t.Errorf("GetUnit = %+v, %v; want %+v", got, err, want)
			}
		})
		t.Run("AC-01/two parents may each have a unit of the same name", func(t *testing.T) {
			if ward := addUnit(t, tx, medicine.ID, "Ward 5A"); ward.ParentID != medicine.ID {
				t.Errorf("AddUnit = %+v, want a unit under Medicine %s", ward, medicine.ID)
			}
		})
		return nil
	})
}

// AC-01: AddUnit and RenameUnit apply the name rules CreateOrg applies, so
// every way a unit gets a name refuses the same names, before the database is
// asked, without quoting them, and stores a name trimmed.
func TestAC01UnitEditsApplyTheNameRules(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	// Each way names a unit and returns it as stored. RenameUnit renames a
	// fresh "Ward 5A".
	ways := map[string]func(t *testing.T, tx pgx.Tx, name string) (org.Unit, error){
		"AddUnit": func(_ *testing.T, tx pgx.Tx, name string) (org.Unit, error) {
			return org.AddUnit(ctx, tx, o.RootUnitID, name)
		},
		"RenameUnit": func(t *testing.T, tx pgx.Tx, name string) (org.Unit, error) {
			ward := addUnit(t, tx, o.RootUnitID, "Ward 5A")
			if err := org.RenameUnit(ctx, tx, ward.ID, name); err != nil {
				if got, getErr := org.GetUnit(ctx, tx, ward.ID); getErr != nil || got.Name != "Ward 5A" {
					t.Errorf("after the refused rename: unit = %+v, %v; want it still named Ward 5A", got, getErr)
				}
				return org.Unit{}, err
			}
			return org.GetUnit(ctx, tx, ward.ID)
		},
	}
	refused := map[string]struct {
		name string
		want error
	}{
		"empty":                          {"", org.ErrEmptyName},
		"ASCII whitespace only":          {" \t\n\r", org.ErrEmptyName},
		"invisible spaces only":          {string(invisibleSpaces), org.ErrEmptyName},
		"a NUL byte":                     {"Ward\x005A", org.ErrInvalidName},
		"invalid UTF-8":                  {"Ward\xff5A", org.ErrInvalidName},
		"one character over the maximum": {strings.Repeat("\u0e01", org.MaxNameLength+1), org.ErrInvalidName},
	}
	accepted := map[string]struct{ name, stored string }{
		"trimmed at both ends":  {"\u200b\u00a0Ward 5B\u3000\n", "Ward 5B"},
		"Thai":                  {"หอผู้ป่วยศัลยกรรม", "หอผู้ป่วยศัลยกรรม"},
		"of the maximum length": {strings.Repeat("\u0e01", org.MaxNameLength), strings.Repeat("\u0e01", org.MaxNameLength)},
	}
	for way, write := range ways {
		for what, tc := range refused {
			t.Run(fmt.Sprintf("AC-01/%s refuses a name that is %s", way, what), func(t *testing.T) {
				err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
					_, err := write(t, tx, tc.name)
					if !errors.Is(err, tc.want) {
						t.Errorf("error = %v, want %v", err, tc.want)
					}
					quoted := strconv.Quote(tc.name)
					if err != nil && strings.TrimSpace(tc.name) != "" &&
						(strings.Contains(err.Error(), tc.name) || strings.Contains(err.Error(), quoted[1:len(quoted)-1])) {
						t.Errorf("error %.80q quotes the name", err)
					}
					// The name was refused before any statement ran, so the
					// transaction is still usable.
					_, err = org.GetUnit(ctx, tx, o.RootUnitID)
					return err
				})
				if err != nil {
					t.Errorf("after the refusal: %v", err)
				}
			})
		}
		for what, tc := range accepted {
			t.Run(fmt.Sprintf("AC-01/%s accepts a name %s", way, what), func(t *testing.T) {
				err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
					u, err := write(t, tx, tc.name)
					if err == nil && u.Name != tc.stored {
						t.Errorf("stored name = %q, want %q", u.Name, tc.stored)
					}
					return err
				})
				if err != nil {
					t.Errorf("error = %v, want none", err)
				}
			})
		}
	}
}

// A malformed ID names no unit. Every unit edit must say so without sending it
// to PostgreSQL, whose cast error would abort the caller's transaction, and
// without quoting it, since it may be any caller's text, of any length.
func TestUnitEditsAnswerAMalformedIDAsNotFound(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	var ward org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		ward = addUnit(t, tx, o.RootUnitID, "Ward 5A")
		return nil
	})
	ids := []string{
		"",
		"not-a-uuid",
		strings.Repeat("x", 10_000),
		strings.ReplaceAll(o.RootUnitID, "-", ""),
		"{" + o.RootUnitID + "}",
		o.RootUnitID + "\n",
		" " + o.RootUnitID,
		o.RootUnitID[:35] + "g",
		"\xff",
	}
	edits := map[string]func(tx pgx.Tx, id string) error{
		"AddUnit under it": func(tx pgx.Tx, id string) error {
			_, err := org.AddUnit(ctx, tx, id, "Bay 1")
			return err
		},
		"RenameUnit":        func(tx pgx.Tx, id string) error { return org.RenameUnit(ctx, tx, id, "Ward 5B") },
		"MoveUnit of it":    func(tx pgx.Tx, id string) error { return org.MoveUnit(ctx, tx, id, o.RootUnitID) },
		"MoveUnit under it": func(tx pgx.Tx, id string) error { return org.MoveUnit(ctx, tx, ward.ID, id) },
		"SetBoundary":       func(tx pgx.Tx, id string) error { return org.SetBoundary(ctx, tx, id, true) },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				for _, id := range ids {
					err := edit(tx, id)
					if !errors.Is(err, db.ErrNotFound) {
						t.Errorf("%.40q: error = %v, want ErrNotFound", id, err)
						continue
					}
					quoted := strconv.Quote(id)
					if msg := err.Error(); id != "" && (strings.Contains(msg, id) || strings.Contains(msg, quoted[1:len(quoted)-1])) {
						t.Errorf("%.40q: error %.80q quotes the ID", id, msg)
					}
				}
				// No statement failed, so the transaction is still usable.
				_, err := org.GetUnit(ctx, tx, ward.ID)
				return err
			})
			if err != nil {
				t.Errorf("after the malformed IDs: %v", err)
			}
		})
	}
}

// IDs are UUIDs, whose hex digits may be written in either case, as GetUnit
// accepts them.
func TestUnitEditsAcceptIDsInEitherCase(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		medicine := addUnit(t, tx, o.RootUnitID, "Medicine")
		ward, err := org.AddUnit(ctx, tx, strings.ToUpper(surgery.ID), "Ward 5A")
		if err != nil {
			return fmt.Errorf("AddUnit: %w", err)
		}
		if err := org.RenameUnit(ctx, tx, strings.ToUpper(ward.ID), "Ward 5B"); err != nil {
			return fmt.Errorf("RenameUnit: %w", err)
		}
		if err := org.SetBoundary(ctx, tx, strings.ToUpper(ward.ID), true); err != nil {
			return fmt.Errorf("SetBoundary: %w", err)
		}
		if err := org.MoveUnit(ctx, tx, strings.ToUpper(ward.ID), strings.ToUpper(medicine.ID)); err != nil {
			return fmt.Errorf("MoveUnit: %w", err)
		}
		got, err := org.GetUnit(ctx, tx, ward.ID)
		if err != nil {
			return err
		}
		if want := (org.Unit{ID: ward.ID, ParentID: medicine.ID, Name: "Ward 5B", Boundary: true}); got != want {
			t.Errorf("unit = %+v, want %+v", got, want)
		}
		return nil
	})
	if err != nil {
		t.Errorf("edits with upper-case IDs: error = %v, want none", err)
	}
}

// AC-58: organisation A can neither change nor detect organisation B's
// units through the unit edits. Each edit naming one of B's units fails
// exactly as it does naming a unit that exists nowhere.
func TestAC58UnitEditsTreatAnotherOrganisationsUnitAsMissing(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")
	var aWard, bWard org.Unit
	testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
		aWard = addUnit(t, tx, a.RootUnitID, "Ward 5A")
		return nil
	})
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		bWard = addUnit(t, tx, b.RootUnitID, "Ward 5A")
		return nil
	})
	aBefore, bBefore := unitsOf(t, pool, a.ID), unitsOf(t, pool, b.ID)

	edits := []struct {
		name string
		run  func(tx pgx.Tx, id string) error
	}{
		{"AC-58/a unit cannot be added under another organisation's unit", func(tx pgx.Tx, id string) error {
			_, err := org.AddUnit(ctx, tx, id, "Bay 1")
			return err
		}},
		{"AC-58/another organisation's unit cannot be renamed", func(tx pgx.Tx, id string) error {
			return org.RenameUnit(ctx, tx, id, "Taken")
		}},
		{"AC-58/another organisation's unit cannot be moved", func(tx pgx.Tx, id string) error {
			return org.MoveUnit(ctx, tx, id, a.RootUnitID)
		}},
		{"AC-58/a unit cannot be moved under another organisation's unit", func(tx pgx.Tx, id string) error {
			return org.MoveUnit(ctx, tx, aWard.ID, id)
		}},
		{"AC-58/another organisation's unit cannot be marked a boundary", func(tx pgx.Tx, id string) error {
			return org.SetBoundary(ctx, tx, id, true)
		}},
		{"AC-58/another organisation's unit cannot be unmarked as a boundary", func(tx pgx.Tx, id string) error {
			return org.SetBoundary(ctx, tx, id, false)
		}},
	}
	for _, e := range edits {
		t.Run(e.name, func(t *testing.T) {
			for _, other := range []string{b.RootUnitID, bWard.ID} {
				nowhere := newOrgID(t, pool) // a fresh UUID no unit has
				// Org A commits after each refusal, so whatever an edit wrote
				// before refusing would be stored and seen below.
				errOther := commitAfter(t, beginInOrg(t, pool, a.ID, pgx.ReadCommitted),
					func(tx pgx.Tx) error { return e.run(tx, other) })
				errNowhere := commitAfter(t, beginInOrg(t, pool, a.ID, pgx.ReadCommitted),
					func(tx pgx.Tx) error { return e.run(tx, nowhere) })
				if !errors.Is(errOther, db.ErrNotFound) || !errors.Is(errNowhere, db.ErrNotFound) {
					t.Errorf("errors = %v and %v, want ErrNotFound for both", errOther, errNowhere)
				}
				if o, n := describeError(errOther, other), describeError(errNowhere, nowhere); o != n {
					t.Errorf("the errors differ beyond the ID\nunit of org B: %s\nunit nowhere:  %s", o, n)
				}
			}
			if after := unitsOf(t, pool, a.ID); !slices.Equal(after, aBefore) {
				t.Errorf("units of org A after the committed edits = %+v, want them unchanged: %+v", after, aBefore)
			}
			if after := unitsOf(t, pool, b.ID); !slices.Equal(after, bBefore) {
				t.Errorf("units of org B after org A's committed edits = %+v, want them unchanged: %+v", after, bBefore)
			}
		})
	}
}

// AC-58: a transaction that no organisation scopes, or one scoped to an
// organisation that does not exist, finds no unit to edit.
func TestAC58UnitEditsOutsideAnOrganisationFindNoUnit(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	var ward org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		ward = addUnit(t, tx, o.RootUnitID, "Ward 5A")
		return nil
	})
	before := unitsOf(t, pool, o.ID)
	ghost := newOrgID(t, pool) // no organisation has this ID

	// Each scope begins a transaction, which the test commits after the
	// refusal, so whatever an edit wrote before refusing would be stored.
	scopes := map[string]func(t *testing.T) pgx.Tx{
		"outside any organisation": func(t *testing.T) pgx.Tx {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			// After a commit this does nothing; nothing in the transaction is kept.
			t.Cleanup(func() { _ = tx.Rollback(ctx) })
			return tx
		},
		"in an organisation that does not exist": func(t *testing.T) pgx.Tx {
			return beginInOrg(t, pool, ghost, pgx.ReadCommitted)
		},
	}
	edits := map[string]func(tx pgx.Tx) error{
		"AddUnit": func(tx pgx.Tx) error {
			_, err := org.AddUnit(ctx, tx, o.RootUnitID, "Bay 1")
			return err
		},
		"RenameUnit":  func(tx pgx.Tx) error { return org.RenameUnit(ctx, tx, ward.ID, "Ward 5B") },
		"MoveUnit":    func(tx pgx.Tx) error { return org.MoveUnit(ctx, tx, ward.ID, o.RootUnitID) },
		"SetBoundary": func(tx pgx.Tx) error { return org.SetBoundary(ctx, tx, ward.ID, true) },
	}
	for scope, begin := range scopes {
		for name, edit := range edits {
			t.Run(fmt.Sprintf("AC-58/%s %s finds no unit", name, scope), func(t *testing.T) {
				if err := commitAfter(t, begin(t), edit); !errors.Is(err, db.ErrNotFound) {
					t.Errorf("error = %v, want ErrNotFound", err)
				}
				if after := unitsOf(t, pool, o.ID); !slices.Equal(after, before) {
					t.Errorf("units after the committed edit = %+v, want them unchanged: %+v", after, before)
				}
			})
		}
	}
}

// AC-01: moves keep one tree: a unit takes its subtree along, the root stays
// put, no unit ends up under itself, and a refused move changes nothing.
func TestAC01MoveUnitKeepsOneTree(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	var surgery, ward, team, bay, medicine, medWard org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, o.RootUnitID, "Surgery")
		ward = addUnit(t, tx, surgery.ID, "Ward 5A")
		team = addUnit(t, tx, ward.ID, "Team 5A-1")
		bay = addUnit(t, tx, team.ID, "Bay 1")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		medWard = addUnit(t, tx, medicine.ID, "Ward 5A")
		return nil
	})
	before := unitsOf(t, pool, o.ID)

	refusals := []struct {
		name, unit, parent string
		want               error
	}{
		{"AC-01/the root cannot move under a unit below it", o.RootUnitID, bay.ID, org.ErrMoveRoot},
		{"AC-01/the root cannot move under itself", o.RootUnitID, o.RootUnitID, org.ErrMoveRoot},
		{"AC-01/a unit cannot move under itself", surgery.ID, surgery.ID, org.ErrCycle},
		{"AC-01/a unit cannot move under its child", surgery.ID, ward.ID, org.ErrCycle},
		{"AC-01/a unit cannot move under a unit three levels below it", surgery.ID, bay.ID, org.ErrCycle},
		{"AC-01/a unit cannot move under a parent that has a unit of its name", medWard.ID, surgery.ID, org.ErrDuplicateName},
		{"AC-01/a unit that does not exist cannot move", newOrgID(t, pool), o.RootUnitID, db.ErrNotFound},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			// Committed after the refusal, so whatever the move wrote before
			// refusing would be stored and seen below.
			err := commitAfter(t, beginInOrg(t, pool, o.ID, pgx.ReadCommitted), func(tx pgx.Tx) error {
				return org.MoveUnit(ctx, tx, tc.unit, tc.parent)
			})
			if !errors.Is(err, tc.want) {
				t.Errorf("MoveUnit error = %v, want %v", err, tc.want)
			}
			if err != nil && strings.Contains(err.Error(), "Ward 5A") {
				t.Errorf("error %q quotes the unit's name", err)
			}
			if after := unitsOf(t, pool, o.ID); !slices.Equal(after, before) {
				t.Errorf("units after the refused move, committed = %+v, want them unchanged: %+v", after, before)
			}
		})
	}

	moves := []struct {
		name, unit, parent string
		depth              map[string]int // the depth of these units afterwards
	}{
		{"AC-01/a unit moves with its subtree", team.ID, medicine.ID,
			map[string]int{team.ID: 2, bay.ID: 3, ward.ID: 2}},
		{"AC-01/a unit moves into a deeper subtree", surgery.ID, medWard.ID,
			map[string]int{surgery.ID: 3, ward.ID: 4, team.ID: 5, bay.ID: 6}},
		{"AC-01/a unit moves up to the root", bay.ID, o.RootUnitID,
			map[string]int{bay.ID: 1, team.ID: 3}},
		{"AC-01/a unit may move under its current parent", ward.ID, surgery.ID,
			map[string]int{ward.ID: 2, bay.ID: 4}},
	}
	for _, tc := range moves {
		t.Run(tc.name, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				if err := org.MoveUnit(ctx, tx, tc.unit, tc.parent); err != nil {
					return err
				}
				tree, err := org.LoadTree(ctx, tx)
				if err != nil {
					return err
				}
				if u, _ := tree.Unit(tc.unit); u.ParentID != tc.parent {
					t.Errorf("parent of %s = %s, want %s", tc.unit, u.ParentID, tc.parent)
				}
				for id, want := range tc.depth {
					if d, err := tree.Depth(id); err != nil || d != want {
						t.Errorf("depth of %s = %d, %v; want %d", id, d, err, want)
					}
				}
				return nil
			})
			if err != nil {
				t.Errorf("MoveUnit error = %v, want none", err)
			}
		})
	}
}

// AC-02: a unit can be marked a trading boundary and unmarked again; members
// below it then use the nearest boundary at or above their unit. The root is
// always one.
func TestAC02MarkAndUnmarkBoundaries(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		ward := addUnit(t, tx, surgery.ID, "Ward 5A")
		team := addUnit(t, tx, ward.ID, "Team 5A-1")
		steps := []struct {
			name, unit string
			boundary   bool
			nearest    string // the nearest boundary of Team 5A-1 afterwards
		}{
			{"AC-02/marking a unit makes it the boundary below it", surgery.ID, true, surgery.ID},
			{"AC-02/marking a unit below a boundary makes it the nearer one", ward.ID, true, ward.ID},
			{"AC-02/unmarking a unit hands over to the boundary above it", ward.ID, false, surgery.ID},
			{"AC-02/unmarking the last boundary below the root hands over to the root", surgery.ID, false, o.RootUnitID},
			{"AC-02/marking the root again is allowed", o.RootUnitID, true, o.RootUnitID},
		}
		for _, s := range steps {
			t.Run(s.name, func(t *testing.T) {
				if err := org.SetBoundary(ctx, tx, s.unit, s.boundary); err != nil {
					t.Fatalf("SetBoundary: %v", err)
				}
				if u, err := org.GetUnit(ctx, tx, s.unit); err != nil || u.Boundary != s.boundary {
					t.Errorf("unit = %+v, %v; want boundary %v", u, err, s.boundary)
				}
				tree, err := org.LoadTree(ctx, tx)
				if err != nil {
					t.Fatal(err)
				}
				if got, err := tree.NearestBoundary(team.ID); err != nil || got != s.nearest {
					t.Errorf("nearest boundary of Team 5A-1 = %s, %v; want %s", got, err, s.nearest)
				}
			})
		}
		return nil
	})

	t.Run("AC-02/the root's boundary cannot be unset", func(t *testing.T) {
		// Committed after the refusal, so whatever the edit wrote before
		// refusing would be stored and seen below.
		err := commitAfter(t, beginInOrg(t, pool, o.ID, pgx.ReadCommitted), func(tx pgx.Tx) error {
			return org.SetBoundary(ctx, tx, o.RootUnitID, false)
		})
		if !errors.Is(err, org.ErrRootBoundary) {
			t.Errorf("error = %v, want ErrRootBoundary", err)
		}
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			root, err := org.GetUnit(ctx, tx, o.RootUnitID)
			if err == nil && !root.Boundary {
				t.Errorf("root = %+v, want still a boundary", root)
			}
			return err
		})
	})
	t.Run("AC-02/a unit that does not exist cannot be marked", func(t *testing.T) {
		err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			return org.SetBoundary(ctx, tx, newOrgID(t, pool), true)
		})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("error = %v, want ErrNotFound", err)
		}
	})
}

// AC-01: two moves that are each fine alone can together form a cycle:
// Surgery under Medicine, and Medicine under Ward 5A, which is below Surgery.
// They cannot both succeed. MoveUnit takes the organisation's lock and checks
// its move against the tree as it stands once it holds the lock. Under
// repeatable read or serializable, where a transaction keeps the snapshot it
// began with, a move overtaken by a concurrent one fails with a serialization
// error instead of being checked against a stale tree. Apart from MoveUnit's
// lock, the second move writes no unit the first one wrote, and its new
// parent is not one either, so no row lock or foreign-key check catches the
// cycle in the lock's place.
func TestAC01ConcurrentMovesCannotFormACycle(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	n := 0
	// units adds Surgery with Ward 5A below it, and Medicine.
	units := func(t *testing.T) (surgery, ward, medicine org.Unit) {
		t.Helper()
		n++
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			surgery = addUnit(t, tx, o.RootUnitID, fmt.Sprintf("Surgery %d", n))
			ward = addUnit(t, tx, surgery.ID, "Ward 5A")
			medicine = addUnit(t, tx, o.RootUnitID, fmt.Sprintf("Medicine %d", n))
			return nil
		})
		return surgery, ward, medicine
	}

	t.Run("AC-01/a move waits for a concurrent move and is checked against its result", func(t *testing.T) {
		surgery, ward, medicine := units(t)
		first := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
		if err := org.MoveUnit(ctx, first, surgery.ID, medicine.ID); err != nil {
			t.Fatalf("first move: %v", err)
		}

		second := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
		pid := backendPID(t, second)
		// The timeout ends the second move if it never gets the lock.
		secondCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- org.MoveUnit(secondCtx, second, medicine.ID, ward.ID) }()
		waitUntilBlocked(t, pool, pid, done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, org.ErrCycle) {
			t.Errorf("second move: error = %v, want ErrCycle", err)
		}
	})

	for _, iso := range []pgx.TxIsoLevel{pgx.RepeatableRead, pgx.Serializable} {
		t.Run(fmt.Sprintf("AC-01/a move in a %s transaction cannot miss a move committed since it began", iso), func(t *testing.T) {
			surgery, ward, medicine := units(t)
			second := beginInOrg(t, pool, o.ID, iso) // its snapshot predates the first move
			testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
				return org.MoveUnit(ctx, tx, surgery.ID, medicine.ID)
			})
			err := org.MoveUnit(ctx, second, medicine.ID, ward.ID)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "40001" {
				t.Errorf("second move: error = %v, want a serialization failure (40001)", err)
			}
		})
	}

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		_, err := org.LoadTree(ctx, tx)
		return err
	})
}

// AC-01: every unit edit takes the organisation's lock before it reads or
// writes a unit, so a transaction that edits a unit and then moves another
// cannot deadlock (40P01) with a concurrent move of the first unit: that move
// waits for the whole transaction to end. At read committed it then goes
// ahead. At repeatable read or serializable it fails with a serialization
// error (40001), because its snapshot predates the edits committed since, and
// goes ahead when retried.
func TestAC01AnEditThenAMoveCannotDeadlockWithAConcurrentMove(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	edits := []struct {
		name   string
		edit   func(tx pgx.Tx, unit string) error
		stored func(u org.Unit, unit string) bool // whether u shows the edit
	}{
		{"renames",
			func(tx pgx.Tx, unit string) error { return org.RenameUnit(ctx, tx, unit, "Renamed") },
			func(u org.Unit, unit string) bool { return u.ID == unit && u.Name == "Renamed" }},
		{"marks as a boundary",
			func(tx pgx.Tx, unit string) error { return org.SetBoundary(ctx, tx, unit, true) },
			func(u org.Unit, unit string) bool { return u.ID == unit && u.Boundary }},
		{"adds a unit under",
			func(tx pgx.Tx, unit string) error {
				_, err := org.AddUnit(ctx, tx, unit, "Bay 1")
				return err
			},
			func(u org.Unit, unit string) bool { return u.ParentID == unit && u.Name == "Bay 1" }},
	}
	levels := []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable}
	n := 0
	for _, e := range edits {
		for _, firstIso := range levels {
			for _, secondIso := range levels {
				name := fmt.Sprintf("AC-01/a %s transaction that %s a unit and then moves another does not deadlock with a %s move of that unit",
					firstIso, e.name, secondIso)
				t.Run(name, func(t *testing.T) {
					n++
					var x, y, p, q string
					testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
						c := addUnit(t, tx, o.RootUnitID, fmt.Sprintf("Case %d", n)).ID
						x, y = addUnit(t, tx, c, "X").ID, addUnit(t, tx, c, "Y").ID
						p, q = addUnit(t, tx, c, "P").ID, addUnit(t, tx, c, "Q").ID
						return nil
					})

					first := beginInOrg(t, pool, o.ID, firstIso)
					if err := e.edit(first, x); err != nil {
						t.Fatalf("first transaction's edit: %v", err)
					}
					second := beginInOrg(t, pool, o.ID, secondIso)
					pid := backendPID(t, second)
					secondCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
					defer cancel()
					done := make(chan error, 1)
					go func() { done <- org.MoveUnit(secondCtx, second, x, p) }()
					waitUntilBlocked(t, pool, pid, done)

					// The first transaction's move must not wait for the second,
					// which waits for it. PostgreSQL ends such a deadlock by
					// failing one of the two statements; if that is the second's
					// write, its transaction keeps the locks it took before the
					// write until it ends, so the timeout ends the first move.
					firstCtx, cancelFirst := context.WithTimeout(ctx, 10*time.Second)
					defer cancelFirst()
					firstErr := org.MoveUnit(firstCtx, first, y, q)
					if firstErr == nil {
						firstErr = first.Commit(ctx)
					} else {
						// Only ends the transaction, which may already be aborted.
						_ = first.Rollback(ctx)
					}
					secondErr := <-done
					if secondErr == nil {
						secondErr = second.Commit(ctx)
					}
					if sqlState(firstErr, "40P01") || sqlState(secondErr, "40P01") {
						t.Fatalf("deadlock: first transaction %v; second %v", firstErr, secondErr)
					}
					if firstErr != nil {
						t.Errorf("first transaction: %v, want none", firstErr)
					}
					if secondIso == pgx.ReadCommitted && secondErr != nil {
						t.Errorf("second move: %v, want none", secondErr)
					}
					if secondIso != pgx.ReadCommitted && !sqlState(secondErr, "40001") {
						t.Errorf("second move: %v, want a serialization failure (40001)", secondErr)
					}
					if secondErr != nil {
						retry := beginInOrg(t, pool, o.ID, secondIso)
						if err := org.MoveUnit(ctx, retry, x, p); err != nil {
							t.Fatalf("retried second move: %v", err)
						}
						if err := retry.Commit(ctx); err != nil {
							t.Fatalf("commit the retried second move: %v", err)
						}
					}

					units := unitsOf(t, pool, o.ID)
					for _, want := range []struct {
						what string
						ok   func(u org.Unit) bool
					}{
						{"the first transaction's edit", func(u org.Unit) bool { return e.stored(u, x) }},
						{"the first transaction's move", func(u org.Unit) bool { return u.ID == y && u.ParentID == q }},
						{"the second transaction's move", func(u org.Unit) bool { return u.ID == x && u.ParentID == p }},
					} {
						if !slices.ContainsFunc(units, want.ok) {
							t.Errorf("stored units = %+v, want %s among them", units, want.what)
						}
					}
				})
			}
		}
	}
}

// MoveUnit checks a move against the whole tree, so it refuses to move
// anything in a tree that is not whole, such as one with a cycle stored by
// plain SQL, which the schema does not refuse.
func TestMoveUnitRefusesToWorkOnABrokenTree(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
		ward := insertUnit(t, tx, surgery, "Ward 5A")
		medicine := insertUnit(t, tx, o.RootUnitID, "Medicine")
		if _, err := tx.Exec(ctx, "UPDATE units SET parent_id = $1 WHERE id = $2", ward, surgery); err != nil {
			t.Fatalf("premise: the schema stores a two-unit cycle: %v (if it now refuses one, delete this test)", err)
		}
		return org.MoveUnit(ctx, tx, medicine, o.RootUnitID)
	})
	if !errors.Is(err, org.ErrInvalidTree) {
		t.Errorf("MoveUnit in a tree with a cycle: error = %v, want ErrInvalidTree", err)
	}
}

// AC-01, AC-02: a write the database refuses undoes only itself. The caller's
// transaction stays usable: what it did before the refusal is kept, a further
// edit runs, and it commits, as it does after every other refusal.
func TestUnitWriteRefusalsLeaveTheTransactionUsable(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	var surgery, medicine, medWard org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, o.RootUnitID, "Surgery")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		addUnit(t, tx, surgery.ID, "Ward 5A")
		medWard = addUnit(t, tx, medicine.ID, "Ward 5A")
		return nil
	})

	refusals := []struct {
		name string
		want error
		edit func(tx pgx.Tx) error
	}{
		{"AC-01/AddUnit with a sibling's name", org.ErrDuplicateName, func(tx pgx.Tx) error {
			_, err := org.AddUnit(ctx, tx, o.RootUnitID, "Surgery")
			return err
		}},
		{"AC-01/RenameUnit to a sibling's name", org.ErrDuplicateName, func(tx pgx.Tx) error {
			return org.RenameUnit(ctx, tx, medicine.ID, "Surgery")
		}},
		{"AC-01/MoveUnit under a parent that has a child of its name", org.ErrDuplicateName, func(tx pgx.Tx) error {
			return org.MoveUnit(ctx, tx, medWard.ID, surgery.ID)
		}},
		{"AC-02/SetBoundary unmarking the root", org.ErrRootBoundary, func(tx pgx.Tx) error {
			return org.SetBoundary(ctx, tx, o.RootUnitID, false)
		}},
	}
	for i, r := range refusals {
		t.Run(r.name+" leaves the transaction usable", func(t *testing.T) {
			before := unitsOf(t, pool, o.ID)
			tx := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
			kept := addUnit(t, tx, o.RootUnitID, fmt.Sprintf("Kept %d", i))
			if err := r.edit(tx); !errors.Is(err, r.want) {
				t.Fatalf("error = %v, want %v", err, r.want)
			}
			later, err := org.AddUnit(ctx, tx, kept.ID, "Added after the refusal")
			if err != nil {
				t.Fatalf("an edit after the refusal: %v", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit after the refusal: %v", err)
			}
			want := append(slices.Clone(before), kept, later)
			slices.SortFunc(want, func(a, b org.Unit) int { return strings.Compare(a.ID, b.ID) })
			if got := unitsOf(t, pool, o.ID); !slices.Equal(got, want) {
				t.Errorf("stored units = %+v, want the units before with the two added: %+v", got, want)
			}
		})
	}
}

// Only a missing unit is ErrNotFound; a write that fails for any other reason
// is reported as itself and, like a refusal, undoes only itself. Here only the
// write fails: another transaction holds the unit's row lock, which the write
// needs (AddUnit's foreign-key check locks the parent's key), and the edit's
// transaction waits at most 100ms for a lock, so the write fails with SQLSTATE
// 55P03. That transaction holds no organisation's lock, so the edit takes it
// at once and keeps it.
func TestUnitEditsReportQueryFailuresAsThemselves(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	var ward, medicine org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		ward = addUnit(t, tx, o.RootUnitID, "Ward 5A")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		return nil
	})

	// Each edit writes, or for AddUnit locks the key of, Ward 5A's row.
	edits := map[string]func(tx pgx.Tx) error{
		"AddUnit under the locked unit": func(tx pgx.Tx) error {
			_, err := org.AddUnit(ctx, tx, ward.ID, "Bay 1")
			return err
		},
		"RenameUnit":  func(tx pgx.Tx) error { return org.RenameUnit(ctx, tx, ward.ID, "Ward 5B") },
		"MoveUnit":    func(tx pgx.Tx) error { return org.MoveUnit(ctx, tx, ward.ID, medicine.ID) },
		"SetBoundary": func(tx pgx.Tx) error { return org.SetBoundary(ctx, tx, ward.ID, true) },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			holder := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
			if _, err := holder.Exec(ctx, "SELECT 1 FROM units WHERE id = $1 FOR UPDATE", ward.ID); err != nil {
				t.Fatalf("lock the unit's row: %v", err)
			}
			tx := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
			if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '100ms'"); err != nil {
				t.Fatal(err)
			}

			err := edit(tx)
			if !sqlState(err, "55P03") || errors.Is(err, db.ErrNotFound) {
				t.Errorf("error = %v, want the lock timeout (55P03) and not ErrNotFound", err)
			}
			// The lock was taken before the savepoint and the write failed
			// inside it, so the transaction is usable and still holds the
			// organisation's lock.
			if got, err := org.GetUnit(ctx, tx, ward.ID); err != nil || got != ward {
				t.Errorf("after the failed write: GetUnit = %+v, %v; want %+v", got, err, ward)
			}
			probe := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
			if _, err := probe.Exec(ctx, "SELECT 1 FROM orgs WHERE id = current_org_id() FOR UPDATE NOWAIT"); !sqlState(err, "55P03") {
				t.Errorf("another transaction locking the organisation: error = %v, want 55P03, as the edit's transaction holds the lock", err)
			}
		})
	}
}

// AC-01, AC-02: an edit whose context ends while its write waits for a row
// lock fails with the context's error, which the caller can branch on, and
// never reads as not found or a refusal. pgx closes the connection, so the
// savepoint cannot be rolled back and the transaction is over. Another
// transaction holds Ward 5A's row lock, and no organisation's lock, as in
// TestUnitEditsReportQueryFailuresAsThemselves.
func TestAC01AnEditWhoseContextEndsWhileItWaitsReportsTheContext(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	var ward, medicine org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		ward = addUnit(t, tx, o.RootUnitID, "Ward 5A")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		return nil
	})

	edits := []struct {
		name string
		edit func(ctx context.Context, tx pgx.Tx) error
	}{
		{"AC-01/AddUnit under the locked unit", func(ctx context.Context, tx pgx.Tx) error {
			_, err := org.AddUnit(ctx, tx, ward.ID, "Bay 1")
			return err
		}},
		{"AC-01/RenameUnit", func(ctx context.Context, tx pgx.Tx) error { return org.RenameUnit(ctx, tx, ward.ID, "Ward 5B") }},
		{"AC-01/MoveUnit", func(ctx context.Context, tx pgx.Tx) error { return org.MoveUnit(ctx, tx, ward.ID, medicine.ID) }},
		{"AC-02/SetBoundary", func(ctx context.Context, tx pgx.Tx) error { return org.SetBoundary(ctx, tx, ward.ID, true) }},
	}
	ends := []struct {
		name      string
		timeout   time.Duration // 0: cancelled once the write waits
		want, not error
	}{
		{"cancelled while it waits", 0, context.Canceled, context.DeadlineExceeded},
		{"past its deadline while it waits", 2 * time.Second, context.DeadlineExceeded, context.Canceled},
	}
	refusals := []error{
		org.ErrDuplicateName, org.ErrRootBoundary, org.ErrMoveRoot, org.ErrCycle,
		org.ErrEmptyName, org.ErrInvalidName, org.ErrUnknownUnit, db.ErrNotFound, pgx.ErrNoRows,
	}
	for i, e := range edits {
		for _, end := range ends {
			// A deadline costs its wait, so it runs for one edit of each of
			// the two ways the edits write: AddUnit's own savepoint, and the
			// one the other edits share.
			if end.timeout > 0 && i > 1 {
				continue
			}
			t.Run(e.name+", "+end.name, func(t *testing.T) {
				holder := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
				if _, err := holder.Exec(context.Background(), "SELECT 1 FROM units WHERE id = $1 FOR UPDATE", ward.ID); err != nil {
					t.Fatalf("lock the unit's row: %v", err)
				}
				tx := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
				pid := backendPID(t, tx)

				ctx, cancel := context.WithCancel(context.Background())
				if end.timeout > 0 {
					ctx, cancel = context.WithTimeout(context.Background(), end.timeout)
				}
				defer cancel()
				done := make(chan error, 1)
				go func() { done <- e.edit(ctx, tx) }()
				waitUntilBlocked(t, pool, pid, done)
				if end.timeout == 0 {
					cancel()
				}

				var err error
				select {
				case err = <-done:
				case <-time.After(30 * time.Second):
					t.Fatal("the edit did not return")
				}
				if !tx.Conn().IsClosed() {
					t.Fatalf("error = %v, but the connection is open: the savepoint could be rolled back, so this is not the case under test", err)
				}
				if !errors.Is(err, end.want) || errors.Is(err, end.not) {
					t.Errorf("error = %v, want it to wrap %v only", err, end.want)
				}
				for _, refusal := range refusals {
					if errors.Is(err, refusal) {
						t.Errorf("error = %v reads as %q", err, refusal)
					}
				}
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) {
					t.Errorf("error = %v passes a database error on (SQLSTATE %s)", err, pgErr.Code)
				}
			})
		}
	}
}

// unitsOf returns every unit of the organisation, ordered by ID, read in a
// transaction of its own.
func unitsOf(t *testing.T, pool *pgxpool.Pool, orgID string) []org.Unit {
	t.Helper()
	var units []org.Unit
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			"SELECT id::text, COALESCE(parent_id::text, ''), name, is_trading_boundary FROM units ORDER BY id")
		if err != nil {
			return err
		}
		units, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (org.Unit, error) {
			var u org.Unit
			err := row.Scan(&u.ID, &u.ParentID, &u.Name, &u.Boundary)
			return u, err
		})
		return err
	})
	return units
}

// sqlState reports whether err is a PostgreSQL error with the given SQLSTATE.
func sqlState(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// backendPID returns the PostgreSQL backend process ID of tx's connection.
func backendPID(t *testing.T, tx pgx.Tx) int32 {
	t.Helper()
	var pid int32
	if err := tx.QueryRow(context.Background(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

// waitUntilBlocked returns once backend pid waits for a lock. It fails the
// test if done delivers first, as the call it waits on then took no lock that
// another transaction held, or if pid has not waited within 30 seconds.
func waitUntilBlocked(t *testing.T, pool *pgxpool.Pool, pid int32, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case err := <-done:
			t.Fatalf("the call finished (error %v) without waiting for a lock", err)
		default:
		}
		var waiting bool
		if err := pool.QueryRow(context.Background(),
			"SELECT coalesce(wait_event_type = 'Lock', false) FROM pg_stat_activity WHERE pid = $1", pid,
		).Scan(&waiting); err != nil {
			t.Fatalf("pg_stat_activity: %v", err)
		}
		if waiting {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the call never waited for a lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// commitAfter runs edit in tx, then commits tx whatever edit returned, as a
// caller that ignores the error would, and returns edit's error. No refusal
// may leave tx unusable, so the test fails if the commit does.
func commitAfter(t *testing.T, tx pgx.Tx, edit func(tx pgx.Tx) error) error {
	t.Helper()
	err := edit(tx)
	if commitErr := tx.Commit(context.Background()); commitErr != nil {
		t.Errorf("commit after the edit, which returned %v: %v", err, commitErr)
	}
	return err
}

// beginInOrg starts a transaction at the given isolation level, scoped to
// orgID as db.InOrg scopes one, and rolls it back when the test ends unless it
// was committed. Its first statement takes the snapshot repeatable read and
// serializable keep.
func beginInOrg(t *testing.T, pool *pgxpool.Pool, orgID string, iso pgx.TxIsoLevel) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: iso})
	if err != nil {
		t.Fatal(err)
	}
	// After a commit this does nothing; nothing in the transaction is kept.
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
		t.Fatal(err)
	}
	return tx
}
