package people_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance tests for VEIN-009 (AC-03, AC-05, AC-58): the cases sql-tester
// listed for migration 0004 that the developer's tests did not prove yet,
// through plain SQL as the application role. A transaction the database
// accepts is committed, unless a case says otherwise, so a refusal that let
// the commit through would show in what is stored. Helpers start with q9.

// q9Membership is one membership of a person.
type q9Membership struct {
	unit string
	home bool
}

// q9Memberships returns the committed memberships of person id of
// organisation orgID: the home unit first, then by unit ID.
func q9Memberships(t *testing.T, pool *pgxpool.Pool, orgID, id string) []q9Membership {
	t.Helper()
	var ms []q9Membership
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			"SELECT unit_id::text, is_home FROM memberships WHERE person_id = $1 ORDER BY is_home DESC, unit_id", id)
		if err != nil {
			return err
		}
		ms, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (q9Membership, error) {
			var m q9Membership
			err := row.Scan(&m.unit, &m.home)
			return m, err
		})
		return err
	})
	return ms
}

// q9Person commits a registered nurse of f with home unit home and the
// secondary units given, and returns their ID.
func q9Person(t *testing.T, pool *pgxpool.Pool, f fixture, staffID, home string, secondary ...string) string {
	t.Helper()
	var id string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		id = insertPerson(t, tx, staffID, f.nursing.ID, f.nursing.Ranks[1].ID, home)
		for _, unit := range secondary {
			if _, err := tx.Exec(context.Background(),
				"INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", id, unit); err != nil {
				return err
			}
		}
		return nil
	})
	return id
}

// q9NotStored fails the test if organisation orgID has a committed person
// with staff ID staffID.
func q9NotStored(t *testing.T, pool *pgxpool.Pool, orgID, staffID string) {
	t.Helper()
	if got := staffIDsOf(t, pool, orgID); slices.Contains(got, staffID) {
		t.Errorf("stored staff IDs = %v, want no %s", got, staffID)
	}
}

