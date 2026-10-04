package track_test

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
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// QA acceptance tests for VEIN-008 (AC-03, AC-58), from the sql-tester cases
// for migration 0003_tracks.sql. Every case runs as the application role
// (testdb.New). A case runs in a transaction that is rolled back, unless it
// says it commits: those that check another organisation's rows afterwards
// commit first, so a rollback cannot hide a change.

// ---------------------------------------------------------------------------
// AC-03: track names

func TestAC03TrackAndRankNamesAreUniqueWhereTheyMustBe(t *testing.T) {
	pool := testdb.New(t)
	a := qaOrg(t, pool, "QA Hospital A")
	b := qaOrg(t, pool, "QA Hospital B")
	qaCreate(t, pool, b, "Midwifery", "Junior", "Senior")

	qaRunCases(t, pool, a, []qaCase{
		{name: "AC-03/a second track with a name the organisation has is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO tracks (name) VALUES ('Nursing')")
			}, code: "23505", constraint: "tracks_name_unique"},
		{name: "AC-03/a track name another organisation has is free",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, 1, "INSERT INTO tracks (name) VALUES ('Midwifery')")
			}},
		{name: "AC-03/renaming a track onto another track's name is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE tracks SET name = 'Nursing' WHERE id = $1", l.pharmacy)
			}, code: "23505", constraint: "tracks_name_unique"},
		{name: "AC-03/writing a track's own name back is accepted",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, 1, "UPDATE tracks SET name = 'Nursing' WHERE id = $1", l.nursing)
			}},
		{name: "AC-03/a track may be renamed to a name another organisation has",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, 1, "UPDATE tracks SET name = 'Midwifery' WHERE id = $1", l.nursing)
			}},
		{name: "AC-03/renaming a rank onto the name of another rank of its track is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET name = 'PN' WHERE id = $1", l.rn)
			}, code: "23505", constraint: "ranks_name_unique"},
		{name: "AC-03/writing a rank's own name back is accepted",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, 1, "UPDATE ranks SET name = 'RN' WHERE id = $1", l.rn)
			}},
		{name: "AC-03/a rank may be renamed to the name of a rank of another track",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, 1, "UPDATE ranks SET name = 'Pharmacist' WHERE id = $1", l.rn)
			}},
	})
}

// ---------------------------------------------------------------------------
// AC-03: rank levels

func TestAC03RankLevelsStartAt1AndAreUniqueInATrack(t *testing.T) {
	pool := testdb.New(t)
	a := qaOrg(t, pool, "QA Hospital")

	// newTrack inserts a track with no ranks yet, for a first rank.
	newTrack := func(t *testing.T, tx pgx.Tx) string { return qaTrack(t, tx, "Medicine") }
	qaRunCases(t, pool, a, []qaCase{
		{name: "AC-03/level 1 is accepted as the first rank of a track",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, 1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'Intern', 1)", newTrack(t, tx))
			}},
		{name: "AC-03/level 0 is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'Intern', 0)", newTrack(t, tx))
			}, code: "23514", constraint: "ranks_level_check"},
		{name: "AC-03/level -1 is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'Intern', -1)", newTrack(t, tx))
			}, code: "23514", constraint: "ranks_level_check"},
		{name: "AC-03/the lowest integer level is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'Intern', -2147483648)", newTrack(t, tx))
			}, code: "23514", constraint: "ranks_level_check"},
		{name: "AC-03/a rank without a level is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'Intern', NULL)", newTrack(t, tx))
			}, code: "23502", column: "level"},
		{name: "AC-03/a level beyond the integer range is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'Intern', 2147483648)", newTrack(t, tx))
			}, code: "22003"},
		{name: "AC-03/a rank cannot be moved to level 0",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET level = 0 WHERE id = $1", l.pn)
			}, code: "23514", constraint: "ranks_level_check"},
		{name: "AC-03/a rank cannot be moved to a negative level",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET level = -1 WHERE id = $1", l.pn)
			}, code: "23514", constraint: "ranks_level_check"},
		{name: "AC-03/a rank cannot lose its level",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET level = NULL WHERE id = $1", l.rn)
			}, code: "23502", column: "level"},
		{name: "AC-03/a rank cannot be moved beyond the integer range",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET level = 2147483648 WHERE id = $1", l.rn)
			}, code: "22003"},
		{name: "AC-03/a rank cannot be moved to a level its track already has",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET level = 1 WHERE id = $1", l.rn)
			}, code: "23505", constraint: "ranks_level_unique"},
		{name: "AC-03/writing a rank's own level back is accepted",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, 1, "UPDATE ranks SET level = 2 WHERE id = $1", l.rn)
			}},
		{name: "AC-03/a second rank at a level of the track is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'Charge', 2)", l.nursing)
			}, code: "23505", constraint: "ranks_level_unique"},
		{name: "AC-03/a second rank with a name of the track is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 3)", l.nursing)
			}, code: "23505", constraint: "ranks_name_unique"},
		{name: "AC-03/a rank of another track of the organisation may have the same level and name",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, 1, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 2)", l.pharmacy)
			}},
	})
}

// ---------------------------------------------------------------------------
// AC-03: a rank belongs to one track for good

func TestAC03ARankBelongsToTheTrackItWasMadeIn(t *testing.T) {
	pool := testdb.New(t)
	a := qaOrg(t, pool, "QA Hospital")

	const immutable = "ranks_track_immutable"
	qaRunCases(t, pool, a, []qaCase{
		{name: "AC-03/a rank without a track is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES (NULL, 'RN', 1)")
			}, code: "23502", column: "track_id"},
		{name: "AC-03/a rank in a track that does not exist is refused",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "INSERT INTO ranks (track_id, name, level) VALUES (gen_random_uuid(), 'RN', 1)")
			}, code: "23503", constraint: "ranks_track_fk"},
		{name: "AC-03/UPDATE cannot move a rank to another track",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET track_id = $2 WHERE id = $1", l.rn, l.pharmacy)
			}, code: "23514", constraint: immutable},
		{name: "AC-03/a multi-row UPDATE cannot move a track's ranks to another track",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET track_id = $2 WHERE track_id = $1", l.nursing, l.pharmacy)
			}, code: "23514", constraint: immutable},
		{name: "AC-03/an upsert cannot move a rank to another track",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, `INSERT INTO ranks (id, track_id, name, level) VALUES ($1, $2, 'Upsert', 3)
					ON CONFLICT (org_id, id) DO UPDATE SET track_id = $3`, l.rn, l.nursing, l.pharmacy)
			}, code: "23514", constraint: immutable},
		{name: "AC-03/an upsert cannot move a rank to the track it proposes",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, `INSERT INTO ranks (id, track_id, name, level) VALUES ($1, $2, 'Upsert', 2)
					ON CONFLICT (org_id, id) DO UPDATE SET track_id = EXCLUDED.track_id`, l.rn, l.pharmacy)
			}, code: "23514", constraint: immutable},
		{name: "AC-03/MERGE cannot move a rank to another track",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, `MERGE INTO ranks r USING (SELECT $1::uuid AS id, $2::uuid AS track_id) s ON r.id = s.id
					WHEN MATCHED THEN UPDATE SET track_id = s.track_id`, l.rn, l.pharmacy)
			}, code: "23514", constraint: immutable},
		{name: "AC-03/every statement may write a rank's own track back",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				if err := qaExec(t, tx, 3, "UPDATE ranks SET track_id = track_id"); err != nil {
					return err
				}
				if err := qaExec(t, tx, 1, `INSERT INTO ranks (id, track_id, name, level) VALUES ($1, $2, 'Upsert', 3)
					ON CONFLICT (org_id, id) DO UPDATE SET track_id = EXCLUDED.track_id`, l.rn, l.nursing); err != nil {
					return err
				}
				return qaExec(t, tx, 1, `MERGE INTO ranks r USING (SELECT $1::uuid AS id) s ON r.id = s.id
					WHEN MATCHED THEN UPDATE SET track_id = r.track_id`, l.rn)
			}},
	})
}

