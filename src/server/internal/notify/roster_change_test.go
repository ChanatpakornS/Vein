package notify_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-64: the LINE message of a listing that a shift's removal cancelled
// names the shift's date and shift type, and says the roster changed,
// though the shift is gone by the time it is pushed.
func TestAC64TheLINEMessageOfARemovedShiftSaysTheRosterChanged(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := notice.RosterChanged(ctx, tx, f.shift, []string{f.ann.ID, f.cat.ID}); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM shifts WHERE id = $1", f.shift)
		return err
	})
	m := &linetest.Messenger{}
	f.push(t, m, time.Now())
	want := "ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวร ช 12 พ.ย. 2569 Ward 5A (Morning)"
	for _, p := range []string{f.ann.ID, f.cat.ID} {
		if got := m.To(f.lineOf[p]); len(got) != 1 || got[0].Text != want {
			t.Errorf("AC-64: messages to %s = %+v, want %q", p, got, want)
		}
	}
}
