package people_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// Tests of migration 0004 itself, through plain SQL as the application role.

// persons.name and persons.staff_id have the same visible-character check as
// orgs.name, whose own tests prove it under every locale.
func TestPersonNameAndStaffIDChecksAreTheOrgNameCheck(t *testing.T) {
	pool := testdb.New(t)
	var orgCheck, nameCheck, staffIDCheck string
	err := pool.QueryRow(context.Background(), `
		SELECT (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'orgs'::regclass AND conname = 'orgs_name_check'),
		       (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'persons'::regclass AND conname = 'persons_name_check'),
		       (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'persons'::regclass AND conname = 'persons_staff_id_check')`,
	).Scan(&orgCheck, &nameCheck, &staffIDCheck)
	if err != nil {
		t.Fatal(err)
	}
	if nameCheck != orgCheck {
		t.Errorf("persons_name_check = %s\nwant orgs_name_check = %s", nameCheck, orgCheck)
	}
	if want := strings.NewReplacer("(name,", "(staff_id,", "(name)", "(staff_id)").Replace(orgCheck); staffIDCheck != want || want == orgCheck {
		t.Errorf("persons_staff_id_check = %s\nwant orgs_name_check on staff_id = %s", staffIDCheck, want)
	}
}

// persons.name holds at most names.MaxLength characters and persons.staff_id
// at most people.MaxStaffIDLength, the caps Create applies, however many bytes
// each character takes.
func TestPersonNamesAndStaffIDsHaveAMaximumLength(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	columns := []struct {
		column, constraint string
		max                int
	}{
		{"name", "persons_name_length", names.MaxLength},
		{"staff_id", "persons_staff_id_length", people.MaxStaffIDLength},
	}
	for _, col := range columns {
		writes := map[string]func(t *testing.T, tx pgx.Tx, value string) error{
			"add a person": func(_ *testing.T, tx pgx.Tx, value string) error {
				staffID, name := "N001", "Nurse Ann"
				if col.column == "name" {
					name = value
				} else {
					staffID = value
				}
				_, err := tx.Exec(ctx, insertPersonSQL, staffID, name, f.nursing.ID, f.nursing.Ranks[0].ID, f.ward5A.ID)
				return err
			},
			"change a person": func(t *testing.T, tx pgx.Tx, value string) error {
				id := insertPerson(t, tx, "N001", f.nursing.ID, f.nursing.Ranks[0].ID, f.ward5A.ID)
				_, err := tx.Exec(ctx, fmt.Sprintf("UPDATE persons SET %s = $2 WHERE id = $1", col.column), id, value)
				return err
			},
		}
		for _, letter := range []string{"a", "ก", "\U0001F600"} { // 1, 3 and 4 bytes
			longest := strings.Repeat(letter, col.max)
			for what, write := range writes {
				t.Run(fmt.Sprintf("%s: %s with %+q", col.column, what, letter), func(t *testing.T) {
					err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error { return write(t, tx, longest) })
					if err != nil {
						t.Errorf("%d characters: error = %v, want none", col.max, err)
					}
					err = testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error { return write(t, tx, longest+letter) })
					if !testdb.Violated(err, "23514", col.constraint) {
						t.Errorf("%d characters: error = %v, want 23514 %s", col.max+1, err, col.constraint)
					}
				})
			}
		}
	}
}