// AC-05: persons_home_required is deferred. A person added without a home
// unit is accepted by their own statement and refused when the check runs: at
// a real COMMIT, or when SET CONSTRAINTS runs it at once. Under SET
// CONSTRAINTS ALL IMMEDIATE it runs at the end of each statement, so a person
// and their home unit written in one statement pass, and a person with no
// membership, or only a secondary one, is refused at that statement. Nothing
// of a refused person is stored.
func TestAC05TheHomeCheckRunsAtCommitOrWhenConstraintsAreSetImmediate(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	rn := f.nursing.Ranks[1].ID

	t.Run("AC-05/a person alone is accepted by their statement and refused at COMMIT", func(t *testing.T) {
		tx := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
		id := insertBarePerson(t, tx, "D001", f.nursing.ID, rn) // fails the test if the statement is refused
		var seen int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM persons WHERE id = $1", id).Scan(&seen); err != nil || seen != 1 {
			t.Fatalf("the person inside the transaction: %d rows, error %v; want 1 row", seen, err)
		}
		if err := tx.Commit(ctx); !violated(err, "23514", "persons_home_required") {
			t.Errorf("COMMIT: error = %v, want 23514 persons_home_required", err)
		}
		q9NotStored(t, pool, f.org.ID, "D001")
	})

	for i, set := range []string{"SET CONSTRAINTS ALL IMMEDIATE", "SET CONSTRAINTS persons_home_required IMMEDIATE"} {
		staffID := fmt.Sprintf("D1%02d", i)
		t.Run("AC-05/a person alone is refused when "+set+" runs the check", func(t *testing.T) {
			tx := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
			insertBarePerson(t, tx, staffID, f.nursing.ID, rn)
			if _, err := tx.Exec(ctx, set); !violated(err, "23514", "persons_home_required") {
				t.Errorf("%s: error = %v, want 23514 persons_home_required", set, err)
			}
			_ = tx.Commit(ctx) // the transaction is aborted, so this rolls it back
			q9NotStored(t, pool, f.org.ID, staffID)
		})
	}

	refusedAtTheirStatement := []struct {
		name, staffID, sql string
		args               []any
	}{
		{"AC-05/under SET CONSTRAINTS ALL IMMEDIATE, a person alone is refused at their statement", "D201",
			"INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ($1, 'Nurse', $2, $3)",
			[]any{"D201", f.nursing.ID, rn}},
		{"AC-05/under SET CONSTRAINTS ALL IMMEDIATE, a person with only a secondary unit in one statement is refused", "D202", `
			WITH p AS (INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ($1, 'Nurse', $2, $3) RETURNING id)
			INSERT INTO memberships (person_id, unit_id, is_home) SELECT id, $4, false FROM p`,
			[]any{"D202", f.nursing.ID, rn, f.ward5B.ID}},
	}
	for _, c := range refusedAtTheirStatement {
		t.Run(c.name, func(t *testing.T) {
			statementErr := errors.New("the statement did not run")
			err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
					return err
				}
				_, statementErr = tx.Exec(ctx, c.sql, c.args...)
				return statementErr
			})
			if !violated(statementErr, "23514", "persons_home_required") {
				t.Errorf("the statement: error = %v, want 23514 persons_home_required (transaction: %v)", statementErr, err)
			}
			q9NotStored(t, pool, f.org.ID, c.staffID)
		})
	}

	t.Run("AC-05/under SET CONSTRAINTS ALL IMMEDIATE, a person and their home unit in one statement pass", func(t *testing.T) {
		var id string
		err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
				return err
			}
			return tx.QueryRow(ctx, insertPersonSQL, "D301", "Nurse D301", f.nursing.ID, rn, f.ward5A.ID).Scan(&id)
		})
		if err != nil {
			t.Fatalf("error = %v, want the person committed", err)
		}
		if got, want := q9Memberships(t, pool, f.org.ID, id), []q9Membership{{f.ward5A.ID, true}}; !slices.Equal(got, want) {
			t.Errorf("memberships = %+v, want %+v", got, want)
		}
	})
}

// AC-05: deleting a person deletes their memberships, home and secondary,
// and no one else's, even in the same units.
func TestAC05DeletingAPersonDeletesOnlyTheirMemberships(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	ann := q9Person(t, pool, f, "A001", f.ward5A.ID, f.ward5B.ID)
	bea := q9Person(t, pool, f, "B001", f.ward5A.ID, f.ward5B.ID)
	cat := q9Person(t, pool, f, "C001", f.ward5B.ID, f.ward5A.ID)

	err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM persons WHERE id = $1", ann)
		if err == nil && tag.RowsAffected() != 1 {
			t.Errorf("deleted %d people, want 1", tag.RowsAffected())
		}
		return err
	})
	if err != nil {
		t.Fatalf("delete Ann: error = %v, want the deletion committed", err)
	}
	for _, c := range []struct {
		name, id string
		want     []q9Membership
	}{
		{"Ann", ann, nil},
		{"Bea", bea, []q9Membership{{f.ward5A.ID, true}, {f.ward5B.ID, false}}},
		{"Cat", cat, []q9Membership{{f.ward5B.ID, true}, {f.ward5A.ID, false}}},
	} {
		if got := q9Memberships(t, pool, f.org.ID, c.id); !slices.Equal(got, c.want) {
			t.Errorf("AC-05: %s's memberships after Ann was deleted = %+v, want %+v", c.name, got, c.want)
		}
	}
	if got := staffIDsOf(t, pool, f.org.ID); !slices.Equal(got, []string{"B001", "C001"}) {
		t.Errorf("stored staff IDs = %v, want [B001 C001]", got)
	}
}

