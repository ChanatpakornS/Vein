package trade_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaDigestStaff gives each of ps the Staff role at home and opts them in to
// the digest at sendAt, in a transaction committed before any listing the
// test makes: the database's clock stamps the opt-in, so a listing made
// afterwards is newer than it.
func (f fixture) qaDigestStaff(t *testing.T, sendAt string, ps ...people.Person) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, p := range ps {
			if _, err := rbac.Assign(ctx, tx, p.ID, p.HomeUnitID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
				return err
			}
			if err := notice.Subscribe(ctx, tx, p.ID, sendAt, time.Now().Add(-time.Hour)); err != nil {
				return err
			}
		}
		return nil
	})
}

// AC-49 boundaries of the default time: a minute before 18:00 is too early,
// 18:00 itself is the time, and the time is the organisation's (Bangkok),
// whatever zone the clock is read in.
func TestAC49QADefaultTimeBoundaries(t *testing.T) {
	f := newFixture(t)
	f.qaDigestStaff(t, notice.DefaultDigestAt, f.cat)
	s := f.shift(t, f.ward, f.ann, f.morning, 10)
	if _, err := f.release(t, f.ann, s, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	f.passes(t, 2*time.Minute)
	t.Run("AC-49/17:59 local is before the default time", func(t *testing.T) {
		if n := f.digestDue(t, at(1, 18).Add(-time.Minute).UTC()); n != 0 {
			t.Errorf("DigestDue at 17:59 = %d, want 0", n)
		}
	})
	t.Run("AC-49/18:00 local, read in UTC, is the default time", func(t *testing.T) {
		if n := f.digestDue(t, at(1, 18).UTC()); n != 1 {
			t.Errorf("DigestDue at 18:00 Bangkok (11:00 UTC) = %d, want 1", n)
		}
		named, counts := f.digests(t, f.cat)
		if len(named) != 1 || !slices.Equal(named[0], []string{s}) || counts[0] != 1 {
			t.Errorf("Cat's digests = %v, %v; want the 10th", named, counts)
		}
	})
}

// AC-49: a person who changed their time gets the digest at that time, to
// the minute, and still only one a day when they change it again after it
// came.
func TestAC49QAChangedTimeIsHonoured(t *testing.T) {
	f := newFixture(t)
	f.qaDigestStaff(t, "07:30", f.cat)
	s := f.shift(t, f.ward, f.ann, f.morning, 10)
	if _, err := f.release(t, f.ann, s, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	f.passes(t, 2*time.Minute)
	t.Run("AC-49/07:29 is before the chosen time", func(t *testing.T) {
		if n := f.digestDue(t, at(2, 7).Add(29*time.Minute)); n != 0 {
			t.Errorf("DigestDue at 07:29 = %d, want 0", n)
		}
	})
	t.Run("AC-49/07:30 is the chosen time", func(t *testing.T) {
		if n := f.digestDue(t, at(2, 7).Add(30*time.Minute)); n != 1 {
			t.Errorf("DigestDue at 07:30 = %d, want 1", n)
		}
	})
	t.Run("AC-49/moving the time later after today's digest gives no second one today", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			return notice.Subscribe(ctx, tx, f.cat.ID, "20:00", time.Now())
		})
		more := f.shift(t, f.ward, f.ann, f.morning, 12)
		if _, err := f.release(t, f.ann, more, trade.Offer{}, at(2, 9)); err != nil {
			t.Fatal(err)
		}
		f.passes(t, 2*time.Minute)
		if n := f.digestDue(t, at(2, 20)); n != 0 {
			t.Errorf("DigestDue at 20:00 on the same day = %d, want 0", n)
		}
		if n := f.digestDue(t, at(3, 19)); n != 0 {
			t.Errorf("DigestDue at 19:00 the next day = %d, want 0: the time is now 20:00", n)
		}
		if n := f.digestDue(t, at(3, 20)); n != 1 {
			t.Errorf("DigestDue at 20:00 the next day = %d, want 1", n)
		}
		named, _ := f.digests(t, f.cat)
		if len(named) != 2 || !slices.Equal(named[1], []string{more}) {
			t.Errorf("Cat's digests = %v, want the 12th only in the second", named)
		}
	})
}

