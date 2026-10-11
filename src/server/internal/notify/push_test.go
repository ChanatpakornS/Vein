package notify_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-47: a notice reaches each recipient with LINE linked, through the
// organisation's Official Account, once, with a link to the vein detail;
// the notice stays in the app too.
func TestAC47ANoticeReachesLINEWithALinkToTheVein(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeRequested, f.ann, f.cat)
	m := &linetest.Messenger{}
	now := time.Now()
	if got := f.push(t, m, now); got != (notify.Pushed{Sent: 2}) {
		t.Fatalf("push = %+v, want 2 sent", got)
	}
	for _, p := range []string{f.ann.ID, f.cat.ID} {
		pushes := m.To(f.lineOf[p])
		if len(pushes) != 1 {
			t.Fatalf("pushes to %s = %+v, want 1", p, pushes)
		}
		got := pushes[0]
		t.Run("AC-47/the message names the shift and links to its detail", func(t *testing.T) {
			want := "มีคนขอรับเวร ช 12 พ.ย. 2569 Ward 5A ของคุณ\n" + appURL(f.org.Slug) + "/shifts/detail?id=" + f.shift
			if got.Text != want {
				t.Errorf("text = %q, want %q", got.Text, want)
			}
		})
		t.Run("AC-47/it goes with the organisation's token and the notice as its retry key", func(t *testing.T) {
			if got.Token != token || len(got.RetryKey) != 36 {
				t.Errorf("push = %+v", got)
			}
		})
		t.Run("AC-47/it is marked sent and stays in the app", func(t *testing.T) {
			if s := f.states(t, p); !slices.Equal(s, []string{notice.PushSent}) {
				t.Errorf("states = %v", s)
			}
		})
	}
	t.Run("AC-47/a second push sends nothing again", func(t *testing.T) {
		if got := f.push(t, m, now.Add(time.Hour)); got != (notify.Pushed{}) || len(m.Pushes()) != 2 {
			t.Errorf("push = %+v with %d pushes", got, len(m.Pushes()))
		}
	})
}

// AC-10: a person without LINE linked gets the notice in the app only,
// and so does everyone at an organisation that has not connected LINE.
func TestAC10WithoutLINETheNoticeStaysInTheApp(t *testing.T) {
	pool := testdb.New(t)
	t.Run("AC-10/a person without LINE linked", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ben)
		m := &linetest.Messenger{}
		if got := f.push(t, m, time.Now()); got != (notify.Pushed{Unlinked: 1}) || len(m.Pushes()) != 0 {
			t.Errorf("push = %+v with %v", got, m.Pushes())
		}
		if s := f.states(t, f.ben.ID); !slices.Equal(s, []string{notice.PushUnlinked}) {
			t.Errorf("states = %v", s)
		}
	})
	t.Run("AC-08/an organisation that has not connected LINE", func(t *testing.T) {
		f := newFixture(t, pool, false)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{}
		if got := f.push(t, m, time.Now()); got != (notify.Pushed{NoChannel: 1}) || len(m.Pushes()) != 0 {
			t.Errorf("push = %+v with %v", got, m.Pushes())
		}
		if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{notice.PushNoChannel}) {
			t.Errorf("states = %v", s)
		}
	})
}

// AC-48: a withdrawn request is told in the app only, even to a person
// with LINE linked.
func TestAC48AWithdrawalIsNeverPushed(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeWithdrawn, f.ann)
	m := &linetest.Messenger{}
	if got := f.push(t, m, time.Now()); got != (notify.Pushed{}) || len(m.Pushes()) != 0 {
		t.Errorf("push = %+v with %v", got, m.Pushes())
	}
	if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{notice.PushNone}) {
		t.Errorf("states = %v", s)
	}
}

