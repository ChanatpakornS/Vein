package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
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

// AC-14: a Roster Manager adds, changes and removes single shifts of a
// Draft; the first shift of a month makes its roster.
func TestAC14ARosterManagerEditsSingleShiftsOfADraft(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	if got := r.getRoster(t, r.manager); got.Status != "none" || got.ID != "" || got.Revision != 0 || !got.CanManage ||
		len(got.People) != 7 || len(got.Shifts) != 0 {
		t.Fatalf("roster before any shift = %+v; want none, with the ward's seven active members to roster", got)
	}
	night := r.addShift(t, r.ann, r.night, 1)
	draft := r.getRoster(t, r.manager)
	if draft.Status != "draft" || draft.ID == "" || draft.Revision != 2 || len(draft.Shifts) != 1 || draft.Shifts[0].ID != night.ID {
		t.Fatalf("roster after one shift = %+v", draft)
	}
	t.Run("AC-57/times are in the organisation's time zone", func(t *testing.T) {
		if got := night.StartsAt.Format(time.RFC3339); got != r.month.Date(1)+"T20:00:00+07:00" {
			t.Errorf("startsAt = %s", got)
		}
		if got := night.EndsAt.Format(time.RFC3339); got != r.month.Date(2)+"T08:00:00+07:00" {
			t.Errorf("endsAt = %s", got)
		}
		if got := draft.Shifts[0].StartsAt.Format(time.RFC3339); got != r.month.Date(1)+"T20:00:00+07:00" {
			t.Errorf("the roster's startsAt = %s", got)
		}
		if draft.TimeZone != "Asia/Bangkok" {
			t.Errorf("timeZone = %q", draft.TimeZone)
		}
		org := decodeBody[orgBody](t, r.staff.mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK))
		if org.TimeZone != "Asia/Bangkok" {
			t.Errorf("org timeZone = %q", org.TimeZone)
		}
	})
	t.Run("AC-15/the minimum rank defaults to the holder's rank and can be set", func(t *testing.T) {
		if night.MinRankID != r.ann.RankID {
			t.Errorf("minRankId = %s, want Ann's rank %s", night.MinRankID, r.ann.RankID)
		}
		senior := decodeBody[shiftBody](t, r.manager.mustDo(http.MethodPost, r.rosterPath(r.ward.ID)+"/shifts", map[string]string{
			"date": r.month.Date(3), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID, "minRankId": r.track.Ranks[1].ID,
		}, http.StatusCreated))
		if senior.MinRankID != r.track.Ranks[1].ID {
			t.Errorf("minRankId = %s, want the senior rank", senior.MinRankID)
		}
	})
	t.Run("AC-14/a shift changes its type, date and holder", func(t *testing.T) {
		changed := decodeBody[shiftBody](t, r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+night.ID, map[string]string{
			"date": r.month.Date(4), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID,
		}, http.StatusOK))
		if changed.Date != r.month.Date(4) || changed.ShiftTypeID != r.morning.ID || changed.HolderID != r.cat.ID ||
			changed.MinRankID != r.cat.RankID || changed.StartsAt.Hour() != 8 {
			t.Errorf("changed = %+v", changed)
		}
	})
	t.Run("AC-14/a change that changes nothing records nothing", func(t *testing.T) {
		before, revision := r.auditCount(t), r.getRoster(t, r.manager).Revision
		// IDs in upper case name the same shift, type and holder.
		same := decodeBody[shiftBody](t, r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+strings.ToUpper(night.ID), map[string]string{
			"date": r.month.Date(4), "shiftTypeId": strings.ToUpper(r.morning.ID), "holderId": strings.ToUpper(r.cat.ID),
			"minRankId": strings.ToUpper(r.cat.RankID),
		}, http.StatusOK))
		if same.ID != night.ID || same.HolderID != r.cat.ID || same.MinRankID != r.cat.RankID {
			t.Errorf("unchanged = %+v", same)
		}
		if n := r.auditCount(t); n != before {
			t.Errorf("audit events %d → %d after a change that changed nothing", before, n)
		}
		if got := r.getRoster(t, r.manager).Revision; got != revision {
			t.Errorf("revision %d → %d after a change that changed nothing", revision, got)
		}
	})
	t.Run("AC-14/a shift is removed", func(t *testing.T) {
		r.manager.mustDo(http.MethodDelete, "/api/v1/shifts/"+night.ID, nil, http.StatusNoContent)
		expectError(t, r.manager.do(http.MethodDelete, "/api/v1/shifts/"+night.ID, nil), http.StatusNotFound, "not_found")
		expectError(t, r.manager.do(http.MethodPut, "/api/v1/shifts/"+night.ID, map[string]string{
			"date": r.month.Date(4), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID,
		}), http.StatusNotFound, "not_found")
		if got := r.getRoster(t, r.manager); len(got.Shifts) != 1 || got.Revision != 5 {
			t.Errorf("roster = %+v; want one shift left at revision 5", got)
		}
	})
	t.Run("AC-50/each change is audited under the ward", func(t *testing.T) {
		created := r.events(t, "roster.created")
		if len(created) != 1 || created[0].TargetLabel != "Ward 5A "+r.month.String() || created[0].ScopeUnitID != r.ward.ID ||
			created[0].After["status"] != "draft" {
			t.Errorf("roster.created = %+v", created)
		}
		added, updated, deleted := r.events(t, "shift.created"), r.events(t, "shift.updated"), r.events(t, "shift.deleted")
		if len(added) != 2 || added[0].TargetLabel != "Ann "+r.month.Date(1)+" ด" || added[0].After["holderId"] != r.ann.ID ||
			added[0].ScopeUnitID != r.ward.ID || added[0].ActorPersonID != r.managerID {
			t.Errorf("shift.created = %+v", added)
		}
		if len(updated) != 1 || updated[0].Before["holderId"] != r.ann.ID || updated[0].After["holderId"] != r.cat.ID ||
			updated[0].After["date"] != r.month.Date(4) {
			t.Errorf("shift.updated = %+v", updated)
		}
		if len(deleted) != 1 || deleted[0].Before["shiftTypeId"] != r.morning.ID || deleted[0].After != nil ||
			deleted[0].TargetLabel != "Cat "+r.month.Date(4)+" ช" {
			t.Errorf("shift.deleted = %+v", deleted)
		}
	})
}