// ---------------------------------------------------------------------------
// AC-03: IDs never change

func TestAC03TrackAndRankIDsCannotChangeThroughAnyStatement(t *testing.T) {
	pool := testdb.New(t)
	a := qaOrg(t, pool, "QA Hospital")

	qaRunCases(t, pool, a, []qaCase{
		{name: "AC-03/UPDATE cannot change a track's ID",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE tracks SET id = gen_random_uuid() WHERE id = $1", l.pharmacy)
			}, code: "23514", constraint: "tracks_id_immutable"},
		{name: "AC-03/a multi-row UPDATE cannot change tracks' IDs",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE tracks SET id = gen_random_uuid()")
			}, code: "23514", constraint: "tracks_id_immutable"},
		{name: "AC-03/an upsert cannot change a track's ID",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, `INSERT INTO tracks (id, name) VALUES ($1, 'Upsert')
					ON CONFLICT (org_id, id) DO UPDATE SET id = gen_random_uuid()`, l.nursing)
			}, code: "23514", constraint: "tracks_id_immutable"},
		{name: "AC-03/MERGE cannot change a track's ID",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, `MERGE INTO tracks t USING (SELECT $1::uuid AS id) s ON t.id = s.id
					WHEN MATCHED THEN UPDATE SET id = gen_random_uuid()`, l.nursing)
			}, code: "23514", constraint: "tracks_id_immutable"},
		{name: "AC-03/UPDATE cannot change a rank's ID",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET id = gen_random_uuid() WHERE id = $1", l.rn)
			}, code: "23514", constraint: "ranks_id_immutable"},
		{name: "AC-03/a multi-row UPDATE cannot change ranks' IDs",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, "UPDATE ranks SET id = gen_random_uuid() WHERE track_id = $1", l.nursing)
			}, code: "23514", constraint: "ranks_id_immutable"},
		{name: "AC-03/an upsert cannot change a rank's ID",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, `INSERT INTO ranks (id, track_id, name, level) VALUES ($1, $2, 'Upsert', 3)
					ON CONFLICT (org_id, id) DO UPDATE SET id = gen_random_uuid()`, l.rn, l.nursing)
			}, code: "23514", constraint: "ranks_id_immutable"},
		{name: "AC-03/MERGE cannot change a rank's ID",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				return qaExec(t, tx, -1, `MERGE INTO ranks r USING (SELECT $1::uuid AS id) s ON r.id = s.id
					WHEN MATCHED THEN UPDATE SET id = gen_random_uuid()`, l.pn)
			}, code: "23514", constraint: "ranks_id_immutable"},
		{name: "AC-03/every statement may write a track's own ID back",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				if err := qaExec(t, tx, 2, "UPDATE tracks SET id = id"); err != nil {
					return err
				}
				if err := qaExec(t, tx, 1, `INSERT INTO tracks (id, name) VALUES ($1, 'Upsert')
					ON CONFLICT (org_id, id) DO UPDATE SET id = EXCLUDED.id`, l.nursing); err != nil {
					return err
				}
				return qaExec(t, tx, 1, `MERGE INTO tracks t USING (SELECT $1::uuid AS id) s ON t.id = s.id
					WHEN MATCHED THEN UPDATE SET id = s.id`, l.nursing)
			}},
		{name: "AC-03/every statement may write a rank's own ID back",
			run: func(t *testing.T, tx pgx.Tx, l qaLadder) error {
				if err := qaExec(t, tx, 3, "UPDATE ranks SET id = id"); err != nil {
					return err
				}
				if err := qaExec(t, tx, 1, `INSERT INTO ranks (id, track_id, name, level) VALUES ($1, $2, 'Upsert', 3)
					ON CONFLICT (org_id, id) DO UPDATE SET id = EXCLUDED.id`, l.rn, l.nursing); err != nil {
					return err
				}
				return qaExec(t, tx, 1, `MERGE INTO ranks r USING (SELECT $1::uuid AS id) s ON r.id = s.id
					WHEN MATCHED THEN UPDATE SET id = s.id`, l.rn)
			}},
	})
}

// ---------------------------------------------------------------------------
// AC-03: deleting

func TestAC03DeletingATrackDeletesItsRanksAndOnlyThose(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := qaOrg(t, pool, "QA Hospital")

	err := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
		l := qaNewLadder(t, tx)
		others := func() string {
			var s string
			if err := tx.QueryRow(ctx, `SELECT COALESCE(string_agg(format('%s|%s|%s|%s', id, track_id, name, level), ',' ORDER BY id), '')
				FROM ranks WHERE track_id <> $1`, l.nursing).Scan(&s); err != nil {
				t.Fatal(err)
			}
			return s
		}
		before := others()
		if err := qaExec(t, tx, 1, "DELETE FROM tracks WHERE id = $1", l.nursing); err != nil {
			return err
		}
		var left int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM ranks WHERE track_id = $1 OR id = ANY($2::uuid[])",
			l.nursing, []string{l.pn, l.rn}).Scan(&left); err != nil {
			return err
		}
		if left != 0 {
			t.Errorf("AC-03: %d ranks of the deleted track are left, want 0", left)
		}
		if after := others(); after != before || !strings.Contains(after, l.pharmacist) {
			t.Errorf("AC-03: the other track's ranks after the delete = %q, want unchanged %q", after, before)
		}
		var tracksLeft []string
		rows, err := tx.Query(ctx, "SELECT id::text FROM tracks ORDER BY id")
		if err != nil {
			return err
		}
		if tracksLeft, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		if !slices.Equal(tracksLeft, []string{l.pharmacy}) {
			t.Errorf("AC-03: tracks after the delete = %v, want only Pharmacy %s", tracksLeft, l.pharmacy)
		}
		return nil
	})
	if err != nil {
		t.Errorf("AC-03: delete a track: %v", err)
	}
}

