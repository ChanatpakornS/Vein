package db_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// errUndo rolls back the fixtures of a test that ran as the schema owner.
var errUndo = errors.New("undo")

// AC-47, AC-49: an organisation whose time_zone PostgreSQL does not know
// has no digest due, and orgs_with_notice_work still finds every other
// organisation's work, its own pushes included, rather than failing for
// all of them. It runs in a scratch database, so the stray organisation
// never reaches another test's orgs_with_notice_work, and it switches
// orgs_time_zone_known off there: since migration 0026 no zone PostgreSQL
// does not know can be written, but one stored before it, or dropped by a
// later tz database, can still be met (AC-66).
func TestAC47AC49ABadTimeZoneStopsNoOneElsesNotices(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Scratch(t)
	const (
		good    = "c0990000-0000-4000-8000-000000000001"
		bad     = "c0990000-0000-4000-8000-000000000002"
		pushing = "c0990000-0000-4000-8000-000000000003"
	)
	now := time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)
	var due []string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, q := range []string{
			`ALTER TABLE orgs DISABLE TRIGGER orgs_time_zone_known`,
			`INSERT INTO orgs (id, name, time_zone) VALUES
				('` + good + `', 'good', 'Asia/Bangkok'), ('` + bad + `', 'bad', 'Mars/Olympus_Mons'),
				('` + pushing + `', 'pushing', 'Not a zone')`,
			`INSERT INTO tracks (id, org_id, name) SELECT o.id, o.id, 'RN' FROM orgs o WHERE o.name IN ('good', 'bad', 'pushing')`,
			`INSERT INTO ranks (id, org_id, track_id, name, level) SELECT o.id, o.id, o.id, 'RN', 1 FROM orgs o
				WHERE o.name IN ('good', 'bad', 'pushing')`,
			`INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) SELECT o.id, o.id, 'N001', 'Ann', o.id, o.id
				FROM orgs o WHERE o.name IN ('good', 'bad', 'pushing')`,
			`INSERT INTO digest_subscriptions (org_id, person_id, send_at, opted_in_at) SELECT o.id, o.id, '00:00', now()
				FROM orgs o WHERE o.name IN ('good', 'bad')`,
			`INSERT INTO notifications (org_id, person_id, kind, push_state)
				VALUES ('` + pushing + `', '` + pushing + `', 'trade.requested', 'pending')`,
		} {
			if _, err := tx.Exec(ctx, q); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, "SELECT public.orgs_with_notice_work($1)::text[]", now).Scan(&due); err != nil {
			return err
		}
		return errUndo
	})
	if !errors.Is(err, errUndo) {
		t.Fatalf("orgs_with_notice_work: %v", err)
	}
	slices.Sort(due)
	if want := []string{good, pushing}; !slices.Equal(due, want) {
		t.Errorf("orgs with notice work = %v, want %v", due, want)
	}
}
