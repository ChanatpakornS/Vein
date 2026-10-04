package track_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// Tests of migration 0003 itself, through plain SQL as the application role.
// Each case runs in a transaction that is rolled back.

// tracks.name and ranks.name have the same check as orgs.name, whose own
// tests prove it under every locale.
func TestTrackAndRankNameChecksAreTheOrgNameCheck(t *testing.T) {
	pool := testdb.New(t)
	var orgCheck, trackCheck, rankCheck string
	err := pool.QueryRow(context.Background(), `
		SELECT (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'orgs'::regclass AND conname = 'orgs_name_check'),
		       (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'tracks'::regclass AND conname = 'tracks_name_check'),
		       (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'ranks'::regclass AND conname = 'ranks_name_check')`,
	).Scan(&orgCheck, &trackCheck, &rankCheck)
	if err != nil {
		t.Fatal(err)
	}
	if trackCheck != orgCheck {
		t.Errorf("tracks_name_check = %s\nwant orgs_name_check = %s", trackCheck, orgCheck)
	}
	if rankCheck != orgCheck {
		t.Errorf("ranks_name_check = %s\nwant orgs_name_check = %s", rankCheck, orgCheck)
	}
}

func TestTrackAndRankNamesNeedAVisibleCharacter(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	tests := []struct {
		name    string
		value   string
		refused bool
	}{
		{"empty is refused", "", true},
		{"tabs and newlines are refused", " \t\n\r", true},
		{"a no-break space alone is refused", "\u00a0", true},
		{"a zero-width space alone is refused", "\u200b", true},
		{"a byte order mark alone is refused", "\ufeff", true},
		{"a name between tabs is accepted", "\tNursing\t", false},
		{"a Thai name is accepted", "พยาบาล", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(context.Background(), "INSERT INTO tracks (name) VALUES ($1)", tc.value)
				return err
			})
			if tc.refused != db.ConstraintViolated(err, "tracks_name_check") || (!tc.refused && err != nil) {
				t.Errorf("track %q: error = %v, want refused by tracks_name_check = %v", tc.value, err, tc.refused)
			}
			err = testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(context.Background(), "INSERT INTO ranks (track_id, name, level) VALUES ($1, $2, 1)",
					insertTrack(t, tx, "Nursing"), tc.value)
				return err
			})
			if tc.refused != db.ConstraintViolated(err, "ranks_name_check") || (!tc.refused && err != nil) {
				t.Errorf("rank %q: error = %v, want refused by ranks_name_check = %v", tc.value, err, tc.refused)
			}
		})
	}
}

