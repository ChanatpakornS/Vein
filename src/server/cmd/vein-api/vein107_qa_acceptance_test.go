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

// AC-61: serve itself, on the real clock and with no organisation list of
// its own, anonymises a person deactivated a year ago once it listens and
// while VEIN_ANONYMISE_INTERVAL is not 0, as Vein, and leaves a person
// deactivated less than a year ago. It serves a scratch database of its
// own, so the anonymiser touches no other test's people.
//
// The subtests are one ordered sequence: never run them filtered with -run.
func TestAC61ServeAnonymisesTheStaffDeactivatedAYearAgo(t *testing.T) {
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

	o, err := org.CreateOrg(ctx, pool, "Anonymise Hospital")
	if err != nil {
		t.Fatal(err)
	}
	var lapsed, recent people.Person
	if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		ward, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A")
		if err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		add := func(staffID, name string) (people.Person, error) {
			return people.Create(ctx, tx, people.NewPerson{StaffID: staffID, Name: name, TrackID: nursing.ID,
				RankID: nursing.Ranks[0].ID, HomeUnitID: ward.ID})
		}
		if lapsed, err = add("N0001", "Ann"); err != nil {
			return err
		}
		if recent, err = add("N0002", "Cat"); err != nil {
			return err
		}
		for _, p := range []people.Person{lapsed, recent} {
			if _, err := people.SetActive(ctx, tx, p.ID, false); err != nil {
				return err
			}
		}
		// Ann was deactivated a year and a day ago; Cat a day short of a year.
		if _, err := tx.Exec(ctx, "UPDATE persons SET deactivated_at = now() - interval '1 year 1 day' WHERE id = $1",
			lapsed.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE persons SET deactivated_at = now() - interval '1 year' + interval '1 day' WHERE id = $1",
			recent.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	count := func(t *testing.T, query string, args ...any) int {
		t.Helper()
		var n int
		if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, query, args...).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	erased := func(t *testing.T, id string) bool {
		t.Helper()
		return count(t, "SELECT count(*) FROM persons WHERE id = $1 AND erased_at IS NOT NULL", id) == 1
	}
	env := func(interval string) func(string) string {
		return envOf(map[string]string{"VEIN_DATABASE_URL": appURL, "VEIN_ADDR": "127.0.0.1:0",
			"VEIN_ANONYMISE_INTERVAL": interval})
	}

	t.Run("AC-61/with VEIN_ANONYMISE_INTERVAL 0 no one is anonymised", func(t *testing.T) {
		_, stop, done := startServe(t, env("0"))
		time.Sleep(300 * time.Millisecond)
		stop()
		if err := waitServe(t, done); err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
		if erased(t, lapsed.ID) || erased(t, recent.ID) {
			t.Errorf("erased: Ann %v, Cat %v; want neither", erased(t, lapsed.ID), erased(t, recent.ID))
		}
	})
	t.Run("AC-61/with the anonymiser on, the person deactivated a year ago is erased", func(t *testing.T) {
		_, stop, done := startServe(t, env("10ms"))
		deadline := time.Now().Add(waitLimit)
		for !erased(t, lapsed.ID) && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		// A few more rounds, so a wrong erasure of Cat would have happened.
		time.Sleep(100 * time.Millisecond)
		stop()
		if err := waitServe(t, done); err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
		if !erased(t, lapsed.ID) {
			t.Fatal("Ann, deactivated a year and a day ago, was not erased")
		}
		if erased(t, recent.ID) {
			t.Error("Cat, deactivated a day short of a year ago, was erased")
		}
		if n := count(t, "SELECT count(*) FROM audit_events WHERE action = 'person.erased' AND actor_kind = 'system' AND target_id = $1 AND target_label = 'Ann'",
			lapsed.ID); n != 1 {
			t.Errorf("Vein's person.erased events naming Ann = %d, want 1", n)
		}
		if n := count(t, "SELECT count(*) FROM persons WHERE id = $1 AND name = 'Ann'", lapsed.ID); n != 0 {
			t.Error("Ann's row still holds her name")
		}
	})
}
