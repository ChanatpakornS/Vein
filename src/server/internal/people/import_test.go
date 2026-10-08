package people_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: each row creates or updates one person, matched by staff ID
// ignoring case, with exactly one home membership; a row that changes
// nothing leaves the person as they are.
func TestAC05AnImportCreatesUpdatesAndLeavesPeople(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	ann := f.rn("N001", f.ward5A.ID)
	bea := f.rn("N002", f.ward5A.ID)
	var annID, beaID string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		a, err := people.Create(ctx, tx, ann)
		if err != nil {
			return err
		}
		b, err := people.Create(ctx, tx, bea)
		if err != nil {
			return err
		}
		annID, beaID = a.ID, b.ID
		// Bea is also a member of Ward 5B, which becomes her home.
		return people.AddSecondary(ctx, tx, beaID, f.ward5B.ID)
	})

	moved := f.rn("n002", f.ward5B.ID)
	moved.Name, moved.RankID = "Bea Renamed", f.nursing.Ranks[0].ID
	list := []people.NewPerson{ann, moved, f.rn("N003", f.ward5B.ID)}
	var im people.Import
	var created []string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if im, err = people.PlanImport(ctx, tx, list); err != nil {
			return err
		}
		created, err = people.ApplyImport(ctx, tx, im)
		return err
	})
	if im.Unchanged != 1 || len(im.Updated) != 1 || len(im.Created) != 1 || len(created) != 1 {
		t.Fatalf("import = %+v, created %v; want Ann unchanged, Bea updated, N003 created", im, created)
	}
	if u := im.Updated[0]; u.ID != beaID || u.After.StaffID != "N002" || u.Before.Name != bea.Name || u.After.Name != "Bea Renamed" {
		t.Errorf("update = %+v; want Bea's, keeping her stored staff ID", u)
	}
	got := get(t, pool, f.org.ID, beaID)
	if got.Name != "Bea Renamed" || got.RankID != f.nursing.Ranks[0].ID || got.HomeUnitID != f.ward5B.ID || got.SecondaryUnitIDs != nil {
		t.Errorf("Bea = %+v; want renamed, a PN, at home in Ward 5B and nowhere else", got)
	}
	if n := get(t, pool, f.org.ID, created[0]); n.StaffID != "N003" || n.HomeUnitID != f.ward5B.ID {
		t.Errorf("N003 = %+v", n)
	}
	if a := get(t, pool, f.org.ID, annID); a.HomeUnitID != f.ward5A.ID {
		t.Errorf("Ann = %+v, want her unchanged", a)
	}

	t.Run("AC-05/the same list again changes nothing", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			again, err := people.PlanImport(ctx, tx, []people.NewPerson{ann, moved, f.rn("N003", f.ward5B.ID)})
			if err == nil && (again.Unchanged != 3 || len(again.Created)+len(again.Updated) != 0) {
				t.Errorf("again = %+v, want all three unchanged", again)
			}
			return err
		})
	})
}

// AC-05: a staff ID another transaction took since the plan is refused, and
// the import writes nothing.
func TestAC05AnImportRacedForAStaffIDWritesNothing(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
		im, err := people.PlanImport(ctx, tx, []people.NewPerson{f.rn("N001", f.ward5A.ID), f.rn("N002", f.ward5A.ID)})
		if err != nil {
			return err
		}
		if _, err := people.Create(ctx, tx, f.rn("n002", f.ward5B.ID)); err != nil {
			return err
		}
		_, err = people.ApplyImport(ctx, tx, im)
		if !errors.Is(err, people.ErrDuplicateStaffID) {
			t.Errorf("ApplyImport = %v, want ErrDuplicateStaffID", err)
		}
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM persons").Scan(&n); err != nil || n != 1 {
			t.Errorf("people = %d, %v; want only the one created outside the import", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// AC-05: an organisation of 5,000 staff imports in one go.
func TestAC05AnImportOf5000People(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	list := make([]people.NewPerson, 5000)
	for i := range list {
		list[i] = f.rn(fmt.Sprintf("N%04d", i), f.ward5A.ID)
	}
	start := time.Now()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		im, err := people.PlanImport(ctx, tx, list)
		if err != nil {
			return err
		}
		_, err = people.ApplyImport(ctx, tx, im)
		return err
	})
	t.Logf("imported 5,000 people in %v", time.Since(start))
	if ids := staffIDsOf(t, pool, f.org.ID); len(ids) != 5000 || !slices.IsSorted(ids) {
		t.Errorf("imported %d people, want 5,000", len(ids))
	}
}

// AC-05: an import never changes whether a person is active: a switched-off
// person it updates stays switched off.
func TestAC05AnImportLeavesWhetherAPersonIsActive(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var annID string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		a, err := people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		if err != nil {
			return err
		}
		annID = a.ID
		_, err = tx.Exec(ctx, "UPDATE persons SET active = false WHERE id = $1", annID)
		return err
	})
	moved := f.rn("N001", f.ward5B.ID)
	moved.Name = "Ann Moved"
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		im, err := people.PlanImport(ctx, tx, []people.NewPerson{moved})
		if err != nil {
			return err
		}
		_, err = people.ApplyImport(ctx, tx, im)
		return err
	})
	if a := get(t, pool, f.org.ID, annID); a.Name != "Ann Moved" || a.HomeUnitID != f.ward5B.ID || a.Active {
		t.Errorf("Ann = %+v, want moved and renamed, still inactive", a)
	}
}

// AC-05: the people an import plans from are locked until it commits, so a
// concurrent change to one of them, or to their home membership, waits
// instead of being overwritten by a plan made before it.
func TestAC05PlanImportLocksThePeopleItReads(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var annID string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		a, err := people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		annID = a.ID
		return err
	})
	for _, c := range []struct{ name, sql string }{
		{"AC-05/the person's row", "UPDATE persons SET name = 'Elsewhere' WHERE id = $1"},
		{"AC-05/the person's home membership", "UPDATE memberships SET unit_id = unit_id WHERE person_id = $1 AND is_home"},
	} {
		t.Run(c.name, func(t *testing.T) {
			importer := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
			if _, err := people.PlanImport(ctx, importer, []people.NewPerson{f.rn("N001", f.ward5B.ID)}); err != nil {
				t.Fatal(err)
			}
			other := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
			pid := testdb.BackendPID(t, other)
			done := make(chan error, 1)
			go func() {
				_, err := other.Exec(ctx, c.sql, annID)
				done <- err
			}()
			testdb.WaitUntilBlockedBy(t, pool, pid, testdb.BackendPID(t, importer), done)
			if err := importer.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if err := other.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
}
