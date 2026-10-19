package httpapi_test

// QA acceptance tests for VEIN-143 (AC-69 LINE Login checks), black-box
// through the exported server over real HTTP, with the real LINE Login
// client talking to a fake LINE server over real HTTP.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

const (
	qa143ServerChannel = "1650000143"
	qa143Channel1      = "1650001431"
	qa143Channel2      = "1650001432"
)

// qa143Now is the time every LINE Login client of these tests checks an ID
// token's expiry at.
var qa143Now = time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)

// qa143Code is what a code was issued for at LINE's consent screen.
type qa143Code struct{ channel, user, nonce string }

// qa143LINE answers as LINE Login v2.1 would for an ID token issued at its
// consent screen: the verify endpoint answers LINE's issuer, the channel
// the consent screen was for, the user who consented, an expiry an hour
// after qa143Now, and the nonce the consent screen was given. A test may
// change a code's claims. It checks neither the nonce nor the channel the
// verify call sends, as LINE would, so that Vein's own checks are what is
// proven.
type qa143LINE struct {
	srv *httptest.Server

	mu      sync.Mutex
	n       int
	codes   map[string]qa143Code
	changes map[string]func(map[string]any)
	tokens  int      // calls to the token endpoint
	nonces  []string // the nonces verify calls sent
}

func newQA143LINE(t *testing.T) *qa143LINE {
	l := &qa143LINE{codes: map[string]qa143Code{}, changes: map[string]func(map[string]any){}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.tokens++
		_, ok := l.codes[r.PostFormValue("code")]
		l.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"token_type": "Bearer", "id_token": "idtoken." + r.PostFormValue("code")})
	})
	mux.HandleFunc("POST /verify", func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimPrefix(r.PostFormValue("id_token"), "idtoken.")
		l.mu.Lock()
		l.nonces = append(l.nonces, r.PostFormValue("nonce"))
		c, ok := l.codes[code]
		change := l.changes[code]
		l.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_request"}`))
			return
		}
		claims := map[string]any{"iss": "https://access.line.me", "aud": c.channel, "sub": c.user,
			"exp": qa143Now.Add(time.Hour).Unix(), "iat": qa143Now.Unix(), "nonce": c.nonce, "amr": []string{"pwd"}}
		if change != nil {
			change(claims)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(claims)
	})
	l.srv = httptest.NewServer(mux)
	t.Cleanup(l.srv.Close)
	return l
}

func (l *qa143LINE) client(channel string) *line.LoginClient {
	return &line.LoginClient{ChannelID: channel, ChannelSecret: "qa143-secret", AuthorizeEndpoint: l.srv.URL + "/authorize",
		TokenEndpoint: l.srv.URL + "/token", VerifyEndpoint: l.srv.URL + "/verify", HTTP: l.srv.Client(),
		Now: func() time.Time { return qa143Now }}
}

// consent is user consenting at the consent screen authorize names; it
// returns the code LINE sends back. change, if not nil, alters the claims
// of the ID token issued for it.
func (l *qa143LINE) consent(authorize *url.URL, user string, change func(map[string]any)) string {
	q := authorize.Query()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.n++
	code := fmt.Sprintf("qa143code%04d", l.n)
	l.codes[code] = qa143Code{channel: q.Get("client_id"), user: user, nonce: q.Get("nonce")}
	l.changes[code] = change
	return code
}

func (l *qa143LINE) tokenCalls() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tokens
}

func (l *qa143LINE) lastNonce() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.nonces) == 0 {
		return ""
	}
	return l.nonces[len(l.nonces)-1]
}

// qa143Start consents to linking for token at o and returns LINE's consent
// screen.
func qa143Start(o rbacOrg, token string) *url.URL {
	o.t.Helper()
	resp, body := o.do(http.MethodPost, "/api/v1/line/link", `{"consent":true}`, token)
	b := qa033Decode[struct {
		AuthorizeURL string `json:"authorizeUrl"`
	}](o.t, resp, body, http.StatusOK)
	u, err := url.Parse(b.AuthorizeURL)
	if err != nil {
		o.t.Fatal(err)
	}
	return u
}

// qa143Links returns how many links o stores for person personID, and how
// many for LINE user user, whoever they are.
func qa143Links(o rbacOrg, personID, user string) (forPerson, forUser int) {
	o.t.Helper()
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM line_links WHERE person_id = $1", personID).Scan(&forPerson); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM line_links WHERE line_user_id = $1", user).Scan(&forUser)
	})
	return forPerson, forUser
}