// Every code point among Unicode's separators (Z), controls (Cc) and format
// characters (Cf) that tracks_name_check refuses as a whole name is one
// names.Clean treats as blank, so Create refuses every such name itself, with
// ErrEmptyName, before the database is reached. ranks_name_check is the same
// check (see above). U+0000 is left out: text cannot hold it, and names.Clean
// refuses it as invalid.
func TestEveryCodePointTheNameCheckRefusesIsBlankToNamesClean(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	var candidates []rune
	for _, table := range []*unicode.RangeTable{unicode.Z, unicode.Cc, unicode.Cf} {
		for _, r := range table.R16 {
			for c := rune(r.Lo); c <= rune(r.Hi); c += rune(r.Stride) {
				candidates = append(candidates, c)
			}
		}
		for _, r := range table.R32 {
			for c := rune(r.Lo); c <= rune(r.Hi); c += rune(r.Stride) {
				candidates = append(candidates, c)
			}
		}
	}

	// Each name is inserted in a savepoint that is rolled back, accepted or
	// not, so no name meets another.
	var refused []rune
	err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, c := range candidates {
			if c == 0 {
				continue
			}
			sp, err := tx.Begin(ctx)
			if err != nil {
				return err
			}
			_, insertErr := sp.Exec(ctx, "INSERT INTO tracks (name) VALUES ($1)", string(c))
			if err := sp.Rollback(ctx); err != nil {
				return err
			}
			switch {
			case insertErr == nil:
			case violated(insertErr, "23514", "tracks_name_check"):
				refused = append(refused, c)
			default:
				return fmt.Errorf("U+%04X: %w", c, insertErr)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range refused {
		if _, err := names.Clean(string(c)); !errors.Is(err, names.ErrEmpty) {
			t.Errorf("U+%04X: tracks_name_check refuses it as a whole name, but names.Clean returns %v; want names.ErrEmpty", c, err)
		}
	}
	// Blanks of every kind the check knows are among the refused, so the
	// loop above did see refusals.
	for _, c := range []rune{' ', '\t', 0x85, 0xA0, 0x3000, 0x200B, 0xFEFF} {
		if !slices.Contains(refused, c) {
			t.Errorf("U+%04X: tracks_name_check accepts it as a whole name, want it refused", c)
		}
	}
}

// tracks.name and ranks.name hold at most names.MaxLength characters, the cap
// Create applies, however many bytes each character takes.
func TestTrackAndRankNamesHaveAMaximumLength(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	writes := []struct {
		what, constraint string
		write            func(tx pgx.Tx, name string) error
	}{
		{"add a track", "tracks_name_length", func(tx pgx.Tx, name string) error {
			_, err := tx.Exec(ctx, "INSERT INTO tracks (name) VALUES ($1)", name)
			return err
		}},
		{"rename a track", "tracks_name_length", func(tx pgx.Tx, name string) error {
			_, err := tx.Exec(ctx, "UPDATE tracks SET name = $2 WHERE id = $1", insertTrack(t, tx, "Nursing"), name)
			return err
		}},
		{"add a rank", "ranks_name_length", func(tx pgx.Tx, name string) error {
			_, err := tx.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, $2, 1)", insertTrack(t, tx, "Nursing"), name)
			return err
		}},
		{"rename a rank", "ranks_name_length", func(tx pgx.Tx, name string) error {
			_, err := tx.Exec(ctx, "UPDATE ranks SET name = $2 WHERE id = $1", insertRank(t, tx, insertTrack(t, tx, "Nursing"), "RN", 1), name)
			return err
		}},
	}
	for _, letter := range []string{"a", "ก", "\U0001F600"} { // 1, 3 and 4 bytes
		longest := strings.Repeat(letter, names.MaxLength)
		for _, w := range writes {
			t.Run(fmt.Sprintf("%s with %q", w.what, letter), func(t *testing.T) {
				err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error { return w.write(tx, longest) })
				if err != nil {
					t.Errorf("%d characters: error = %v, want none", names.MaxLength, err)
				}
				err = testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error { return w.write(tx, longest+letter) })
				if !violated(err, "23514", w.constraint) {
					t.Errorf("%d characters: error = %v, want 23514 %s", names.MaxLength+1, err, w.constraint)
				}
			})
		}
	}
}