func TestAC03AnOrganisationThatHasTracksCannotBeDeleted(t *testing.T) {
	pool := testdb.New(t)

	// scratch runs fn in a transaction scoped to an organisation row it
	// inserts itself, with no units, and rolls it back.
	scratch := func(t *testing.T, fn func(tx pgx.Tx) error) error {
		t.Helper()
		return qaRolledBack(t, pool, qaNewID(t, pool), func(tx pgx.Tx) error {
			if err := qaExec(t, tx, 1, "INSERT INTO orgs (id, name) VALUES (current_org_id(), 'QA scratch organisation')"); err != nil {
				t.Fatalf("insert the scratch organisation: %v", err)
			}
			return fn(tx)
		})
	}
	deleteOrg := "DELETE FROM orgs WHERE id = current_org_id()"

	t.Run("AC-03/an organisation with a track is not deleted", func(t *testing.T) {
		err := scratch(t, func(tx pgx.Tx) error {
			qaTrack(t, tx, "Chaplaincy")
			return qaExec(t, tx, -1, deleteOrg)
		})
		qaWant(t, err, "23503", "tracks_org_id_fkey", "")
	})
	t.Run("AC-03/an organisation with a track and ranks is not deleted", func(t *testing.T) {
		err := scratch(t, func(tx pgx.Tx) error {
			qaNewLadder(t, tx)
			return qaExec(t, tx, -1, deleteOrg)
		})
		if !qaRefused(err, "23503", "tracks_org_id_fkey") && !qaRefused(err, "23503", "ranks_org_id_fkey") {
			t.Errorf("error = %v, want 23503 tracks_org_id_fkey or ranks_org_id_fkey", err)
		}
	})
	t.Run("AC-03/the same organisation without tracks is deleted, so the track is what refuses", func(t *testing.T) {
		err := scratch(t, func(tx pgx.Tx) error { return qaExec(t, tx, 1, deleteOrg) })
		qaWant(t, err, "", "", "")
	})
}

// ---------------------------------------------------------------------------
// AC-03: keys

