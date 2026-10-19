package db_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// migration0027Cases is how many cases testdata/migration0027_cases.sql
// reports, besides its total: 1 to 44. Cases 45 and 46 are this test's own.
const migration0027Cases = 44

// migration0027 is the migration under test.
const migration0027 = "0027_digest_zone_warning"

// TestAC66Migration0027Cases runs the sql-tester's case list for
// 0027_digest_zone_warning.sql (testdata/migration0027_cases.sql) as the
// schema owner in a scratch database migrated to the head, in one
// transaction that ends in ROLLBACK. It plants zones 0026 refuses as
// testdb.PlantTimeZone does. Every case must report PASS, and each case's
// name starts with the acceptance criterion it proves.
func TestAC66Migration0027Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0027_cases.sql")
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(db.Migrations, "migrations/"+migration0027+".sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool := testdb.Scratch(t)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	results, err := conn.Conn().PgConn().Exec(ctx, string(script)).ReadAll()
	if err != nil {
		t.Fatalf("case script stopped: %v", err)
	}
	reported := 0
	names := map[string]int{}
	var total []string
	for _, r := range results {
		for _, row := range r.Rows {
			// n, name, expected, actual, result: the script's report.
			if len(row) != 5 {
				continue
			}
			n, name, expected, actual, verdict := string(row[0]), string(row[1]), string(row[2]), string(row[3]), string(row[4])
			if n == "9999" {
				total = []string{expected, actual, verdict}
				continue
			}
			reported++
			names[name]++
			ac, _, ok := strings.Cut(name, " ")
			if !ok || ac != "AC-66" {
				t.Errorf("case %s %q names no acceptance criterion this list covers", n, name)
				continue
			}
			t.Run(ac+"/0027 case "+n+" "+name[len(ac)+1:], func(t *testing.T) {
				if verdict != "PASS" {
					t.Errorf("%s: expected %q, actual %q, %s", name, expected, actual, verdict)
				}
			})
		}
	}
	if reported != migration0027Cases {
		t.Errorf("%d cases reported, want %d", reported, migration0027Cases)
	}
	for name, k := range names {
		if k != 1 {
			t.Errorf("case %q reported %d times, want once", name, k)
		}
	}
	if len(total) != 3 || total[1] != "0" || total[2] != "PASS" {
		t.Errorf("total row %v, want no failures", total)
	}
	// The ROLLBACK undid the fixtures, the planted zones among them.
	var left int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM orgs WHERE id::text LIKE 'c0270000-%'").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d fixture organisations left after the ROLLBACK, want 0", left)
	}

	// Case 45: R1, the function's body is 0027's, as the file has it.
	t.Run("AC-66/0027 case 45 R1 orgs_with_notice_work's body is the one 0027 wrote", func(t *testing.T) {
		_, rest, ok := strings.Cut(string(body), "AS $$")
		src, _, ok2 := strings.Cut(rest, "$$;")
		if !ok || !ok2 {
			t.Fatalf("%s has no AS $$ ... $$; body", migration0027)
		}
		var got string
		if err := conn.QueryRow(ctx, "SELECT prosrc FROM pg_proc WHERE oid = 'public.orgs_with_notice_work(timestamptz)'::regprocedure").
			Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != src {
			t.Errorf("prosrc = %q, want 0027's %q", got, src)
		}
	})

	// Case 46: M3, forward-only. 0027 is one file with no down migration,
	// and its pin is the embedded file's digest.
	t.Run("AC-66/0027 case 46 M3 forward-only: no down file, and the pin matches", func(t *testing.T) {
		names, err := fs.Glob(db.Migrations, "migrations/*")
		if err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir("migrations")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			names = append(names, "migrations/"+e.Name())
		}
		for _, name := range names {
			base := path.Base(name)
			if strings.HasPrefix(base, "0027") && base != migration0027+".sql" {
				t.Errorf("%s: want only %s.sql for 0027", base, migration0027)
			}
			if strings.Contains(strings.ToLower(base), "down") {
				t.Errorf("%s: migrations are forward-only", base)
			}
		}
		sum := sha256.Sum256(body)
		if pin := migrationPins[migration0027+".sql"]; pin != hex.EncodeToString(sum[:]) {
			t.Errorf("pin %q, want the file's digest %s", pin, hex.EncodeToString(sum[:]))
		}
	})
}

// spendFixture creates an organisation in Asia/Bangkok with one person
// subscribed to a digest at sendAt, never sent, and returns its ID.
func spendFixture(t *testing.T, pool *db.AppPool, sendAt string) string {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Spend")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		ann, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N001", Name: "Ann", TrackID: nursing.ID,
			RankID: nursing.Ranks[0].ID, HomeUnitID: o.RootUnitID})
		if err != nil {
			return err
		}
		return notice.Subscribe(ctx, tx, ann.ID, sendAt, time.Now())
	})
	return o.ID
}

