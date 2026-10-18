package httpapi

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// importState is what an import must leave as it was for a shift that
// changed hands (AC-63): the roster, as everyone reads it, the trade record, and
// the organisation's notices.
type importState struct {
	revision      int
	shifts        string
	rec           tradeRecord
	notifications int
}

func (tr trading) importState(t *testing.T, reader *client, shiftID string) importState {
	t.Helper()
	got := tr.getRoster(t, reader)
	s := importState{revision: got.Revision, rec: tr.record(t, shiftID)}
	for _, sh := range got.Shifts {
		s.shifts += sh.ID + ":" + sh.HolderID + ":" + sh.Date + ";"
	}
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM notifications").Scan(&s.notifications)
	})
	return s
}

// applyDroppingAnnsShift previews, as manager, a file that keeps only
// Cat's day-12 morning, and applies it with the preview's revision and
// fingerprint. It returns the preview and the apply's response.
func (tr trading) applyDroppingAnnsShift(t *testing.T, manager *client) (rosterImportResultBody, *http.Response) {
	t.Helper()
	file := rosterFile(t, tr.month.Days(), rosterLine{"N0001", nil}, rosterLine{"N0002", map[int]string{12: "ช"}})
	body := map[string]any{"file": file, "apply": false, "revision": tr.getRoster(t, manager).Revision}
	preview := decodeBody[rosterImportResultBody](t, manager.mustDo(http.MethodPost, tr.rosterPath(tr.ward.ID)+"/import", body, http.StatusOK))
	body["apply"], body["planFingerprint"] = true, preview.PlanFingerprint
	return preview, manager.do(http.MethodPost, tr.rosterPath(tr.ward.ID)+"/import", body)
}

