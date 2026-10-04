package track_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

func TestAC03CreateAndList(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if _, err := track.Create(ctx, tx, "Nursing", []string{"PN", "RN", "Senior RN"}); err != nil {
			return err
		}
		if _, err := track.Create(ctx, tx, "Medicine", []string{"Intern", "Resident", "Fellow", "Attending"}); err != nil {
			return err
		}
		tracks, err := track.List(ctx, tx)
		if err != nil {
			return err
		}
		if len(tracks) != 2 || tracks[0].Name != "Medicine" || tracks[1].Name != "Nursing" {
			t.Fatalf("tracks = %+v, want Medicine then Nursing", tracks)
		}
		var got []string
		for i, r := range tracks[1].Ranks {
			got = append(got, r.Name)
			if want := eligibility.LowestRankLevel + i; r.Level != want {
				t.Errorf("rank %s level = %d, want %d", r.Name, r.Level, want)
			}
		}
		if len(got) != 3 || got[0] != "PN" || got[2] != "Senior RN" {
			t.Errorf("Nursing ranks = %v, want [PN RN Senior RN]", got)
		}
		return nil
	})
}

func TestCreateErrors(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		_, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		return err
	})

	tests := []struct {
		name  string
		track string
		ranks []string
		want  error
	}{
		{"empty track name", " ", []string{"RN"}, track.ErrEmptyName},
		{"no ranks", "Pharmacy", nil, track.ErrNoRanks},
		{"empty rank name", "Pharmacy", []string{"Pharmacist", " "}, track.ErrEmptyName},
		{"duplicate track", "Nursing", []string{"RN"}, track.ErrDuplicateName},
		{"duplicate rank", "Pharmacy", []string{"Pharmacist", "Pharmacist"}, track.ErrDuplicateRank},
		{"an empty list of ranks", "Pharmacy", []string{}, track.ErrNoRanks},
		{"a track name of invisible spaces only", "\u200b\u00a0\u3000", []string{"RN"}, track.ErrEmptyName},
		{"a rank name of invisible spaces only", "Pharmacy", []string{"\ufeff\u2060"}, track.ErrEmptyName},
		{"duplicate track once trimmed", "\u00a0Nursing\t", []string{"RN"}, track.ErrDuplicateName},
		{"AC-03/duplicate rank once trimmed", "Pharmacy", []string{"Pharmacist", "Senior", " Pharmacist\u200b"}, track.ErrDuplicateRank},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := createThenCommit(t, pool, o.ID, tt.track, tt.ranks)
			if !errors.Is(err, tt.want) {
				t.Errorf("Create error = %v, want %v", err, tt.want)
			}
			testdb.NoDatabaseError(t, err)
		})
	}
	// Each refusal's transaction was committed, so anything a refused Create
	// left in it would be listed.
	if got := tracksOf(t, pool, o.ID); len(got) != 1 || got[0].Name != "Nursing" || len(got[0].Ranks) != 1 {
		t.Errorf("tracks after the refusals = %+v, want only Nursing, with its one rank", got)
	}
}

// Every store refuses a bad name with the same errors, so a caller can branch
// on them whatever it stores.
func TestCreateUsesTheSharedNameErrors(t *testing.T) {
	if track.ErrEmptyName != names.ErrEmpty || track.ErrEmptyName != org.ErrEmptyName {
		t.Errorf("track.ErrEmptyName = %v, want names.ErrEmpty, which org.ErrEmptyName is", track.ErrEmptyName)
	}
	if track.ErrInvalidName != names.ErrInvalid || track.ErrInvalidName != org.ErrInvalidName {
		t.Errorf("track.ErrInvalidName = %v, want names.ErrInvalid, which org.ErrInvalidName is", track.ErrInvalidName)
	}
}

