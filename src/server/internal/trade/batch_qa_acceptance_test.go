package trade_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaErrKind names what kind of error a check returned, so that a prepared
// and an unprepared check can be compared by it.
func qaErrKind(err error) string {
	switch {
	case err == nil:
		return "none"
	case errors.Is(err, rules.ErrOwnShift):
		return "own shift"
	case errors.Is(err, db.ErrNotFound):
		return "not found"
	default:
		return "other: " + err.Error()
	}
}

// VEIN-145: a checker prepared for a shift's takers gives each taker
// exactly what an unprepared checker gives, whatever the rules say of them
// (pass, a Block failure, an Override failure, a pending take counted, the
// holder, an unknown or another organisation's person), for a release and
// a vacancy, with and without the listing left out, in any case of ID.
func TestVEIN145QAAPreparedCheckerMatchesTheUnpreparedOneForEveryTaker(t *testing.T) {
	f := newFixture(t)
	f.qaSetRule(t, rules.TradeQuota, rules.Setting{Severity: rules.Override, Limit: 1})

	// The shifts checked: Ann's morning of the 10th, and a vacancy the same
	// morning in Ward 5B.
	target := f.shift(t, f.ward, f.ann, f.morning, 10)
	vacancy := f.shift(t, f.ward5b, f.cat, f.morning, 10)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacancy)
		return err
	})
	// Cat works the night before, into the morning: overlap and rest fail.
	f.shift(t, f.ward5b, f.cat, f.night, 9)
	// Dee took two shifts this month: the trade quota fails.
	f.tradeRaw(t, f.shift(t, f.ward5b, f.cat, f.afternoon, 2), f.dee.ID, trade.KindRelease, trade.Approved)
	f.tradeRaw(t, f.shift(t, f.ward3a, f.eve, f.afternoon, 3), f.dee.ID, trade.KindRelease, trade.Approved)
	// Eve is taking, still pending, Pat's shift of the same morning: her
	// pending take overlaps.
	f.tradeRaw(t, f.shift(t, f.ward, f.pat, f.morning, 10), f.eve.ID, trade.KindRelease, trade.Pending)
	// Cat has picked Ann's target itself: left out only for its listing.
	listing := f.tradeRaw(t, target, f.cat.ID, trade.KindRelease, trade.Pending)
	fresh := f.staffOf(t, f.ward, "Q", 2)

	// Another organisation's person.
	other, err := org.CreateOrg(context.Background(), f.pool, "Other hospital")
	if err != nil {
		t.Fatal(err)
	}
	var stranger people.Person
	testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		stranger, err = people.Create(ctx, tx, people.NewPerson{StaffID: "X0001", Name: "Xan", TrackID: tr.ID,
			RankID: tr.Ranks[0].ID, HomeUnitID: other.RootUnitID})
		return err
	})

	var unknown string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		unknown = testdb.NewID(t, tx)
		return nil
	})
	// The takers that exist in the organisation, mixed case and repeated,
	// then those every check refuses.
	found := []string{strings.ToUpper(f.cat.ID), f.dee.ID, f.eve.ID, fresh[0].ID, strings.ToUpper(fresh[1].ID), f.cat.ID,
		f.pat.ID}
	missing := []string{unknown, stranger.ID}

	outcomes := map[rules.Outcome]bool{}
	for _, c := range []struct {
		name, shift, listing string
	}{
		{"a release, nothing left out", target, ""},
		{"a release, its listing left out", target, listing},
		{"a release, its listing in upper case", target, strings.ToUpper(listing)},
		{"a vacancy", vacancy, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f.in(t, func(ctx context.Context, tx pgx.Tx) error {
				s, err := roster.GetShift(ctx, tx, c.shift)
				if err != nil {
					return err
				}
				takers := append(append([]string{}, found...), missing...)
				if s.HolderID != "" {
					takers = append(takers, strings.ToUpper(s.HolderID))
				}
				type got struct {
					r   rules.Report
					err string
				}
				want := map[int]got{}
				for i, id := range takers {
					r, err := trade.CheckFor(ctx, tx, s, id, c.listing, at(1, 0))
					want[i] = got{r, qaErrKind(err)}
				}
				reads := 0
				ch, err := trade.NewCheckerFor(ctx, countingTx{Tx: tx, reads: &reads}, at(1, 0))
				if err != nil {
					return err
				}
				if err := ch.Prepare(ctx, s, takers, c.listing); err != nil {
					t.Fatalf("Prepare = %v", err)
				}
				prepared := reads
				for i, id := range takers {
					if i == len(found) {
						if reads != prepared {
							t.Errorf("checking %d prepared takers took %d reads, want 0", len(found), reads-prepared)
						}
					}
					r, err := ch.Check(ctx, s, id, c.listing)
					g := got{r, qaErrKind(err)}
					if !reflect.DeepEqual(g, want[i]) {
						t.Errorf("taker %d (%s): prepared = %+v, unprepared = %+v", i, id, g, want[i])
					}
					if err == nil {
						outcomes[r.Outcome()] = true
					}
				}
				for i, id := range missing {
					if k := want[len(found)+i].err; k != "not found" {
						t.Errorf("taker %s: unprepared check = %s, want not found", id, k)
					}
				}
				if s.HolderID != "" {
					if k := want[len(takers)-1].err; k != "own shift" {
						t.Errorf("the holder: unprepared check = %s, want own shift", k)
					}
				}
				return nil
			})
		})
	}
	// The comparison is only worth something across the outcomes.
	for _, o := range []rules.Outcome{rules.Pass, rules.NeedOverride, rules.Blocked} {
		if !outcomes[o] {
			t.Errorf("no taker's check came out %q: the fixture does not span the outcomes (%v)", o, outcomes)
		}
	}
}

