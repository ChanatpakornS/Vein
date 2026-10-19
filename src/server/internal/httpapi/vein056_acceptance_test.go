package httpapi_test

// QA acceptance tests for VEIN-056 (AC-10, server part): the session says
// whether LINE can be linked, the same for every role, and the notices list
// unread ones first, at most 50, so every unread notice is reachable in
// rounds. Black-box through the exported server over real HTTP.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa056LINE is a local stand-in for the server's LINE Login channel. The
// session never calls it; it only has to be there.
type qa056LINE struct{}

func (qa056LINE) AuthorizeURL(state, _, _ string) string {
	return "https://line.qa/authorize?state=" + state
}

func (qa056LINE) UserID(context.Context, string, string, string) (string, error) {
	return "", line.ErrExchange
}

// qa056Session is the part of the session body this ticket adds; a pointer,
// so that a missing field is told apart from false.
type qa056Session struct {
	LineAvailable *bool `json:"lineAvailable"`
}

// qa056Server starts a server over pool, with the server's own LINE
// channel when withLINE, and returns its URL.
func qa056Server(t *testing.T, withLINE bool) string {
	t.Helper()
	d := httpapi.Deps{Pool: testdb.New(t), BaseDomain: qaBaseDomain, Hasher: qaHasher}
	if withLINE {
		d.LINE = qa056LINE{}
	}
	srv := httptest.NewServer(httpapi.NewServer(d))
	t.Cleanup(srv.Close)
	return srv.URL
}

// qa056Connect commits a LINE channel of the organisation's own.
func qa056Connect(o rbacOrg) {
	o.t.Helper()
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		return line.SaveChannel(context.Background(), tx, line.Channel{LoginChannelID: "1234567890",
			LoginChannelSecret: "0123456789abcdef0123456789abcdef", MessagingToken: "abcdefghijklmnopqrstuvwxyz",
			ConnectedAt: time.Now()})
	})
}

// qa056Disconnect removes the organisation's own LINE channel.
func qa056Disconnect(o rbacOrg) {
	o.t.Helper()
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		_, removed, err := line.RemoveChannel(context.Background(), tx)
		if err == nil && !removed {
			o.t.Fatal("no channel to remove")
		}
		return err
	})
}

// qa056Available returns lineAvailable from GET /session as token, failing
// unless it answers 200 with the field.
func qa056Available(o rbacOrg, token string) bool {
	o.t.Helper()
	resp, body := o.do(http.MethodGet, "/api/v1/session", "", token)
	s := qa033Decode[qa056Session](o.t, resp, body, http.StatusOK)
	if s.LineAvailable == nil {
		o.t.Fatalf("session has no lineAvailable: %s", body)
	}
	return *s.LineAvailable
}

// qa056SignInAvailable signs p in with a fresh code and returns the token
// and lineAvailable from the sign-in's own session body.
func qa056SignInAvailable(o rbacOrg, p people.Person) (string, bool) {
	o.t.Helper()
	var code string
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(context.Background(), tx, qaHasher, p.ID, time.Now())
		return err
	})
	resp, body := o.do(http.MethodPost, "/api/v1/session/code", `{"staffId":"`+p.StaffID+`","code":"`+code+`"}`, "")
	s := qa033Decode[qa056Session](o.t, resp, body, http.StatusOK)
	if s.LineAvailable == nil {
		o.t.Fatalf("sign-in session has no lineAvailable: %s", body)
	}
	return qaToken(o.t, resp), *s.LineAvailable
}

// qa056Role is a person holding one role, or none, signed in.
type qa056Role struct {
	name  string
	token string
	// atSignIn is lineAvailable as the sign-in answered it.
	atSignIn bool
}

// qa056Roles signs in a person of every kind: no role, each built-in role
// at Ward 5A or the root, and a custom role.
func qa056Roles(o rbacOrg) []qa056Role {
	o.t.Helper()
	custom := o.role("Viewer", rbac.ViewRoster)
	refs := []struct {
		name string
		unit string
		ref  *rbac.RoleRef
	}{
		{"no role", "", nil},
		{"Staff", o.ward.ID, &rbac.RoleRef{Builtin: rbac.Staff}},
		{"Approver", o.ward.ID, &rbac.RoleRef{Builtin: rbac.Approver}},
		{"Rule Override", o.ward.ID, &rbac.RoleRef{Builtin: rbac.RuleOverride}},
		{"Roster Manager", o.ward.ID, &rbac.RoleRef{Builtin: rbac.RosterManager}},
		{"Org Admin", o.org.RootUnitID, &rbac.RoleRef{Builtin: rbac.OrgAdmin}},
		{"custom role", o.ward.ID, &rbac.RoleRef{CustomID: custom}},
	}
	roles := make([]qa056Role, 0, len(refs))
	for _, r := range refs {
		p := o.person(r.name, o.ward.ID)
		if r.ref != nil {
			o.assign(p.ID, r.unit, *r.ref)
		}
		tok, at := qa056SignInAvailable(o, p)
		roles = append(roles, qa056Role{name: r.name, token: tok, atSignIn: at})
	}
	return roles
}

