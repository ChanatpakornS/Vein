package httpapi_test

// QA acceptance tests for VEIN-035 (AC-07 in part, with its AC-58
// isolation): an Org Admin reads the setup checklist and marks each step
// done or reopens it, and every change is audited, black-box through the
// exported server over real HTTP.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa035Steps are the seven steps of AC-07, in the story's order: tree,
// tracks and ranks, shift types, people, roles, rules, settings.
var qa035Steps = []string{"tree", "tracks", "shift_types", "people", "roles", "rules", "settings"}

// qa035Step and qa035Checklist are GET /api/v1/setup as the app reads it.
type qa035Step struct {
	Step   string  `json:"step"`
	Done   bool    `json:"done"`
	DoneAt *string `json:"doneAt"`
}

type qa035Checklist struct {
	Steps []qa035Step `json:"steps"`
}

// state returns each step as "name open" or "name done@<doneAt>".
func (c qa035Checklist) state() []string {
	var out []string
	for _, s := range c.Steps {
		switch {
		case s.Done && s.DoneAt != nil:
			out = append(out, s.Step+" done@"+*s.DoneAt)
		case !s.Done && s.DoneAt == nil:
			out = append(out, s.Step+" open")
		default:
			out = append(out, s.Step+" inconsistent")
		}
	}
	return out
}

// qa035Clock is the server's clock: a fixed time the test moves.
type qa035Clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *qa035Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *qa035Clock) advance(d time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
	return c.at
}

// qa035Server serves the API on clock, which starts at the current second.
func qa035Server(t *testing.T) (*db.AppPool, string, *qa035Clock) {
	t.Helper()
	pool := testdb.New(t)
	clock := &qa035Clock{at: time.Now().UTC().Truncate(time.Second)}
	srv := httptest.NewServer(httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher, Now: clock.Now}))
	t.Cleanup(srv.Close)
	return pool, srv.URL, clock
}

func qa035Stamp(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

// qa035Get answers GET /setup for token, which must succeed.
func qa035Get(o rbacOrg, token string) qa035Checklist {
	o.t.Helper()
	resp, body := o.do(http.MethodGet, "/api/v1/setup", "", token)
	return qa033Decode[qa035Checklist](o.t, resp, body, http.StatusOK)
}

// qa035Mark sends PUT /setup/steps/{step} {"done": done}, which must
// succeed, and returns the checklist it answers.
func qa035Mark(o rbacOrg, step string, done bool, token string) qa035Checklist {
	o.t.Helper()
	b := `{"done":false}`
	if done {
		b = `{"done":true}`
	}
	resp, body := o.do(http.MethodPut, "/api/v1/setup/steps/"+step, b, token)
	return qa033Decode[qa035Checklist](o.t, resp, body, http.StatusOK)
}

// qa035Open is a checklist of the seven steps with the given ones done at
// the given times and the rest open.
func qa035Open(done map[string]time.Time) []string {
	var out []string
	for _, s := range qa035Steps {
		if at, ok := done[s]; ok {
			out = append(out, s+" done@"+qa035Stamp(at))
		} else {
			out = append(out, s+" open")
		}
	}
	return out
}

// qa035Rows reads the organisation's setup_steps rows, "step@done_at".
func qa035Rows(o rbacOrg) []string {
	o.t.Helper()
	var out []string
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), "SELECT step, done_at FROM setup_steps ORDER BY step")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			var at time.Time
			if err := rows.Scan(&s, &at); err != nil {
				return err
			}
			out = append(out, s+"@"+qa035Stamp(at))
		}
		return rows.Err()
	})
	return out
}

// qa035EventSteps returns the step each of the organisation's events with
// action names, oldest first.
func qa035EventSteps(o rbacOrg, action string) []string {
	o.t.Helper()
	var out []string
	for _, e := range o.qa033Events(action) {
		out = append(out, e.After["step"])
	}
	return out
}

