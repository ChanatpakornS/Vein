package notify_test

// QA acceptance tests for VEIN-101: the boundaries of AC-47, AC-10 and
// AC-58 that the developer's tests do not pin down. Every push goes to a
// linetest.Messenger; nothing reaches LINE.

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// createdAt returns person personID's only notice's created_at.
func (f fixture) createdAt(t *testing.T, personID string) time.Time {
	t.Helper()
	var at time.Time
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT created_at FROM notifications WHERE person_id = $1",
			personID).Scan(&at)
	})
	return at
}

// AC-47 (D4): a push LINE did not take is tried again after 1, 5, 15 and
// 60 minutes, and not a moment before.
func TestAC47QARetriesFollowTheSchedule(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeApproved, f.ann)
	m := &linetest.Messenger{Fail: func(linetest.Push) error { return line.ErrPushFailed }}
	now := f.createdAt(t, f.ann.ID)
	if got := f.push(t, m, now); got != (notify.Pushed{Retrying: 1}) {
		t.Fatalf("try 1 = %+v, want retrying", got)
	}
	for i, wait := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour} {
		t.Run("AC-47/the wait after try "+string(rune('1'+i))+" is "+wait.String(), func(t *testing.T) {
			before := len(m.Pushes())
			if got := f.push(t, m, now.Add(wait-time.Second)); got != (notify.Pushed{}) || len(m.Pushes()) != before {
				t.Fatalf("a push a second early = %+v with %d pushes, want nothing", got, len(m.Pushes())-before)
			}
			now = now.Add(wait)
			got := f.push(t, m, now)
			if len(m.Pushes()) != before+1 {
				t.Fatalf("a push when due made %d pushes, want 1", len(m.Pushes())-before)
			}
			want := notify.Pushed{Retrying: 1}
			if i == 3 {
				want = notify.Pushed{Failed: 1} // the fifth try is the last
			}
			if got != want {
				t.Errorf("push when due = %+v, want %+v", got, want)
			}
		})
	}
	if p := m.Pushes(); len(p) != notify.MaxTries || p[0].RetryKey != p[len(p)-1].RetryKey {
		t.Errorf("pushes = %d, want %d with one retry key", len(p), notify.MaxTries)
	}
}

// AC-47 (D4): a notice is never sent once a day old; a moment younger, it
// is.
func TestAC47QAADayOldIsTheLimit(t *testing.T) {
	pool := testdb.New(t)
	t.Run("AC-47/a notice a second short of a day old is sent", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{}
		if got := f.push(t, m, f.createdAt(t, f.ann.ID).Add(notify.MaxAge-time.Second)); got != (notify.Pushed{Sent: 1}) {
			t.Errorf("push = %+v, want sent", got)
		}
	})
	t.Run("AC-47/a notice exactly a day old fails unsent", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{}
		if got := f.push(t, m, f.createdAt(t, f.ann.ID).Add(notify.MaxAge)); got != (notify.Pushed{Failed: 1}) ||
			len(m.Pushes()) != 0 {
			t.Errorf("push = %+v with %d pushes, want failed with none", got, len(m.Pushes()))
		}
	})
}

// AC-47 (D4): a round pushes at most 100 notices of one organisation,
// oldest first; the rest go in the next round.
func TestAC47QAARoundPushesOneHundredOldestFirst(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	for range 101 {
		f.tell(t, notice.KindTradeApproved, f.ann)
	}
	var newest string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			"SELECT id::text FROM notifications WHERE person_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1",
			f.ann.ID).Scan(&newest)
	})
	m := &linetest.Messenger{}
	now := time.Now().Add(time.Minute)
	if got := f.push(t, m, now); got != (notify.Pushed{Sent: 100}) {
		t.Fatalf("first round = %+v, want 100 sent", got)
	}
	t.Run("AC-47/the newest waits for the next round", func(t *testing.T) {
		for _, p := range m.Pushes() {
			if p.RetryKey == newest {
				t.Fatal("the newest notice went in the first round")
			}
		}
		if got := f.push(t, m, now); got != (notify.Pushed{Sent: 1}) || m.Pushes()[100].RetryKey != newest {
			t.Errorf("second round = %+v, want the newest sent", got)
		}
	})
}

