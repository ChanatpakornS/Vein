package trade_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// openFor returns trade.OpenFor for p over November, at the start of it.
func (f fixture) openFor(t *testing.T, p people.Person) []trade.Offered {
	t.Helper()
	var out []trade.Offered
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = trade.OpenFor(ctx, tx, p.ID, "2026-11-01", "2026-11-30", at(1, 0))
		return err
	})
	return out
}

// preview returns trade.Preview for p and listingID at the start of
// November.
func (f fixture) preview(t *testing.T, p people.Person, listingID string) (rules.Report, error) {
	t.Helper()
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		report, refused = trade.Preview(ctx, tx, p.ID, listingID, at(1, 0))
		return nil
	})
	return report, refused
}

// mineOf returns trade.MineOf for p.
func (f fixture) mineOf(t *testing.T, p people.Person) trade.Mine {
	t.Helper()
	var out trade.Mine
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = trade.MineOf(ctx, tx, p.ID)
		return err
	})
	return out
}

// AC-25: for someone who may not trade, Open for me lists the same
// listings without checking them: no results, none requestable.
func TestAC25OpenUncheckedListsWithoutResults(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var got []trade.Offered
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		got, err = trade.OpenUnchecked(ctx, tx, f.cat.ID, "2026-11-01", "2026-11-30", at(1, 0))
		return err
	})
	if len(got) != 1 || got[0].Listing.ID != l.ID || got[0].Shift.HolderName != "Ann" {
		t.Fatalf("OpenUnchecked(Cat) = %+v, want Ann's release", got)
	}
	if got[0].Checked || len(got[0].Report.Results) != 0 || got[0].CanRequest() {
		t.Errorf("OpenUnchecked(Cat)[0] = %+v, want unchecked, no results, not requestable", got[0])
	}
	if checked := f.openFor(t, f.cat); len(checked) != 1 || !checked[0].Checked || len(checked[0].Report.Results) == 0 {
		t.Errorf("OpenFor(Cat) = %+v, want it checked, with results", checked)
	}
}

// AC-20 and AC-25: Open for me lists the open listings within a person's
// boundary, eligible or not, each with their results; never their own,
// nor one beyond their boundary.
func TestAC20AC25OpenForMe(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{OnTop: 0, Reason: "Family"}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	senior, _, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: f.morning.ID,
		MinRankID: f.nursing.Ranks[1].ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-20/Cat sees both, the release requestable", func(t *testing.T) {
		got := f.openFor(t, f.cat)
		if len(got) != 2 || got[0].Listing.ID != l.ID || got[1].Listing.ID != senior.ID {
			t.Fatalf("OpenFor(Cat) = %+v, want Ann's release, then the vacancy", got)
		}
		if got[0].Report.Outcome() != rules.Pass || !got[0].CanRequest() || got[0].Shift.HolderName != "Ann" ||
			got[0].Requested || got[0].Refused != nil {
			t.Errorf("release = %+v, want pass and requestable", got[0])
		}
	})
	t.Run("AC-25/the Senior RN vacancy is shown, not requestable, with the failing rank check", func(t *testing.T) {
		got := f.openFor(t, f.cat)[1]
		failed := false
		for _, r := range got.Report.Results {
			if r.Rule == rules.Eligibility && !r.Passed && r.Detail == "rank" {
				failed = true
			}
		}
		if got.CanRequest() || !failed {
			t.Errorf("vacancy = %+v, want a failing rank check and not requestable", got)
		}
	})
	t.Run("AC-25/a listing beyond Eve's boundary is not shown, nor Ann's own to Ann", func(t *testing.T) {
		if got := f.openFor(t, f.eve); len(got) != 0 {
			t.Errorf("OpenFor(Eve) = %+v, want none", got)
		}
		got := f.openFor(t, f.ann)
		if len(got) != 1 || got[0].Listing.ID != senior.ID {
			t.Errorf("OpenFor(Ann) = %+v, want only the vacancy", got)
		}
	})
	t.Run("AC-28/once Cat requests it, she cannot request it again", func(t *testing.T) {
		if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
			t.Fatal(err)
		}
		got := f.openFor(t, f.cat)[0]
		if !got.Requested || got.CanRequest() || !errors.Is(got.Refused, trade.ErrAlreadyRequested) {
			t.Errorf("release = %+v, want requested", got)
		}
	})
	t.Run("AC-20/Open for me refuses as Preview does, listing by listing", func(t *testing.T) {
		for _, p := range []people.Person{f.cat, f.dee, f.ann} {
			for _, o := range f.openFor(t, p) {
				_, refused := f.preview(t, p, o.Listing.ID)
				if !trade.RequestRefused(refused) {
					refused = nil
				}
				if !errors.Is(o.Refused, refused) || (refused == nil) != (o.Refused == nil) {
					t.Errorf("%s, listing %s: OpenFor refused %v, Preview %v", p.Name, o.Listing.ID, o.Refused, refused)
				}
			}
		}
	})
	t.Run("AC-19/a range longer than six weeks, or a malformed date, is refused", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := trade.OpenFor(ctx, tx, f.cat.ID, "2026-11-01", "2026-12-31", at(1, 0)); !errors.Is(err, roster.ErrInvalidRange) {
				t.Errorf("OpenFor(two months) = %v, want ErrInvalidRange", err)
			}
			if _, err := trade.OpenFor(ctx, tx, f.cat.ID, "2026-11-30", "2026-11-01", at(1, 0)); !errors.Is(err, roster.ErrInvalidRange) {
				t.Errorf("OpenFor(backwards) = %v, want ErrInvalidRange", err)
			}
			if _, err := trade.OpenFor(ctx, tx, f.cat.ID, "2026-11", "2026-11-30", at(1, 0)); !errors.Is(err, roster.ErrInvalidDate) {
				t.Errorf("OpenFor(malformed) = %v, want ErrInvalidDate", err)
			}
			return nil
		})
	})
	t.Run("AC-20/a range without the listing's date has none", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.OpenFor(ctx, tx, f.dee.ID, "2026-11-11", "2026-11-19", at(1, 0))
			if err != nil || len(got) != 0 {
				t.Errorf("OpenFor(11th to 19th) = %+v, %v, want none", got, err)
			}
			return nil
		})
	})
}