// AC-05: the home check refuses to judge a person once the transaction is
// scoped to no organisation, or to one that does not exist, rather than find
// no person or no membership there. (The developer's test covers another
// organisation that exists.)
func TestAC05TheHomeCheckFailsClosedOnceTheTransactionLeavesTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	rn := f.nursing.Ranks[1].ID
	id := q9Person(t, pool, f, "N001", f.ward5A.ID)
	homeIn5A := []q9Membership{{f.ward5A.ID, true}}

	scopes := map[string]string{"no organisation": "", "an organisation that does not exist": testdb.NewID(t, pool)}
	// Each write takes the subtest's t, so a fixture failure fails that
	// subtest.
	writes := map[string]func(t *testing.T, tx pgx.Tx) error{
		"a new person with their home unit": func(t *testing.T, tx pgx.Tx) error {
			insertPerson(t, tx, "Z001", f.nursing.ID, rn, f.ward5A.ID)
			return nil
		},
		"a deleted home membership": func(_ *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "DELETE FROM memberships WHERE person_id = $1", id)
			return err
		},
		"a home membership made secondary": func(_ *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE memberships SET is_home = false WHERE person_id = $1", id)
			return err
		},
	}
	for scope, scopeID := range scopes {
		for what, write := range writes {
			t.Run(fmt.Sprintf("AC-05/%s, then scoped to %s, cannot commit", what, scope), func(t *testing.T) {
				err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
					if err := write(t, tx); err != nil {
						return err
					}
					_, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", scopeID)
					return err
				})
				if !violated(err, "23514", "persons_home_required") {
					t.Errorf("error = %v, want 23514 persons_home_required", err)
				}
				if got := q9Memberships(t, pool, f.org.ID, id); !slices.Equal(got, homeIn5A) {
					t.Errorf("N001's memberships = %+v, want unchanged: %+v", got, homeIn5A)
				}
				q9NotStored(t, pool, f.org.ID, "Z001")
			})
		}
	}
}

// AC-05: a person is a member of a unit once: the same secondary membership
// twice, in two statements or in one, and the home membership twice, are
// refused by a key.
func TestAC05TheSameMembershipCannotBeStoredTwice(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	insertMembership := "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, $3)"

	cases := []struct {
		name        string
		run         func(tx pgx.Tx, id string) error
		constraints []string
	}{
		{"AC-05/the same secondary membership twice is refused", func(tx pgx.Tx, id string) error {
			if _, err := tx.Exec(ctx, insertMembership, id, f.ward5B.ID, false); err != nil {
				return fmt.Errorf("the first: %w", err)
			}
			_, err := tx.Exec(ctx, insertMembership, id, f.ward5B.ID, false)
			return err
		}, []string{"memberships_pkey"}},
		{"AC-05/the same secondary membership twice in one statement is refused", func(tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false), ($1, $2, false)", id, f.ward5B.ID)
			return err
		}, []string{"memberships_pkey"}},
		// Both keys refuse it; which reports it is PostgreSQL's choice.
		{"AC-05/the home membership twice is refused", func(tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, insertMembership, id, f.ward5A.ID, true)
			return err
		}, []string{"memberships_pkey", "memberships_one_home"}},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			id := q9Person(t, pool, f, fmt.Sprintf("M%03d", i), f.ward5A.ID)
			err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error { return c.run(tx, id) })
			if !slices.ContainsFunc(c.constraints, func(k string) bool { return violated(err, "23505", k) }) {
				t.Errorf("error = %v, want 23505 by one of %v", err, c.constraints)
			}
			if got, want := q9Memberships(t, pool, f.org.ID, id), []q9Membership{{f.ward5A.ID, true}}; !slices.Equal(got, want) {
				t.Errorf("memberships = %+v, want unchanged: %+v", got, want)
			}
		})
	}
}

