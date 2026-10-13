package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaCandidates returns trade.Candidates for shiftID at now, in full.
func (f fixture) qaCandidates(t *testing.T, shiftID string, now time.Time) []trade.Candidate {
	t.Helper()
	var out []trade.Candidate
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = trade.Candidates(ctx, tx, f.pat.ID, shiftID, now)
		return err
	})
	return out
}

// qaShiftsOn counts the shifts of unit u on date.
func (f fixture) qaShiftsOn(t *testing.T, u org.Unit, date string) int {
	t.Helper()
	n := 0
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM shifts WHERE unit_id = $1 AND shift_date = $2::date`, u.ID, date).Scan(&n)
	})
	return n
}

// AC-32 boundaries: the cutoff to the minute, a type of an ancestor unit,
// no on-top amount or reason, and a refusal that writes nothing.
func TestAC32QAVacancyBoundaries(t *testing.T) {
	f := newFixture(t)
	f.shift(t, f.ward, f.ann, f.morning, 25) // Ward 5A's November roster is published
	var surgeryOnly shifttype.Type
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		surgeryOnly, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "S", Label: "S", Start: 9 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.nursing.ID, UnitID: f.surgery.ID})
		return err
	})
	t.Run("AC-32/exactly at the cutoff is refused and writes nothing", func(t *testing.T) {
		_, _, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-10", TypeID: f.morning.ID}, at(9, 7))
		if !errors.Is(err, trade.ErrCutoffPassed) {
			t.Errorf("PostVacancy at the cutoff = %v, want ErrCutoffPassed", err)
		}
		if n := f.qaShiftsOn(t, f.ward, "2026-11-10"); n != 0 {
			t.Errorf("shifts on the 10th = %d, want 0", n)
		}
	})
	t.Run("AC-32/a minute before the cutoff is accepted", func(t *testing.T) {
		_, s, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-11", TypeID: f.morning.ID},
			at(10, 7).Add(-time.Minute))
		if err != nil || !s.StartsAt.Equal(at(11, 7)) {
			t.Errorf("PostVacancy a minute before the cutoff = %+v, %v", s, err)
		}
	})
	t.Run("AC-32/a type of an ancestor unit applies", func(t *testing.T) {
		_, s, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: surgeryOnly.ID}, at(1, 0))
		if err != nil || s.TypeID != surgeryOnly.ID || !s.StartsAt.Equal(at(20, 9)) {
			t.Errorf("PostVacancy with Surgery's type = %+v, %v", s, err)
		}
	})
	t.Run("AC-32/a vacancy has no holder, on-top amount or reason", func(t *testing.T) {
		l, s, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-21", TypeID: f.morning.ID}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		if s.HolderID != "" || l.OnTop != 0 || l.Reason != "" || l.PickedRequestID != "" {
			t.Errorf("vacancy = %+v, listing = %+v", s, l)
		}
		if got, ok := f.qaActive(t, s.ID); !ok || got.ID != l.ID || got.State != trade.Open {
			t.Errorf("active listing = %+v, %v; want the open vacancy", got, ok)
		}
	})
	t.Run("AC-32/an unknown unit is not found", func(t *testing.T) {
		_, _, err := f.post(t, f.pat, trade.Vacancy{UnitID: "00000000-0000-0000-0000-000000000000", Date: "2026-11-20",
			TypeID: f.morning.ID}, at(1, 0))
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("PostVacancy = %v, want db.ErrNotFound", err)
		}
	})
}

// AC-32: the approver's approval of a request on a posted vacancy is the
// pick; no holder picks it.
func TestAC32QAApprovingAVacancyRequestIsThePick(t *testing.T) {
	f := newFixture(t)
	f.shift(t, f.ward, f.ann, f.morning, 25)
	l, s, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: f.morning.ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-32/no one picks a vacancy as a holder", func(t *testing.T) {
		if _, _, err := f.pick(t, f.pat, l.ID, r.ID); !errors.Is(err, trade.ErrWrongKind) {
			t.Errorf("Pick = %v, want ErrWrongKind", err)
		}
	})
	t.Run("AC-32/the approval gives Cat the vacancy", func(t *testing.T) {
		got, _, err := f.approve(t, f.pat, l.ID, r.ID, trade.Decision{}, at(1, 4))
		if err != nil || got.State != trade.Approved || got.PickedRequestID != r.ID {
			t.Fatalf("Approve = %+v, %v", got, err)
		}
		if holder, _ := f.holderOf(t, s.ID); holder != f.cat.ID {
			t.Errorf("holder = %q, want Cat", holder)
		}
		if ds := f.decisions(t, s.ID); len(ds) != 1 || ds[0].outcome != "approved" || ds[0].holder != "" || ds[0].taker != f.cat.ID {
			t.Errorf("decisions = %+v", ds)
		}
	})
}

// AC-32, AC-40 and AC-58: another organisation finds neither the unit nor
// the shift.
func TestAC40QAAnotherOrganisationFindsNothing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	other, err := org.CreateOrg(context.Background(), f.pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		if _, _, err := trade.PostVacancy(ctx, tx, f.pat.ID, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20",
			TypeID: f.morning.ID}, at(1, 0)); err == nil {
			t.Errorf("AC-32/another org's PostVacancy on Ward 5A succeeded")
		}
		if _, err := trade.Candidates(ctx, tx, f.pat.ID, shift, urgent); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("AC-40/another org's Candidates = %v, want db.ErrNotFound", err)
		}
		if _, _, err := trade.Reassign(ctx, tx, f.pat.ID, shift, f.cat.ID, trade.Decision{Reason: "x"}, urgent); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("AC-40/another org's Reassign = %v, want db.ErrNotFound", err)
		}
		return nil
	})
	if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
		t.Errorf("holder = %q, want Ann still", holder)
	}
}

// AC-40 boundaries of time: the cutoff and the start, to the minute.
func TestAC40QACutoffBoundaries(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // 07:00 on the 10th, 24-hour cutoff
	t.Run("AC-40/a minute before the cutoff is not urgent", func(t *testing.T) {
		if _, err := f.candidates(t, shift, at(9, 7).Add(-time.Minute)); !errors.Is(err, trade.ErrNotUrgent) {
			t.Errorf("Candidates = %v, want ErrNotUrgent", err)
		}
	})
	t.Run("AC-40/exactly at the cutoff the shift is urgent", func(t *testing.T) {
		if names, err := f.candidates(t, shift, at(9, 7)); err != nil || len(names) == 0 {
			t.Errorf("Candidates = %v, %v", names, err)
		}
	})
	t.Run("AC-40/a draft roster's shift is not found", func(t *testing.T) {
		var draft string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			r, _, err := roster.Ensure(ctx, tx, f.ward5b.ID, november)
			if err != nil {
				return err
			}
			s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward5b.ID, Month: november, Loc: bangkok},
				november.Date(10), f.morning, f.cat, "")
			if err != nil {
				return err
			}
			added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
			if err != nil {
				return err
			}
			draft = added[0].ID
			return nil
		})
		if _, _, err := f.reassign(t, f.pat, draft, f.dee, trade.Decision{Reason: "x"}, urgent); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Reassign = %v, want db.ErrNotFound", err)
		}
	})
	t.Run("AC-40/a minute before the start the shift is reassigned", func(t *testing.T) {
		s, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "late call"}, at(10, 7).Add(-time.Minute))
		if err != nil || s.HolderID != f.cat.ID {
			t.Errorf("Reassign = %+v, %v", s, err)
		}
	})
}

// AC-40: people are shown with their rule results, passes first, then by
// name; the cutoff and the trade quota are left out; another track's
// people are not shown and cannot be chosen.
func TestAC40QACandidatesAreShownWithTheirResults(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9)    // Sam would work 16 hours: Override
	f.shift(t, f.surgery, f.dee, f.morning, 10) // Dee is already working: Block
	var doc people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		physicians, err := track.Create(ctx, tx, "Physicians", []string{"Intern"})
		if err != nil {
			return err
		}
		doc, err = people.Create(ctx, tx, people.NewPerson{StaffID: "D0001", Name: "Doc", TrackID: physicians.ID,
			RankID: physicians.Ranks[0].ID, HomeUnitID: f.ward.ID})
		return err
	})
	cs := f.qaCandidates(t, shift, urgent)
	var names []string
	for _, c := range cs {
		names = append(names, c.Person.Name)
		if len(c.Report.Results) == 0 {
			t.Errorf("AC-40/%s is shown with no rule results", c.Person.Name)
		}
		for _, r := range c.Report.Results {
			if r.Rule == rules.Cutoff || r.Rule == rules.TradeQuota {
				t.Errorf("AC-40/%s's results include %s", c.Person.Name, r.Rule)
			}
		}
	}
	want := []string{"Cat", "Oli", "Sam", "Dee"}
	if len(names) != len(want) {
		t.Fatalf("AC-40/Candidates = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("AC-40/Candidates = %v, want %v (passes first, then by name)", names, want)
			break
		}
	}
	if o := cs[2].Report.Outcome(); o != rules.NeedOverride {
		t.Errorf("AC-40/Sam's outcome = %s, want %s", o, rules.NeedOverride)
	}
	if o := cs[3].Report.Outcome(); o != rules.Blocked {
		t.Errorf("AC-40/Dee's outcome = %s, want %s", o, rules.Blocked)
	}
	t.Run("AC-40/another track's person cannot be chosen, even with an override", func(t *testing.T) {
		_, _, err := f.reassign(t, f.pat, shift, doc, trade.Decision{Override: true, MayOverride: true, Reason: "x"}, urgent)
		if !errors.Is(err, trade.ErrNotEligible) {
			t.Errorf("Reassign = %v, want ErrNotEligible", err)
		}
	})
}

// AC-40: a refused reassignment changes nothing; an Override failure
// passes with the override and the permission, and is recorded.
func TestAC40QAOverrideFailure(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	catReq, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-40/a refused reassignment changes nothing", func(t *testing.T) {
		for _, d := range []trade.Decision{{Reason: "x"}, {Override: true, Reason: "x"}} {
			if _, _, err := f.reassign(t, f.pat, shift, f.sam, d, urgent); err == nil {
				t.Fatalf("Reassign %+v succeeded", d)
			}
		}
		if got := f.listing(t, l.ID); got.State != trade.Open {
			t.Errorf("listing = %+v, want still open", got)
		}
		if st, reason := f.requestState(t, catReq.ID); st != catReq.State || reason != "" {
			t.Errorf("Cat's request = %s, %q; want %s still", st, reason, catReq.State)
		}
		if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
			t.Errorf("holder = %q, want Ann", holder)
		}
		if ds := f.decisions(t, shift); len(ds) != 0 {
			t.Errorf("decisions = %+v, want none", ds)
		}
		if f.told(t, f.ann, notice.KindShiftReassigned, shift) {
			t.Errorf("Ann was told of a reassignment that did not happen")
		}
	})
	t.Run("AC-40/an Override failure passes with the Rule Override permission", func(t *testing.T) {
		s, report, err := f.reassign(t, f.pat, shift, f.sam, trade.Decision{Override: true, MayOverride: true, Reason: "only Sam"}, urgent)
		if err != nil || s.HolderID != f.sam.ID || report.Outcome() != rules.NeedOverride {
			t.Fatalf("Reassign = %+v, %s, %v", s, report.Outcome(), err)
		}
		if ds := f.decisions(t, shift); len(ds) != 1 || !ds[0].override || ds[0].reason != "only Sam" || ds[0].outcome != "reassigned" {
			t.Errorf("decisions = %+v", ds)
		}
	})
}

// AC-40 and AC-34: an approver who holds the shift cannot reassign it.
func TestAC40QAHolderApproverCannotReassign(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.pat, f.morning, 10)
	if _, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "x"}, urgent); !errors.Is(err, trade.ErrConflict) {
		t.Errorf("Reassign = %v, want ErrConflict", err)
	}
	if holder, _ := f.holderOf(t, shift); holder != f.pat.ID {
		t.Errorf("holder = %q, want Pat", holder)
	}
}

// AC-40: when Sam reassigns Ann's shift to Cat, Ann, Cat and Ann's home
// approver Pat are told once; Sam, who did it, and bystanders are not;
// the audit records the old and new holder and the reason.
func TestAC40QABothHomeUnitsApproversAreTold(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	if _, _, err := f.reassign(t, f.sam, shift, f.cat, trade.Decision{Reason: "Ann is sick"}, urgent); err != nil {
		t.Fatal(err)
	}
	for _, p := range []people.Person{f.ann, f.cat, f.pat} {
		if n := f.qaCountTold(t, p, notice.KindShiftReassigned, shift); n != 1 {
			t.Errorf("%s was told %d times, want once", p.Name, n)
		}
	}
	for _, p := range []people.Person{f.sam, f.dee, f.eve} {
		if f.told(t, p, notice.KindShiftReassigned, shift) {
			t.Errorf("%s was told", p.Name)
		}
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var before, after, reason, actor string
		err := tx.QueryRow(ctx, `SELECT coalesce(before->>'holderId', ''), coalesce(after->>'holderId', ''),
			coalesce(after->>'reason', ''), coalesce(actor_person_id::text, '')
			FROM audit_events WHERE target_id = $1 AND action = 'shift.reassigned'`, shift).Scan(&before, &after, &reason, &actor)
		if err != nil || before != f.ann.ID || after != f.cat.ID || reason != "Ann is sick" || actor != f.sam.ID {
			t.Errorf("shift.reassigned = %s -> %s, %q by %s, %v", before, after, reason, actor, err)
		}
		return nil
	})
}
