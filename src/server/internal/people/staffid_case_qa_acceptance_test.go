package people_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: through people.Create, staff IDs that differ only in the case of A
// to Z are one staff ID within an organisation, and nothing more is.
func TestAC05QAStaffIDCase(t *testing.T) {
	pool := testdb.New(t)

	t.Run("AC-05/é1 and É1 are two people", func(t *testing.T) {
		f := newFixture(t, pool)
		for _, id := range []string{"é1", "É1"} {
			if err := createThenCommit(t, pool, f.org.ID, f.rn(id, f.ward5A.ID)); err != nil {
				t.Errorf("create %s: %v", id, err)
			}
		}
		if got := staffIDsOf(t, pool, f.org.ID); len(got) != 2 {
			t.Errorf("staff IDs = %q, want both", got)
		}
	})

	t.Run("AC-05/ครูABC and ครูabc are one person", func(t *testing.T) {
		f := newFixture(t, pool)
		if err := createThenCommit(t, pool, f.org.ID, f.rn("ครูABC", f.ward5A.ID)); err != nil {
			t.Fatal(err)
		}
		if err := createThenCommit(t, pool, f.org.ID, f.rn("ครูabc", f.ward5A.ID)); !errors.Is(err, people.ErrDuplicateStaffID) {
			t.Errorf("create ครูabc beside ครูABC = %v, want ErrDuplicateStaffID", err)
		}
	})

	t.Run("AC-05/another organisation's case variant is another person", func(t *testing.T) {
		a, b := newFixture(t, pool), newFixture(t, pool)
		if err := createThenCommit(t, pool, a.org.ID, a.rn("N001", a.ward5A.ID)); err != nil {
			t.Fatal(err)
		}
		if err := createThenCommit(t, pool, b.org.ID, b.rn("n001", b.ward5A.ID)); err != nil {
			t.Errorf("create n001 in B while A has N001: %v", err)
		}
	})

	t.Run("AC-05/two concurrent creates of N001 and n001 keep one", func(t *testing.T) {
		f := newFixture(t, pool)
		ctx := context.Background()
		first := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
		if _, err := people.Create(ctx, first, f.rn("N001", f.ward5A.ID)); err != nil {
			t.Fatal(err)
		}
		second := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
		pid := testdb.BackendPID(t, second)
		done := make(chan error, 1)
		go func() {
			_, err := people.Create(ctx, second, f.rn("n001", f.ward5B.ID))
			done <- err
		}()
		testdb.WaitUntilBlockedBy(t, testdb.Admin(t), pid, testdb.BackendPID(t, first), done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, people.ErrDuplicateStaffID) {
			t.Errorf("concurrent create of n001 = %v, want ErrDuplicateStaffID", err)
		}
		_ = second.Rollback(ctx)
		if got := staffIDsOf(t, pool, f.org.ID); len(got) != 1 || got[0] != "N001" {
			t.Errorf("staff IDs = %q, want [N001]", got)
		}
	})

	t.Run("AC-05/StaffIDKey agrees with the database beyond A to Z", func(t *testing.T) {
		admin := testdb.Admin(t)
		for _, id := range []string{"Ａ1", "K1", "ſ1", "Σ1", "ΣΑ", "ǈ1", "Ⅻ", "ẞ1", "ครูABC", "@[`{Z", "AZaz09"} {
			var want string
			if err := admin.QueryRow(context.Background(), `SELECT lower($1::text COLLATE "C")`, id).Scan(&want); err != nil {
				t.Fatal(err)
			}
			if got := people.StaffIDKey(id); got != want {
				t.Errorf("StaffIDKey(%q) = %q, the database's key is %q", id, got, want)
			}
		}
	})
}