// The staff ID checks of migration 0004 refuse, anywhere in a staff ID, the
// control characters, the characters the name checks treat as blank, and the
// invisible format characters the migration lists, and nothing else, whatever
// the locale. Every staff ID they refuse, CleanStaffID refuses too, so Create
// refuses it itself, before the database is reached. The checks are
// evaluated, as the table evaluates them, on a staff ID of each code point
// between two letters.
func TestEveryCodePointTheStaffIDChecksRefuseIsRefusedByCleanStaffID(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	var checks string
	if err := pool.QueryRow(ctx, `
		SELECT string_agg('(' || pg_get_expr(conbin, conrelid) || ')', ' AND ' ORDER BY conname)
		FROM pg_constraint
		WHERE conrelid = 'persons'::regclass AND contype = 'c' AND conname IN
		      ('persons_staff_id_check', 'persons_staff_id_length', 'persons_staff_id_one_word')`,
	).Scan(&checks); err != nil {
		t.Fatal(err)
	}
	var refused []int32
	if err := pool.QueryRow(ctx, `
		SELECT array_agg(c ORDER BY c) FILTER (WHERE NOT (`+checks+`))
		FROM generate_series(1, 1114111) AS c, LATERAL (SELECT 'N' || chr(c) || '1' AS staff_id) s
		WHERE c NOT BETWEEN 55296 AND 57343`, // surrogates are no characters
	).Scan(&refused); err != nil {
		t.Fatal(err)
	}

	// What the migration says it refuses: U+0001 to U+0020, U+007F to U+00A0,
	// the other characters the name checks treat as blank (U+1680, U+180E,
	// U+2000 to U+200B, U+2028, U+2029, U+202F, U+205F, U+2060, U+3000 and
	// U+FEFF), and the format characters U+00AD, U+200C to U+200F, U+202A to
	// U+202E, U+2061 to U+2064 and U+2066 to U+206F.
	var want []int32
	for _, r := range [][2]int32{{1, 32}, {127, 160}, {173, 173}, {5760, 5760}, {6158, 6158}, {8192, 8207},
		{8232, 8239}, {8287, 8292}, {8294, 8303}, {12288, 12288}, {65279, 65279}} {
		for c := r[0]; c <= r[1]; c++ {
			want = append(want, c)
		}
	}
	if !slices.Equal(refused, want) {
		t.Errorf("the staff ID checks refuse the code points\n%v\nwant\n%v", refused, want)
	}
	for _, c := range refused {
		if _, err := people.CleanStaffID("N" + string(rune(c)) + "1"); !errors.Is(err, people.ErrInvalidStaffID) {
			t.Errorf("U+%04X: the staff ID checks refuse it, but CleanStaffID returns %v; want ErrInvalidStaffID", c, err)
		}
	}
}

// AC-03: the database keeps each person's rank one of their track's ranks,
// however the person is written, and keeps a track or rank a person has.
func TestAC03APersonsRankIsOneOfTheirTracksRanks(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	rn, intern := f.nursing.Ranks[1].ID, f.medTrack.Ranks[0].ID

	tests := []struct {
		name             string
		run              func(t *testing.T, tx pgx.Tx) error
		code, constraint string // empty code: accepted
	}{
		{"AC-03/a person with a rank of their track is accepted", func(t *testing.T, tx pgx.Tx) error {
			insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID)
			return nil
		}, "", ""},
		{"AC-03/a person with a rank of another track is refused", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertPersonSQL, "N001", "Nurse Ann", f.nursing.ID, intern, f.ward5A.ID)
			return err
		}, "23503", "persons_rank_in_track"},
		{"AC-03/a person's rank cannot change to another track's", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE persons SET rank_id = $2 WHERE id = $1", insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID), intern)
			return err
		}, "23503", "persons_rank_in_track"},
		{"AC-03/a person's track cannot change without their rank", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE persons SET track_id = $2 WHERE id = $1", insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID), f.medTrack.ID)
			return err
		}, "23503", "persons_rank_in_track"},
		{"AC-03/a person's track and rank can change together", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE persons SET track_id = $2, rank_id = $3 WHERE id = $1",
				insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID), f.medTrack.ID, intern)
			return err
		}, "", ""},
		{"AC-03/a person needs a track", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertPersonSQL, "N001", "Nurse Ann", nil, rn, f.ward5A.ID)
			return err
		}, "23502", ""},
		{"AC-03/a person needs a rank", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertPersonSQL, "N001", "Nurse Ann", f.nursing.ID, nil, f.ward5A.ID)
			return err
		}, "23502", ""},
		{"AC-03/a rank a person has cannot be deleted", func(t *testing.T, tx pgx.Tx) error {
			insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID)
			_, err := tx.Exec(ctx, "DELETE FROM ranks WHERE id = $1", rn)
			return err
		}, "23503", "persons_rank_in_track"},
		{"AC-03/a track a person has cannot be deleted", func(t *testing.T, tx pgx.Tx) error {
			insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID)
			_, err := tx.Exec(ctx, "DELETE FROM tracks WHERE id = $1", f.nursing.ID)
			return err
		}, "23503", ""},
		{"two people of an organisation cannot share a staff ID", func(t *testing.T, tx pgx.Tx) error {
			insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID)
			_, err := tx.Exec(ctx, insertPersonSQL, "N001", "Nurse Bea", f.nursing.ID, rn, f.ward5B.ID)
			return err
		}, "23505", "persons_staff_id_unique"},
		{"AC-05/staff IDs that differ only in case are one staff ID", func(t *testing.T, tx pgx.Tx) error {
			insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID)
			_, err := tx.Exec(ctx, insertPersonSQL, "n001", "Nurse Bea", f.nursing.ID, rn, f.ward5B.ID)
			return err
		}, "23505", "persons_staff_id_key_unique"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error { return tc.run(t, tx) })
			switch {
			case tc.code == "" && err != nil:
				t.Errorf("error = %v, want none", err)
			case tc.code != "" && tc.constraint == "" && !testdb.SQLState(err, tc.code):
				t.Errorf("error = %v, want SQLSTATE %s", err, tc.code)
			case tc.constraint != "" && !testdb.Violated(err, tc.code, tc.constraint):
				t.Errorf("error = %v, want %s %s", err, tc.code, tc.constraint)
			}
		})
	}
}