// VEIN-145: no IDs read nothing, and a malformed ID is db.ErrNotFound
// before anything is read, for every batched read and for prepare.
func TestVEIN145QANoIDsReadNothingAndAMalformedOneIsNotFound(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	from, to := at(1, 0), at(1, 0).AddDate(0, 1, 0)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, shift)
		if err != nil {
			return err
		}
		reads := 0
		ctx2 := countingTx{Tx: tx, reads: &reads}
		rc, err := rules.NewChecker(ctx, ctx2)
		if err != nil {
			return err
		}
		ch, err := trade.NewCheckerFor(ctx, ctx2, at(1, 0))
		if err != nil {
			return err
		}
		reads = 0
		empty := map[string]func(ids []string) error{
			"ScheduledIn": func(ids []string) error {
				m, err := roster.ScheduledIn(ctx, ctx2, ids)
				if err == nil && len(m) != 0 {
					t.Errorf("ScheduledIn(%v) = %v", ids, m)
				}
				return err
			},
			"SchedulesOf": func(ids []string) error {
				m, err := roster.SchedulesOf(ctx, ctx2, ids, from, to)
				if err == nil && len(m) != 0 {
					t.Errorf("SchedulesOf(%v) = %v", ids, m)
				}
				return err
			},
			"TradesOf": func(ids []string) error {
				m, err := trade.TradesOf(ctx, ctx2, ids, from, to, "")
				if err == nil && len(m) != 0 {
					t.Errorf("TradesOf(%v) = %v", ids, m)
				}
				return err
			},
			"PendingTakesOf": func(ids []string) error {
				m, err := trade.PendingTakesOf(ctx, ctx2, ids, "")
				if err == nil && len(m) != 0 {
					t.Errorf("PendingTakesOf(%v) = %v", ids, m)
				}
				return err
			},
			"PreloadPeople":    func(ids []string) error { return rc.PreloadPeople(ctx, ids) },
			"PreloadShifts":    func(ids []string) error { return rc.PreloadShifts(ctx, ids) },
			"PreloadSchedules": func(ids []string) error { return rc.PreloadSchedules(ctx, ids, from, to) },
			"Prepare":          func(ids []string) error { return ch.Prepare(ctx, s, ids, "") },
		}
		for name, read := range empty {
			for _, ids := range [][]string{nil, {}} {
				reads = 0
				if err := read(ids); err != nil {
					t.Errorf("%s(%#v) = %v, want nil", name, ids, err)
				}
				if reads != 0 {
					t.Errorf("%s(%#v) took %d reads, want 0", name, ids, reads)
				}
			}
			reads = 0
			if err := read([]string{f.cat.ID, "not-a-uuid"}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("%s with a malformed ID = %v, want db.ErrNotFound", name, err)
			}
			if reads != 0 {
				t.Errorf("%s with a malformed ID took %d reads, want 0", name, reads)
			}
		}
		// The transaction is still usable: nothing malformed reached Postgres.
		if _, err := roster.GetShift(ctx, tx, shift); err != nil {
			t.Errorf("after the malformed reads, GetShift = %v", err)
		}
		return nil
	})
}