func TestAC03KeysOfTracksAndRanksLeadWithTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	type constraint struct {
		table, name, kind string
		deferrable        bool
		cols              []string
		refTable          string
		refCols           []string
	}
	rows, err := pool.Query(context.Background(), `
		SELECT c.conrelid::regclass::text, c.conname::text, c.contype::text, c.condeferrable,
		       ARRAY(SELECT a.attname::text FROM unnest(c.conkey) WITH ORDINALITY AS k(attnum, n)
		             JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum ORDER BY k.n),
		       CASE WHEN c.contype = 'f' THEN c.confrelid::regclass::text ELSE '' END,
		       ARRAY(SELECT a.attname::text FROM unnest(COALESCE(c.confkey, '{}'::int2[])) WITH ORDINALITY AS k(attnum, n)
		             JOIN pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = k.attnum ORDER BY k.n)
		FROM pg_constraint c
		WHERE c.conrelid IN ('tracks'::regclass, 'ranks'::regclass) AND c.contype IN ('p', 'u', 'f')
		ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	cons, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (constraint, error) {
		var c constraint
		err := row.Scan(&c.table, &c.name, &c.kind, &c.deferrable, &c.cols, &c.refTable, &c.refCols)
		return c, err
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("AC-03/both primary keys are (org_id, id)", func(t *testing.T) {
		for _, table := range []string{"tracks", "ranks"} {
			var pks [][]string
			for _, c := range cons {
				if c.table == table && c.kind == "p" {
					pks = append(pks, c.cols)
				}
			}
			if len(pks) != 1 || !slices.Equal(pks[0], []string{"org_id", "id"}) {
				t.Errorf("%s primary key columns = %v, want one key on [org_id id]", table, pks)
			}
		}
	})
	t.Run("AC-03/every key and foreign key leads with org_id", func(t *testing.T) {
		for _, c := range cons {
			if len(c.cols) == 0 || c.cols[0] != "org_id" {
				t.Errorf("%s %s (%s) columns = %v, want org_id first", c.table, c.name, c.kind, c.cols)
			}
		}
	})
	t.Run("AC-03/ranks has a non-deferrable UNIQUE (org_id, track_id, id)", func(t *testing.T) {
		found := false
		for _, c := range cons {
			if c.table == "ranks" && (c.kind == "u" || c.kind == "p") && !c.deferrable &&
				slices.Equal(c.cols, []string{"org_id", "track_id", "id"}) {
				found = true
			}
		}
		if !found {
			t.Errorf("ranks keys = %+v, want a non-deferrable unique key on exactly [org_id track_id id]", cons)
		}
	})
	t.Run("AC-03/a rank's track is a composite foreign key within the organisation", func(t *testing.T) {
		found := false
		for _, c := range cons {
			if c.table == "ranks" && c.kind == "f" && c.refTable == "tracks" {
				found = slices.Equal(c.cols, []string{"org_id", "track_id"}) && slices.Equal(c.refCols, []string{"org_id", "id"})
				if !found {
					t.Errorf("ranks %s = %v -> tracks %v, want [org_id track_id] -> [org_id id]", c.name, c.cols, c.refCols)
				}
			}
		}
		if !found {
			t.Error("ranks has no foreign key to tracks on [org_id track_id] -> [org_id id]")
		}
	})
}

// ---------------------------------------------------------------------------
// AC-03: names on both tables, on insert and on rename

func TestAC03TrackAndRankNamesNeedAVisibleCharacterOnInsertAndRename(t *testing.T) {
	pool := testdb.New(t)
	a := qaOrg(t, pool, "QA Hospital")

	blanks := []struct{ what, value string }{
		{"empty", ""},
		{"a space", " "},
		{"a tab", "\t"},
		{"a newline", "\n"},
		{"a vertical tab", "\v"},
		{"a form feed", "\f"},
		{"a carriage return", "\r"},
		{"every ASCII whitespace character", " \t\n\v\f\r"},
	}
	// The code points the name checks remove before looking for a visible
	// character (chr(133) ... chr(65279) in 0003_tracks.sql).
	invisible := []rune{0x0085, 0x00A0, 0x1680, 0x180E,
		0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x200B,
		0x2028, 0x2029, 0x202F, 0x205F, 0x2060, 0x3000, 0xFEFF}
	all := " \t\n\v\f\r"
	for _, r := range invisible {
		blanks = append(blanks, struct{ what, value string }{fmt.Sprintf("U+%04X alone", r), string(r)})
		all += string(r)
	}
	blanks = append(blanks, struct{ what, value string }{"every blank character together", all})

	for _, w := range qaNameWrites() {
		for _, b := range blanks {
			t.Run(fmt.Sprintf("AC-03/%s %s is refused", w.what, b.what), func(t *testing.T) {
				err := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
					_, err := w.write(t, tx, b.value)
					return err
				})
				qaWant(t, err, "23514", w.check, "")
			})
		}
		t.Run(fmt.Sprintf("AC-03/%s with one visible character among every blank is accepted", w.what), func(t *testing.T) {
			err := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
				n, err := w.write(t, tx, all+"N"+all)
				if err == nil && n != 1 {
					t.Errorf("wrote %d rows, want 1", n)
				}
				return err
			})
			qaWant(t, err, "", "", "")
		})
	}
}

func TestAC03TrackAndRankNamesHoldAtMost200Characters(t *testing.T) {
	pool := testdb.New(t)
	a := qaOrg(t, pool, "QA Hospital")
	for _, letter := range []struct{ what, s string }{{"1-byte", "a"}, {"3-byte", "ก"}, {"4-byte", "\U0001F600"}} {
		for _, w := range qaNameWrites() {
			t.Run(fmt.Sprintf("AC-03/%s of 200 %s characters is accepted", w.what, letter.what), func(t *testing.T) {
				err := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
					n, err := w.write(t, tx, strings.Repeat(letter.s, 200))
					if err == nil && n != 1 {
						t.Errorf("wrote %d rows, want 1", n)
					}
					return err
				})
				qaWant(t, err, "", "", "")
			})
			t.Run(fmt.Sprintf("AC-03/%s of 201 %s characters is refused", w.what, letter.what), func(t *testing.T) {
				err := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
					_, err := w.write(t, tx, strings.Repeat(letter.s, 201))
					return err
				})
				qaWant(t, err, "23514", w.length, "")
			})
		}
	}
}

// ---------------------------------------------------------------------------
// AC-58: another organisation's IDs are refused exactly as unused ones

func TestAC58AnotherOrganisationsIDsAreRefusedExactlyAsUnusedOnes(t *testing.T) {
	pool := testdb.New(t)
	a := qaOrg(t, pool, "QA Hospital A")
	b := qaOrg(t, pool, "QA Hospital B")
	aNursing := qaCreate(t, pool, a, "Nursing", "PN", "RN")
	aPharmacy := qaCreate(t, pool, a, "Pharmacy", "Pharmacist")
	bMidwifery := qaCreate(t, pool, b, "Midwifery", "Junior", "Senior")
	bBefore := qaSnapshot(t, pool, b)
	unused := qaNewID(t, pool)
	aRN := aNursing.Ranks[1].ID

	tracks := []qaID{{"another organisation's track", bMidwifery.ID}, {"an unused ID", unused}}
	tracksAndOwn := append(slices.Clone(tracks), qaID{"another track of the organisation", aPharmacy.ID})
	ranksAndOwn := []qaID{{"another organisation's rank", bMidwifery.Ranks[0].ID}, {"an unused ID", unused},
		{"another rank of the organisation", aPharmacy.Ranks[0].ID}}

	cases := []struct {
		name, code, constraint string
		ids                    []qaID
		sql                    string
		args                   []any // after the ID, which is $1
	}{
		{"AC-58/a rank in another organisation's track is refused as in a track that exists nowhere",
			"23503", "ranks_track_fk", tracks,
			"INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 1)", nil},
		{"AC-58/UPDATE cannot give a track another organisation's track ID, refused as for an unused ID",
			"23514", "tracks_id_immutable", tracksAndOwn,
			"UPDATE tracks SET id = $1 WHERE id = $2", []any{aNursing.ID}},
		{"AC-58/an upsert cannot give a track another organisation's track ID, refused as for an unused ID",
			"23514", "tracks_id_immutable", tracksAndOwn,
			"INSERT INTO tracks (id, name) VALUES ($2, 'Upsert') ON CONFLICT (org_id, id) DO UPDATE SET id = $1", []any{aNursing.ID}},
		{"AC-58/MERGE cannot give a track another organisation's track ID, refused as for an unused ID",
			"23514", "tracks_id_immutable", tracksAndOwn,
			"MERGE INTO tracks t USING (SELECT $2::uuid AS id) s ON t.id = s.id WHEN MATCHED THEN UPDATE SET id = $1", []any{aNursing.ID}},
		{"AC-58/UPDATE cannot give a rank another organisation's rank ID, refused as for an unused ID",
			"23514", "ranks_id_immutable", ranksAndOwn,
			"UPDATE ranks SET id = $1 WHERE id = $2", []any{aRN}},
		{"AC-58/an upsert cannot give a rank another organisation's rank ID, refused as for an unused ID",
			"23514", "ranks_id_immutable", ranksAndOwn,
			"INSERT INTO ranks (id, track_id, name, level) VALUES ($2, $3, 'Upsert', 3) ON CONFLICT (org_id, id) DO UPDATE SET id = $1",
			[]any{aRN, aNursing.ID}},
		{"AC-58/MERGE cannot give a rank another organisation's rank ID, refused as for an unused ID",
			"23514", "ranks_id_immutable", ranksAndOwn,
			"MERGE INTO ranks r USING (SELECT $2::uuid AS id) s ON r.id = s.id WHEN MATCHED THEN UPDATE SET id = $1", []any{aRN}},
		{"AC-58/UPDATE cannot move a rank to another organisation's track, refused as for an unused ID",
			"23514", "ranks_track_immutable", tracksAndOwn,
			"UPDATE ranks SET track_id = $1 WHERE id = $2", []any{aRN}},
		{"AC-58/an upsert cannot move a rank to another organisation's track, refused as for an unused ID",
			"23514", "ranks_track_immutable", tracksAndOwn,
			"INSERT INTO ranks (id, track_id, name, level) VALUES ($2, $3, 'Upsert', 3) ON CONFLICT (org_id, id) DO UPDATE SET track_id = $1",
			[]any{aRN, aNursing.ID}},
		{"AC-58/MERGE cannot move a rank to another organisation's track, refused as for an unused ID",
			"23514", "ranks_track_immutable", tracksAndOwn,
			"MERGE INTO ranks r USING (SELECT $2::uuid AS id) s ON r.id = s.id WHEN MATCHED THEN UPDATE SET track_id = $1", []any{aRN}},
		{"AC-58/a track inserted for another organisation under its track's ID is refused as under an unused ID",
			"42501", "", tracks,
			"INSERT INTO tracks (org_id, id, name) VALUES ($2, $1, 'Midwifery')", []any{b}},
		{"AC-58/an upsert for another organisation under its track's ID is refused as under an unused ID",
			"42501", "", tracks,
			"INSERT INTO tracks (org_id, id, name) VALUES ($2, $1, 'Taken') ON CONFLICT (org_id, id) DO UPDATE SET name = 'Taken'", []any{b}},
		{"AC-58/an insert for another organisation that skips conflicts is refused under its track's ID as under an unused ID",
			"42501", "", tracks,
			"INSERT INTO tracks (org_id, id, name) VALUES ($2, $1, 'Midwifery') ON CONFLICT DO NOTHING", []any{b}},
		{"AC-58/a rank inserted for another organisation in its track is refused as in an unused track",
			"42501", "", tracks,
			"INSERT INTO ranks (org_id, track_id, name, level) VALUES ($2, $1, 'Middle', 3)", []any{b}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var first qaID
			var firstFields string
			for i, id := range c.ids {
				err := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
					_, err := tx.Exec(context.Background(), c.sql, append([]any{id.id}, c.args...)...)
					return err
				})
				qaWant(t, err, c.code, c.constraint, "")
				fields := qaFields(err, id.id)
				if i == 0 {
					first, firstFields = id, fields
					continue
				}
				if fields != firstFields {
					t.Errorf("the refusal differs beyond the ID\n%s: %s\n%s: %s", first.what, firstFields, id.what, fields)
				}
			}
		})
	}
	if got := qaSnapshot(t, pool, b); got != bBefore {
		t.Errorf("AC-58: Hospital B's rows after Hospital A's attempts =\n%s\nwant unchanged:\n%s", got, bBefore)
	}
}

// ---------------------------------------------------------------------------
// AC-58: reusing another organisation's IDs

func TestAC58ReusingAnotherOrganisationsIDsRevealsNothing(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := qaOrg(t, pool, "QA Hospital A")
	b := qaOrg(t, pool, "QA Hospital B")
	bMidwifery := qaCreate(t, pool, b, "Midwifery", "Junior", "Senior")
	bBefore, bList := qaSnapshot(t, pool, b), qaList(t, pool, b)
	bJunior, bSenior := bMidwifery.Ranks[0].ID, bMidwifery.Ranks[1].ID

	// Committed: Hospital A stores a track under B's track ID, with ranks
	// under B's rank IDs, at B's levels and with B's rank names.
	err := db.InOrg(ctx, pool, a, func(tx pgx.Tx) error {
		if err := qaExec(t, tx, 1, "INSERT INTO tracks (id, name) VALUES ($1, 'Pharmacy')", bMidwifery.ID); err != nil {
			return fmt.Errorf("track: %w", err)
		}
		return qaExec(t, tx, 2, "INSERT INTO ranks (id, track_id, name, level) VALUES ($1, $3, 'Junior', 1), ($2, $3, 'Senior', 2)",
			bJunior, bSenior, bMidwifery.ID)
	})

	t.Run("AC-58/reusing another organisation's track and rank IDs together succeeds", func(t *testing.T) {
		if err != nil {
			t.Fatalf("error = %v, want none", err)
		}
	})
	t.Run("AC-03/a rank may have the level and name of another organisation's rank in a track of the same ID", func(t *testing.T) {
		if err != nil {
			t.Fatalf("error = %v, want none", err)
		}
	})
	t.Run("AC-58/the organisation lists only its own track under the reused IDs", func(t *testing.T) {
		want := []track.Track{{ID: bMidwifery.ID, Name: "Pharmacy", Ranks: []track.Rank{
			{ID: bJunior, Name: "Junior", Level: 1}, {ID: bSenior, Name: "Senior", Level: 2}}}}
		if got := qaList(t, pool, a); !reflect.DeepEqual(got, want) {
			t.Errorf("Hospital A's tracks = %+v, want only %+v", got, want)
		}
		var orgs []string
		qaErr := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT org_id::text FROM tracks WHERE id = $1
				UNION ALL SELECT org_id::text FROM ranks WHERE id = ANY($2::uuid[])`, bMidwifery.ID, []string{bJunior, bSenior})
			if err != nil {
				return err
			}
			orgs, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
		if qaErr != nil || !slices.Equal(orgs, []string{a, a, a}) {
			t.Errorf("rows under the reused IDs visible to Hospital A belong to %v (error %v), want Hospital A's three", orgs, qaErr)
		}
	})
	t.Run("AC-58/the other organisation's track and ranks are unchanged", func(t *testing.T) {
		if got := qaSnapshot(t, pool, b); got != bBefore {
			t.Errorf("Hospital B's rows =\n%s\nwant unchanged:\n%s", got, bBefore)
		}
		if got := qaList(t, pool, b); !reflect.DeepEqual(got, bList) {
			t.Errorf("Hospital B's tracks = %+v, want unchanged %+v", got, bList)
		}
	})
}