// AC-49: the digest lists vacancies as well as listings, and leaves out a
// listing the person has already requested: it is not one they can book.
func TestAC49QAVacanciesAreListedAndRequestedOnesAreNot(t *testing.T) {
	f := newFixture(t)
	f.qaDigestStaff(t, notice.DefaultDigestAt, f.cat)
	asked := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, asked, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.MakeRequest(ctx, tx, f.cat.ID, l.ID, at(1, 1))
		return err
	})
	_, vacancy, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-14", TypeID: f.morning.ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	f.passes(t, 2*time.Minute)
	if n := f.digestDue(t, at(1, 18)); n != 1 {
		t.Fatalf("DigestDue = %d, want 1", n)
	}
	named, counts := f.digests(t, f.cat)
	t.Run("AC-49/a vacancy is in the digest", func(t *testing.T) {
		if len(named) != 1 || !slices.Contains(named[0], vacancy.ID) {
			t.Errorf("Cat's digests = %v, want the vacancy %s", named, vacancy.ID)
		}
	})
	t.Run("AC-49/a listing already requested is not", func(t *testing.T) {
		if len(named) != 1 || slices.Contains(named[0], asked) || counts[0] != 1 {
			t.Errorf("Cat's digests = %v, %v; want only the vacancy", named, counts)
		}
	})
}

// AC-49 and AC-58: one organisation's round gives no digest to another's
// subscriber, records nothing of theirs, and lists none of its listings.
func TestAC49QAAnotherOrganisationIsUntouched(t *testing.T) {
	f := newFixture(t)
	f.qaDigestStaff(t, notice.DefaultDigestAt, f.cat)
	ctx := context.Background()
	other, err := org.CreateOrg(ctx, f.pool, "Other Hospital")
	if err != nil {
		t.Fatal(err)
	}
	var bob, zoe people.Person
	var foreign string
	testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "ช", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: tr.ID})
		if err != nil {
			return err
		}
		for _, p := range []struct {
			to       *people.Person
			id, name string
		}{{&bob, "N0001", "Bob"}, {&zoe, "N0002", "Zoe"}} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{StaffID: p.id, Name: p.name, TrackID: tr.ID,
				RankID: tr.Ranks[0].ID, HomeUnitID: other.RootUnitID}); err != nil {
				return err
			}
		}
		if _, err := rbac.Assign(ctx, tx, zoe.ID, other.RootUnitID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		if err := notice.Subscribe(ctx, tx, zoe.ID, notice.DefaultDigestAt, time.Now().Add(-time.Hour)); err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, other.RootUnitID, november)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: other.RootUnitID, Month: november, Loc: bangkok},
			november.Date(10), st, bob, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		foreign = added[0].ID
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		if _, err := trade.Release(ctx, tx, bob.ID, foreign, trade.Offer{}, at(1, 0)); err != nil {
			return err
		}
		// The database's clock stamps both the opt-in and the listing, the
		// same instant in this transaction: move the opt-in back an hour so
		// the listing is newer, and the listing back past the last minute.
		if _, err := tx.Exec(ctx, "UPDATE digest_subscriptions SET opted_in_at = opted_in_at - interval '1 hour'"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE listings SET created_at = created_at - interval '2 minutes'")
		return err
	})
	mine := f.shift(t, f.ward, f.ann, f.morning, 10)
	if _, err := f.release(t, f.ann, mine, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	f.passes(t, 2*time.Minute)
	if n := f.digestDue(t, at(1, 18)); n != 1 {
		t.Fatalf("DigestDue in the first organisation = %d, want 1: Cat's", n)
	}
	t.Run("AC-49/the digest lists none of another organisation's listings", func(t *testing.T) {
		named, _ := f.digests(t, f.cat)
		if len(named) != 1 || !slices.Equal(named[0], []string{mine}) {
			t.Errorf("Cat's digests = %v, want only %s, not %s", named, mine, foreign)
		}
	})
	t.Run("AC-49/another organisation's subscriber is untouched", func(t *testing.T) {
		testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
			list, _, err := notice.List(ctx, tx, zoe.ID)
			if err != nil {
				return err
			}
			if len(list) != 0 {
				t.Errorf("Zoe's notices = %+v, want none", list)
			}
			var on string
			if err := tx.QueryRow(ctx, "SELECT coalesce(to_char(last_sent_on, 'YYYY-MM-DD'), '') FROM digest_subscriptions WHERE person_id = $1",
				zoe.ID).Scan(&on); err != nil {
				return err
			}
			if on != "" {
				t.Errorf("Zoe's last_sent_on = %q, want none", on)
			}
			return nil
		})
	})
	t.Run("AC-49/the other organisation's own round gives its subscriber their digest", func(t *testing.T) {
		var n int
		testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
			var err error
			n, err = trade.DigestDue(ctx, tx, at(1, 18))
			return err
		})
		if n != 1 {
			t.Errorf("DigestDue in the other organisation = %d, want 1: Zoe's", n)
		}
	})
}
