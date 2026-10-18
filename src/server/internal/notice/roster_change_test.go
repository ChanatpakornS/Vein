package notice_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-64: RosterChanged tells each active person that the roster changed,
// and the notice keeps the shift's date and shift type after the shift is
// removed; the database accepts no other payload on a cancellation.
func TestAC64ARosterChangeNoticeKeepsTheShift(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		shift := f.shiftIn(ctx, t, tx)
		told, err := notice.RosterChanged(ctx, tx, shift, []string{f.ann.ID, f.ben.ID, f.cat.ID})
		if err != nil || told != 2 {
			t.Fatalf("RosterChanged = %d, %v; want Ann and Ben told, not Cat, who is switched off", told, err)
		}
		if _, err := notice.About(ctx, tx, notice.KindTradeCancelled, shift, []string{f.ben.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM shifts WHERE id = $1", shift); err != nil {
			t.Fatal(err)
		}
		t.Run("AC-64/the notice names the removed shift's date and shift type", func(t *testing.T) {
			list, _, err := notice.List(ctx, tx, f.ann.ID)
			if err != nil || len(list) != 1 {
				t.Fatal(list, err)
			}
			want := notice.Shift{Date: f.roster.Month.Date(1), Code: "ช", Label: "ช", Unit: "Ward 5A"}
			if n := list[0]; n.Kind != notice.KindTradeCancelled || n.ShiftID != "" || n.RosterChange == nil || *n.RosterChange != want {
				t.Errorf("notice = %+v, want a cancellation keeping %+v", n, want)
			}
		})
		t.Run("AC-64/a plain cancellation has no roster change", func(t *testing.T) {
			list, _, err := notice.List(ctx, tx, f.ben.ID)
			if err != nil || len(list) != 2 {
				t.Fatal(list, err)
			}
			if changed := (list[0].RosterChange != nil) != (list[1].RosterChange != nil); !changed {
				t.Errorf("notices = %+v, want one roster change and one plain cancellation", list)
			}
		})
		return nil
	})
	for _, c := range []struct{ name, kind, payload string }{
		{"a cancellation whose payload is not a roster change", "trade.cancelled", `{"cause": "other", "date": "2026-11-01", "code": "ช", "label": "ช", "unit": "Ward 5A"}`},
		{"a roster change without the shift", "trade.cancelled", `{"cause": "roster_changed"}`},
		{"a payload on another kind", "trade.expired", `{"cause": "roster_changed", "date": "2026-11-01", "code": "ช", "label": "ช", "unit": "Ward 5A"}`},
	} {
		t.Run("AC-64/the database refuses "+c.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO notifications (person_id, kind, payload, push_state) VALUES ($1, $2, $3, 'none')`,
					f.ann.ID, c.kind, c.payload)
				return err
			})
			if !testdb.Violated(err, "23514", "notifications_payload_check") {
				t.Errorf("err = %v, want notifications_payload_check", err)
			}
		})
	}
}
