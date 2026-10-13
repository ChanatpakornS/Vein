package httpapi_test

// QA acceptance tests for VEIN-045 (AC-14: publishing a roster and the
// in-app notices it gives; AC-58 for the routes it adds), black-box through
// the exported server over real HTTP.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa045Published is what POST /rosters/{id}/publish answers.
type qa045Published struct {
	Status      string    `json:"status"`
	Revision    int       `json:"revision"`
	PublishedAt time.Time `json:"publishedAt"`
	Notified    int       `json:"notified"`
}

// qa045Notices is what GET /notifications answers.
type qa045Notices struct {
	Unread  int `json:"unread"`
	Notices []struct {
		ID        string    `json:"id"`
		Kind      string    `json:"kind"`
		CreatedAt time.Time `json:"createdAt"`
		Read      bool      `json:"read"`
		Roster    *struct {
			ID       string `json:"id"`
			UnitID   string `json:"unitId"`
			UnitName string `json:"unitName"`
			Month    string `json:"month"`
		} `json:"roster"`
	} `json:"notices"`
}

func qa045PublishPath(rosterID string) string { return "/api/v1/rosters/" + rosterID + "/publish" }

func qa045Revision(revision int) string { return fmt.Sprintf(`{"revision":%d}`, revision) }

// publish publishes roster rosterID at revision as token, failing the test
// unless it answers 200.
func (w rosterWorld) publish(token, rosterID string, revision int) qa045Published {
	w.t.Helper()
	resp, body := w.do(http.MethodPost, qa045PublishPath(rosterID), qa045Revision(revision), token)
	return qa033Decode[qa045Published](w.t, resp, body, http.StatusOK)
}

// notices returns token's caller's notices.
func (w rosterWorld) notices(token string) qa045Notices {
	w.t.Helper()
	resp, body := w.do(http.MethodGet, "/api/v1/notifications", "", token)
	return qa033Decode[qa045Notices](w.t, resp, body, http.StatusOK)
}

// readIDs posts ids to /notifications/read as token.
func (w rosterWorld) readIDs(token string, ids []string) (*http.Response, string) {
	w.t.Helper()
	b, err := json.Marshal(map[string][]string{"ids": ids})
	if err != nil {
		w.t.Fatal(err)
	}
	return w.do(http.MethodPost, "/api/v1/notifications/read", string(b), token)
}

// draftWithShift adds Ann's morning on the 2nd of month m to Ward 5A's
// roster as the manager and returns the roster as the manager sees it.
func (w rosterWorld) draftWithShift(m roster.Month) qaRoster {
	w.t.Helper()
	w.add(w.mgr, w.ward.ID, m, shiftJSON(m.Date(2), w.morning, w.ann.ID))
	return w.roster(w.mgr, w.ward.ID, m)
}

// noticeHolders returns, for every notice of the organisation, its
// person's ID, as the database holds them.
func (w rosterWorld) noticeHolders() []string {
	w.t.Helper()
	var ids []string
	testdb.InOrg(w.t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), "SELECT person_id::text FROM notifications ORDER BY person_id")
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return ids
}

// unit commits a unit called name below parent.
func (w rosterWorld) unit(parent, name string) org.Unit {
	w.t.Helper()
	var u org.Unit
	testdb.InOrg(w.t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		var err error
		u, err = org.AddUnit(context.Background(), tx, parent, name)
		return err
	})
	return u
}

