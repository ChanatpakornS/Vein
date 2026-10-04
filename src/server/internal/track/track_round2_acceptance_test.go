package track_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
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

// QA acceptance tests for VEIN-008 feedback round 2 (AC-03, AC-58): a Create
// whose context ends reports the context, never a refusal or not found; a
// Create whose organisation is deleted while it waits finds the organisation
// not found and keeps its transaction; every name the database refuses as
// blank, Create refuses itself before reaching the database; and the ranks of
// a stored track run upward from eligibility.LowestRankLevel, as eligibility
// expects. Helpers start with q2, apart from the qa helpers of
// track_acceptance_test.go.

// q2Refusals are every error a caller of Create may branch on as a clean
// refusal or a missing organisation.
var q2Refusals = []error{
	track.ErrEmptyName, track.ErrInvalidName, track.ErrNoRanks, track.ErrDuplicateName,
	track.ErrDuplicateRank, db.ErrNotFound, pgx.ErrNoRows,
}

// AC-03: a Create whose context is cancelled, or passes its deadline, while
// its write waits for another transaction fails with the context's error,
// which the caller can branch on, and with no refusal or not found; it passes
// no database error on, quotes no name, and stores nothing. A context that
// ended before the call is reported the same way.
func TestAC03ACreateWhoseContextEndsReportsTheContext(t *testing.T) {
	pool := testdb.New(t)

	holds := []struct {
		name string
		hold func(t *testing.T, holder pgx.Tx, orgID string)
	}{
		{"while it waits for another transaction's uncommitted track of its name", func(t *testing.T, holder pgx.Tx, _ string) {
			if _, err := track.Create(context.Background(), holder, "Nursing", []string{"PN"}); err != nil {
				t.Fatalf("the holder's Create: %v", err)
			}
		}},
		// The foreign-key check of the track's organisation needs a key-share
		// lock of the organisation's row, which FOR UPDATE excludes.
		{"while it waits for the organisation's row, which another transaction locks", func(t *testing.T, holder pgx.Tx, orgID string) {
			tag, err := holder.Exec(context.Background(), "SELECT 1 FROM orgs WHERE id = $1 FOR UPDATE", orgID)
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("lock the organisation's row: %v, %v", tag, err)
			}
		}},
	}
	ends := []struct {
		name      string
		timeout   time.Duration // 0: cancelled once the write waits
		want, not error
	}{
		{"cancelled", 0, context.Canceled, context.DeadlineExceeded},
		{"past its deadline", 1500 * time.Millisecond, context.DeadlineExceeded, context.Canceled},
	}

	for _, h := range holds {
		for _, end := range ends {
			t.Run("AC-03/"+end.name+" "+h.name, func(t *testing.T) {
				orgID := qaOrg(t, pool, "QA Hospital")
				holder := q2Begin(t, pool, orgID)
				h.hold(t, holder, orgID)
				tx := q2Begin(t, pool, orgID)
				pid, holderPID := q2PID(t, tx), q2PID(t, holder)

				ctx, cancel := context.WithCancel(context.Background())
				if end.timeout > 0 {
					ctx, cancel = context.WithTimeout(context.Background(), end.timeout)
				}
				defer cancel()
				done := make(chan error, 1)
				go func() {
					_, err := track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"})
					done <- err
				}()
				q2WaitFor(t, pool, pid, holderPID, done)
				if end.timeout == 0 {
					cancel()
				}
				err := q2Result(t, done)

				q2EndedContext(t, err, end.want, end.not)
				_ = tx.Commit(context.Background()) // whatever it returns, the Create left nothing
				if err := holder.Rollback(context.Background()); err != nil {
					t.Fatalf("roll back the holder: %v", err)
				}
				if got := qaList(t, pool, orgID); len(got) != 0 {
					t.Errorf("stored tracks = %+v, want none", got)
				}
			})
		}
	}

	expired := func() (context.Context, context.CancelFunc) {
		return context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	}
	cancelled := func() (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx, cancel
	}
	for _, c := range []struct {
		name      string
		ctx       func() (context.Context, context.CancelFunc)
		want, not error
	}{
		{"AC-03/cancelled before the call", cancelled, context.Canceled, context.DeadlineExceeded},
		{"AC-03/past its deadline before the call", expired, context.DeadlineExceeded, context.Canceled},
	} {
		t.Run(c.name, func(t *testing.T) {
			orgID := qaOrg(t, pool, "QA Hospital")
			tx := q2Begin(t, pool, orgID)
			ctx, cancel := c.ctx()
			defer cancel()
			_, err := track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"})
			q2EndedContext(t, err, c.want, c.not)
			_ = tx.Commit(context.Background())
			if got := qaList(t, pool, orgID); len(got) != 0 {
				t.Errorf("stored tracks = %+v, want none", got)
			}
		})
	}
}

