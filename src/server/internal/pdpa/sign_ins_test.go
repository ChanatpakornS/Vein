package pdpa_test

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// session stores a session of Ann's in the fixture's organisation that
// expires at expires, and returns its ID.
func (f fixture) session(t *testing.T, expires time.Time) string {
	t.Helper()
	var id string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			INSERT INTO sessions (person_id, token_hash, created_at, expires_at)
			VALUES ($1, sha256(gen_random_uuid()::text::bytea), $2::timestamptz - interval '14 days', $2)
			RETURNING id::text`, f.ann.ID, expires).Scan(&id)
	})
	return id
}

// linkRequest stores a LINE link request of Ann's, from her session
// sessionID, that expires at expires, and returns its ID.
func (f fixture) linkRequest(t *testing.T, sessionID string, expires time.Time) string {
	t.Helper()
	var id string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at)
			VALUES ($1, $2, sha256(gen_random_uuid()::text::bytea), $3::timestamptz - interval '10 minutes', $3)
			RETURNING id::text`, f.ann.ID, sessionID, expires).Scan(&id)
	})
	return id
}

// kept reports whether table still holds the row id in the fixture's
// organisation.
func (f fixture) kept(t *testing.T, table, id string) bool {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE id = $1", id).Scan(&n)
	})
	return n == 1
}

// AC-67: the anonymiser's hourly round deletes the sessions and LINE link
// requests that expired more than a day ago, and leaves a live session, a
// pending link request, and those that expired less than a day ago.
func TestAC67TheHourlyRoundClearsExpiredSignIns(t *testing.T) {
	pool := testdb.New(t)
	f, live := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	now := time.Now()
	current := f.session(t, now.Add(13*24*time.Hour))
	type row struct{ table, id string }
	gone := []row{
		{"sessions", f.session(t, now.Add(-48*time.Hour))},
		{"sessions", f.session(t, now.Add(-pdpa.SignInGrace-time.Minute))},
		{"line_link_requests", f.linkRequest(t, current, now.Add(-pdpa.SignInGrace-time.Minute))},
	}
	stays := []row{
		{"sessions", current},
		{"sessions", f.session(t, now.Add(-23*time.Hour))},
		{"line_link_requests", f.linkRequest(t, current, now.Add(9*time.Minute))},
		{"line_link_requests", f.linkRequest(t, current, now.Add(-time.Minute))},
	}
	live.session(t, now.Add(time.Hour))

	t.Run("AC-67/the anonymiser visits an organisation with expired sign-ins and no one to anonymise", func(t *testing.T) {
		for name, list := range map[string]func(context.Context, *db.AppPool, time.Time) ([]string, error){
			"SignInOrgs": pdpa.SignInOrgs, "DueOrgs": pdpa.DueOrgs,
		} {
			orgs, err := list(ctx, pool, now)
			if err != nil || !slices.Contains(orgs, f.org.ID) || slices.Contains(orgs, live.org.ID) {
				t.Errorf("%s lists f %v, live %v (%v); want only f", name, slices.Contains(orgs, f.org.ID),
					slices.Contains(orgs, live.org.ID), err)
			}
		}
	})

	var logs syncBuffer
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	due := func(context.Context, time.Time) ([]string, error) { return []string{f.org.ID}, nil }
	wait := pdpa.StartAnonymiser(rctx, pool, time.Hour, func() time.Time { return now }, due,
		slog.New(slog.NewTextHandler(&logs, nil)))
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(logs.String(), "pdpa: cleared expired sign-ins") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wait()

	t.Run("AC-67/a session and a link request that expired more than a day ago are deleted", func(t *testing.T) {
		for _, r := range gone {
			if f.kept(t, r.table, r.id) {
				t.Errorf("%s %s is kept", r.table, r.id)
			}
		}
	})
	t.Run("AC-67/a live session, a pending link request and those that expired within the day are untouched", func(t *testing.T) {
		for _, r := range stays {
			if !f.kept(t, r.table, r.id) {
				t.Errorf("%s %s is deleted", r.table, r.id)
			}
		}
	})
	t.Run("AC-67/the round logs how many it deleted", func(t *testing.T) {
		if out := logs.String(); !strings.Contains(out, `msg="pdpa: cleared expired sign-ins" count=3`) {
			t.Errorf("logs = %q, want the three deletions counted", out)
		}
	})
}
