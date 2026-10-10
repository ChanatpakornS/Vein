package trade_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// release runs trade.Release in a committed transaction, unless it is
// refused, and returns the listing or the refusal.
func (f fixture) release(t *testing.T, holder people.Person, shiftID string, offer trade.Offer, now time.Time) (trade.Listing, error) {
	t.Helper()
	var l trade.Listing
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, refused = trade.Release(ctx, tx, holder.ID, shiftID, offer, now)
		return nil
	})
	return l, refused
}

// setRule commits r for the Nursing track.
func (f fixture) setRule(t *testing.T, r rules.Row) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		_, err = rules.Set(ctx, tx, tree, f.nursing.ID, r)
		return err
	})
}

// notices returns person p's notices, newest first.
func (f fixture) notices(t *testing.T, p people.Person) []notice.Notice {
	t.Helper()
	var list []notice.Notice
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		list, _, err = notice.List(ctx, tx, p.ID)
		return err
	})
	return list
}

// told reports whether p has a notice of kind about shiftID.
func (f fixture) told(t *testing.T, p people.Person, kind notice.Kind, shiftID string) bool {
	t.Helper()
	for _, n := range f.notices(t, p) {
		if n.Kind == kind && n.ShiftID == shiftID {
			return true
		}
	}
	return false
}