// AC-05: every person has exactly one home unit once a transaction commits:
// a second home unit is refused at once (memberships_one_home), and a
// transaction that would leave a person with none fails to commit
// (persons_home_required). A home can move to another unit, and a person
// deleted takes their memberships along. Each case commits, so a refusal
// that let the commit through would show in what is stored.
func TestAC05EachPersonHasExactlyOneHomeUnit(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	rn := f.nursing.Ranks[1].ID
	n := 0
	// person commits a new person with their home in Ward 5A and returns
	// their ID.
	person := func(t *testing.T) string {
		t.Helper()
		n++
		var id string
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			id = insertPerson(t, tx, fmt.Sprintf("N%03d", n), f.nursing.ID, rn, f.ward5A.ID)
			return nil
		})
		return id
	}

	type membership struct {
		unit string
		home bool
	}
	// memberships returns the committed memberships of person id.
	memberships := func(t *testing.T, id string) []membership {
		t.Helper()
		var ms []membership
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, "SELECT unit_id::text, is_home FROM memberships WHERE person_id = $1 ORDER BY is_home DESC, unit_id", id)
			if err != nil {
				return err
			}
			ms, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (membership, error) {
				var m membership
				err := row.Scan(&m.unit, &m.home)
				return m, err
			})
			return err
		})
		return ms
	}
	homeIn5A := []membership{{f.ward5A.ID, true}}

	tests := []struct {
		name string
		// run writes in a transaction of the organisation, which is then
		// committed; id is a committed person with their home in Ward 5A.
		run        func(t *testing.T, tx pgx.Tx, id string) error
		constraint string       // empty: committed
		code       string       // the refusal's SQLSTATE
		want       []membership // the person's memberships afterwards; nil: the person is gone
	}{
		{"AC-05/a second home unit is refused", func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, true)", id, f.ward5B.ID)
			return err
		}, "memberships_one_home", "23505", homeIn5A},
		{"AC-05/a secondary unit cannot become a second home", func(t *testing.T, tx pgx.Tx, id string) error {
			if _, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", id, f.ward5B.ID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "UPDATE memberships SET is_home = true WHERE person_id = $1 AND unit_id = $2", id, f.ward5B.ID)
			return err
		}, "memberships_one_home", "23505", homeIn5A},
		{"AC-05/the home unit cannot also be a secondary unit", func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", id, f.ward5A.ID)
			return err
		}, "memberships_pkey", "23505", homeIn5A},
		{"AC-05/the home membership cannot be deleted", func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "DELETE FROM memberships WHERE person_id = $1", id)
			return err
		}, "persons_home_required", "23514", homeIn5A},
		{"AC-05/the home membership cannot become a secondary one", func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "UPDATE memberships SET is_home = false WHERE person_id = $1", id)
			return err
		}, "persons_home_required", "23514", homeIn5A},
		{"AC-05/the home membership cannot pass to another person", func(t *testing.T, tx pgx.Tx, id string) error {
			bare := insertBarePerson(t, tx, "X"+id[:8], f.nursing.ID, rn)
			_, err := tx.Exec(ctx, "UPDATE memberships SET person_id = $2 WHERE person_id = $1", id, bare)
			return err
		}, "persons_home_required", "23514", homeIn5A},
		{"AC-05/a home deleted and added back in one transaction is kept", func(t *testing.T, tx pgx.Tx, id string) error {
			if _, err := tx.Exec(ctx, "DELETE FROM memberships WHERE person_id = $1", id); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, true)", id, f.ward5B.ID)
			return err
		}, "", "", []membership{{f.ward5B.ID, true}}},
		{"AC-05/the home can move to another unit", func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "UPDATE memberships SET unit_id = $2 WHERE person_id = $1 AND is_home", id, f.ward5B.ID)
			return err
		}, "", "", []membership{{f.ward5B.ID, true}}},
		{"AC-05/a secondary unit can become the home, once the old home is not", func(t *testing.T, tx pgx.Tx, id string) error {
			for _, stmt := range []string{
				"INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)",
				"UPDATE memberships SET is_home = false WHERE person_id = $1 AND unit_id <> $2",
				"UPDATE memberships SET is_home = true WHERE person_id = $1 AND unit_id = $2",
			} {
				if _, err := tx.Exec(ctx, stmt, id, f.ward5B.ID); err != nil {
					return fmt.Errorf("%s: %w", stmt, err)
				}
			}
			return nil
		}, "", "", []membership{{f.ward5B.ID, true}, {f.ward5A.ID, false}}},
		{"AC-05/a secondary membership can be deleted", func(t *testing.T, tx pgx.Tx, id string) error {
			if _, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", id, f.ward5B.ID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "DELETE FROM memberships WHERE person_id = $1 AND NOT is_home", id)
			return err
		}, "", "", homeIn5A},
		{"AC-05/a person deleted takes their memberships along", func(t *testing.T, tx pgx.Tx, id string) error {
			if _, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)", id, f.ward5B.ID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "DELETE FROM persons WHERE id = $1", id)
			return err
		}, "", "", nil},
		{"AC-05/a unit with members cannot be deleted", func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "DELETE FROM units WHERE id = $1", f.ward5A.ID)
			return err
		}, "memberships_unit_fk", "23503", homeIn5A},
		// The check is deferred, so it holds under SET CONSTRAINTS too.
		{"AC-05/checked at once, the home membership still cannot be deleted", func(t *testing.T, tx pgx.Tx, id string) error {
			if _, err := tx.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "DELETE FROM memberships WHERE person_id = $1", id)
			return err
		}, "persons_home_required", "23514", homeIn5A},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := person(t)
			err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error { return tc.run(t, tx, id) })
			if tc.constraint == "" && err != nil {
				t.Errorf("error = %v, want the transaction committed", err)
			}
			if tc.constraint != "" && !testdb.Violated(err, tc.code, tc.constraint) {
				t.Errorf("error = %v, want %s %s", err, tc.code, tc.constraint)
			}
			if got := memberships(t, id); !slices.Equal(got, tc.want) {
				t.Errorf("memberships afterwards = %+v, want %+v", got, tc.want)
			}
		})
	}

	// A person added without a home membership, or with only a secondary
	// one, is refused at commit, and is not stored.
	t.Run("AC-05/a person needs a home unit to be committed", func(t *testing.T) {
		for what, run := range map[string]func(tx pgx.Tx) error{
			"no membership": func(tx pgx.Tx) error {
				insertBarePerson(t, tx, "Y001", f.nursing.ID, rn)
				return nil
			},
			"only a secondary membership": func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, false)",
					insertBarePerson(t, tx, "Y001", f.nursing.ID, rn), f.ward5B.ID)
				return err
			},
		} {
			err := db.InOrg(ctx, pool, f.org.ID, run)
			if !testdb.Violated(err, "23514", "persons_home_required") {
				t.Errorf("%s: error = %v, want 23514 persons_home_required", what, err)
			}
		}
		if got := staffIDsOf(t, pool, f.org.ID); slices.Contains(got, "Y001") {
			t.Errorf("stored staff IDs = %v, want no Y001", got)
		}
	})

	// The check reads only what row-level security shows the transaction, so
	// it refuses to judge a person of an organisation the transaction is no
	// longer scoped to, rather than miss their memberships.
	t.Run("AC-05/a transaction scoped to another organisation since cannot commit a person", func(t *testing.T) {
		other := newFixture(t, pool)
		id := person(t)
		for what, run := range map[string]func(tx pgx.Tx) error{
			"a new person": func(tx pgx.Tx) error {
				insertPerson(t, tx, "Z001", f.nursing.ID, rn, f.ward5A.ID)
				return nil
			},
			"a deleted home membership": func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "DELETE FROM memberships WHERE person_id = $1", id)
				return err
			},
		} {
			err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
				if err := run(tx); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", other.org.ID)
				return err
			})
			if !testdb.Violated(err, "23514", "persons_home_required") {
				t.Errorf("%s: error = %v, want 23514 persons_home_required", what, err)
			}
		}
		if got := memberships(t, id); !slices.Equal(got, homeIn5A) {
			t.Errorf("memberships of the person afterwards = %+v, want %+v", got, homeIn5A)
		}
		if got := staffIDsOf(t, pool, f.org.ID); slices.Contains(got, "Z001") {
			t.Errorf("stored staff IDs = %v, want no Z001", got)
		}
	})
}