// AC-07: only a holder of org.manage at the root reads the checklist or
// marks a step; every other caller is refused and changes nothing.
func TestAC07WhoMayReadAndMarkTheChecklist(t *testing.T) {
	pool, srv, _ := qa035Server(t)
	o := newRBACOrg(t, pool, srv)
	_, admin := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	_, custom := o.with("Custom manager", o.org.RootUnitID, rbac.RoleRef{CustomID: o.role("Setup keeper", rbac.ManageOrg)})
	_, unitAdmin := o.with("Unit admin", o.surgery.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	_, approver := o.with("Approver", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.Approver})
	_, staff := o.with("Staff", o.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	_, rosterMgr := o.with("Roster", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.RosterManager})
	_, allButOrg := o.with("All but org", o.org.RootUnitID, rbac.RoleRef{CustomID: o.role("Everything else",
		rbac.ManagePeople, rbac.ManageRoles, rbac.ManageRoster, rbac.ViewAudit, rbac.ApproveTrade)})

	requests := []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/setup", ""},
		{http.MethodPut, "/api/v1/setup/steps/tree", `{"done":true}`},
		{http.MethodPut, "/api/v1/setup/steps/settings", `{"done":false}`},
		{http.MethodPut, "/api/v1/setup/steps/payroll", `{"done":true}`},
	}
	refused := map[string]string{"Org Admin of a unit below the root": unitAdmin, "Approver at the root": approver,
		"Staff": staff, "Roster Manager at the root": rosterMgr, "every permission but org.manage at the root": allButOrg}
	for who, tok := range refused {
		for _, r := range requests {
			t.Run("AC-07/"+who+" is refused "+r.method+" "+strings.TrimPrefix(r.path, "/api/v1"), func(t *testing.T) {
				resp, body := o.do(r.method, r.path, r.body, tok)
				qaWant(t, resp, body, http.StatusForbidden, "forbidden")
			})
		}
	}
	for _, r := range requests {
		t.Run("AC-07/no session is refused "+r.method+" "+strings.TrimPrefix(r.path, "/api/v1"), func(t *testing.T) {
			resp, body := o.do(r.method, r.path, r.body, "")
			qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		})
	}
	t.Run("AC-07/the refusals changed nothing and recorded nothing", func(t *testing.T) {
		if rows := qa035Rows(o); len(rows) != 0 {
			t.Errorf("setup_steps = %v after refusals, want none", rows)
		}
		if n := o.auditCount(); n != 0 {
			t.Errorf("%d audit events after refusals, want 0", n)
		}
	})
	t.Run("AC-07/an Org Admin at the root reads a new organisation's checklist, all open, in order", func(t *testing.T) {
		if got, want := qa035Get(o, admin).state(), qa035Open(nil); !slices.Equal(got, want) {
			t.Errorf("checklist = %v, want %v", got, want)
		}
	})
	t.Run("AC-07/a custom role holding org.manage at the root reads and marks", func(t *testing.T) {
		qa035Get(o, custom)
		if st := qa035Mark(o, "roles", true, custom).Steps[4]; st.Step != "roles" || !st.Done {
			t.Errorf("roles after the custom manager marks it = %+v", st)
		}
		if st := qa035Mark(o, "roles", false, custom).Steps[4]; st.Done {
			t.Errorf("roles after the custom manager reopens it = %+v", st)
		}
	})
}