// AC-03: a rank or track no person has can be deleted, the track with its
// ranks, while the rank and track a person has still cannot.
func TestAC03RanksAndTracksNoPersonHasCanBeDeleted(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	pn, rn := f.nursing.Ranks[0].ID, f.nursing.Ranks[1].ID
	nurse := q9Person(t, pool, f, "N001", f.ward5A.ID) // an RN of Nursing
	before := get(t, pool, f.org.ID, nurse)

	// ids returns the IDs query finds in a transaction of the organisation.
	ids := func(t *testing.T, query string, args ...any) []string {
		t.Helper()
		var got []string
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, query, args...)
			if err != nil {
				return err
			}
			got, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
		return got
	}

	t.Run("AC-03/a rank no person has can be deleted", func(t *testing.T) {
		err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, "DELETE FROM ranks WHERE id = $1", pn)
			if err == nil && tag.RowsAffected() != 1 {
				t.Errorf("deleted %d ranks, want 1", tag.RowsAffected())
			}
			return err
		})
		if err != nil {
			t.Fatalf("error = %v, want the deletion committed", err)
		}
		if got := ids(t, "SELECT id::text FROM ranks WHERE track_id = $1", f.nursing.ID); !slices.Equal(got, []string{rn}) {
			t.Errorf("Nursing's ranks = %v, want only RN %s", got, rn)
		}
	})
	t.Run("AC-03/a track no person has can be deleted, with its ranks", func(t *testing.T) {
		err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, "DELETE FROM tracks WHERE id = $1", f.medTrack.ID)
			if err == nil && tag.RowsAffected() != 1 {
				t.Errorf("deleted %d tracks, want 1", tag.RowsAffected())
			}
			return err
		})
		if err != nil {
			t.Fatalf("error = %v, want the deletion committed", err)
		}
		if got := ids(t, "SELECT id::text FROM tracks WHERE id = $1 UNION ALL SELECT id::text FROM ranks WHERE track_id = $1", f.medTrack.ID); len(got) != 0 {
			t.Errorf("Medicine's track and ranks = %v, want none", got)
		}
	})
	t.Run("AC-03/the rank and track a person has still cannot be deleted", func(t *testing.T) {
		for _, c := range []struct{ sql, id string }{
			{"DELETE FROM ranks WHERE id = $1", rn},
			{"DELETE FROM tracks WHERE id = $1", f.nursing.ID},
		} {
			err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, c.sql, c.id)
				return err
			})
			if !violated(err, "23503", "persons_rank_in_track") && !violated(err, "23503", "persons_track_fk") {
				t.Errorf("%s: error = %v, want 23503 by persons_rank_in_track or persons_track_fk", c.sql, err)
			}
		}
	})
	if got := get(t, pool, f.org.ID, nurse); !reflect.DeepEqual(got, before) {
		t.Errorf("the nurse after the deletions = %+v, want unchanged: %+v", got, before)
	}
}

