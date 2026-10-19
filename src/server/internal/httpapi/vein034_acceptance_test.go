package httpapi_test

// QA acceptance tests for VEIN-034 (AC-08, with its AC-58 isolation): an Org
// Admin sets the trade cutoff and the default language and connects the
// organisation's LINE channel, which LINE linking then uses, black-box
// through the exported server over real HTTP.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The credentials the tests connect; no response, audit event or log line
// may ever carry the secrets or tokens.
const (
	qa034ID      = "1650000034"
	qa034Secret  = "0a1b2c3d4e5f60718293a4b5c6d7e8f9"
	qa034Token   = "eyJhbGciOiJIUzI1NiJ9.qa034-messaging-token"
	qa034ID2     = "1650000035"
	qa034Secret2 = "f9e8d7c6b5a4938271605f4e3d2c1b0a"
	qa034Token2  = "eyJhbGciOiJIUzI1NiJ9.qa034-replacement-token"
)

// qa034Credentials are every secret and token the tests submit.
var qa034Credentials = []string{qa034Secret, qa034Token, qa034Secret2, qa034Token2, "qa034-messaging-token", "qa034-replacement-token"}

func qa034Connect(id, secret, token string) string {
	return fmt.Sprintf(`{"loginChannelId":%q,"loginChannelSecret":%q,"messagingAccessToken":%q}`, id, secret, token)
}

// qa034Settings is GET /api/v1/settings as the app reads it.
type qa034Settings struct {
	TradeCutoffHours int    `json:"tradeCutoffHours"`
	DefaultLanguage  string `json:"defaultLanguage"`
	Line             struct {
		Connected      bool   `json:"connected"`
		LoginChannelID string `json:"loginChannelId"`
		ConnectedAt    string `json:"connectedAt"`
	} `json:"line"`
}

// qa034LINE stands in for one LINE Login channel, named name: its consent
// screen names the channel as client_id, and it confirms a code of the form
// "code-for-<user ID>", noting which channel confirmed it.
type qa034LINE struct {
	name string
	log  *qa034Calls
}

type qa034Calls struct {
	mu    sync.Mutex
	made  []string // id:secret of every provider NewLINE made
	codes []string // channel name:code of every code exchanged
}

func (c *qa034Calls) add(list *[]string, s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	*list = append(*list, s)
}

func (c *qa034Calls) snapshot() (made, codes []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.made...), append([]string(nil), c.codes...)
}

func (l qa034LINE) AuthorizeURL(state, _, redirectURI string) string {
	return "https://line.test/authorize?" + url.Values{"client_id": {l.name}, "state": {state}, "redirect_uri": {redirectURI}}.Encode()
}

func (l qa034LINE) UserID(_ context.Context, code, _, _ string) (string, error) {
	l.log.add(&l.log.codes, l.name+":"+code)
	if id, ok := strings.CutPrefix(code, "code-for-"); ok {
		return id, nil
	}
	return "", fmt.Errorf("qa034 LINE %s: unknown code: %w", l.name, line.ErrExchange)
}

// qa034Server serves the API with, if env is set, a qa034LINE named "env"
// as the server's own LINE channel and, unless real is set, a NewLINE that makes a qa034LINE
// named after the organisation's channel ID and notes the ID and secret it
// was given. With real set, NewLINE is nil: the server's own LoginClient.
func qa034Server(t *testing.T, env, real bool) (*db.AppPool, string, *qa034Calls) {
	t.Helper()
	pool := testdb.New(t)
	calls := &qa034Calls{}
	d := httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher}
	if env {
		d.LINE = qa034LINE{name: "env", log: calls}
	}
	if !real {
		d.NewLINE = func(id, secret string) line.Provider {
			calls.add(&calls.made, id+":"+secret)
			return qa034LINE{name: id, log: calls}
		}
	}
	srv := httptest.NewServer(httpapi.NewServer(d))
	t.Cleanup(srv.Close)
	return pool, srv.URL, calls
}

// qa034Admin signs in a new Org Admin at the root.
func qa034Admin(o rbacOrg) string {
	_, tok := o.with("Admin", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	return tok
}

// qa034Get answers GET /settings for token, which must succeed.
func qa034Get(o rbacOrg, token string) qa034Settings {
	o.t.Helper()
	resp, body := o.do(http.MethodGet, "/api/v1/settings", "", token)
	return qa033Decode[qa034Settings](o.t, resp, body, http.StatusOK)
}

// qa034Stored reads the organisation's settings and channel from the
// database: cutoff, language, and "id:secret:token" or "" with no channel.
func qa034Stored(o rbacOrg) (int, string, string) {
	o.t.Helper()
	var cutoff int
	var lang, ch string
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		if err := tx.QueryRow(ctx, "SELECT trade_cutoff_hours, default_language FROM orgs WHERE id = current_org_id()").Scan(&cutoff, &lang); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, "SELECT login_channel_id || ':' || login_channel_secret || ':' || messaging_access_token FROM line_channels").Scan(&ch)
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	})
	return cutoff, lang, ch
}