// qa143World is a server whose own LINE channel, and every organisation's,
// is at the fake LINE server; org1 has connected qa143Channel1, org2
// qa143Channel2, and org3 none, so it uses the server's.
type qa143World struct {
	line             *qa143LINE
	org1, org2, org3 rbacOrg
}

func newQA143World(t *testing.T) qa143World {
	t.Helper()
	pool := testdb.New(t)
	l := newQA143LINE(t)
	srv := httptest.NewServer(httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher,
		LINE: l.client(qa143ServerChannel), NewLINE: func(id, _ string) line.Provider { return l.client(id) }}))
	t.Cleanup(srv.Close)
	w := qa143World{line: l, org1: newRBACOrg(t, pool, srv.URL), org2: newRBACOrg(t, pool, srv.URL), org3: newRBACOrg(t, pool, srv.URL)}
	for _, c := range []struct {
		o  rbacOrg
		id string
	}{{w.org1, qa143Channel1}, {w.org2, qa143Channel2}} {
		resp, body := c.o.do(http.MethodPut, "/api/v1/settings/line",
			qa034Connect(c.id, "0a1b2c3d4e5f60718293a4b5c6d7e8f9", "eyJhbGciOiJIUzI1NiJ9.qa143"), qa034Admin(c.o))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("connect %s = %d %s", c.id, resp.StatusCode, body)
		}
	}
	return w
}