// AC-07: each of the seven steps is marked done with its time and reopened;
// marking a done step again keeps its first time and records no second
// event; reopening an open step records nothing; marking a reopened step
// done again records a new time.
func TestAC07MarkingRemarkingAndReopeningSteps(t *testing.T) {
	pool, srv, clock := qa035Server(t)
	o := newRBACOrg(t, pool, srv)
	adminP, admin := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})

	first := clock.advance(time.Minute)
	t.Run("AC-07/marking a step answers the checklist with it done at the server's time", func(t *testing.T) {
		got := qa035Mark(o, "tracks", true, admin)
		want := qa035Open(map[string]time.Time{"tracks": first})
		if !slices.Equal(got.state(), want) {
			t.Errorf("PUT answers %v, want %v", got.state(), want)
		}
		if g := qa035Get(o, admin).state(); !slices.Equal(g, want) {
			t.Errorf("GET answers %v, want %v", g, want)
		}
	})
	t.Run("AC-07/marking a done step again keeps its first time and records no second event", func(t *testing.T) {
		clock.advance(time.Hour)
		before := o.auditCount()
		got := qa035Mark(o, "tracks", true, admin)
		if want := qa035Open(map[string]time.Time{"tracks": first}); !slices.Equal(got.state(), want) {
			t.Errorf("checklist = %v, want %v", got.state(), want)
		}
		if rows := qa035Rows(o); !slices.Equal(rows, []string{"tracks@" + qa035Stamp(first)}) {
			t.Errorf("rows = %v", rows)
		}
		if n := o.auditCount(); n != before {
			t.Errorf("audit events %d -> %d on re-marking, want no new event", before, n)
		}
	})
	t.Run("AC-07/the done event names the step, the actor and the organisation at the root", func(t *testing.T) {
		ev := o.qa033Events("org.setup_step_done")
		if len(ev) != 1 {
			t.Fatalf("done events = %+v, want 1", ev)
		}
		e := ev[0]
		if e.Actor != adminP.ID || e.TargetType != "org" || e.TargetID != o.org.ID || e.TargetLabel != o.org.Name ||
			e.Scope != o.org.RootUnitID || e.After["step"] != "tracks" || len(e.After) != 1 {
			t.Errorf("done event = %+v", e)
		}
	})
	t.Run("AC-07/reopening a done step opens it and records one reopened event", func(t *testing.T) {
		clock.advance(time.Minute)
		got := qa035Mark(o, "tracks", false, admin)
		if want := qa035Open(nil); !slices.Equal(got.state(), want) {
			t.Errorf("checklist = %v, want %v", got.state(), want)
		}
		if rows := qa035Rows(o); len(rows) != 0 {
			t.Errorf("rows after reopening = %v, want none", rows)
		}
		ev := o.qa033Events("org.setup_step_reopened")
		if len(ev) != 1 || ev[0].Actor != adminP.ID || ev[0].TargetID != o.org.ID || ev[0].Scope != o.org.RootUnitID || ev[0].After["step"] != "tracks" {
			t.Errorf("reopened events = %+v", ev)
		}
	})
	t.Run("AC-07/reopening an open step changes nothing and records nothing", func(t *testing.T) {
		before := o.auditCount()
		for _, s := range []string{"tracks", "people"} {
			if got := qa035Mark(o, s, false, admin); !slices.Equal(got.state(), qa035Open(nil)) {
				t.Errorf("reopening open %s answers %v", s, got.state())
			}
		}
		if n := o.auditCount(); n != before {
			t.Errorf("audit events %d -> %d on reopening open steps, want no new event", before, n)
		}
	})
	t.Run("AC-07/marking a reopened step done again records its new time", func(t *testing.T) {
		again := clock.advance(time.Minute)
		got := qa035Mark(o, "tracks", true, admin)
		if want := qa035Open(map[string]time.Time{"tracks": again}); !slices.Equal(got.state(), want) {
			t.Errorf("checklist = %v, want %v", got.state(), want)
		}
		if steps := qa035EventSteps(o, "org.setup_step_done"); !slices.Equal(steps, []string{"tracks", "tracks"}) {
			t.Errorf("done events of %v, want two of tracks", steps)
		}
	})
	t.Run("AC-07/every one of the seven steps is marked done and reopened", func(t *testing.T) {
		qa035Mark(o, "tracks", false, admin)
		done := map[string]time.Time{}
		for _, s := range qa035Steps {
			done[s] = clock.advance(time.Second)
			if got, want := qa035Mark(o, s, true, admin).state(), qa035Open(done); !slices.Equal(got, want) {
				t.Errorf("after marking %s: %v, want %v", s, got, want)
			}
		}
		for _, s := range qa035Steps {
			delete(done, s)
			if got, want := qa035Mark(o, s, false, admin).state(), qa035Open(done); !slices.Equal(got, want) {
				t.Errorf("after reopening %s: %v, want %v", s, got, want)
			}
		}
		if got := qa035EventSteps(o, "org.setup_step_done"); !slices.Equal(got, append([]string{"tracks", "tracks"}, qa035Steps...)) {
			t.Errorf("done events of %v", got)
		}
		if got := qa035EventSteps(o, "org.setup_step_reopened"); !slices.Equal(got, append([]string{"tracks", "tracks"}, qa035Steps...)) {
			t.Errorf("reopened events of %v", got)
		}
	})
}