// Create writes a person and their home in one statement, so it works when
// the caller checks every deferrable constraint at once.
func TestAC05CreateWorksWhenConstraintsAreCheckedAtOnce(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var p people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
			return err
		}
		var err error
		p, err = people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		return err
	})
	if got := get(t, pool, f.org.ID, p.ID); got.HomeUnitID != f.ward5A.ID {
		t.Errorf("stored person = %+v, want their home in Ward 5A", got)
	}
}

// AC-05: a person's ID never changes, so every reference to them, such as a
// membership, keeps naming them.
func TestAC05PersonIDsNeverChange(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	rn := f.nursing.Ranks[1].ID

	changes := map[string]func(t *testing.T, tx pgx.Tx, id string) error{
		"AC-05/a person's ID cannot change": func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "UPDATE persons SET id = $2 WHERE id = $1", id, testdb.NewID(t, pool))
			return err
		},
		"AC-05/every person's ID cannot change at once": func(t *testing.T, tx pgx.Tx, _ string) error {
			_, err := tx.Exec(ctx, "UPDATE persons SET id = gen_random_uuid()")
			return err
		},
		"AC-05/an upsert cannot change a person's ID": func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, `INSERT INTO persons (id, staff_id, name, track_id, rank_id) VALUES ($1, 'U001', 'Upsert', $2, $3)
				ON CONFLICT (org_id, id) DO UPDATE SET id = $4`, id, f.nursing.ID, rn, testdb.NewID(t, pool))
			return err
		},
		"AC-05/MERGE cannot change a person's ID": func(t *testing.T, tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "MERGE INTO persons p USING (SELECT $1::uuid AS id) s ON p.id = s.id WHEN MATCHED THEN UPDATE SET id = $2",
				id, testdb.NewID(t, pool))
			return err
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
				return change(t, tx, insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID))
			})
			if !testdb.Violated(err, "23514", "persons_id_immutable") {
				t.Errorf("error = %v, want 23514 persons_id_immutable", err)
			}
		})
	}
	t.Run("AC-05/a person can be written in place, with the same ID", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			id := insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID)
			for _, stmt := range []struct {
				sql  string
				args []any
			}{
				{"UPDATE persons SET id = id, name = 'Nurse Bea', active = false WHERE id = $1", []any{id}},
				// The same UUID in upper case: the value is compared, not the text.
				{"UPDATE persons SET id = $2::uuid WHERE id = $1", []any{id, strings.ToUpper(id)}},
			} {
				tag, err := tx.Exec(ctx, stmt.sql, stmt.args...)
				if err != nil {
					return fmt.Errorf("%s: %w", stmt.sql, err)
				}
				if tag.RowsAffected() != 1 {
					t.Errorf("%s changed %d rows, want 1", stmt.sql, tag.RowsAffected())
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("write in place: error = %v, want none", err)
		}
	})
}