// AC-13 and AC-15: a shift goes only to an active member of the unit, of a
// type of their track that applies there, on a day of the month, and never
// over another shift of theirs.
func TestAC13AShiftIsCheckedBeforeItIsSaved(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	ctx := context.Background()
	var medicine track.Track
	var early, elsewhere, theirs shifttype.Type
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		if medicine, err = track.Create(ctx, tx, "Medicine", []string{"Intern"}); err != nil {
			return err
		}
		if theirs, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Ward round", Start: 8 * 60, Length: 4 * 60,
			Colour: "#00aa00", TrackID: medicine.ID}); err != nil {
			return err
		}
		if early, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช7", Label: "Early", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffee00", TrackID: r.track.ID}); err != nil {
			return err
		}
		other, err := org.AddUnit(ctx, tx, r.org.RootUnitID, "Medicine")
		if err != nil {
			return err
		}
		elsewhere, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "บ", Label: "Evening", Start: 16 * 60, Length: 8 * 60,
			Colour: "#ff8800", TrackID: r.track.ID, UnitID: other.ID})
		return err
	})
	gone := r.addPerson(t, "N0009", "Gone", r.ward.ID)
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		_, err := people.SetActive(ctx, tx, gone.ID, false)
		return err
	})
	r.addShift(t, r.ann, r.night, 1) // 20:00 on the 1st to 08:00 on the 2nd
	shifts := r.rosterPath(r.ward.ID) + "/shifts"
	before := r.auditCount(t)
	for _, c := range []struct {
		name   string
		body   map[string]string
		status int
		code   string
	}{
		{"AC-13/someone who is not a member of the unit", map[string]string{"holderId": r.dee.ID}, http.StatusUnprocessableEntity, "not_member"},
		{"AC-13/someone switched off", map[string]string{"holderId": gone.ID}, http.StatusConflict, "holder_inactive"},
		{"AC-15/a type of another track", map[string]string{"shiftTypeId": theirs.ID}, http.StatusUnprocessableEntity, "shift_type_wrong_track"},
		{"AC-13/a type of another unit", map[string]string{"shiftTypeId": elsewhere.ID}, http.StatusUnprocessableEntity, "shift_type_not_here"},
		{"AC-13/a day outside the month", map[string]string{"date": r.month.Next().First()}, http.StatusUnprocessableEntity, "date_invalid"},
		{"AC-13/an early shift that starts before the night ends", map[string]string{"date": r.month.Date(2), "shiftTypeId": early.ID,
			"holderId": r.ann.ID}, http.StatusConflict, "shift_overlap"},
		{"AC-13/the same shift in upper case overlaps too", map[string]string{"date": r.month.Date(1), "shiftTypeId": strings.ToUpper(r.night.ID),
			"holderId": strings.ToUpper(r.ann.ID)}, http.StatusConflict, "shift_overlap"},
		{"AC-15/a minimum rank of another track", map[string]string{"minRankId": medicine.Ranks[0].ID}, http.StatusUnprocessableEntity, "rank_not_in_track"},
		{"AC-58/a holder who does not exist", map[string]string{"holderId": "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"}, http.StatusNotFound, "not_found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := map[string]string{"date": r.month.Date(10), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID}
			for k, v := range c.body {
				body[k] = v
			}
			expectError(t, r.manager.do(http.MethodPost, shifts, body), c.status, c.code)
		})
	}
	if n := r.auditCount(t); n != before {
		t.Errorf("audit events %d → %d after refused shifts", before, n)
	}
	t.Run("AC-13/a month is YYYY-MM when a shift is added", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodPost, "/api/v1/units/"+r.ward.ID+"/rosters/2026-13/shifts", map[string]string{
			"date": r.month.Date(10), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID,
		}), http.StatusUnprocessableEntity, "month_invalid")
	})
	t.Run("AC-13/a morning starting as the night ends does not overlap it", func(t *testing.T) {
		r.manager.mustDo(http.MethodPost, shifts, map[string]string{"date": r.month.Date(2), "shiftTypeId": r.morning.ID,
			"holderId": r.ann.ID}, http.StatusCreated)
	})
	t.Run("AC-13/a shift of another unit's roster counts as an overlap", func(t *testing.T) {
		r.assign(t, r.managerID, r.surgery.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
			return people.AddSecondary(ctx, tx, r.ann.ID, r.surgery.ID)
		})
		expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.surgery.ID)+"/shifts", map[string]string{
			"date": r.month.Date(1), "shiftTypeId": r.night.ID, "holderId": r.ann.ID,
		}), http.StatusConflict, "shift_overlap")
	})
	t.Run("AC-13/a change that would overlap is refused too", func(t *testing.T) {
		cats := r.addShift(t, r.cat, r.morning, 5)
		r.addShift(t, r.cat, r.night, 6)
		before := r.auditCount(t)
		expectError(t, r.manager.do(http.MethodPut, "/api/v1/shifts/"+cats.ID, map[string]string{
			"date": r.month.Date(7), "shiftTypeId": early.ID, "holderId": r.cat.ID,
		}), http.StatusConflict, "shift_overlap")
		if n := r.auditCount(t); n != before {
			t.Errorf("audit events %d → %d after a refused change", before, n)
		}
	})
	t.Run("AC-13/a change does not overlap the shift it changes", func(t *testing.T) {
		cats := r.addShift(t, r.cat, r.morning, 12)
		moved := decodeBody[shiftBody](t, r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+strings.ToUpper(cats.ID), map[string]string{
			"date": r.month.Date(12), "shiftTypeId": early.ID, "holderId": r.cat.ID,
		}, http.StatusOK))
		if moved.ShiftTypeID != early.ID || moved.StartsAt.Hour() != 7 {
			t.Errorf("moved = %+v", moved)
		}
	})
}

