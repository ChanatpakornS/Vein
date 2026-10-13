package notify_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// token is every fixture's channel access token: not LINE's form of a real
// one, and never sent anywhere but a linetest.Messenger.
const token = "test-channel-access-token-0001"

// appURL is the fixtures' app address.
func appURL(slug string) string { return "https://" + slug + ".vein.test" }

// fixture is Hospital → Ward 5A, with a Nursing track, a morning shift
// type ช, and Ann, Ben and Cat at home in Ward 5A. Ann and Cat have LINE
// linked, each to an account of their own; Ben has not. With connect, the organisation has connected LINE.
// shift is Ann's morning shift on 12 November 2026, in a published roster.
type fixture struct {
	pool          *db.AppPool
	org           org.Org
	ward          org.Unit
	ann, ben, cat people.Person
	shift         string
	roster        roster.Roster
	lineOf        map[string]string // person ID → LINE user ID
}

func newFixture(t *testing.T, pool *db.AppPool, connect bool) fixture {
	t.Helper()
	ctx := context.Background()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital", Slug: fmt.Sprintf("notify-%x", b)})
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o, lineOf: map[string]string{}}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if f.ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		add := func(n int, name string) people.Person {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("N%03d", n), Name: name,
				TrackID: nursing.ID, RankID: nursing.Ranks[0].ID, HomeUnitID: f.ward.ID})
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		f.ann, f.ben, f.cat = add(1, "Ann"), add(2, "Ben"), add(3, "Cat")
		for _, p := range []people.Person{f.ann, f.cat} {
			u := make([]byte, 16)
			if _, err := rand.Read(u); err != nil {
				return err
			}
			user := fmt.Sprintf("U%x", u)
			if _, err := line.Link(ctx, tx, p.ID, user, time.Now(), time.Now()); err != nil {
				return err
			}
			f.lineOf[p.ID] = user
		}
		if connect {
			if err := line.SaveChannel(ctx, tx, line.Channel{LoginChannelID: "1234567890",
				LoginChannelSecret: "0123456789abcdef0123456789abcdef", MessagingToken: token, ConnectedAt: time.Now()}); err != nil {
				return err
			}
		}
		st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: nursing.ID})
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		loc, err := roster.Location(o.TimeZone)
		if err != nil {
			return err
		}
		m := roster.Month{Year: 2026, Month: time.November}
		if f.roster, _, err = roster.Ensure(ctx, tx, f.ward.ID, m); err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: m, Loc: loc}, m.Date(12), st, f.ann, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, f.roster, []roster.NewShift{s})
		if err != nil {
			return err
		}
		f.shift = added[0].ID
		return nil
	})
	return f
}

// tell commits a notice of kind about the fixture's shift to each of
// people.
func (f fixture) tell(t *testing.T, kind notice.Kind, people ...people.Person) {
	t.Helper()
	ids := make([]string, len(people))
	for i, p := range people {
		ids[i] = p.ID
	}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := notice.About(context.Background(), tx, kind, f.shift, ids)
		return err
	})
}

// states returns person personID's notices' push states, oldest first.
func (f fixture) states(t *testing.T, personID string) []string {
	t.Helper()
	var got []string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			"SELECT push_state FROM notifications WHERE person_id = $1 ORDER BY created_at, id", personID)
		if err != nil {
			return err
		}
		got, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return got
}

// tries returns person personID's only notice's push_tries.
func (f fixture) tries(t *testing.T, personID string) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT push_tries FROM notifications WHERE person_id = $1",
			personID).Scan(&n)
	})
	return n
}

// push runs one push of the fixture's organisation at now through m.
func (f fixture) push(t *testing.T, m *linetest.Messenger, now time.Time) notify.Pushed {
	t.Helper()
	p, err := notify.PushOrg(context.Background(), f.pool, f.org.ID, m, appURL, now)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// testLogger discards what the notifier logs.
func testLogger(t *testing.T) *slog.Logger {
	t.Helper()
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// shiftAt commits Ann's shift starting at start, of a shift type of its
// own, in Ward 5A's published roster for start's month, and returns its
// ID.
func (f fixture) shiftAt(t *testing.T, start time.Time) string {
	t.Helper()
	var id string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		loc, err := roster.Location(f.org.TimeZone)
		if err != nil {
			return err
		}
		local := start.In(loc)
		st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ด", Label: "Night", Start: local.Hour()*60 + local.Minute(),
			Length: 8 * 60, Colour: "#000080", TrackID: f.ann.TrackID})
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		m := roster.MonthAt(local, loc)
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, m)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: m, Loc: loc}, local.Format(time.DateOnly), st,
			f.ann, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		id = added[0].ID
		_, _, err = roster.Publish(ctx, tx, r.ID)
		return err
	})
	return id
}
