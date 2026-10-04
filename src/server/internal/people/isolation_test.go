package people_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58: organisation A cannot tell another organisation's person, track,
// rank or unit from one that exists nowhere: each store call refuses both
// with db.ErrNotFound, and the errors are the same in every field but the ID
// they name. Every call's transaction is committed, so anything a refused
// call wrote would be stored, and organisation B is checked unchanged at the
// end.
func TestAC58AnotherOrganisationsIDsReadExactlyAsUnusedOnes(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newFixture(t, pool), newFixture(t, pool)
	var aNurse, bNurse people.Person
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		var err error
		aNurse, err = people.Create(ctx, tx, a.rn("A001", a.ward5A.ID))
		return err
	})
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		var err error
		if bNurse, err = people.Create(ctx, tx, b.rn("B001", b.ward5A.ID)); err != nil {
			return err
		}
		return people.AddSecondary(ctx, tx, bNurse.ID, b.ward5B.ID)
	})
	bBefore := get(t, pool, b.org.ID, bNurse.ID)
	aBefore := staffIDsOf(t, pool, a.org.ID)
	n := 0

	cases := []struct {
		name   string
		others string // B's ID the call is given
		call   func(tx pgx.Tx, id string) error
	}{
		{"AC-58/Create with another organisation's track and its rank", b.nursing.ID, func(tx pgx.Tx, id string) error {
			n++
			in := a.rn(fmt.Sprintf("X%03d", n), a.ward5A.ID)
			in.TrackID, in.RankID = id, b.nursing.Ranks[1].ID
			_, err := people.Create(ctx, tx, in)
			return err
		}},
		{"AC-58/Create with another organisation's rank in a track of A's", b.nursing.Ranks[1].ID, func(tx pgx.Tx, id string) error {
			n++
			in := a.rn(fmt.Sprintf("X%03d", n), a.ward5A.ID)
			in.RankID = id
			_, err := people.Create(ctx, tx, in)
			return err
		}},
		{"AC-58/Create with another organisation's unit as the home unit", b.ward5A.ID, func(tx pgx.Tx, id string) error {
			n++
			_, err := people.Create(ctx, tx, a.rn(fmt.Sprintf("X%03d", n), id))
			return err
		}},
		{"AC-58/Create with another organisation's root unit as the home unit", b.org.RootUnitID, func(tx pgx.Tx, id string) error {
			n++
			_, err := people.Create(ctx, tx, a.rn(fmt.Sprintf("X%03d", n), id))
			return err
		}},
		{"AC-58/AddSecondary of another organisation's person", bNurse.ID, func(tx pgx.Tx, id string) error {
			return people.AddSecondary(ctx, tx, id, a.ward5B.ID)
		}},
		{"AC-58/AddSecondary of another organisation's unit", b.ward5B.ID, func(tx pgx.Tx, id string) error {
			return people.AddSecondary(ctx, tx, aNurse.ID, id)
		}},
		{"AC-58/AddSecondary of another organisation's person to its own unit", bNurse.ID, func(tx pgx.Tx, id string) error {
			return people.AddSecondary(ctx, tx, id, b.ward5B.ID)
		}},
		{"AC-58/Get of another organisation's person", bNurse.ID, func(tx pgx.Tx, id string) error {
			_, err := people.Get(ctx, tx, id)
			return err
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			unused := testdb.NewID(t, pool)
			errOther := callThenCommit(t, pool, a.org.ID, func(tx pgx.Tx) error { return c.call(tx, c.others) })
			errUnused := callThenCommit(t, pool, a.org.ID, func(tx pgx.Tx) error { return c.call(tx, unused) })
			for _, err := range []error{errOther, errUnused} {
				if !errors.Is(err, db.ErrNotFound) {
					t.Errorf("error = %v, want ErrNotFound", err)
				}
				notARefusalBut(t, err, db.ErrNotFound)
				noDatabaseError(t, err)
			}
			if other, none := describeError(errOther, c.others), describeError(errUnused, unused); other != none {
				t.Errorf("the errors differ beyond the ID\nanother organisation's ID: %s\nunused ID:                 %s", other, none)
			}
		})
	}

	if got := staffIDsOf(t, pool, a.org.ID); !slices.Equal(got, aBefore) {
		t.Errorf("Hospital A's staff IDs after the refusals = %v, want unchanged: %v", got, aBefore)
	}
	if got := get(t, pool, a.org.ID, aNurse.ID); !reflect.DeepEqual(got, aNurse) {
		t.Errorf("Hospital A's nurse after the refusals = %+v, want unchanged: %+v", got, aNurse)
	}
	if got := get(t, pool, b.org.ID, bNurse.ID); !reflect.DeepEqual(got, bBefore) {
		t.Errorf("Hospital B's nurse after Hospital A's attempts = %+v, want unchanged: %+v", got, bBefore)
	}
}