// A track or rank name PostgreSQL cannot store as text, or one longer than
// names.MaxLength once trimmed, is refused before the database is reached,
// and the error does not quote it. The database would refuse the long names
// with the same error, so each Create runs on a transaction that fails the
// test if Create reaches it.
func TestCreateRefusesAnInvalidName(t *testing.T) {
	ctx := context.Background()
	invalid := map[string]string{
		"a NUL byte":                  "Phar\x00macy",
		"a byte that is not UTF-8":    "Phar\xffmacy",
		"a cut-off UTF-8 sequence":    "Pharmacy\xe0\xb8",
		"one character over the cap":  strings.Repeat("ก", names.MaxLength+1),
		"over the cap once trimmed":   "\u00a0" + strings.Repeat("a", names.MaxLength) + " a\u00a0",
		"four-byte characters, over":  strings.Repeat("\U0001F600", names.MaxLength+1),
		"a NUL byte between spaces":   " \x00 ",
		"invalid UTF-8 between space": " \xff ",
	}
	for what, name := range invalid {
		for _, c := range []struct {
			where string
			call  func(tx pgx.Tx) error
		}{
			{"track name", func(tx pgx.Tx) error {
				_, err := track.Create(ctx, tx, name, []string{"RN"})
				return err
			}},
			{"rank name", func(tx pgx.Tx) error {
				_, err := track.Create(ctx, tx, "Pharmacy", []string{"Pharmacist", name})
				return err
			}},
		} {
			t.Run(c.where+" with "+what, func(t *testing.T) {
				err := c.call(testdb.NoDatabaseTx(t))
				if !errors.Is(err, track.ErrInvalidName) || errors.Is(err, track.ErrEmptyName) {
					t.Errorf("error = %v, want ErrInvalidName only", err)
				}
				testdb.NoDatabaseError(t, err)
				quoted := strconv.Quote(name)
				if err != nil && (strings.Contains(err.Error(), name) || strings.Contains(err.Error(), quoted[1:len(quoted)-1])) {
					t.Errorf("error %.80q quotes the name", err)
				}
			})
		}
	}
}

// Names are stored trimmed, the longest Create accepts fits the database, and
// Create returns the track exactly as List reads it back.
func TestAC03CreateReturnsTheTrackAsStored(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	longest := strings.Repeat("\U0001F600", names.MaxLength)

	var created []track.Track
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, in := range []struct {
			name  string
			ranks []string
		}{
			{"\u200b Nursing\u00a0\n", []string{" PN", "RN\u3000", "\tSenior\u00a0RN \ufeff"}},
			{" " + longest + " ", []string{"\u00a0" + longest, "พยาบาลวิชาชีพ"}},
		} {
			tr, err := track.Create(ctx, tx, in.name, in.ranks)
			if err != nil {
				return err
			}
			created = append(created, tr)
		}
		return nil
	})

	// Eligibility compares a person's rank level with a shift's minimum, and
	// refuses a level below eligibility.LowestRankLevel as no rank at all, so
	// the lowest rank of a track must be at that level.
	t.Run("AC-03/names are trimmed and ranks run upward from the lowest rank level", func(t *testing.T) {
		nursing := created[0]
		if nursing.Name != "Nursing" {
			t.Errorf("name = %q, want %q", nursing.Name, "Nursing")
		}
		lowest := eligibility.LowestRankLevel
		want := []struct {
			name  string
			level int
		}{{"PN", lowest}, {"RN", lowest + 1}, {"Senior\u00a0RN", lowest + 2}}
		if len(nursing.Ranks) != len(want) {
			t.Fatalf("ranks = %+v, want %d", nursing.Ranks, len(want))
		}
		for i, w := range want {
			r := nursing.Ranks[i]
			if r.Name != w.name || r.Level != w.level || r.ID == "" {
				t.Errorf("rank %d = %+v, want %q at level %d with an ID", i, r, w.name, w.level)
			}
		}
	})
	t.Run("AC-03/names of the maximum length are stored whole", func(t *testing.T) {
		if created[1].Name != longest || created[1].Ranks[0].Name != longest {
			t.Errorf("track %d characters, first rank %d characters; want %d each",
				len([]rune(created[1].Name)), len([]rune(created[1].Ranks[0].Name)), names.MaxLength)
		}
	})
	t.Run("AC-03/List reads back what Create returned", func(t *testing.T) {
		// Which of the two names sorts first depends on the database's
		// collation, so each is looked for whole.
		got := tracksOf(t, pool, o.ID)
		if len(got) != len(created) {
			t.Fatalf("List = %+v, want the %d tracks created", got, len(created))
		}
		for _, want := range created {
			if !containsTrack(got, want) {
				t.Errorf("List =\n%+v\nwant among them what Create returned:\n%+v", got, want)
			}
		}
	})
}

