package httpapi_test

// QA acceptance tests for VEIN-043 (AC-13, AC-14, AC-15, AC-57, with AC-58
// for the routes it adds), black-box through the exported server over real
// HTTP.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// qaRoster is a roster as the API answers it.
type qaRoster struct {
	ID          string     `json:"id"`
	UnitID      string     `json:"unitId"`
	Month       string     `json:"month"`
	Status      string     `json:"status"`
	Revision    int        `json:"revision"`
	PublishedAt *time.Time `json:"publishedAt"`
	TimeZone    string     `json:"timeZone"`
	CanManage   bool       `json:"canManage"`
	People      []struct {
		ID     string `json:"id"`
		Member bool   `json:"member"`
	} `json:"people"`
	Shifts []qaShift `json:"shifts"`
}

// qaShift is a shift as the API answers it, with its times as sent.
type qaShift struct {
	ID          string `json:"id"`
	Date        string `json:"date"`
	ShiftTypeID string `json:"shiftTypeId"`
	HolderID    string `json:"holderId"`
	MinRankID   string `json:"minRankId"`
	StartsAt    string `json:"startsAt"`
	EndsAt      string `json:"endsAt"`
}

// rosterWorld is an rbacOrg (Hospital → {Surgery → Ward 5A, Medicine}) with
// a morning (08:00, 8 h), an early (07:00, 8 h) and a night (20:00, 12 h)
// shift type of its track, Ann and Cat at home in Ward 5A, Med at home in
// Medicine, a Roster Manager of Ward 5A signed in as mgr, and month, the
// month after this one in the organisation's time zone.
type rosterWorld struct {
	rbacOrg
	morning, early, night string
	ann, cat, med         people.Person
	mgrID, mgr            string
	month                 roster.Month
}

func newRosterWorld(t *testing.T, o rbacOrg) rosterWorld {
	t.Helper()
	w := rosterWorld{rbacOrg: o}
	w.morning = o.typeAt("M", 8*60, 8*60)
	w.early = o.typeAt("E", 7*60, 8*60)
	w.night = o.typeAt("N", 20*60, 12*60)
	w.ann = o.person("Ann", o.ward.ID)
	w.cat = o.person("Cat", o.ward.ID)
	w.med = o.person("Med", o.medicine.ID)
	var mgr people.Person
	mgr, w.mgr = o.with("Rosa", o.ward.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
	w.mgrID = mgr.ID
	loc, err := roster.Location(o.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	w.month = roster.MonthAt(time.Now(), loc).Next()
	return w
}

// typeAt commits an organisation-wide shift type of the track starting
// start minutes after midnight for length minutes, and returns its ID.
func (o rbacOrg) typeAt(code string, start, length int) string {
	o.t.Helper()
	var st shifttype.Type
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		st, err = shifttype.Create(context.Background(), tx, shifttype.Fields{Code: code, Label: "Type " + code,
			Start: start, Length: length, Colour: "#336699", TrackID: o.track.ID})
		return err
	})
	return st.ID
}

func rosterURL(unitID string, m roster.Month) string {
	return "/api/v1/units/" + unitID + "/rosters/" + m.String()
}

func shiftJSON(date, typeID, holderID string) string {
	return fmt.Sprintf(`{"date":%q,"shiftTypeId":%q,"holderId":%q}`, date, typeID, holderID)
}

// add adds a shift to unit unitID's roster of month m as token and
// returns it, failing the test unless it is created.
func (w rosterWorld) add(token, unitID string, m roster.Month, body string) qaShift {
	w.t.Helper()
	resp, rb := w.do(http.MethodPost, rosterURL(unitID, m)+"/shifts", body, token)
	if resp.StatusCode != http.StatusCreated {
		w.t.Fatalf("add %s = %d %s, want 201", body, resp.StatusCode, rb)
	}
	var s qaShift
	if err := json.Unmarshal([]byte(rb), &s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

// roster returns unit unitID's roster of month m as token sees it.
func (w rosterWorld) roster(token, unitID string, m roster.Month) qaRoster {
	w.t.Helper()
	resp, rb := w.do(http.MethodGet, rosterURL(unitID, m), "", token)
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("GET roster = %d %s, want 200", resp.StatusCode, rb)
	}
	var r qaRoster
	if err := json.Unmarshal([]byte(rb), &r); err != nil {
		w.t.Fatal(err)
	}
	return r
}

// stored returns shift id as the database holds it.
func (w rosterWorld) stored(id string) roster.Shift {
	w.t.Helper()
	var s roster.Shift
	testdb.InOrg(w.t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		var err error
		s, err = roster.GetShift(context.Background(), tx, id)
		return err
	})
	return s
}