// qa034AuditText returns every audit event of the organisation as JSON
// text, whole rows.
func qa034AuditText(o rbacOrg) string {
	o.t.Helper()
	var b strings.Builder
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), "SELECT row_to_json(a)::text FROM audit_events a")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return err
			}
			b.WriteString(s)
			b.WriteByte('\n')
		}
		return rows.Err()
	})
	return b.String()
}

// qa034NoCredential fails the test if text carries any submitted secret or
// token.
func qa034NoCredential(t *testing.T, where, text string) {
	t.Helper()
	for _, c := range qa034Credentials {
		if strings.Contains(text, c) {
			t.Errorf("%s carries the credential %q: %s", where, c, text)
		}
	}
}

// qa034Start consents to linking for token and returns the channel the
// consent screen names and the state.
func qa034Start(o rbacOrg, token string) (channel, state string) {
	o.t.Helper()
	resp, body := o.do(http.MethodPost, "/api/v1/line/link", `{"consent":true}`, token)
	b := qa033Decode[struct {
		AuthorizeURL string `json:"authorizeUrl"`
	}](o.t, resp, body, http.StatusOK)
	u, err := url.Parse(b.AuthorizeURL)
	if err != nil {
		o.t.Fatal(err)
	}
	return u.Query().Get("client_id"), u.Query().Get("state")
}

// qa034Callback comes back from LINE with q, without following the
// redirect, and returns where the server sends the browser.
func qa034Callback(o rbacOrg, token string, q url.Values) string {
	o.t.Helper()
	req, err := http.NewRequest(http.MethodGet, o.srv+"/api/v1/line/callback?"+q.Encode(), nil)
	if err != nil {
		o.t.Fatal(err)
	}
	req.Host = o.host
	req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: token})
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		o.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		o.t.Fatalf("callback = %d, want 303", resp.StatusCode)
	}
	return resp.Header.Get("Location")
}

const (
	qa034Linked = "/link-line?result=linked"
	qa034Failed = "/link-line?result=failed"
)

// AC-08: only an Org Admin, or a role holding org.manage at the root, reads
// or changes the settings and connects or disconnects LINE; every other
// caller is refused and changes nothing.
func TestAC08WhoMayManageTheSettings(t *testing.T) {
	pool, srv, _ := qa034Server(t, false, false)
	o := newRBACOrg(t, pool, srv)
	admin := qa034Admin(o)
	_, custom := o.with("Custom manager", o.org.RootUnitID, rbac.RoleRef{CustomID: o.role("Settings keeper", rbac.ManageOrg)})
	_, unitAdmin := o.with("Unit admin", o.surgery.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	_, approver := o.with("Approver", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.Approver})
	_, staff := o.with("Staff", o.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	_, rosterMgr := o.with("Roster", o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.RosterManager})
	_, allButOrg := o.with("All but org", o.org.RootUnitID, rbac.RoleRef{CustomID: o.role("Everything else",
		rbac.ManagePeople, rbac.ManageRoles, rbac.ManageRoster, rbac.ViewAudit, rbac.ApproveTrade)})

	requests := []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/settings", ""},
		{http.MethodPut, "/api/v1/settings", `{"tradeCutoffHours":6,"defaultLanguage":"en"}`},
		{http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID, qa034Secret, qa034Token)},
		{http.MethodDelete, "/api/v1/settings/line", ""},
	}
	refused := map[string]string{"Org Admin of a unit below the root": unitAdmin, "Approver at the root": approver,
		"Staff": staff, "Roster Manager at the root": rosterMgr, "every permission but org.manage at the root": allButOrg}
	for who, tok := range refused {
		for _, r := range requests {
			t.Run("AC-08/"+who+" is refused "+r.method+" "+strings.TrimPrefix(r.path, "/api/v1"), func(t *testing.T) {
				resp, body := o.do(r.method, r.path, r.body, tok)
				qaWant(t, resp, body, http.StatusForbidden, "forbidden")
				qa034NoCredential(t, "the refusal", body)
			})
		}
	}
	for _, r := range requests {
		t.Run("AC-08/no session is refused "+r.method+" "+strings.TrimPrefix(r.path, "/api/v1"), func(t *testing.T) {
			resp, body := o.do(r.method, r.path, r.body, "")
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("anonymous %s %s = %d %s, want 401", r.method, r.path, resp.StatusCode, body)
			}
		})
	}
	t.Run("AC-08/the refusals changed nothing and recorded nothing", func(t *testing.T) {
		if cutoff, lang, ch := qa034Stored(o); cutoff != 24 || lang != "th" || ch != "" {
			t.Errorf("stored = %d %s %q, want 24 th and no channel", cutoff, lang, ch)
		}
		if n := o.auditCount(); n != 0 {
			t.Errorf("%d audit events after refusals, want 0", n)
		}
	})
	t.Run("AC-08/an Org Admin at the root manages every setting", func(t *testing.T) {
		for _, r := range requests {
			resp, body := o.do(r.method, r.path, r.body, admin)
			if resp.StatusCode/100 != 2 {
				t.Errorf("Org Admin %s %s = %d %s", r.method, r.path, resp.StatusCode, body)
			}
		}
	})
	t.Run("AC-08/a custom role holding org.manage at the root manages every setting", func(t *testing.T) {
		for _, r := range requests {
			resp, body := o.do(r.method, r.path, r.body, custom)
			if resp.StatusCode/100 != 2 {
				t.Errorf("custom manager %s %s = %d %s", r.method, r.path, resp.StatusCode, body)
			}
		}
	})
}