// AC-13: every roster write takes the organisation's lock before it checks
// for overlaps, so a shift another transaction is writing, in another unit's
// roster, is seen once that transaction commits.
func TestAC13AShiftWaitsForAnotherRosterWriteBeforeItChecksOverlaps(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	ctx := context.Background()
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		return people.AddSecondary(ctx, tx, r.ann.ID, r.surgery.ID)
	})
	holder := testdb.BeginInOrg(t, r.pool, r.org.ID, pgx.ReadCommitted)
	if err := org.LockOrg(ctx, holder); err != nil {
		t.Fatal(err)
	}
	tree, err := org.LoadTree(ctx, holder)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := roster.Location(r.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	ann, err := people.Get(ctx, holder, r.ann.ID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := roster.Build(roster.Place{Tree: tree, UnitID: r.surgery.ID, Month: r.month, Loc: loc}, r.month.Date(8), r.night, ann, "")
	if err != nil {
		t.Fatal(err)
	}
	surgery, _, err := roster.Ensure(ctx, holder, r.surgery.ID, r.month)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := roster.Add(ctx, holder, surgery, []roster.NewShift{s}); err != nil {
		t.Fatal(err)
	}
	holderPID := testdb.BackendPID(t, holder)

	resp, done := make(chan *http.Response, 1), make(chan error, 1)
	go func() {
		resp <- r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/shifts", map[string]string{
			"date": r.month.Date(8), "shiftTypeId": r.night.ID, "holderId": r.ann.ID,
		})
		done <- nil
	}()
	testdb.WaitUntilWaitingOn(t, r.pool, lockWaiter(t, r.pool, holderPID, done), holderPID, done)
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	expectError(t, <-resp, http.StatusConflict, "shift_overlap")
	if got := r.getRoster(t, r.manager); got.Status != "none" || len(got.Shifts) != 0 {
		t.Errorf("Ward 5A's roster = %+v, want none: the refused shift made no roster", got)
	}
}