// VEIN-145: a batched read gives each ID, in any case and repeated, what
// the single read gives it, across months and with a listing left out.
func TestVEIN145QAEachBatchedReadGivesEachIDWhatTheSingleReadGives(t *testing.T) {
	f := newFixture(t)
	a := f.shift(t, f.ward, f.ann, f.morning, 3)
	b := f.shift(t, f.ward, f.ann, f.night, 4)
	c := f.shift(t, f.ward5b, f.cat, f.morning, 5)
	d := f.shift(t, f.ward5b, f.cat, f.night, 30)
	f.tradeRaw(t, a, f.cat.ID, trade.KindRelease, trade.Approved)
	pendingB := f.tradeRaw(t, b, f.dee.ID, trade.KindRelease, trade.Pending)
	pendingC := f.tradeRaw(t, c, f.dee.ID, trade.KindRelease, trade.Pending)
	f.tradeRaw(t, d, f.eve.ID, trade.KindRelease, trade.Approved)
	ids := []string{f.ann.ID, strings.ToUpper(f.cat.ID), f.dee.ID, strings.ToUpper(f.dee.ID), f.eve.ID, f.pat.ID}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, win := range [][2]int{{1, 31}, {1, 5}, {5, 31}} {
			from, to := at(win[0], 0), at(win[1], 0)
			if win[1] == 31 {
				to = at(1, 0).AddDate(0, 1, 0)
			}
			for _, except := range []string{"", pendingB, strings.ToUpper(pendingC)} {
				many, err := trade.TradesOf(ctx, tx, ids, from, to, except)
				if err != nil {
					return err
				}
				takes, err := trade.PendingTakesOf(ctx, tx, ids, except)
				if err != nil {
					return err
				}
				scheds, err := roster.SchedulesOf(ctx, tx, ids, from, to)
				if err != nil {
					return err
				}
				for _, id := range ids {
					k := strings.ToLower(id)
					one, err := trade.Trades(ctx, tx, id, from, to, except)
					if err != nil {
						return err
					}
					if many[k] != one {
						t.Errorf("%v except %q: TradesOf[%s] = %d, Trades = %d", win, except, id, many[k], one)
					}
					oneTakes, err := trade.PendingTakes(ctx, tx, id, except)
					if err != nil {
						return err
					}
					if !reflect.DeepEqual(takes[k], oneTakes) {
						t.Errorf("%v except %q: PendingTakesOf[%s] = %v, PendingTakes = %v", win, except, id, takes[k], oneTakes)
					}
					oneSched, err := roster.ScheduleOf(ctx, tx, id, from, to)
					if err != nil {
						return err
					}
					// A person with none is left out of the map (nil), as documented.
					if !slices.Equal(scheds[k], oneSched) {
						t.Errorf("%v: SchedulesOf[%s] = %v, ScheduleOf = %v", win, id, scheds[k], oneSched)
					}
				}
			}
		}
		in, err := roster.ScheduledIn(ctx, tx, []string{strings.ToUpper(a), a, b, c, d})
		if err != nil {
			return err
		}
		if len(in) != 4 {
			t.Errorf("ScheduledIn = %d shifts, want 4", len(in))
		}
		for _, id := range []string{a, b, c, d} {
			one, err := roster.GetScheduled(ctx, tx, id)
			if err != nil {
				return err
			}
			if in[strings.ToLower(id)] != one {
				t.Errorf("ScheduledIn[%s] = %+v, GetScheduled = %+v", id, in[strings.ToLower(id)], one)
			}
		}
		return nil
	})
}