// AC-47 (D4): two pushes of one organisation at once send each notice
// once, since each claims what the other has not.
func TestAC47QAPushesAtOnceSendEachNoticeOnce(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	for range 20 {
		f.tell(t, notice.KindTradeApproved, f.ann, f.cat)
	}
	m := &linetest.Messenger{}
	now := time.Now().Add(time.Minute)
	var wg sync.WaitGroup
	results := make([]notify.Pushed, 4)
	errs := make([]error, 4)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = notify.PushOrg(context.Background(), pool, f.org.ID, m, appURL, now)
		}()
	}
	wg.Wait()
	sent := 0
	for i := range results {
		if errs[i] != nil {
			t.Errorf("push %d: %v", i, errs[i])
		}
		sent += results[i].Sent
	}
	keys := map[string]int{}
	for _, p := range m.Pushes() {
		keys[p.RetryKey]++
	}
	if sent != 40 || len(m.Pushes()) != 40 || len(keys) != 40 {
		t.Errorf("AC-47: %d sent, %d pushes, %d notices; want each of 40 once", sent, len(m.Pushes()), len(keys))
	}
}

// AC-47 (D4): a round cut short loses nothing: what it claimed is claimed
// again after five minutes and sent, with the same retry key.
func TestAC47QAARoundCutShortLosesNothing(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeApproved, f.ann, f.cat)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cut := &linetest.Messenger{Fail: func(linetest.Push) error { cancel(); return line.ErrPushFailed }}
	now := time.Now().Add(time.Minute)
	_, _ = notify.PushOrg(ctx, pool, f.org.ID, cut, appURL, now)
	m := &linetest.Messenger{}
	if got := f.push(t, m, now.Add(4*time.Minute)); got.Sent != 0 {
		t.Errorf("a push while the cut round's claim holds = %+v, want nothing sent", got)
	}
	f.push(t, m, now.Add(5*time.Minute+time.Second))
	for _, p := range []string{f.ann.ID, f.cat.ID} {
		if s := f.states(t, p); !slices.Equal(s, []string{notice.PushSent}) {
			t.Errorf("AC-47: states of %s = %v, want sent", p, s)
		}
	}
	if first := cut.Pushes(); len(first) == 1 {
		again := m.To(first[0].To)
		if len(again) != 1 || again[0].RetryKey != first[0].RetryKey {
			t.Errorf("AC-47: the retried push = %+v, want retry key %s", again, first[0].RetryKey)
		}
	} else {
		t.Errorf("the cut round pushed %d, want 1", len(first))
	}
}

// AC-10: a person without LINE linked still has the notice in the app,
// in the same round that pushes to a linked person.
func TestAC10QAWithoutLINETheNoticeIsListedInTheApp(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeApproved, f.ann, f.ben)
	m := &linetest.Messenger{}
	if got := f.push(t, m, time.Now().Add(time.Minute)); got != (notify.Pushed{Sent: 1, Unlinked: 1}) {
		t.Errorf("push = %+v, want 1 sent, 1 unlinked", got)
	}
	for _, p := range m.Pushes() {
		if p.To == "" {
			t.Errorf("a push to no one: %+v", p)
		}
	}
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		list, unread, err := notice.List(context.Background(), tx, f.ben.ID)
		if err != nil {
			return err
		}
		if len(list) != 1 || unread != 1 || list[0].Kind != notice.KindTradeApproved || list[0].ShiftID != f.shift {
			t.Errorf("AC-10: Ben's notices = %+v, %d unread; want the approval, unread", list, unread)
		}
		return nil
	})
}