// AC-08: a new organisation's trade cutoff is 24 hours and its language
// Thai; an Org Admin changes them within their bounds; every refusal names
// its reason and changes nothing.
func TestAC08TheTradeCutoffAndTheDefaultLanguage(t *testing.T) {
	pool, srv, _ := qa034Server(t, false, false)
	o := newRBACOrg(t, pool, srv)
	admin := qa034Admin(o)

	t.Run("AC-08/defaults are 24 hours, Thai and LINE not connected", func(t *testing.T) {
		s := qa034Get(o, admin)
		if s.TradeCutoffHours != 24 || s.DefaultLanguage != "th" || s.Line.Connected || s.Line.LoginChannelID != "" || s.Line.ConnectedAt != "" {
			t.Errorf("defaults = %+v", s)
		}
		resp, body := o.do(http.MethodGet, "/api/v1/org", "", "")
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"defaultLanguage":"th"`) {
			t.Errorf("GET /org anonymously = %d %s, want the default language th", resp.StatusCode, body)
		}
	})
	for _, c := range []struct {
		name string
		body string
		code string
	}{
		{"a cutoff of 0", `{"tradeCutoffHours":0,"defaultLanguage":"th"}`, "cutoff_invalid"},
		{"a cutoff of -1", `{"tradeCutoffHours":-1,"defaultLanguage":"th"}`, "cutoff_invalid"},
		{"a cutoff of 721", `{"tradeCutoffHours":721,"defaultLanguage":"th"}`, "cutoff_invalid"},
		{"no cutoff", `{"defaultLanguage":"th"}`, "cutoff_invalid"},
		{"the language fr", `{"tradeCutoffHours":24,"defaultLanguage":"fr"}`, "language_invalid"},
		{"the language TH", `{"tradeCutoffHours":24,"defaultLanguage":"TH"}`, "language_invalid"},
		{"an empty language", `{"tradeCutoffHours":24,"defaultLanguage":""}`, "language_invalid"},
		{"no language", `{"tradeCutoffHours":24}`, "language_invalid"},
	} {
		t.Run("AC-08/"+c.name+" is refused", func(t *testing.T) {
			resp, body := o.do(http.MethodPut, "/api/v1/settings", c.body, admin)
			qaWant(t, resp, body, http.StatusUnprocessableEntity, c.code)
		})
	}
	t.Run("AC-08/the cutoff refusal says the maximum is 720", func(t *testing.T) {
		_, body := o.do(http.MethodPut, "/api/v1/settings", `{"tradeCutoffHours":721,"defaultLanguage":"th"}`, admin)
		if !strings.Contains(body, `"max":720`) {
			t.Errorf("refusal = %s, want params max 720", body)
		}
	})
	for _, c := range []struct{ name, body string }{
		{"a fractional cutoff", `{"tradeCutoffHours":1.5,"defaultLanguage":"th"}`},
		{"a cutoff as a string", `{"tradeCutoffHours":"24","defaultLanguage":"th"}`},
		{"an unknown field", `{"tradeCutoffHours":24,"defaultLanguage":"th","freezeDays":3}`},
		{"a body that is not JSON", `cutoff=24`},
	} {
		t.Run("AC-08/"+c.name+" is refused", func(t *testing.T) {
			resp, body := o.do(http.MethodPut, "/api/v1/settings", c.body, admin)
			if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("PUT /settings %s = %d %s, want 400 or 422", c.body, resp.StatusCode, body)
			}
		})
	}
	t.Run("AC-08/the refusals changed nothing and recorded nothing", func(t *testing.T) {
		if cutoff, lang, _ := qa034Stored(o); cutoff != 24 || lang != "th" {
			t.Errorf("stored = %d %s, want 24 th", cutoff, lang)
		}
		if n := o.auditCount(); n != 0 {
			t.Errorf("%d audit events, want 0", n)
		}
	})
	t.Run("AC-08/the bounds 1 and 720 hours are accepted and stored", func(t *testing.T) {
		for _, h := range []int{1, 720} {
			resp, body := o.do(http.MethodPut, "/api/v1/settings", fmt.Sprintf(`{"tradeCutoffHours":%d,"defaultLanguage":"en"}`, h), admin)
			s := qa033Decode[qa034Settings](t, resp, body, http.StatusOK)
			if s.TradeCutoffHours != h || s.DefaultLanguage != "en" {
				t.Errorf("answer = %+v, want %d en", s, h)
			}
			if cutoff, lang, _ := qa034Stored(o); cutoff != h || lang != "en" {
				t.Errorf("stored = %d %s, want %d en", cutoff, lang, h)
			}
			if got := qa034Get(o, admin); got.TradeCutoffHours != h {
				t.Errorf("GET /settings = %+v, want %d", got, h)
			}
		}
		resp, body := o.do(http.MethodGet, "/api/v1/org", "", "")
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"defaultLanguage":"en"`) {
			t.Errorf("GET /org = %d %s, want the default language en", resp.StatusCode, body)
		}
	})
	t.Run("AC-08/each change is audited with before and after; a no-op is not", func(t *testing.T) {
		admins := o.qa033Events("org.settings_changed")
		if len(admins) != 2 {
			t.Fatalf("org.settings_changed = %+v, want 2 (to 1 en, to 720 en)", admins)
		}
		e := admins[0]
		if e.TargetType != "org" || e.TargetID != o.org.ID || e.Scope != o.org.RootUnitID || e.Actor == "" ||
			e.Before["tradeCutoffHours"] != "24" || e.Before["defaultLanguage"] != "th" ||
			e.After["tradeCutoffHours"] != "1" || e.After["defaultLanguage"] != "en" {
			t.Errorf("first change = %+v", e)
		}
		if e := admins[1]; e.Before["tradeCutoffHours"] != "1" || e.After["tradeCutoffHours"] != "720" {
			t.Errorf("second change = %+v", e)
		}
		before := o.auditCount()
		resp, body := o.do(http.MethodPut, "/api/v1/settings", `{"tradeCutoffHours":720,"defaultLanguage":"en"}`, admin)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("no-op = %d %s", resp.StatusCode, body)
		}
		if n := o.auditCount(); n != before {
			t.Errorf("a no-op settings change recorded %d events", n-before)
		}
	})
}