// AC-03: a rank's name is unique only within its track; two tracks may both
// have a rank called Senior.
func TestAC03RankNamesAreUniqueOnlyWithinATrack(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	create(t, pool, o.ID, "Nursing", "Junior", "Senior")
	create(t, pool, o.ID, "Pharmacy", "Junior", "Senior")

	got := tracksOf(t, pool, o.ID)
	if len(got) != 2 || got[0].Name != "Nursing" || got[1].Name != "Pharmacy" {
		t.Fatalf("stored tracks = %+v, want Nursing and Pharmacy", got)
	}
	lowest := eligibility.LowestRankLevel
	want := fmt.Sprintf("%d Junior, %d Senior", lowest, lowest+1)
	for _, tr := range got {
		var ranks []string
		for _, r := range tr.Ranks {
			ranks = append(ranks, fmt.Sprintf("%d %s", r.Level, r.Name))
		}
		if strings.Join(ranks, ", ") != want {
			t.Errorf("%s's stored ranks = %v, want %s", tr.Name, ranks, want)
		}
	}
}

// List orders ranks by level, not by when or in which order they were
// written, and shows a track that has lost its ranks rather than hiding it.
func TestAC03ListOrdersRanksByLevel(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		midwifery := insertTrack(t, tx, "Midwifery")
		insertRank(t, tx, midwifery, "Senior", 3)
		insertRank(t, tx, midwifery, "Junior", 1)
		insertRank(t, tx, midwifery, "Middle", 2)
		insertTrack(t, tx, "Chaplaincy")
		return nil
	})

	got := tracksOf(t, pool, o.ID)
	if len(got) != 2 || got[0].Name != "Chaplaincy" || got[1].Name != "Midwifery" {
		t.Fatalf("tracks = %+v, want Chaplaincy then Midwifery", got)
	}
	t.Run("AC-03/ranks come lowest first", func(t *testing.T) {
		var levels []string
		for _, r := range got[1].Ranks {
			levels = append(levels, fmt.Sprintf("%d %s", r.Level, r.Name))
		}
		if strings.Join(levels, ", ") != "1 Junior, 2 Middle, 3 Senior" {
			t.Errorf("Midwifery ranks = %v, want 1 Junior, 2 Middle, 3 Senior", levels)
		}
	})
	t.Run("a track without ranks is listed with none", func(t *testing.T) {
		if got[0].ID == "" || len(got[0].Ranks) != 0 {
			t.Errorf("Chaplaincy = %+v, want an ID and no ranks", got[0])
		}
	})
}