// AC-14 and AC-58: only a holder of roster.manage at the roster's unit, or
// at a unit above it, publishes it. A refused publish leaves the Draft as
// it was, tells no one and is not audited.
func TestAC14WhoMayPublishARosterOverHTTP(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	bay := w.unit(w.ward.ID, "Bay 1")
	draft := w.draftWithShift(w.month)
	viewer := w.role("Viewer", rbac.ViewRoster)
	refused := []struct {
		name, token, code string
		status            int
	}{
		{"no session", "", "no_session", http.StatusUnauthorized},
		{"Staff of Ward 5A", second(w.with("Sam", w.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})), "forbidden", http.StatusForbidden},
		{"Approver of Surgery", second(w.with("Ava", w.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})), "forbidden", http.StatusForbidden},
		{"roster.view only, at Ward 5A", second(w.with("Vic", w.ward.ID, rbac.RoleRef{CustomID: viewer})), "forbidden", http.StatusForbidden},
		{"Roster Manager of Bay 1, below Ward 5A", second(w.with("Bob", bay.ID, rbac.RoleRef{Builtin: rbac.RosterManager})), "forbidden", http.StatusForbidden},
		{"Roster Manager of Medicine, beside it", second(w.with("Max", w.medicine.ID, rbac.RoleRef{Builtin: rbac.RosterManager})), "forbidden", http.StatusForbidden},
	}
	for _, c := range refused {
		t.Run("AC-14/"+c.name+" cannot publish", func(t *testing.T) {
			before := w.auditCount()
			resp, body := w.do(http.MethodPost, qa045PublishPath(draft.ID), qa045Revision(draft.Revision), c.token)
			qaWant(t, resp, body, c.status, c.code)
			if got := w.roster(w.mgr, w.ward.ID, w.month); got.Status != "draft" || got.Revision != draft.Revision || got.PublishedAt != nil {
				t.Errorf("roster = %+v, want the Draft as it was", got)
			}
			if n := w.auditCount(); n != before {
				t.Errorf("audit events %d → %d after a refused publish", before, n)
			}
			if got := w.noticeHolders(); len(got) != 0 {
				t.Errorf("notices after a refused publish: %v", got)
			}
		})
	}
	allowed := []struct {
		name, token string
		month       roster.Month
	}{
		{"the Roster Manager of Ward 5A", w.mgr, w.month},
		{"a Roster Manager of Surgery, above it", second(w.with("Sue", w.surgery.ID, rbac.RoleRef{Builtin: rbac.RosterManager})), w.month.Next()},
		{"the Org Admin at the root", second(w.with("Oli", w.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})), w.month.Next().Next()},
	}
	for _, c := range allowed {
		t.Run("AC-14/"+c.name+" publishes", func(t *testing.T) {
			d := w.roster(w.mgr, w.ward.ID, c.month)
			if c.month != w.month {
				d = w.draftWithShift(c.month)
			}
			got := w.publish(c.token, d.ID, d.Revision)
			if got.Status != "published" || got.Revision != d.Revision+1 || got.PublishedAt.IsZero() || got.Notified == 0 {
				t.Errorf("publish = %+v", got)
			}
			if r := w.roster(w.mgr, w.ward.ID, c.month); r.Status != "published" || r.PublishedAt == nil || !r.PublishedAt.Equal(got.PublishedAt) {
				t.Errorf("roster after publishing = %+v", r)
			}
		})
	}
}

func second[A, B any](_ A, b B) B { return b }

// AC-14: a publish names the revision the caller saw. Any other revision,
// older, newer or 0, is refused 409 roster_stale; a body with no revision,
// or one that is not a number, is a bad request. None of these changes the
// Draft, the audit log or the notices; the current revision publishes,
// counting one revision.
func TestAC14APublishAtAnotherRevisionIsRefusedOverHTTP(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	seen := w.draftWithShift(w.month)
	// An edit after the manager looked: the revision they saw is now old.
	w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(3), w.morning, w.cat.ID))
	now := w.roster(w.mgr, w.ward.ID, w.month)
	if now.Revision != seen.Revision+1 {
		t.Fatalf("revision after an edit = %d, want %d", now.Revision, seen.Revision+1)
	}
	before := w.auditCount()
	for _, c := range []struct{ name, body string }{
		{"the revision before the edit", qa045Revision(seen.Revision)},
		{"a revision not reached yet", qa045Revision(now.Revision + 1)},
		{"revision 0", qa045Revision(0)},
	} {
		t.Run("AC-14/"+c.name+" is stale", func(t *testing.T) {
			resp, body := w.do(http.MethodPost, qa045PublishPath(now.ID), c.body, w.mgr)
			qaWant(t, resp, body, http.StatusConflict, "roster_stale")
		})
	}
	t.Run("AC-14/no revision at all is a bad request", func(t *testing.T) {
		audited := w.auditCount()
		resp, body := w.do(http.MethodPost, qa045PublishPath(now.ID), `{}`, w.mgr)
		qaWant(t, resp, body, http.StatusBadRequest, "bad_request")
		if got := w.roster(w.mgr, w.ward.ID, w.month); got.Status != "draft" || got.Revision != now.Revision || got.PublishedAt != nil {
			t.Errorf("roster = %+v, want the Draft at revision %d", got, now.Revision)
		}
		if n := w.auditCount(); n != audited {
			t.Errorf("audit events %d → %d", audited, n)
		}
		if got := w.noticeHolders(); len(got) != 0 {
			t.Errorf("notices: %v", got)
		}
	})
	t.Run("AC-14/a revision that is not a number is a bad request", func(t *testing.T) {
		resp, body := w.do(http.MethodPost, qa045PublishPath(now.ID), fmt.Sprintf(`{"revision":"%d"}`, now.Revision), w.mgr)
		qaWant(t, resp, body, http.StatusBadRequest, "bad_request")
	})
	t.Run("AC-14/a refused publish changes nothing", func(t *testing.T) {
		if got := w.roster(w.mgr, w.ward.ID, w.month); got.Status != "draft" || got.Revision != now.Revision {
			t.Errorf("roster = %+v, want the Draft at revision %d", got, now.Revision)
		}
		if n := w.auditCount(); n != before {
			t.Errorf("audit events %d → %d", before, n)
		}
		if got := w.noticeHolders(); len(got) != 0 {
			t.Errorf("notices: %v", got)
		}
	})
	t.Run("AC-14/the current revision publishes", func(t *testing.T) {
		if got := w.publish(w.mgr, now.ID, now.Revision); got.Status != "published" || got.Revision != now.Revision+1 {
			t.Errorf("publish = %+v", got)
		}
	})
}