// lockWaiter returns the backend that is taking the organisation's lock
// (org.LockOrg) and cannot until backend holder ends, directly or through
// other backends. It fails the test if done delivers first, or after 30
// seconds.
func lockWaiter(t *testing.T, pool *db.AppPool, holder int32, done <-chan error) int32 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		var pids []int32
		err := pool.QueryRow(ctx, `
			WITH RECURSIVE waiting (pid) AS (
			    SELECT a.pid FROM pg_stat_activity a WHERE $1::int4 = ANY (pg_blocking_pids(a.pid))
			    UNION
			    SELECT a.pid FROM pg_stat_activity a JOIN waiting w ON w.pid = ANY (pg_blocking_pids(a.pid))
			)
			SELECT coalesce(array_agg(a.pid), '{}') FROM pg_stat_activity a JOIN waiting USING (pid)
			WHERE a.query LIKE 'UPDATE orgs SET id = id%'`, holder).Scan(&pids)
		if err != nil {
			t.Fatalf("find the backend waiting for the organisation's lock: %v", err)
		}
		if len(pids) > 0 {
			return pids[0]
		}
		select {
		case err := <-done:
			t.Fatalf("the request finished (error %v) without waiting for the organisation's lock", err)
		case <-ctx.Done():
			t.Fatal("the request did not wait for the organisation's lock within 30 seconds")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// AC-14: the roster shows to the unit's members and to whoever holds
// roster.view there; a Draft only to whoever holds roster.manage.
func TestAC14ADraftIsShownOnlyToRosterManagers(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 3)
	for _, c := range []struct {
		name string
		who  *client
	}{{"AC-14/a member of the ward with no role", r.nobody}, {"AC-14/an Approver of Surgery", r.approver}} {
		t.Run(c.name+" sees a Draft as no roster", func(t *testing.T) {
			got := r.getRoster(t, c.who)
			if got.Status != "none" || got.ID != "" || got.Revision != 0 || got.CanManage || len(got.Shifts) != 0 || len(got.People) != 0 {
				t.Errorf("roster = %+v", got)
			}
		})
	}
	t.Run("AC-14/someone of another unit with no role is refused", func(t *testing.T) {
		expectError(t, r.signedIn(t, r.dee).do(http.MethodGet, r.rosterPath(r.ward.ID), nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-14/someone of another unit with roster.view there reads it", func(t *testing.T) {
		viewer := r.addPerson(t, "V0001", "Vic", r.surgery.ID)
		r.assign(t, viewer.ID, r.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, r.staffed, "Roster viewer", rbac.ViewRoster)})
		if got := r.getRoster(t, r.signedIn(t, viewer)); got.Status != "none" || got.CanManage {
			t.Errorf("roster = %+v", got)
		}
	})
	t.Run("AC-14/an Org Admin manages it", func(t *testing.T) {
		if got := r.getRoster(t, r.admin); got.Status != "draft" || !got.CanManage || len(got.Shifts) != 1 {
			t.Errorf("roster = %+v", got)
		}
	})
	t.Run("AC-06/a Roster Manager of the ward does not manage Surgery's", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.surgery.ID)+"/shifts", map[string]string{
			"date": r.month.Date(1), "shiftTypeId": r.morning.ID, "holderId": r.dee.ID,
		}), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-13/a month is YYYY-MM", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodGet, "/api/v1/units/"+r.ward.ID+"/rosters/2026-13", nil),
			http.StatusUnprocessableEntity, "month_invalid")
	})
	t.Run("AC-14/a unit ID in upper case names the same roster", func(t *testing.T) {
		got := decodeBody[rosterBody](t, r.manager.mustDo(http.MethodGet, r.rosterPath(strings.ToUpper(r.ward.ID)), nil, http.StatusOK))
		if got.UnitID != r.ward.ID || got.Status != "draft" || len(got.Shifts) != 1 {
			t.Errorf("roster = %+v", got)
		}
	})
}