// AC-58: each organisation has its own tracks. A name is unique only within
// one organisation, and another organisation's tracks are hidden.
func TestAC58EachOrganisationHasItsOwnTracks(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	var orgIDs, trackIDs []string
	for _, name := range []string{"Hospital A", "Hospital B"} {
		o, err := org.CreateOrg(ctx, pool, name)
		if err != nil {
			t.Fatal(err)
		}
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			created, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
			if err != nil {
				return err
			}
			trackIDs = append(trackIDs, created.ID)
			return nil
		})
		orgIDs = append(orgIDs, o.ID)
	}

	testdb.InOrg(t, pool, orgIDs[0], func(tx pgx.Tx) error {
		tracks, err := track.List(ctx, tx)
		if err != nil {
			return err
		}
		if len(tracks) != 1 || tracks[0].ID != trackIDs[0] {
			t.Errorf("tracks visible to Hospital A = %+v, want only its own %s", tracks, trackIDs[0])
		}
		return nil
	})

	t.Run("AC-58/the other organisation sees only its own track and ranks", func(t *testing.T) {
		got := tracksOf(t, pool, orgIDs[1])
		if len(got) != 1 || got[0].ID != trackIDs[1] || len(got[0].Ranks) != 1 {
			t.Errorf("tracks visible to Hospital B = %+v, want only its own %s with one rank", got, trackIDs[1])
		}
	})
	t.Run("AC-58/a name another organisation uses is free", func(t *testing.T) {
		for i, orgID := range orgIDs {
			got := tracksOf(t, pool, orgID)
			if len(got) != 1 || got[0].ID != trackIDs[i] || got[0].Name != "Nursing" {
				t.Errorf("tracks of organisation %d = %+v, want only its own Nursing, %s", i, got, trackIDs[i])
			}
		}
	})
}

// AC-58: a transaction that no organisation scopes, or one scoped to an
// organisation that does not exist, sees no track and can add none. Create
// says the organisation is not found, as the unit edits do, and leaves the
// transaction usable: it commits, and no organisation has the track.
func TestAC58OutsideAnOrganisationNoTrackIsVisibleOrAdded(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t) // sees every organisation's tracks
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	create(t, pool, a.ID, "Nursing", "RN")

	for what, begin := range map[string]func(t *testing.T) pgx.Tx{
		"AC-58/no organisation": func(t *testing.T) pgx.Tx {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tx.Rollback(ctx) }) // nothing in it is kept
			return tx
		},
		"AC-58/an organisation that does not exist": func(t *testing.T) pgx.Tx {
			return testdb.BeginInOrg(t, pool, testdb.NewID(t, pool), pgx.ReadCommitted)
		},
	} {
		t.Run(what, func(t *testing.T) {
			tx := begin(t)
			if got, err := track.List(ctx, tx); err != nil || len(got) != 0 {
				t.Errorf("List = %+v, %v; want no tracks and no error", got, err)
			}
			// A name no other test uses, so that it can be looked for in
			// every organisation.
			name := "Pharmacy " + testdb.NewID(t, pool)
			_, err := track.Create(ctx, tx, name, []string{"Pharmacist"})
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Create error = %v, want ErrNotFound", err)
			}
			testdb.NoDatabaseError(t, err)
			if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
				t.Errorf("the transaction after the refusal: %v", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit after the refusal: %v", err)
			}
			var stored int
			if err := admin.QueryRow(ctx, "SELECT count(*) FROM tracks WHERE name = $1", name).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			if stored != 0 {
				t.Errorf("%d tracks named as the refused one are stored, want none in any organisation", stored)
			}
		})
	}
	if got := tracksOf(t, pool, a.ID); len(got) != 1 || got[0].Name != "Nursing" {
		t.Errorf("Hospital A's tracks = %+v, want only Nursing", got)
	}
}