// ---------------------------------------------------------------------------
// AC-58: without an organisation

func TestAC58WithoutAnOrganisationNothingIsWrittenOrSeen(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := qaOrg(t, pool, "QA Hospital A")
	aNursing := qaCreate(t, pool, a, "Nursing", "PN", "RN")
	aBefore := qaSnapshot(t, pool, a)

	empty := ""
	for _, scope := range []struct {
		what    string
		setting *string
	}{{"no organisation set", nil}, {"the organisation set to empty", &empty}} {
		inserts := []struct {
			what string
			sql  string
			args []any
		}{
			{"a track", "INSERT INTO tracks (name) VALUES ('Pharmacy')", nil},
			{"a track naming an organisation", "INSERT INTO tracks (org_id, name) VALUES ($1, 'Pharmacy')", []any{a}},
			{"a rank", "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'Charge', 3)", []any{aNursing.ID}},
			{"a rank naming an organisation", "INSERT INTO ranks (org_id, track_id, name, level) VALUES ($1, $2, 'Charge', 3)", []any{a, aNursing.ID}},
		}
		for _, ins := range inserts {
			t.Run(fmt.Sprintf("AC-58/with %s, %s is refused by row-level security", scope.what, ins.what), func(t *testing.T) {
				err := qaUnscoped(t, pool, scope.setting, false, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, ins.sql, ins.args...)
					return err
				})
				qaWant(t, err, "42501", "", "")
			})
		}
		t.Run(fmt.Sprintf("AC-58/with %s, no track or rank is visible or reachable, even committed", scope.what), func(t *testing.T) {
			err := qaUnscoped(t, pool, scope.setting, true, func(tx pgx.Tx) error {
				for _, stmt := range []struct {
					sql  string
					args []any
				}{
					{"SELECT 1 FROM tracks", nil},
					{"SELECT 1 FROM ranks", nil},
					{"SELECT 1 FROM tracks WHERE id = $1", []any{aNursing.ID}},
					{"SELECT 1 FROM ranks WHERE track_id = $1", []any{aNursing.ID}},
					{"UPDATE tracks SET name = 'Taken'", nil},
					{"UPDATE ranks SET name = name || ' taken'", nil},
					{"DELETE FROM ranks", nil},
					{"DELETE FROM tracks", nil},
				} {
					if err := qaExec(t, tx, 0, stmt.sql, stmt.args...); err != nil {
						return fmt.Errorf("%s: %w", stmt.sql, err)
					}
				}
				got, err := track.List(ctx, tx)
				if err != nil || len(got) != 0 {
					t.Errorf("List = %+v, %v; want no tracks and no error", got, err)
				}
				return nil
			})
			qaWant(t, err, "", "", "")
		})
	}
	if got := qaSnapshot(t, pool, a); got != aBefore {
		t.Errorf("AC-58: Hospital A's rows after the attempts without an organisation =\n%s\nwant unchanged:\n%s", got, aBefore)
	}
}