// AC-47: a push LINE did not take is tried again later with the same
// retry key, up to MaxTries; one LINE refused is not.
func TestAC47AFailedPushIsTriedAgain(t *testing.T) {
	pool := testdb.New(t)
	t.Run("AC-47/LINE busy, then taking it", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		busy := true
		m := &linetest.Messenger{Fail: func(linetest.Push) error {
			if busy {
				return line.ErrPushFailed
			}
			return nil
		}}
		now := time.Now()
		if got := f.push(t, m, now); got != (notify.Pushed{Retrying: 1}) {
			t.Fatalf("first push = %+v", got)
		}
		if got := f.push(t, m, now.Add(30*time.Second)); got != (notify.Pushed{}) {
			t.Errorf("a push before the retry is due = %+v, want nothing", got)
		}
		busy = false
		if got := f.push(t, m, now.Add(time.Minute)); got != (notify.Pushed{Sent: 1}) {
			t.Errorf("the retry = %+v, want sent", got)
		}
		p := m.Pushes()
		if len(p) != 2 || p[0].RetryKey != p[1].RetryKey {
			t.Errorf("pushes = %+v, want two with one retry key", p)
		}
	})
	t.Run("AC-47/LINE busy every time", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{Fail: func(linetest.Push) error { return line.ErrPushFailed }}
		now := time.Now()
		for i := range notify.MaxTries {
			f.push(t, m, now)
			now = now.Add(2 * time.Hour)
			if i < notify.MaxTries-1 && !slices.Equal(f.states(t, f.ann.ID), []string{notice.PushPending}) {
				t.Fatalf("after try %d: %v", i+1, f.states(t, f.ann.ID))
			}
		}
		if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{notice.PushFailed}) || len(m.Pushes()) != notify.MaxTries {
			t.Errorf("states = %v after %d pushes, want failed after %d", s, len(m.Pushes()), notify.MaxTries)
		}
	})
	t.Run("AC-47/LINE refusing it", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{Fail: func(linetest.Push) error { return line.ErrPushRefused }}
		if got := f.push(t, m, time.Now()); got != (notify.Pushed{Failed: 1}) {
			t.Errorf("push = %+v, want failed", got)
		}
	})
	t.Run("AC-47/a push that never reported back is claimed again", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		now := time.Now()
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(),
				"UPDATE notifications SET push_state = $1, push_tries = 1, push_after = $2", notice.PushSending,
				now.Add(5*time.Minute))
			return err
		})
		m := &linetest.Messenger{}
		if got := f.push(t, m, now.Add(time.Minute)); got != (notify.Pushed{}) {
			t.Errorf("a push while it is claimed = %+v, want nothing", got)
		}
		if got := f.push(t, m, now.Add(6*time.Minute)); got != (notify.Pushed{Sent: 1}) {
			t.Errorf("a push after the claim lapsed = %+v, want sent", got)
		}
	})
	t.Run("AC-47/a notice older than a day is not sent late", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{}
		if got := f.push(t, m, time.Now().Add(notify.MaxAge+time.Minute)); got != (notify.Pushed{Failed: 1}) ||
			len(m.Pushes()) != 0 {
			t.Errorf("push = %+v with %v", got, m.Pushes())
		}
	})
	// push_tries is capped at 10 by notifications_push_tries_check
	// (migration 0021): a notice at or near the cap is failed, never
	// claimed past it, so the claim's transaction is never refused.
	t.Run("AC-47/a notice out of tries fails without tripping the tries cap", func(t *testing.T) {
		for _, c := range []struct {
			name  string
			state string
			tries int
		}{
			{"pending at the cap", notice.PushPending, 10},
			{"pending at MaxTries", notice.PushPending, notify.MaxTries},
			{"a lapsed claim at the cap", notice.PushSending, 10},
		} {
			t.Run(c.name, func(t *testing.T) {
				f := newFixture(t, pool, true)
				f.tell(t, notice.KindTradeApproved, f.ann)
				now := time.Now()
				testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
					_, err := tx.Exec(context.Background(),
						"UPDATE notifications SET push_state = $1, push_tries = $2, push_after = $3",
						c.state, c.tries, now.Add(-time.Minute))
					return err
				})
				m := &linetest.Messenger{}
				if got := f.push(t, m, now); got != (notify.Pushed{Failed: 1}) || len(m.Pushes()) != 0 {
					t.Errorf("push = %+v with %v, want failed with no push", got, m.Pushes())
				}
				if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{notice.PushFailed}) {
					t.Errorf("states = %v", s)
				}
				if got := f.tries(t, f.ann.ID); got != c.tries {
					t.Errorf("push_tries = %d, want %d unchanged", got, c.tries)
				}
			})
		}
	})
	t.Run("AC-47/the last try LINE does not take fails rather than retries", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), "UPDATE notifications SET push_tries = $1", notify.MaxTries-1)
			return err
		})
		m := &linetest.Messenger{Fail: func(linetest.Push) error { return line.ErrPushFailed }}
		if got := f.push(t, m, time.Now()); got != (notify.Pushed{Failed: 1}) || len(m.Pushes()) != 1 {
			t.Errorf("push = %+v with %d pushes, want one push, failed", got, len(m.Pushes()))
		}
		if got := f.tries(t, f.ann.ID); got != notify.MaxTries {
			t.Errorf("push_tries = %d, want %d", got, notify.MaxTries)
		}
	})
	t.Run("AC-47/without a messenger nothing is pushed and the notice waits", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		if _, err := notify.PushOrg(context.Background(), pool, f.org.ID, nil, appURL, time.Now()); err != nil {
			t.Fatal(err)
		}
		if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{notice.PushPending}) {
			t.Errorf("states = %v", s)
		}
	})
}