// AC-10: lineAvailable is true exactly where LINE can be linked, the
// organisation's own channel or the server's, and the same for every role.
func TestAC10LineAvailableForEveryRoleOverHTTP(t *testing.T) {
	cases := []struct {
		name            string
		serverLINE, own bool
		want            bool
	}{
		{"neither the server nor the hospital has a channel", false, false, false},
		{"only the server has a channel", true, false, true},
		{"only the hospital has its own channel", false, true, true},
		{"both have a channel", true, true, true},
	}
	for _, c := range cases {
		t.Run("AC-10/"+c.name, func(t *testing.T) {
			url := qa056Server(t, c.serverLINE)
			o := newRBACOrg(t, testdb.New(t), url)
			if c.own {
				qa056Connect(o)
			}
			for _, r := range qa056Roles(o) {
				if r.atSignIn != c.want {
					t.Errorf("%s: lineAvailable at sign-in = %v, want %v", r.name, r.atSignIn, c.want)
				}
				if got := qa056Available(o, r.token); got != c.want {
					t.Errorf("%s: GET /session lineAvailable = %v, want %v", r.name, got, c.want)
				}
			}
		})
	}

	t.Run("AC-10/connecting and disconnecting the hospital's channel changes it at once", func(t *testing.T) {
		url := qa056Server(t, false)
		o := newRBACOrg(t, testdb.New(t), url)
		roles := qa056Roles(o)
		qa056Connect(o)
		for _, r := range roles {
			if !qa056Available(o, r.token) {
				t.Errorf("%s: lineAvailable = false after the hospital connected its channel", r.name)
			}
		}
		qa056Disconnect(o)
		for _, r := range roles {
			if qa056Available(o, r.token) {
				t.Errorf("%s: lineAvailable = true after the hospital disconnected its channel", r.name)
			}
		}
	})

	t.Run("AC-10/another hospital's channel does not count", func(t *testing.T) {
		url := qa056Server(t, false)
		pool := testdb.New(t)
		mine, theirs := newRBACOrg(t, pool, url), newRBACOrg(t, pool, url)
		qa056Connect(theirs)
		_, admin := mine.with("Admin", mine.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		if qa056Available(mine, admin) {
			t.Error("lineAvailable = true because another hospital has a channel")
		}
		_, theirAdmin := theirs.with("Admin", theirs.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		if !qa056Available(theirs, theirAdmin) {
			t.Error("lineAvailable = false at the hospital with its own channel")
		}
	})
}

// qa056Notice is one listed notice, with what the test checks.
type qa056Notice struct {
	ID        string
	CreatedAt time.Time
	Read      bool
}

func qa056List(w rosterWorld, token string) (int, []qa056Notice) {
	w.t.Helper()
	n := w.notices(token)
	out := make([]qa056Notice, 0, len(n.Notices))
	for _, x := range n.Notices {
		out = append(out, qa056Notice{ID: x.ID, CreatedAt: x.CreatedAt, Read: x.Read})
	}
	return n.Unread, out
}

// qa056CheckOrder fails unless list has its unread notices before its read
// ones, each newest first.
func qa056CheckOrder(t *testing.T, list []qa056Notice) {
	t.Helper()
	for i := 1; i < len(list); i++ {
		prev, cur := list[i-1], list[i]
		switch {
		case prev.Read && !cur.Read:
			t.Errorf("notice %d is unread after read notice %d", i, i-1)
		case prev.Read == cur.Read && cur.CreatedAt.After(prev.CreatedAt):
			t.Errorf("notice %d (%s) is newer than notice %d (%s) of the same state", i, cur.CreatedAt, i-1, prev.CreatedAt)
		}
	}
}

// qa056Age sets person personID's notices, in a fixed order, to have been
// created a minute apart after from, leaves the oldest unread of them
// unread and marks the rest read at at. It returns the unread IDs.
func qa056Age(t *testing.T, orgID, personID string, from time.Time, unread int, at time.Time) []string {
	t.Helper()
	admin := testdb.Admin(t)
	ctx := context.Background()
	if _, err := admin.Exec(ctx, `
		WITH n AS (SELECT id, row_number() OVER (ORDER BY id) AS rn FROM notifications WHERE org_id = $1 AND person_id = $2)
		UPDATE notifications SET created_at = $3::timestamptz + n.rn * interval '1 minute',
		       read_at = CASE WHEN n.rn > $4 THEN $5::timestamptz END
		FROM n WHERE notifications.org_id = $1 AND notifications.id = n.id`, orgID, personID, from, unread, at); err != nil {
		t.Fatal(err)
	}
	rows, err := admin.Query(ctx, `SELECT id::text FROM notifications WHERE org_id = $1 AND person_id = $2 AND read_at IS NULL`,
		orgID, personID)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// AC-10 (D12): a member with more than 50 notices, whose unread ones are
// older than 50 read ones, sees and marks every unread notice in rounds of
// at most 50, and never sees another person's or another hospital's.
func TestAC10EveryUnreadNoticeIsReachableInRoundsOverHTTP(t *testing.T) {
	pool, url := newRBACServer(t)
	w := newRosterWorld(t, newRBACOrg(t, pool, url))
	other := newRosterWorld(t, newRBACOrg(t, pool, url))
	const oldUnread, newRead = 60, notice.MaxListed
	draft := w.draftWithShift(w.month)
	theirDraft := other.draftWithShift(other.month)
	testdb.InOrg(t, pool, w.org.ID, func(tx pgx.Tx) error {
		for range oldUnread + newRead {
			if _, err := notice.RosterPublished(context.Background(), tx, draft.ID); err != nil {
				return err
			}
		}
		return nil
	})
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		for range 5 {
			if _, err := notice.RosterPublished(context.Background(), tx, theirDraft.ID); err != nil {
				return err
			}
		}
		return nil
	})
	base := time.Now().Add(-30 * 24 * time.Hour)
	// Ann: 60 unread, the oldest, then 50 read, the newest.
	annUnread := qa056Age(t, w.org.ID, w.ann.ID, base, oldUnread, time.Now().Add(-time.Hour))
	if len(annUnread) != oldUnread {
		t.Fatalf("Ann has %d unread, want %d", len(annUnread), oldUnread)
	}
	// Cat in the same ward, and Ann's namesake in another hospital: all
	// unread and newer than any of Ann's.
	catUnread := qa056Age(t, w.org.ID, w.cat.ID, base.Add(10*24*time.Hour), 1000, time.Now())
	theirUnread := qa056Age(t, other.org.ID, other.ann.ID, base.Add(10*24*time.Hour), 1000, time.Now())
	foreign := append(slices.Clone(catUnread), theirUnread...)

	annTok := w.signIn(w.ann)
	seen := map[string]bool{}
	for round := 1; ; round++ {
		if round > 3 {
			t.Fatal("unread notices still listed after 3 rounds")
		}
		unread, list := qa056List(w, annTok)
		if len(list) != notice.MaxListed {
			t.Fatalf("round %d: %d listed, want %d", round, len(list), notice.MaxListed)
		}
		qa056CheckOrder(t, list)
		var ids []string
		for _, n := range list {
			if slices.Contains(foreign, n.ID) {
				t.Fatalf("round %d: Ann's list has another person's notice %s", round, n.ID)
			}
			if !n.Read {
				ids = append(ids, n.ID)
			}
		}
		if want := oldUnread - len(seen); unread != want {
			t.Errorf("round %d: unread = %d, want %d", round, unread, want)
		}
		if want := min(oldUnread-len(seen), notice.MaxListed); len(ids) != want {
			t.Fatalf("round %d: %d unread listed, want %d", round, len(ids), want)
		}
		if len(ids) == 0 {
			break
		}
		for _, id := range ids {
			if seen[id] {
				t.Errorf("round %d: notice %s was already listed and marked", round, id)
			}
			seen[id] = true
		}
		if resp, body := w.readIDs(annTok, ids); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("round %d: read = %d %s, want 204", round, resp.StatusCode, body)
		}
	}
	for _, id := range annUnread {
		if !seen[id] {
			t.Errorf("unread notice %s was never listed", id)
		}
	}
	t.Run("AC-58/the others' notices stay unread", func(t *testing.T) {
		if unread, _ := qa056List(w, w.signIn(w.cat)); unread != len(catUnread) {
			t.Errorf("Cat's unread = %d, want %d", unread, len(catUnread))
		}
		if unread, list := qa056List(other, other.signIn(other.ann)); unread != 5 || len(list) != 5 {
			t.Errorf("the other hospital's Ann: %d unread, %d listed; want 5 and 5", unread, len(list))
		}
	})
	t.Run("AC-58/marking another hospital's notice marks nothing", func(t *testing.T) {
		if resp, body := w.readIDs(annTok, theirUnread); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("read = %d %s, want 204", resp.StatusCode, body)
		}
		if unread, _ := qa056List(other, other.signIn(other.ann)); unread != 5 {
			t.Errorf("the other hospital's Ann's unread = %d, want 5", unread)
		}
	})
}
