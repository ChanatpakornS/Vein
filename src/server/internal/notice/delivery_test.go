package notice_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// pushStates returns how many of person personID's notices of kind are in
// each push state.
func pushStates(ctx context.Context, t *testing.T, tx pgx.Tx, personID string, kind notice.Kind) map[string]int {
	t.Helper()
	rows, err := tx.Query(ctx, "SELECT push_state, count(*)::int FROM notifications WHERE person_id = $1 AND kind = $2 GROUP BY 1",
		personID, string(kind))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			t.Fatal(err)
		}
		got[state] = n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

// AC-47, AC-48: LINE carries every kind of notice but a withdrawal and a
// Roster Manager's flag, which stay in the app.
func TestAC47AC48WhichNoticesLINECarries(t *testing.T) {
	for _, c := range []struct {
		kind notice.Kind
		line bool
	}{
		{notice.KindRosterPublished, true}, {notice.KindTradeRequested, true}, {notice.KindTradePicked, true},
		{notice.KindTradeApproved, true}, {notice.KindTradeRejected, true}, {notice.KindTradeDeclined, true},
		{notice.KindTradeCancelled, true}, {notice.KindTradeExpired, true}, {notice.KindTradeFYI, true},
		{notice.KindShiftReassigned, true}, {notice.KindTradeReminder, true}, {notice.KindDigest, true},
		{notice.KindTradeWithdrawn, false}, {notice.KindShiftFlagged, false},
	} {
		name := "AC-47/" + string(c.kind) + " goes through LINE"
		if !c.line {
			name = "AC-48/" + string(c.kind) + " stays in the app"
		}
		t.Run(name, func(t *testing.T) {
			if got := c.kind.ByLINE(); got != c.line {
				t.Errorf("ByLINE = %v, want %v", got, c.line)
			}
		})
	}
}

// AC-47, AC-48: a notice LINE carries waits to be pushed; a withdrawal
// does not, and the database refuses one that would.
func TestAC48AWithdrawalIsNeverQueuedForLINE(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		shift := f.shiftIn(ctx, t, tx)
		for _, k := range []notice.Kind{notice.KindTradeRequested, notice.KindTradeWithdrawn} {
			if _, err := notice.About(ctx, tx, k, shift, []string{f.ann.ID}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := notice.RosterPublished(ctx, tx, f.roster.ID); err != nil {
			t.Fatal(err)
		}
		t.Run("AC-47/a request waits for LINE", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindTradeRequested); got["pending"] != 1 || len(got) != 1 {
				t.Errorf("push states = %v, want one pending", got)
			}
		})
		t.Run("AC-47/a published roster waits for LINE", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindRosterPublished); got["pending"] != 1 || len(got) != 1 {
				t.Errorf("push states = %v, want one pending", got)
			}
		})
		t.Run("AC-48/a withdrawal stays in the app", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindTradeWithdrawn); got["none"] != 1 || len(got) != 1 {
				t.Errorf("push states = %v, want one in-app only", got)
			}
		})
		return nil
	})
	t.Run("AC-48/the database refuses a withdrawal queued for LINE", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO notifications (person_id, kind, push_state) VALUES ($1, 'trade.withdrawn', 'pending')`,
				f.ann.ID)
			return err
		})
		if !testdb.Violated(err, "23514", "notifications_in_app_only") {
			t.Errorf("err = %v, want notifications_in_app_only", err)
		}
	})
}

// AC-49: a digest names its first MaxDigested listings' shifts and counts
// them all; it is given only to an active person, and only with something
// to list.
func TestAC49ADigestNamesTheFirstShiftsAndCountsThemAll(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		shift := f.shiftIn(ctx, t, tx)
		ids := make([]string, notice.MaxDigested+2)
		for i := range ids {
			ids[i] = shift
		}
		given, err := notice.Digest(ctx, tx, f.ann.ID, ids)
		if err != nil || !given {
			t.Fatalf("Digest = %v, %v; want given", given, err)
		}
		list, unread, err := notice.List(ctx, tx, f.ann.ID)
		if err != nil || unread != 1 || len(list) != 1 {
			t.Fatalf("List = %+v, %d, %v", list, unread, err)
		}
		n := list[0]
		t.Run("AC-49/it counts every listing", func(t *testing.T) {
			if n.Kind != notice.KindDigest || n.Count != notice.MaxDigested+2 || n.ShiftID != "" {
				t.Errorf("notice = %+v", n)
			}
		})
		t.Run("AC-49/it names the first ten", func(t *testing.T) {
			named, total, err := notice.DigestShifts(ctx, tx, n.ID)
			if err != nil || total != notice.MaxDigested+2 || len(named) != notice.MaxDigested {
				t.Errorf("DigestShifts = %d named, %d, %v", len(named), total, err)
			}
		})
		t.Run("AC-49/it waits for LINE", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindDigest); got["pending"] != 1 {
				t.Errorf("push states = %v", got)
			}
		})
		t.Run("AC-49/nothing to list gives no digest", func(t *testing.T) {
			if given, err := notice.Digest(ctx, tx, f.ben.ID, nil); err != nil || given {
				t.Errorf("Digest = %v, %v", given, err)
			}
		})
		t.Run("AC-49/an inactive person gets no digest", func(t *testing.T) {
			if given, err := notice.Digest(ctx, tx, f.cat.ID, ids); err != nil || given {
				t.Errorf("Digest = %v, %v", given, err)
			}
		})
		t.Run("AC-58/another organisation's person gets no digest", func(t *testing.T) {
			if given, err := notice.Digest(ctx, tx, other.ann.ID, ids); err != nil || given {
				t.Errorf("Digest = %v, %v", given, err)
			}
		})
		t.Run("AC-49/a notice that is not a digest names nothing", func(t *testing.T) {
			if _, err := notice.About(ctx, tx, notice.KindTradeRequested, shift, []string{f.dee.ID}); err != nil {
				t.Fatal(err)
			}
			l, _, err := notice.List(ctx, tx, f.dee.ID)
			if err != nil || len(l) != 1 {
				t.Fatal(l, err)
			}
			if named, total, err := notice.DigestShifts(ctx, tx, l[0].ID); err != nil || named != nil || total != 0 {
				t.Errorf("DigestShifts = %v, %d, %v", named, total, err)
			}
		})
		return nil
	})
	t.Run("AC-49/the database refuses a digest without its payload", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO notifications (person_id, kind, push_state) VALUES ($1, 'digest.daily', 'pending')`,
				f.ann.ID)
			return err
		})
		if !testdb.Violated(err, "23514", "notifications_payload_check") {
			t.Errorf("err = %v, want notifications_payload_check", err)
		}
	})
}