// AC-08: an Org Admin connects the organisation's LINE channel; the
// settings say it is connected and name its channel ID, and no response,
// error, audit event or log line ever carries the secret or the token.
func TestAC08ConnectingLINENeverAnswersTheSecretOrToken(t *testing.T) {
	logs := recordDefaultLog(t)
	pool, srv, _ := qa034Server(t, true, false)
	o := newRBACOrg(t, pool, srv)
	admin := qa034Admin(o)
	var bodies []string
	keep := func(_ *http.Response, body string) { bodies = append(bodies, body) }

	t.Run("AC-08/connecting answers the settings with the channel ID only", func(t *testing.T) {
		resp, body := o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID, qa034Secret, qa034Token), admin)
		keep(resp, body)
		s := qa033Decode[qa034Settings](t, resp, body, http.StatusOK)
		if !s.Line.Connected || s.Line.LoginChannelID != qa034ID || s.Line.ConnectedAt == "" {
			t.Errorf("answer = %+v", s)
		}
		var raw map[string]any
		_ = json.Unmarshal([]byte(body), &raw)
		if l, _ := raw["line"].(map[string]any); len(l) != 3 {
			t.Errorf("line = %v, want only connected, loginChannelId and connectedAt", l)
		}
		if _, _, ch := qa034Stored(o); ch != qa034ID+":"+qa034Secret+":"+qa034Token {
			t.Errorf("stored channel = %q", ch)
		}
	})
	t.Run("AC-08/no read of the settings or the organisation carries a credential", func(t *testing.T) {
		keep(o.do(http.MethodGet, "/api/v1/settings", "", admin))
		keep(o.do(http.MethodPut, "/api/v1/settings", `{"tradeCutoffHours":12,"defaultLanguage":"th"}`, admin))
		keep(o.do(http.MethodGet, "/api/v1/org", "", ""))
		keep(o.do(http.MethodGet, "/api/v1/org", "", admin))
		keep(o.do(http.MethodGet, "/api/v1/session", "", admin))
	})
	t.Run("AC-08/no refusal carries the submitted credential", func(t *testing.T) {
		for _, b := range []string{
			qa034Connect(qa034ID, qa034Secret2, "short"),                      // valid secret, bad token
			qa034Connect("123", qa034Secret2, qa034Token2),                    // bad ID
			qa034Connect(qa034ID, strings.ToUpper(qa034Secret2), qa034Token2), // bad secret
			qa034Connect(qa034ID, qa034Secret2, qa034Token2+" with spaces"),   // bad token
			`{"loginChannelId":"1650000034","loginChannelSecret":"` + qa034Secret2 + `","messagingAccessToken":"` + qa034Token2 + `","x":1}`,
			`{"loginChannelSecret":"` + qa034Secret2 + `"`,
		} {
			resp, body := o.do(http.MethodPut, "/api/v1/settings/line", b, admin)
			keep(resp, body)
			if resp.StatusCode != http.StatusUnprocessableEntity && resp.StatusCode != http.StatusBadRequest {
				t.Errorf("PUT /settings/line %s = %d %s, want a refusal", b, resp.StatusCode, body)
			}
		}
		// A caller without the permission submitting credentials.
		_, staff := o.with("Staff", o.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		keep(o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID2, qa034Secret2, qa034Token2), staff))
		if _, _, ch := qa034Stored(o); ch != qa034ID+":"+qa034Secret+":"+qa034Token {
			t.Errorf("a refusal changed the stored channel to %q", ch)
		}
	})
	t.Run("AC-08/replacing and disconnecting answer no credential", func(t *testing.T) {
		keep(o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID2, qa034Secret2, qa034Token2), admin))
		keep(o.do(http.MethodGet, "/api/v1/settings", "", admin))
		resp, body := o.do(http.MethodDelete, "/api/v1/settings/line", "", admin)
		keep(resp, body)
		if resp.StatusCode != http.StatusNoContent || body != "" {
			t.Errorf("disconnect = %d %q, want 204 with no body", resp.StatusCode, body)
		}
		if s := qa034Get(o, admin); s.Line.Connected || s.Line.LoginChannelID != "" || s.Line.ConnectedAt != "" {
			t.Errorf("after disconnecting = %+v", s)
		}
		if _, _, ch := qa034Stored(o); ch != "" {
			t.Errorf("after disconnecting the database holds %q", ch)
		}
	})
	t.Run("AC-08/responses, audit events and logs carry no credential", func(t *testing.T) {
		for _, b := range bodies {
			qa034NoCredential(t, "a response", b)
		}
		qa034NoCredential(t, "the audit log", qa034AuditText(o))
		for _, r := range logs.snapshot() {
			for _, c := range qa034Credentials {
				if r.mentions(c) {
					t.Errorf("a log record carries the credential %q: %+v", c, r)
				}
			}
		}
	})
	t.Run("AC-08/connecting, replacing and disconnecting record the channel IDs only", func(t *testing.T) {
		con := o.qa033Events("org.line_connected")
		if len(con) != 2 {
			t.Fatalf("org.line_connected = %+v, want 2", con)
		}
		if e := con[0]; e.TargetType != "org" || e.TargetID != o.org.ID || e.Actor == "" || len(e.Before) != 0 ||
			len(e.After) != 1 || e.After["loginChannelId"] != qa034ID {
			t.Errorf("connect = %+v", e)
		}
		if e := con[1]; len(e.Before) != 1 || e.Before["loginChannelId"] != qa034ID || len(e.After) != 1 || e.After["loginChannelId"] != qa034ID2 {
			t.Errorf("replace = %+v", e)
		}
		dis := o.qa033Events("org.line_disconnected")
		if len(dis) != 1 || len(dis[0].Before) != 1 || dis[0].Before["loginChannelId"] != qa034ID2 || len(dis[0].After) != 0 {
			t.Errorf("org.line_disconnected = %+v", dis)
		}
	})
}