// Every refusal leaves the caller's transaction usable: nothing of the
// refused track is stored, what the transaction did before is kept, a Create
// after it runs, and the transaction commits with exactly those.
func TestCreateRefusalsLeaveTheTransactionUsable(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	create(t, pool, o.ID, "Medicine", "Intern")

	refusals := []struct {
		name  string
		track string
		ranks []string
		want  error
	}{
		// The database refuses these, after the track row is written.
		{"a track name another committed track has", "Medicine", []string{"Resident"}, track.ErrDuplicateName},
		{"a track name this transaction gave a track", "Nursing", []string{"Charge"}, track.ErrDuplicateName},
		// Create refuses these itself.
		{"AC-03/two ranks with one name", "Pharmacy", []string{"Pharmacist", "Pharmacist"}, track.ErrDuplicateRank},
		{"AC-03/no ranks", "Pharmacy", nil, track.ErrNoRanks},
		{"an empty name", " ", []string{"RN"}, track.ErrEmptyName},
		{"an invalid name", "Phar\x00macy", []string{"RN"}, track.ErrInvalidName},
	}

	tx := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
	nursing, err := track.Create(ctx, tx, "Nursing", []string{"PN", "RN"})
	if err != nil {
		t.Fatalf("Create before the refusals: %v", err)
	}
	for _, r := range refusals {
		t.Run(r.name, func(t *testing.T) {
			_, err := track.Create(ctx, tx, r.track, r.ranks)
			if !errors.Is(err, r.want) {
				t.Errorf("error = %v, want %v", err, r.want)
			}
			testdb.NoDatabaseError(t, err)
		})
	}
	pharmacy, err := track.Create(ctx, tx, "Pharmacy", []string{"Pharmacist"})
	if err != nil {
		t.Fatalf("Create after the refusals: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit after the refusals: %v", err)
	}

	got := tracksOf(t, pool, o.ID)
	var listed []string
	for _, tr := range got {
		listed = append(listed, fmt.Sprintf("%s%d", tr.Name, len(tr.Ranks)))
	}
	if strings.Join(listed, " ") != "Medicine1 Nursing2 Pharmacy1" {
		t.Errorf("stored tracks with their rank counts = %v, want [Medicine1 Nursing2 Pharmacy1]", listed)
	}
	for _, tr := range []track.Track{nursing, pharmacy} {
		if !containsTrack(got, tr) {
			t.Errorf("stored tracks = %+v, want %+v among them", got, tr)
		}
	}
}

// The track row and its ranks are written in one savepoint: when the
// database refuses the ranks, the track row goes too. The refusal is
// injected, because Create refuses every rank list the database would before
// writing anything.
func TestCreateUndoesTheTrackWhenItsRanksAreRefused(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	refusal := &pgconn.PgError{
		Severity: "ERROR", Code: "23505", ConstraintName: "ranks_name_unique",
		Message: "duplicate key value violates unique constraint", Detail: "Key (org_id, track_id, name)=(o, t, Secret Rank) already exists.",
	}

	base := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
	tx := injectTx{Tx: base, fail: func(context.Context, pgx.Tx) error { return refusal }}
	if _, err := track.Create(ctx, base, "Medicine", []string{"Intern"}); err != nil {
		t.Fatalf("Create before the refusal: %v", err)
	}
	_, err := track.Create(ctx, tx, "Nursing", []string{"PN", "RN"})
	if !errors.Is(err, track.ErrDuplicateRank) {
		t.Errorf("error = %v, want ErrDuplicateRank", err)
	}
	testdb.NoDatabaseError(t, err)
	if err != nil && strings.Contains(err.Error(), "Secret Rank") {
		t.Errorf("error %q repeats the database's detail", err)
	}
	if _, err := track.Create(ctx, base, "Nursing", []string{"Charge"}); err != nil {
		t.Fatalf("Create of the refused name after the refusal: %v", err)
	}
	if err := base.Commit(ctx); err != nil {
		t.Fatalf("commit after the refusal: %v", err)
	}

	got := tracksOf(t, pool, o.ID)
	if len(got) != 2 || got[0].Name != "Medicine" || got[1].Name != "Nursing" ||
		len(got[1].Ranks) != 1 || got[1].Ranks[0].Name != "Charge" {
		t.Errorf("stored tracks = %+v, want Medicine and the Nursing created after the refusal, with only Charge", got)
	}
}