// AC-03: the database keeps each track's ladder in order: a level is
// eligibility.LowestRankLevel or more, and a track has one rank per level and
// one rank per name. A track's name is unique in its organisation.
func TestAC03TheDatabaseKeepsEachLadderInOrder(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	lowest := eligibility.LowestRankLevel

	tests := []struct {
		name       string
		run        func(t *testing.T, tx pgx.Tx) error
		code       string // empty: accepted
		constraint string
	}{
		{"AC-03/the lowest rank level is accepted", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', $2)", insertTrack(t, tx, "Nursing"), lowest)
			return err
		}, "", ""},
		{"AC-03/a level below the lowest rank level is refused", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', $2)", insertTrack(t, tx, "Nursing"), lowest-1)
			return err
		}, "23514", "ranks_level_check"},
		{"AC-03/a negative level is refused", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', -1)", insertTrack(t, tx, "Nursing"))
			return err
		}, "23514", "ranks_level_check"},
		{"AC-03/a rank cannot be moved below the lowest rank level", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE ranks SET level = $2 WHERE id = $1", insertRank(t, tx, insertTrack(t, tx, "Nursing"), "RN", lowest), lowest-1)
			return err
		}, "23514", "ranks_level_check"},
		{"AC-03/two ranks of a track cannot share a level", func(t *testing.T, tx pgx.Tx) error {
			nursing := insertTrack(t, tx, "Nursing")
			insertRank(t, tx, nursing, "PN", 1)
			_, err := tx.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 1)", nursing)
			return err
		}, "23505", "ranks_level_unique"},
		{"AC-03/two ranks of a track cannot share a name", func(t *testing.T, tx pgx.Tx) error {
			nursing := insertTrack(t, tx, "Nursing")
			insertRank(t, tx, nursing, "RN", 1)
			_, err := tx.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 2)", nursing)
			return err
		}, "23505", "ranks_name_unique"},
		{"AC-03/ranks of two tracks may share a level and a name", func(t *testing.T, tx pgx.Tx) error {
			insertRank(t, tx, insertTrack(t, tx, "Nursing"), "Senior", 1)
			insertRank(t, tx, insertTrack(t, tx, "Pharmacy"), "Senior", 1)
			return nil
		}, "", ""},
		{"two tracks of an organisation cannot share a name", func(t *testing.T, tx pgx.Tx) error {
			insertTrack(t, tx, "Nursing")
			_, err := tx.Exec(ctx, "INSERT INTO tracks (name) VALUES ('Nursing')")
			return err
		}, "23505", "tracks_name_unique"},
		{"AC-03/a rank needs a track", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES (NULL, 'RN', 1)")
			return err
		}, "23502", ""},
		{"AC-03/deleting a track deletes its ranks", func(t *testing.T, tx pgx.Tx) error {
			nursing := insertTrack(t, tx, "Nursing")
			insertRank(t, tx, nursing, "PN", 1)
			insertRank(t, tx, nursing, "RN", 2)
			if _, err := tx.Exec(ctx, "DELETE FROM tracks WHERE id = $1", nursing); err != nil {
				return err
			}
			var left int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM ranks WHERE track_id = $1", nursing).Scan(&left); err != nil {
				return err
			}
			if left != 0 {
				t.Errorf("%d ranks left after their track was deleted, want 0", left)
			}
			return nil
		}, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error { return tc.run(t, tx) })
			switch {
			case tc.code == "" && err != nil:
				t.Errorf("error = %v, want none", err)
			case tc.code != "" && tc.constraint == "" && !sqlState(err, tc.code):
				t.Errorf("error = %v, want SQLSTATE %s", err, tc.code)
			case tc.constraint != "" && !violated(err, tc.code, tc.constraint):
				t.Errorf("error = %v, want %s %s", err, tc.code, tc.constraint)
			}
		})
	}
}

