package notify_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-47: the notifier finds an organisation with a trade 12 hours from
// its cutoff and an action pending, reminds the holder once, and pushes
// the reminder to their LINE.
func TestAC47TheNotifierRemindsAndPushesTheReminder(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	// The cutoff is 24 hours before the start, so 30 hours before it the
	// cutoff is 6 hours away: inside the 12 hours of the reminder. The
	// clock is the real one, as the outbox pushes only fresh notices.
	now := time.Now().Truncate(time.Minute)
	shift := f.shiftAt(t, now.Add(30*time.Hour))
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		l, err := trade.Release(ctx, tx, f.ann.ID, shift, trade.Offer{}, now)
		if err != nil {
			return err
		}
		_, _, err = trade.MakeRequest(ctx, tx, f.ben.ID, l.ID, now)
		return err
	})
	orgs, err := notify.DueOrgs(context.Background(), pool, now)
	if err != nil || !slices.Contains(orgs, f.org.ID) {
		t.Fatalf("DueOrgs = %v, %v; want the organisation", orgs, err)
	}
	m := &linetest.Messenger{}
	cfg := notify.Config{Messenger: m, AppURL: appURL}
	d, err := notify.Round(context.Background(), pool, cfg, now, []string{f.org.ID})
	if err != nil || d.Reminded != 1 {
		t.Fatalf("Round = %+v, %v; want one reminder", d, err)
	}
	var reminders int
	for _, p := range m.To(f.lineOf[f.ann.ID]) {
		if strings.HasPrefix(p.Text, "อีก 12 ชั่วโมงจะถึงเวลาปิดรับเปลี่ยนเวร ") &&
			strings.HasSuffix(p.Text, "/shifts/detail?id="+shift) {
			reminders++
		}
	}
	if reminders != 1 {
		t.Errorf("AC-47: Ann's pushes = %+v, want one reminder", m.To(f.lineOf[f.ann.ID]))
	}
	if d, err := notify.Round(context.Background(), pool, cfg, now.Add(time.Minute), []string{f.org.ID}); err != nil ||
		d.Reminded != 0 {
		t.Errorf("AC-47: a second round = %+v, %v; want no reminder", d, err)
	}
}

// AC-47: a round whose reminders fail, by an error or a panic, reports it
// with the organisation and still pushes the notices waiting.
func TestAC47AFailedReminderLeavesThePushToGoAhead(t *testing.T) {
	pool := testdb.New(t)
	for name, fail := range map[string]func() error{
		"an error": func() error { return errors.New("a broken reminder") },
		"a panic":  func() error { panic("a broken reminder") },
	} {
		t.Run("AC-47/"+name, func(t *testing.T) {
			f := newFixture(t, pool, true)
			f.tell(t, notice.KindTradeApproved, f.ann)
			notify.FailReminders(t, fail)
			m := &linetest.Messenger{}
			d, err := notify.Round(context.Background(), pool, notify.Config{Messenger: m, AppURL: appURL},
				time.Now().Add(time.Minute), []string{f.org.ID})
			if err == nil || !strings.Contains(err.Error(), f.org.ID) || !strings.Contains(err.Error(), "a broken reminder") {
				t.Errorf("Round's error = %v, want the organisation's failed reminder", err)
			}
			if d != (notify.Pushed{Sent: 1}) || len(m.To(f.lineOf[f.ann.ID])) != 1 {
				t.Errorf("Round = %+v, want Ann's notice sent", d)
			}
		})
	}
}

// AC-47: when some listings fail on their own, the reminders given about
// the others are kept and pushed, and the failure is still reported.
func TestAC47RemindersGivenBeforeAFailedListingArePushed(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	now := time.Now().Truncate(time.Minute)
	shift := f.shiftAt(t, now.Add(30*time.Hour))
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		l, err := trade.Release(ctx, tx, f.ann.ID, shift, trade.Offer{}, now)
		if err != nil {
			return err
		}
		_, _, err = trade.MakeRequest(ctx, tx, f.ben.ID, l.ID, now)
		return err
	})
	notify.FailSomeReminders(t, errors.New("a broken listing"))
	m := &linetest.Messenger{}
	d, err := notify.Round(context.Background(), pool, notify.Config{Messenger: m, AppURL: appURL}, now,
		[]string{f.org.ID})
	if err == nil || !errors.Is(err, trade.ErrNotReminded) || !strings.Contains(err.Error(), f.org.ID) {
		t.Errorf("AC-47: Round's error = %v, want the organisation's failed listings", err)
	}
	var reminders int
	for _, p := range m.To(f.lineOf[f.ann.ID]) {
		if strings.HasPrefix(p.Text, "อีก 12 ชั่วโมงจะถึงเวลาปิดรับเปลี่ยนเวร ") {
			reminders++
		}
	}
	if d.Reminded != 1 || reminders != 1 {
		t.Errorf("AC-47: Round = %+v, pushes to Ann %+v; want her reminder kept and pushed", d, m.To(f.lineOf[f.ann.ID]))
	}
}
