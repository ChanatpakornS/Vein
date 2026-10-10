package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// post runs trade.PostVacancy in a committed transaction.
func (f fixture) post(t *testing.T, poster people.Person, v trade.Vacancy, now time.Time) (trade.Listing, roster.Shift, error) {
	t.Helper()
	var l trade.Listing
	var s roster.Shift
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, s, refused = trade.PostVacancy(ctx, tx, poster.ID, v, now)
		return nil
	})
	return l, s, refused
}

// AC-32: an approver posts an unassigned shift, with unit, date, type and
// minimum rank, which defaults to the track's lowest; it is listed OPEN.
func TestAC32AnApproverPostsAVacancy(t *testing.T) {
	f := newFixture(t)
	f.shift(t, f.ward, f.ann, f.morning, 10) // Ward 5A's November roster is published
	var medicineOnly shifttype.Type
	var physicians track.Track
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		if medicineOnly, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "M", Label: "M", Start: 9 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.nursing.ID, UnitID: f.medicine.ID}); err != nil {
			return err
		}
		if physicians, err = track.Create(ctx, tx, "Physicians", []string{"Intern"}); err != nil {
			return err
		}
		// Ward 5B has a Draft roster for November.
		_, _, err = roster.Ensure(ctx, tx, f.ward5b.ID, november)
		return err
	})
	t.Run("AC-32/the vacancy is listed open, at the lowest rank", func(t *testing.T) {
		l, s, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: f.morning.ID}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		if l.Kind != trade.KindVacancy || l.State != trade.Open || l.ListedBy != f.pat.ID || l.ShiftID != s.ID {
			t.Errorf("listing = %+v", l)
		}
		if s.HolderID != "" || s.TrackID != f.nursing.ID || s.MinRankID != f.nursing.Ranks[0].ID || !s.StartsAt.Equal(at(20, 7)) ||
			!s.EndsAt.Equal(at(20, 15)) || s.UnitID != f.ward.ID {
			t.Errorf("shift = %+v, want an RN vacancy at 07:00 on the 20th", s)
		}
		if acts := f.actions(t, s.ID); len(acts) != 1 || acts[0] != "vacancy.posted" {
			t.Errorf("audit = %v, want vacancy.posted", acts)
		}
	})
	t.Run("AC-32/a minimum rank may be chosen", func(t *testing.T) {
		_, s, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-21", TypeID: f.morning.ID,
			MinRankID: f.nursing.Ranks[1].ID}, at(1, 0))
		if err != nil || s.MinRankID != f.nursing.Ranks[1].ID {
			t.Errorf("PostVacancy = %+v, %v; want Senior RN", s, err)
		}
	})
	t.Run("AC-32/a posted vacancy can be requested", func(t *testing.T) {
		l, _, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-22", TypeID: f.morning.ID}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
			t.Errorf("Cat asks for the vacancy: %v", err)
		}
	})
	for _, c := range []struct {
		name string
		v    trade.Vacancy
		now  time.Time
		want error
	}{
		{"AC-32/a unit with no roster for the month", trade.Vacancy{UnitID: f.ward3a.ID, Date: "2026-11-20", TypeID: f.morning.ID},
			at(1, 0), trade.ErrNotPublished},
		{"AC-32/a unit whose roster is a Draft", trade.Vacancy{UnitID: f.ward5b.ID, Date: "2026-11-20", TypeID: f.morning.ID},
			at(1, 0), trade.ErrNotPublished},
		{"AC-32/a shift inside the cutoff", trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-02", TypeID: f.morning.ID},
			at(1, 8), trade.ErrCutoffPassed},
		{"AC-32/a bad date", trade.Vacancy{UnitID: f.ward.ID, Date: "20 Nov", TypeID: f.morning.ID}, at(1, 0), roster.ErrInvalidDate},
		{"AC-32/a type of another branch", trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: medicineOnly.ID},
			at(1, 0), trade.ErrTypeElsewhere},
		{"AC-32/a minimum rank of another track", trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: f.morning.ID,
			MinRankID: physicians.Ranks[0].ID}, at(1, 0), roster.ErrRankNotInTrack},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := f.post(t, f.pat, c.v, c.now); !errors.Is(err, c.want) {
				t.Errorf("PostVacancy = %v, want %v", err, c.want)
			}
		})
	}
}