// AC-03: a track's ID and a rank's ID never change, and a rank never moves to
// another track, so every reference to them, such as a person's track and
// rank (VEIN-009), keeps naming what it named, and a rank is compared only
// with the ranks of the track it was made in.
func TestAC03TrackAndRankIdentitiesNeverChange(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	// fixture is a track with one rank, and a second track.
	type fixture struct{ nursing, rn, pharmacy string }
	setUp := func(t *testing.T, tx pgx.Tx) fixture {
		f := fixture{nursing: insertTrack(t, tx, "Nursing"), pharmacy: insertTrack(t, tx, "Pharmacy")}
		f.rn = insertRank(t, tx, f.nursing, "RN", 1)
		return f
	}
	changes := []struct {
		name, constraint string
		run              func(t *testing.T, tx pgx.Tx, f fixture) error
	}{
		{"AC-03/a track's ID cannot change", "tracks_id_immutable", func(t *testing.T, tx pgx.Tx, f fixture) error {
			_, err := tx.Exec(ctx, "UPDATE tracks SET id = $2 WHERE id = $1", f.pharmacy, testdb.NewID(t, pool))
			return err
		}},
		// Without the trigger, ranks_track_fk would refuse this one, with
		// another error than for a track without ranks.
		{"AC-03/a track's ID cannot change while ranks refer to it", "tracks_id_immutable",
			func(t *testing.T, tx pgx.Tx, f fixture) error {
				_, err := tx.Exec(ctx, "UPDATE tracks SET id = $2 WHERE id = $1", f.nursing, testdb.NewID(t, pool))
				return err
			}},
		{"AC-03/every track's ID cannot change at once", "tracks_id_immutable", func(t *testing.T, tx pgx.Tx, _ fixture) error {
			_, err := tx.Exec(ctx, "UPDATE tracks SET id = gen_random_uuid()")
			return err
		}},
		{"AC-03/an upsert cannot change a track's ID", "tracks_id_immutable", func(t *testing.T, tx pgx.Tx, f fixture) error {
			_, err := tx.Exec(ctx, "INSERT INTO tracks (id, name) VALUES ($1, 'Upsert') ON CONFLICT (org_id, id) DO UPDATE SET id = $2",
				f.pharmacy, testdb.NewID(t, pool))
			return err
		}},
		{"AC-03/a rank's ID cannot change", "ranks_id_immutable", func(t *testing.T, tx pgx.Tx, f fixture) error {
			_, err := tx.Exec(ctx, "UPDATE ranks SET id = $2 WHERE id = $1", f.rn, testdb.NewID(t, pool))
			return err
		}},
		{"AC-03/MERGE cannot change a rank's ID", "ranks_id_immutable", func(t *testing.T, tx pgx.Tx, f fixture) error {
			_, err := tx.Exec(ctx, "MERGE INTO ranks r USING (SELECT $1::uuid AS id) s ON r.id = s.id WHEN MATCHED THEN UPDATE SET id = $2",
				f.rn, testdb.NewID(t, pool))
			return err
		}},
		{"AC-03/a rank cannot move to another track of the organisation", "ranks_track_immutable", func(t *testing.T, tx pgx.Tx, f fixture) error {
			_, err := tx.Exec(ctx, "UPDATE ranks SET track_id = $2 WHERE id = $1", f.rn, f.pharmacy)
			return err
		}},
		{"AC-03/a rank cannot move to a track that does not exist", "ranks_track_immutable", func(t *testing.T, tx pgx.Tx, f fixture) error {
			_, err := tx.Exec(ctx, "UPDATE ranks SET track_id = $2 WHERE id = $1", f.rn, testdb.NewID(t, pool))
			return err
		}},
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error { return tc.run(t, tx, setUp(t, tx)) })
			if !violated(err, "23514", tc.constraint) {
				t.Errorf("error = %v, want 23514 %s", err, tc.constraint)
			}
		})
	}

	t.Run("AC-03/tracks and ranks can be written in place, with the same IDs and track", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			f := setUp(t, tx)
			for _, stmt := range []struct {
				sql  string
				args []any
			}{
				{"UPDATE tracks SET id = id, name = 'Nursing and Midwifery' WHERE id = $1", []any{f.nursing}},
				// The same UUID written in upper case: the value is compared, not the text.
				{"UPDATE tracks SET id = $2::uuid WHERE id = $1", []any{f.nursing, strings.ToUpper(f.nursing)}},
				{"UPDATE ranks SET id = id, track_id = track_id, name = 'Registered Nurse', level = 2 WHERE id = $1", []any{f.rn}},
				{"UPDATE ranks SET id = $2::uuid, track_id = $3::uuid WHERE id = $1", []any{f.rn, strings.ToUpper(f.rn), strings.ToUpper(f.nursing)}},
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

	t.Run("AC-03/the application role cannot switch the triggers off", func(t *testing.T) {
		var stmts []string
		for _, trig := range []struct{ table, name string }{
			{"tracks", "tracks_id_immutable"}, {"ranks", "ranks_id_immutable"}, {"ranks", "ranks_track_immutable"},
		} {
			stmts = append(stmts,
				fmt.Sprintf("ALTER TABLE %s DISABLE TRIGGER %s", trig.table, trig.name),
				fmt.Sprintf("DROP TRIGGER %s ON %s", trig.name, trig.table),
				fmt.Sprintf("DROP FUNCTION %s() CASCADE", trig.name),
				fmt.Sprintf("ALTER FUNCTION %s() OWNER TO CURRENT_USER", trig.name),
				fmt.Sprintf("CREATE OR REPLACE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$", trig.name),
			)
		}
		stmts = append(stmts, "SET LOCAL session_replication_role = replica")
		for _, stmt := range stmts {
			err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, stmt)
				return err
			})
			if !sqlState(err, "42501") {
				t.Errorf("%s: error = %v, want insufficient privilege (42501)", stmt, err)
			}
		}
	})
}

