package main

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// AC-67: serve itself, on the real clock and with no organisation list of
// its own, deletes a session that expired more than a day ago in an
// organisation with no one to anonymise, and leaves a live one. It serves a
// scratch database of its own, so the round touches no other test's
// sessions.
func TestAC67ServeClearsExpiredSignIns(t *testing.T) {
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

	o, err := org.CreateOrg(ctx, pool, "Sign-in Hospital")
	if err != nil {
		t.Fatal(err)
	}
	var expired, live string
	if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		ward, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A")
		if err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		ann, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N0001", Name: "Ann", TrackID: nursing.ID,
			RankID: nursing.Ranks[0].ID, HomeUnitID: ward.ID})
		if err != nil {
			return err
		}
		const session = `INSERT INTO sessions (person_id, token_hash, created_at, expires_at)
			VALUES ($1, sha256(gen_random_uuid()::text::bytea), now() - interval '14 days', now() + $2::interval)
			RETURNING id::text`
		if err := tx.QueryRow(ctx, session, ann.ID, "-25 hours").Scan(&expired); err != nil {
			return err
		}
		return tx.QueryRow(ctx, session, ann.ID, "1 hour").Scan(&live)
	}); err != nil {
		t.Fatal(err)
	}
	kept := func(t *testing.T, id string) bool {
		t.Helper()
		var n int
		if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM sessions WHERE id = $1", id).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}

	_, stop, done := startServe(t, envOf(map[string]string{"VEIN_DATABASE_URL": appURL, "VEIN_ADDR": "127.0.0.1:0",
		"VEIN_ANONYMISE_INTERVAL": "1h"}))
	deadline := time.Now().Add(waitLimit)
	for kept(t, expired) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	if err := waitServe(t, done); err != nil {
		t.Errorf("serve = %v, want nil", err)
	}
	t.Run("AC-67/the session that expired more than a day ago is deleted", func(t *testing.T) {
		if kept(t, expired) {
			t.Error("the session that expired 25 hours ago is kept")
		}
	})
	t.Run("AC-67/the live session is untouched", func(t *testing.T) {
		if !kept(t, live) {
			t.Error("the live session is deleted")
		}
	})
}

// VEIN-139: the data-safety plan's last ticket checks its story whole in
// CI: one "coverage all" line for it, and no "coverage done" line left.
func TestVEIN139TheCheckJobChecksTheWholeDataSafetyStory(t *testing.T) {
	check := ciJob(t, readCIWorkflow(t), "check")
	const story = `docs/stories/2026-10-18-data-safety\.md`
	if n := len(regexp.MustCompile(`(?m)^\s*coverage all `+story+` \|\| status=1$`).FindAllString(check, -1)); n != 1 {
		t.Errorf("VEIN-139/%d coverage all lines for the data-safety story, want 1", n)
	}
	if regexp.MustCompile(`(?m)^\s*coverage done ` + story).MatchString(check) {
		t.Error("VEIN-139/the data-safety story still has a coverage done line")
	}
}