// Every key of persons and memberships leads with org_id, as every key of a
// tenant table does, and every foreign key between tenant tables is composite
// with it, so a key reaches only the organisation's own rows. The rank of a
// person is keyed by their track. The organisation keys have the names the
// store maps.
func TestPeopleKeysLeadWithTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	rows, err := pool.Query(context.Background(), `
		SELECT c.conname, pg_get_constraintdef(c.oid)
		FROM pg_constraint c
		WHERE c.conrelid IN ('persons'::regclass, 'memberships'::regclass) AND c.contype IN ('p', 'u', 'f')
		UNION ALL
		SELECT i.indexrelid::regclass::text, pg_get_indexdef(i.indexrelid)
		FROM pg_index i
		WHERE i.indexrelid = 'memberships_one_home'::regclass`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var name, def string
		err := row.Scan(&name, &def)
		return name + ": " + def, err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{
		"memberships_one_home: CREATE UNIQUE INDEX memberships_one_home ON public.memberships USING btree (org_id, person_id) WHERE is_home",
		"memberships_org_id_fkey: FOREIGN KEY (org_id) REFERENCES orgs(id)",
		"memberships_person_fk: FOREIGN KEY (org_id, person_id) REFERENCES persons(org_id, id) ON DELETE CASCADE",
		"memberships_pkey: PRIMARY KEY (org_id, person_id, unit_id)",
		"memberships_unit_fk: FOREIGN KEY (org_id, unit_id) REFERENCES units(org_id, id)",
		"persons_org_id_fkey: FOREIGN KEY (org_id) REFERENCES orgs(id)",
		"persons_pkey: PRIMARY KEY (org_id, id)",
		"persons_rank_in_track: FOREIGN KEY (org_id, track_id, rank_id) REFERENCES ranks(org_id, track_id, id)",
		"persons_staff_id_key_unique: UNIQUE (org_id, staff_id_key)",
		"persons_staff_id_unique: UNIQUE (org_id, staff_id)",
		"persons_track_fk: FOREIGN KEY (org_id, track_id) REFERENCES tracks(org_id, id)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("keys of persons and memberships =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The trigger functions of migration 0004 run as their caller, so row-level
// security applies to what they read; the triggers fire in the application's
// sessions; and the application role can neither replace, drop nor switch
// them off.
func TestTheApplicationRoleCannotSwitchThePeopleTriggersOff(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	triggers := []struct{ table, name, function string }{
		{"persons", "persons_id_immutable", "persons_id_immutable"},
		{"persons", "persons_home_required", "persons_home_required"},
		{"memberships", "memberships_home_required", "persons_home_required"},
	}
	for _, trig := range triggers {
		var definer bool
		var enabled string
		if err := pool.QueryRow(ctx, `
			SELECT p.prosecdef, t.tgenabled::text
			FROM pg_trigger t JOIN pg_proc p ON p.oid = t.tgfoid
			WHERE t.tgrelid = $1::regclass AND t.tgname = $2 AND p.proname = $3`, trig.table, trig.name, trig.function,
		).Scan(&definer, &enabled); err != nil {
			t.Fatalf("trigger %s on %s calling %s(): %v", trig.name, trig.table, trig.function, err)
		}
		// O fires unless session_replication_role is replica, which the
		// application role cannot set, and A always. D never fires, and R
		// only when session_replication_role is replica, so neither does in
		// the application's sessions.
		if definer || (enabled != "O" && enabled != "A") {
			t.Errorf("trigger %s: SECURITY DEFINER = %v, tgenabled = %q; want SECURITY INVOKER, and O or A", trig.name, definer, enabled)
		}
	}

	var owner string
	if err := pool.QueryRow(ctx, "SELECT tableowner FROM pg_tables WHERE schemaname = 'public' AND tablename = 'persons'").Scan(&owner); err != nil {
		t.Fatalf("read the owner of persons: %v", err)
	}
	becomeOwner := pgx.Identifier{owner}.Sanitize()

	var stmts []string
	for _, trig := range triggers {
		stmts = append(stmts,
			fmt.Sprintf("ALTER TABLE %s DISABLE TRIGGER %s", trig.table, trig.name),
			// A replica trigger fires only when session_replication_role is
			// replica, so never in the application's sessions.
			fmt.Sprintf("ALTER TABLE %s ENABLE REPLICA TRIGGER %s", trig.table, trig.name),
			fmt.Sprintf("DROP TRIGGER %s ON %s", trig.name, trig.table),
			fmt.Sprintf("DROP FUNCTION %s() CASCADE", trig.function),
			fmt.Sprintf("ALTER FUNCTION %s() OWNER TO CURRENT_USER", trig.function),
			// A search path that puts the session's temporary tables first.
			fmt.Sprintf("ALTER FUNCTION %s() SET search_path = pg_temp, public", trig.function),
			fmt.Sprintf("CREATE OR REPLACE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$", trig.function),
		)
	}
	for _, table := range []string{"persons", "memberships"} {
		// Rows written to a child table are read through the parent, but fire
		// none of the parent's triggers.
		stmts = append(stmts, fmt.Sprintf("CREATE TEMP TABLE %s_child () INHERITS (%s)", table, table))
	}
	stmts = append(stmts,
		"SET LOCAL session_replication_role = replica",
		"SET ROLE "+becomeOwner,
		"SET LOCAL ROLE "+becomeOwner,
	)
	for _, stmt := range stmts {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt)
			return err
		})
		if !testdb.SQLState(err, "42501") || testdb.RowLevelSecurityRefused(err) {
			t.Errorf("%s: error = %v, want insufficient privilege (42501)", stmt, err)
		}
	}
}

