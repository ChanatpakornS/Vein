package trade_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// warnings returns the WARN lines of logs, a JSON handler's output, each
// as its fields.
func warnings(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var fields map[string]any
		if err := json.Unmarshal(line, &fields); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if fields["level"] == "WARN" {
			out = append(out, fields)
		}
	}
	return out
}

// AC-66: the expiry sweep meets an organisation whose stored time zone
// cannot be loaded: it expires its due listings all the same, since a
// cutoff is an instant, and logs a warning naming the organisation and the
// zone; an organisation whose zone loads gets none. Besides a zone no tz
// database has, the server refuses localtime and posixrules by name
// (roster.Location).
func TestAC66TheSweepWarnsAboutAZoneItCannotLoad(t *testing.T) {
	for _, zone := range []string{"Mars/Olympus_Mons", "posixrules", "localtime"} {
		t.Run("AC-66/"+zone, func(t *testing.T) {
			f, g := newFixture(t), newFixture(t)
			var listings []string
			for _, x := range []fixture{f, g} {
				l, err := x.release(t, x.ann, x.shift(t, x.ward, x.ann, x.morning, 10), trade.Offer{}, at(1, 0))
				if err != nil {
					t.Fatal(err)
				}
				listings = append(listings, l.ID)
			}
			testdb.PlantTimeZone(t, f.org.ID, zone)
			var logs bytes.Buffer
			ctx := logging.WithLogger(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
			n, err := trade.SweepOrgs(ctx, f.pool, at(9, 8), []string{f.org.ID, g.org.ID})
			t.Run("its due listing expires all the same", func(t *testing.T) {
				if err != nil || n != 2 || f.state(t, listings[0]) != trade.Expired || g.state(t, listings[1]) != trade.Expired {
					t.Errorf("SweepOrgs = %d, %v; want both listings expired", n, err)
				}
			})
			t.Run("a warning names the organisation and the zone, and only that one", func(t *testing.T) {
				w := warnings(t, &logs)
				if len(w) != 1 || w[0]["msg"] != "trade: sweep: time zone cannot be loaded" || w[0]["org"] != f.org.ID ||
					w[0]["time_zone"] != zone {
					t.Errorf("warnings = %v, want one naming %s and %s", w, f.org.ID, zone)
				}
			})
		})
	}
}

// AC-66: DigestDue returns a *ZoneError for an organisation whose zone
// cannot be loaded only when it spends the day, so the notifier, which
// warns on it, warns once a day however often it meets the organisation.
func TestAC66DigestDueReturnsAZoneErrorOnceASpentDay(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return notice.Subscribe(ctx, tx, f.ann.ID, "18:00", time.Now())
	})
	testdb.PlantTimeZone(t, f.org.ID, "Mars/Olympus_Mons")
	digest := func(now time.Time) (err error) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err = trade.DigestDue(ctx, tx, now)
			return nil
		})
		return err
	}
	var zone *trade.ZoneError
	t.Run("AC-66/the first call of the day spends it and returns the zone error", func(t *testing.T) {
		if err := digest(at(9, 8)); !errors.As(err, &zone) || zone.Zone != "Mars/Olympus_Mons" {
			t.Errorf("DigestDue = %v, want a *ZoneError naming Mars/Olympus_Mons", err)
		}
	})
	t.Run("AC-66/a later call that day returns none", func(t *testing.T) {
		if err := digest(at(9, 9)); err != nil {
			t.Errorf("DigestDue = %v, want nil: the day is already spent", err)
		}
	})
	t.Run("AC-66/the next day returns it again", func(t *testing.T) {
		if err := digest(at(10, 9)); !errors.As(err, &zone) {
			t.Errorf("DigestDue = %v, want a *ZoneError", err)
		}
	})
}
