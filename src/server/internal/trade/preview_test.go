package trade_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-25 and AC-28: a person sees their own results for a listing before
// they request it, and the preview writes nothing.
func TestAC28PreviewShowsAPersonsResultsBeforeTheyRequest(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	preview := func(personID, listingID string) (rules.Report, error) {
		var report rules.Report
		var refused error
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			report, refused = trade.Preview(ctx, tx, personID, listingID, at(1, 0))
			return nil
		})
		return report, refused
	}
	t.Run("AC-28/Cat, inside Surgery, passes", func(t *testing.T) {
		report, err := preview(f.cat.ID, l.ID)
		if err != nil || report.Outcome() != rules.Pass || len(report.Results) == 0 {
			t.Errorf("Preview = %+v, %v; want pass with results", report, err)
		}
	})
	t.Run("AC-25/Eve, beyond Medicine's boundary, sees the eligibility failure", func(t *testing.T) {
		report, err := preview(f.eve.ID, l.ID)
		if err != nil || report.CanRequest() {
			t.Errorf("Preview = %+v, %v; want an eligibility block", report, err)
		}
	})
	t.Run("AC-28/the preview writes no request", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			requests, err := trade.Requests(ctx, tx, l.ID)
			if err == nil && len(requests) != 0 {
				t.Errorf("requests = %+v, want none", requests)
			}
			return err
		})
	})
	t.Run("AC-28/the holder has no preview", func(t *testing.T) {
		if _, err := preview(f.ann.ID, l.ID); !errors.Is(err, trade.ErrOwnShift) {
			t.Errorf("Preview = %v, want ErrOwnShift", err)
		}
	})
	t.Run("AC-28/an unknown listing is not found", func(t *testing.T) {
		if _, err := preview(f.cat.ID, "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Preview = %v, want db.ErrNotFound", err)
		}
	})
}