// AC-14: a publish that waits for another roster write and then finds the
// revision it was given gone is refused, and tells no one.
func TestAC14APublishWaitingOnAnEditIsRefusedOnceTheEditCommits(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	ctx := context.Background()
	draft := w.draftWithShift(w.month)
	holder := testdb.BeginInOrg(t, w.pool, w.org.ID, pgx.ReadCommitted)
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if err := org.LockOrg(ctx, holder); err != nil {
		t.Fatal(err)
	}
	if _, err := roster.Touch(ctx, holder, draft.ID, draft.Revision); err != nil {
		t.Fatal(err)
	}
	holderPID := testdb.BackendPID(t, holder)
	type answer struct {
		resp *http.Response
		body string
	}
	got, done := make(chan answer, 1), make(chan error, 1)
	go func() {
		resp, body := qaDo(t, w.srv, http.MethodPost, w.host, qa045PublishPath(draft.ID), qa045Revision(draft.Revision), w.mgr)
		got <- answer{resp, body}
		done <- nil
	}()
	testdb.WaitUntilWaitingOn(t, w.pool, orgLockWaiter(t, w.pool, holderPID, done), holderPID, done)
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	a := <-got
	qaWant(t, a.resp, a.body, http.StatusConflict, "roster_stale")
	if r := w.roster(w.mgr, w.ward.ID, w.month); r.Status != "draft" || r.Revision != draft.Revision+1 {
		t.Errorf("roster = %+v, want the Draft at the edit's revision", r)
	}
	if got := w.noticeHolders(); len(got) != 0 {
		t.Errorf("notices: %v", got)
	}
}