// AC-63 through an import: a file that drops a shift taken in an approved
// trade, after the manager changed its holder back (so traded_at is
// cleared), lists the shift as a conflict in the preview, and the apply
// answers 200 and keeps the shift, its decision and the trade counts.
func TestAC63AnImportDroppingATradedShiftWhoseHolderChangedKeepsIt(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
		map[string]string{"requestId": cat.ID}, http.StatusOK)
	tr.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+tr.annShift.ID,
		map[string]string{"date": tr.annShift.Date, "shiftTypeId": tr.morning.ID, "holderId": tr.ann.ID}, http.StatusOK)
	before := tr.importState(t, tr.manager, tr.annShift.ID)
	if before.rec.decisions != 1 || before.rec.annTrades != 1 {
		t.Fatalf("before = %+v, want one approved trade", before)
	}
	preview, resp := tr.applyDroppingAnnsShift(t, tr.manager)
	t.Run("AC-63/the preview lists the shift as a conflict, not a removal", func(t *testing.T) {
		if preview.RemovedCount != 0 || len(preview.Removed) != 0 || preview.ConflictCount != 1 ||
			len(preview.Conflicts) != 1 || preview.Conflicts[0].ID != tr.annShift.ID {
			t.Errorf("preview = %+v", preview)
		}
	})
	t.Run("AC-63/the apply answers 200 and keeps the shift", func(t *testing.T) {
		got := decodeBody[rosterImportResultBody](t, qa133Body(t, resp, http.StatusOK))
		if !got.Applied || got.RemovedCount != 0 || got.ConflictCount != 1 || got.Conflicts[0].ID != tr.annShift.ID {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("AC-63/the roster, the trade record and the notices are unchanged", func(t *testing.T) {
		if after := tr.importState(t, tr.manager, tr.annShift.ID); after != before {
			t.Errorf("after = %+v, want %+v", after, before)
		}
	})
}

// AC-63 through an import: the same after an emergency reassignment whose
// holder the manager later changed back.
func TestAC63AnImportDroppingAReassignedShiftWhoseHolderChangedKeepsIt(t *testing.T) {
	tr := setUpTrading(t)
	tr.toCutoff(t)
	paula := tr.signedIn(t, tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver))
	manager := tr.signedInAgain(t, tr.managerID)
	paula.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
		map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}, http.StatusOK)
	manager.mustDo(http.MethodPut, "/api/v1/shifts/"+tr.annShift.ID,
		map[string]string{"date": tr.annShift.Date, "shiftTypeId": tr.morning.ID, "holderId": tr.ann.ID}, http.StatusOK)
	before := tr.importState(t, manager, tr.annShift.ID)
	if before.rec.decisions != 1 {
		t.Fatalf("before = %+v, want the reassignment", before)
	}
	preview, resp := tr.applyDroppingAnnsShift(t, manager)
	t.Run("AC-63/the preview lists the shift as a conflict, not a removal", func(t *testing.T) {
		if preview.RemovedCount != 0 || preview.ConflictCount != 1 || len(preview.Conflicts) != 1 ||
			preview.Conflicts[0].ID != tr.annShift.ID {
			t.Errorf("preview = %+v", preview)
		}
	})
	t.Run("AC-63/the apply answers 200 and keeps the shift", func(t *testing.T) {
		got := decodeBody[rosterImportResultBody](t, qa133Body(t, resp, http.StatusOK))
		if !got.Applied || got.RemovedCount != 0 || got.ConflictCount != 1 {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("AC-63/the roster, the trade record and the notices are unchanged", func(t *testing.T) {
		if after := tr.importState(t, manager, tr.annShift.ID); after != before {
			t.Errorf("after = %+v, want %+v", after, before)
		}
	})
}

// AC-63 through an import: a reassignment recorded between the preview,
// which listed the shift for removal, and the apply. The apply works the
// plan out again, finds the shift protected, and is refused (409
// roster_stale) with nothing changed; the delete the stale plan would have
// run is refused by migration 0023 as roster.ErrTraded, the shift_traded
// backstop.
func TestAC63AnImportApplyAfterADecisionRecordedSincePreviewIsRefused(t *testing.T) {
	tr := setUpTrading(t)
	file := rosterFile(t, tr.month.Days(), rosterLine{"N0001", nil}, rosterLine{"N0002", map[int]string{12: "ช"}})
	body := map[string]any{"file": file, "apply": false, "revision": tr.getRoster(t, tr.manager).Revision}
	preview := decodeBody[rosterImportResultBody](t, tr.manager.mustDo(http.MethodPost, tr.rosterPath(tr.ward.ID)+"/import", body, http.StatusOK))
	if preview.RemovedCount != 1 || preview.ConflictCount != 0 {
		t.Fatalf("preview = %+v, want Ann's untraded shift listed for removal", preview)
	}
	tr.exec(t, `INSERT INTO trade_decisions (shift_id, outcome, decided_by, holder_id, taker_id, reason, results)
		VALUES ($1, 'reassigned', $2, $3, $4, 'Ann is sick', '[]')`, tr.annShift.ID, tr.managerID, tr.ann.ID, tr.dee.ID)
	before := tr.importState(t, tr.manager, tr.annShift.ID)
	body["apply"], body["planFingerprint"] = true, preview.PlanFingerprint
	resp := tr.manager.do(http.MethodPost, tr.rosterPath(tr.ward.ID)+"/import", body)
	t.Run("AC-63/the apply is refused with 409", func(t *testing.T) {
		expectError(t, resp, http.StatusConflict, "roster_stale")
	})
	t.Run("AC-63/the roster, the trade record and the notices are unchanged", func(t *testing.T) {
		if after := tr.importState(t, tr.manager, tr.annShift.ID); after != before || !after.rec.shiftThere {
			t.Errorf("after = %+v, want %+v", after, before)
		}
	})
	t.Run("AC-63/removing the shift as the stale plan would is refused with ErrTraded", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
			return roster.Remove(context.Background(), tx, []string{tr.annShift.ID})
		})
		if !errors.Is(err, roster.ErrTraded) {
			t.Errorf("Remove = %v, want ErrTraded", err)
		}
	})
}

// AC-63 through an import: a traded shift that still shows as traded is a
// conflict the import leaves alone, and its record stays.
func TestAC63AnImportKeepsAShiftStillMarkedTraded(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
		map[string]string{"requestId": cat.ID}, http.StatusOK)
	before := tr.record(t, tr.annShift.ID)
	file := rosterFile(t, tr.month.Days(), rosterLine{"N0001", nil}, rosterLine{"N0002", map[int]string{12: "ช"}})
	got := tr.importRoster(t, tr.manager, file, true, tr.getRoster(t, tr.nobody).Revision)
	t.Run("AC-63/the traded shift is a conflict, not a removal", func(t *testing.T) {
		if !got.Applied || got.RemovedCount != 0 || got.ConflictCount != 1 || got.Conflicts[0].ID != tr.annShift.ID {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("AC-63/the shift, its decision and the trade counts stay", func(t *testing.T) {
		after := tr.record(t, tr.annShift.ID)
		after.events = before.events // the import itself is audited
		if after != before {
			t.Errorf("after = %+v, want %+v", after, before)
		}
	})
}

// qa133Body returns resp's body, failing the test unless resp is status.
func qa133Body(t *testing.T, resp *http.Response, status int) []byte {
	t.Helper()
	b := readBody(t, resp)
	if resp.StatusCode != status {
		t.Fatalf("response = %d %s, want %d", resp.StatusCode, b, status)
	}
	return b
}