// AC-58: a staff ID is unique only within one organisation, so one that
// another organisation uses is free, and taking it tells nothing about the
// other organisation.
func TestAC58StaffIDsAreUniqueOnlyWithinAnOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newFixture(t, pool), newFixture(t, pool)
	var bNurse people.Person
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		var err error
		bNurse, err = people.Create(ctx, tx, b.rn("N001", b.ward5A.ID))
		return err
	})

	var aNurse people.Person
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		var err error
		aNurse, err = people.Create(ctx, tx, a.rn("N001", a.ward5A.ID))
		return err
	})
	t.Run("AC-58/each organisation has its own N001", func(t *testing.T) {
		for _, c := range []struct {
			orgID string
			want  people.Person
		}{{a.org.ID, aNurse}, {b.org.ID, bNurse}} {
			if got := staffIDsOf(t, pool, c.orgID); !slices.Equal(got, []string{"N001"}) {
				t.Errorf("staff IDs = %v, want only the organisation's N001", got)
			}
			if got := get(t, pool, c.orgID, c.want.ID); !reflect.DeepEqual(got, c.want) {
				t.Errorf("N001 = %+v, want %+v", got, c.want)
			}
		}
	})
	t.Run("AC-58/a second N001 in one organisation is refused", func(t *testing.T) {
		err := createThenCommit(t, pool, a.org.ID, a.rn("N001", a.ward5B.ID))
		if !errors.Is(err, people.ErrDuplicateStaffID) {
			t.Errorf("error = %v, want ErrDuplicateStaffID", err)
		}
		noDatabaseError(t, err)
	})
	if got := get(t, pool, b.org.ID, bNurse.ID); !reflect.DeepEqual(got, bNurse) {
		t.Errorf("Hospital B's N001 = %+v, want unchanged: %+v", got, bNurse)
	}
}

// AC-58: a transaction that no organisation scopes, or one scoped to an
// organisation that does not exist, sees no person and can add none, nor any
// membership. The calls say not found and leave the transaction usable: it
// commits, and nothing is stored in any organisation.
func TestAC58OutsideAnOrganisationNoPersonIsVisibleOrAdded(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t) // sees every organisation
	ctx := context.Background()
	a := newFixture(t, pool)
	var nurse people.Person
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		var err error
		nurse, err = people.Create(ctx, tx, a.rn("N001", a.ward5A.ID))
		return err
	})

	scopes := map[string]func(t *testing.T) pgx.Tx{
		"AC-58/no organisation": func(t *testing.T) pgx.Tx {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tx.Rollback(ctx) }) // after a commit this does nothing
			return tx
		},
		"AC-58/an organisation that does not exist": func(t *testing.T) pgx.Tx {
			return testdb.BeginInOrg(t, pool, testdb.NewID(t, pool), pgx.ReadCommitted)
		},
	}
	for what, begin := range scopes {
		t.Run(what, func(t *testing.T) {
			tx := begin(t)
			// A staff ID no other test uses, so it can be looked for in every
			// organisation.
			staffID := "S" + strings.ReplaceAll(testdb.NewID(t, pool), "-", "")[:20]
			calls := map[string]func() error{
				"Create": func() error {
					_, err := people.Create(ctx, tx, a.rn(staffID, a.ward5A.ID))
					return err
				},
				"AddSecondary": func() error { return people.AddSecondary(ctx, tx, nurse.ID, a.ward5B.ID) },
				"Get": func() error {
					_, err := people.Get(ctx, tx, nurse.ID)
					return err
				},
			}
			for name, call := range calls {
				err := call()
				if !errors.Is(err, db.ErrNotFound) {
					t.Errorf("%s: error = %v, want ErrNotFound", name, err)
				}
				noDatabaseError(t, err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit after the refusals: %v", err)
			}
			var stored int
			if err := admin.QueryRow(ctx, "SELECT count(*) FROM persons WHERE staff_id = $1", staffID).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			if stored != 0 {
				t.Errorf("%d people with the refused staff ID are stored, want none in any organisation", stored)
			}
		})
	}
	if got := get(t, pool, a.org.ID, nurse.ID); !reflect.DeepEqual(got, nurse) {
		t.Errorf("Hospital A's nurse = %+v, want unchanged: %+v", got, nurse)
	}
}