// AC-08: the LINE channel is validated in the form LINE gives it, at the
// bounds the migration sets; a refusal keeps the channel already connected
// and records nothing.
func TestAC08LINEChannelValidation(t *testing.T) {
	pool, srv, _ := qa034Server(t, false, false)
	o := newRBACOrg(t, pool, srv)
	admin := qa034Admin(o)
	resp, body := o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID, qa034Secret, qa034Token), admin)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("connect = %d %s", resp.StatusCode, body)
	}
	events := o.auditCount()
	for _, c := range []struct{ name, id, secret, token string }{
		{"a channel ID of 5 digits", "12345", qa034Secret2, qa034Token2},
		{"a channel ID of 21 digits", strings.Repeat("1", 21), qa034Secret2, qa034Token2},
		{"a channel ID with letters", "abc123", qa034Secret2, qa034Token2},
		{"a channel ID with a newline", "1234567\n", qa034Secret2, qa034Token2},
		{"an empty channel ID", "", qa034Secret2, qa034Token2},
		{"a secret of 31 hex", qa034ID2, qa034Secret2[:31], qa034Token2},
		{"a secret of 33 hex", qa034ID2, qa034Secret2 + "a", qa034Token2},
		{"an uppercase secret", qa034ID2, strings.ToUpper(qa034Secret2), qa034Token2},
		{"a secret that is not hex", qa034ID2, "g" + qa034Secret2[1:], qa034Token2},
		{"an empty secret", qa034ID2, "", qa034Token2},
		{"a token of 19", qa034ID2, qa034Secret2, strings.Repeat("a", 19)},
		{"a token of 1001", qa034ID2, qa034Secret2, strings.Repeat("a", 1001)},
		{"a token with a space", qa034ID2, qa034Secret2, "abcdefghij klmnopqrst"},
		{"a token with !", qa034ID2, qa034Secret2, "abcdefghij!klmnopqrst"},
		{"a token with a newline", qa034ID2, qa034Secret2, "abcdefghijklmnopqrst\n"},
		{"an empty token", qa034ID2, qa034Secret2, ""},
	} {
		t.Run("AC-08/"+c.name+" is refused", func(t *testing.T) {
			resp, body := o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(c.id, c.secret, c.token), admin)
			qaWant(t, resp, body, http.StatusUnprocessableEntity, "line_channel_invalid")
		})
	}
	t.Run("AC-08/the refusals kept the channel and recorded nothing", func(t *testing.T) {
		if _, _, ch := qa034Stored(o); ch != qa034ID+":"+qa034Secret+":"+qa034Token {
			t.Errorf("stored = %q", ch)
		}
		if n := o.auditCount(); n != events {
			t.Errorf("%d events recorded by refusals", n-events)
		}
	})
	for _, c := range []struct{ name, id, token string }{
		{"a channel ID of 6 digits and a token of 20", "123456", strings.Repeat("a", 20)},
		{"a channel ID of 20 digits and a token of 1000", strings.Repeat("9", 20), strings.Repeat("Z", 1000)},
		{"a token of + / = . _ -", qa034ID2, "Aa0+/=._-Aa0+/=._-Aa0"},
	} {
		t.Run("AC-08/"+c.name+" is accepted", func(t *testing.T) {
			resp, body := o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(c.id, qa034Secret2, c.token), admin)
			s := qa033Decode[qa034Settings](t, resp, body, http.StatusOK)
			if s.Line.LoginChannelID != c.id {
				t.Errorf("answer = %+v", s)
			}
			if _, _, ch := qa034Stored(o); ch != c.id+":"+qa034Secret2+":"+c.token {
				t.Errorf("stored = %.80q", ch)
			}
		})
	}
}