// AC-58 (D3): each organisation's notices go through its own Official
// Account's token, and a round over one leaves the other's untouched.
func TestAC58QAEachOrganisationPushesWithItsOwnChannel(t *testing.T) {
	pool := testdb.New(t)
	a, b := newFixture(t, pool, true), newFixture(t, pool, true)
	const tokenB = "test-channel-access-token-000B"
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		return line.SaveChannel(context.Background(), tx, line.Channel{LoginChannelID: "1234567890",
			LoginChannelSecret: "0123456789abcdef0123456789abcdef", MessagingToken: tokenB, ConnectedAt: time.Now()})
	})
	a.tell(t, notice.KindTradeApproved, a.ann)
	b.tell(t, notice.KindTradeApproved, b.ann)
	now := time.Now().Add(time.Minute)
	m := &linetest.Messenger{}
	t.Run("AC-58/a round over A leaves B's notice waiting", func(t *testing.T) {
		if _, err := notify.Round(context.Background(), pool, notify.Config{Messenger: m, AppURL: appURL}, now,
			[]string{a.org.ID}); err != nil {
			t.Fatal(err)
		}
		if s := b.states(t, b.ann.ID); !slices.Equal(s, []string{notice.PushPending}) {
			t.Errorf("B's states = %v, want pending", s)
		}
	})
	t.Run("AC-58/a push about B's notice uses B's token and B's address", func(t *testing.T) {
		if _, err := notify.Round(context.Background(), pool, notify.Config{Messenger: m, AppURL: appURL}, now,
			[]string{b.org.ID}); err != nil {
			t.Fatal(err)
		}
		pa, pb := m.To(a.lineOf[a.ann.ID]), m.To(b.lineOf[b.ann.ID])
		if len(pa) != 1 || pa[0].Token != token || !strings.Contains(pa[0].Text, appURL(a.org.Slug)+"/") {
			t.Errorf("A's push = %+v", pa)
		}
		if len(pb) != 1 || pb[0].Token != tokenB || !strings.Contains(pb[0].Text, appURL(b.org.Slug)+"/") ||
			strings.Contains(pb[0].Text, a.org.Slug) {
			t.Errorf("B's push = %+v", pb)
		}
	})
}

// AC-58: a digest that names another organisation's shift does not show
// it: the message lists only the reader's organisation's shifts.
func TestAC58QAADigestNeverNamesAnotherOrganisationsShift(t *testing.T) {
	pool := testdb.New(t)
	a, b := newFixture(t, pool, true), newFixture(t, pool, true)
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		_, err := notice.Digest(context.Background(), tx, a.ann.ID, []string{b.shift, a.shift})
		return err
	})
	m := &linetest.Messenger{}
	a.push(t, m, time.Now().Add(time.Minute))
	got := m.To(a.lineOf[a.ann.ID])
	if len(got) != 1 {
		t.Fatalf("pushes = %+v, want 1", m.Pushes())
	}
	if strings.Contains(got[0].Text, b.shift) || strings.Contains(got[0].Text, b.org.Slug) {
		t.Errorf("AC-58: A's digest names B's shift: %q", got[0].Text)
	}
	if !strings.Contains(got[0].Text, "/shifts/detail?id="+a.shift) {
		t.Errorf("A's digest = %q, want A's shift", got[0].Text)
	}
}

// AC-58: a round reports an organisation it cannot work on and still does
// the others' work.
func TestAC58QAOneOrganisationsFailureLeavesTheOthersDone(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeApproved, f.ann)
	m := &linetest.Messenger{}
	done, err := notify.Round(context.Background(), pool, notify.Config{Messenger: m, AppURL: appURL},
		time.Now().Add(time.Minute), []string{"not-an-organisation", f.org.ID})
	if err == nil {
		t.Error("AC-58: Round with a malformed organisation ID returned no error")
	}
	if done.Sent != 1 || len(m.To(f.lineOf[f.ann.ID])) != 1 {
		t.Errorf("AC-58: done = %+v, want the valid organisation's notice sent", done)
	}
}