// AC-58: another organisation's units, shifts and people read as missing.
func TestAC58AnotherOrganisationsRostersReadAsMissing(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	theirs := other.addShift(t, other.ann, other.morning, 2)
	expectError(t, r.admin.do(http.MethodGet, r.rosterPath(other.ward.ID), nil), http.StatusNotFound, "not_found")
	expectError(t, r.admin.do(http.MethodPost, r.rosterPath(other.ward.ID)+"/shifts", map[string]string{
		"date": r.month.Date(1), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID,
	}), http.StatusNotFound, "not_found")
	expectError(t, r.admin.do(http.MethodPut, "/api/v1/shifts/"+theirs.ID, map[string]string{
		"date": r.month.Date(1), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID,
	}), http.StatusNotFound, "not_found")
	expectError(t, r.admin.do(http.MethodDelete, "/api/v1/shifts/"+theirs.ID, nil), http.StatusNotFound, "not_found")
	for _, c := range []struct{ name, field, id string }{
		{"AC-58/another organisation's holder", "holderId", other.ann.ID},
		{"AC-58/another organisation's shift type", "shiftTypeId", other.morning.ID},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := map[string]string{"date": r.month.Date(1), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID}
			body[c.field] = c.id
			expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/shifts", body), http.StatusNotFound, "not_found")
		})
	}
	if got := other.getRoster(t, other.manager); len(got.Shifts) != 1 || strings.Contains(got.Shifts[0].HolderID, r.ann.ID) {
		t.Errorf("their roster = %+v, want it untouched", got)
	}
}

// AC-14: a change or removal of a shift by someone who holds roster.manage
// nowhere is refused before it takes the organisation's lock, so they
// cannot hold up the writes that wait on it.
func TestAC14AShiftEditWithoutRosterManageAnywhereTakesNoLock(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	night := r.addShift(t, r.ann, r.night, 1)
	for _, c := range []struct {
		name   string
		method string
		body   any
	}{
		{"AC-14/a change", http.MethodPut, map[string]string{"date": r.month.Date(2), "shiftTypeId": r.night.ID, "holderId": r.ann.ID}},
		{"AC-14/a removal", http.MethodDelete, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			holder := testdb.BeginInOrg(t, r.pool, r.org.ID, pgx.ReadCommitted)
			t.Cleanup(func() { _ = holder.Rollback(ctx) })
			if err := org.LockOrg(ctx, holder); err != nil {
				t.Fatal(err)
			}
			holderPID := testdb.BackendPID(t, holder)
			done := make(chan *http.Response, 1)
			go func() { done <- r.staff.do(c.method, "/api/v1/shifts/"+night.ID, c.body) }()
			expectError(t, finishedWithoutWaitingOn(t, r.pool, holderPID, done), http.StatusForbidden, "forbidden")
		})
	}
	if got := r.getRoster(t, r.manager); len(got.Shifts) != 1 || got.Shifts[0].Date != r.month.Date(1) {
		t.Errorf("roster = %+v, want Ann's night untouched", got)
	}
}

// finishedWithoutWaitingOn returns the response done delivers. It fails the
// test if, before then, some backend waits for a lock that backend holder
// holds, or after 30 seconds.
func finishedWithoutWaitingOn(t *testing.T, pool *db.AppPool, holder int32, done <-chan *http.Response) *http.Response {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case resp := <-done:
			return resp
		default:
		}
		var waiting bool
		err := pool.QueryRow(context.Background(),
			"SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1::int4 = ANY (pg_blocking_pids(pid)))", holder).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			t.Fatal("the request waits for the organisation's lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the request did not finish within 30 seconds")
	return nil
}