// ---------------------------------------------------------------------------
// AC-58: one organisation against another's rows

func TestAC58AnOrganisationCannotReachAnotherOrganisationsTracksAndRanks(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := qaOrg(t, pool, "QA Hospital A")
	b := qaOrg(t, pool, "QA Hospital B")
	aNursing := qaCreate(t, pool, a, "Nursing", "PN", "RN")
	bMidwifery := qaCreate(t, pool, b, "Midwifery", "Junior", "Senior")
	bBefore, bList := qaSnapshot(t, pool, b), qaList(t, pool, b)
	aRN := aNursing.Ranks[1].ID
	bTrack, bJunior, bSenior := bMidwifery.ID, bMidwifery.Ranks[0].ID, bMidwifery.Ranks[1].ID

	type stmt struct {
		what string
		sql  string
		args []any
	}
	refused := []stmt{
		{"insert a track for it", "INSERT INTO tracks (org_id, name) VALUES ($1, 'Pharmacy')", []any{b}},
		{"insert a rank for it, in its track", "INSERT INTO ranks (org_id, track_id, name, level) VALUES ($1, $2, 'Middle', 3)", []any{b, bTrack}},
		{"upsert its track", "INSERT INTO tracks (org_id, id, name) VALUES ($1, $2, 'Taken') ON CONFLICT (org_id, id) DO UPDATE SET name = 'Taken'", []any{b, bTrack}},
		{"upsert its rank", "INSERT INTO ranks (org_id, id, track_id, name, level) VALUES ($1, $2, $3, 'Taken', 1) ON CONFLICT (org_id, id) DO UPDATE SET name = 'Taken'", []any{b, bJunior, bTrack}},
		{"hand it a track", "UPDATE tracks SET org_id = $1 WHERE id = $2", []any{b, aNursing.ID}},
		{"hand it a rank", "UPDATE ranks SET org_id = $1 WHERE id = $2", []any{b, aRN}},
		{"hand it a track by upsert", "INSERT INTO tracks (id, name) VALUES ($2, 'Nursing') ON CONFLICT (org_id, id) DO UPDATE SET org_id = $1", []any{b, aNursing.ID}},
		{"hand it a track by MERGE", "MERGE INTO tracks t USING (SELECT $2::uuid AS id) s ON t.id = s.id WHEN MATCHED THEN UPDATE SET org_id = $1", []any{b, aNursing.ID}},
		{"hand it a rank by MERGE", "MERGE INTO ranks r USING (SELECT $2::uuid AS id) s ON r.id = s.id WHEN MATCHED THEN UPDATE SET org_id = $1", []any{b, aRN}},
	}
	for _, s := range refused {
		t.Run("AC-58/Hospital A cannot "+s.what+", refused by row-level security", func(t *testing.T) {
			err := db.InOrg(ctx, pool, a, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, s.sql, s.args...)
				return err
			})
			qaWant(t, err, "42501", "", "")
		})
	}

	reachNothing := []stmt{
		{"read its track by ID", "SELECT 1 FROM tracks WHERE id = $1", []any{bTrack}},
		{"read its tracks by organisation", "SELECT 1 FROM tracks WHERE org_id = $1", []any{b}},
		{"read its track by name", "SELECT 1 FROM tracks WHERE name = 'Midwifery'", nil},
		{"read its rank by ID", "SELECT 1 FROM ranks WHERE id = $1", []any{bJunior}},
		{"read its ranks by track", "SELECT 1 FROM ranks WHERE track_id = $1", []any{bTrack}},
		{"read its ranks by organisation", "SELECT 1 FROM ranks WHERE org_id = $1", []any{b}},
		{"rename its track", "UPDATE tracks SET name = 'Taken' WHERE id = $1", []any{bTrack}},
		{"rename its tracks by organisation", "UPDATE tracks SET name = 'Taken' WHERE org_id = $1", []any{b}},
		{"rename and reorder its rank", "UPDATE ranks SET name = 'Taken', level = 9 WHERE id = $1", []any{bJunior}},
		{"rename its ranks by track", "UPDATE ranks SET name = name || ' taken' WHERE track_id = $1", []any{bTrack}},
		{"rename its track by MERGE", "MERGE INTO tracks t USING (SELECT $1::uuid AS id) s ON t.id = s.id WHEN MATCHED THEN UPDATE SET name = 'Taken'", []any{bTrack}},
		{"rename its rank by MERGE", "MERGE INTO ranks r USING (SELECT $1::uuid AS id) s ON r.id = s.id WHEN MATCHED THEN UPDATE SET name = 'Taken'", []any{bJunior}},
		{"delete its rank", "DELETE FROM ranks WHERE id = $1", []any{bJunior}},
		{"delete its ranks by track", "DELETE FROM ranks WHERE track_id = $1", []any{bTrack}},
		{"delete its ranks by organisation", "DELETE FROM ranks WHERE org_id = $1", []any{b}},
		{"delete its rank by MERGE", "MERGE INTO ranks r USING (SELECT $1::uuid AS id) s ON r.id = s.id WHEN MATCHED THEN DELETE", []any{bSenior}},
		{"delete its track", "DELETE FROM tracks WHERE id = $1", []any{bTrack}},
		{"delete its tracks by organisation", "DELETE FROM tracks WHERE org_id = $1", []any{b}},
		{"delete its track by MERGE", "MERGE INTO tracks t USING (SELECT $1::uuid AS id) s ON t.id = s.id WHEN MATCHED THEN DELETE", []any{bTrack}},
	}
	for _, s := range reachNothing {
		t.Run("AC-58/Hospital A cannot "+s.what+", which reaches no row, committed", func(t *testing.T) {
			err := db.InOrg(ctx, pool, a, func(tx pgx.Tx) error { return qaExec(t, tx, 0, s.sql, s.args...) })
			qaWant(t, err, "", "", "")
		})
	}
	t.Run("AC-58/Hospital A lists only its own track", func(t *testing.T) {
		if got := qaList(t, pool, a); len(got) != 1 || got[0].ID != aNursing.ID {
			t.Errorf("Hospital A's tracks = %+v, want only Nursing %s", got, aNursing.ID)
		}
	})
	t.Run("AC-58/whole-table writes of Hospital A reach only its own rows, committed", func(t *testing.T) {
		err := db.InOrg(ctx, pool, a, func(tx pgx.Tx) error {
			if err := qaExec(t, tx, 2, "UPDATE ranks SET name = name"); err != nil {
				return err
			}
			if err := qaExec(t, tx, 1, "UPDATE tracks SET name = name"); err != nil {
				return err
			}
			if err := qaExec(t, tx, 2, "DELETE FROM ranks"); err != nil {
				return err
			}
			return qaExec(t, tx, 1, "DELETE FROM tracks")
		})
		qaWant(t, err, "", "", "")
	})

	t.Run("AC-58/Hospital B's tracks and ranks are intact after Hospital A's committed attempts", func(t *testing.T) {
		if got := qaSnapshot(t, pool, b); got != bBefore {
			t.Errorf("Hospital B's rows =\n%s\nwant unchanged:\n%s", got, bBefore)
		}
		if got := qaList(t, pool, b); !reflect.DeepEqual(got, bList) {
			t.Errorf("Hospital B's tracks = %+v, want unchanged %+v", got, bList)
		}
	})
}