// AC-58: when the savepoint a refused write ran in cannot be rolled back, the
// transaction may be dead, so Create reports the failed rollback, never the
// refusal or not found. Here it is dead: it cannot commit, so nothing of it is
// stored.
func TestAC58AFailedSavepointRollbackIsNotReadAsARefusal(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	create(t, pool, o.ID, "Nursing", "RN")

	cases := []struct {
		name     string
		orgID    string
		writeErr string // the write's own error, kept in the message as text
	}{
		{"AC-58/a duplicate track name", o.ID, track.ErrDuplicateName.Error()},
		{"AC-58/an organisation that does not exist", testdb.NewID(t, pool), db.ErrNotFound.Error()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tx := testdb.NewDeadRollbackTx(testdb.BeginInOrg(t, pool, c.orgID, pgx.ReadCommitted))
			_, err := track.Create(ctx, tx, "Nursing", []string{"PN"})
			if err := tx.FixtureErr(); err != nil {
				t.Fatalf("fixture: %v", err)
			}
			if n := tx.Rollbacks(); n != 1 {
				t.Fatalf("savepoint rollbacks = %d, want 1: Create did not reach its write (error %v)", n, err)
			}
			if !errors.Is(err, testdb.ErrSavepointRollback) {
				t.Errorf("error = %v, want the failed rollback", err)
			}
			for _, refusal := range []error{
				track.ErrDuplicateName, track.ErrDuplicateRank, track.ErrNoRanks, track.ErrEmptyName,
				track.ErrInvalidName, db.ErrNotFound, pgx.ErrNoRows,
			} {
				if errors.Is(err, refusal) {
					t.Errorf("error = %v reads as %q", err, refusal)
				}
			}
			testdb.NoDatabaseError(t, err)
			if err != nil && !strings.Contains(err.Error(), c.writeErr) {
				t.Errorf("error = %q, want the write's error, %q, in its text", err, c.writeErr)
			}
			if err := tx.Commit(ctx); err == nil {
				t.Error("the transaction committed after its savepoint could not be rolled back, want it over")
			}
		})
	}
}

// Only a refusal is a refusal: a failure of the query itself is reported as
// itself, never as not found or a duplicate.
//
// Create's write fails inside its savepoint, on a live connection, after the
// track row is written: in place of the ranks insert, the savepoint runs a
// statement that waits for a row another transaction has locked until
// lock_timeout cancels it (SQLSTATE 55P03). The transaction then commits,
// with what it did before the call and nothing of the half-written track.
func TestStoreReportsQueryFailuresAsThemselves(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	nursing := create(t, pool, o.ID, "Nursing", "RN")
	const lockNursing = "SELECT 1 FROM tracks WHERE id = $1 FOR UPDATE"

	t.Run("Create whose ranks insert waits past the lock timeout", func(t *testing.T) {
		// The holder keeps Nursing's row locked until it is rolled back.
		holder := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
		if _, err := holder.Exec(ctx, lockNursing, nursing.ID); err != nil {
			t.Fatalf("the holder: %v", err)
		}
		base := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
		if _, err := base.Exec(ctx, "SET LOCAL lock_timeout = '200ms'"); err != nil {
			t.Fatal(err)
		}
		if _, err := track.Create(ctx, base, "Medicine", []string{"Intern"}); err != nil {
			t.Fatalf("Create before the call: %v", err)
		}
		tx := injectTx{Tx: base, fail: func(ctx context.Context, sp pgx.Tx) error {
			_, err := sp.Exec(ctx, lockNursing, nursing.ID)
			return err
		}}

		_, err := track.Create(ctx, tx, "Pharmacy", []string{"Pharmacist"})
		if !testdb.SQLState(err, "55P03") {
			t.Errorf("error = %v, want the lock timeout (SQLSTATE 55P03)", err)
		}
		for _, refusal := range []error{
			track.ErrDuplicateName, track.ErrDuplicateRank, track.ErrNoRanks, track.ErrEmptyName,
			track.ErrInvalidName, db.ErrNotFound, pgx.ErrNoRows,
		} {
			if errors.Is(err, refusal) {
				t.Errorf("error = %v reads as %q", err, refusal)
			}
		}
		if base.Conn().IsClosed() {
			t.Fatal("the connection is closed, want the call to fail on a live one")
		}
		if err := base.Commit(ctx); err != nil {
			t.Fatalf("commit after the failed call: %v", err)
		}
		if err := holder.Rollback(ctx); err != nil {
			t.Fatalf("roll back the holder: %v", err)
		}

		got := tracksOf(t, pool, o.ID)
		var listed []string
		for _, tr := range got {
			listed = append(listed, fmt.Sprintf("%s%d", tr.Name, len(tr.Ranks)))
		}
		if strings.Join(listed, " ") != "Medicine1 Nursing1" {
			t.Errorf("stored tracks with their rank counts = %v, want [Medicine1 Nursing1]: "+
				"Medicine, which the transaction added before the call, and no Pharmacy", listed)
		}
	})

	t.Run("List with a cancelled context", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			_, err := track.List(cancelled, tx)
			return err
		})
		if !errors.Is(err, context.Canceled) || errors.Is(err, db.ErrNotFound) || errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("error = %v, want context.Canceled and no refusal", err)
		}
	})
}