// AC-07: a name that is not one of the seven steps is 404 and a body that is
// not {"done": bool} is 400; neither changes or records anything.
func TestAC07UnknownStepsAndBadBodiesAreRefused(t *testing.T) {
	pool, srv, _ := qa035Server(t)
	o := newRBACOrg(t, pool, srv)
	_, admin := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	qa035Mark(o, "people", true, admin)
	rows, events := qa035Rows(o), o.auditCount()

	for _, step := range []string{"payroll", "TREE", "Tree", "tree%20", "%20tree", "shift-types", "shifttypes", "tracks_and_ranks", "tree%00", "%E0%B8%95"} {
		for _, b := range []string{`{"done":true}`, `{"done":false}`} {
			t.Run("AC-07/unknown step "+step+" "+b+" is 404", func(t *testing.T) {
				resp, body := o.do(http.MethodPut, "/api/v1/setup/steps/"+step, b, admin)
				qaWant(t, resp, body, http.StatusNotFound, "not_found")
			})
		}
	}
	for _, path := range []string{"/api/v1/setup/steps/", "/api/v1/setup/steps/tree/extra", "/api/v1/setup/steps"} {
		t.Run("AC-07/PUT "+path+" is not a step", func(t *testing.T) {
			resp, body := o.do(http.MethodPut, path, `{"done":true}`, admin)
			if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
				t.Errorf("PUT %s = %d %s, want 404 or 405", path, resp.StatusCode, body)
			}
		})
	}
	t.Run("AC-07/no body is 415", func(t *testing.T) {
		resp, body := o.do(http.MethodPut, "/api/v1/setup/steps/tree", "", admin)
		qaWant(t, resp, body, http.StatusUnsupportedMediaType, "unsupported_media_type")
	})
	for _, b := range []string{`{}`, `{"done":null}`, `{"done":"true"}`, `{"done":1}`, `{"done":0}`, `{"Done":true,"done":null}`,
		`{"done":true,"step":"tree"}`, `{"done":true,"doneAt":"2020-01-01T00:00:00Z"}`, `[true]`, `true`, `null`, `not json`,
		`{"done":true}{"done":false}`, `{"done":true`} {
		t.Run("AC-07/body "+b+" is 400", func(t *testing.T) {
			resp, body := o.do(http.MethodPut, "/api/v1/setup/steps/tree", b, admin)
			qaWant(t, resp, body, http.StatusBadRequest, "bad_request")
			resp, body = o.do(http.MethodPut, "/api/v1/setup/steps/people", b, admin)
			qaWant(t, resp, body, http.StatusBadRequest, "bad_request")
		})
	}
	t.Run("AC-07/the refusals changed nothing and recorded nothing", func(t *testing.T) {
		if got := qa035Rows(o); !slices.Equal(got, rows) {
			t.Errorf("rows = %v, want %v", got, rows)
		}
		if n := o.auditCount(); n != events {
			t.Errorf("audit events %d -> %d, want no new event", events, n)
		}
	})
}