// ---------------------------------------------------------------------------
// AC-58: org_id defaults to the current organisation

func TestAC58OrgIDDefaultsToTheCurrentOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := qaOrg(t, pool, "QA Hospital A")

	t.Run("AC-58/a track and a rank inserted without org_id belong to the current organisation", func(t *testing.T) {
		err := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
			var trackID, trackOrg, rankOrg string
			if err := tx.QueryRow(ctx, "INSERT INTO tracks (name) VALUES ('Nursing') RETURNING id::text, org_id::text").Scan(&trackID, &trackOrg); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 1) RETURNING org_id::text", trackID).Scan(&rankOrg); err != nil {
				return err
			}
			if trackOrg != a || rankOrg != a {
				t.Errorf("org_id of the track = %s, of the rank = %s; want %s for both", trackOrg, rankOrg, a)
			}
			return nil
		})
		qaWant(t, err, "", "", "")
	})
	t.Run("AC-58/a track Create stores belongs, with its ranks, to the current organisation", func(t *testing.T) {
		err := qaRolledBack(t, pool, a, func(tx pgx.Tx) error {
			created, err := track.Create(ctx, tx, "Pharmacy", []string{"Pharmacist", "Senior Pharmacist"})
			if err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `SELECT org_id::text FROM tracks WHERE id = $1
				UNION ALL SELECT org_id::text FROM ranks WHERE track_id = $1`, created.ID)
			if err != nil {
				return err
			}
			orgs, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			if !slices.Equal(orgs, []string{a, a, a}) {
				t.Errorf("org_id of the track and its ranks = %v, want %s for all three", orgs, a)
			}
			return nil
		})
		qaWant(t, err, "", "", "")
	})
}

// ---------------------------------------------------------------------------
// Helpers. Every name starts with qa so it cannot collide with the
// developer's helpers in this package.

var qaErrRolledBack = errors.New("qa: rolled back by the test")

// qaOrg creates and commits an organisation through org.CreateOrg.
func qaOrg(t *testing.T, pool *pgxpool.Pool, name string) string {
	t.Helper()
	o, err := org.CreateOrg(context.Background(), pool, name)
	if err != nil {
		t.Fatalf("CreateOrg %q: %v", name, err)
	}
	return o.ID
}

// qaCreate creates and commits a track with ranks through track.Create.
func qaCreate(t *testing.T, pool *pgxpool.Pool, orgID, name string, ranks ...string) track.Track {
	t.Helper()
	var tr track.Track
	err := db.InOrg(context.Background(), pool, orgID, func(tx pgx.Tx) error {
		var err error
		tr, err = track.Create(context.Background(), tx, name, ranks)
		return err
	})
	if err != nil {
		t.Fatalf("create track %q: %v", name, err)
	}
	return tr
}

// qaList lists the committed tracks of an organisation through track.List.
func qaList(t *testing.T, pool *pgxpool.Pool, orgID string) []track.Track {
	t.Helper()
	var tracks []track.Track
	err := qaRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
		var err error
		tracks, err = track.List(context.Background(), tx)
		return err
	})
	if err != nil {
		t.Fatalf("list tracks: %v", err)
	}
	return tracks
}

