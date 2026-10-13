package notify_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// pushedAt returns person personID's only notice's pushed_at.
func (f fixture) pushedAt(t *testing.T, personID string) time.Time {
	t.Helper()
	var at time.Time
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT pushed_at FROM notifications WHERE person_id = $1",
			personID).Scan(&at)
	})
	return at
}

// AC-58: an organisation whose push panics is that organisation's error,
// with its stack, and the organisations after it are still pushed.
func TestAC58APanickingOrganisationLeavesTheOthersPushed(t *testing.T) {
	pool := testdb.New(t)
	a, b := newFixture(t, pool, true), newFixture(t, pool, true)
	a.tell(t, notice.KindTradeApproved, a.ann)
	b.tell(t, notice.KindTradeApproved, b.ann)
	m := &linetest.Messenger{Fail: func(p linetest.Push) error {
		if p.To == a.lineOf[a.ann.ID] {
			panic("a broken organisation")
		}
		return nil
	}}
	done, err := notify.Round(context.Background(), pool, notify.Config{Messenger: m, AppURL: appURL},
		time.Now().Add(time.Minute), []string{a.org.ID, b.org.ID})
	if err == nil || !strings.Contains(err.Error(), a.org.ID) || !strings.Contains(err.Error(), "a broken organisation") ||
		!strings.Contains(err.Error(), "goroutine") {
		t.Errorf("AC-58: Round's error = %v, want A's panic with its stack", err)
	}
	if done != (notify.Pushed{Sent: 1}) || len(m.To(b.lineOf[b.ann.ID])) != 1 {
		t.Errorf("AC-58: done = %+v, want B's notice sent", done)
	}
}

// AC-47: a push cut short by shutdown still records what LINE took, and
// leaves what it did not finish claimed, to be claimed again.
func TestAC47AShutdownRecordsWhatLINETook(t *testing.T) {
	pool := testdb.New(t)
	t.Run("AC-47/a push LINE took before the shutdown is recorded as sent", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann, f.cat)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		m := &linetest.Messenger{Fail: func(linetest.Push) error { cancel(); return nil }}
		got, err := notify.PushOrg(ctx, pool, f.org.ID, m, appURL, time.Now().Add(time.Minute))
		if err != nil || got != (notify.Pushed{Sent: 1}) || len(m.Pushes()) != 1 {
			t.Fatalf("push = %+v, %v with %d pushes; want 1 sent", got, err, len(m.Pushes()))
		}
		first := m.Pushes()[0].To
		for _, p := range []string{f.ann.ID, f.cat.ID} {
			want := notice.PushSending
			if f.lineOf[p] == first {
				want = notice.PushSent
			}
			if s := f.states(t, p); !slices.Equal(s, []string{want}) {
				t.Errorf("states of %s = %v, want %s", p, s, want)
			}
		}
	})
	t.Run("AC-47/a push cut short by the shutdown stays claimed", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		m := &linetest.Messenger{Fail: func(linetest.Push) error { cancel(); return line.ErrPushFailed }}
		got, err := notify.PushOrg(ctx, pool, f.org.ID, m, appURL, time.Now().Add(time.Minute))
		if err != nil || got != (notify.Pushed{}) {
			t.Errorf("push = %+v, %v; want nothing recorded", got, err)
		}
		if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{notice.PushSending}) || f.tries(t, f.ann.ID) != 1 {
			t.Errorf("states = %v, tries %d; want sending, 1", s, f.tries(t, f.ann.ID))
		}
	})
}