// AC-14: two publishes of one Draft at once publish it once, notify each
// member once and are audited once.
func TestAC14TwoPublishesAtOnceNotifyEachMemberOnce(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	ctx := context.Background()
	draft := w.draftWithShift(w.month)
	// The first publish, as publishRoster makes it, holds the lock.
	holder := testdb.BeginInOrg(t, w.pool, w.org.ID, pgx.ReadCommitted)
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if err := org.LockOrg(ctx, holder); err != nil {
		t.Fatal(err)
	}
	if _, _, err := roster.Publish(ctx, holder, draft.ID); err != nil {
		t.Fatal(err)
	}
	told, err := notice.RosterPublished(ctx, holder, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	holderPID := testdb.BackendPID(t, holder)
	type answer struct {
		resp *http.Response
		body string
	}
	got, done := make(chan answer, 1), make(chan error, 1)
	go func() {
		resp, body := qaDo(t, w.srv, http.MethodPost, w.host, qa045PublishPath(draft.ID), qa045Revision(draft.Revision), w.mgr)
		got <- answer{resp, body}
		done <- nil
	}()
	testdb.WaitUntilWaitingOn(t, w.pool, orgLockWaiter(t, w.pool, holderPID, done), holderPID, done)
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	a := <-got
	p := qa033Decode[qa045Published](t, a.resp, a.body, http.StatusOK)
	if p.Status != "published" || p.Notified != 0 || p.Revision != draft.Revision+1 {
		t.Errorf("the second publish = %+v, want the roster as the first left it, telling no one", p)
	}
	if holders := w.noticeHolders(); len(holders) != told || len(slices.Compact(slices.Clone(holders))) != told {
		t.Errorf("notices %v, want one each for the %d members the first publish told", holders, told)
	}
	if evs := w.events("roster.published"); len(evs) != 0 {
		t.Errorf("events = %+v; the first publish was not made over HTTP, so the second should record none", evs)
	}
}

// AC-14 (default 4): publishing a published roster again, or editing it,
// tells no one again and records no second publish.
func TestAC14RepublishingOrEditingAPublishedRosterTellsNoOne(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	draft := w.draftWithShift(w.month)
	first := w.publish(w.mgr, draft.ID, draft.Revision)
	annTok := w.signIn(w.ann)
	if n := w.notices(annTok); len(n.Notices) != 1 {
		t.Fatalf("Ann's notices after publishing = %+v, want one", n)
	}
	t.Run("AC-14/publishing again at the current revision answers it as it is", func(t *testing.T) {
		again := w.publish(w.mgr, draft.ID, first.Revision)
		if again.Status != "published" || again.Notified != 0 || again.Revision != first.Revision || !again.PublishedAt.Equal(first.PublishedAt) {
			t.Errorf("publish again = %+v, want %+v with notified 0", again, first)
		}
	})
	t.Run("AC-14/an edit of the published roster tells no one", func(t *testing.T) {
		w.add(w.mgr, w.ward.ID, w.month, shiftJSON(w.month.Date(4), w.night, w.cat.ID))
		r := w.roster(w.mgr, w.ward.ID, w.month)
		if r.Status != "published" || r.Revision != first.Revision+1 {
			t.Errorf("roster after an edit = %+v, want still published at revision %d", r, first.Revision+1)
		}
		again := w.publish(w.mgr, draft.ID, r.Revision)
		if again.Notified != 0 || !again.PublishedAt.Equal(first.PublishedAt) {
			t.Errorf("publish after an edit = %+v, want it as it was, telling no one", again)
		}
	})
	t.Run("AC-14/each member still has one notice and the publish one event", func(t *testing.T) {
		if n := w.notices(annTok); len(n.Notices) != 1 || n.Unread != 1 {
			t.Errorf("Ann's notices = %+v, want one", n)
		}
		if evs := w.events("roster.published"); len(evs) != 1 {
			t.Errorf("roster.published events = %d, want 1", len(evs))
		}
	})
}

// AC-14 (default 1): publishing tells each active direct member of the
// roster's unit, home or secondary, once, and no one else: not a member of
// the unit above or below, a switched-off member, a former secondary
// member, or anyone in another organisation.
func TestAC14OnlyTheUnitsActiveDirectMembersAreNotified(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	other := newRosterWorld(t, newRBACOrg(t, pool, url))
	ctx := context.Background()
	bay := w.unit(w.ward.ID, "Bay 1")
	sec := w.person("Sec", w.medicine.ID) // home in Medicine, secondary in Ward 5A
	w.member(sec.ID, w.ward.ID)
	dee := w.person("Dee", w.surgery.ID) // home in Surgery, above Ward 5A
	root := w.person("Rob", w.org.RootUnitID)
	bea := w.person("Bea", bay.ID) // home in Bay 1, below Ward 5A
	former := w.person("Fay", w.medicine.ID)
	w.member(former.ID, w.ward.ID)
	draft := w.draftWithShift(w.month)
	testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		if _, err := people.SetActive(ctx, tx, w.cat.ID, false); err != nil {
			return err
		}
		return people.RemoveSecondary(ctx, tx, former.ID, w.ward.ID)
	})
	// The other organisation has a Draft of its own Ward 5A for the month.
	theirs := other.draftWithShift(other.month)

	got := w.publish(w.mgr, draft.ID, draft.Revision)
	want := []string{w.ann.ID, sec.ID, w.mgrID}
	slices.Sort(want)
	if got.Notified != len(want) {
		t.Errorf("notified = %d, want %d (Ann, Sec and Rosa)", got.Notified, len(want))
	}
	if holders := w.noticeHolders(); !slices.Equal(holders, want) {
		names := map[string]string{w.ann.ID: "Ann", sec.ID: "Sec", w.mgrID: "Rosa", w.cat.ID: "Cat (switched off)", dee.ID: "Dee (Surgery)",
			root.ID: "Rob (root)", bea.ID: "Bea (Bay 1)", former.ID: "Fay (former secondary)", w.med.ID: "Med (Medicine)"}
		var who []string
		for _, id := range holders {
			who = append(who, names[id])
		}
		t.Errorf("notices went to %v, want Ann, Sec and Rosa once each", who)
	}
	for _, c := range []struct {
		name string
		p    people.Person
		want int
	}{
		{"Ann, at home in Ward 5A", w.ann, 1},
		{"Sec, a secondary member", sec, 1},
		{"Dee, of Surgery above", dee, 0},
		{"Rob, at the root", root, 0},
		{"Bea, of Bay 1 below", bea, 0},
		{"Fay, a former secondary member", former, 0},
		{"Med, of Medicine beside", w.med, 0},
	} {
		t.Run(fmt.Sprintf("AC-14/%s has %d notice(s)", c.name, c.want), func(t *testing.T) {
			n := w.notices(w.signIn(c.p))
			if len(n.Notices) != c.want || n.Unread != c.want {
				t.Fatalf("notices = %+v, want %d", n, c.want)
			}
			if c.want == 1 {
				x := n.Notices[0]
				if x.Kind != "roster.published" || x.Read || x.CreatedAt.IsZero() || x.Roster == nil || x.Roster.ID != draft.ID ||
					x.Roster.UnitID != w.ward.ID || x.Roster.UnitName != "Ward 5A" || x.Roster.Month != w.month.String() {
					t.Errorf("notice = %+v", x)
				}
			}
		})
	}
	t.Run("AC-58/the other organisation's members are told of their own roster only", func(t *testing.T) {
		otherAnn := other.signIn(other.ann)
		if n := other.notices(otherAnn); len(n.Notices) != 0 {
			t.Fatalf("their Ann's notices before they publish = %+v, want none", n)
		}
		p := other.publish(other.mgr, theirs.ID, theirs.Revision)
		if p.Notified != 3 {
			t.Errorf("their publish notified %d, want their Ann, Cat and Rosa", p.Notified)
		}
		if n := other.notices(otherAnn); len(n.Notices) != 1 || n.Notices[0].Roster == nil || n.Notices[0].Roster.ID != theirs.ID {
			t.Errorf("their Ann's notices = %+v, want one, of their roster", n)
		}
		if holders := w.noticeHolders(); !slices.Equal(holders, want) {
			t.Errorf("our notices after theirs = %v, want %v", holders, want)
		}
	})
}

