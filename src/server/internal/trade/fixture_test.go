package trade_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// bangkok is the organisations' default zone (AC-57).
var bangkok = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		panic(err)
	}
	return loc
}()

// november is the month the fixture rosters: plain data, never today's
// month, since every action is given its time.
var november = roster.Month{Year: 2026, Month: time.November}

// at is hh:00 on day of November 2026 in Bangkok.
func at(day, hh int) time.Time { return time.Date(2026, time.November, day, hh, 0, 0, 0, bangkok) }

// fixture is AC-24's hospital: Hospital → Surgery (a boundary) → Ward 5A,
// Ward 5B; Hospital → Medicine (a boundary) → Ward 3A. One Nursing track
// (RN, Senior RN) and three shift types: ช 07:00, บ 15:00 and ด 23:00,
// 8 hours each. Ann is at home in Ward 5A, Cat in Ward 5B, Dee in Surgery
// and Eve in Ward 3A, all RNs; Pat holds Approver at Ward 5A and Sam at
// Surgery, both at home there; Oli is the Org Admin, at the root.
type fixture struct {
	pool                                    *db.AppPool
	org                                     org.Org
	surgery, ward, ward5b, medicine, ward3a org.Unit
	nursing                                 track.Track
	morning, afternoon, night               shifttype.Type
	ann, cat, dee, eve, pat, sam, oli       people.Person
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, u := range []struct {
			to       *org.Unit
			parent   *string
			name     string
			boundary bool
		}{
			{&f.surgery, &o.RootUnitID, "Surgery", true},
			{&f.ward, &f.surgery.ID, "Ward 5A", false},
			{&f.ward5b, &f.surgery.ID, "Ward 5B", false},
			{&f.medicine, &o.RootUnitID, "Medicine", true},
			{&f.ward3a, &f.medicine.ID, "Ward 3A", false},
		} {
			if *u.to, err = org.AddUnit(ctx, tx, *u.parent, u.name); err != nil {
				return err
			}
			if u.boundary {
				if err := org.SetBoundary(ctx, tx, u.to.ID, true); err != nil {
					return err
				}
			}
		}
		if f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"}); err != nil {
			return err
		}
		for _, st := range []struct {
			to    *shifttype.Type
			code  string
			start int
		}{{&f.morning, "ช", 7}, {&f.afternoon, "บ", 15}, {&f.night, "ด", 23}} {
			if *st.to, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: st.code, Label: st.code, Start: st.start * 60,
				Length: 8 * 60, Colour: "#ffd700", TrackID: f.nursing.ID}); err != nil {
				return err
			}
		}
		for _, p := range []struct {
			to       *people.Person
			id, name string
			home     string
			role     rbac.BuiltinRole
		}{
			{&f.ann, "N0001", "Ann", f.ward.ID, ""},
			{&f.cat, "N0002", "Cat", f.ward5b.ID, ""},
			{&f.dee, "N0003", "Dee", f.surgery.ID, ""},
			{&f.eve, "N0004", "Eve", f.ward3a.ID, ""},
			{&f.pat, "P0001", "Pat", f.ward.ID, rbac.Approver},
			{&f.sam, "P0002", "Sam", f.surgery.ID, rbac.Approver},
			{&f.oli, "A0001", "Oli", o.RootUnitID, rbac.OrgAdmin},
		} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{StaffID: p.id, Name: p.name, TrackID: f.nursing.ID,
				RankID: f.nursing.Ranks[0].ID, HomeUnitID: p.home}); err != nil {
				return err
			}
			if p.role != "" {
				if _, err := rbac.Assign(ctx, tx, p.to.ID, p.home, rbac.RoleRef{Builtin: p.role}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return f
}

// in runs fn in a committed transaction of the fixture's organisation.
func (f fixture) in(t *testing.T, fn func(ctx context.Context, tx pgx.Tx) error) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error { return fn(context.Background(), tx) })
}

// shift commits p's shift of type st on day of November in unit u's
// published roster and returns its ID.
func (f fixture) shift(t *testing.T, u org.Unit, p people.Person, st shifttype.Type, day int) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, u.ID, november)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: u.ID, Month: november, Loc: bangkok},
			november.Date(day), st, p, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		id = added[0].ID
		_, _, err = roster.Publish(ctx, tx, r.ID)
		return err
	})
	return id
}