// AC-47: the notifier reads its clock for each organisation's claim and
// again for each record, so a long round never sends under a claim that
// has lapsed, and pushed_at is when LINE took the message.
func TestAC47ALongRoundClaimsWithTheTimeOfTheClaim(t *testing.T) {
	pool := testdb.New(t)
	a, b := newFixture(t, pool, true), newFixture(t, pool, true)
	a.tell(t, notice.KindTradeApproved, a.ann)
	b.tell(t, notice.KindTradeApproved, b.ann)
	orgOf := map[string]string{a.lineOf[a.ann.ID]: a.org.ID, b.lineOf[b.ann.ID]: b.org.ID}
	var mu sync.Mutex
	t0 := time.Now().Add(time.Minute).Truncate(time.Second)
	at := t0
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return at }
	var lapsed []string
	// Each push takes 6 minutes, longer than a claim holds.
	m := &linetest.Messenger{Fail: func(p linetest.Push) error {
		var until time.Time
		err := db.InOrg(context.Background(), pool, orgOf[p.To], func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), "SELECT push_after FROM notifications WHERE id = $1",
				p.RetryKey).Scan(&until)
		})
		mu.Lock()
		defer mu.Unlock()
		if err != nil || !until.After(at) {
			lapsed = append(lapsed, p.To)
		}
		at = at.Add(6 * time.Minute)
		return err
	}}
	ctx, cancel := context.WithCancel(context.Background())
	due := func(context.Context, time.Time) ([]string, error) { return []string{a.org.ID, b.org.ID}, nil }
	wait := notify.Start(ctx, pool, 10*time.Millisecond, clock, notify.Config{Messenger: m, AppURL: appURL}, due,
		testLogger(t))
	deadline := time.Now().Add(10 * time.Second)
	for len(m.Pushes()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wait()
	if len(m.Pushes()) != 2 || len(lapsed) != 0 {
		t.Errorf("AC-47: %d pushes, sent under a lapsed claim to %v; want 2, none lapsed", len(m.Pushes()), lapsed)
	}
	if got := a.pushedAt(t, a.ann.ID); !got.Equal(t0.Add(6 * time.Minute)) {
		t.Errorf("A's pushed_at = %v, want %v", got, t0.Add(6*time.Minute))
	}
	if got := b.pushedAt(t, b.ann.ID); !got.Equal(t0.Add(12 * time.Minute)) {
		t.Errorf("B's pushed_at = %v, want %v", got, t0.Add(12*time.Minute))
	}
}

// AC-47: each notice's outcome is recorded on its own, so one that cannot
// be recorded leaves the others' recorded.
func TestAC47OneRecordFailingLeavesTheOthersRecorded(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeApproved, f.ann)
	var id string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `UPDATE notifications
			SET push_state = 'sending', push_tries = 1, push_after = now() + interval '5 minutes'
			WHERE person_id = $1 RETURNING id::text`, f.ann.ID).Scan(&id)
	})
	got, err := notify.RecordEach(context.Background(), pool, f.org.ID, []string{"not-a-notice", id}, time.Now)
	if err == nil || !strings.Contains(err.Error(), "not-a-notice") {
		t.Errorf("AC-47: record error = %v, want the bad notice's", err)
	}
	if got != (notify.Pushed{Sent: 1}) {
		t.Errorf("AC-47: recorded %+v, want the good notice sent", got)
	}
	if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{notice.PushSent}) {
		t.Errorf("AC-47: states = %v, want sent", s)
	}
}

// AC-47: a notifier with a Messenger but no AppURL is refused before it
// touches a notice, rather than panicking in every round.
func TestAC47NoAppURLIsRefused(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeApproved, f.ann, f.ben)
	m := &linetest.Messenger{}
	now := time.Now().Add(time.Minute)
	if _, err := notify.PushOrg(context.Background(), pool, f.org.ID, m, nil, now); !errors.Is(err, notify.ErrNoAppURL) {
		t.Errorf("PushOrg error = %v, want ErrNoAppURL", err)
	}
	if _, err := notify.Round(context.Background(), pool, notify.Config{Messenger: m}, now,
		[]string{f.org.ID}); !errors.Is(err, notify.ErrNoAppURL) {
		t.Errorf("Round error = %v, want ErrNoAppURL", err)
	}
	for _, p := range []string{f.ann.ID, f.ben.ID} {
		if s := f.states(t, p); !slices.Equal(s, []string{notice.PushPending}) {
			t.Errorf("states of %s = %v, want pending", p, s)
		}
	}
	if len(m.Pushes()) != 0 {
		t.Errorf("pushes = %+v, want none", m.Pushes())
	}
}