// AC-08: connecting the same channel again, and disconnecting with nothing
// connected, change nothing and record nothing; a new secret or token for
// the same channel ID is a change.
func TestAC08LINENoOpsAreNotAudited(t *testing.T) {
	pool, srv, _ := qa034Server(t, false, false)
	o := newRBACOrg(t, pool, srv)
	admin := qa034Admin(o)

	t.Run("AC-08/disconnecting with nothing connected answers 204 and records nothing", func(t *testing.T) {
		resp, body := o.do(http.MethodDelete, "/api/v1/settings/line", "", admin)
		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("disconnect = %d %s", resp.StatusCode, body)
		}
		if n := o.auditCount(); n != 0 {
			t.Errorf("%d events", n)
		}
	})
	connect := func(id, secret, token string) qa034Settings {
		t.Helper()
		resp, body := o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(id, secret, token), admin)
		return qa033Decode[qa034Settings](t, resp, body, http.StatusOK)
	}
	first := connect(qa034ID, qa034Secret, qa034Token)
	t.Run("AC-08/connecting the same channel again records nothing", func(t *testing.T) {
		again := connect(qa034ID, qa034Secret, qa034Token)
		if again.Line.ConnectedAt != first.Line.ConnectedAt {
			t.Errorf("connectedAt %s then %s", first.Line.ConnectedAt, again.Line.ConnectedAt)
		}
		if n := len(o.qa033Events("org.line_connected")); n != 1 {
			t.Errorf("org.line_connected = %d events, want 1", n)
		}
	})
	t.Run("AC-08/a new secret for the same channel ID is stored and recorded", func(t *testing.T) {
		connect(qa034ID, qa034Secret2, qa034Token)
		if _, _, ch := qa034Stored(o); ch != qa034ID+":"+qa034Secret2+":"+qa034Token {
			t.Errorf("stored = %q", ch)
		}
		if ev := o.qa033Events("org.line_connected"); len(ev) != 2 {
			t.Errorf("org.line_connected = %+v, want 2", ev)
		}
	})
	t.Run("AC-08/a new token for the same channel ID is stored and recorded", func(t *testing.T) {
		connect(qa034ID, qa034Secret2, qa034Token2)
		if _, _, ch := qa034Stored(o); ch != qa034ID+":"+qa034Secret2+":"+qa034Token2 {
			t.Errorf("stored = %q", ch)
		}
		if ev := o.qa033Events("org.line_connected"); len(ev) != 3 {
			t.Errorf("org.line_connected = %+v, want 3", ev)
		}
	})
	t.Run("AC-08/disconnecting twice records one event", func(t *testing.T) {
		for range 2 {
			if resp, body := o.do(http.MethodDelete, "/api/v1/settings/line", "", admin); resp.StatusCode != http.StatusNoContent {
				t.Errorf("disconnect = %d %s", resp.StatusCode, body)
			}
		}
		if ev := o.qa033Events("org.line_disconnected"); len(ev) != 1 {
			t.Errorf("org.line_disconnected = %+v, want 1", ev)
		}
	})
}