// AC-05: persons_home_required names its tables with their schema, so a
// temporary table of the session, which an unqualified name would find
// first, cannot stand in for persons or memberships when it looks for a
// person's home. The check is deferred, so each case commits; a temporary
// table made ON COMMIT DROP is still there when the check runs at commit.
// Each case first proves that its temporary table is what an unqualified name
// finds.
func TestAC05ATemporaryTableCannotStandInForPersonsOrMemberships(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	rn := f.nursing.Ranks[1].ID
	var homed string // a committed person with their home in Ward 5A
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		homed = insertPerson(t, tx, "H001", f.nursing.ID, rn, f.ward5A.ID)
		return nil
	})
	const (
		fakeMemberships = "CREATE TEMP TABLE memberships (org_id uuid, person_id uuid, unit_id uuid, is_home boolean) ON COMMIT DROP"
		fakeHome        = "INSERT INTO pg_temp.memberships VALUES (current_org_id(), $1, $2, true)"
		fakePersons     = "CREATE TEMP TABLE persons (org_id uuid, id uuid) ON COMMIT DROP"
	)
	// homesFound counts the home memberships of person id that an
	// unqualified name finds.
	homesFound := func(tx pgx.Tx, id string) (n int, err error) {
		err = tx.QueryRow(ctx, "SELECT count(*) FROM memberships WHERE person_id = $1 AND is_home", id).Scan(&n)
		return n, err
	}

	cases := []struct {
		name string
		run  func(t *testing.T, tx pgx.Tx) error
	}{
		{"AC-05/a person whose only home is in a temporary memberships", func(t *testing.T, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, fakeMemberships); err != nil {
				return err
			}
			id := insertBarePerson(t, tx, "T001", f.nursing.ID, rn)
			if _, err := tx.Exec(ctx, fakeHome, id, f.ward5A.ID); err != nil {
				return err
			}
			if n, err := homesFound(tx, id); err != nil || n != 1 {
				t.Errorf("premise: memberships finds %d homes of the person (error %v), want the 1 in the temporary table", n, err)
			}
			return nil
		}},
		{"AC-05/a home deleted, with a stand-in in a temporary memberships", func(t *testing.T, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "DELETE FROM memberships WHERE person_id = $1", homed); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fakeMemberships); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fakeHome, homed, f.ward5A.ID); err != nil {
				return err
			}
			if n, err := homesFound(tx, homed); err != nil || n != 1 {
				t.Errorf("premise: memberships finds %d homes of the person (error %v), want the 1 in the temporary table", n, err)
			}
			return nil
		}},
		{"AC-05/a person without a home, hidden by an empty temporary persons", func(t *testing.T, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, fakePersons); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO public.persons (staff_id, name, track_id, rank_id) VALUES ('T003', 'Nurse T003', $1, $2)",
				f.nursing.ID, rn); err != nil {
				return err
			}
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM persons").Scan(&n); err != nil || n != 0 {
				t.Errorf("premise: persons finds %d people (error %v), want none: the empty temporary table", n, err)
			}
			return nil
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error { return c.run(t, tx) })
			if !testdb.Violated(err, "23514", "persons_home_required") {
				t.Errorf("error = %v, want the commit refused: 23514 persons_home_required", err)
			}
		})
	}

	if got := staffIDsOf(t, pool, f.org.ID); !slices.Equal(got, []string{"H001"}) {
		t.Errorf("stored staff IDs = %v, want only H001", got)
	}
	if got := get(t, pool, f.org.ID, homed); got.HomeUnitID != f.ward5A.ID {
		t.Errorf("H001 = %+v, want their home in Ward 5A kept", got)
	}
}

