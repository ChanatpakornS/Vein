package trade_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// vein147Now is when every listing is made and Open for me is read: before
// every shift below, so none is past its cut-off.
var vein147Now = time.Date(2026, time.October, 20, 9, 0, 0, 0, bangkok)

// vein147Open returns trade.OpenFor (or OpenUnchecked) for p over from..to
// at vein147Now.
func (f fixture) vein147Open(t *testing.T, p people.Person, from, to string, check bool) []trade.Offered {
	t.Helper()
	var out []trade.Offered
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		if check {
			out, err = trade.OpenFor(ctx, tx, p.ID, from, to, vein147Now)
		} else {
			out, err = trade.OpenUnchecked(ctx, tx, p.ID, from, to, vein147Now)
		}
		return err
	})
	return out
}

// vein147Release releases shiftID for holder at vein147Now and returns the
// listing's ID.
func (f fixture) vein147Release(t *testing.T, holder people.Person, shiftID string) string {
	t.Helper()
	var l trade.Listing
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		l, err = trade.Release(ctx, tx, holder.ID, shiftID, trade.Offer{}, vein147Now)
		return err
	})
	return l.ID
}

// vein147OtherOrg commits a second organisation with a ward, a track, a
// published November roster and an open listing of its shift on the 20th,
// and returns the listing's ID.
func vein147OtherOrg(t *testing.T, f fixture) string {
	t.Helper()
	o, err := org.CreateOrg(context.Background(), f.pool, "Other Hospital")
	if err != nil {
		t.Fatal(err)
	}
	var listing string
	testdb.InOrg(t, f.pool, o.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		ward, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A")
		if err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "ช", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: nursing.ID})
		if err != nil {
			return err
		}
		holder, err := people.Create(ctx, tx, people.NewPerson{StaffID: "X0001", Name: "Xan", TrackID: nursing.ID,
			RankID: nursing.Ranks[0].ID, HomeUnitID: ward.ID})
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, ward.ID, november)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: ward.ID, Month: november, Loc: bangkok}, november.Date(20), st, holder, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		l, err := trade.Release(ctx, tx, holder.ID, added[0].ID, trade.Offer{}, vein147Now)
		listing = l.ID
		return err
	})
	return listing
}

// vein147DraftListing commits p's morning shift on day of month m in unit
// u's roster, left a Draft, with an open listing of it written straight
// into the table, and returns the listing's ID.
func (f fixture) vein147DraftListing(t *testing.T, u org.Unit, p people.Person, m roster.Month, day int) string {
	t.Helper()
	var listing string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, u.ID, m)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: u.ID, Month: m, Loc: bangkok}, m.Date(day), f.morning, p, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2) RETURNING id::text",
			added[0].ID, p.ID).Scan(&listing)
	})
	return listing
}