// AC-03: a Create whose context ends while its write waits for another
// transaction fails with the context's error, which the caller can branch on,
// and never reads as a refusal or not found. pgx closes the connection, so the
// savepoint cannot be rolled back and the transaction is over.
func TestAC03ACreateWhoseContextEndsWhileItWaitsReportsTheContext(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")

	for _, end := range testdb.ContextEnds() {
		t.Run("AC-03/"+end.Name, func(t *testing.T) {
			// The holder's uncommitted Nursing makes the write wait to learn
			// whether the name is taken. It is rolled back when the test ends.
			holder := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
			if _, err := track.Create(context.Background(), holder, "Nursing", []string{"PN"}); err != nil {
				t.Fatalf("the holder's Create: %v", err)
			}
			tx := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
			// EndContextWhileBlocked checks the context's error, the closed
			// connection and that no database error is passed on.
			err := testdb.EndContextWhileBlocked(t, pool, holder, tx, end, func(ctx context.Context) error {
				_, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
				return err
			})
			for _, refusal := range []error{
				track.ErrDuplicateName, track.ErrDuplicateRank, track.ErrNoRanks, track.ErrEmptyName,
				track.ErrInvalidName, db.ErrNotFound, pgx.ErrNoRows,
			} {
				if errors.Is(err, refusal) {
					t.Errorf("error = %v reads as %q", err, refusal)
				}
			}
		})
	}
}

// Two transactions creating a track of the same name in one organisation:
// the second waits for the first, and once the first commits it is refused
// with ErrDuplicateName, keeps its transaction, and can go on.
func TestCreateOfOneNameInTwoTransactionsStoresOne(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	first := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
	if _, err := track.Create(ctx, first, "Nursing", []string{"PN", "RN"}); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	second := testdb.BeginInOrg(t, pool, o.ID, pgx.ReadCommitted)
	pid, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
	done := make(chan error, 1)
	go func() {
		_, err := track.Create(ctx, second, "Nursing", []string{"Charge"})
		done <- err
	}()
	testdb.WaitUntilBlockedBy(t, pool, pid, firstPID, done)
	if err := first.Commit(ctx); err != nil {
		t.Fatalf("commit the first: %v", err)
	}

	var err error
	select {
	case err = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the second Create did not return")
	}
	if !errors.Is(err, track.ErrDuplicateName) {
		t.Errorf("second Create: error = %v, want ErrDuplicateName", err)
	}
	testdb.NoDatabaseError(t, err)
	if _, err := track.Create(ctx, second, "Pharmacy", []string{"Pharmacist"}); err != nil {
		t.Fatalf("a Create after the refusal: %v", err)
	}
	if err := second.Commit(ctx); err != nil {
		t.Fatalf("commit the second: %v", err)
	}

	got := tracksOf(t, pool, o.ID)
	if len(got) != 2 || got[0].Name != "Nursing" || len(got[0].Ranks) != 2 || got[1].Name != "Pharmacy" {
		t.Errorf("stored tracks = %+v, want the first's Nursing with PN and RN, and Pharmacy", got)
	}
}