// AC-58: through plain SQL, organisation A can neither reach nor probe
// organisation B's people and memberships. Every case runs in a transaction
// of A, committed when the database accepts what the case does, so that B's
// people, checked unchanged at the end, would show any write that reached
// them. A case that writes reads back what it wrote, and no case depends on
// another, so any subset of the cases passes, in any order.
func TestAC58PeopleOfAnotherOrganisationCannotBeReachedOrProbed(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newFixture(t, pool), newFixture(t, pool)
	var bNurse people.Person
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		var err error
		if bNurse, err = people.Create(ctx, tx, b.rn("B001", b.ward5A.ID)); err != nil {
			return err
		}
		return people.AddSecondary(ctx, tx, bNurse.ID, b.ward5B.ID)
	})
	bBefore := get(t, pool, b.org.ID, bNurse.ID)
	aRN, bRN := a.nursing.Ranks[1].ID, b.nursing.Ranks[1].ID
	inA := func(fn func(tx pgx.Tx) error) error { return db.InOrg(ctx, pool, a.org.ID, fn) }
	n := 0
	// aPerson adds a person of A, with their home in A's Ward 5A, in tx.
	aPerson := func(t *testing.T, tx pgx.Tx) string {
		t.Helper()
		n++
		return insertPerson(t, tx, fmt.Sprintf("A%03d", n), a.nursing.ID, aRN, a.ward5A.ID)
	}

	// sameRefusal runs write with B's ID and with an ID that names nothing,
	// and fails the test unless both are refused with the same SQLSTATE, by
	// one of the constraints named, with errors that differ only in the ID.
	sameRefusal := func(t *testing.T, code, others string, write func(t *testing.T, tx pgx.Tx, id string) error, constraints ...string) {
		t.Helper()
		unused := testdb.NewID(t, pool)
		errOther := inA(func(tx pgx.Tx) error { return write(t, tx, others) })
		errNone := inA(func(tx pgx.Tx) error { return write(t, tx, unused) })
		for _, err := range []error{errOther, errNone} {
			if !slices.ContainsFunc(constraints, func(c string) bool { return violated(err, code, c) }) {
				t.Errorf("error = %v, want %s by one of %v", err, code, constraints)
			}
		}
		if other, none := describeError(errOther, others), describeError(errNone, unused); other != none {
			t.Errorf("the errors differ beyond the ID\nanother organisation's ID: %s\nunused ID:                 %s", other, none)
		}
	}

	refusedAsUnused := []struct {
		name, code, others string
		write              func(t *testing.T, tx pgx.Tx, id string) error
		constraints        []string
	}{
		// Both keys refuse a track of B's with its rank; which reports it
		// depends on the order PostgreSQL checks them in, the same for both
		// IDs.
		{"AC-58/a person cannot be added with another organisation's track", "23503", b.nursing.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				n++
				_, err := tx.Exec(ctx, insertPersonSQL, fmt.Sprintf("A%03d", n), "Nurse", id, bRN, a.ward5A.ID)
				return err
			}, []string{"persons_track_fk", "persons_rank_in_track"}},
		{"AC-58/a person cannot be added with another organisation's rank", "23503", bRN,
			func(t *testing.T, tx pgx.Tx, id string) error {
				n++
				_, err := tx.Exec(ctx, insertPersonSQL, fmt.Sprintf("A%03d", n), "Nurse", a.nursing.ID, id, a.ward5A.ID)
				return err
			}, []string{"persons_rank_in_track"}},
		{"AC-58/a person's rank cannot become another organisation's", "23503", bRN,
			func(t *testing.T, tx pgx.Tx, id string) error {
				_, err := tx.Exec(ctx, "UPDATE persons SET rank_id = $2 WHERE id = $1", aPerson(t, tx), id)
				return err
			}, []string{"persons_rank_in_track"}},
		{"AC-58/a person's track cannot become another organisation's", "23503", b.nursing.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				_, err := tx.Exec(ctx, "UPDATE persons SET track_id = $2, rank_id = $3 WHERE id = $1", aPerson(t, tx), id, bRN)
				return err
			}, []string{"persons_track_fk", "persons_rank_in_track"}},
		{"AC-58/a person's home cannot be another organisation's unit", "23503", b.ward5A.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				n++
				_, err := tx.Exec(ctx, insertPersonSQL, fmt.Sprintf("A%03d", n), "Nurse", a.nursing.ID, aRN, id)
				return err
			}, []string{"memberships_unit_fk"}},
		{"AC-58/a membership cannot move to another organisation's unit", "23503", b.ward5B.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				_, err := tx.Exec(ctx, "UPDATE memberships SET unit_id = $2 WHERE person_id = $1", aPerson(t, tx), id)
				return err
			}, []string{"memberships_unit_fk"}},
		{"AC-58/another organisation's person cannot be given a membership", "23503", bNurse.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				_, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", id, a.ward5B.ID)
				return err
			}, []string{"memberships_person_fk"}},
		{"AC-58/a membership cannot pass to another organisation's person", "23503", bNurse.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				p := aPerson(t, tx)
				if _, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", p, a.ward5B.ID); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, "UPDATE memberships SET person_id = $2 WHERE person_id = $1 AND NOT is_home", p, id)
				return err
			}, []string{"memberships_person_fk"}},
		{"AC-58/a person's ID cannot become another organisation's person's", "23514", bNurse.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				_, err := tx.Exec(ctx, "UPDATE persons SET id = $2 WHERE id = $1", aPerson(t, tx), id)
				return err
			}, []string{"persons_id_immutable"}},
	}
	for _, c := range refusedAsUnused {
		t.Run(c.name+", refused as for an unused ID", func(t *testing.T) {
			sameRefusal(t, c.code, c.others, c.write, c.constraints...)
		})
	}

	tests := []struct {
		name string
		run  func(t *testing.T, tx pgx.Tx) error
		want func(err error) bool
		show string
		// stored, for a case that writes, checks after its transaction ended
		// that what it wrote is stored.
		stored func(t *testing.T)
	}{
		{name: "AC-58/a person cannot be inserted for another organisation",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ($1, 'B999', 'Nurse', $2, $3)",
					b.org.ID, b.nursing.ID, bRN)
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
		{name: "AC-58/a membership cannot be inserted for another organisation, of its person in its unit",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO memberships (org_id, person_id, unit_id, is_home) VALUES ($1, $2, $3, false)",
					b.org.ID, bNurse.ID, b.org.RootUnitID)
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
		{name: "AC-58/a person cannot be handed to another organisation",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE persons SET org_id = $1 WHERE id = $2", b.org.ID, aPerson(t, tx))
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
		{name: "AC-58/a membership cannot be handed to another organisation",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE memberships SET org_id = $1 WHERE person_id = $2", b.org.ID, aPerson(t, tx))
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
		// It writes nothing: no statement reaches a row, which it checks itself.
		{name: "AC-58/another organisation's people and memberships cannot be read, changed or deleted",
			run: func(t *testing.T, tx pgx.Tx) error {
				for _, stmt := range []struct{ sql, arg string }{
					{"SELECT 1 FROM persons WHERE id = $1", bNurse.ID},
					{"SELECT 1 FROM persons WHERE staff_id = $1", "B001"},
					{"SELECT 1 FROM memberships WHERE person_id = $1", bNurse.ID},
					{"SELECT 1 FROM memberships WHERE unit_id = $1", b.ward5A.ID},
					{"UPDATE persons SET name = 'Taken', active = false WHERE id = $1", bNurse.ID},
					{"UPDATE memberships SET is_home = NOT is_home WHERE person_id = $1", bNurse.ID},
					{"DELETE FROM memberships WHERE person_id = $1", bNurse.ID},
					{"DELETE FROM persons WHERE id = $1", bNurse.ID},
				} {
					tag, err := tx.Exec(ctx, stmt.sql, stmt.arg)
					if err != nil {
						return fmt.Errorf("%s: %w", stmt.sql, err)
					}
					if tag.RowsAffected() != 0 {
						t.Errorf("%s reached %d rows of org B, want 0", stmt.sql, tag.RowsAffected())
					}
				}
				return nil
			},
			want: func(err error) bool { return err == nil }, show: "no error and no row reached"},
		{name: "AC-58/a staff ID another organisation uses is free",
			run: func(t *testing.T, tx pgx.Tx) error {
				insertPerson(t, tx, "B001", a.nursing.ID, aRN, a.ward5A.ID)
				return nil
			},
			want: func(err error) bool { return err == nil }, show: "no error",
			stored: func(t *testing.T) {
				if got := staffIDsOf(t, pool, a.org.ID); !slices.Contains(got, "B001") {
					t.Errorf("Hospital A's staff IDs = %v, want the B001 the case committed among them", got)
				}
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := inA(func(tx pgx.Tx) error { return tc.run(t, tx) })
			if !tc.want(err) {
				t.Errorf("error = %v, want %s", err, tc.show)
			}
			if err == nil && tc.stored != nil {
				tc.stored(t)
			}
		})
	}

	// This case runs in an organisation of its own, C, because the cases
	// above look for B's IDs among A's people, and expect to find none.
	t.Run("AC-58/reusing another organisation's person ID reveals nothing about them", func(t *testing.T) {
		c := newFixture(t, pool)
		// With a key on id alone, a duplicate-key error would tell C that B
		// has a person with this ID.
		err := db.InOrg(ctx, pool, c.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				WITH p AS (
					INSERT INTO persons (id, staff_id, name, track_id, rank_id) VALUES ($1, 'C001', 'Nurse Cat', $2, $3) RETURNING id
				)
				INSERT INTO memberships (person_id, unit_id, is_home) SELECT id, $4, true FROM p`,
				bNurse.ID, c.nursing.ID, c.nursing.Ranks[0].ID, c.ward5B.ID)
			return err
		})
		if err != nil {
			t.Fatalf("error = %v, want none", err)
		}
		want := people.Person{ID: bNurse.ID, StaffID: "C001", Name: "Nurse Cat", TrackID: c.nursing.ID,
			RankID: c.nursing.Ranks[0].ID, RankLevel: eligibility.LowestRankLevel, Active: true, HomeUnitID: c.ward5B.ID}
		if got := get(t, pool, c.org.ID, bNurse.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("Hospital C's person = %+v\nwant what the case committed, with B's person's ID: %+v", got, want)
		}
	})

	if got := get(t, pool, b.org.ID, bNurse.ID); !reflect.DeepEqual(got, bBefore) {
		t.Errorf("Hospital B's nurse after Hospital A's attempts = %+v, want unchanged: %+v", got, bBefore)
	}
	if got := staffIDsOf(t, pool, b.org.ID); !slices.Equal(got, []string{"B001"}) {
		t.Errorf("Hospital B's staff IDs = %v, want only B001", got)
	}
}

// callThenCommit runs call in a transaction of organisation orgID and commits
// it whatever call returned, as a caller that ignores the error would. No
// refusal may leave the transaction unusable, so the test fails if the commit
// does. It returns call's error.
func callThenCommit(t *testing.T, pool *pgxpool.Pool, orgID string, call func(tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
	err := call(tx)
	if commitErr := tx.Commit(ctx); commitErr != nil {
		t.Errorf("commit after the call, which returned %v: %v", err, commitErr)
	}
	return err
}

// notARefusalBut fails the test if err reads as one of the store's refusals
// other than want.
func notARefusalBut(t *testing.T, err, want error) {
	t.Helper()
	for _, r := range refusals {
		if r != want && errors.Is(err, r) {
			t.Errorf("error = %v reads as %q too", err, r)
		}
	}
}

// rowLevelSecurityRefused reports whether err is PostgreSQL refusing a row
// under a row-level security policy. 42501 alone also means a missing
// privilege, so the message must name row-level security.
func rowLevelSecurityRefused(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501" && strings.Contains(pgErr.Message, "row-level security")
}
