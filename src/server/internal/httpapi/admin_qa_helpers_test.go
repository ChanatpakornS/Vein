package httpapi_test

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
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