// createOrg creates an organisation and fails the test if that fails.
func createOrg(t *testing.T, pool *pgxpool.Pool, name string) org.Org {
	t.Helper()
	o, err := org.CreateOrg(context.Background(), pool, name)
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	return o
}

// create commits a track with ranks in organisation orgID.
func create(t *testing.T, pool *pgxpool.Pool, orgID, name string, ranks ...string) track.Track {
	t.Helper()
	var tr track.Track
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		var err error
		tr, err = track.Create(context.Background(), tx, name, ranks)
		return err
	})
	return tr
}

// createThenCommit runs Create in a transaction of organisation orgID and
// commits it whatever Create returned, as a caller that ignores the error
// would, so that anything a refused Create left in the transaction is stored
// for the test to find. No refusal may leave the transaction unusable, so the
// test fails if the commit does. It returns Create's error.
func createThenCommit(t *testing.T, pool *pgxpool.Pool, orgID, name string, ranks []string) error {
	t.Helper()
	ctx := context.Background()
	tx := testdb.BeginInOrg(t, pool, orgID, pgx.ReadCommitted)
	_, err := track.Create(ctx, tx, name, ranks)
	if commitErr := tx.Commit(ctx); commitErr != nil {
		t.Errorf("commit after Create, which returned %v: %v", err, commitErr)
	}
	return err
}

// tracksOf lists the committed tracks of organisation orgID.
func tracksOf(t *testing.T, pool *pgxpool.Pool, orgID string) []track.Track {
	t.Helper()
	var tracks []track.Track
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		var err error
		tracks, err = track.List(context.Background(), tx)
		return err
	})
	return tracks
}

func containsTrack(tracks []track.Track, want track.Track) bool {
	for _, tr := range tracks {
		if reflect.DeepEqual(tr, want) {
			return true
		}
	}
	return false
}

// injectTx is a real transaction, as are the savepoints it begins, that does
// not run the statement inserting ranks: it calls fail instead, with the
// transaction or savepoint the statement was sent to, and answers the
// statement with fail's error. Everything else is the real transaction.
type injectTx struct {
	pgx.Tx
	fail func(ctx context.Context, tx pgx.Tx) error
}

// errInjectedDidNotFail answers the ranks insert when fail returned no error,
// which leaves a test of a failed insert nothing to prove.
var errInjectedDidNotFail = errors.New("test: what injectTx ran in place of the ranks insert did not fail")

func (tx injectTx) Begin(ctx context.Context) (pgx.Tx, error) {
	sp, err := tx.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return injectTx{Tx: sp, fail: tx.fail}, nil
}

func insertsRanks(sql string) bool { return strings.Contains(sql, "INSERT INTO ranks") }

// failure runs fail on the real transaction and returns its error.
func (tx injectTx) failure(ctx context.Context) error {
	if err := tx.fail(ctx, tx.Tx); err != nil {
		return err
	}
	return errInjectedDidNotFail
}

func (tx injectTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if insertsRanks(sql) {
		return pgconn.CommandTag{}, tx.failure(ctx)
	}
	return tx.Tx.Exec(ctx, sql, args...)
}

func (tx injectTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if insertsRanks(sql) {
		return nil, tx.failure(ctx)
	}
	return tx.Tx.Query(ctx, sql, args...)
}

func (tx injectTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if insertsRanks(sql) {
		return errRow{tx.failure(ctx)}
	}
	return tx.Tx.QueryRow(ctx, sql, args...)
}

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }
