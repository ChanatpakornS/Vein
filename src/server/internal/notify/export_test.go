package notify

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// RecordEach records each notice of ids of organisation orgID, claimed
// once, as taken by LINE, at the time clock reads, each on its own.
func RecordEach(ctx context.Context, pool *db.AppPool, orgID string, ids []string, clock func() time.Time) (Pushed,
	error) {
	out := make([]sent, len(ids))
	for i, id := range ids {
		out[i] = sent{job: job{id: id, text: "a message", tries: 1}}
	}
	var p Pushed
	err := recordEach(ctx, pool, orgID, out, clock, &p)
	return p, err
}

// Claim claims in tx, at now, the notices one push would send, and returns
// their IDs.
func Claim(ctx context.Context, tx pgx.Tx, appURL func(string) string, now time.Time) ([]string, error) {
	var p Pushed
	jobs, _, err := claim(ctx, tx, appURL, now, &p)
	ids := make([]string, len(jobs))
	for i, j := range jobs {
		ids[i] = j.id
	}
	return ids, err
}

// Batch is the most notices one organisation pushes in one round.
const Batch = batch

// FailReminders makes each round's reminders fail with fn, which returns
// the error or panics, until t ends.
func FailReminders(t *testing.T, fn func() error) {
	t.Helper()
	before := remindDue
	remindDue = func(context.Context, pgx.Tx, time.Time) (int, error) { return 0, fn() }
	t.Cleanup(func() { remindDue = before })
}

// FailSomeReminders makes each round's reminders give what is due and
// then report failure, as trade.RemindDue does when some listings fail on
// their own, until t ends.
func FailSomeReminders(t *testing.T, failure error) {
	t.Helper()
	before := remindDue
	remindDue = func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
		n, err := trade.RemindDue(ctx, tx, now)
		if err != nil {
			return n, err
		}
		return n, fmt.Errorf("%w: %w", trade.ErrNotReminded, failure)
	}
	t.Cleanup(func() { remindDue = before })
}

// FailDigests makes each round's digests fail with fn, which returns the
// error or panics, until t ends.
func FailDigests(t *testing.T, fn func() error) {
	t.Helper()
	before := digestDue
	digestDue = func(context.Context, pgx.Tx, time.Time) (int, error) { return 0, fn() }
	t.Cleanup(func() { digestDue = before })
}