// AC-59 (VEIN-147): Open for me now finds its shifts through the units'
// rosters of the months in range and prepares the checks at once. It must
// list exactly the listings it listed before, with the same results: a
// range across two months, shifts at either edge in the organisation's
// zone (a night crossing into the next month, a shift starting at local
// midnight on the 1st, which is still the 30th in UTC), a listing in a
// Draft roster, units out of reach, the person's own shift, a listing the
// person already asked for, a pending one, and another organisation's.
func TestVEIN147QAOpenForMeListsWhatItListedBefore(t *testing.T) {
	f := newFixture(t)
	october := roster.Month{Year: 2026, Month: time.October}
	december := roster.Month{Year: 2026, Month: time.December}
	var midnight shifttype.Type
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		midnight, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ม", Label: "ม", Start: 0, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.nursing.ID})
		return err
	})
	// Trades already made, so each side's monthly count is not zero:
	// Cat took Ann's morning of 5 November and Ann Dee's of 8 December.
	f.tradeRaw(t, f.qaShiftIn(t, f.ward, f.ann, f.morning, november, 5), f.cat.ID, trade.KindRelease, trade.Approved)
	f.tradeRaw(t, f.qaShiftIn(t, f.surgery, f.dee, f.morning, december, 8), f.ann.ID, trade.KindRelease, trade.Approved)
	// A pending trade: not open, never shown.
	pending := f.tradeRaw(t, f.qaShiftIn(t, f.ward, f.ann, f.morning, december, 6), f.dee.ID, trade.KindRelease, trade.Pending)

	ls := map[string]string{}
	for _, s := range []struct {
		name   string
		u      org.Unit
		holder people.Person
		st     shifttype.Type
		m      roster.Month
		day    int
	}{
		{"Ann's night of 31 Oct", f.ward, f.ann, f.night, october, 31},
		{"Ann's morning of 14 Nov", f.ward, f.ann, f.morning, november, 14},
		{"Ann's morning of 15 Nov", f.ward, f.ann, f.morning, november, 15},
		{"Ann's night of 30 Nov", f.ward, f.ann, f.night, november, 30},
		{"Ann's midnight of 1 Dec", f.ward, f.ann, midnight, december, 1},
		{"Ann's night of 10 Dec", f.ward, f.ann, f.night, december, 10},
		{"Ann's morning of 11 Dec", f.ward, f.ann, f.morning, december, 11},
		{"Eve's morning of 20 Nov", f.ward3a, f.eve, f.morning, november, 20},
		{"Cat's morning of 20 Nov", f.ward5b, f.cat, f.morning, november, 20},
		{"Dee's afternoon of 5 Dec", f.surgery, f.dee, f.afternoon, december, 5},
	} {
		ls[s.name] = f.vein147Release(t, s.holder, f.qaShiftIn(t, s.u, s.holder, s.st, s.m, s.day))
	}
	ls["the Draft's morning of 3 Dec"] = f.vein147DraftListing(t, f.ward5b, f.staffOf(t, f.ward5b, "D", 1)[0], december, 3)
	ls["the other org's morning of 20 Nov"] = vein147OtherOrg(t, f)
	ls["the pending trade"] = pending
	// Cat has asked for Dee's afternoon of 5 December.
	f.requestRaw(t, ls["Dee's afternoon of 5 Dec"], f.cat.ID)
	// The trade quota is one a month, so each side's count in the month a
	// shift starts in decides a result.
	f.qaSetRule(t, rules.TradeQuota, rules.Setting{Severity: rules.Override, Limit: 1})

	for _, c := range []struct {
		p        people.Person
		from, to string
		want     []string
	}{
		{f.cat, "2026-11-15", "2026-12-10", []string{"Ann's morning of 15 Nov", "Ann's night of 30 Nov",
			"Ann's midnight of 1 Dec", "Dee's afternoon of 5 Dec", "Ann's night of 10 Dec"}},
		{f.cat, "2026-10-31", "2026-11-30", []string{"Ann's night of 31 Oct", "Ann's morning of 14 Nov",
			"Ann's morning of 15 Nov", "Ann's night of 30 Nov"}},
		{f.cat, "2026-12-01", "2026-12-10", []string{"Ann's midnight of 1 Dec", "Dee's afternoon of 5 Dec",
			"Ann's night of 10 Dec"}},
		{f.cat, "2026-11-01", "2026-11-14", []string{"Ann's morning of 14 Nov"}},
		{f.dee, "2026-11-15", "2026-12-10", []string{"Ann's morning of 15 Nov", "Cat's morning of 20 Nov",
			"Ann's night of 30 Nov", "Ann's midnight of 1 Dec", "Ann's night of 10 Dec"}},
		{f.eve, "2026-11-15", "2026-12-10", nil},
		{f.ann, "2026-11-15", "2026-12-10", []string{"Cat's morning of 20 Nov", "Dee's afternoon of 5 Dec"}},
	} {
		name := func(id string) string {
			for n, l := range ls {
				if l == id {
					return n
				}
			}
			return id
		}
		offered := f.vein147Open(t, c.p, c.from, c.to, true)
		unchecked := f.vein147Open(t, c.p, c.from, c.to, false)
		prefix := "AC-59/" + c.p.Name + " " + c.from + ".." + c.to
		t.Run(prefix+" lists exactly these listings, by start", func(t *testing.T) {
			var got, gotUnchecked []string
			for _, o := range offered {
				got = append(got, name(o.Listing.ID))
			}
			for _, o := range unchecked {
				gotUnchecked = append(gotUnchecked, name(o.Listing.ID))
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("OpenFor = %q, want %q", got, c.want)
			}
			if !slices.Equal(gotUnchecked, c.want) {
				t.Errorf("OpenUnchecked = %q, want %q", gotUnchecked, c.want)
			}
		})
		t.Run(prefix+" gives each listing Preview's results and refusal", func(t *testing.T) {
			for _, o := range offered {
				var want rules.Report
				var refused error
				f.in(t, func(ctx context.Context, tx pgx.Tx) error {
					want, refused = trade.Preview(ctx, tx, c.p.ID, o.Listing.ID, vein147Now)
					return nil
				})
				if refused != nil && !trade.RequestRefused(refused) {
					t.Fatalf("Preview(%s, %s): %v", c.p.Name, name(o.Listing.ID), refused)
				}
				// A refused Preview has no results to compare.
				if !o.Checked || (refused == nil && !reflect.DeepEqual(o.Report.Results, want.Results)) {
					t.Errorf("%s: OpenFor results\n%+v\nPreview results\n%+v", name(o.Listing.ID), o.Report.Results, want.Results)
				}
				if !errors.Is(o.Refused, refused) {
					t.Errorf("%s: OpenFor refusal %v, Preview's %v", name(o.Listing.ID), o.Refused, refused)
				}
			}
		})
	}
	t.Run("AC-59/Cat's request shows on Dee's listing, refused as already requested", func(t *testing.T) {
		for _, o := range f.vein147Open(t, f.cat, "2026-12-01", "2026-12-10", true) {
			asked := o.Listing.ID == ls["Dee's afternoon of 5 Dec"]
			if o.Requested != asked || errors.Is(o.Refused, trade.ErrAlreadyRequested) != asked || (asked && o.CanRequest()) {
				t.Errorf("listing %s: Requested %v, Refused %v, CanRequest %v", o.Listing.ID, o.Requested, o.Refused, o.CanRequest())
			}
		}
	})
}
