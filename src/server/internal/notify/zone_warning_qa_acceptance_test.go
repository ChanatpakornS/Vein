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

// digestZoneWarnings counts the digest's time-zone warnings in logs, a JSON
// handler's output, that name orgID and zone.
func digestZoneWarnings(t *testing.T, logs *bytes.Buffer, orgID, zone string) int {
	t.Helper()
	n := 0
	for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var fields map[string]any
		if err := json.Unmarshal(line, &fields); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if fields["level"] == "WARN" && fields["msg"] == "notify: digest: time zone cannot be loaded" &&
			fields["org"] == orgID && fields["time_zone"] == zone {
			n++
		}
	}
	return n
}

// AC-66 (the ticket: "the digest's once a day"): an organisation whose
// stored zone cannot be loaded and that has other notification work, a
// push waiting, is met again by the notifier later the same UTC day; the
// digest's warning about its zone is logged once that day, not at every
// round that meets it.
func TestAC66TheDigestWarnsAboutAZoneOnceADayWhenTheOrganisationIsMetAgain(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	const zone = "Mars/Olympus_Mons"
	now := time.Date(2041, time.July, 15, 6, 0, 0, 0, time.UTC)
	f := newFixture(t, pool, false)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return notice.Subscribe(ctx, tx, f.ann.ID, "18:00", time.Now())
	})
	testdb.PlantTimeZone(t, f.org.ID, zone)
	var logs bytes.Buffer
	lctx := logging.WithLogger(ctx, slog.New(slog.NewJSONHandler(&logs, nil)))
	if _, err := notify.Round(lctx, pool, notify.Config{}, now, []string{f.org.ID}); err != nil {
		t.Fatalf("first round: %v", err)
	}
	if _, err := testdb.Admin(t).Exec(ctx, `INSERT INTO notifications (org_id, person_id, kind, push_state)
		VALUES ($1, $2, 'trade.requested', 'pending')`, f.org.ID, f.ben.ID); err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Hour)
	due, err := notify.DueOrgs(ctx, pool, later)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(due, f.org.ID) {
		t.Fatal("the organisation with a push waiting is not met again; the case does not arise")
	}
	if _, err := notify.Round(lctx, pool, notify.Config{}, later, []string{f.org.ID}); err != nil {
		t.Fatalf("second round: %v", err)
	}
	t.Run("AC-66/the digest's zone warning comes once a UTC day", func(t *testing.T) {
		if n := digestZoneWarnings(t, &logs, f.org.ID, zone); n != 1 {
			t.Errorf("%d digest warnings naming %s and %s in two rounds an hour apart, want 1 that day", n, f.org.ID, zone)
		}
	})
}