// AC-13: a shift body whose holderId or shiftTypeId is missing or not an
// ID, or whose minRankId is not one, is a bad request, and changes nothing.
func TestAC13AShiftBodyWithAMissingOrMalformedIDIsABadRequest(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	night := r.addShift(t, r.ann, r.night, 1)
	before := r.auditCount(t)
	for _, c := range []struct {
		name string
		body map[string]string
	}{
		{"AC-13/no holder", map[string]string{"holderId": ""}},
		{"AC-13/no shift type", map[string]string{"shiftTypeId": ""}},
		{"AC-13/a holder that is not an ID", map[string]string{"holderId": "ann"}},
		{"AC-13/the nil ID as the holder", map[string]string{"holderId": "00000000-0000-0000-0000-000000000000"}},
		{"AC-13/a shift type that is not an ID", map[string]string{"shiftTypeId": "night"}},
		{"AC-13/a minimum rank that is not an ID", map[string]string{"minRankId": "senior"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := map[string]string{"date": r.month.Date(10), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID}
			for k, v := range c.body {
				body[k] = v
			}
			expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/shifts", body), http.StatusBadRequest, "bad_request")
			expectError(t, r.manager.do(http.MethodPut, "/api/v1/shifts/"+night.ID, body), http.StatusBadRequest, "bad_request")
		})
	}
	if n := r.auditCount(t); n != before {
		t.Errorf("refused edits recorded %d audit events", n-before)
	}
	if got := r.getRoster(t, r.manager); len(got.Shifts) != 1 || got.Shifts[0].HolderID != r.ann.ID || got.Shifts[0].Date != r.month.Date(1) {
		t.Errorf("roster = %+v, want only Ann's night, untouched", got)
	}
}

// AC-57: a published roster's publishedAt is in the organisation's time
// zone, as its shifts' times are.
func TestAC57PublishedAtIsInTheOrganisationsTimeZone(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.night, 1)
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			"UPDATE rosters SET status = 'published', published_at = now() WHERE unit_id = $1 AND month = $2::date",
			r.ward.ID, r.month.First())
		return err
	})
	got := decodeBody[map[string]any](t, r.staff.mustDo(http.MethodGet, r.rosterPath(r.ward.ID), nil, http.StatusOK))
	at, _ := got["publishedAt"].(string)
	if got["status"] != "published" || !strings.HasSuffix(at, "+07:00") {
		t.Errorf("status %v, publishedAt %q; want published, in Asia/Bangkok (+07:00)", got["status"], at)
	}
}

// AC-14: the session names the units whose rosters the person sees as a
// member, home first, so the app opens their roster.
func TestAC14TheSessionNamesThePersonsUnits(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		return people.AddSecondary(context.Background(), tx, r.cat.ID, r.surgery.ID)
	})
	got := decodeBody[sessionBody](t, r.signedIn(t, r.cat).mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK))
	if len(got.Units) != 2 || got.Units[0] != r.ward.ID || got.Units[1] != r.surgery.ID {
		t.Errorf("units = %v, want Ward 5A, then Surgery", got.Units)
	}
}

// AC-14: the session's units list the home unit first, when there is one,
// then the secondary units in their order, each unit once.
func TestAC14TheSessionListsEachUnitOnceHomeFirst(t *testing.T) {
	tests := []struct {
		name string
		p    people.Person
		want []string
	}{
		{"home then secondaries", people.Person{HomeUnitID: "h", SecondaryUnitIDs: []string{"a", "b"}}, []string{"h", "a", "b"}},
		{"home also secondary", people.Person{HomeUnitID: "b", SecondaryUnitIDs: []string{"a", "b"}}, []string{"b", "a"}},
		{"no home unit", people.Person{SecondaryUnitIDs: []string{"a", "b"}}, []string{"a", "b"}},
		{"repeated secondary", people.Person{SecondaryUnitIDs: []string{"a", "a"}}, []string{"a"}},
		{"no units", people.Person{}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sessionUnits(tt.p)
			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("sessionUnits = %#v, want %#v", got, tt.want)
			}
		})
	}
}