// AC-14 and AC-58: a person lists and marks read only their own notices;
// another member's, or another organisation's, are passed over.
func TestAC14EachPersonReadsAndMarksOnlyTheirOwnNotices(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	other := newRosterWorld(t, newRBACOrg(t, pool, url))
	draft := w.draftWithShift(w.month)
	w.publish(w.mgr, draft.ID, draft.Revision)
	theirDraft := other.draftWithShift(other.month)
	other.publish(other.mgr, theirDraft.ID, theirDraft.Revision)
	annTok, catTok, otherAnnTok := w.signIn(w.ann), w.signIn(w.cat), other.signIn(other.ann)
	ann, cat, theirs := w.notices(annTok), w.notices(catTok), other.notices(otherAnnTok)
	if len(ann.Notices) != 1 || len(cat.Notices) != 1 || len(theirs.Notices) != 1 || ann.Notices[0].ID == cat.Notices[0].ID {
		t.Fatalf("Ann %+v, Cat %+v, theirs %+v; want one notice each, Ann's and Cat's apart", ann, cat, theirs)
	}
	t.Run("AC-14/without a session there are no notices", func(t *testing.T) {
		resp, body := w.do(http.MethodGet, "/api/v1/notifications", "", "")
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		resp, body = w.readIDs("", []string{ann.Notices[0].ID})
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})
	t.Run("AC-14/Ann marking Cat's notice leaves it unread", func(t *testing.T) {
		if resp, body := w.readIDs(annTok, []string{cat.Notices[0].ID}); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("read = %d %s, want 204", resp.StatusCode, body)
		}
		if n := w.notices(catTok); n.Unread != 1 || n.Notices[0].Read {
			t.Errorf("Cat's notices = %+v, want unread", n)
		}
	})
	t.Run("AC-58/Ann marking another organisation's notice leaves it unread", func(t *testing.T) {
		if resp, body := w.readIDs(annTok, []string{theirs.Notices[0].ID}); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("read = %d %s, want 204", resp.StatusCode, body)
		}
		if n := other.notices(otherAnnTok); n.Unread != 1 || n.Notices[0].Read {
			t.Errorf("their Ann's notices = %+v, want unread", n)
		}
	})
	t.Run("AC-14/an empty list marks nothing", func(t *testing.T) {
		if resp, body := w.readIDs(annTok, []string{}); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("read = %d %s, want 204", resp.StatusCode, body)
		}
		if n := w.notices(annTok); n.Unread != 1 {
			t.Errorf("Ann's notices = %+v, want still unread", n)
		}
	})
	t.Run("AC-14/Ann marks her own and only hers changes", func(t *testing.T) {
		if resp, body := w.readIDs(annTok, []string{ann.Notices[0].ID, cat.Notices[0].ID}); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("read = %d %s, want 204", resp.StatusCode, body)
		}
		if n := w.notices(annTok); n.Unread != 0 || len(n.Notices) != 1 || !n.Notices[0].Read {
			t.Errorf("Ann's notices = %+v, want hers read", n)
		}
		if n := w.notices(catTok); n.Unread != 1 || n.Notices[0].Read {
			t.Errorf("Cat's notices = %+v, want still unread", n)
		}
	})
}

