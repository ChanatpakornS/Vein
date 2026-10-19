package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-08: an Org Admin sets the trade cutoff and the default language; the
// organisation's public face carries the language the app starts in.
func TestAC08AnOrgAdminChangesTheSettings(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	got := decodeBody[settingsBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/settings", nil, http.StatusOK))
	if got.TradeCutoffHours != 24 || got.DefaultLanguage != "th" || got.Line.Connected {
		t.Errorf("defaults = %+v, want 24 hours, th, LINE not connected", got)
	}
	got = decodeBody[settingsBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/settings",
		map[string]any{"tradeCutoffHours": 12, "defaultLanguage": "en"}, http.StatusOK))
	if got.TradeCutoffHours != 12 || got.DefaultLanguage != "en" {
		t.Errorf("after the change = %+v", got)
	}
	if o := decodeBody[orgBody](t, s.client(t).mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK)); o.DefaultLanguage != "en" {
		t.Errorf("org = %+v, want the default language en", o)
	}
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 0, "defaultLanguage": "th"}),
		http.StatusUnprocessableEntity, "cutoff_invalid")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 24, "defaultLanguage": "fr"}),
		http.StatusUnprocessableEntity, "language_invalid")
	// An approver of a unit does not manage the organisation's settings.
	expectError(t, s.approver.do(http.MethodGet, "/api/v1/settings", nil), http.StatusForbidden, "forbidden")
	if ev := s.events(t, "org.settings_changed"); len(ev) != 1 || ev[0].Before["tradeCutoffHours"] != "24" ||
		ev[0].After["tradeCutoffHours"] != "12" || ev[0].After["defaultLanguage"] != "en" {
		t.Errorf("org.settings_changed = %+v", ev)
	}
}

// channelLINE is fakeLINE for one channel: its consent screen names the
// channel, as LINE's does with client_id.
type channelLINE struct {
	fakeLINE
	channelID string
}

func (c channelLINE) AuthorizeURL(state, nonce, redirectURI string) string {
	return fakeLINE{}.AuthorizeURL(state, nonce, redirectURI) + "&" + url.Values{"client_id": {c.channelID}}.Encode()
}

var lineConnect = map[string]string{"loginChannelId": "1650000000", "loginChannelSecret": "0123456789abcdef0123456789abcdef",
	"messagingAccessToken": "eyJhbGciOiJIUzI1NiJ9.secret-token"}

// AC-08: an Org Admin connects the organisation's LINE Official Account;
// linking then goes through its own LINE Login channel, and the secret and
// token are never answered or audited.
func TestAC08LinkingUsesTheOrganisationsLINEChannel(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	var mu sync.Mutex
	var made []string
	s.srv = newServer(Deps{Pool: s.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: s.clock.Now,
		NewLINE: func(id, secret string) line.Provider {
			mu.Lock()
			defer mu.Unlock()
			made = append(made, id+":"+secret)
			return channelLINE{channelID: id}
		}}, routes)
	staff := s.signedIn(t, s.addPerson(t, "L0001", "Lin", s.ward.ID))
	expectError(t, staff.do(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}),
		http.StatusServiceUnavailable, "line_unavailable")

	b := s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", lineConnect, http.StatusOK)
	if strings.Contains(string(b), lineConnect["loginChannelSecret"]) || strings.Contains(string(b), "secret-token") {
		t.Errorf("the answer carries a credential: %s", b)
	}
	if got := decodeBody[settingsBody](t, b); !got.Line.Connected || got.Line.LoginChannelID != "1650000000" || got.Line.ConnectedAt == nil {
		t.Errorf("settings = %+v, want LINE connected with channel 1650000000", got)
	}
	u := decodeBody[authorizeBody](t, staff.mustDo(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK))
	if !strings.Contains(u.AuthorizeURL, "client_id=1650000000") {
		t.Errorf("authorize URL = %s, want the organisation's channel", u.AuthorizeURL)
	}
	if len(made) == 0 || made[0] != "1650000000:0123456789abcdef0123456789abcdef" {
		t.Errorf("LINE Login made for %v, want the organisation's channel and secret", made)
	}
	ev := s.events(t, "org.line_connected")
	if len(ev) != 1 || ev[0].After["loginChannelId"] != "1650000000" || len(ev[0].After) != 1 {
		t.Errorf("org.line_connected = %+v, want the channel ID only", ev)
	}
	s.admin.mustDo(http.MethodDelete, "/api/v1/settings/line", nil, http.StatusNoContent)
	expectError(t, staff.do(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}),
		http.StatusServiceUnavailable, "line_unavailable")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "x",
		"loginChannelSecret": "y", "messagingAccessToken": "z"}), http.StatusUnprocessableEntity, "line_channel_invalid")
	if ev := s.events(t, "org.line_disconnected"); len(ev) != 1 {
		t.Errorf("org.line_disconnected = %+v", ev)
	}
}

// AC-08: connecting the same channel again changes nothing and records no
// event; replacing it records the channel ID it replaced, never a secret.
func TestAC08ReconnectingLINEAuditsOnlyAChange(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	first := decodeBody[settingsBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", lineConnect, http.StatusOK))
	s.clock.advance(time.Hour)
	again := decodeBody[settingsBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", lineConnect, http.StatusOK))
	if first.Line.ConnectedAt == nil || again.Line.ConnectedAt == nil || !again.Line.ConnectedAt.Equal(*first.Line.ConnectedAt) {
		t.Errorf("connected at %v, then %v; want the first connection kept", first.Line.ConnectedAt, again.Line.ConnectedAt)
	}
	if ev := s.events(t, "org.line_connected"); len(ev) != 1 {
		t.Errorf("org.line_connected after the same channel twice = %+v, want one event", ev)
	}
	replacement := map[string]string{"loginChannelId": "1650000001", "loginChannelSecret": "fedcba9876543210fedcba9876543210",
		"messagingAccessToken": "eyJhbGciOiJIUzI1NiJ9.other-token"}
	s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", replacement, http.StatusOK)
	ev := s.events(t, "org.line_connected")
	if len(ev) != 2 || ev[1].Before["loginChannelId"] != "1650000000" || len(ev[1].Before) != 1 ||
		ev[1].After["loginChannelId"] != "1650000001" || len(ev[1].After) != 1 {
		t.Errorf("org.line_connected = %+v, want the replacement with the channel IDs only", ev)
	}
}

// AC-08: setting the settings they already have records no event.
func TestAC08UnchangedSettingsAreNotAudited(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	s.admin.mustDo(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 24, "defaultLanguage": "th"}, http.StatusOK)
	if ev := s.events(t, "org.settings_changed"); len(ev) != 0 {
		t.Errorf("org.settings_changed for no change = %+v", ev)
	}
}