// insertPersonSQL adds a person ($1 staff ID, $2 name, $3 track, $4 rank)
// with their home unit ($5) in one statement, and returns the person's ID.
const insertPersonSQL = `
	WITH p AS (
		INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ($1, $2, $3, $4) RETURNING id
	)
	INSERT INTO memberships (person_id, unit_id, is_home) SELECT id, $5, true FROM p RETURNING person_id::text`

// insertPerson adds a person named after their staff ID, with their home
// unit, with plain SQL, and returns their ID.
func insertPerson(t *testing.T, tx pgx.Tx, staffID, trackID, rankID, homeUnitID string) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(context.Background(), insertPersonSQL, staffID, "Nurse "+staffID, trackID, rankID, homeUnitID).Scan(&id); err != nil {
		t.Fatalf("insert person %s: %v", staffID, err)
	}
	return id
}

// insertBarePerson adds a person without any membership, with plain SQL, and
// returns their ID. The transaction cannot commit unless it gives them a home
// unit.
func insertBarePerson(t *testing.T, tx pgx.Tx, staffID, trackID, rankID string) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(context.Background(),
		"INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ($1, $2, $3, $4) RETURNING id::text",
		staffID, "Nurse "+staffID, trackID, rankID,
	).Scan(&id); err != nil {
		t.Fatalf("insert person %s: %v", staffID, err)
	}
	return id
}