// AC-08: linking LINE starts and finishes through the organisation's own
// channel once it has connected one, and through the server's channel
// (VEIN_LINE_CHANNEL_*) while it has none.
func TestAC08LinkingUsesTheOrganisationsChannelWithTheEnvFallback(t *testing.T) {
	pool, srv, calls := qa034Server(t, true, false)
	o := newRBACOrg(t, pool, srv)
	admin := qa034Admin(o)
	link := func(t *testing.T, n int, want string) {
		t.Helper()
		_, tok := o.with(fmt.Sprintf("Linker %d", n), o.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		channel, state := qa034Start(o, tok)
		if channel != want {
			t.Errorf("consent screen of channel %q, want %q", channel, want)
		}
		user := fmt.Sprintf("U%032x", 0x34000+n)
		if got := qa034Callback(o, tok, url.Values{"code": {"code-for-" + user}, "state": {state}}); got != qa034Linked {
			t.Errorf("callback sends the browser to %q, want %q", got, qa034Linked)
		}
	}
	t.Run("AC-08/with no channel of its own, linking uses the server's channel", func(t *testing.T) {
		link(t, 1, "env")
		made, codes := calls.snapshot()
		if len(made) != 0 {
			t.Errorf("NewLINE made %v with no channel connected", made)
		}
		if want := "env:code-for-" + fmt.Sprintf("U%032x", 0x34000+1); len(codes) != 1 || codes[0] != want {
			t.Errorf("codes exchanged = %v, want [%s]", codes, want)
		}
	})
	if resp, body := o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID, qa034Secret, qa034Token), admin); resp.StatusCode != http.StatusOK {
		t.Fatalf("connect = %d %s", resp.StatusCode, body)
	}
	t.Run("AC-08/once connected, start and callback both use the organisation's channel and secret", func(t *testing.T) {
		link(t, 2, qa034ID)
		made, codes := calls.snapshot()
		if len(made) == 0 {
			t.Fatal("NewLINE was never called")
		}
		for _, m := range made {
			if m != qa034ID+":"+qa034Secret {
				t.Errorf("NewLINE(%s), want %s:%s", m, qa034ID, qa034Secret)
			}
		}
		want := qa034ID + ":code-for-" + fmt.Sprintf("U%032x", 0x34000+2)
		if len(codes) != 2 || codes[1] != want {
			t.Errorf("codes exchanged = %v, want the second %s", codes, want)
		}
	})
	t.Run("AC-08/a replaced channel is used from then on", func(t *testing.T) {
		if resp, body := o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID2, qa034Secret2, qa034Token2), admin); resp.StatusCode != http.StatusOK {
			t.Fatalf("replace = %d %s", resp.StatusCode, body)
		}
		link(t, 3, qa034ID2)
		made, _ := calls.snapshot()
		if last := made[len(made)-1]; last != qa034ID2+":"+qa034Secret2 {
			t.Errorf("NewLINE(%s), want the replacement", last)
		}
	})
	t.Run("AC-08/after disconnecting, linking falls back to the server's channel", func(t *testing.T) {
		if resp, body := o.do(http.MethodDelete, "/api/v1/settings/line", "", admin); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("disconnect = %d %s", resp.StatusCode, body)
		}
		before, _ := calls.snapshot()
		link(t, 4, "env")
		if after, _ := calls.snapshot(); len(after) != len(before) {
			t.Errorf("NewLINE called after disconnecting: %v", after[len(before):])
		}
	})
}

// AC-08: with no server channel, an organisation without its own cannot
// link (503, and the callback fails), and one that has connected can; the
// server's own LoginClient is built from the organisation's channel ID and
// never puts the secret in the consent URL.
func TestAC08LinkingWithoutAServerChannel(t *testing.T) {
	pool, srv, _ := qa034Server(t, false, true)
	o := newRBACOrg(t, pool, srv)
	admin := qa034Admin(o)
	_, tok := o.with("Linker", o.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})

	t.Run("AC-08/no channel anywhere: linking is unavailable", func(t *testing.T) {
		resp, body := o.do(http.MethodPost, "/api/v1/line/link", `{"consent":true}`, tok)
		qaWant(t, resp, body, http.StatusServiceUnavailable, "line_unavailable")
		if got := qa034Callback(o, tok, url.Values{"code": {"x"}, "state": {"y"}}); got != qa034Failed {
			t.Errorf("callback = %q, want %q", got, qa034Failed)
		}
	})
	if resp, body := o.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID, qa034Secret, qa034Token), admin); resp.StatusCode != http.StatusOK {
		t.Fatalf("connect = %d %s", resp.StatusCode, body)
	}
	t.Run("AC-08/the organisation's channel: LINE's consent screen for its channel ID", func(t *testing.T) {
		resp, body := o.do(http.MethodPost, "/api/v1/line/link", `{"consent":true}`, tok)
		b := qa033Decode[struct {
			AuthorizeURL string `json:"authorizeUrl"`
		}](t, resp, body, http.StatusOK)
		u, err := url.Parse(b.AuthorizeURL)
		if err != nil {
			t.Fatal(err)
		}
		if u.Host != "access.line.me" || u.Query().Get("client_id") != qa034ID {
			t.Errorf("authorize URL = %s, want LINE's for channel %s", b.AuthorizeURL, qa034ID)
		}
		qa034NoCredential(t, "the authorize answer", body)
	})
}