// AC-58: the writes of persons and memberships the developer's test does not
// try refuse another organisation's track, unit or person exactly as an ID
// that exists nowhere: same SQLSTATE, constraint and every other field but
// the ID. Each write's transaction is committed when the database accepts it,
// and both organisations are checked unchanged at the end.
func TestAC58AnotherOrganisationsIDsAreRefusedAsUnusedOnesInTheOtherWrites(t *testing.T) {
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
	n := 0
	aPerson := func(t *testing.T, tx pgx.Tx) string {
		t.Helper()
		n++
		return insertPerson(t, tx, fmt.Sprintf("A%03d", n), a.nursing.ID, aRN, a.ward5A.ID)
	}

	cases := []struct {
		name, others string
		write        func(t *testing.T, tx pgx.Tx, id string) error
		constraints  []string
	}{
		{"AC-58/a person cannot be given a secondary membership in another organisation's unit", b.ward5B.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				_, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", aPerson(t, tx), id)
				return err
			}, []string{"memberships_unit_fk"}},
		{"AC-58/a person's track alone cannot become another organisation's", b.nursing.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				_, err := tx.Exec(ctx, "UPDATE persons SET track_id = $2 WHERE id = $1", aPerson(t, tx), id)
				return err
			}, []string{"persons_track_fk", "persons_rank_in_track"}},
		{"AC-58/another organisation's person cannot be given a membership in its own unit", bNurse.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				_, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", id, b.org.RootUnitID)
				return err
			}, []string{"memberships_person_fk", "memberships_unit_fk"}},
		{"AC-58/a person cannot be added with another organisation's track, rank and home unit", b.nursing.ID,
			func(t *testing.T, tx pgx.Tx, id string) error {
				n++
				_, err := tx.Exec(ctx, insertPersonSQL, fmt.Sprintf("A%03d", n), "Nurse", id, bRN, b.ward5A.ID)
				return err
			}, []string{"persons_track_fk", "persons_rank_in_track", "memberships_unit_fk"}},
	}
	for _, c := range cases {
		t.Run(c.name+", refused as for an unused ID", func(t *testing.T) {
			unused := testdb.NewID(t, pool)
			errOther := db.InOrg(ctx, pool, a.org.ID, func(tx pgx.Tx) error { return c.write(t, tx, c.others) })
			errNone := db.InOrg(ctx, pool, a.org.ID, func(tx pgx.Tx) error { return c.write(t, tx, unused) })
			for _, err := range []error{errOther, errNone} {
				if !slices.ContainsFunc(c.constraints, func(k string) bool { return violated(err, "23503", k) }) {
					t.Errorf("error = %v, want 23503 by one of %v", err, c.constraints)
				}
			}
			if other, none := describeError(errOther, c.others), describeError(errNone, unused); other != none {
				t.Errorf("the errors differ beyond the ID\nanother organisation's ID: %s\nunused ID:                 %s", other, none)
			}
		})
	}

	if got := staffIDsOf(t, pool, a.org.ID); len(got) != 0 {
		t.Errorf("Hospital A's staff IDs after the refusals = %v, want none", got)
	}
	if got := get(t, pool, b.org.ID, bNurse.ID); !reflect.DeepEqual(got, bBefore) {
		t.Errorf("Hospital B's nurse after Hospital A's attempts = %+v, want unchanged: %+v", got, bBefore)
	}
}