// AC-14: GET /notifications answers the newest 50 and counts every unread
// one; POST /notifications/read takes at most 50 IDs: 50 are marked, 51 are
// a bad request that marks none.
func TestAC14NoticesAreBoundedAt50OverHTTP(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	draft := w.draftWithShift(w.month)
	const total = notice.MaxListed + 2
	testdb.InOrg(t, w.pool, w.org.ID, func(tx pgx.Tx) error {
		for range total {
			if _, err := notice.RosterPublished(context.Background(), tx, draft.ID); err != nil {
				return err
			}
		}
		return nil
	})
	annTok := w.signIn(w.ann)
	n := w.notices(annTok)
	if notice.MaxListed != 50 || len(n.Notices) != 50 || n.Unread != total {
		t.Fatalf("notices: %d listed, %d unread; want 50 and %d", len(n.Notices), n.Unread, total)
	}
	listed := make([]string, 0, 50)
	for _, x := range n.Notices {
		listed = append(listed, x.ID)
	}
	t.Run("AC-14/51 IDs are a bad request and mark none", func(t *testing.T) {
		resp, body := w.readIDs(annTok, append(slices.Clone(listed), strings.ToUpper(listed[0][:8])+listed[0][8:]))
		qaWant(t, resp, body, http.StatusBadRequest, "bad_request")
		if got := w.notices(annTok); got.Unread != total {
			t.Errorf("unread = %d, want %d", got.Unread, total)
		}
	})
	t.Run("AC-14/exactly 50 IDs are all marked", func(t *testing.T) {
		if resp, body := w.readIDs(annTok, listed); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("read 50 = %d %s, want 204", resp.StatusCode, body)
		}
		if got := w.notices(annTok); got.Unread != total-50 {
			t.Errorf("unread = %d, want %d", got.Unread, total-50)
		}
	})
}

// AC-14 and AC-50: a publish is audited once, under the roster's unit, by
// whoever published it, with what it changed and how many it told.
func TestAC14APublishIsAuditedOnceOverHTTP(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	draft := w.draftWithShift(w.month)
	got := w.publish(w.mgr, draft.ID, draft.Revision)
	evs := w.events("roster.published")
	if len(evs) != 1 {
		t.Fatalf("roster.published events = %+v, want one", evs)
	}
	e := evs[0]
	if e.ActorID != w.mgrID || e.TargetType != "roster" || e.TargetID != draft.ID || e.ScopeID != w.ward.ID ||
		e.Label != "Ward 5A "+w.month.String() || e.Before["status"] != "draft" || e.After["status"] != "published" ||
		e.After["notified"] != fmt.Sprint(got.Notified) {
		t.Errorf("event = %+v, notified %d", e, got.Notified)
	}
	t.Run("AC-14/reading a notice records no publish", func(t *testing.T) {
		annTok := w.signIn(w.ann)
		w.readIDs(annTok, []string{w.notices(annTok).Notices[0].ID})
		if evs := w.events("roster.published"); len(evs) != 1 {
			t.Errorf("roster.published events = %d, want 1", len(evs))
		}
	})
}