// AC-69: an ID token links the person only when it carries the nonce Vein
// issued for that link request, LINE is its issuer, the organisation's
// LOGIN channel its audience, and it has not expired. Otherwise nothing is
// linked and the request cannot be retried with another answer.
func TestAC69QALINELoginChecksOverRealHTTP(t *testing.T) {
	w := newQA143World(t)
	o := w.org1
	n := 0
	person := func(t *testing.T) (string, string) {
		n++
		p, tok := o.with(fmt.Sprintf("QA143 %d", n), o.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		return p.ID, tok
	}
	user := func(i int) string { return fmt.Sprintf("U%032x", 0x143000+i) }

	t.Run("AC-69/each link request is given its own nonce, not its state, and the callback checks that one", func(t *testing.T) {
		_, tok := person(t)
		a, b := qa143Start(o, tok), qa143Start(o, tok)
		na, nb := a.Query().Get("nonce"), b.Query().Get("nonce")
		if na == "" || na == nb || na == a.Query().Get("state") || nb == b.Query().Get("state") {
			t.Errorf("nonces %q and %q for states %q and %q; want two different nonces that are not the states",
				na, nb, a.Query().Get("state"), b.Query().Get("state"))
		}
		code := w.line.consent(b, user(0), nil)
		if got := qa034Callback(o, tok, url.Values{"code": {code}, "state": {b.Query().Get("state")}}); got != qa034Linked {
			t.Fatalf("callback = %q, want %q", got, qa034Linked)
		}
		if got := w.line.lastNonce(); got != nb {
			t.Errorf("Vein asked LINE to verify nonce %q, want the request's %q", got, nb)
		}
	})

	t.Run("AC-69/a token valid in every way, expiring a second after now, links the person", func(t *testing.T) {
		id, tok := person(t)
		a := qa143Start(o, tok)
		code := w.line.consent(a, user(1), func(c map[string]any) { c["exp"] = qa143Now.Add(time.Second).Unix() })
		if got := qa034Callback(o, tok, url.Values{"code": {code}, "state": {a.Query().Get("state")}}); got != qa034Linked {
			t.Fatalf("callback = %q, want %q", got, qa034Linked)
		}
		if p, u := qa143Links(o, id, user(1)); p != 1 || u != 1 {
			t.Errorf("links for the person %d, for the LINE user %d; want 1 and 1", p, u)
		}
		t.Run("AC-69/replaying the used link request changes nothing", func(t *testing.T) {
			calls := w.line.tokenCalls()
			again := w.line.consent(a, user(91), nil)
			for _, c := range []string{code, again} {
				if got := qa034Callback(o, tok, url.Values{"code": {c}, "state": {a.Query().Get("state")}}); got != qa034Failed {
					t.Errorf("replay with %s = %q, want %q", c, got, qa034Failed)
				}
			}
			if p, u := qa143Links(o, id, user(91)); p != 1 || u != 0 || w.line.tokenCalls() != calls {
				t.Errorf("after replays: %d links for the person, %d for the new user, %d calls to LINE; want 1, 0, 0",
					p, u, w.line.tokenCalls()-calls)
			}
		})
	})

	t.Run("AC-69/a token issued for another link request links neither person", func(t *testing.T) {
		annID, annTok := person(t)
		beeID, beeTok := person(t)
		ann, bee := qa143Start(o, annTok), qa143Start(o, beeTok)
		// Bee consents at LINE; her code reaches Ann's callback.
		beeCode := w.line.consent(bee, user(2), nil)
		if got := qa034Callback(o, annTok, url.Values{"code": {beeCode}, "state": {ann.Query().Get("state")}}); got != qa034Failed {
			t.Errorf("callback = %q, want %q", got, qa034Failed)
		}
		if p, u := qa143Links(o, annID, user(2)); p != 0 || u != 0 {
			t.Errorf("links for Ann %d, for Bee's LINE user %d; want none", p, u)
		}
		if p, _ := qa143Links(o, beeID, user(2)); p != 0 {
			t.Errorf("Bee linked by Ann's callback")
		}
	})

	cases := []struct {
		name   string
		change func(map[string]any)
	}{
		{"the nonce of another request of the same person", nil}, // set below
		{"no nonce", func(c map[string]any) { delete(c, "nonce") }},
		{"an empty nonce", func(c map[string]any) { c["nonce"] = "" }},
		{"the request's state as the nonce", nil}, // set below
		{"an issuer other than LINE", func(c map[string]any) { c["iss"] = "https://access.line.me.evil.example" }},
		{"LINE's issuer over plain HTTP", func(c map[string]any) { c["iss"] = "http://access.line.me" }},
		{"LINE's issuer with a trailing slash", func(c map[string]any) { c["iss"] = "https://access.line.me/" }},
		{"no issuer", func(c map[string]any) { delete(c, "iss") }},
		{"another organisation's channel as the audience", func(c map[string]any) { c["aud"] = qa143Channel2 }},
		{"the server's channel as the audience at an organisation with its own", func(c map[string]any) { c["aud"] = qa143ServerChannel }},
		{"no audience", func(c map[string]any) { delete(c, "aud") }},
		{"an expiry of exactly now", func(c map[string]any) { c["exp"] = qa143Now.Unix() }},
		{"an expiry a second ago", func(c map[string]any) { c["exp"] = qa143Now.Add(-time.Second).Unix() }},
		{"no expiry", func(c map[string]any) { delete(c, "exp") }},
	}
	for i, tc := range cases {
		t.Run("AC-69/a token with "+tc.name+" links nothing, and the request cannot be retried", func(t *testing.T) {
			id, tok := person(t)
			a := qa143Start(o, tok)
			state := a.Query().Get("state")
			change := tc.change
			switch i {
			case 0:
				other := qa143Start(o, tok).Query().Get("nonce")
				change = func(c map[string]any) { c["nonce"] = other }
			case 3:
				change = func(c map[string]any) { c["nonce"] = state }
			}
			bad := w.line.consent(a, user(100+i), change)
			if got := qa034Callback(o, tok, url.Values{"code": {bad}, "state": {state}}); got != qa034Failed {
				t.Errorf("callback = %q, want %q", got, qa034Failed)
			}
			if p, u := qa143Links(o, id, user(100+i)); p != 0 || u != 0 {
				t.Fatalf("links for the person %d, for the token's LINE user %d; want none", p, u)
			}
			calls := w.line.tokenCalls()
			good := w.line.consent(a, user(200+i), nil)
			if got := qa034Callback(o, tok, url.Values{"code": {good}, "state": {state}}); got != qa034Failed {
				t.Errorf("retry = %q, want %q", got, qa034Failed)
			}
			if p, _ := qa143Links(o, id, user(200+i)); p != 0 || w.line.tokenCalls() != calls {
				t.Errorf("the retry linked %d after %d calls to LINE; want nothing and none", p, w.line.tokenCalls()-calls)
			}
		})
	}

	t.Run("AC-69/at an organisation on the server's channel, a token for another organisation's channel links nothing", func(t *testing.T) {
		o3 := w.org3
		p, tok := o3.with("QA143 server", o3.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		a := qa143Start(o3, tok)
		if a.Query().Get("client_id") != qa143ServerChannel {
			t.Fatalf("consent screen of channel %q, want the server's", a.Query().Get("client_id"))
		}
		bad := w.line.consent(a, user(300), func(c map[string]any) { c["aud"] = qa143Channel1 })
		if got := qa034Callback(o3, tok, url.Values{"code": {bad}, "state": {a.Query().Get("state")}}); got != qa034Failed {
			t.Errorf("callback = %q, want %q", got, qa034Failed)
		}
		if n, _ := qa143Links(o3, p.ID, user(300)); n != 0 {
			t.Error("linked with another organisation's channel")
		}
		b := qa143Start(o3, tok)
		good := w.line.consent(b, user(301), nil)
		if got := qa034Callback(o3, tok, url.Values{"code": {good}, "state": {b.Query().Get("state")}}); got != qa034Linked {
			t.Errorf("a fresh request with a token for the server's channel = %q, want %q", got, qa034Linked)
		}
	})

	t.Run("AC-69/another organisation's own channel links only there", func(t *testing.T) {
		o2 := w.org2
		p, tok := o2.with("QA143 two", o2.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		a := qa143Start(o2, tok)
		bad := w.line.consent(a, user(400), func(c map[string]any) { c["aud"] = qa143Channel1 })
		if got := qa034Callback(o2, tok, url.Values{"code": {bad}, "state": {a.Query().Get("state")}}); got != qa034Failed {
			t.Errorf("token for org1's channel at org2 = %q, want %q", got, qa034Failed)
		}
		b := qa143Start(o2, tok)
		good := w.line.consent(b, user(401), nil)
		if got := qa034Callback(o2, tok, url.Values{"code": {good}, "state": {b.Query().Get("state")}}); got != qa034Linked {
			t.Errorf("token for org2's channel = %q, want %q", got, qa034Linked)
		}
		if n, _ := qa143Links(o2, p.ID, user(401)); n != 1 {
			t.Errorf("%d links, want 1", n)
		}
	})
}

// AC-69: the LINE Login client itself refuses, with ErrExchange, an ID
// token LINE answers for another nonce, issuer, audience, or after its
// expiry, and accepts one right in every way.
func TestAC69QALoginClientChecksEachClaim(t *testing.T) {
	l := newQA143LINE(t)
	c := l.client(qa143Channel1)
	authorize := func(nonce string) *url.URL {
		u, err := url.Parse(c.AuthorizeURL("st4te", nonce, "https://a.vein.qa/api/v1/line/callback"))
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	nonce := line.Nonce("qa143-state-of-this-request-0000000000000000")
	t.Run("AC-69/the consent screen carries the nonce", func(t *testing.T) {
		if got := authorize(nonce).Query().Get("nonce"); got != nonce {
			t.Errorf("nonce = %q, want %q", got, nonce)
		}
	})
	t.Run("AC-69/a token right in every way gives the user ID", func(t *testing.T) {
		code := l.consent(authorize(nonce), "U00000000000000000000000000143000", nil)
		got, err := c.UserID(context.Background(), code, "https://a.vein.qa/api/v1/line/callback", nonce)
		if err != nil || got != "U00000000000000000000000000143000" {
			t.Errorf("UserID = %q, %v", got, err)
		}
	})
	for _, tc := range []struct {
		name   string
		change func(map[string]any)
	}{
		{"wrong nonce", func(m map[string]any) { m["nonce"] = line.Nonce("another") }},
		{"nonce differing in case", func(m map[string]any) { m["nonce"] = strings.ToUpper(nonce) }},
		{"missing nonce", func(m map[string]any) { delete(m, "nonce") }},
		{"wrong issuer", func(m map[string]any) { m["iss"] = "https://accounts.google.com" }},
		{"wrong audience", func(m map[string]any) { m["aud"] = qa143Channel2 }},
		{"audience as a list", func(m map[string]any) { m["aud"] = []string{qa143Channel2, qa143Channel1} }},
		{"expired", func(m map[string]any) { m["exp"] = qa143Now.Add(-time.Hour).Unix() }},
		{"expiring exactly now", func(m map[string]any) { m["exp"] = qa143Now.Unix() }},
	} {
		t.Run("AC-69/"+tc.name+" is refused", func(t *testing.T) {
			code := l.consent(authorize(nonce), "U00000000000000000000000000143001", tc.change)
			got, err := c.UserID(context.Background(), code, "https://a.vein.qa/api/v1/line/callback", nonce)
			if got != "" || !errors.Is(err, line.ErrExchange) {
				t.Errorf("UserID = %q, %v; want no user and ErrExchange", got, err)
			}
		})
	}
}