// AC-58: a transaction scoped to no organisation, or to one that does not
// exist, sees no person or membership, reaches none with an UPDATE or DELETE,
// and can insert neither. Each transaction is committed when the database
// accepts what it does, and the organisation's people are checked unchanged.
func TestAC58OutsideAnOrganisationPeopleAreInvisibleAndCannotBeWritten(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	rn := f.nursing.Ranks[1].ID
	nurse := q9Person(t, pool, f, "N001", f.ward5A.ID, f.ward5B.ID)
	before := get(t, pool, f.org.ID, nurse)

	scopes := []struct {
		name string
		// orgID scopes the transaction; "" leaves it unscoped.
		orgID string
		// refused reports whether err is the refusal of an insert.
		refused func(err error) bool
		show    string
	}{
		{"AC-58/no organisation", "", rowLevelSecurityRefused, "a row-level security refusal (42501)"},
		// Row-level security lets a row of the transaction's organisation in;
		// that organisation does not exist, so a foreign key refuses it.
		{"AC-58/an organisation that does not exist", testdb.NewID(t, pool), func(err error) bool {
			return rowLevelSecurityRefused(err) || sqlState(err, "23503")
		}, "a row-level security refusal (42501) or a foreign-key refusal (23503)"},
	}
	for _, s := range scopes {
		t.Run(s.name, func(t *testing.T) {
			// inScope runs fn in a transaction of the scope, committed if fn
			// returns nil.
			inScope := func(fn func(tx pgx.Tx) error) error {
				tx, err := pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = tx.Rollback(ctx) }() // after a commit this does nothing
				if s.orgID != "" {
					if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", s.orgID); err != nil {
						t.Fatal(err)
					}
				}
				if err := fn(tx); err != nil {
					return err
				}
				return tx.Commit(ctx)
			}

			err := inScope(func(tx pgx.Tx) error {
				for _, stmt := range []struct {
					sql  string
					args []any
				}{
					{"SELECT 1 FROM persons", nil},
					{"SELECT 1 FROM memberships", nil},
					{"SELECT 1 FROM persons WHERE id = $1", []any{nurse}},
					{"SELECT 1 FROM persons WHERE staff_id = 'N001'", nil},
					{"SELECT 1 FROM memberships WHERE person_id = $1", []any{nurse}},
					{"UPDATE persons SET name = 'Taken', active = false WHERE id = $1", []any{nurse}},
					{"UPDATE memberships SET is_home = NOT is_home WHERE person_id = $1", []any{nurse}},
					{"DELETE FROM memberships WHERE person_id = $1", []any{nurse}},
					{"DELETE FROM persons WHERE id = $1", []any{nurse}},
					{"DELETE FROM memberships", nil},
					{"DELETE FROM persons", nil},
				} {
					tag, err := tx.Exec(ctx, stmt.sql, stmt.args...)
					if err != nil {
						return fmt.Errorf("%s: %w", stmt.sql, err)
					}
					if tag.RowsAffected() != 0 {
						t.Errorf("%s reached %d rows, want 0", stmt.sql, tag.RowsAffected())
					}
				}
				return nil
			})
			if err != nil {
				t.Errorf("reads, updates and deletes: error = %v, want none, and no row reached", err)
			}

			for _, ins := range []struct {
				what, sql string
				args      []any
			}{
				{"a person", "INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ('Q001', 'Nurse', $1, $2)",
					[]any{f.nursing.ID, rn}},
				{"a person of the organisation, named", "INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ($1, 'Q001', 'Nurse', $2, $3)",
					[]any{f.org.ID, f.nursing.ID, rn}},
				{"a person with their home unit", insertPersonSQL, []any{"Q001", "Nurse", f.nursing.ID, rn, f.ward5A.ID}},
				{"a membership of the organisation's person", "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)",
					[]any{nurse, f.org.RootUnitID}},
			} {
				err := inScope(func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, ins.sql, ins.args...)
					return err
				})
				if !s.refused(err) {
					t.Errorf("insert %s: error = %v, want %s", ins.what, err, s.show)
				}
			}
		})
	}

	if got := get(t, pool, f.org.ID, nurse); !reflect.DeepEqual(got, before) {
		t.Errorf("the organisation's nurse = %+v, want unchanged: %+v", got, before)
	}
	if got := staffIDsOf(t, pool, f.org.ID); !slices.Equal(got, []string{"N001"}) {
		t.Errorf("the organisation's staff IDs = %v, want only N001", got)
	}
}

// AC-58: a person and a membership inserted without an org_id belong to the
// organisation the transaction is scoped to.
func TestAC58APersonAndTheirMembershipsTakeTheTransactionsOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	nurse := q9Person(t, pool, f, "N001", f.ward5A.ID, f.ward5B.ID)

	var personOrg string
	var membershipOrgs []string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT org_id::text FROM persons WHERE id = $1", nurse).Scan(&personOrg); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT org_id::text FROM memberships WHERE person_id = $1", nurse)
		if err != nil {
			return err
		}
		membershipOrgs, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if personOrg != f.org.ID {
		t.Errorf("the person's org_id = %s, want the organisation's %s", personOrg, f.org.ID)
	}
	if want := []string{f.org.ID, f.org.ID}; !slices.Equal(membershipOrgs, want) {
		t.Errorf("the memberships' org_id = %v, want %v", membershipOrgs, want)
	}
}