// actions returns the audit actions about shiftID, oldest first.
func (f fixture) actions(t *testing.T, shiftID string) []string {
	t.Helper()
	var out []string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT action FROM audit_events WHERE target_type = 'shift' AND target_id = $1
			ORDER BY occurred_at, id`, shiftID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return out
}

// AC-26 and AC-27: the holder of a published future shift releases it
// before the cutoff, with an on-top amount and a reason, and stays
// responsible for it; a shift is listed once. AC-14: only a published
// roster's shift can be traded.
func TestAC26AHolderReleasesAShift(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // 07:00 on the 10th

	l, err := f.release(t, f.ann, shift, trade.Offer{OnTop: 500, Reason: "  a family wedding  "}, at(1, 0))
	t.Run("AC-26/the listing is open, with the offer", func(t *testing.T) {
		if err != nil || l.State != trade.Open || l.Kind != trade.KindRelease || l.OnTop != 500 ||
			l.Reason != "a family wedding" || l.ListedBy != f.ann.ID || l.ShiftID != shift {
			t.Errorf("Release = %+v, %v", l, err)
		}
	})
	t.Run("AC-26/the holder stays responsible for the shift", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			s, err := roster.GetShift(ctx, tx, shift)
			if err != nil || s.HolderID != f.ann.ID || s.Traded {
				t.Errorf("shift = %+v, %v; want Ann's, not traded", s, err)
			}
			return nil
		})
		if got := f.actions(t, shift); len(got) != 1 || got[0] != "listing.released" {
			t.Errorf("audit = %v, want listing.released", got)
		}
	})
	t.Run("AC-27/the shift cannot be listed again", func(t *testing.T) {
		if _, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0)); !errors.Is(err, trade.ErrAlreadyListed) {
			t.Errorf("second Release = %v, want ErrAlreadyListed", err)
		}
	})

	other := f.shift(t, f.ward, f.ann, f.morning, 12) // 07:00 on the 12th
	december := roster.Month{Year: 2026, Month: time.December}
	var draftRoster string
	draft := func() string {
		var id string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			r, _, err := roster.Ensure(ctx, tx, f.ward.ID, december)
			if err != nil {
				return err
			}
			draftRoster = r.ID
			s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: december, Loc: bangkok},
				december.Date(1), f.morning, f.ann, "")
			if err != nil {
				return err
			}
			added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
			if err != nil {
				return err
			}
			id = added[0].ID
			return nil
		})
		return id
	}()
	for _, c := range []struct {
		name   string
		holder people.Person
		shift  string
		offer  trade.Offer
		now    time.Time
		want   error
	}{
		{"AC-26/only the holder releases", f.cat, other, trade.Offer{}, at(1, 0), trade.ErrNotHolder},
		{"AC-26/exactly the cutoff before the start is too late", f.ann, other, trade.Offer{}, at(11, 7), trade.ErrCutoffPassed},
		{"AC-26/a shift that has started is too late", f.ann, other, trade.Offer{}, at(12, 8), trade.ErrCutoffPassed},
		{"AC-14/a Draft's shift is not found", f.ann, draft, trade.Offer{}, at(1, 0), db.ErrNotFound},
		{"AC-26/an unknown shift is not found", f.ann, "not-a-uuid", trade.Offer{}, at(1, 0), db.ErrNotFound},
		{"AC-26/an on-top amount above the bound", f.ann, other, trade.Offer{OnTop: trade.MaxOnTop + 1}, at(1, 0), trade.ErrInvalidOnTop},
		{"AC-26/a negative on-top amount", f.ann, other, trade.Offer{OnTop: -1}, at(1, 0), trade.ErrInvalidOnTop},
		{"AC-26/a reason too long", f.ann, other, trade.Offer{Reason: strings.Repeat("ก", trade.MaxReason+1)}, at(1, 0),
			trade.ErrInvalidReason},
		{"AC-26/a reason that is not valid UTF-8", f.ann, other, trade.Offer{Reason: "\xff"}, at(1, 0), trade.ErrInvalidReason},
		{"AC-26/a reason holding a NUL", f.ann, other, trade.Offer{Reason: "a\x00b"}, at(1, 0), trade.ErrInvalidReason},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := f.release(t, c.holder, c.shift, c.offer, c.now); !errors.Is(err, c.want) {
				t.Errorf("Release = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-14/once its roster is published, the shift can be released", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, _, err := roster.Publish(ctx, tx, draftRoster)
			return err
		})
		if l, err := f.release(t, f.ann, draft, trade.Offer{}, at(1, 0)); err != nil || l.State != trade.Open {
			t.Errorf("Release = %+v, %v; want an open listing", l, err)
		}
	})
	t.Run("AC-26/a minute more than the cutoff is in time", func(t *testing.T) {
		if _, err := f.release(t, f.ann, other, trade.Offer{OnTop: trade.MaxOnTop, Reason: strings.Repeat("ก", trade.MaxReason)},
			at(11, 7).Add(-time.Minute)); err != nil {
			t.Errorf("Release = %v, want a listing", err)
		}
	})

	third := f.shift(t, f.ward, f.ann, f.morning, 14)
	f.setRule(t, rules.Row{UnitID: f.ward.ID, Rule: rules.OnTop, Setting: rules.Setting{On: false}})
	f.setRule(t, rules.Row{UnitID: f.ward.ID, Rule: rules.Reason, Setting: rules.Setting{On: true}})
	for _, c := range []struct {
		name  string
		offer trade.Offer
		want  error
	}{
		{"AC-26/no on-top amount where the field is off", trade.Offer{OnTop: 1, Reason: "sick"}, trade.ErrOnTopOff},
		{"AC-26/a reason where one is required", trade.Offer{}, trade.ErrReasonRequired},
		{"AC-26/blank is no reason", trade.Offer{Reason: "   "}, trade.ErrReasonRequired},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := f.release(t, f.ann, third, c.offer, at(1, 0)); !errors.Is(err, c.want) {
				t.Errorf("Release = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-26/a refusal leaves the transaction usable", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := trade.Release(ctx, tx, f.ann.ID, shift, trade.Offer{Reason: "sick"}, at(1, 0)); !errors.Is(err, trade.ErrAlreadyListed) {
				t.Errorf("Release = %v, want ErrAlreadyListed", err)
			}
			var one int
			if err := tx.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
				t.Errorf("transaction unusable after a refusal: %v", err)
			}
			return nil
		})
	})
	t.Run("AC-26/with a reason and no on-top amount, it is listed", func(t *testing.T) {
		if _, err := f.release(t, f.ann, third, trade.Offer{Reason: "sick"}, at(1, 0)); err != nil {
			t.Errorf("Release = %v", err)
		}
	})
	t.Run("AC-54/a holder who is not active cannot release", func(t *testing.T) {
		fourth := f.shift(t, f.ward, f.ann, f.morning, 16)
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := people.SetActive(ctx, tx, f.ann.ID, false)
			return err
		})
		if _, err := f.release(t, f.ann, fourth, trade.Offer{Reason: "sick"}, at(1, 0)); !errors.Is(err, trade.ErrInactive) {
			t.Errorf("Release = %v, want ErrInactive", err)
		}
	})
}

// requestRaw commits personID's active request for listingID straight into
// the table and returns its ID.
func (f fixture) requestRaw(t *testing.T, listingID, personID string) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2) RETURNING id::text`,
			listingID, personID).Scan(&id)
	})
	return id
}

// cancel runs trade.Cancel in a committed transaction and returns its
// answer.
func (f fixture) cancel(t *testing.T, holder people.Person, listingID string) (trade.Listing, error) {
	t.Helper()
	var l trade.Listing
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, refused = trade.Cancel(ctx, tx, holder.ID, listingID, at(2, 0))
		return nil
	})
	return l, refused
}