// VEIN-009 gives each person a track and a rank, with a foreign key that
// requires the rank to be one of the track's. That key needs a unique
// constraint on exactly (org_id, track_id, id) of ranks; org_id leads it, as
// every key between tenant tables, so it reaches only this organisation's
// ranks.
func TestAC03ARankIsKeyedByItsTrackForVEIN009(t *testing.T) {
	pool := testdb.New(t)
	var found bool
	err := pool.QueryRow(context.Background(), `
		SELECT EXISTS (
			SELECT 1 FROM pg_constraint c
			WHERE c.conrelid = 'ranks'::regclass AND c.contype IN ('u', 'p') AND NOT c.condeferrable
			  AND ARRAY(SELECT a.attname::text FROM unnest(c.conkey) WITH ORDINALITY AS k(attnum, n)
			            JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum ORDER BY k.n)
			      = ARRAY['org_id', 'track_id', 'id'])`).Scan(&found)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Error("ranks has no unique constraint on (org_id, track_id, id), want one for VEIN-009's rank-in-track foreign key")
	}
}

// Create reads a refusal by tracks_org_id_fkey, which comes when the
// organisation is deleted between Create's read and its write, as
// db.ErrNotFound. The migration names that key itself, rather than leave the
// name to PostgreSQL, and this is the key it names: tracks.org_id to orgs.id.
func TestTheOrganisationKeyOfTracksHasTheNameCreateMaps(t *testing.T) {
	pool := testdb.New(t)
	var def string
	err := pool.QueryRow(context.Background(), `
		SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conrelid = 'tracks'::regclass AND conname = 'tracks_org_id_fkey' AND contype = 'f'`).Scan(&def)
	if errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("tracks has no foreign key named tracks_org_id_fkey")
	}
	if err != nil {
		t.Fatal(err)
	}
	if want := "FOREIGN KEY (org_id) REFERENCES orgs(id)"; def != want {
		t.Errorf("tracks_org_id_fkey = %s, want %s", def, want)
	}
}

