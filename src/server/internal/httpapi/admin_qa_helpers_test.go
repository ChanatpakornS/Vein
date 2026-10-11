package httpapi_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// shiftType commits an organisation-wide shift type of the organisation's
// track and returns its ID.
func (o rbacOrg) shiftType() string {
	o.t.Helper()
	*o.n++
	var st shifttype.Type
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		st, err = shifttype.Create(context.Background(), tx, shifttype.Fields{Code: fmt.Sprintf("T%d", *o.n), Label: "Probe",
			Start: 7 * 60, Length: 8 * 60, Colour: "#ffd700", TrackID: o.track.ID})
		return err
	})
	return st.ID
}

// member commits a secondary membership of person personID in unit unitID.
func (o rbacOrg) member(personID, unitID string) {
	o.t.Helper()
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		return people.AddSecondary(context.Background(), tx, personID, unitID)
	})
}

// shift commits a shift of person p on the first day of next month in Ward
// 5A's roster and returns its ID.
func (o rbacOrg) shift(p people.Person) string {
	o.t.Helper()
	typeID := o.shiftType()
	ctx := context.Background()
	var id string
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		st, err := shifttype.Get(ctx, tx, typeID)
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		loc, err := roster.Location(o.org.TimeZone)
		if err != nil {
			return err
		}
		m := roster.MonthAt(time.Now(), loc).Next()
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: o.ward.ID, Month: m, Loc: loc}, m.First(), st, p, "")
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, o.ward.ID, m)
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err == nil {
			id = added[0].ID
		}
		return err
	})
	return id
}

// listing commits an open listing of a new shift of person p, as shift
// makes it, and returns the listing's ID.
func (o rbacOrg) listing(p people.Person) string {
	o.t.Helper()
	shift := o.shift(p)
	var id string
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2)
			RETURNING id::text`, shift, p.ID).Scan(&id)
	})
	return id
}

// draft commits Ward 5A's roster for next month, a Draft unless it was
// published, and returns its ID.
func (o rbacOrg) draft() string {
	o.t.Helper()
	var id string
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		loc, err := roster.Location(o.org.TimeZone)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(context.Background(), tx, o.ward.ID, roster.MonthAt(time.Now(), loc).Next())
		id = r.ID
		return err
	})
	return id
}

// nextMonth is the month after this one in Bangkok, YYYY-MM.
func nextMonth(t *testing.T) string {
	t.Helper()
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	return roster.MonthAt(time.Now(), loc).Next().String()
}