// AC-05, AC-58: a staff ID cannot change to one another person of the
// organisation has, and can change to one only another organisation uses.
func TestAC05AStaffIDCannotChangeToOneTheOrganisationUses(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newFixture(t, pool), newFixture(t, pool)
	q9Person(t, pool, a, "N001", a.ward5A.ID)
	n2 := q9Person(t, pool, a, "N002", a.ward5A.ID)
	q9Person(t, pool, b, "B001", b.ward5A.ID)

	t.Run("AC-05/a staff ID cannot change to one another person of the organisation has", func(t *testing.T) {
		err := db.InOrg(ctx, pool, a.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE persons SET staff_id = 'N001' WHERE id = $1", n2)
			return err
		})
		if !violated(err, "23505", "persons_staff_id_unique") {
			t.Errorf("error = %v, want 23505 persons_staff_id_unique", err)
		}
		if got := staffIDsOf(t, pool, a.org.ID); !slices.Equal(got, []string{"N001", "N002"}) {
			t.Errorf("staff IDs = %v, want unchanged: [N001 N002]", got)
		}
	})
	t.Run("AC-58/a staff ID can change to one only another organisation uses", func(t *testing.T) {
		err := db.InOrg(ctx, pool, a.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE persons SET staff_id = 'B001' WHERE id = $1", n2)
			return err
		})
		if err != nil {
			t.Fatalf("error = %v, want the change committed", err)
		}
		if got := staffIDsOf(t, pool, a.org.ID); !slices.Equal(got, []string{"B001", "N001"}) {
			t.Errorf("Hospital A's staff IDs = %v, want [B001 N001]", got)
		}
	})
	if got := staffIDsOf(t, pool, b.org.ID); !slices.Equal(got, []string{"B001"}) {
		t.Errorf("Hospital B's staff IDs = %v, want unchanged: [B001]", got)
	}
}

