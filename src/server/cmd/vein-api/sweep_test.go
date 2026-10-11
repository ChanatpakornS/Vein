package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

func TestSweepIntervalIsReadFromVEIN_SWEEP_INTERVAL(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        time.Duration
	}{
		{"unset, every minute", "", trade.SweepEvery},
		{"0 turns the sweeper off", "0", 0},
		{"a duration", "30s", 30 * time.Second},
		{"spaces around it", " 2m ", 2 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := sweepInterval(envOf(map[string]string{"VEIN_SWEEP_INTERVAL": tc.value}))
			if err != nil || got != tc.want {
				t.Errorf("sweepInterval(%q) = %v, %v; want %v", tc.value, got, err, tc.want)
			}
		})
	}
	for _, bad := range []string{"soon", "-1m", "5"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			if got, err := sweepInterval(envOf(map[string]string{"VEIN_SWEEP_INTERVAL": bad})); err == nil ||
				!strings.Contains(err.Error(), "VEIN_SWEEP_INTERVAL") {
				t.Errorf("sweepInterval(%q) = %v, %v; want an error naming VEIN_SWEEP_INTERVAL", bad, got, err)
			}
		})
	}
}

// serve refuses a bad VEIN_SWEEP_INTERVAL before it connects or listens.
func TestServeRefusesABadSweepIntervalAtStartup(t *testing.T) {
	err := serveRefused(t, envOf(map[string]string{
		"VEIN_DATABASE_URL":   "postgres://nobody@127.0.0.1:1/none",
		"VEIN_ADDR":           "127.0.0.1:0",
		"VEIN_SWEEP_INTERVAL": "soon",
	}))
	if err == nil || !strings.Contains(err.Error(), "VEIN_SWEEP_INTERVAL") {
		t.Errorf("serve = %v, want an error naming VEIN_SWEEP_INTERVAL", err)
	}
}

// AC-31: serve expires listings at their cutoff on its own, once it
// listens and while VEIN_SWEEP_INTERVAL is not 0. The test serves a scratch
// database of its own, so the sweeper, on the real clock, touches no other
// test's listings.
//
// The subtests are one ordered sequence: never run them filtered with -run.
func TestAC31ServeSweepsOnceItListensUnlessTheSweeperIsOff(t *testing.T) {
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
	orgID, listingID := dueListing(t, pool)
	state := func(t *testing.T) trade.State {
		t.Helper()
		var l trade.Listing
		if err := db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
			var err error
			l, err = trade.Get(ctx, tx, listingID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return l.State
	}
	env := func(interval, addr string) func(string) string {
		return envOf(map[string]string{"VEIN_DATABASE_URL": appURL, "VEIN_ADDR": addr, "VEIN_SWEEP_INTERVAL": interval})
	}

	t.Run("AC-31/with VEIN_SWEEP_INTERVAL 0 the listing stays open", func(t *testing.T) {
		_, stop, done := startServe(t, env("0", "127.0.0.1:0"))
		time.Sleep(300 * time.Millisecond)
		stop()
		if err := waitServe(t, done); err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
		if got := state(t); got != trade.Open {
			t.Errorf("state = %s, want open", got)
		}
	})
	t.Run("AC-31/serve that cannot listen sweeps nothing", func(t *testing.T) {
		taken, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = taken.Close() }() // it only held the port
		if err := serveRefused(t, env("10ms", taken.Addr().String())); err == nil {
			t.Fatal("serve on a taken address = nil, want an error")
		}
		if got := state(t); got != trade.Open {
			t.Errorf("state = %s, want open", got)
		}
	})
	t.Run("AC-31/with the sweeper on the listing expires", func(t *testing.T) {
		_, stop, done := startServe(t, env("10ms", "127.0.0.1:0"))
		deadline := time.Now().Add(waitLimit)
		for state(t) != trade.Expired && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		stop()
		if err := waitServe(t, done); err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
		if got := state(t); got != trade.Expired {
			t.Errorf("state = %s, want expired", got)
		}
	})
}

// dueListing commits, in pool's database, an organisation with an open
// listing of a shift in January 2020, long past its cutoff, and returns
// their IDs.
func dueListing(t *testing.T, pool *db.AppPool) (orgID, listingID string) {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Sweep Hospital")
	if err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	january := roster.Month{Year: 2020, Month: time.January}
	if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		ward, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A")
		if err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		morning, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "M", Label: "M", Start: 7 * 60,
			Length: 8 * 60, Colour: "#ffd700", TrackID: nursing.ID})
		if err != nil {
			return err
		}
		ann, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N0001", Name: "Ann", TrackID: nursing.ID,
			RankID: nursing.Ranks[0].ID, HomeUnitID: ward.ID})
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, ward.ID, january)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: ward.ID, Month: january, Loc: loc}, january.Date(10), morning, ann, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		l, err := trade.Release(ctx, tx, ann.ID, added[0].ID, trade.Offer{}, time.Date(2020, time.January, 1, 0, 0, 0, 0, loc))
		listingID = l.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return o.ID, listingID
}