// AC-47: a rejection tells the taker why, and the holder that it was
// rejected.
func TestAC47ARejectionTellsTheTakerWhy(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var listing string
		if err := tx.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2) RETURNING id`,
			f.shift, f.ann.ID).Scan(&listing); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO trade_requests (listing_id, requester_id, state, reason, closed_at)
			VALUES ($1, $2, 'rejected', 'ชั่วโมงงานเกิน', now())`, listing, f.cat.ID)
		return err
	})
	f.tell(t, notice.KindTradeRejected, f.ann, f.cat)
	m := &linetest.Messenger{}
	f.push(t, m, time.Now())
	if got := m.To(f.lineOf[f.cat.ID]); len(got) != 1 || !strings.Contains(got[0].Text, "\nเหตุผล: ชั่วโมงงานเกิน\n") {
		t.Errorf("the taker's message = %+v, want the reason", got)
	}
	if got := m.To(f.lineOf[f.ann.ID]); len(got) != 1 || strings.Contains(got[0].Text, "เหตุผล") {
		t.Errorf("the holder's message = %+v, want no reason", got)
	}
}

// AC-47: the published roster's message leads to the roster.
func TestAC47APublishedRosterLeadsToTheRoster(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := notice.RosterPublished(context.Background(), tx, f.roster.ID)
		return err
	})
	m := &linetest.Messenger{}
	f.push(t, m, time.Now())
	want := "ตารางเวรของ Ward 5A เดือน พฤศจิกายน 2569 เผยแพร่แล้ว\n" + appURL(f.org.Slug) + "/roster?month=2026-11&unit=" + f.ward.ID
	if got := m.To(f.lineOf[f.ann.ID]); len(got) != 1 || got[0].Text != want {
		t.Errorf("message = %+v, want %q", got, want)
	}
}

// AC-11: the message is in the organisation's language.
func TestAC11TheMessageIsInTheOrganisationsLanguage(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "UPDATE orgs SET default_language = 'en' WHERE id = current_org_id()")
		return err
	})
	f.tell(t, notice.KindTradeExpired, f.ann)
	m := &linetest.Messenger{}
	f.push(t, m, time.Now())
	want := "The listing of ช 12 Nov 2026 Ward 5A reached its cutoff.\n" + appURL(f.org.Slug) + "/shifts/detail?id=" + f.shift
	if got := m.To(f.lineOf[f.ann.ID]); len(got) != 1 || got[0].Text != want {
		t.Errorf("message = %+v, want %q", got, want)
	}
}

// AC-58: the notifier finds only organisations with work, and pushing one
// organisation sends none of another's notices.
func TestAC58TheNotifierKeepsOrganisationsApart(t *testing.T) {
	pool := testdb.New(t)
	a, b := newFixture(t, pool, true), newFixture(t, pool, true)
	a.tell(t, notice.KindTradeApproved, a.ann)
	b.tell(t, notice.KindTradeApproved, b.ann)
	now := time.Now()
	orgs, err := notify.DueOrgs(context.Background(), pool, now)
	if err != nil || !slices.Contains(orgs, a.org.ID) || !slices.Contains(orgs, b.org.ID) {
		t.Fatalf("DueOrgs = %v, %v; want both", orgs, err)
	}
	m := &linetest.Messenger{}
	a.push(t, m, now)
	if len(m.To(b.lineOf[b.ann.ID])) != 0 || len(m.To(a.lineOf[a.ann.ID])) != 1 {
		t.Errorf("pushes = %+v, want A's only", m.Pushes())
	}
	orgs, err = notify.DueOrgs(context.Background(), pool, now)
	if err != nil || slices.Contains(orgs, a.org.ID) || !slices.Contains(orgs, b.org.ID) {
		t.Errorf("DueOrgs after A's push = %v, %v; want B, not A", orgs, err)
	}
}

// AC-47: the notifier runs at once and then every interval until it is
// stopped, and carries on past a failure.
func TestAC47TheNotifierRunsUntilStopped(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeApproved, f.ann)
	ctx, cancel := context.WithCancel(context.Background())
	m := &linetest.Messenger{}
	rounds := 0
	due := func(context.Context, time.Time) ([]string, error) {
		rounds++
		if rounds == 1 {
			return nil, errors.New("a failing round")
		}
		return []string{f.org.ID}, nil
	}
	wait := notify.Start(ctx, pool, 10*time.Millisecond, time.Now, notify.Config{Messenger: m, AppURL: appURL}, due,
		testLogger(t))
	deadline := time.Now().Add(10 * time.Second)
	for len(m.Pushes()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wait()
	if len(m.Pushes()) != 1 {
		t.Errorf("pushes = %+v, want one after the failing round", m.Pushes())
	}
}