// AC-58: one organisation's settings and LINE channel are its own: another
// organisation's Org Admin neither sees nor changes them, and linking at
// another organisation never uses them.
func TestAC58SettingsAndLINEChannelAreTheOrganisationsOwn(t *testing.T) {
	pool, srv, calls := qa034Server(t, true, false)
	a, b := newRBACOrg(t, pool, srv), newRBACOrg(t, pool, srv)
	adminA, adminB := qa034Admin(a), qa034Admin(b)
	if resp, body := a.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID, qa034Secret, qa034Token), adminA); resp.StatusCode != http.StatusOK {
		t.Fatalf("A connects = %d %s", resp.StatusCode, body)
	}
	if resp, body := a.do(http.MethodPut, "/api/v1/settings", `{"tradeCutoffHours":6,"defaultLanguage":"en"}`, adminA); resp.StatusCode != http.StatusOK {
		t.Fatalf("A changes settings = %d %s", resp.StatusCode, body)
	}

	t.Run("AC-58/B sees its own defaults and no channel", func(t *testing.T) {
		s := qa034Get(b, adminB)
		if s.TradeCutoffHours != 24 || s.DefaultLanguage != "th" || s.Line.Connected {
			t.Errorf("B's settings = %+v", s)
		}
		resp, body := b.do(http.MethodGet, "/api/v1/org", "", "")
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"defaultLanguage":"th"`) {
			t.Errorf("B's org = %s", body)
		}
	})
	t.Run("AC-58/linking at B uses the server's channel, never A's", func(t *testing.T) {
		before, _ := calls.snapshot()
		_, tok := b.with("B linker", b.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		if ch, _ := qa034Start(b, tok); ch != "env" {
			t.Errorf("B's consent screen of channel %q, want env", ch)
		}
		if after, _ := calls.snapshot(); len(after) != len(before) {
			t.Errorf("NewLINE called for B: %v", after[len(before):])
		}
	})
	t.Run("AC-58/A's Org Admin session is not one at B", func(t *testing.T) {
		for _, r := range []struct{ method, path, body string }{
			{http.MethodGet, "/api/v1/settings", ""},
			{http.MethodPut, "/api/v1/settings", `{"tradeCutoffHours":1,"defaultLanguage":"en"}`},
			{http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID2, qa034Secret2, qa034Token2)},
			{http.MethodDelete, "/api/v1/settings/line", ""},
		} {
			resp, body := b.do(r.method, r.path, r.body, adminA)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("A's admin %s %s at B = %d %s, want 401", r.method, r.path, resp.StatusCode, body)
			}
		}
	})
	t.Run("AC-58/B connecting, changing and disconnecting leave A's untouched", func(t *testing.T) {
		if resp, body := b.do(http.MethodPut, "/api/v1/settings/line", qa034Connect(qa034ID, qa034Secret2, qa034Token2), adminB); resp.StatusCode != http.StatusOK {
			t.Errorf("B connects the same channel ID = %d %s, want 200", resp.StatusCode, body)
		}
		b.do(http.MethodPut, "/api/v1/settings", `{"tradeCutoffHours":48,"defaultLanguage":"th"}`, adminB)
		if resp, body := b.do(http.MethodDelete, "/api/v1/settings/line", "", adminB); resp.StatusCode != http.StatusNoContent {
			t.Errorf("B disconnects = %d %s", resp.StatusCode, body)
		}
		if cutoff, lang, ch := qa034Stored(a); cutoff != 6 || lang != "en" || ch != qa034ID+":"+qa034Secret+":"+qa034Token {
			t.Errorf("A's stored = %d %s %q", cutoff, lang, ch)
		}
		s := qa034Get(a, adminA)
		if !s.Line.Connected || s.Line.LoginChannelID != qa034ID {
			t.Errorf("A's settings = %+v", s)
		}
		if cutoff, _, ch := qa034Stored(b); cutoff != 48 || ch != "" {
			t.Errorf("B's stored = %d %q", cutoff, ch)
		}
	})
	t.Run("AC-58/each organisation's audit holds only its own events", func(t *testing.T) {
		if n := len(a.qa033Events("org.line_disconnected")); n != 0 {
			t.Errorf("A has %d disconnect events from B", n)
		}
		if n := len(b.qa033Events("org.line_disconnected")); n != 1 {
			t.Errorf("B has %d disconnect events, want 1", n)
		}
		if ev := a.qa033Events("org.settings_changed"); len(ev) != 1 || ev[0].After["tradeCutoffHours"] != "6" {
			t.Errorf("A's settings events = %+v", ev)
		}
	})
}