// AC-58: an organisation deleted while Create waits for its row no longer
// exists, so Create finds it not found, through tracks_org_id_fkey, as it
// does an organisation that never existed. The refusal undoes only itself:
// the transaction goes on and commits, and nothing of the track is stored.
func TestAC58ACreateWhoseOrganisationIsDeletedMeanwhileFindsItNotFound(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t) // the schema owner: deletes an organisation, sees every row
	ctx := context.Background()

	// An organisation with no units, so that it can be deleted.
	orgID := qaNewID(t, pool)
	if _, err := admin.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'QA Vanishing Hospital')", orgID); err != nil {
		t.Fatalf("insert the organisation: %v", err)
	}
	t.Cleanup(func() {
		for _, sql := range []string{
			"DELETE FROM ranks WHERE org_id = $1", "DELETE FROM tracks WHERE org_id = $1", "DELETE FROM orgs WHERE id = $1",
		} {
			if _, err := admin.Exec(context.Background(), sql, orgID); err != nil {
				t.Errorf("clean up: %s: %v", sql, err)
			}
		}
	})

	deleter, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = deleter.Rollback(ctx) }()
	if tag, err := deleter.Exec(ctx, "DELETE FROM orgs WHERE id = $1", orgID); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("delete the organisation: %v, %v", tag, err)
	}

	tx := q2Begin(t, pool, orgID)
	pid, deleterPID := q2PID(t, tx), q2PID(t, deleter)
	done := make(chan error, 1)
	go func() {
		_, err := track.Create(ctx, tx, "Nursing", []string{"PN", "RN"})
		done <- err
	}()
	q2WaitFor(t, pool, pid, deleterPID, done)
	if err := deleter.Commit(ctx); err != nil {
		t.Fatalf("commit the deletion: %v", err)
	}
	err = q2Result(t, done)

	if !errors.Is(err, db.ErrNotFound) {
		t.Errorf("error = %v, want db.ErrNotFound", err)
	}
	for _, refusal := range q2Refusals {
		if refusal != db.ErrNotFound && errors.Is(err, refusal) {
			t.Errorf("error = %v reads as %q too", err, refusal)
		}
	}
	q2NoDatabaseError(t, err)
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		t.Fatalf("the transaction after the refusal: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit after the refusal: %v", err)
	}
	var tracks, ranks int
	if err := admin.QueryRow(ctx,
		"SELECT (SELECT count(*) FROM tracks WHERE org_id = $1), (SELECT count(*) FROM ranks WHERE org_id = $1)", orgID,
	).Scan(&tracks, &ranks); err != nil {
		t.Fatal(err)
	}
	if tracks != 0 || ranks != 0 {
		t.Errorf("stored for the deleted organisation: %d tracks, %d ranks; want none", tracks, ranks)
	}
}

