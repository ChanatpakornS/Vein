package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-28: Preview refuses whom MakeRequest refuses before the rules run, with
// the same error, so the trade panel never offers a request that would be
// refused for any reason other than a rule (one check for both).
func TestAC28PreviewRefusesAsMakeRequestDoes(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	preview := func(personID, listingID string) error {
		var refused error
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, refused = trade.Preview(ctx, tx, personID, listingID, at(1, 0))
			return nil
		})
		return refused
	}
	both := func(t *testing.T, personID, listingID string, want error) {
		t.Helper()
		if err := preview(personID, listingID); !errors.Is(err, want) {
			t.Errorf("Preview = %v, want %v", err, want)
		}
		var refused error
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, _, refused = trade.MakeRequest(ctx, tx, personID, listingID, at(1, 0))
			return nil
		})
		if !errors.Is(refused, want) {
			t.Errorf("MakeRequest = %v, want %v", refused, want)
		}
		if !trade.RequestRefused(want) {
			t.Errorf("RequestRefused(%v) = false, want true", want)
		}
	}
	t.Run("AC-28/a person with a live request", func(t *testing.T) {
		f.requestRaw(t, l.ID, f.cat.ID)
		both(t, f.cat.ID, l.ID, trade.ErrAlreadyRequested)
	})
	t.Run("AC-28/a person rejected before", func(t *testing.T) {
		id := f.requestRaw(t, l.ID, f.dee.ID)
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE trade_requests SET state = 'rejected', reason = 'No', closed_at = now() WHERE id = $1", id)
			return err
		})
		both(t, f.dee.ID, l.ID, trade.ErrRejectedBefore)
	})
	t.Run("AC-28/a person no longer active", func(t *testing.T) {
		f.deactivate(t, f.eve)
		both(t, f.eve.ID, l.ID, trade.ErrInactive)
	})
	t.Run("AC-28/the holder", func(t *testing.T) {
		both(t, f.ann.ID, l.ID, trade.ErrOwnShift)
	})
	t.Run("AC-28/after the cutoff", func(t *testing.T) {
		late := f.shift(t, f.ward, f.ann, f.morning, 1)
		ll, err := f.release(t, f.ann, late, trade.Offer{}, at(1, 0).Add(-48*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		both(t, f.cat.ID, ll.ID, trade.ErrCutoffPassed)
	})
	t.Run("AC-30/a listing no longer open", func(t *testing.T) {
		if _, err := f.cancel(t, f.ann, l.ID); err != nil {
			t.Fatal(err)
		}
		both(t, f.pat.ID, l.ID, trade.ErrAlreadyDecided)
	})
	t.Run("AC-28/other errors are not refusals", func(t *testing.T) {
		if trade.RequestRefused(trade.ErrBlocked) || trade.RequestRefused(errors.New("boom")) {
			t.Error("RequestRefused reports a non-refusal")
		}
	})
}
