package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// idTokenLINE answers as LINE Login does, at an httptest server, with ID
// tokens whose claims a test chooses. The token endpoint turns a code into
// an ID token; the verify endpoint answers its claims: LINE's issuer, the
// channel, the LINE user the code names, an expiry an hour after now, and
// the nonce the call sends, as for a token issued for the request, which
// the code's change, if any, then alters. It does not refuse a nonce
// itself, as LINE would, so that Vein's own checks are what is proven.
type idTokenLINE struct {
	srv *httptest.Server
	now func() time.Time

	mu      sync.Mutex
	changes map[string]func(claims map[string]any) // by code
	tokens  int                                    // calls to the token endpoint
}

const idTokenChannel = "1660000069"

func newIDTokenLINE(t *testing.T, now func() time.Time) *idTokenLINE {
	l := &idTokenLINE{now: now, changes: map[string]func(map[string]any){}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.tokens++
		l.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"token_type": "Bearer", "id_token": "idtoken." + r.PostFormValue("code")})
	})
	mux.HandleFunc("POST /verify", func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimPrefix(r.PostFormValue("id_token"), "idtoken.")
		user, _ := strings.CutPrefix(code, "code-for-")
		claims := map[string]any{"iss": line.Issuer, "aud": idTokenChannel, "sub": user,
			"exp": l.now().Add(time.Hour).Unix(), "iat": l.now().Unix(), "nonce": r.PostFormValue("nonce")}
		l.mu.Lock()
		if change := l.changes[code]; change != nil {
			change(claims)
		}
		l.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(claims)
	})
	l.srv = httptest.NewServer(mux)
	t.Cleanup(l.srv.Close)
	return l
}

// client returns a LINE Login client for the channel, at l's endpoints.
func (l *idTokenLINE) client() *line.LoginClient {
	return &line.LoginClient{ChannelID: idTokenChannel, ChannelSecret: "secret", TokenEndpoint: l.srv.URL + "/token",
		VerifyEndpoint: l.srv.URL + "/verify", HTTP: l.srv.Client(), Now: l.now}
}

// answer makes the ID token LINE issues for code have claims changed by
// change.
func (l *idTokenLINE) answer(code string, change func(claims map[string]any)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.changes[code] = change
}

func (l *idTokenLINE) tokenCalls() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tokens
}

// AC-69: the LINE callback links the person only with an ID token issued
// for their own link request: its nonce the one Vein issued for the
// request, LINE its issuer, the organisation's LOGIN channel its audience,
// and not expired. Any other is refused, nothing is linked, and the request
// cannot be retried with another answer.
func TestAC69TheCallbackLinksOnlyWithAnIDTokenForTheRequest(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	fake := newIDTokenLINE(t, f.clock.Now)
	f = f.withLINE(fake.client())

	t.Run("AC-69/the consent screen is given the request's nonce", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "L0000", "Ann", f.ward.ID))
		b := decodeBody[authorizeBody](t, c.mustDo(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK))
		u, err := url.Parse(b.AuthorizeURL)
		if err != nil {
			t.Fatal(err)
		}
		if state := u.Query().Get("state"); state == "" || u.Query().Get("nonce") != line.Nonce(state) {
			t.Errorf("authorize URL %s, want the nonce issued for its state", b.AuthorizeURL)
		}
	})
	for i, tc := range []struct {
		name   string
		claims func(map[string]any)
	}{
		{"a nonce other than the one issued for the request", func(c map[string]any) { c["nonce"] = line.Nonce("another request's state") }},
		{"no nonce", func(c map[string]any) { delete(c, "nonce") }},
		{"an issuer other than LINE", func(c map[string]any) { c["iss"] = "https://access.line.me.evil.example" }},
		{"an audience other than the organisation's LOGIN channel", func(c map[string]any) { c["aud"] = "1999999999" }},
		{"an expired token", func(c map[string]any) { c["exp"] = f.clock.Now().Add(-time.Second).Unix() }},
	} {
		t.Run("AC-69/"+tc.name+": nothing is linked, and the request cannot be retried", func(t *testing.T) {
			c := f.signedIn(t, f.addPerson(t, fmt.Sprintf("L%04d", i+1), "Bee", f.ward.ID))
			state, _ := startLink(t, c)
			bad, good := "code-for-"+lineUserID(100+i), "code-for-"+lineUserID(200+i)
			fake.answer(bad, tc.claims)
			if got := comeBack(t, c, url.Values{"code": {bad}, "state": {state}}); got != lineFailed {
				t.Errorf("callback sent the browser to %q, want %q", got, lineFailed)
			}
			if linked(t, c) {
				t.Fatal("linked with the refused token")
			}
			calls := fake.tokenCalls()
			if got := comeBack(t, c, url.Values{"code": {good}, "state": {state}}); got != lineFailed {
				t.Errorf("retry sent the browser to %q, want %q", got, lineFailed)
			}
			if linked(t, c) || fake.tokenCalls() != calls {
				t.Errorf("the retry linked %v after %d more calls to LINE; want nothing linked and LINE not asked", linked(t, c), fake.tokenCalls()-calls)
			}
		})
	}
	t.Run("AC-69/a token issued for the request links the person", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "L0099", "Cat", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(300)}, "state": {state}}); got != lineLinked || !linked(t, c) {
			t.Errorf("callback sent the browser to %q, linked %v; want %q and linked", got, linked(t, c), lineLinked)
		}
	})
}

// AC-69: at an organisation that has connected its own LINE channel, the
// audience must be that channel: a token for the server's channel, which
// linking used before, is refused.
func TestAC69AnOrganisationsOwnChannelIsTheAudience(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	fake := newIDTokenLINE(t, s.clock.Now)
	s.srv = newServer(Deps{Pool: s.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: s.clock.Now, LINE: fake.client(),
		NewLINE: func(id, secret string) line.Provider {
			c := fake.client()
			c.ChannelID, c.ChannelSecret = id, secret
			return c
		}}, routes)
	s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", lineConnect, http.StatusOK)

	t.Run("AC-69/a token for the server's channel links nothing", func(t *testing.T) {
		c := s.signedIn(t, s.addPerson(t, "L0001", "Lin", s.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {state}}); got != lineFailed || linked(t, c) {
			t.Errorf("callback sent the browser to %q, linked %v; want %q and nothing linked", got, linked(t, c), lineFailed)
		}
	})
	t.Run("AC-69/a token for the organisation's channel links", func(t *testing.T) {
		c := s.signedIn(t, s.addPerson(t, "L0002", "Mon", s.ward.ID))
		state, _ := startLink(t, c)
		code := "code-for-" + lineUserID(2)
		fake.answer(code, func(claims map[string]any) { claims["aud"] = lineConnect["loginChannelId"] })
		if got := comeBack(t, c, url.Values{"code": {code}, "state": {state}}); got != lineLinked || !linked(t, c) {
			t.Errorf("callback sent the browser to %q, linked %v; want %q and linked", got, linked(t, c), lineLinked)
		}
	})
}
