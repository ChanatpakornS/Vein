package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// tradeRecord is what removing a traded shift must leave as it was
// (AC-63): the shift, its decisions, the trade quota's counts of the month
// for Ann and Cat, and the organisation's audit log.
type tradeRecord struct {
	shiftThere           bool
	decisions, events    int
	annTrades, catTrades int
}

// record reads shift shiftID's tradeRecord, committed.
func (tr trading) record(t *testing.T, shiftID string) tradeRecord {
	t.Helper()
	ctx := context.Background()
	loc, err := roster.Location(tr.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(tr.month.Year, tr.month.Month, 1, 0, 0, 0, 0, loc)
	to := from.AddDate(0, 1, 0)
	var rec tradeRecord
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM shifts WHERE id = $1)", shiftID).Scan(&rec.shiftThere); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM trade_decisions WHERE shift_id = $1", shiftID).Scan(&rec.decisions); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM audit_events").Scan(&rec.events); err != nil {
			return err
		}
		if rec.annTrades, err = trade.Trades(ctx, tx, tr.ann.ID, from, to, ""); err != nil {
			return err
		}
		rec.catTrades, err = trade.Trades(ctx, tx, tr.cat.ID, from, to, "")
		return err
	})
	return rec
}

// signedInAgain signs person personID in again, as a fresh session, and
// returns the browser.
func (tr trading) signedInAgain(t *testing.T, personID string) *client {
	t.Helper()
	var p people.Person
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Get(context.Background(), tx, personID)
		return err
	})
	return tr.signedIn(t, p)
}

// AC-63: a Roster Manager cannot remove a shift that changed hands through
// an approved trade; the shift, its decisions, the month's trade counts and
// the audit log stay as they were, even after the manager changed its
// holder.
func TestAC63AShiftTakenInATradeIsNotRemoved(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
		map[string]string{"requestId": cat.ID}, http.StatusOK)
	before := tr.record(t, tr.annShift.ID)
	if !before.shiftThere || before.decisions != 1 || before.annTrades != 1 || before.catTrades != 1 {
		t.Fatalf("before = %+v, want the shift with one approved trade for Ann and Cat", before)
	}
	t.Run("AC-63/the removal is refused with shift_traded", func(t *testing.T) {
		expectError(t, tr.manager.do(http.MethodDelete, "/api/v1/shifts/"+tr.annShift.ID, nil), http.StatusConflict, "shift_traded")
	})
	t.Run("AC-63/the shift, its decisions, the trade counts and the audit log are unchanged", func(t *testing.T) {
		if after := tr.record(t, tr.annShift.ID); after != before {
			t.Errorf("after = %+v, want %+v", after, before)
		}
	})
	t.Run("AC-63/a shift whose holder the manager changed since is still refused", func(t *testing.T) {
		tr.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+tr.annShift.ID,
			map[string]string{"date": tr.annShift.Date, "shiftTypeId": tr.morning.ID, "holderId": tr.ann.ID}, http.StatusOK)
		changed := tr.record(t, tr.annShift.ID)
		expectError(t, tr.manager.do(http.MethodDelete, "/api/v1/shifts/"+tr.annShift.ID, nil), http.StatusConflict, "shift_traded")
		if after := tr.record(t, tr.annShift.ID); after != changed || after.decisions != 1 || after.annTrades != 1 {
			t.Errorf("after = %+v, want %+v", after, changed)
		}
	})
	t.Run("AC-63/the database refuses the delete to the schema owner too", func(t *testing.T) {
		_, err := testdb.Admin(t).Exec(context.Background(), "DELETE FROM shifts WHERE id = $1", tr.annShift.ID)
		if !db.ConstraintViolated(err, "shifts_traded") {
			t.Errorf("DELETE as the owner = %v, want the shifts_traded refusal", err)
		}
	})
}

// AC-63: an emergency reassignment counts as changing hands.
func TestAC63AReassignedShiftIsNotRemoved(t *testing.T) {
	tr := setUpTrading(t)
	tr.toCutoff(t)
	// Sessions do not last five weeks: the approver and the manager sign
	// in again.
	paula := tr.signedIn(t, tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver))
	manager := tr.signedInAgain(t, tr.managerID)
	paula.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
		map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}, http.StatusOK)
	before := tr.record(t, tr.annShift.ID)
	expectError(t, manager.do(http.MethodDelete, "/api/v1/shifts/"+tr.annShift.ID, nil), http.StatusConflict, "shift_traded")
	if after := tr.record(t, tr.annShift.ID); after != before || after.decisions != 1 {
		t.Errorf("AC-63: after = %+v, want %+v", after, before)
	}
}

// AC-63: a shift that never changed hands is removed as before, a
// rejected request's decision with it.
func TestAC63AShiftThatNeverChangedHandsIsRemoved(t *testing.T) {
	tr := setUpTrading(t)
	l, dee := tr.listed(t, tr.catC, tr.catShift.ID, tr.deeC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject",
		map[string]string{"requestId": dee.ID, "reason": "Dee is needed in Surgery"}, http.StatusOK)
	for _, s := range []struct {
		name, id string
	}{{"AC-63/a shift with no decision is removed", tr.annShift.ID}, {"AC-63/a shift whose request was rejected is removed", tr.catShift.ID}} {
		t.Run(s.name, func(t *testing.T) {
			tr.manager.mustDo(http.MethodDelete, "/api/v1/shifts/"+s.id, nil, http.StatusNoContent)
			if rec := tr.record(t, s.id); rec.shiftThere || rec.decisions != 0 {
				t.Errorf("after = %+v, want the shift and its decisions gone", rec)
			}
		})
	}
}

// AC-63 through an import: a shift that changed hands and whose holder the
// manager later changed back (so it no longer shows as traded) is a
// conflict the preview lists, and the apply keeps it with its record.
func TestAC63AnImportListsAShiftThatChangedHandsAsAConflict(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
		map[string]string{"requestId": cat.ID}, http.StatusOK)
	tr.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+tr.annShift.ID,
		map[string]string{"date": tr.annShift.Date, "shiftTypeId": tr.morning.ID, "holderId": tr.ann.ID}, http.StatusOK)
	before := tr.record(t, tr.annShift.ID)
	file := rosterFile(t, tr.month.Days(), rosterLine{"N0001", nil}, rosterLine{"N0002", map[int]string{12: "ช"}})
	preview := tr.importRoster(t, tr.manager, file, false, tr.getRoster(t, tr.nobody).Revision)
	t.Run("AC-63/the preview lists the shift as a conflict, not a removal", func(t *testing.T) {
		if preview.RemovedCount != 0 || preview.ConflictCount != 1 || preview.Conflicts[0].ID != tr.annShift.ID {
			t.Errorf("preview = %+v", preview)
		}
	})
	got := tr.importRoster(t, tr.manager, file, true, preview.Revision)
	t.Run("AC-63/the apply keeps the shift, its decision and the trade counts", func(t *testing.T) {
		if !got.Applied || got.RemovedCount != 0 || got.ConflictCount != 1 {
			t.Errorf("result = %+v", got)
		}
		after := tr.record(t, tr.annShift.ID)
		after.events = before.events // the import itself is audited
		if after != before || !after.shiftThere || after.decisions != 1 {
			t.Errorf("after = %+v, want %+v", after, before)
		}
	})
}