// D15: Open for me leaves out a pending listing, another track's, and one
// a person was rejected for is shown, refused.
func TestAC20OpenForMeLeavesOutPendingAndOtherTracks(t *testing.T) {
	f := newFixture(t)
	pending := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.picked(t, f.ann, pending, f.cat)
	rejected := f.shift(t, f.ward, f.ann, f.morning, 12)
	l, requests := f.picked(t, f.ann, rejected, f.dee)
	if _, err := f.reject(t, f.pat, l.ID, requests[0].ID, "No"); err != nil {
		t.Fatal(err)
	}
	var medic people.Person
	var round shifttype.Type
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		medics, err := track.Create(ctx, tx, "Medics", []string{"Medic"})
		if err != nil {
			return err
		}
		round, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ม", Label: "ม", Start: 9 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: medics.ID})
		if err != nil {
			return err
		}
		medic, err = people.Create(ctx, tx, people.NewPerson{StaffID: "M0001", Name: "Max", TrackID: medics.ID,
			RankID: medics.Ranks[0].ID, HomeUnitID: f.ward.ID})
		if err != nil {
			return err
		}
		return nil
	})
	other := f.shift(t, f.ward, medic, round, 14)
	if _, err := f.release(t, medic, other, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-20/Cat sees neither the pending listing nor the Medics' shift", func(t *testing.T) {
		got := f.openFor(t, f.cat)
		if len(got) != 1 || got[0].Listing.ID != l.ID {
			t.Errorf("OpenFor(Cat) = %+v, want only the reopened listing", got)
		}
	})
	t.Run("AC-39/Dee, rejected, sees the listing she may not request", func(t *testing.T) {
		got := f.openFor(t, f.dee)
		if len(got) != 1 || got[0].Listing.ID != l.ID || got[0].CanRequest() || got[0].Requested ||
			!errors.Is(got[0].Refused, trade.ErrRejectedBefore) {
			t.Errorf("OpenFor(Dee) = %+v, want the listing, rejected before", got)
		}
	})
	t.Run("AC-20/Max sees no Nursing listing", func(t *testing.T) {
		if got := f.openFor(t, medic); len(got) != 0 {
			t.Errorf("OpenFor(Max) = %+v, want none", got)
		}
	})
}