// AC-03: across every Unicode code point, each one that tracks_name_check or
// ranks_name_check refuses as a whole name is one names.Clean finds blank, so
// Create refuses such a track or rank name itself, with ErrEmptyName, without
// reaching the database. The checks are evaluated as the database holds them,
// and confirmed by real inserts for every refused code point and its
// neighbours.
func TestAC03EveryNameTheDatabaseFindsBlankCreateRefusesItself(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgID := qaOrg(t, pool, "QA Hospital")

	for _, c := range []struct {
		constraint string
		insert     func(sp pgx.Tx, name, trackID string) error
	}{
		{"tracks_name_check", func(sp pgx.Tx, name, _ string) error {
			_, err := sp.Exec(ctx, "INSERT INTO tracks (name) VALUES ($1)", name)
			return err
		}},
		{"ranks_name_check", func(sp pgx.Tx, name, trackID string) error {
			_, err := sp.Exec(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, $2, 1)", trackID, name)
			return err
		}},
	} {
		t.Run("AC-03/"+c.constraint, func(t *testing.T) {
			var expr string
			if err := pool.QueryRow(ctx,
				"SELECT pg_get_expr(conbin, conrelid) FROM pg_constraint WHERE conname = $1 AND contype = 'c'", c.constraint,
			).Scan(&expr); err != nil {
				t.Fatalf("read %s: %v", c.constraint, err)
			}
			// Every code point but U+0000, which text cannot hold, and the
			// surrogates, which are not characters.
			var refused []int32
			if err := pool.QueryRow(ctx, `
				SELECT coalesce(array_agg(c ORDER BY c), '{}')
				FROM (SELECT c, chr(c) AS name FROM generate_series(1, 1114111) AS c
				      WHERE c < 55296 OR c > 57343) AS s
				WHERE NOT (`+expr+`)`).Scan(&refused); err != nil {
				t.Fatalf("evaluate %s: %v", c.constraint, err)
			}
			for _, must := range []int32{' ', '\t', 0xA0, 0x3000, 0x200B, 0xFEFF} {
				if !slices.Contains(refused, must) {
					t.Errorf("%s accepts U+%04X as a whole name, want it refused: the scan is not the check", c.constraint, must)
				}
			}
			if slices.Contains(refused, 'A') {
				t.Fatalf("%s refuses %q, want it accepted: the scan is not the check", c.constraint, "A")
			}

			// The scan agrees with real inserts, for each refused code point
			// and each neighbour the scan accepts.
			probe := map[int32]bool{}
			for _, r := range refused {
				probe[r] = true
				for _, n := range []int32{r - 1, r + 1} {
					if n > 0 && (n < 0xD800 || n > 0xDFFF) && !slices.Contains(refused, n) {
						probe[n] = false
					}
				}
			}
			err := qaRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
				trackID := qaTrack(t, tx, "QA Ladder")
				for r, wantRefused := range probe {
					sp, err := tx.Begin(ctx)
					if err != nil {
						return err
					}
					insertErr := c.insert(sp, string(r), trackID)
					if err := sp.Rollback(ctx); err != nil {
						return err
					}
					switch {
					case wantRefused && !qaRefused(insertErr, "23514", c.constraint):
						t.Errorf("U+%04X: insert error = %v, want %s, as the scan found", r, insertErr, c.constraint)
					case !wantRefused && insertErr != nil:
						t.Errorf("U+%04X: insert error = %v, want it accepted, as the scan found", r, insertErr)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}

			var all strings.Builder
			for _, r := range refused {
				name := string(r)
				all.WriteString(name)
				if _, err := names.Clean(name); !errors.Is(err, names.ErrEmpty) {
					t.Errorf("U+%04X: %s refuses it as a whole name, but names.Clean returns %v; want names.ErrEmpty", r, c.constraint, err)
				}
				q2CreateRefusesBlank(t, fmt.Sprintf("U+%04X", r), name)
			}
			q2CreateRefusesBlank(t, "every refused code point at once", all.String())
		})
	}
}

// q2CreateRefusesBlank fails the test unless Create refuses name, as a track
// name and as a rank name, with ErrEmptyName, before it reaches the database.
func q2CreateRefusesBlank(t *testing.T, what, name string) {
	t.Helper()
	for _, call := range []struct {
		as   string
		call func(tx pgx.Tx) error
	}{
		{"track name", func(tx pgx.Tx) error {
			_, err := track.Create(context.Background(), tx, name, []string{"RN"})
			return err
		}},
		{"rank name", func(tx pgx.Tx) error {
			_, err := track.Create(context.Background(), tx, "Nursing", []string{"PN", name})
			return err
		}},
	} {
		tx := &q2NoDatabaseTx{}
		err := call.call(tx)
		if tx.reached != "" {
			t.Errorf("%s as a %s: Create reached the database (%s)", what, call.as, tx.reached)
		}
		if !errors.Is(err, track.ErrEmptyName) || errors.Is(err, track.ErrInvalidName) {
			t.Errorf("%s as a %s: error = %v, want ErrEmptyName only", what, call.as, err)
		}
	}
}

// AC-03: whatever the length of the ladder, the ranks Create returns and the
// ranks stored run from eligibility.LowestRankLevel upward, one level per
// rank, so eligibility accepts the lowest rank as a rank and compares the
// ranks of a track in their order: a shift's minimum of the lowest rank admits
// every rank of the track, one of the highest admits only the highest, and a
// rank of another track admits none.
func TestAC03RanksRunUpwardFromTheLowestRankLevelEligibilityExpects(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	lowest := eligibility.LowestRankLevel

	for _, n := range []int{1, 2, 7, 40} {
		t.Run(fmt.Sprintf("AC-03/a ladder of %d ranks", n), func(t *testing.T) {
			o, err := org.CreateOrg(ctx, pool, "QA Hospital")
			if err != nil {
				t.Fatal(err)
			}
			rankNames := make([]string, n)
			for i := range rankNames {
				rankNames[i] = fmt.Sprintf("Rank %02d", i)
			}
			created := qaCreate(t, pool, o.ID, "Nursing", rankNames...)
			other := qaCreate(t, pool, o.ID, "Medicine", "Intern")

			if len(created.Ranks) != n {
				t.Fatalf("Create returned %d ranks, want %d", len(created.Ranks), n)
			}
			for i, r := range created.Ranks {
				if r.Name != rankNames[i] || r.Level != lowest+i {
					t.Errorf("returned rank %d = %s at level %d, want %s at level %d", i, r.Name, r.Level, rankNames[i], lowest+i)
				}
			}
			var stored []int
			err = qaRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				rows, err := tx.Query(ctx, "SELECT level FROM ranks WHERE track_id = $1 ORDER BY name", created.ID)
				if err != nil {
					return err
				}
				stored, err = pgx.CollectRows(rows, pgx.RowTo[int])
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			for i, level := range stored {
				if level != lowest+i {
					t.Errorf("stored level of %s = %d, want %d", rankNames[i], level, lowest+i)
				}
			}
			if len(stored) != n {
				t.Fatalf("stored %d ranks, want %d", len(stored), n)
			}

			tree, err := org.NewTree([]org.Unit{{ID: o.RootUnitID, Name: "QA Hospital", Boundary: true}})
			if err != nil {
				t.Fatal(err)
			}
			first, last := created.Ranks[0], created.Ranks[n-1]
			allowed := func(person, shift track.Rank, personTrack, shiftTrack string) bool {
				t.Helper()
				res, err := eligibility.Evaluate(tree,
					eligibility.Person{TrackID: personTrack, RankLevel: person.Level, UnitIDs: []string{o.RootUnitID}},
					eligibility.Shift{UnitID: o.RootUnitID, TrackID: shiftTrack, MinRankLevel: shift.Level})
				if err != nil {
					t.Fatalf("Evaluate a person at %s for a shift needing %s: %v", person.Name, shift.Name, err)
				}
				return res.Allowed
			}
			for _, r := range created.Ranks {
				if !allowed(r, first, created.ID, created.ID) {
					t.Errorf("%s is refused a shift needing the lowest rank, %s", r.Name, first.Name)
				}
				if got, want := allowed(r, last, created.ID, created.ID), r.Level == last.Level; got != want {
					t.Errorf("%s for a shift needing the highest rank, %s: allowed = %v, want %v", r.Name, last.Name, got, want)
				}
				if allowed(r, other.Ranks[0], created.ID, other.ID) {
					t.Errorf("%s of %s is allowed a shift of %s", r.Name, created.Name, other.Name)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Helpers

// q2Begin starts a transaction of the application role scoped to orgID, as
// db.InOrg does, and rolls it back when the test ends unless it has ended.
func q2Begin(t *testing.T, pool *pgxpool.Pool, orgID string) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
		t.Fatal(err)
	}
	return tx
}

// q2PID returns the backend process ID of tx's connection.
func q2PID(t *testing.T, tx pgx.Tx) int32 {
	t.Helper()
	var pid int32
	if err := tx.QueryRow(context.Background(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

// q2WaitFor returns once backend pid waits for backend holder. It fails the
// test if done delivers first, or if pid has not waited within 30 seconds.
func q2WaitFor(t *testing.T, pool *pgxpool.Pool, pid, holder int32, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case err := <-done:
			t.Fatalf("Create finished (error %v) before it waited for the other transaction", err)
		default:
		}
		var blocked bool
		if err := pool.QueryRow(context.Background(),
			"SELECT $2::int4 = ANY (pg_blocking_pids($1))", pid, holder,
		).Scan(&blocked); err != nil {
			t.Fatalf("pg_blocking_pids: %v", err)
		}
		if blocked {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("Create never waited for the other transaction")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// q2Result returns what done delivers, and fails the test if nothing comes
// within 30 seconds.
func q2Result(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(30 * time.Second):
		t.Fatal("Create did not return")
		return nil
	}
}

// q2EndedContext fails the test unless err wraps want and not not, reads as
// no refusal, passes no database error on, and does not quote the track name.
func q2EndedContext(t *testing.T, err, want, not error) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want %v", want)
	}
	if !errors.Is(err, want) {
		t.Errorf("error = %v, want it to wrap %v", err, want)
	}
	if errors.Is(err, not) {
		t.Errorf("error = %v wraps %v too", err, not)
	}
	for _, refusal := range q2Refusals {
		if errors.Is(err, refusal) {
			t.Errorf("error = %v reads as %q", err, refusal)
		}
	}
	q2NoDatabaseError(t, err)
	if strings.Contains(err.Error(), "Nursing") {
		t.Errorf("error = %q quotes the track's name", err)
	}
}

// q2NoDatabaseError fails the test if err passes a PostgreSQL error on.
func q2NoDatabaseError(t *testing.T, err error) {
	t.Helper()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		t.Errorf("error = %v passes the database's error on (SQLSTATE %s)", err, pgErr.Code)
	}
}

var errQ2NoDatabase = errors.New("qa: the database was reached")

// q2NoDatabaseTx is a transaction that records the first call that would
// reach the database and refuses it. Methods it does not override are the nil
// embedded interface's, which panic.
type q2NoDatabaseTx struct {
	pgx.Tx
	reached string
}

func (tx *q2NoDatabaseTx) reach(what string) {
	if tx.reached == "" {
		tx.reached = what
	}
}

func (tx *q2NoDatabaseTx) Begin(context.Context) (pgx.Tx, error) {
	tx.reach("Begin")
	return nil, errQ2NoDatabase
}

func (tx *q2NoDatabaseTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	tx.reach("Exec")
	return pgconn.CommandTag{}, errQ2NoDatabase
}

func (tx *q2NoDatabaseTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	tx.reach("Query")
	return nil, errQ2NoDatabase
}

func (tx *q2NoDatabaseTx) QueryRow(context.Context, string, ...any) pgx.Row {
	tx.reach("QueryRow")
	return q2ErrRow{errQ2NoDatabase}
}

type q2ErrRow struct{ err error }

func (r q2ErrRow) Scan(...any) error { return r.err }
