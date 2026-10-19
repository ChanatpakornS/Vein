package notify_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-66: the notifier meets an organisation whose stored time zone cannot
// be loaded, once a UTC day while one of its people has a digest: it gives
// no digest, as it cannot tell the local time, counts no failure, and logs
// a warning naming the organisation and the zone. Besides a zone no tz
// database has, the server refuses localtime and posixrules by name
// (roster.Location), though PostgreSQL lists both: their day is the UTC
// day too, not the one PostgreSQL would read in them. The day is far ahead,
// so no other test's round, at its own time, has spent it.
func TestAC66TheDigestWarnsAboutAZoneItCannotLoad(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	// 12:00 UTC is 08:00 in posixrules (New York's rules), before Ann's
	// 18:00, and 12:01 the next UTC day is still the same day there.
	now := time.Date(2041, time.June, 15, 12, 0, 0, 0, time.UTC)
	for _, zone := range []string{"Mars/Olympus_Mons", "posixrules", "localtime"} {
		t.Run("AC-66/"+zone, func(t *testing.T) {
			f := newFixture(t, pool, false)
			testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
				return notice.Subscribe(ctx, tx, f.ann.ID, "18:00", time.Now())
			})
			testdb.PlantTimeZone(t, f.org.ID, zone)
			met := func(t *testing.T, at time.Time) bool {
				t.Helper()
				due, err := notify.DueOrgs(ctx, pool, at)
				if err != nil {
					t.Fatal(err)
				}
				return slices.Contains(due, f.org.ID)
			}
			t.Run("the notifier meets the organisation", func(t *testing.T) {
				if !met(t, now) {
					t.Error("orgs_with_notice_work passes over it")
				}
			})
			var logs bytes.Buffer
			p, err := notify.Round(logging.WithLogger(ctx, slog.New(slog.NewJSONHandler(&logs, nil))), pool,
				notify.Config{}, now, []string{f.org.ID})
			t.Run("it gives no digest, and that is no failure", func(t *testing.T) {
				if err != nil || p.Digests != 0 {
					t.Errorf("Round = %+v, %v; want no digest and no error", p, err)
				}
			})
			t.Run("a warning names the organisation and the zone", func(t *testing.T) {
				var warned []map[string]any
				for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
					if len(line) == 0 {
						continue
					}
					var fields map[string]any
					if err := json.Unmarshal(line, &fields); err != nil {
						t.Fatalf("log line %q: %v", line, err)
					}
					if fields["level"] == "WARN" {
						warned = append(warned, fields)
					}
				}
				if len(warned) != 1 || warned[0]["msg"] != "notify: digest: time zone cannot be loaded" ||
					warned[0]["org"] != f.org.ID || warned[0]["time_zone"] != zone {
					t.Errorf("warnings = %v, want one naming %s and %s", warned, f.org.ID, zone)
				}
			})
			t.Run("it meets it again the next UTC day, not before", func(t *testing.T) {
				if met(t, now.Add(11*time.Hour)) {
					t.Error("met again the same UTC day")
				}
				if !met(t, now.Add(12*time.Hour+time.Minute)) {
					t.Error("not met the next UTC day")
				}
			})
		})
	}
}