// AC-30: the holder cancels an open or pending listing; its requests are
// declined and everyone involved is told.
func TestAC30AHolderCancelsAListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	f.requestRaw(t, l.ID, f.cat.ID)
	f.requestRaw(t, l.ID, f.dee.ID)

	t.Run("AC-30/only the holder cancels", func(t *testing.T) {
		if _, err := f.cancel(t, f.cat, l.ID); !errors.Is(err, trade.ErrNotHolder) {
			t.Errorf("Cancel = %v, want ErrNotHolder", err)
		}
	})
	t.Run("AC-30/an open listing is cancelled and its requests declined", func(t *testing.T) {
		got, err := f.cancel(t, f.ann, l.ID)
		if err != nil || got.State != trade.Cancelled || !got.ClosedAt.Equal(at(2, 0)) {
			t.Fatalf("Cancel = %+v, %v; want cancelled", got, err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			rs, err := trade.Requests(ctx, tx, l.ID)
			if len(rs) != 2 {
				t.Errorf("requests = %+v, want two", rs)
			}
			for _, r := range rs {
				if r.State != trade.RequestDeclined || r.Reason != "listing_cancelled" || !r.ClosedAt.Equal(at(2, 0)) {
					t.Errorf("request = %+v, want declined, listing_cancelled", r)
				}
			}
			return err
		})
	})
	t.Run("AC-30/everyone involved is told, but not the holder who cancelled", func(t *testing.T) {
		for _, p := range []people.Person{f.cat, f.dee} {
			if !f.told(t, p, notice.KindTradeCancelled, shift) {
				t.Errorf("%s was not told", p.Name)
			}
		}
		if len(f.notices(t, f.ann)) != 0 || len(f.notices(t, f.pat)) != 0 {
			t.Errorf("Ann or Pat was told of an open listing's cancelling")
		}
		if got := f.actions(t, shift); len(got) != 2 || got[1] != "listing.cancelled" {
			t.Errorf("audit = %v, want listing.cancelled last", got)
		}
	})
	t.Run("AC-52/a cancelled listing cannot be cancelled again", func(t *testing.T) {
		if _, err := f.cancel(t, f.ann, l.ID); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Cancel = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-27/once cancelled, the shift may be released again", func(t *testing.T) {
		if again, err := f.release(t, f.ann, shift, trade.Offer{}, at(2, 0)); err != nil || again.State != trade.Open {
			t.Errorf("Release = %+v, %v; want an open listing", again, err)
		}
	})
	t.Run("AC-30/a pending listing's approvers are told too", func(t *testing.T) {
		second := f.shift(t, f.ward, f.ann, f.morning, 12)
		pending := f.tradeRaw(t, second, f.cat.ID, trade.KindRelease, trade.Pending)
		got, err := f.cancel(t, f.ann, pending)
		if err != nil || got.State != trade.Cancelled || got.PickedRequestID != "" {
			t.Fatalf("Cancel = %+v, %v", got, err)
		}
		if !f.told(t, f.pat, notice.KindTradeCancelled, second) || !f.told(t, f.cat, notice.KindTradeCancelled, second) {
			t.Errorf("Pat and Cat should be told the pending listing was cancelled")
		}
		if f.told(t, f.ann, notice.KindTradeCancelled, second) {
			t.Errorf("Ann, who cancelled, was told")
		}
	})
	t.Run("AC-30/an unknown listing is not found", func(t *testing.T) {
		for _, id := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
			if _, err := f.cancel(t, f.ann, id); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Cancel(%q) = %v, want not found", id, err)
			}
		}
	})
	t.Run("AC-58/another organisation's listing is not found", func(t *testing.T) {
		other, err := org.CreateOrg(context.Background(), f.pool, "Other")
		if err != nil {
			t.Fatal(err)
		}
		testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
			if _, err := trade.Cancel(context.Background(), tx, f.ann.ID, l.ID, at(2, 0)); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Cancel = %v, want not found", err)
			}
			return nil
		})
	})
}

// AC-26: a shift's toggles are its track's, resolved at its unit.
func TestAC26TogglesForAShift(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	toggles := func() trade.Toggles {
		var got trade.Toggles
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			s, err := roster.GetShift(ctx, tx, shift)
			if err != nil {
				return err
			}
			got, err = trade.TogglesFor(ctx, tx, tree, s)
			return err
		})
		return got
	}
	before := toggles()
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.OnTop, Setting: rules.Setting{On: !before.OnTop}})
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Reason, Setting: rules.Setting{On: !before.ReasonRequired}})
	t.Run("AC-26/a parent unit's toggles reach the shift's unit", func(t *testing.T) {
		if got := toggles(); got.OnTop == before.OnTop || got.ReasonRequired == before.ReasonRequired {
			t.Errorf("TogglesFor = %+v, want both flipped from %+v", got, before)
		}
	})
}

// AC-52: when an approval has moved the shift on, the old holder's cancel
// is the second action and is told it was already decided, not that they
// are not the holder.
func TestAC52CancelAfterAnApprovalIsAlreadyDecided(t *testing.T) {
	f := newFixture(t)
	approved := f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 10), f.cat.ID, trade.KindRelease, trade.Approved)
	t.Run("AC-52/the old holder cancelling an approved listing is told it is already decided", func(t *testing.T) {
		if _, err := f.cancel(t, f.ann, approved); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Cancel by Ann = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-30/a non-holder still cannot cancel an open listing", func(t *testing.T) {
		l, err := f.release(t, f.ann, f.shift(t, f.ward, f.ann, f.morning, 12), trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.cancel(t, f.cat, l.ID); !errors.Is(err, trade.ErrNotHolder) {
			t.Errorf("Cancel by Cat = %v, want ErrNotHolder", err)
		}
	})
}