// AC-58: organisation A can neither reach nor probe organisation B's tracks
// and ranks. Every case runs in a transaction of an organisation other than
// B, committed when the database accepts what the case does, so that B's
// tracks, checked unchanged at the end, would show any write that reached
// them. A case that writes reads back what it wrote, so it proves its own
// commit, and no case depends on what another wrote, so any subset of the
// cases passes, in any order.
func TestAC58TracksOfAnotherOrganisationCannotBeReachedOrProbed(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")
	aNursing := create(t, pool, a.ID, "Nursing", "RN")
	bMidwifery := create(t, pool, b.ID, "Midwifery", "Junior", "Senior")
	bBefore := tracksOf(t, pool, b.ID)
	bTrack, bRank := bMidwifery.ID, bMidwifery.Ranks[0].ID
	// inA runs fn in a transaction of A, committed unless fn fails.
	inA := func(fn func(tx pgx.Tx) error) error { return db.InOrg(ctx, pool, a.ID, fn) }

	// sameRefusal runs write with another organisation's ID and with an ID
	// that names nothing, and fails the test unless both are refused by the
	// same constraint with errors that differ only in the ID.
	sameRefusal := func(t *testing.T, code, constraint, others string, write func(tx pgx.Tx, id string) error) {
		t.Helper()
		unused := testdb.NewID(t, pool)
		errOther := inA(func(tx pgx.Tx) error { return write(tx, others) })
		errNone := inA(func(tx pgx.Tx) error { return write(tx, unused) })
		for _, err := range []error{errOther, errNone} {
			if !violated(err, code, constraint) {
				t.Errorf("error = %v, want %s %s", err, code, constraint)
			}
		}
		if other, none := describeError(errOther, others), describeError(errNone, unused); other != none {
			t.Errorf("the errors differ beyond the ID\nanother organisation's ID: %s\nunused ID:                 %s", other, none)
		}
	}

	t.Run("AC-58/a rank cannot be added to another organisation's track, refused as for a track that exists nowhere", func(t *testing.T) {
		sameRefusal(t, "23503", "ranks_track_fk", bTrack, func(tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 1)", id)
			return err
		})
	})
	t.Run("AC-58/a rank cannot move to another organisation's track, refused as for a track that exists nowhere", func(t *testing.T) {
		sameRefusal(t, "23514", "ranks_track_immutable", bTrack, func(tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "UPDATE ranks SET track_id = $2 WHERE id = $1", aNursing.Ranks[0].ID, id)
			return err
		})
	})
	t.Run("AC-58/a track's ID cannot become another organisation's, refused as for an unused ID", func(t *testing.T) {
		sameRefusal(t, "23514", "tracks_id_immutable", bTrack, func(tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "UPDATE tracks SET id = $2 WHERE id = $1", aNursing.ID, id)
			return err
		})
	})
	t.Run("AC-58/a rank's ID cannot become another organisation's, refused as for an unused ID", func(t *testing.T) {
		sameRefusal(t, "23514", "ranks_id_immutable", bRank, func(tx pgx.Tx, id string) error {
			_, err := tx.Exec(ctx, "UPDATE ranks SET id = $2 WHERE id = $1", aNursing.Ranks[0].ID, id)
			return err
		})
	})

	tests := []struct {
		name string
		run  func(t *testing.T, tx pgx.Tx) error
		want func(err error) bool
		show string
		// stored, for a case that writes, checks after its transaction ended
		// that what it wrote is stored.
		stored func(t *testing.T)
	}{
		{name: "AC-58/a track cannot be inserted for another organisation",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO tracks (org_id, name) VALUES ($1, 'Pharmacy')", b.ID)
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
		{name: "AC-58/a rank cannot be inserted for another organisation, into its track",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO ranks (org_id, track_id, name, level) VALUES ($1, $2, 'Middle', 3)", b.ID, bTrack)
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
		{name: "AC-58/a track cannot be handed to another organisation",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE tracks SET org_id = $1 WHERE id = $2", b.ID, aNursing.ID)
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
		{name: "AC-58/a rank cannot be handed to another organisation",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE ranks SET org_id = $1 WHERE id = $2", b.ID, aNursing.Ranks[0].ID)
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
		// It writes nothing: no statement reaches a row, which it checks itself.
		{name: "AC-58/another organisation's tracks and ranks cannot be read, renamed, reordered or deleted",
			run: func(t *testing.T, tx pgx.Tx) error {
				for _, stmt := range []struct{ sql, id string }{
					{"SELECT 1 FROM tracks WHERE id = $1", bTrack},
					{"SELECT 1 FROM ranks WHERE id = $1 OR track_id = $1", bRank},
					{"SELECT 1 FROM ranks WHERE track_id = $1", bTrack},
					{"UPDATE tracks SET name = 'Taken' WHERE id = $1", bTrack},
					{"UPDATE ranks SET name = 'Taken', level = 9 WHERE id = $1", bRank},
					{"DELETE FROM ranks WHERE track_id = $1", bTrack},
					{"DELETE FROM tracks WHERE id = $1", bTrack},
				} {
					tag, err := tx.Exec(ctx, stmt.sql, stmt.id)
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
		{name: "AC-58/a track name another organisation uses is free",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO tracks (name) VALUES ('Midwifery')")
				return err
			},
			want: func(err error) bool { return err == nil }, show: "no error",
			stored: func(t *testing.T) {
				isMidwifery := func(tr track.Track) bool { return tr.Name == "Midwifery" }
				if got := tracksOf(t, pool, a.ID); !slices.ContainsFunc(got, isMidwifery) {
					t.Errorf("Hospital A's tracks = %+v, want the Midwifery the case committed among them", got)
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
	// above look for B's IDs among A's tracks and ranks, and expect to find
	// none.
	t.Run("AC-58/reusing another organisation's track and rank IDs reveals nothing about them", func(t *testing.T) {
		c := createOrg(t, pool, "Hospital C")
		cNursing := create(t, pool, c.ID, "Nursing", "RN")
		lowest := eligibility.LowestRankLevel
		// With a key on id alone, a duplicate-key error would tell C that B
		// has a track or rank with this ID.
		err := db.InOrg(ctx, pool, c.ID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO tracks (id, name) VALUES ($1, 'Pharmacy')", bTrack); err != nil {
				return fmt.Errorf("track: %w", err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO ranks (id, track_id, name, level) VALUES ($1, $2, 'Pharmacist', $3)", bRank, bTrack, lowest); err != nil {
				return fmt.Errorf("rank in the track with B's ID: %w", err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO ranks (id, track_id, name, level) VALUES ($1, $2, 'Charge', $3)", bMidwifery.Ranks[1].ID, cNursing.ID, lowest+1); err != nil {
				return fmt.Errorf("rank in C's own track: %w", err)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("error = %v, want none", err)
		}
		want := []track.Track{
			{ID: cNursing.ID, Name: "Nursing", Ranks: []track.Rank{
				{ID: cNursing.Ranks[0].ID, Name: "RN", Level: lowest},
				{ID: bMidwifery.Ranks[1].ID, Name: "Charge", Level: lowest + 1},
			}},
			{ID: bTrack, Name: "Pharmacy", Ranks: []track.Rank{{ID: bRank, Name: "Pharmacist", Level: lowest}}},
		}
		if got := tracksOf(t, pool, c.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("Hospital C's tracks = %+v\nwant what the case committed, with B's IDs: %+v", got, want)
		}
	})

	if got := tracksOf(t, pool, b.ID); !reflect.DeepEqual(got, bBefore) {
		t.Errorf("Hospital B's tracks after Hospital A's attempts = %+v, want unchanged: %+v", got, bBefore)
	}
}

// insertTrack adds a track with plain SQL and returns its ID.
func insertTrack(t *testing.T, tx pgx.Tx, name string) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(context.Background(), "INSERT INTO tracks (name) VALUES ($1) RETURNING id::text", name).Scan(&id); err != nil {
		t.Fatalf("insert track %q: %v", name, err)
	}
	return id
}

// insertRank adds a rank with plain SQL and returns its ID.
func insertRank(t *testing.T, tx pgx.Tx, trackID, name string, level int) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(context.Background(),
		"INSERT INTO ranks (track_id, name, level) VALUES ($1, $2, $3) RETURNING id::text", trackID, name, level,
	).Scan(&id); err != nil {
		t.Fatalf("insert rank %q: %v", name, err)
	}
	return id
}

// sqlState reports whether err is a PostgreSQL error with the given SQLSTATE.
func sqlState(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// violated reports whether err is a PostgreSQL error with the given SQLSTATE
// raised by the named constraint.
func violated(err error, code, constraint string) bool {
	return sqlState(err, code) && db.ConstraintViolated(err, constraint)
}

// rowLevelSecurityRefused reports whether err is PostgreSQL refusing a row
// under a row-level security policy. 42501 alone also means a missing
// privilege, so the message must name row-level security.
func rowLevelSecurityRefused(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501" && strings.Contains(pgErr.Message, "row-level security")
}

// describeError renders everything err tells its caller, with id replaced by
// a placeholder, so two errors can be compared apart from the ID they name.
func describeError(err error, id string) string {
	if err == nil {
		return "<nil>"
	}
	s := err.Error()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		s = fmt.Sprintf("%s | code=%s severity=%s message=%q detail=%q hint=%q schema=%q table=%q column=%q constraint=%q where=%q",
			s, pgErr.Code, pgErr.Severity, pgErr.Message, pgErr.Detail, pgErr.Hint,
			pgErr.SchemaName, pgErr.TableName, pgErr.ColumnName, pgErr.ConstraintName, pgErr.Where)
	}
	return strings.ReplaceAll(strings.ToLower(s), strings.ToLower(id), "<id>")
}
