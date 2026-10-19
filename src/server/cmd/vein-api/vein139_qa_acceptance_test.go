package main

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// AC-67: VEIN_ANONYMISE_INTERVAL=0 turns the clearing off with the
// anonymiser: serve leaves a session and a link request that expired two
// days ago. Then, with it on, the same rows go, so the fixture is one the
// round would clear. Serve runs on a scratch database of its own.
func TestAC67AnonymiseIntervalZeroTurnsClearingOff(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	scratch := scratchDatabase(t, admin)
	owner, err := db.Open(ctx, withDatabase(t, admin.Config().ConnString(), scratch))
	if err != nil {
		t.Fatal(err)
	}
	err = db.Migrate(ctx, owner)
	owner.Close()
	if err != nil {
		t.Fatal(err)
	}
	appURL := withDatabase(t, app.Config().ConnString(), scratch)
	pool, err := db.OpenApp(ctx, appURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	o, err := org.CreateOrg(ctx, pool, "Interval Hospital")
	if err != nil {
		t.Fatal(err)
	}
	var session, link string
	if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		ann, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N0001", Name: "Ann", TrackID: nursing.ID,
			RankID: nursing.Ranks[0].ID, HomeUnitID: o.RootUnitID})
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO sessions (person_id, token_hash, created_at, expires_at)
			VALUES ($1, sha256(gen_random_uuid()::text::bytea), now() - interval '16 days', now() - interval '2 days')
			RETURNING id::text`, ann.ID).Scan(&session); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at)
			VALUES ($1, $2, sha256(gen_random_uuid()::text::bytea), now() - interval '2 days 10 minutes', now() - interval '2 days')
			RETURNING id::text`, ann.ID, session).Scan(&link)
	}); err != nil {
		t.Fatal(err)
	}
	left := func(t *testing.T) int {
		t.Helper()
		var n int
		if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM sessions WHERE id = $1)
				+ (SELECT count(*) FROM line_link_requests WHERE id = $2)`, session, link).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	env := func(interval string) func(string) string {
		return envOf(map[string]string{"VEIN_DATABASE_URL": appURL, "VEIN_ADDR": "127.0.0.1:0",
			"VEIN_ANONYMISE_INTERVAL": interval})
	}

	t.Run("AC-67/with VEIN_ANONYMISE_INTERVAL 0 expired sign-ins are kept", func(t *testing.T) {
		_, stop, done := startServe(t, env("0"))
		time.Sleep(500 * time.Millisecond)
		stop()
		if err := waitServe(t, done); err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
		if n := left(t); n != 2 {
			t.Errorf("%d of the session and link request left, want both", n)
		}
	})
	t.Run("AC-67/with the anonymiser on the same expired sign-ins are deleted", func(t *testing.T) {
		_, stop, done := startServe(t, env("1h"))
		deadline := time.Now().Add(waitLimit)
		for left(t) != 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		stop()
		if err := waitServe(t, done); err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
		if n := left(t); n != 0 {
			t.Errorf("%d of the session and link request left, want none", n)
		}
	})
}
