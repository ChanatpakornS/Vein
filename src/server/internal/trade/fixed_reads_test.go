package trade_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-74: the holder's review of a listing's requests runs the same number
// of statements for two requesters as for eight, and names each requester.
func TestAC74ReviewReadsTheRequestersInAFixedNumberOfStatements(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	review := func() (int, []trade.Reviewed) {
		n := 0
		var reviewed []trade.Reviewed
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			reviewed, err = trade.Review(ctx, countingTx{Tx: tx, reads: &n}, l.ID, at(1, 0))
			return err
		})
		return n, reviewed
	}
	askers := append([]people.Person{f.cat, f.dee}, f.staffOf(t, f.ward5b, "R", 6)...)
	for _, p := range askers[:2] {
		if _, _, err := f.ask(t, p, l.ID); err != nil {
			t.Fatalf("%s asks: %v", p.Name, err)
		}
	}
	two, reviewed := review()
	if len(reviewed) != 2 {
		t.Fatalf("Review = %d requests, want 2", len(reviewed))
	}
	for _, p := range askers[2:] {
		if _, _, err := f.ask(t, p, l.ID); err != nil {
			t.Fatalf("%s asks: %v", p.Name, err)
		}
	}
	eight, reviewed := review()
	t.Run("AC-74/eight requesters cost the statements two do", func(t *testing.T) {
		if len(reviewed) != len(askers) || eight != two {
			t.Errorf("Review: %d requests in %d statements, 2 in %d; want the same number", len(reviewed), eight, two)
		}
	})
	t.Run("AC-74/each request comes with its requester", func(t *testing.T) {
		for i, x := range reviewed {
			if x.Requester.ID != x.Request.RequesterID || x.Requester.Name != askers[i].Name {
				t.Errorf("request %d: requester %+v, want %s", i+1, x.Requester, askers[i].Name)
			}
		}
	})
}

// AC-59: Open for me runs the same number of statements for three
// open shifts of three holders as for twelve of twelve: the shifts, their
// holders and the holders' trades are read at once.
func TestAC59OpenForMeReadsInAFixedNumberOfStatements(t *testing.T) {
	f := newFixture(t)
	holders := f.staffOf(t, f.ward, "H", 12)
	var shifts []string
	for i, p := range holders {
		shifts = append(shifts, f.shift(t, f.ward, p, f.morning, 10+i))
	}
	reads := func() (int, int) {
		n := 0
		var offered []trade.Offered
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			offered, err = trade.OpenFor(ctx, countingTx{Tx: tx, reads: &n}, f.cat.ID, "2026-11-01", "2026-11-30", at(1, 0))
			return err
		})
		return n, len(offered)
	}
	for i := range 3 {
		if _, err := f.release(t, holders[i], shifts[i], trade.Offer{}, at(1, 0)); err != nil {
			t.Fatal(err)
		}
	}
	few, listed := reads()
	if listed != 3 {
		t.Fatalf("Open for me = %d shifts, want 3", listed)
	}
	for i := 3; i < len(holders); i++ {
		if _, err := f.release(t, holders[i], shifts[i], trade.Offer{}, at(1, 0)); err != nil {
			t.Fatal(err)
		}
	}
	many, listed := reads()
	t.Run("AC-59/twelve open shifts cost the statements three do", func(t *testing.T) {
		if listed != len(holders) || many != few {
			t.Errorf("Open for me: %d shifts in %d statements, 3 in %d; want the same number", listed, many, few)
		}
	})
}
