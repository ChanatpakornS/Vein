package trade_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-26 (D20): Release locks the shift it lists, so a change of holder
// committed meanwhile is seen, and the old holder is refused.
func TestAC26ReleaseWaitsForAChangeOfHolder(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	admin := testdb.Admin(t)
	ctx := context.Background()

	reassign := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := reassign.Exec(ctx, "UPDATE shifts SET holder_id = $2 WHERE id = $1", shift, f.cat.ID); err != nil {
		t.Fatal(err)
	}
	release := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	releasePID := testdb.BackendPID(t, release)
	done := make(chan error, 1)
	go func() {
		_, err := trade.Release(ctx, release, f.ann.ID, shift, trade.Offer{}, at(1, 0))
		done <- err
	}()
	testdb.WaitUntilWaitingOn(t, admin, releasePID, testdb.BackendPID(t, reassign), done)
	if err := reassign.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-26/a release waits for a change of holder, then refuses the old holder", func(t *testing.T) {
		if err := <-done; !errors.Is(err, trade.ErrNotHolder) {
			t.Errorf("Release = %v, want ErrNotHolder", err)
		}
	})
	_ = release.Rollback(ctx)
	t.Run("AC-26/no listing is left on the shift", func(t *testing.T) {
		if l, ok := f.qaActive(t, shift); ok {
			t.Errorf("ActiveFor = %+v, want none", l)
		}
	})
}

// AC-26: a vacant shift has no holder, so an empty holder ID is not its
// holder.
func TestAC26AnEmptyHolderIsNotTheHolderOfAVacancy(t *testing.T) {
	f := newFixture(t)
	vacancy := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacancy)
		return err
	})
	t.Run("AC-26/an empty holder ID cannot release a vacancy", func(t *testing.T) {
		if _, err := f.release(t, people.Person{}, vacancy, trade.Offer{}, at(1, 0)); !errors.Is(err, trade.ErrNotHolder) {
			t.Errorf("Release = %v, want ErrNotHolder", err)
		}
	})
	t.Run("AC-30/an empty holder ID cannot cancel a vacancy's listing", func(t *testing.T) {
		var listing string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'vacancy', $2) RETURNING id::text`,
				vacancy, f.pat.ID).Scan(&listing)
		})
		if _, err := f.cancel(t, people.Person{}, listing); !errors.Is(err, trade.ErrNotHolder) {
			t.Errorf("Cancel = %v, want ErrNotHolder", err)
		}
	})
}

// AC-52: closing a listing whose state moved since it was read answers
// ErrAlreadyDecided and changes nothing.
func TestAC52ClosingAStaleListingChangesNothing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	approved := f.tradeRaw(t, shift, f.cat.ID, trade.KindRelease, trade.Approved)
	before := f.actions(t, shift)

	t.Run("AC-52/a listing read as pending but since approved is not cancelled", func(t *testing.T) {
		var got error
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, err := trade.Get(ctx, tx, approved)
			if err != nil {
				return err
			}
			s, err := roster.GetShift(ctx, tx, l.ShiftID)
			if err != nil {
				return err
			}
			l.State = trade.Pending // as read before the approval committed
			_, got = trade.CloseListing(ctx, tx, audit.Person(f.ann.ID), l, s, trade.EventCancel, "listing_cancelled", at(2, 0))
			return nil
		})
		if !errors.Is(got, trade.ErrAlreadyDecided) {
			t.Fatalf("closeListing = %v, want ErrAlreadyDecided", got)
		}
	})
	t.Run("AC-52/the listing stays approved, its pick and request untouched", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, err := trade.Get(ctx, tx, approved)
			if err != nil || l.State != trade.Approved || l.PickedRequestID == "" {
				t.Errorf("listing = %+v, %v; want approved with its pick", l, err)
			}
			rs, err := trade.Requests(ctx, tx, approved)
			if err != nil || len(rs) != 1 || rs[0].State != trade.RequestApproved {
				t.Errorf("requests = %+v, %v; want one approved", rs, err)
			}
			return nil
		})
		if f.told(t, f.cat, notice.KindTradeCancelled, shift) {
			t.Errorf("Cat was told of a cancel that did not happen")
		}
		if got := f.actions(t, shift); len(got) != len(before) {
			t.Errorf("audit = %v, want unchanged %v", got, before)
		}
	})
}

// AC-30: the listing.cancelled audit row says why the listing was
// cancelled.
func TestAC30TheCancelledAuditRowHasItsReason(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.cancel(t, f.ann, l.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-30/listing.cancelled records the reason listing_cancelled", func(t *testing.T) {
		var raw []byte
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT after FROM audit_events
				WHERE target_type = 'shift' AND target_id = $1 AND action = 'listing.cancelled'`, shift).Scan(&raw)
		})
		var after map[string]string
		if err := json.Unmarshal(raw, &after); err != nil {
			t.Fatal(err)
		}
		if after["reason"] != "listing_cancelled" || after["state"] != "cancelled" || after["listingId"] != l.ID {
			t.Errorf("after = %v, want reason listing_cancelled", after)
		}
	})
}
