package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// linkLINE commits a LINE link for each of people, with user IDs from n up.
func (f orgFixture) linkLINE(t *testing.T, n int, people ...string) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		for i, id := range people {
			if _, err := line.Link(context.Background(), tx, id, lineUserID(n+i), f.clock.Now(), f.clock.Now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// lineLinks counts the organisation's LINE links.
func (f orgFixture) lineLinks(t *testing.T) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM line_links").Scan(&n)
	})
	return n
}

func channelJSON(id, secret, token string) map[string]string {
	return map[string]string{"loginChannelId": id, "loginChannelSecret": secret, "messagingAccessToken": token}
}

const (
	secretA = "0123456789abcdef0123456789abcdef"
	secretB = "fedcba9876543210fedcba9876543210"
	tokenA  = "eyJhbGciOiJIUzI1NiJ9.token-a"
	tokenB  = "eyJhbGciOiJIUzI1NiJ9.token-b"
)

// AC-08: LINE user IDs belong to a provider, so a change of the login
// channel ID clears the organisation's links in the same change and records
// how many; a new secret or token for the same channel keeps them, and the
// event names which credentials changed, never their values.
func TestAC08AChangeOfLoginChannelClearsTheLinks(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil).withLINE(fakeLINE{}))
	ann, bee := s.addPerson(t, "L0001", "Ann", s.ward.ID), s.addPerson(t, "L0002", "Bee", s.ward.ID)
	last := func(action string) auditEvent {
		t.Helper()
		ev := s.events(t, action)
		if len(ev) == 0 {
			t.Fatalf("no %s event", action)
		}
		return ev[len(ev)-1]
	}
	want := func(t *testing.T, got, want map[string]string) {
		t.Helper()
		if !maps.Equal(got, want) {
			t.Errorf("event values = %v, want %v", got, want)
		}
	}

	t.Run("AC-08/connecting where the server's channel was in use clears its links", func(t *testing.T) {
		s.linkLINE(t, 1, ann.ID, bee.ID)
		s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000000", secretA, tokenA), http.StatusOK)
		if n := s.lineLinks(t); n != 0 {
			t.Errorf("%d links left", n)
		}
		want(t, last("org.line_connected").After, map[string]string{"loginChannelId": "1650000000", "linksCleared": "2"})
	})
	t.Run("AC-08/a new secret keeps the links and names the secret only", func(t *testing.T) {
		s.linkLINE(t, 10, ann.ID)
		s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000000", secretB, tokenA), http.StatusOK)
		if n := s.lineLinks(t); n != 1 {
			t.Errorf("%d links, want 1 kept", n)
		}
		ev := last("org.line_connected")
		want(t, ev.Before, map[string]string{"loginChannelId": "1650000000"})
		want(t, ev.After, map[string]string{"loginChannelId": "1650000000", "credentialsChanged": "secret"})
	})
	t.Run("AC-08/a new token keeps the links and names the token only", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000000", secretB, tokenB), http.StatusOK)
		if n := s.lineLinks(t); n != 1 {
			t.Errorf("%d links, want 1 kept", n)
		}
		want(t, last("org.line_connected").After, map[string]string{"loginChannelId": "1650000000", "credentialsChanged": "token"})
	})
	t.Run("AC-08/a new secret and token name both", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000000", secretA, tokenA), http.StatusOK)
		want(t, last("org.line_connected").After, map[string]string{"loginChannelId": "1650000000", "credentialsChanged": "secret,token"})
	})
	t.Run("AC-08/another channel ID clears the links", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000001", secretA, tokenA), http.StatusOK)
		if n := s.lineLinks(t); n != 0 {
			t.Errorf("%d links left", n)
		}
		ev := last("org.line_connected")
		want(t, ev.Before, map[string]string{"loginChannelId": "1650000000"})
		want(t, ev.After, map[string]string{"loginChannelId": "1650000001", "linksCleared": "1"})
	})
	t.Run("AC-08/disconnecting clears the links", func(t *testing.T) {
		s.linkLINE(t, 20, ann.ID, bee.ID)
		s.admin.mustDo(http.MethodDelete, "/api/v1/settings/line", nil, http.StatusNoContent)
		if n := s.lineLinks(t); n != 0 {
			t.Errorf("%d links left", n)
		}
		ev := last("org.line_disconnected")
		want(t, ev.Before, map[string]string{"loginChannelId": "1650000001"})
		want(t, ev.After, map[string]string{"linksCleared": "2"})
	})
	t.Run("AC-08/with no links, nothing is recorded as cleared", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000002", secretA, tokenA), http.StatusOK)
		want(t, last("org.line_connected").After, map[string]string{"loginChannelId": "1650000002"})
	})
}

// AC-08: connecting, or falling back to, the server's own channel ID is no
// change of channel, so the links stay.
func TestAC08TheServersOwnChannelIDKeepsTheLinks(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil).withLINE(&line.LoginClient{ChannelID: "1650000000", ChannelSecret: secretA}))
	ann := s.addPerson(t, "L0001", "Ann", s.ward.ID)
	s.linkLINE(t, 1, ann.ID)
	s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000000", secretB, tokenA), http.StatusOK)
	s.admin.mustDo(http.MethodDelete, "/api/v1/settings/line", nil, http.StatusNoContent)
	if n := s.lineLinks(t); n != 1 {
		t.Errorf("%d links, want the one kept", n)
	}
	if ev := s.events(t, "org.line_connected"); len(ev) != 1 || ev[0].After["linksCleared"] != "" {
		t.Errorf("org.line_connected = %+v, want no links cleared", ev)
	}
}