// TestAC66SpendDigestDay drives notice.SpendDigestDay with
// orgs_with_notice_work, as the notifier does, as vein_app in the
// organisation, each case rolled back. K2: in a zone PostgreSQL knows the
// day spent is the local one. U1 to U4: in a zone it does not know, or in
// localtime or posixrules, it is the UTC one, and the organisation is due
// once a UTC day whatever its send_at. The day is far ahead, so no other
// test's subscription is involved.
func TestAC66SpendDigestDay(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	due := func(t *testing.T, tx pgx.Tx, id string, at time.Time) bool {
		t.Helper()
		var ok bool
		if err := tx.QueryRow(ctx, "SELECT $1::uuid = ANY (public.orgs_with_notice_work($2))", id, at).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	spend := func(t *testing.T, tx pgx.Tx, at time.Time, want int) {
		t.Helper()
		n, err := notice.SpendDigestDay(ctx, tx, at)
		if err != nil || n != want {
			t.Errorf("SpendDigestDay(%s) = %d, %v; want %d rows", at.Format(time.RFC3339), n, err, want)
		}
	}
	lastSent := func(t *testing.T, tx pgx.Tx) string {
		t.Helper()
		var d string
		if err := tx.QueryRow(ctx, "SELECT coalesce(string_agg(last_sent_on::text, ','), '<none>') FROM digest_subscriptions").
			Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	utc := func(day, h, m, s int) time.Time { return time.Date(2042, time.March, day, h, m, s, 0, time.UTC) }

	t.Run("AC-66/K2 Bangkok 18:00: the local day is spent once, and only this organisation's", func(t *testing.T) {
		id, other := spendFixture(t, pool, "18:00"), spendFixture(t, pool, "18:00")
		err := testdb.InOrgRolledBack(t, pool, id, func(tx pgx.Tx) error {
			if !due(t, tx, id, utc(10, 11, 0, 0)) {
				t.Error("not due at 18:00 local before the spend")
			}
			spend(t, tx, utc(10, 11, 0, 0), 1)
			if got := lastSent(t, tx); got != "2042-03-10" {
				t.Errorf("last_sent_on = %s, want the local date 2042-03-10", got)
			}
			for _, at := range []time.Time{utc(10, 16, 59, 59), utc(10, 17, 0, 0), utc(11, 10, 59, 0)} {
				if due(t, tx, id, at) {
					t.Errorf("due at %s after the spend (local 23:59:59, 00:00 next day, 17:59 next day)", at.Format(time.RFC3339))
				}
			}
			if !due(t, tx, id, utc(11, 11, 0, 0)) {
				t.Error("not due at 18:00 local the next day")
			}
			spend(t, tx, utc(10, 16, 59, 59), 0)
			if !due(t, tx, other, utc(10, 11, 0, 0)) {
				t.Error("another organisation's digest was spent too")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	for i, zone := range []string{"Mars/Olympus", "asia/bangkok", "posixrules", "localtime"} {
		t.Run("AC-66/U"+string(rune('1'+i))+" "+zone+": the UTC day is spent once, whatever send_at", func(t *testing.T) {
			id := spendFixture(t, pool, "18:00")
			testdb.PlantTimeZone(t, id, zone)
			err := testdb.InOrgRolledBack(t, pool, id, func(tx pgx.Tx) error {
				if !due(t, tx, id, utc(10, 0, 0, 0)) {
					t.Error("not due at 00:00Z before the spend")
				}
				spend(t, tx, utc(10, 0, 0, 0), 1)
				if got := lastSent(t, tx); got != "2042-03-10" {
					t.Errorf("last_sent_on = %s, want the UTC date 2042-03-10", got)
				}
				if due(t, tx, id, utc(10, 23, 59, 59)) {
					t.Error("due again at 23:59:59Z the same UTC day")
				}
				if !due(t, tx, id, utc(11, 0, 0, 0)) {
					t.Error("not due at 00:00Z the next UTC day")
				}
				spend(t, tx, utc(10, 23, 59, 59), 0)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			// At 20:00Z it is already the next day in Bangkok: the UTC date is spent.
			err = testdb.InOrgRolledBack(t, pool, id, func(tx pgx.Tx) error {
				spend(t, tx, utc(9, 20, 0, 0), 1)
				if got := lastSent(t, tx); got != "2042-03-09" {
					t.Errorf("last_sent_on = %s, want the UTC date 2042-03-09", got)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