// AC-18: a person's trades in progress are their active listings, each
// with its live requests counted, and their live requests.
func TestAC18MineOf(t *testing.T) {
	f := newFixture(t)
	first := f.shift(t, f.ward, f.ann, f.morning, 12)
	second := f.shift(t, f.ward, f.ann, f.morning, 10)
	l1, err := f.release(t, f.ann, first, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	l2, err := f.release(t, f.ann, second, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cats, _, err := f.ask(t, f.cat, l1.ID)
	if err != nil {
		t.Fatal(err)
	}
	dees, _, err := f.ask(t, f.dee, l1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.withdraw(t, f.dee, dees.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-18/Ann's listings, soonest first, each with its live requests", func(t *testing.T) {
		got := f.mineOf(t, f.ann)
		if len(got.Listings) != 2 || got.Listings[0].Listing.ID != l2.ID || got.Listings[0].Requests != 0 ||
			got.Listings[1].Listing.ID != l1.ID || got.Listings[1].Requests != 1 || got.Listings[1].Shift.ID != first ||
			len(got.Requests) != 0 {
			t.Errorf("MineOf(Ann) = %+v, want the 10th with none, then the 12th with Cat's", got)
		}
	})
	t.Run("AC-18/Cat's live request, with its listing and shift; Dee's withdrawn one is gone", func(t *testing.T) {
		got := f.mineOf(t, f.cat)
		if len(got.Listings) != 0 || len(got.Requests) != 1 || got.Requests[0].Request.ID != cats.ID ||
			got.Requests[0].Listing.ID != l1.ID || got.Requests[0].Shift.HolderName != "Ann" {
			t.Errorf("MineOf(Cat) = %+v, want her request", got)
		}
		if got := f.mineOf(t, f.dee); len(got.Listings)+len(got.Requests) != 0 {
			t.Errorf("MineOf(Dee) = %+v, want none", got)
		}
	})
	t.Run("AC-18/a cancelled listing leaves both", func(t *testing.T) {
		if _, err := f.cancel(t, f.ann, l1.ID); err != nil {
			t.Fatal(err)
		}
		if got := f.mineOf(t, f.ann); len(got.Listings) != 1 || got.Listings[0].Listing.ID != l2.ID {
			t.Errorf("MineOf(Ann) = %+v, want only the 10th", got)
		}
		if got := f.mineOf(t, f.cat); len(got.Requests) != 0 {
			t.Errorf("MineOf(Cat) = %+v, want none", got)
		}
	})
}

// AC-20, AC-21: the listing views read each shift's active listing at
// once.
func TestAC20ActiveForShifts(t *testing.T) {
	f := newFixture(t)
	listed := f.shift(t, f.ward, f.ann, f.morning, 10)
	plain := f.shift(t, f.ward, f.ann, f.morning, 12)
	l, err := f.release(t, f.ann, listed, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		got, err := trade.ActiveForShifts(ctx, tx, []string{listed, plain})
		if err != nil {
			return err
		}
		if len(got) != 1 || got[listed].ID != l.ID {
			t.Errorf("ActiveForShifts = %+v, want only the listed shift's", got)
		}
		if _, err := trade.ActiveForShifts(ctx, tx, []string{"nope"}); err == nil {
			t.Errorf("ActiveForShifts(malformed) = nil, want an error")
		}
		return nil
	})
}

// AC-59: a member of a 50-person unit opens Open for me for a month, with
// rule results, in under a second.
func TestAC59OpenForMeForAMonthTakesUnderASecond(t *testing.T) {
	f := newFixture(t)
	var staff []people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, november)
		if err != nil {
			return err
		}
		var shifts []roster.NewShift
		for i := 0; i < 50; i++ {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("U%04d", i), Name: fmt.Sprintf("Nurse %02d", i),
				TrackID: f.nursing.ID, RankID: f.nursing.Ranks[0].ID, HomeUnitID: f.ward.ID})
			if err != nil {
				return err
			}
			staff = append(staff, p)
			// Twenty shifts each: mornings, afternoons and nights in turn,
			// every day but every third.
			for day := 1; day <= 30; day++ {
				if (day+i)%3 == 0 {
					continue
				}
				st := []shifttype.Type{f.morning, f.afternoon, f.night}[(day+i)%3]
				s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: november, Loc: bangkok},
					november.Date(day), st, p, "")
				if err != nil {
					return err
				}
				shifts = append(shifts, s)
			}
		}
		added, err := roster.Add(ctx, tx, r, shifts)
		if err != nil {
			return err
		}
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		// Every tenth shift of the month is released: a busy month.
		for i := 0; i < len(added); i += 10 {
			if _, err := tx.Exec(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2)",
				added[i].ID, added[i].HolderID); err != nil {
				return err
			}
		}
		return nil
	})
	var offered []trade.Offered
	var took time.Duration
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		start := time.Now()
		var err error
		offered, err = trade.OpenFor(ctx, tx, staff[0].ID, "2026-11-01", "2026-11-30", at(1, 0))
		took = time.Since(start)
		return err
	})
	if len(offered) < 90 {
		t.Fatalf("AC-59: Open for me = %d listings, want about a hundred", len(offered))
	}
	if took >= time.Second {
		t.Errorf("AC-59: Open for me for a month took %v, want under 1s", took)
	}
	t.Logf("AC-59: %d listings with rule results in %v", len(offered), took)
}
