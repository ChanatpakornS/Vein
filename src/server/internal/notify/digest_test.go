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
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-49: when a person's digest time comes, the notifier gives them one
// digest and pushes it to their LINE: the shifts they can book, each with
// its link, and Open for me.
func TestAC49TheNotifierGivesAndPushesTheDigest(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	now := time.Now().Truncate(time.Minute)
	shift := f.shiftAt(t, now.Add(72*time.Hour))
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, f.cat.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		// 00:00 has always come, so the digest is due today.
		if err := notice.Subscribe(ctx, tx, f.cat.ID, "00:00", now.Add(-time.Hour)); err != nil {
			return err
		}
		if _, err := trade.Release(ctx, tx, f.ann.ID, shift, trade.Offer{}, now); err != nil {
			return err
		}
		// Listed two minutes ago, an hour after Cat opted in, both on the
		// database's clock: a digest leaves out its last minute.
		if _, err := tx.Exec(ctx, "UPDATE digest_subscriptions SET opted_in_at = opted_in_at - interval '1 hour'"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE listings SET created_at = created_at - interval '2 minutes'")
		return err
	})
	orgs, err := notify.DueOrgs(ctx, pool, now)
	if err != nil || !slices.Contains(orgs, f.org.ID) {
		t.Fatalf("DueOrgs = %v, %v; want the organisation", orgs, err)
	}
	m := &linetest.Messenger{}
	d, err := notify.Round(ctx, pool, notify.Config{Messenger: m, AppURL: appURL}, now, []string{f.org.ID})
	if err != nil || d.Digests != 1 || d.Sent != 1 {
		t.Fatalf("Round = %+v, %v; want one digest, sent", d, err)
	}
	got := m.To(f.lineOf[f.cat.ID])
	if len(got) != 1 {
		t.Fatalf("Cat's pushes = %+v, want one", got)
	}
	for _, want := range []string{"เวรว่างใหม่ที่คุณรับได้ 1 เวร\n• ด ", " Ward 5A " + appURL(f.org.Slug) + "/shifts/detail?id=" + shift,
		"\n" + appURL(f.org.Slug) + "/shifts?tab=open"} {
		if !strings.Contains(got[0].Text, want) {
			t.Errorf("AC-49: digest %q does not contain %q", got[0].Text, want)
		}
	}
	orgs, err = notify.DueOrgs(ctx, pool, now.Add(time.Minute))
	if err != nil || slices.Contains(orgs, f.org.ID) {
		t.Errorf("AC-49: DueOrgs after the digest = %v, %v; want the organisation done for the day", orgs, err)
	}
}

// AC-49: a subscription with nothing new to list gives no digest, and the
// organisation is still done for the day: the notifier does not find it
// again at every tick (VEIN-099 review 6).
func TestAC49ADigestWithNothingNewIsDoneForTheDay(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	now := time.Now().Truncate(time.Minute)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, f.cat.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		// Ben may not trade, so his digest is never given.
		for _, id := range []string{f.ben.ID, f.cat.ID} {
			if err := notice.Subscribe(ctx, tx, id, "00:00", now.Add(-time.Hour)); err != nil {
				return err
			}
		}
		return nil
	})
	orgs, err := notify.DueOrgs(ctx, pool, now)
	if err != nil || !slices.Contains(orgs, f.org.ID) {
		t.Fatalf("DueOrgs = %v, %v; want the organisation, its digests due", orgs, err)
	}
	m := &linetest.Messenger{}
	d, err := notify.Round(ctx, pool, notify.Config{Messenger: m, AppURL: appURL}, now, []string{f.org.ID})
	if err != nil || d != (notify.Pushed{}) {
		t.Fatalf("Round = %+v, %v; want nothing given", d, err)
	}
	orgs, err = notify.DueOrgs(ctx, pool, now.Add(time.Minute))
	if err != nil || slices.Contains(orgs, f.org.ID) {
		t.Errorf("AC-49: DueOrgs after a digest with nothing new = %v, %v; want the organisation done for the day", orgs, err)
	}
}

// AC-49: a round whose digests fail, by an error or a panic, reports it
// with the organisation and still gives the reminders and pushes.
func TestAC49AFailedDigestLeavesRemindersAndPushesToGoAhead(t *testing.T) {
	pool := testdb.New(t)
	for name, fail := range map[string]func() error{
		"an error": func() error { return errors.New("a broken digest") },
		"a panic":  func() error { panic("a broken digest") },
	} {
		t.Run("AC-49/"+name, func(t *testing.T) {
			f := newFixture(t, pool, true)
			now := time.Now().Truncate(time.Minute)
			// The cutoff is 6 hours away: Ann is reminded to pick Ben.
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
			notify.FailDigests(t, fail)
			m := &linetest.Messenger{}
			d, err := notify.Round(context.Background(), pool, notify.Config{Messenger: m, AppURL: appURL}, now,
				[]string{f.org.ID})
			if err == nil || !strings.Contains(err.Error(), f.org.ID) || !strings.Contains(err.Error(), "a broken digest") {
				t.Errorf("Round's error = %v, want the organisation's failed digest", err)
			}
			var reminders int
			for _, p := range m.To(f.lineOf[f.ann.ID]) {
				if strings.HasPrefix(p.Text, "อีก 12 ชั่วโมงจะถึงเวลาปิดรับเปลี่ยนเวร ") {
					reminders++
				}
			}
			if d.Reminded != 1 || d.Digests != 0 || reminders != 1 {
				t.Errorf("Round = %+v, pushes to Ann %+v; want her reminder given and pushed", d, m.To(f.lineOf[f.ann.ID]))
			}
		})
	}
}