// AC-07, AC-58: each organisation's checklist and its events are its own;
// another organisation's admin session is not one here.
func TestAC58TheChecklistIsTheOrganisationsOwn(t *testing.T) {
	pool, srv, clock := qa035Server(t)
	a, b := newRBACOrg(t, pool, srv), newRBACOrg(t, pool, srv)
	_, adminA := a.with("Admin A", a.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	_, adminB := b.with("Admin B", b.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	atA := clock.advance(time.Minute)
	qa035Mark(a, "tree", true, adminA)
	qa035Mark(a, "people", true, adminA)

	t.Run("AC-58/B's checklist is all open after A marks steps", func(t *testing.T) {
		if got := qa035Get(b, adminB).state(); !slices.Equal(got, qa035Open(nil)) {
			t.Errorf("B's checklist = %v", got)
		}
	})
	t.Run("AC-58/A's Org Admin session is not one at B", func(t *testing.T) {
		for _, r := range []struct{ method, path, body string }{
			{http.MethodGet, "/api/v1/setup", ""},
			{http.MethodPut, "/api/v1/setup/steps/tree", `{"done":true}`},
			{http.MethodPut, "/api/v1/setup/steps/rules", `{"done":false}`},
		} {
			resp, body := b.do(r.method, r.path, r.body, adminA)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("A's admin %s %s at B = %d %s, want 401", r.method, r.path, resp.StatusCode, body)
			}
		}
		if rows := qa035Rows(b); len(rows) != 0 {
			t.Errorf("B's rows = %v after A's session tried B, want none", rows)
		}
	})
	t.Run("AC-58/B marking and reopening the step A has done leave A's untouched", func(t *testing.T) {
		atB := clock.advance(time.Hour)
		if got := qa035Mark(b, "tree", true, adminB).state(); !slices.Equal(got, qa035Open(map[string]time.Time{"tree": atB})) {
			t.Errorf("B marks tree: %v, want it done at B's own time", got)
		}
		qa035Mark(b, "people", true, adminB)
		qa035Mark(b, "people", false, adminB)
		qa035Mark(b, "tree", false, adminB)
		if got := qa035Get(a, adminA).state(); !slices.Equal(got, qa035Open(map[string]time.Time{"tree": atA, "people": atA})) {
			t.Errorf("A's checklist = %v", got)
		}
		if got := qa035Get(b, adminB).state(); !slices.Equal(got, qa035Open(nil)) {
			t.Errorf("B's checklist = %v", got)
		}
	})
	t.Run("AC-58/each organisation's audit holds only its own setup events", func(t *testing.T) {
		if got := qa035EventSteps(a, "org.setup_step_done"); !slices.Equal(got, []string{"tree", "people"}) {
			t.Errorf("A's done events of %v", got)
		}
		if got := qa035EventSteps(a, "org.setup_step_reopened"); len(got) != 0 {
			t.Errorf("A has reopened events %v from B", got)
		}
		if got := qa035EventSteps(b, "org.setup_step_done"); !slices.Equal(got, []string{"tree", "people"}) {
			t.Errorf("B's done events of %v", got)
		}
		if got := qa035EventSteps(b, "org.setup_step_reopened"); !slices.Equal(got, []string{"people", "tree"}) {
			t.Errorf("B's reopened events of %v", got)
		}
		for _, e := range b.qa033Events("org.setup_step_done") {
			if e.TargetID != b.org.ID || e.Scope != b.org.RootUnitID {
				t.Errorf("B's event %+v targets another organisation", e)
			}
		}
	})
}

// AC-07: requests that mark or reopen the same step at once leave it in one
// state with one time, and record the change at most once.
func TestAC07ConcurrentMarksRecordAtMostOneEvent(t *testing.T) {
	pool, srv, clock := qa035Server(t)
	o := newRBACOrg(t, pool, srv)
	_, admin := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	_, custom := o.with("Custom manager", o.org.RootUnitID, rbac.RoleRef{CustomID: o.role("Setup keeper", rbac.ManageOrg)})
	const n = 12

	// race sends n PUTs of body to step at once, alternating the two
	// sessions, and returns each status and body.
	race := func(step, body string) []string {
		var wg sync.WaitGroup
		start := make(chan struct{})
		out := make([]string, n)
		for i := range n {
			tok := admin
			if i%2 == 1 {
				tok = custom
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				req, err := http.NewRequest(http.MethodPut, srv+"/api/v1/setup/steps/"+step, strings.NewReader(body))
				if err != nil {
					out[i] = err.Error()
					return
				}
				req.Host = o.host
				req.Header.Set("Content-Type", "application/json")
				req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: tok})
				<-start
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					out[i] = err.Error()
					return
				}
				defer resp.Body.Close()
				var c qa035Checklist
				if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&c) != nil {
					out[i] = resp.Status
					return
				}
				out[i] = strings.Join(c.state(), ",")
			}()
		}
		close(start)
		wg.Wait()
		return out
	}

	at := clock.advance(time.Minute)
	t.Run("AC-07/concurrent marks of one step record one done event and one time", func(t *testing.T) {
		want := strings.Join(qa035Open(map[string]time.Time{"rules": at}), ",")
		for i, got := range race("rules", `{"done":true}`) {
			if got != want {
				t.Errorf("request %d answered %s, want %s", i, got, want)
			}
		}
		if got := qa035EventSteps(o, "org.setup_step_done"); !slices.Equal(got, []string{"rules"}) {
			t.Errorf("done events of %v, want exactly one of rules", got)
		}
		if rows := qa035Rows(o); !slices.Equal(rows, []string{"rules@" + qa035Stamp(at)}) {
			t.Errorf("rows = %v", rows)
		}
	})
	clock.advance(time.Minute)
	t.Run("AC-07/concurrent reopens of one step record one reopened event", func(t *testing.T) {
		want := strings.Join(qa035Open(nil), ",")
		for i, got := range race("rules", `{"done":false}`) {
			if got != want {
				t.Errorf("request %d answered %s, want %s", i, got, want)
			}
		}
		if got := qa035EventSteps(o, "org.setup_step_reopened"); !slices.Equal(got, []string{"rules"}) {
			t.Errorf("reopened events of %v, want exactly one of rules", got)
		}
		if rows := qa035Rows(o); len(rows) != 0 {
			t.Errorf("rows = %v, want none", rows)
		}
	})
}