// logRecords decodes the JSON log lines captureLog captured.
func logRecords(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(l) == 0 {
			continue
		}
		var r map[string]any
		if err := json.Unmarshal(l, &r); err != nil {
			t.Fatalf("log line %s: %v", l, err)
		}
		out = append(out, r)
	}
	return out
}

// copyClient returns a browser with c's cookies, for a concurrent request.
func copyClient(c *client) *client {
	return &client{t: c.t, h: c.h, host: c.host, cookies: maps.Clone(c.cookies), header: c.header}
}

// AC-08: concurrent changes are serialised on the organisation, so each
// event's before-values are the after-values of the change before it, and
// concurrent disconnects record one event.
func TestAC08ConcurrentSettingsChangesAuditInOrder(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	const n = 8
	run := func(do func(i int, c *client) *http.Response) []int {
		var wg sync.WaitGroup
		codes := make([]int, n)
		for i := range n {
			c := copyClient(s.admin)
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp := do(i, c)
				codes[i] = resp.StatusCode
			}()
		}
		wg.Wait()
		return codes
	}
	t.Run("AC-08/each settings event starts where the one before ended", func(t *testing.T) {
		codes := run(func(i int, c *client) *http.Response {
			return c.do(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 100 + i, "defaultLanguage": "en"})
		})
		for i, code := range codes {
			if code != http.StatusOK {
				t.Errorf("change %d = %d", i, code)
			}
		}
		ev := s.events(t, "org.settings_changed")
		if len(ev) != n {
			t.Fatalf("%d events, want %d", len(ev), n)
		}
		prev := map[string]string{"tradeCutoffHours": "24", "defaultLanguage": "th"}
		for i, e := range ev {
			if !maps.Equal(e.Before, prev) {
				t.Errorf("event %d before = %v, want %v", i, e.Before, prev)
			}
			prev = e.After
		}
	})
	t.Run("AC-08/concurrent connects of different channels each record what they replaced", func(t *testing.T) {
		run(func(i int, c *client) *http.Response {
			return c.do(http.MethodPut, "/api/v1/settings/line", channelJSON(strconv.Itoa(1650000100+i), secretA, tokenA))
		})
		ev := s.events(t, "org.line_connected")
		if len(ev) != n {
			t.Fatalf("%d events, want %d", len(ev), n)
		}
		prev := ""
		for i, e := range ev {
			if e.Before["loginChannelId"] != prev {
				t.Errorf("event %d before = %v, want channel %q", i, e.Before, prev)
			}
			prev = e.After["loginChannelId"]
		}
	})
	t.Run("AC-08/concurrent disconnects record one event", func(t *testing.T) {
		for i, code := range run(func(_ int, c *client) *http.Response {
			return c.do(http.MethodDelete, "/api/v1/settings/line", nil)
		}) {
			if code != http.StatusNoContent {
				t.Errorf("disconnect %d = %d", i, code)
			}
		}
		if ev := s.events(t, "org.line_disconnected"); len(ev) != 1 {
			t.Errorf("org.line_disconnected = %d events, want 1", len(ev))
		}
	})
}

// AC-08: a database error finding the organisation's channel on LINE's
// callback is logged and sends the browser to the failed page.
func TestAC08TheCallbackFailsToTheAppWhenTheChannelCannotBeRead(t *testing.T) {
	logs := captureLog(t)
	f := newOrgFixture(t, testdb.New(t), nil).withLINE(fakeLINE{})
	c := f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))
	state, _ := startLink(t, c)
	f.srv.(*server).channelOf = func(context.Context, pgx.Tx) (line.Channel, error) {
		return line.Channel{}, errors.New("database unavailable")
	}
	if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {state}}); got != lineFailed {
		t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
	}
	found := false
	for _, r := range logRecords(t, logs) {
		if r["err"] == "database unavailable" && r["route"] == "/api/v1/line/callback" {
			found = true
		}
	}
	if !found {
		t.Errorf("no log of the error: %s", logs)
	}
}

// AC-08: when LINE refuses the code, the log says whether the
// organisation's channel changed since the link started.
func TestAC08AFailedExchangeLogsWhetherTheChannelChanged(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprintf("AC-08/channel changed %v", changed), func(t *testing.T) {
			logs := captureLog(t)
			s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
			s.srv = newServer(Deps{Pool: s.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: s.clock.Now,
				NewLINE: func(id, _ string) line.Provider { return channelLINE{channelID: id} }}, routes)
			admin := copyClient(s.admin)
			admin.h = s.srv
			admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000000", secretA, tokenA), http.StatusOK)
			c := s.signedIn(t, s.addPerson(t, "L0001", "Ann", s.ward.ID))
			s.clock.advance(time.Minute)
			state, _ := startLink(t, c)
			if changed {
				s.clock.advance(time.Minute)
				admin.mustDo(http.MethodPut, "/api/v1/settings/line", channelJSON("1650000001", secretA, tokenA), http.StatusOK)
			}
			if got := comeBack(t, c, url.Values{"code": {"not-a-code"}, "state": {state}}); got != lineFailed {
				t.Errorf("callback = %q, want %q", got, lineFailed)
			}
			var got []string
			for _, r := range logRecords(t, logs) {
				if r["msg"] == "api: LINE did not confirm a link" {
					got = append(got, fmt.Sprint(r["channel_changed"]))
				}
			}
			if want := strconv.FormatBool(changed); len(got) != 1 || got[0] != want {
				t.Errorf("channel_changed logged %v, want [%s]", got, want)
			}
		})
	}
}