// qaEvent is one audit event as stored.
type qaEvent struct {
	Action, ActorID, TargetType, TargetID, Label, ScopeID string
	Before, After                                         map[string]string
}

// events returns the organisation's audit events with action, oldest first.
func (w rosterWorld) events(action string) []qaEvent {
	w.t.Helper()
	var out []qaEvent
	testdb.InOrg(w.t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT action, coalesce(actor_person_id::text, ''), target_type, coalesce(target_id::text, ''), target_label,
			       coalesce(scope_unit_id::text, ''), before, after
			FROM audit_events WHERE action = $1 ORDER BY occurred_at, id`, action)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (qaEvent, error) {
			var e qaEvent
			err := row.Scan(&e.Action, &e.ActorID, &e.TargetType, &e.TargetID, &e.Label, &e.ScopeID, &e.Before, &e.After)
			return e, err
		})
		return err
	})
	return out
}

// AC-14 and AC-58: who may read a unit's roster, and who may edit it.
func TestAC14RosterRoutesCheckTheCallersRoleOverHTTP(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	ward := rosterURL(w.ward.ID, w.month)
	annNight := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(1), w.night, w.ann.ID))

	_, medMgr := w.with("Medic manager", w.medicine.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
	medShift := w.add(medMgr, w.medicine.ID, w.month, shiftJSON(w.month.Date(3), w.morning, w.med.ID))

	t.Run("AC-14/no session is refused on every roster route", func(t *testing.T) {
		for _, c := range []struct{ method, path, body string }{
			{http.MethodGet, ward, ""},
			{http.MethodPost, ward + "/shifts", shiftJSON(w.month.Date(5), w.morning, w.cat.ID)},
			{http.MethodPut, "/api/v1/shifts/" + annNight.ID, shiftJSON(w.month.Date(5), w.morning, w.ann.ID)},
			{http.MethodDelete, "/api/v1/shifts/" + annNight.ID, ""},
		} {
			resp, rb := w.do(c.method, c.path, c.body, "")
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s %s without a session = %d %s, want 401", c.method, c.path, resp.StatusCode, rb)
			}
		}
	})

	t.Run("AC-14/a Roster Manager of Ward 5A cannot change or remove a shift of Medicine", func(t *testing.T) {
		before := w.auditCount()
		resp, rb := w.do(http.MethodPut, "/api/v1/shifts/"+medShift.ID, shiftJSON(w.month.Date(4), w.morning, w.med.ID), w.mgr)
		qaWant(t, resp, rb, http.StatusForbidden, "forbidden")
		resp, rb = w.do(http.MethodDelete, "/api/v1/shifts/"+medShift.ID, "", w.mgr)
		qaWant(t, resp, rb, http.StatusForbidden, "forbidden")
		resp, rb = w.do(http.MethodPost, rosterURL(w.medicine.ID, w.month)+"/shifts", shiftJSON(w.month.Date(4), w.morning, w.med.ID), w.mgr)
		qaWant(t, resp, rb, http.StatusForbidden, "forbidden")
		if s := w.stored(medShift.ID); s.Date != w.month.Date(3) {
			t.Errorf("Medicine's shift is now on %s, want it untouched", s.Date)
		}
		if n := w.auditCount(); n != before {
			t.Errorf("audit events %d → %d after refused edits", before, n)
		}
	})

	t.Run("AC-14/a Roster Manager of Surgery manages Ward 5A below it", func(t *testing.T) {
		_, surgMgr := w.with("Surgery manager", w.surgery.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
		s := w.add(surgMgr, w.ward.ID, w.month, shiftJSON(w.month.Date(6), w.morning, w.cat.ID))
		resp, rb := w.do(http.MethodDelete, "/api/v1/shifts/"+s.ID, "", surgMgr)
		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("DELETE by Surgery's Roster Manager = %d %s, want 204", resp.StatusCode, rb)
		}
		if r := w.roster(surgMgr, w.ward.ID, w.month); r.Status != "draft" || !r.CanManage {
			t.Errorf("Ward 5A's roster to Surgery's Roster Manager = %+v, want a Draft they manage", r)
		}
	})

	viewerRole := w.role("Roster viewer", rbac.ViewRoster)
	vic := w.person("Vic", w.medicine.ID)
	w.assign(vic.ID, w.ward.ID, rbac.RoleRef{CustomID: viewerRole})
	viewer := w.signIn(vic)
	secondary := w.person("Sec", w.medicine.ID)
	w.member(secondary.ID, w.ward.ID)
	secTok := w.signIn(secondary)
	homeTok := w.signIn(w.ann)
	outsider := w.signIn(w.med)

	t.Run("AC-14/a Draft reads as no roster to members and roster.view holders", func(t *testing.T) {
		for _, c := range []struct{ who, tok string }{
			{"a home member", homeTok}, {"a secondary member", secTok}, {"a roster.view holder", viewer},
		} {
			r := w.roster(c.tok, w.ward.ID, w.month)
			if r.Status != "none" || r.ID != "" || r.Revision != 0 || r.CanManage || len(r.Shifts) != 0 || len(r.People) != 0 {
				t.Errorf("Draft to %s = %+v, want it to read as none", c.who, r)
			}
		}
	})

	t.Run("AC-14/a roster.view holder cannot edit", func(t *testing.T) {
		resp, rb := w.do(http.MethodPost, ward+"/shifts", shiftJSON(w.month.Date(7), w.morning, w.cat.ID), viewer)
		qaWant(t, resp, rb, http.StatusForbidden, "forbidden")
		resp, rb = w.do(http.MethodPut, "/api/v1/shifts/"+annNight.ID, shiftJSON(w.month.Date(7), w.morning, w.ann.ID), viewer)
		qaWant(t, resp, rb, http.StatusForbidden, "forbidden")
		resp, rb = w.do(http.MethodDelete, "/api/v1/shifts/"+annNight.ID, "", viewer)
		qaWant(t, resp, rb, http.StatusForbidden, "forbidden")
	})

	t.Run("AC-14/someone of another unit with no role is refused", func(t *testing.T) {
		resp, rb := w.do(http.MethodGet, ward, "", outsider)
		qaWant(t, resp, rb, http.StatusForbidden, "forbidden")
	})

	t.Run("AC-14/a published roster's shifts are visible to members", func(t *testing.T) {
		testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(),
				"UPDATE rosters SET status = 'published', published_at = now() WHERE unit_id = $1 AND month = $2::date",
				w.ward.ID, w.month.First())
			return err
		})
		for _, c := range []struct{ who, tok string }{
			{"a home member", homeTok}, {"a secondary member", secTok}, {"a roster.view holder", viewer},
		} {
			r := w.roster(c.tok, w.ward.ID, w.month)
			if r.Status != "published" || r.ID == "" || r.PublishedAt == nil || r.CanManage || len(r.Shifts) != 1 ||
				r.Shifts[0].ID != annNight.ID || len(r.People) == 0 {
				t.Errorf("published roster to %s = %+v", c.who, r)
			}
		}
	})
}

// AC-58: another organisation's rosters and shifts read as missing, and its
// people, types and ranks cannot be put on a shift.
func TestAC58RosterRoutesKeepOrganisationsApartOverHTTP(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRosterWorld(t, newRBACOrg(t, pool, url))
	b := newRosterWorld(t, newRBACOrg(t, pool, url))
	theirs := b.add(b.mgr, b.ward.ID, b.month, shiftJSON(b.month.Date(2), b.morning, b.ann.ID))
	_, admin := a.with("Ada", a.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	revision := b.roster(b.mgr, b.ward.ID, b.month).Revision
	bEvents := b.auditCount()

	for _, c := range []struct{ name, method, path, body string }{
		{"AC-58/GET another organisation's roster", http.MethodGet, rosterURL(b.ward.ID, a.month), ""},
		{"AC-58/POST to another organisation's roster", http.MethodPost, rosterURL(b.ward.ID, a.month) + "/shifts",
			shiftJSON(a.month.Date(4), a.morning, a.ann.ID)},
		{"AC-58/PUT another organisation's shift", http.MethodPut, "/api/v1/shifts/" + theirs.ID,
			shiftJSON(a.month.Date(4), a.morning, a.ann.ID)},
		{"AC-58/PUT another organisation's shift with its own ids", http.MethodPut, "/api/v1/shifts/" + theirs.ID,
			shiftJSON(b.month.Date(4), b.morning, b.ann.ID)},
		{"AC-58/DELETE another organisation's shift", http.MethodDelete, "/api/v1/shifts/" + theirs.ID, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, tok := range []string{a.mgr, admin} {
				resp, rb := a.do(c.method, c.path, c.body, tok)
				qaWant(t, resp, rb, http.StatusNotFound, "not_found")
			}
		})
	}
	t.Run("AC-58/another organisation's shift is untouched", func(t *testing.T) {
		s := b.stored(theirs.ID)
		if s.Date != b.month.Date(2) || s.HolderID != b.ann.ID || s.TypeID != b.morning {
			t.Errorf("their shift = %+v", s)
		}
		if r := b.roster(b.mgr, b.ward.ID, b.month); r.Revision != revision || len(r.Shifts) != 1 {
			t.Errorf("their roster = %+v, want revision %d with one shift", r, revision)
		}
		if n := b.auditCount(); n != bEvents {
			t.Errorf("their audit events %d → %d", bEvents, n)
		}
	})

	mine := a.add(a.mgr, a.ward.ID, a.month, shiftJSON(a.month.Date(9), a.morning, a.ann.ID))
	for _, c := range []struct{ name, body string }{
		{"AC-58/another organisation's holder on a change", shiftJSON(a.month.Date(9), a.morning, b.ann.ID)},
		{"AC-58/another organisation's shift type on a change", shiftJSON(a.month.Date(9), b.morning, a.ann.ID)},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp, rb := a.do(http.MethodPut, "/api/v1/shifts/"+mine.ID, c.body, a.mgr)
			qaWant(t, resp, rb, http.StatusNotFound, "not_found")
		})
	}
	t.Run("AC-58/another organisation's rank as the minimum rank answers as a rank that does not exist", func(t *testing.T) {
		withRank := func(rankID string) string {
			return fmt.Sprintf(`{"date":%q,"shiftTypeId":%q,"holderId":%q,"minRankId":%q}`, a.month.Date(10), a.morning, a.ann.ID, rankID)
		}
		theirs, theirsBody := a.do(http.MethodPut, "/api/v1/shifts/"+mine.ID, withRank(b.track.Ranks[0].ID), a.mgr)
		none, noneBody := a.do(http.MethodPut, "/api/v1/shifts/"+mine.ID, withRank("6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"), a.mgr)
		if theirs.StatusCode < 400 || theirs.StatusCode >= 500 || theirs.StatusCode != none.StatusCode || theirsBody != noneBody {
			t.Errorf("their rank = %d %s; a rank that does not exist = %d %s; want the same refusal",
				theirs.StatusCode, theirsBody, none.StatusCode, noneBody)
		}
	})
	if s := a.stored(mine.ID); s.Date != a.month.Date(9) || s.HolderID != a.ann.ID || s.MinRankID != a.ann.RankID {
		t.Errorf("our shift after refused changes = %+v", s)
	}
}

// AC-13 and AC-15: a single-shift change and addition are checked like
// the import: membership, active holder, track, unit, month and overlaps.
// A refused edit changes nothing.
func TestAC13SingleShiftEditsAreRefusedLikeTheImport(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	ward := rosterURL(w.ward.ID, w.month)
	ctx := context.Background()
	var other track.Track
	var otherType shifttype.Type
	testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		var err error
		if other, err = track.Create(ctx, tx, "Medicine", []string{"Intern"}); err != nil {
			return err
		}
		otherType, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "X", Label: "Round", Start: 9 * 60, Length: 4 * 60,
			Colour: "#00aa00", TrackID: other.ID})
		return err
	})
	gone := w.person("Gone", w.ward.ID)
	testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		_, err := people.SetActive(ctx, tx, gone.ID, false)
		return err
	})

	annNight := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(1), w.night, w.ann.ID)) // 20:00 1st → 08:00 2nd
	catMorning := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(10), w.morning, w.cat.ID))

	t.Run("AC-13/a refused change leaves the shift, the revision and the audit log as they were", func(t *testing.T) {
		for _, c := range []struct {
			name, body string
			status     int
			code       string
		}{
			{"AC-13/to someone who is not a member of the unit", shiftJSON(w.month.Date(10), w.morning, w.med.ID),
				http.StatusUnprocessableEntity, "not_member"},
			{"AC-13/to someone switched off", shiftJSON(w.month.Date(10), w.morning, gone.ID), http.StatusConflict, "holder_inactive"},
			{"AC-15/to a type of another track", shiftJSON(w.month.Date(10), otherType.ID, w.cat.ID),
				http.StatusUnprocessableEntity, "shift_type_wrong_track"},
			{"AC-13/to a day of another month", shiftJSON(w.month.Next().Date(10), w.morning, w.cat.ID),
				http.StatusUnprocessableEntity, "date_invalid"},
			{"AC-13/to a day that does not exist", shiftJSON(w.month.String()+"-32", w.morning, w.cat.ID),
				http.StatusUnprocessableEntity, "date_invalid"},
			{"AC-13/to a holder whose night it would overlap", shiftJSON(w.month.Date(2), w.early, w.ann.ID),
				http.StatusConflict, "shift_overlap"},
		} {
			t.Run(c.name, func(t *testing.T) {
				revision, events := w.roster(w.mgr, w.ward.ID, w.month).Revision, w.auditCount()
				resp, rb := w.do(http.MethodPut, "/api/v1/shifts/"+catMorning.ID, c.body, w.mgr)
				qaWant(t, resp, rb, c.status, c.code)
				s := w.stored(catMorning.ID)
				if s.Date != w.month.Date(10) || s.HolderID != w.cat.ID || s.TypeID != w.morning {
					t.Errorf("shift after a refused change = %+v", s)
				}
				if r := w.roster(w.mgr, w.ward.ID, w.month); r.Revision != revision {
					t.Errorf("revision %d → %d after a refused change", revision, r.Revision)
				}
				if n := w.auditCount(); n != events {
					t.Errorf("audit events %d → %d after a refused change", events, n)
				}
			})
		}
	})

	t.Run("AC-13/a secondary member of the unit can be rostered", func(t *testing.T) {
		sec := w.person("Sec", w.medicine.ID)
		w.member(sec.ID, w.ward.ID)
		s := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(11), w.morning, sec.ID))
		if s.HolderID != sec.ID {
			t.Errorf("shift = %+v", s)
		}
	})

	t.Run("AC-13/two people may work the same hours", func(t *testing.T) {
		w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(1), w.night, w.cat.ID))
	})

	t.Run("AC-13/a night on the month's last day overlaps an early shift on the next month's first", func(t *testing.T) {
		last := w.month.Date(w.month.Days())
		n := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(last, w.night, w.ann.ID))
		next := w.month.Next()
		resp, rb := w.do(http.MethodPost, rosterURL(w.ward.ID, next)+"/shifts", shiftJSON(next.First(), w.early, w.ann.ID), w.mgr)
		qaWant(t, resp, rb, http.StatusConflict, "shift_overlap")
		if r := w.roster(w.mgr, w.ward.ID, next); r.Status != "none" || r.ID != "" {
			t.Errorf("next month's roster after a refused first shift = %+v, want none", r)
		}
		// A morning starting at 08:00, as the night ends, does not overlap.
		w.add(w.mgr, w.ward.ID, next, shiftJSON(next.First(), w.morning, w.ann.ID))
		// Moving the night off the last day clears the way for the early.
		resp, rb = w.do(http.MethodPut, "/api/v1/shifts/"+n.ID, shiftJSON(w.month.Date(w.month.Days()-2), w.night, w.ann.ID), w.mgr)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("move the night = %d %s", resp.StatusCode, rb)
		}
	})

	t.Run("AC-13/a change of holder is checked against the new holder's shifts", func(t *testing.T) {
		// Cat already works the night of the 1st (above).
		resp, rb := w.do(http.MethodPut, "/api/v1/shifts/"+annNight.ID, shiftJSON(w.month.Date(1), w.night, w.cat.ID), w.mgr)
		qaWant(t, resp, rb, http.StatusConflict, "shift_overlap")
		if s := w.stored(annNight.ID); s.HolderID != w.ann.ID {
			t.Errorf("Ann's night is now %s's", s.HolderID)
		}
	})

	t.Run("AC-13/a shift with no holder or type is refused", func(t *testing.T) {
		for _, body := range []string{
			fmt.Sprintf(`{"date":%q,"shiftTypeId":%q}`, w.month.Date(20), w.morning),
			fmt.Sprintf(`{"date":%q,"holderId":%q}`, w.month.Date(20), w.cat.ID),
		} {
			resp, rb := w.do(http.MethodPost, ward+"/shifts", body, w.mgr)
			if resp.StatusCode < 400 || resp.StatusCode >= 500 {
				t.Errorf("POST %s = %d %s, want a 4xx refusal", body, resp.StatusCode, rb)
			}
		}
	})
}

// AC-14 and AC-15: each single-shift edit counts one revision of the roster
// and records one audit event; a change that changes nothing does neither.
// The minimum rank is the holder's unless given, and the track is the
// type's.
func TestAC14SingleShiftEditsCountRevisionsAndAreAudited(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	ctx := context.Background()
	var mw track.Track
	var mwType shifttype.Type
	var senior people.Person
	testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		var err error
		if mw, err = track.Create(ctx, tx, "Midwifery", []string{"MW1", "MW2"}); err != nil {
			return err
		}
		if mwType, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "W", Label: "Labour", Start: 9 * 60, Length: 8 * 60,
			Colour: "#aa00aa", TrackID: mw.ID}); err != nil {
			return err
		}
		senior, err = people.Create(ctx, tx, people.NewPerson{StaffID: "MW0001", Name: "Mia", TrackID: mw.ID,
			RankID: mw.Ranks[1].ID, HomeUnitID: w.ward.ID})
		return err
	})
	rev := func() int { return w.roster(w.mgr, w.ward.ID, w.month).Revision }

	first := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(3), w.morning, w.ann.ID))
	r1 := rev()
	if r1 < 1 {
		t.Fatalf("revision after the first shift = %d", r1)
	}

	t.Run("AC-15/the minimum rank defaults to the holder's and the track is the type's", func(t *testing.T) {
		s := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(4), mwType.ID, senior.ID))
		if s.MinRankID != mw.Ranks[1].ID {
			t.Errorf("minRankId = %s, want Mia's rank %s", s.MinRankID, mw.Ranks[1].ID)
		}
		if st := w.stored(s.ID); st.TrackID != mw.ID {
			t.Errorf("stored track = %s, want the type's %s", st.TrackID, mw.ID)
		}
		if got := rev(); got != r1+1 {
			t.Errorf("revision %d → %d after an add, want +1", r1, got)
		}
		explicit := fmt.Sprintf(`{"date":%q,"shiftTypeId":%q,"holderId":%q,"minRankId":%q}`, w.month.Date(4), mwType.ID, senior.ID, mw.Ranks[0].ID)
		resp, rb := w.do(http.MethodPut, "/api/v1/shifts/"+s.ID, explicit, w.mgr)
		if resp.StatusCode != http.StatusOK || !strings.Contains(rb, `"minRankId":"`+mw.Ranks[0].ID+`"`) {
			t.Errorf("PUT with a minimum rank = %d %s", resp.StatusCode, rb)
		}
		if got := w.stored(s.ID); got.MinRankID != mw.Ranks[0].ID || got.TrackID != mw.ID {
			t.Errorf("stored after PUT = %+v", got)
		}
		r1 = rev()
	})

	t.Run("AC-14/a change counts one revision and records its before and after", func(t *testing.T) {
		events := len(w.events("shift.updated"))
		resp, rb := w.do(http.MethodPut, "/api/v1/shifts/"+first.ID, shiftJSON(w.month.Date(5), w.early, w.cat.ID), w.mgr)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT = %d %s", resp.StatusCode, rb)
		}
		if got := rev(); got != r1+1 {
			t.Errorf("revision %d → %d after a change, want +1", r1, got)
		}
		up := w.events("shift.updated")
		if len(up) != events+1 {
			t.Fatalf("shift.updated events = %d, want %d", len(up), events+1)
		}
		e := up[len(up)-1]
		if e.TargetType != "shift" || e.TargetID != first.ID || e.ActorID != w.mgrID || e.ScopeID != w.ward.ID ||
			e.Before["holderId"] != w.ann.ID || e.Before["date"] != w.month.Date(3) || e.Before["shiftTypeId"] != w.morning ||
			e.After["holderId"] != w.cat.ID || e.After["date"] != w.month.Date(5) || e.After["shiftTypeId"] != w.early ||
			e.After["minRankId"] != w.cat.RankID || !strings.Contains(e.Label, "Cat") {
			t.Errorf("shift.updated = %+v", e)
		}
		r1 = rev()
	})

	t.Run("AC-14/a change that changes nothing counts no revision and records nothing", func(t *testing.T) {
		events := w.auditCount()
		resp, rb := w.do(http.MethodPut, "/api/v1/shifts/"+first.ID, shiftJSON(w.month.Date(5), w.early, w.cat.ID), w.mgr)
		if resp.StatusCode != http.StatusOK || !strings.Contains(rb, `"id":"`+first.ID+`"`) {
			t.Errorf("no-op PUT = %d %s", resp.StatusCode, rb)
		}
		if got := rev(); got != r1 {
			t.Errorf("revision %d → %d after a no-op", r1, got)
		}
		if n := w.auditCount(); n != events {
			t.Errorf("audit events %d → %d after a no-op", events, n)
		}
	})

	t.Run("AC-14/a removal counts one revision, records the shift, and keeps the roster", func(t *testing.T) {
		resp, rb := w.do(http.MethodDelete, "/api/v1/shifts/"+first.ID, "", w.mgr)
		if resp.StatusCode != http.StatusNoContent || rb != "" {
			t.Fatalf("DELETE = %d %q, want 204 with no body", resp.StatusCode, rb)
		}
		r := w.roster(w.mgr, w.ward.ID, w.month)
		if r.Revision != r1+1 || r.Status != "draft" || len(r.Shifts) != 1 {
			t.Errorf("roster after removal = %+v, want revision %d, a Draft, one shift", r, r1+1)
		}
		del := w.events("shift.deleted")
		if len(del) != 1 || del[0].TargetID != first.ID || del[0].After != nil || del[0].Before["holderId"] != w.cat.ID ||
			del[0].Before["date"] != w.month.Date(5) || del[0].ActorID != w.mgrID || del[0].ScopeID != w.ward.ID {
			t.Errorf("shift.deleted = %+v", del)
		}
		resp, rb = w.do(http.MethodDelete, "/api/v1/shifts/"+first.ID, "", w.mgr)
		qaWant(t, resp, rb, http.StatusNotFound, "not_found")
		if got := rev(); got != r1+1 {
			t.Errorf("revision %d after removing a removed shift, want %d", got, r1+1)
		}
	})

	t.Run("AC-14/one roster.created and one shift.created per add", func(t *testing.T) {
		created := w.events("roster.created")
		if len(created) != 1 || created[0].ScopeID != w.ward.ID || created[0].After["status"] != "draft" || created[0].ActorID != w.mgrID {
			t.Errorf("roster.created = %+v", created)
		}
		added := w.events("shift.created")
		if len(added) != 2 || added[0].TargetID != first.ID || added[0].After["holderId"] != w.ann.ID || added[0].Before != nil ||
			added[1].After["minRankId"] != mw.Ranks[1].ID {
			t.Errorf("shift.created = %+v", added)
		}
	})
}

// AC-57: times are answered in the organisation's time zone, which /org
// and the roster name, including a night that crosses midnight into the
// next month.
func TestAC57RosterTimesAreInTheOrganisationsTimeZone(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))

	t.Run("AC-57/the default is Asia/Bangkok", func(t *testing.T) {
		resp, rb := w.do(http.MethodGet, "/api/v1/org", "", "")
		if resp.StatusCode != http.StatusOK || !strings.Contains(rb, `"timeZone":"Asia/Bangkok"`) {
			t.Errorf("GET /org = %d %s", resp.StatusCode, rb)
		}
		last := w.month.Date(w.month.Days())
		n := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(last, w.night, w.ann.ID))
		if n.Date != last || n.StartsAt != last+"T20:00:00+07:00" || n.EndsAt != w.month.Next().First()+"T08:00:00+07:00" {
			t.Errorf("night = %+v", n)
		}
		r := w.roster(w.mgr, w.ward.ID, w.month)
		if r.TimeZone != "Asia/Bangkok" || len(r.Shifts) != 1 || r.Shifts[0].StartsAt != n.StartsAt || r.Shifts[0].EndsAt != n.EndsAt {
			t.Errorf("roster = %+v", r)
		}
	})

	t.Run("AC-57/another organisation's time zone is used for its shifts", func(t *testing.T) {
		admin := testdb.Admin(t)
		if _, err := admin.Exec(context.Background(), "UPDATE orgs SET time_zone = 'Asia/Tokyo' WHERE id = $1", w.org.ID); err != nil {
			t.Fatal(err)
		}
		resp, rb := w.do(http.MethodGet, "/api/v1/org", "", "")
		if resp.StatusCode != http.StatusOK || !strings.Contains(rb, `"timeZone":"Asia/Tokyo"`) {
			t.Errorf("GET /org = %d %s", resp.StatusCode, rb)
		}
		loc, err := roster.Location("Asia/Tokyo")
		if err != nil {
			t.Fatal(err)
		}
		m := roster.MonthAt(time.Now(), loc).Next().Next()
		last := m.Date(m.Days())
		n := w.add(w.mgr, w.ward.ID, m, shiftJSON(last, w.night, w.cat.ID))
		if n.StartsAt != last+"T20:00:00+09:00" || n.EndsAt != m.Next().First()+"T08:00:00+09:00" {
			t.Errorf("night in Tokyo = %+v", n)
		}
		r := w.roster(w.mgr, w.ward.ID, m)
		if r.TimeZone != "Asia/Tokyo" || len(r.Shifts) != 1 || r.Shifts[0].StartsAt != n.StartsAt {
			t.Errorf("roster = %+v", r)
		}
		// A shift written before keeps its instants, now shown in Tokyo time.
		old := w.roster(w.mgr, w.ward.ID, w.month)
		prev := w.month.Date(w.month.Days())
		if len(old.Shifts) != 1 || old.Shifts[0].StartsAt != prev+"T22:00:00+09:00" {
			t.Errorf("earlier night in Tokyo time = %+v, want it to start %sT22:00:00+09:00", old.Shifts, prev)
		}
	})
}

// AC-13: a change takes the organisation's lock before it reads the shift
// and checks overlaps, so a shift another transaction is writing is seen
// once that transaction commits.
func TestAC13AChangeWaitsForAnotherRosterWriteBeforeItChecksOverlaps(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	ctx := context.Background()
	catMorning := w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(10), w.morning, w.cat.ID))
	revision := w.roster(w.mgr, w.ward.ID, w.month).Revision

	w.member(w.cat.ID, w.medicine.ID)
	holder := testdb.BeginInOrg(t, w.pool, w.org.ID, pgx.ReadCommitted)
	if err := org.LockOrg(ctx, holder); err != nil {
		t.Fatal(err)
	}
	tree, err := org.LoadTree(ctx, holder)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := roster.Location(w.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := people.Get(ctx, holder, w.cat.ID)
	if err != nil {
		t.Fatal(err)
	}
	st, err := shifttype.Get(ctx, holder, w.early)
	if err != nil {
		t.Fatal(err)
	}
	s, err := roster.Build(roster.Place{Tree: tree, UnitID: w.medicine.ID, Month: w.month, Loc: loc}, w.month.Date(15), st, cat, "")
	if err != nil {
		t.Fatal(err)
	}
	med, _, err := roster.Ensure(ctx, holder, w.medicine.ID, w.month)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := roster.Add(ctx, holder, med, []roster.NewShift{s}); err != nil {
		t.Fatal(err)
	}
	holderPID := testdb.BackendPID(t, holder)

	type answer struct {
		resp *http.Response
		body string
	}
	got, done := make(chan answer, 1), make(chan error, 1)
	go func() {
		// Cat's morning on the 15th would overlap the early the holder is
		// writing (07:00 to 15:00).
		resp, body := qaDo(t, w.srv, http.MethodPut, w.host, "/api/v1/shifts/"+catMorning.ID,
			shiftJSON(w.month.Date(15), w.morning, w.cat.ID), w.mgr)
		got <- answer{resp, body}
		done <- nil
	}()
	testdb.WaitUntilWaitingOn(t, w.pool, orgLockWaiter(t, w.pool, holderPID, done), holderPID, done)
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	a := <-got
	qaWant(t, a.resp, a.body, http.StatusConflict, "shift_overlap")
	if s := w.stored(catMorning.ID); s.Date != w.month.Date(10) {
		t.Errorf("Cat's morning is now on %s, want the 10th", s.Date)
	}
	if r := w.roster(w.mgr, w.ward.ID, w.month); r.Revision != revision {
		t.Errorf("revision %d → %d after a refused change", revision, r.Revision)
	}
}

// orgLockWaiter returns the backend that waits, directly or through others,
// for backend holder while it takes the organisation's lock. It fails the
// test if done delivers first or after 30 seconds.
func orgLockWaiter(t *testing.T, pool testdb.Querier, holder int32, done <-chan error) int32 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		var pid int32
		err := pool.QueryRow(ctx, `
			WITH RECURSIVE waiting (pid) AS (
			    SELECT a.pid FROM pg_stat_activity a WHERE $1::int4 = ANY (pg_blocking_pids(a.pid))
			    UNION
			    SELECT a.pid FROM pg_stat_activity a JOIN waiting w ON w.pid = ANY (pg_blocking_pids(a.pid))
			)
			SELECT coalesce(min(a.pid), 0) FROM pg_stat_activity a JOIN waiting USING (pid)
			WHERE a.query LIKE 'UPDATE orgs SET id = id%'`, holder).Scan(&pid)
		if err != nil {
			t.Fatalf("find the backend waiting for the organisation's lock: %v", err)
		}
		if pid != 0 {
			return pid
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