// AC-05: whether a person is added or changed, the database refuses a
// missing or empty staff ID, one that is only blank, and one with a blank,
// control or listed format character anywhere in it: first, inside or last;
// and a missing name, or one that is only blank. It accepts the same staff ID
// and name without those characters, and a name with a blank inside.
func TestAC05TheDatabaseRefusesBlankStaffIDsAndNames(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	rn := f.nursing.Ranks[1].ID

	// The characters migration 0004 says no staff ID may hold anywhere and
	// that no name may consist of: ASCII whitespace and the other blanks of the
	// name checks.
	blanks := []rune{' ', '\t', '\n', '\v', '\f', '\r', 0x85, 0xA0, 0x1680, 0x180E, 0x2000, 0x2005, 0x200A,
		0x200B, 0x2028, 0x2029, 0x202F, 0x205F, 0x2060, 0x3000, 0xFEFF}
	// The control characters persons_staff_id_one_word also refuses. They are
	// not blank, so the name checks let a name hold them.
	controls := []rune{0x01, 0x08, 0x1B, 0x1F, 0x7F, 0x80, 0x9F}
	// The invisible format characters persons_staff_id_one_word also refuses,
	// with the ends of each range the migration lists: U+00AD, U+200C to
	// U+200F, U+202A to U+202E, U+2061 to U+2064 and U+2066 to U+206F. They
	// are not blank either. The format characters the migration leaves to
	// CleanStaffID, such as U+061C, are left out.
	formats := []rune{0xAD, 0x200C, 0x200D, 0x200E, 0x200F, 0x202A, 0x202E, 0x2061, 0x2064, 0x2066, 0x2069, 0x206F}

	type attempt struct {
		what           string
		staffID, name  any // nil writes NULL
		code           string
		constraints    []string // empty with a code: any constraint
		acceptedTarget bool     // the value is accepted
	}
	staffIDChecks := []string{"persons_staff_id_check", "persons_staff_id_one_word"}
	var staffIDs []attempt
	staffIDs = append(staffIDs,
		attempt{what: "a NULL staff ID", staffID: nil, name: "Nurse Ann", code: "23502"},
		attempt{what: "an empty staff ID", staffID: "", name: "Nurse Ann", code: "23514", constraints: []string{"persons_staff_id_check"}},
		attempt{what: "a staff ID of every blank", staffID: string(blanks), name: "Nurse Ann", code: "23514", constraints: staffIDChecks},
	)
	for _, c := range slices.Concat(blanks, controls, formats) {
		s := string(c)
		for _, at := range []struct{ where, id string }{
			{"alone", s}, {"twice", s + s}, {"first", s + "N001"}, {"inside", "N0" + s + "01"}, {"last", "N001" + s},
		} {
			staffIDs = append(staffIDs, attempt{what: fmt.Sprintf("U+%04X %s in a staff ID", c, at.where),
				staffID: at.id, name: "Nurse Ann", code: "23514", constraints: staffIDChecks})
		}
	}
	staffIDs = append(staffIDs, attempt{what: "the staff ID N001", staffID: "N001", name: "Nurse Ann", acceptedTarget: true})

	var nameAttempts []attempt
	nameAttempts = append(nameAttempts,
		attempt{what: "a NULL name", staffID: "N001", name: nil, code: "23502"},
		attempt{what: "an empty name", staffID: "N001", name: "", code: "23514", constraints: []string{"persons_name_check"}},
		attempt{what: "a name of every blank", staffID: "N001", name: string(blanks), code: "23514", constraints: []string{"persons_name_check"}},
	)
	for _, c := range blanks {
		nameAttempts = append(nameAttempts,
			attempt{what: fmt.Sprintf("a name of U+%04X alone", c), staffID: "N001", name: string(c), code: "23514", constraints: []string{"persons_name_check"}},
			attempt{what: fmt.Sprintf("a name of U+%04X three times", c), staffID: "N001", name: string([]rune{c, c, c}), code: "23514", constraints: []string{"persons_name_check"}},
			attempt{what: fmt.Sprintf("a name with U+%04X inside", c), staffID: "N001", name: "Nurse" + string(c) + "Ann", acceptedTarget: true},
		)
	}

	for _, group := range []struct {
		name     string
		attempts []attempt
	}{
		{"AC-05/staff IDs", staffIDs},
		{"AC-05/names", nameAttempts},
	} {
		t.Run(group.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
				target := insertPerson(t, tx, "T001", f.nursing.ID, rn, f.ward5A.ID)
				for _, a := range group.attempts {
					for _, how := range []string{"added", "changed"} {
						sp, err := tx.Begin(ctx)
						if err != nil {
							return err
						}
						var writeErr error
						if how == "added" {
							_, writeErr = sp.Exec(ctx, insertPersonSQL, a.staffID, a.name, f.nursing.ID, rn, f.ward5A.ID)
						} else {
							_, writeErr = sp.Exec(ctx, "UPDATE persons SET staff_id = $2, name = $3 WHERE id = $1", target, a.staffID, a.name)
						}
						if err := sp.Rollback(ctx); err != nil {
							return err
						}
						switch {
						case a.acceptedTarget && writeErr != nil:
							t.Errorf("%s, %s: error = %v, want it accepted", a.what, how, writeErr)
						case a.acceptedTarget:
						case len(a.constraints) == 0 && !sqlState(writeErr, a.code):
							t.Errorf("%s, %s: error = %v, want SQLSTATE %s", a.what, how, writeErr, a.code)
						case len(a.constraints) > 0 && !slices.ContainsFunc(a.constraints, func(k string) bool { return violated(writeErr, a.code, k) }):
							t.Errorf("%s, %s: error = %v, want %s by one of %v", a.what, how, writeErr, a.code, a.constraints)
						}
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	if got := staffIDsOf(t, pool, f.org.ID); len(got) != 0 {
		t.Errorf("stored staff IDs = %v, want none: every case was rolled back", got)
	}
}