// qaSnapshot renders every column of an organisation's committed tracks and
// ranks, read in its own scope.
func qaSnapshot(t *testing.T, pool *pgxpool.Pool, orgID string) string {
	t.Helper()
	var tracks, ranks string
	err := qaRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT COALESCE((SELECT string_agg(format('%s|%s|%s|%s', id, org_id, name, created_at), E'\n' ORDER BY id) FROM tracks), ''),
			       COALESCE((SELECT string_agg(format('%s|%s|%s|%s|%s', id, org_id, track_id, name, level), E'\n' ORDER BY id) FROM ranks), '')`,
		).Scan(&tracks, &ranks)
	})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if tracks == "" {
		t.Fatalf("snapshot of organisation %s: no tracks, want the fixture's", orgID)
	}
	return "tracks:\n" + tracks + "\nranks:\n" + ranks
}

// qaNewID returns a fresh UUID that names nothing.
func qaNewID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// qaRolledBack runs fn in a transaction scoped to orgID by db.InOrg and rolls
// it back. It returns fn's error, or nil when fn succeeded.
func qaRolledBack(t *testing.T, pool *pgxpool.Pool, orgID string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	err := db.InOrg(context.Background(), pool, orgID, func(tx pgx.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return qaErrRolledBack
	})
	if errors.Is(err, qaErrRolledBack) {
		return nil
	}
	return err
}

// qaUnscoped runs fn in a transaction no organisation scopes: app.org_id is
// left unset when setting is nil, and set to *setting otherwise. It commits
// when commit is true and fn succeeded, and rolls back otherwise.
func qaUnscoped(t *testing.T, pool *pgxpool.Pool, setting *string, commit bool, fn func(tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if setting != nil {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", *setting); err != nil {
			t.Fatal(err)
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	if commit {
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}
	return nil
}

// qaTrack inserts a track with plain SQL and returns its ID.
func qaTrack(t *testing.T, tx pgx.Tx, name string) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(context.Background(), "INSERT INTO tracks (name) VALUES ($1) RETURNING id::text", name).Scan(&id); err != nil {
		t.Fatalf("insert track %q: %v", name, err)
	}
	return id
}

// qaRank inserts a rank with plain SQL and returns its ID.
func qaRank(t *testing.T, tx pgx.Tx, trackID, name string, level int) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(context.Background(),
		"INSERT INTO ranks (track_id, name, level) VALUES ($1, $2, $3) RETURNING id::text", trackID, name, level,
	).Scan(&id); err != nil {
		t.Fatalf("insert rank %q: %v", name, err)
	}
	return id
}

// qaLadder is Nursing with PN (1) and RN (2), and Pharmacy with Pharmacist (1).
type qaLadder struct{ nursing, pharmacy, pn, rn, pharmacist string }

func qaNewLadder(t *testing.T, tx pgx.Tx) qaLadder {
	t.Helper()
	l := qaLadder{nursing: qaTrack(t, tx, "Nursing"), pharmacy: qaTrack(t, tx, "Pharmacy")}
	l.pn = qaRank(t, tx, l.nursing, "PN", 1)
	l.rn = qaRank(t, tx, l.nursing, "RN", 2)
	l.pharmacist = qaRank(t, tx, l.pharmacy, "Pharmacist", 1)
	return l
}

// qaExec runs one statement and, when it succeeds and wantRows is not -1,
// fails the test unless it touched exactly wantRows rows.
func qaExec(t *testing.T, tx pgx.Tx, wantRows int64, sql string, args ...any) error {
	t.Helper()
	tag, err := tx.Exec(context.Background(), sql, args...)
	if err != nil {
		return err
	}
	if wantRows >= 0 && tag.RowsAffected() != wantRows {
		t.Errorf("%s touched %d rows, want %d", sql, tag.RowsAffected(), wantRows)
	}
	return nil
}

// qaCase is one statement against a fresh ladder in a rolled-back transaction.
type qaCase struct {
	name       string
	run        func(t *testing.T, tx pgx.Tx, l qaLadder) error
	code       string // empty: accepted
	constraint string
	column     string
}

func qaRunCases(t *testing.T, pool *pgxpool.Pool, orgID string, cases []qaCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := qaRolledBack(t, pool, orgID, func(tx pgx.Tx) error { return c.run(t, tx, qaNewLadder(t, tx)) })
			qaWant(t, err, c.code, c.constraint, c.column)
		})
	}
}

// qaWant fails the test unless err is nil (code empty), or a PostgreSQL error
// with the SQLSTATE code raised by constraint and naming column, where those
// are given. A 42501 must be a row-level security refusal, not a missing
// privilege.
func qaWant(t *testing.T, err error, code, constraint, column string) {
	t.Helper()
	if code == "" {
		if err != nil {
			t.Errorf("error = %v, want none", err)
		}
		return
	}
	pgErr := qaPg(err)
	switch {
	case !qaRefused(err, code, constraint):
		t.Errorf("error = %v (%s), want SQLSTATE %s %s", err, qaFields(err, ""), code, constraint)
	case column != "" && pgErr.ColumnName != column:
		t.Errorf("error = %v on column %q, want column %q", err, pgErr.ColumnName, column)
	case code == "42501" && !strings.Contains(pgErr.Message, "row-level security"):
		t.Errorf("error = %v, want a row-level security refusal, not a missing privilege", err)
	}
}

func qaPg(err error) *pgconn.PgError {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr
	}
	return nil
}

// qaRefused reports whether err is a PostgreSQL error with SQLSTATE code,
// raised by constraint when constraint is not empty.
func qaRefused(err error, code, constraint string) bool {
	pgErr := qaPg(err)
	return pgErr != nil && pgErr.Code == code && (constraint == "" || pgErr.ConstraintName == constraint)
}

type qaID struct{ what, id string }

// qaFields renders every field err gives its caller, with id replaced by a
// placeholder, so two refusals can be compared field by field apart from the
// ID they were given.
func qaFields(err error, id string) string {
	if err == nil {
		return "<nil>"
	}
	hide := func(s string) string {
		if id == "" {
			return s
		}
		return strings.ReplaceAll(s, id, "<id>")
	}
	pgErr := qaPg(err)
	if pgErr == nil {
		return "not a database error: " + hide(err.Error())
	}
	var b strings.Builder
	fmt.Fprintf(&b, "error=%q", hide(err.Error()))
	v := reflect.ValueOf(*pgErr)
	for i := 0; i < v.NumField(); i++ {
		fmt.Fprintf(&b, " %s=%q", v.Type().Field(i).Name, hide(fmt.Sprint(v.Field(i).Interface())))
	}
	return b.String()
}

// qaNameWrite writes name into tracks or ranks, on insert or on rename.
type qaNameWrite struct {
	what, check, length string
	write               func(t *testing.T, tx pgx.Tx, name string) (int64, error)
}

func qaNameWrites() []qaNameWrite {
	exec := func(tx pgx.Tx, sql string, args ...any) (int64, error) {
		tag, err := tx.Exec(context.Background(), sql, args...)
		return tag.RowsAffected(), err
	}
	return []qaNameWrite{
		{"a track inserted as", "tracks_name_check", "tracks_name_length", func(t *testing.T, tx pgx.Tx, name string) (int64, error) {
			return exec(tx, "INSERT INTO tracks (name) VALUES ($1)", name)
		}},
		{"a track renamed to", "tracks_name_check", "tracks_name_length", func(t *testing.T, tx pgx.Tx, name string) (int64, error) {
			return exec(tx, "UPDATE tracks SET name = $2 WHERE id = $1", qaTrack(t, tx, "Nursing"), name)
		}},
		{"a rank inserted as", "ranks_name_check", "ranks_name_length", func(t *testing.T, tx pgx.Tx, name string) (int64, error) {
			return exec(tx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, $2, 1)", qaTrack(t, tx, "Nursing"), name)
		}},
		{"a rank renamed to", "ranks_name_check", "ranks_name_length", func(t *testing.T, tx pgx.Tx, name string) (int64, error) {
			return exec(tx, "UPDATE ranks SET name = $2 WHERE id = $1", qaRank(t, tx, qaTrack(t, tx, "Nursing"), "RN", 1), name)
		}},
	}
}
