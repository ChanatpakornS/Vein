package trade_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// digestDue runs trade.DigestDue at now in a committed transaction and
// returns how many digests it gave.
func (f fixture) digestDue(t *testing.T, now time.Time) int {
	t.Helper()
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.DigestDue(ctx, tx, now)
		return err
	})
	return n
}

// digests returns the shifts each of p's digests names, oldest first, and
// how many each counted.
func (f fixture) digests(t *testing.T, p people.Person) (named [][]string, counts []int) {
	t.Helper()
	list := f.notices(t, p)
	slices.Reverse(list)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, n := range list {
			if n.Kind != notice.KindDigest {
				continue
			}
			ids, total, err := notice.DigestShifts(ctx, tx, n.ID)
			if err != nil {
				return err
			}
			named, counts = append(named, ids), append(counts, total)
		}
		return nil
	})
	return named, counts
}

// passes moves every listing's creation, and every digest subscription's
// times, back by d, as if d had passed on the database's clock, which
// stamps them: a digest leaves out what was listed in its last minute.
func (f fixture) passes(t *testing.T, d time.Duration) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE listings SET created_at = created_at - make_interval(secs => $1)", d.Seconds()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE digest_subscriptions SET opted_in_at = opted_in_at - make_interval(secs => $1),
			covered_until = covered_until - make_interval(secs => $1)`, d.Seconds())
		return err
	})
}

// lastSentOn returns the local date, YYYY-MM-DD, of p's subscription's
// last digest, or "" when it has had none.
func (f fixture) lastSentOn(t *testing.T, p people.Person) string {
	t.Helper()
	var on string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT coalesce(to_char(last_sent_on, 'YYYY-MM-DD'), '') FROM digest_subscriptions WHERE person_id = $1",
			p.ID).Scan(&on)
	})
	return on
}

// AC-49: a person who opted in gets, at their digest time, one notice
// listing the new listings and vacancies they can book, once a day, and
// never the same listing twice.
func TestAC49ThePersonWhoOptedInGetsOneDigestADay(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, p := range []people.Person{f.cat, f.eve} {
			if _, err := rbac.Assign(ctx, tx, p.ID, p.HomeUnitID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
				return err
			}
		}
		for _, p := range []people.Person{f.cat, f.dee, f.eve} {
			if err := notice.Subscribe(ctx, tx, p.ID, notice.DefaultDigestAt, time.Now().Add(-time.Hour)); err != nil {
				return err
			}
		}
		return nil
	})
	soon := f.shift(t, f.ward, f.ann, f.morning, 10)
	later := f.shift(t, f.ward, f.ann, f.morning, 20)
	elsewhere := f.shift(t, f.ward3a, f.eve, f.morning, 10)
	for _, s := range []struct {
		holder people.Person
		shift  string
	}{{f.ann, later}, {f.ann, soon}, {f.eve, elsewhere}} {
		if _, err := f.release(t, s.holder, s.shift, trade.Offer{}, at(1, 0)); err != nil {
			t.Fatal(err)
		}
	}
	f.passes(t, 2*time.Minute)
	t.Run("AC-49/before the digest time there is no digest", func(t *testing.T) {
		if n := f.digestDue(t, at(1, 17)); n != 0 {
			t.Errorf("DigestDue = %d, want 0", n)
		}
	})
	t.Run("AC-49/at 18:00 the digest lists what the person can book, soonest first", func(t *testing.T) {
		if n := f.digestDue(t, at(1, 18)); n != 1 {
			t.Errorf("DigestDue = %d, want 1: Cat's", n)
		}
		named, counts := f.digests(t, f.cat)
		if len(named) != 1 || !slices.Equal(named[0], []string{soon, later}) || counts[0] != 2 {
			t.Errorf("Cat's digests = %v, %v; want the 10th and the 20th, of Ward 5A", named, counts)
		}
	})
	t.Run("AC-49/a person who may not trade gets none", func(t *testing.T) {
		if named, _ := f.digests(t, f.dee); len(named) != 0 {
			t.Errorf("Dee's digests = %v, want none", named)
		}
	})
	t.Run("AC-49/a person with nothing they can book gets none", func(t *testing.T) {
		if named, _ := f.digests(t, f.eve); len(named) != 0 {
			t.Errorf("Eve's digests = %v, want none: Ward 5A is across her boundary", named)
		}
	})
	t.Run("AC-49/a day is recorded for everyone looked at, with a digest or none", func(t *testing.T) {
		for _, p := range []people.Person{f.cat, f.dee, f.eve} {
			if on := f.lastSentOn(t, p); on != "2026-11-01" {
				t.Errorf("%s's last_sent_on = %q, want 2026-11-01", p.Name, on)
			}
		}
	})
	t.Run("AC-49/one digest a day", func(t *testing.T) {
		if n := f.digestDue(t, at(1, 22)); n != 0 {
			t.Errorf("DigestDue = %d, want 0", n)
		}
	})
	t.Run("AC-49/the next day lists only what is new", func(t *testing.T) {
		if n := f.digestDue(t, at(2, 18)); n != 0 {
			t.Errorf("DigestDue with nothing new = %d, want 0", n)
		}
		if on := f.lastSentOn(t, f.cat); on != "2026-11-02" {
			t.Errorf("Cat's last_sent_on after nothing new = %q, want 2026-11-02", on)
		}
		third := f.shift(t, f.ward, f.ann, f.morning, 25)
		if _, err := f.release(t, f.ann, third, trade.Offer{}, at(2, 19)); err != nil {
			t.Fatal(err)
		}
		f.passes(t, 2*time.Minute)
		if n := f.digestDue(t, at(3, 18)); n != 1 {
			t.Errorf("DigestDue = %d, want 1", n)
		}
		named, _ := f.digests(t, f.cat)
		if len(named) != 2 || !slices.Equal(named[1], []string{third}) {
			t.Errorf("Cat's digests = %v, want the 25th only in the second", named)
		}
	})
	t.Run("AC-49/a listing made in the digest's last minute waits for the next", func(t *testing.T) {
		fourth := f.shift(t, f.ward, f.ann, f.morning, 26)
		if _, err := f.release(t, f.ann, fourth, trade.Offer{}, at(3, 19)); err != nil {
			t.Fatal(err)
		}
		if n := f.digestDue(t, at(4, 18)); n != 0 {
			t.Errorf("DigestDue = %d, want 0", n)
		}
		f.passes(t, 2*time.Minute)
		if n := f.digestDue(t, at(5, 18)); n != 1 {
			t.Errorf("DigestDue = %d, want 1", n)
		}
	})
	t.Run("AC-49/a person who opted out gets none", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := notice.Unsubscribe(ctx, tx, f.cat.ID)
			return err
		})
		fifth := f.shift(t, f.ward, f.ann, f.morning, 27)
		if _, err := f.release(t, f.ann, fifth, trade.Offer{}, at(5, 19)); err != nil {
			t.Fatal(err)
		}
		f.passes(t, 2*time.Minute)
		if n := f.digestDue(t, at(6, 18)); n != 0 {
			t.Errorf("DigestDue = %d, want 0", n)
		}
	})
}

// AC-49: an inactive person's subscription gets no digest, and its day is
// still recorded, so the notifier does not look at it again that day.
func TestAC49AnInactivePersonGetsNoDigestAndTheDayIsRecorded(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, f.cat.ID, f.cat.HomeUnitID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		return notice.Subscribe(ctx, tx, f.cat.ID, notice.DefaultDigestAt, time.Now().Add(-time.Hour))
	})
	s := f.shift(t, f.ward, f.ann, f.morning, 10)
	if _, err := f.release(t, f.ann, s, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	f.passes(t, 2*time.Minute)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := people.SetActive(ctx, tx, f.cat.ID, false)
		return err
	})
	if n := f.digestDue(t, at(1, 18)); n != 0 {
		t.Errorf("DigestDue = %d, want 0", n)
	}
	if on := f.lastSentOn(t, f.cat); on != "2026-11-01" {
		t.Errorf("Cat's last_sent_on = %q, want 2026-11-01", on)
	}
}

// AC-49: one person's digest that fails is undone on its own: the others'
// digests stand, and the failed one's day is spent but not its window, so
// it is not retried at every tick and its listings come the next day.
func TestAC49AFailedDigestLeavesTheOthersToStand(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, p := range []people.Person{f.ann, f.cat} {
			if _, err := rbac.Assign(ctx, tx, p.ID, p.HomeUnitID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
				return err
			}
			if err := notice.Subscribe(ctx, tx, p.ID, notice.DefaultDigestAt, time.Now().Add(-time.Hour)); err != nil {
				return err
			}
		}
		return nil
	})
	// Ann can book Cat's shift, and Cat Ann's.
	anns := f.shift(t, f.ward, f.ann, f.morning, 10)
	cats := f.shift(t, f.ward5b, f.cat, f.afternoon, 12)
	for _, s := range []struct {
		holder people.Person
		shift  string
	}{{f.ann, anns}, {f.cat, cats}} {
		if _, err := f.release(t, s.holder, s.shift, trade.Offer{}, at(1, 0)); err != nil {
			t.Fatal(err)
		}
	}
	f.passes(t, 2*time.Minute)
	failure := errors.New("a broken digest")
	var n int
	var err error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		n, err = trade.DigestDueFailing(ctx, tx, at(1, 18), f.ann.ID, failure)
		return nil
	})
	if !errors.Is(err, trade.ErrNotDigested) || !errors.Is(err, failure) || n != 1 {
		t.Errorf("DigestDue = %d, %v; want Cat's digest and Ann's failure", n, err)
	}
	if named, _ := f.digests(t, f.cat); len(named) != 1 || !slices.Equal(named[0], []string{anns}) {
		t.Errorf("Cat's digests = %v, want Ann's shift", named)
	}
	if named, _ := f.digests(t, f.ann); len(named) != 0 {
		t.Errorf("Ann's digests = %v, want hers undone", named)
	}
	t.Run("AC-49/the failed day is spent, so the next round does not retry it", func(t *testing.T) {
		if on := f.lastSentOn(t, f.ann); on != "2026-11-01" {
			t.Errorf("Ann's last_sent_on = %q, want 2026-11-01", on)
		}
		if n := f.digestDue(t, at(1, 18).Add(30*time.Second)); n != 0 {
			t.Errorf("the next DigestDue the same day = %d, want 0", n)
		}
	})
	t.Run("AC-49/the failed day's listings roll into the next digest", func(t *testing.T) {
		if n := f.digestDue(t, at(2, 18)); n != 1 {
			t.Errorf("DigestDue the next day = %d, want Ann's", n)
		}
		if named, _ := f.digests(t, f.ann); len(named) != 1 || !slices.Equal(named[0], []string{cats}) {
			t.Errorf("Ann's digests = %v, want Cat's shift", named)
		}
	})
}

// AC-49: the person changes their digest time.
func TestAC49ThePersonChangesTheirDigestTime(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, c := range []struct {
			name string
			do   func() error
			want notice.Subscription
		}{
			{"AC-49/no one is opted in at first", func() error { return nil }, notice.Subscription{At: "18:00"}},
			{"AC-49/opting in", func() error { return notice.Subscribe(ctx, tx, f.cat.ID, "18:00", at(1, 0)) },
				notice.Subscription{Subscribed: true, At: "18:00"}},
			{"AC-49/changing the time", func() error { return notice.Subscribe(ctx, tx, f.cat.ID, "07:30", at(1, 0)) },
				notice.Subscription{Subscribed: true, At: "07:30"}},
			{"AC-49/opting out", func() error { _, err := notice.Unsubscribe(ctx, tx, f.cat.ID); return err },
				notice.Subscription{At: "18:00"}},
		} {
			t.Run(c.name, func(t *testing.T) {
				if err := c.do(); err != nil {
					t.Fatal(err)
				}
				if got, err := notice.GetSubscription(ctx, tx, f.cat.ID); err != nil || got != c.want {
					t.Errorf("GetSubscription = %+v, %v; want %+v", got, err, c.want)
				}
			})
		}
		for _, bad := range []string{"24:00", "7:30", "18:60", "18:00:00", ""} {
			t.Run("AC-49/refuses "+bad, func(t *testing.T) {
				if err := notice.Subscribe(ctx, tx, f.cat.ID, bad, at(1, 0)); err != notice.ErrInvalidDigestTime {
					t.Errorf("Subscribe(%q) = %v, want ErrInvalidDigestTime", bad, err)
				}
			})
		}
		return nil
	})
}

// AC-49: opting in is stamped by the database's clock, which stamps the
// listings, not the app server's: a listing made after opting in is new
// to the first digest however far the app server's clock is off.
func TestAC49OptingInIsStampedByTheDatabaseClock(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, f.cat.ID, f.cat.HomeUnitID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		// The app server's clock runs an hour ahead of the database's.
		if err := notice.Subscribe(ctx, tx, f.cat.ID, notice.DefaultDigestAt, time.Now().Add(time.Hour)); err != nil {
			return err
		}
		var stamped bool
		if err := tx.QueryRow(ctx, "SELECT opted_in_at = now() FROM digest_subscriptions WHERE person_id = $1", f.cat.ID).
			Scan(&stamped); err != nil {
			return err
		}
		if !stamped {
			t.Error("AC-49: opted_in_at is not the database's now()")
		}
		return nil
	})
	s := f.shift(t, f.ward, f.ann, f.morning, 10)
	if _, err := f.release(t, f.ann, s, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	f.passes(t, 2*time.Minute)
	if n := f.digestDue(t, at(1, 18)); n != 1 {
		t.Errorf("DigestDue = %d, want 1: Cat's", n)
	}
	if named, _ := f.digests(t, f.cat); len(named) != 1 || !slices.Equal(named[0], []string{s}) {
		t.Errorf("Cat's digests = %v, want the 10th", named)
	}
}

// AC-49: "new" is newly listed. A listing the person could not request
// when it was listed, here because its shift was beyond the digest's 42
// days, is not in a later digest once it becomes requestable: the
// digest lists what was listed since the last one, as the ticket reads.
func TestAC49ADigestListsOnlyNewlyListedNotNewlyRequestable(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, f.cat.ID, f.cat.HomeUnitID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		return notice.Subscribe(ctx, tx, f.cat.ID, notice.DefaultDigestAt, time.Time{})
	})
	far := f.shift(t, f.ward, f.ann, f.morning, 20)
	if _, err := f.release(t, f.ann, far, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	f.passes(t, 2*time.Minute)
	// On 15 September the 20th of November is beyond the 42 days.
	early := time.Date(2026, time.September, 15, 18, 0, 0, 0, bangkok)
	if n := f.digestDue(t, early); n != 0 {
		t.Fatalf("DigestDue on 15 September = %d, want 0: the 20th is too far ahead", n)
	}
	near := f.shift(t, f.ward, f.ann, f.morning, 10)
	if _, err := f.release(t, f.ann, near, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	f.passes(t, 2*time.Minute)
	if n := f.digestDue(t, at(1, 18)); n != 1 {
		t.Fatalf("DigestDue on 1 November = %d, want 1: Cat's", n)
	}
	if named, _ := f.digests(t, f.cat); len(named) != 1 || !slices.Equal(named[0], []string{near}) {
		t.Errorf("Cat's digests = %v, want only the 10th, newly listed, not the 20th, newly requestable", named)
	}
}
