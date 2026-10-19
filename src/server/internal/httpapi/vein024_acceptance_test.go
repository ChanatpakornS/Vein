package httpapi_test

// QA acceptance tests for VEIN-024 (AC-09 LINE linking, AC-50 its audit),
// black-box through the exported server over real HTTP, with the real LINE
// Login client talking to a fake LINE server over real HTTP.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

const (
	qaChannelID     = "1650000024"
	qaChannelSecret = "qa-channel-secret-024"
)

// qaLINEUser returns a LINE user ID made from n.
func qaLINEUser(n int) string { return fmt.Sprintf("U%032x", n) }

// fakeLINEServer answers as LINE Login v2.1: its consent screen redirects
// to redirect_uri with a code for the LINE user named in the X-QA-Line-User
// header (or error=access_denied when it is "decline"); the token endpoint
// takes each code once, for the channel and redirect URI it was issued
// for; the verify endpoint answers the ID token's subject and audience.
type fakeLINEServer struct {
	t   *testing.T
	srv *httptest.Server

	mu         sync.Mutex
	n          int
	codes      map[string]fakeCode // code → what it was issued for
	tokens     map[string]fakeCode // ID token → the code's user and nonce
	tokenCalls int
	refuse     bool // the token endpoint refuses every code
}

type fakeCode struct{ user, redirectURI, nonce string }

func newFakeLINEServer(t *testing.T) *fakeLINEServer {
	f := &fakeLINEServer{t: t, codes: map[string]fakeCode{}, tokens: map[string]fakeCode{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("response_type") != "code" || q.Get("client_id") != qaChannelID || q.Get("scope") != "openid" || q.Get("state") == "" {
			http.Error(w, "bad authorize request", http.StatusBadRequest)
			return
		}
		back, err := url.Parse(q.Get("redirect_uri"))
		if err != nil || back.Host == "" {
			http.Error(w, "bad redirect_uri", http.StatusBadRequest)
			return
		}
		bq := url.Values{"state": {q.Get("state")}}
		if user := r.Header.Get("X-QA-Line-User"); user == "decline" {
			bq.Set("error", "access_denied")
		} else {
			f.mu.Lock()
			f.n++
			code := fmt.Sprintf("code%04d", f.n)
			f.codes[code] = fakeCode{user: user, redirectURI: q.Get("redirect_uri"), nonce: q.Get("nonce")}
			f.mu.Unlock()
			bq.Set("code", code)
		}
		back.RawQuery = bq.Encode()
		http.Redirect(w, r, back.String(), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.tokenCalls++
		c, ok := f.codes[r.PostFormValue("code")]
		delete(f.codes, r.PostFormValue("code"))
		if f.refuse || !ok || r.PostFormValue("grant_type") != "authorization_code" || r.PostFormValue("client_id") != qaChannelID ||
			r.PostFormValue("client_secret") != qaChannelSecret || r.PostFormValue("redirect_uri") != c.redirectURI {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		f.n++
		tok := fmt.Sprintf("idtoken%04d", f.n)
		f.tokens[tok] = c
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 2592000, "scope": "openid", "id_token": tok})
	})
	mux.HandleFunc("POST /verify", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		tok, ok := f.tokens[r.PostFormValue("id_token")]
		f.mu.Unlock()
		if !ok || r.PostFormValue("client_id") != qaChannelID {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_request"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"iss": "https://access.line.me", "sub": tok.user, "aud": qaChannelID,
			"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": tok.nonce})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeLINEServer) client() *line.LoginClient {
	return &line.LoginClient{ChannelID: qaChannelID, ChannelSecret: qaChannelSecret,
		AuthorizeEndpoint: f.srv.URL + "/authorize", TokenEndpoint: f.srv.URL + "/token", VerifyEndpoint: f.srv.URL + "/verify"}
}

func (f *fakeLINEServer) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCalls
}

// qaClock is a settable time source.
type qaClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *qaClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *qaClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// noFollow is an HTTP client that returns redirects instead of following
// them, as the tests need to see where each one points.
var noFollow = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// lineWorld is a server over real HTTP whose LINE Login channel is the fake
// LINE server, and a clock the test moves.
type lineWorld struct {
	t     *testing.T
	pool  *db.AppPool
	url   string
	clock *qaClock
	line  *fakeLINEServer
	n     *int
}

var qaT0 = time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)

func newLineWorld(t *testing.T, pool *db.AppPool, withLINE bool) lineWorld {
	t.Helper()
	w := lineWorld{t: t, pool: pool, clock: &qaClock{now: qaT0}, line: newFakeLINEServer(t), n: new(int)}
	d := httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher, Now: w.clock.Now}
	if withLINE {
		d.LINE = w.line.client()
	}
	srv := httptest.NewServer(httpapi.NewServer(d))
	t.Cleanup(srv.Close)
	w.url = srv.URL
	return w
}

// person commits a person of o.
func (w lineWorld) person(o qaOrg, name string) people.Person {
	w.t.Helper()
	*w.n++
	var p people.Person
	testdb.InOrg(w.t, w.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Create(context.Background(), tx, people.NewPerson{
			StaffID: fmt.Sprintf("L%04d", *w.n), Name: name, TrackID: o.track.ID, RankID: o.track.Ranks[0].ID, HomeUnitID: o.unit.ID,
		})
		return err
	})
	return p
}

// firstSignIn signs p in with a fresh one-time code and returns the token;
// the person has not set a password yet.
func (w lineWorld) firstSignIn(o qaOrg, p people.Person) string {
	w.t.Helper()
	var code string
	testdb.InOrg(w.t, w.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(context.Background(), tx, qaHasher, p.ID, w.clock.Now())
		return err
	})
	resp, body := qaDo(w.t, w.url, http.MethodPost, o.host, "/api/v1/session/code", `{"staffId":"`+p.StaffID+`","code":"`+code+`"}`, "")
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("code sign-in = %d %s", resp.StatusCode, body)
	}
	return qaToken(w.t, resp)
}

// signedIn signs p in for the first time and sets a password.
func (w lineWorld) signedIn(o qaOrg, p people.Person) string {
	w.t.Helper()
	tok := w.firstSignIn(o, p)
	if resp, body := qaDo(w.t, w.url, http.MethodPut, o.host, "/api/v1/session/password", `{"password":"correct horse 1"}`, tok); resp.StatusCode != http.StatusOK {
		w.t.Fatalf("set password = %d %s", resp.StatusCode, body)
	}
	return tok
}

// passwordSignIn opens another session for p with their password.
func (w lineWorld) passwordSignIn(o qaOrg, p people.Person) string {
	w.t.Helper()
	resp, body := qaDo(w.t, w.url, http.MethodPost, o.host, "/api/v1/session", `{"staffId":"`+p.StaffID+`","password":"correct horse 1"}`, "")
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("password sign-in = %d %s", resp.StatusCode, body)
	}
	return qaToken(w.t, resp)
}

// start consents to linking and returns LINE's consent screen.
func (w lineWorld) start(host, tok string) *url.URL {
	w.t.Helper()
	resp, body := qaDo(w.t, w.url, http.MethodPost, host, "/api/v1/line/link", `{"consent":true}`, tok)
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("POST /line/link = %d %s, want 200", resp.StatusCode, body)
	}
	var b struct {
		AuthorizeURL string `json:"authorizeUrl"`
	}
	if err := json.Unmarshal([]byte(body), &b); err != nil {
		w.t.Fatal(err)
	}
	u, err := url.Parse(b.AuthorizeURL)
	if err != nil {
		w.t.Fatal(err)
	}
	return u
}

// atLINE has the browser visit LINE's consent screen as LINE user user
// ("decline" declines), and returns where LINE sends it back.
func (w lineWorld) atLINE(authorize *url.URL, user string) *url.URL {
	w.t.Helper()
	req, err := http.NewRequest(http.MethodGet, authorize.String(), nil)
	if err != nil {
		w.t.Fatal(err)
	}
	req.Header.Set("X-QA-Line-User", user)
	resp, err := noFollow.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		w.t.Fatalf("fake LINE consent screen = %d", resp.StatusCode)
	}
	back, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		w.t.Fatal(err)
	}
	return back
}

// comeBack follows LINE's redirect to Vein with session tok, and returns
// the status and where Vein sends the browser.
func (w lineWorld) comeBack(back *url.URL, tok string) (int, string, error) {
	req, err := http.NewRequest(http.MethodGet, w.url+back.Path+"?"+back.RawQuery, nil)
	if err != nil {
		return 0, "", err
	}
	req.Host = back.Host
	if tok != "" {
		req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: tok})
	}
	resp, err := noFollow.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), nil
}

// mustComeBack is comeBack that expects 303 and returns the location.
func (w lineWorld) mustComeBack(back *url.URL, tok string) string {
	w.t.Helper()
	status, loc, err := w.comeBack(back, tok)
	if err != nil {
		w.t.Fatal(err)
	}
	if status != http.StatusSeeOther {
		w.t.Fatalf("callback = %d, want 303", status)
	}
	return loc
}

// lineLinked returns the session's lineLinked.
func (w lineWorld) lineLinked(host, tok string) bool {
	w.t.Helper()
	resp, body := qaDo(w.t, w.url, http.MethodGet, host, "/api/v1/session", "", tok)
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("GET /session = %d %s", resp.StatusCode, body)
	}
	var s struct {
		LineLinked *bool `json:"lineLinked"`
	}
	if err := json.Unmarshal([]byte(body), &s); err != nil || s.LineLinked == nil {
		w.t.Fatalf("session %s has no lineLinked (%v)", body, err)
	}
	return *s.LineLinked
}

// link returns person personID's stored link in o.
func (w lineWorld) link(o qaOrg, personID string) (user string, consented, linked time.Time, ok bool) {
	w.t.Helper()
	testdb.InOrg(w.t, w.pool, o.org.ID, func(tx pgx.Tx) error {
		err := tx.QueryRow(context.Background(), "SELECT line_user_id, consented_at, linked_at FROM line_links WHERE person_id = $1",
			personID).Scan(&user, &consented, &linked)
		if err == pgx.ErrNoRows {
			return nil
		}
		ok = err == nil
		return err
	})
	return user, consented, linked, ok
}

// count runs a count query in o.
func (w lineWorld) count(o qaOrg, q string, args ...any) int {
	w.t.Helper()
	var n int
	testdb.InOrg(w.t, w.pool, o.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), q, args...).Scan(&n)
	})
	return n
}

const (
	toLinked    = "/link-line?result=linked"
	toCancelled = "/link-line?result=cancelled"
	toTaken     = "/link-line?result=taken"
	toFailed    = "/link-line?result=failed"
)

// AC-09: after setting a password a person is asked to link LINE; linking
// needs explicit consent, is bound to the session that consented, works
// once, within ten minutes, and can be skipped.
func TestAC09LINELinkingOverRealHTTPWithAFakeLINEServer(t *testing.T) {
	pool := testdb.New(t)
	w := newLineWorld(t, pool, true)
	o := newQAOrg(t, pool)

	t.Run("AC-09/a person who has not set a password cannot start linking", func(t *testing.T) {
		tok := w.firstSignIn(o, w.person(o, "Ann"))
		resp, body := qaDo(t, w.url, http.MethodPost, o.host, "/api/v1/line/link", `{"consent":true}`, tok)
		qaWant(t, resp, body, http.StatusForbidden, "password_required")
	})

	t.Run("AC-09/after the password, the session asks to link, and the person can skip it", func(t *testing.T) {
		p := w.person(o, "Bea")
		tok := w.signedIn(o, p)
		if w.lineLinked(o.host, tok) {
			t.Fatal("lineLinked = true for a new person")
		}
		// Skipping: nothing else the person may do needs LINE.
		testdb.InOrg(t, pool, o.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Assign(context.Background(), tx, p.ID, o.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
			return err
		})
		if resp, body := qaDo(t, w.url, http.MethodGet, o.host, "/api/v1/roles", "", tok); resp.StatusCode != http.StatusOK {
			t.Errorf("GET /roles without LINE = %d %s, want 200", resp.StatusCode, body)
		}
		// Starting and walking away also leaves the person usable and unlinked.
		w.start(o.host, tok)
		w.clock.advance(time.Hour)
		if w.lineLinked(o.host, tok) {
			t.Error("lineLinked = true after walking away from LINE")
		}
		w.clock.advance(-time.Hour)
	})

	t.Run("AC-09/without explicit consent nothing starts and nothing is stored", func(t *testing.T) {
		p := w.person(o, "Cid")
		tok := w.signedIn(o, p)
		for _, body := range []string{`{"consent":false}`, `{}`, `{"consent":null}`} {
			resp, got := qaDo(t, w.url, http.MethodPost, o.host, "/api/v1/line/link", body, tok)
			qaWant(t, resp, got, http.StatusUnprocessableEntity, "consent_required")
		}
		for _, body := range []string{`{"consent":"true"}`, `{"consent":1}`, `{"consent":"yes"}`} {
			if resp, got := qaDo(t, w.url, http.MethodPost, o.host, "/api/v1/line/link", body, tok); resp.StatusCode == http.StatusOK {
				t.Errorf("POST /line/link %s = 200 %s, want a refusal", body, got)
			}
		}
		if n := w.count(o, "SELECT count(*) FROM line_link_requests WHERE person_id = $1", p.ID); n != 0 {
			t.Errorf("%d link requests stored without consent, want 0", n)
		}
	})

	t.Run("AC-09/consent is stored with its time for this session, the state only as a hash, and LINE asked for openid only", func(t *testing.T) {
		p := w.person(o, "Dov")
		tok := w.signedIn(o, p)
		a1, a2 := w.start(o.host, tok), w.start(o.host, tok)
		q := a1.Query()
		if a1.Scheme+"://"+a1.Host+a1.Path != w.line.srv.URL+"/authorize" || q.Get("client_id") != qaChannelID || q.Get("scope") != "openid" ||
			q.Get("response_type") != "code" || q.Get("redirect_uri") != "http://"+o.host+"/api/v1/line/callback" {
			t.Errorf("authorize URL = %s", a1)
		}
		if strings.Contains(a1.String(), qaChannelSecret) {
			t.Error("the authorize URL carries the channel secret")
		}
		s1, s2 := q.Get("state"), a2.Query().Get("state")
		if len(s1) < 43 || s1 == s2 {
			t.Errorf("states %q and %q: want two different states of 32 random bytes", s1, s2)
		}
		sum := sha256.Sum256([]byte(s2))
		tokSum := sha256.Sum256([]byte(tok))
		n := w.count(o, `SELECT count(*) FROM line_link_requests r JOIN sessions s ON s.org_id = r.org_id AND s.id = r.session_id
			WHERE r.state_hash = $1 AND r.person_id = $2 AND s.token_hash = $3 AND r.consented_at = $4 AND r.expires_at = $5`,
			sum[:], p.ID, tokSum[:], qaT0, qaT0.Add(10*time.Minute))
		if n != 1 {
			t.Errorf("no request for the second start's state hash, this session, consented at %v, expiring ten minutes later", qaT0)
		}
		firstSum := sha256.Sum256([]byte(s1))
		if n := w.count(o, "SELECT count(*) FROM line_link_requests WHERE state_hash = $1", firstSum[:]); n != 0 {
			t.Errorf("%d requests left for the first start's state, want 0: only the latest state is live", n)
		}
		if n := w.count(o, "SELECT count(*) FROM line_link_requests WHERE position(convert_to($1, 'UTF8') IN state_hash) > 0", s1); n != 0 {
			t.Error("the state is stored in clear")
		}
	})

	t.Run("AC-09/consent, LINE, and back within 9:59 links the person with the consent time", func(t *testing.T) {
		p := w.person(o, "Eli")
		tok := w.signedIn(o, p)
		consentAt := w.clock.Now()
		back := w.atLINE(w.start(o.host, tok), qaLINEUser(0xe1))
		w.clock.advance(10*time.Minute - time.Second)
		defer w.clock.advance(-(10*time.Minute - time.Second))
		if got := w.mustComeBack(back, tok); got != toLinked {
			t.Fatalf("callback → %q, want %q", got, toLinked)
		}
		if !w.lineLinked(o.host, tok) {
			t.Error("lineLinked = false after linking")
		}
		user, consented, linkedAt, ok := w.link(o, p.ID)
		if !ok || user != qaLINEUser(0xe1) || !consented.Equal(consentAt) || !linkedAt.Equal(w.clock.Now()) {
			t.Errorf("link = %v %s consented %v linked %v; want %s consented %v linked %v", ok, user, consented, linkedAt, qaLINEUser(0xe1), consentAt, w.clock.Now())
		}
		t.Run("AC-09/replaying the same return links nothing more", func(t *testing.T) {
			calls := w.line.calls()
			if got := w.mustComeBack(back, tok); got != toFailed {
				t.Errorf("replay → %q, want %q", got, toFailed)
			}
			if w.line.calls() != calls {
				t.Error("a replayed state reached LINE's token endpoint")
			}
		})
	})

	t.Run("AC-09/at exactly ten minutes the state has expired and LINE is not asked", func(t *testing.T) {
		p := w.person(o, "Fen")
		tok := w.signedIn(o, p)
		back := w.atLINE(w.start(o.host, tok), qaLINEUser(0xf1))
		w.clock.advance(10 * time.Minute)
		defer w.clock.advance(-10 * time.Minute)
		calls := w.line.calls()
		if got := w.mustComeBack(back, tok); got != toFailed {
			t.Errorf("callback at +10:00 → %q, want %q", got, toFailed)
		}
		if w.line.calls() != calls {
			t.Error("an expired state reached LINE's token endpoint")
		}
		if _, _, _, ok := w.link(o, p.ID); ok {
			t.Error("linked with an expired state")
		}
	})

	t.Run("AC-09/a forged state links nothing", func(t *testing.T) {
		p := w.person(o, "Gil")
		tok := w.signedIn(o, p)
		back := w.atLINE(w.start(o.host, tok), qaLINEUser(0x91))
		q := back.Query()
		for _, st := range []string{strings.Repeat("A", 43), q.Get("state") + "x", "", strings.ToUpper(q.Get("state"))} {
			forged := *back
			fq := url.Values{"code": {q.Get("code")}, "state": {st}}
			forged.RawQuery = fq.Encode()
			if got := w.mustComeBack(&forged, tok); got != toFailed {
				t.Errorf("state %q → %q, want %q", st, got, toFailed)
			}
		}
		if _, _, _, ok := w.link(o, p.ID); ok {
			t.Error("linked with a forged state")
		}
	})

	t.Run("AC-09/another session of the same person cannot use the state; the one that consented can", func(t *testing.T) {
		p := w.person(o, "Hux")
		tok1 := w.signedIn(o, p)
		back := w.atLINE(w.start(o.host, tok1), qaLINEUser(0x81))
		tok2 := w.passwordSignIn(o, p)
		if got := w.mustComeBack(back, tok2); got != toFailed {
			t.Errorf("other session → %q, want %q", got, toFailed)
		}
		if _, _, _, ok := w.link(o, p.ID); ok {
			t.Fatal("linked from another session")
		}
		if got := w.mustComeBack(back, tok1); got != toLinked {
			t.Errorf("consenting session → %q, want %q", got, toLinked)
		}
	})

	t.Run("AC-09/the callback without a session links nothing", func(t *testing.T) {
		p := w.person(o, "Ivy")
		tok := w.signedIn(o, p)
		back := w.atLINE(w.start(o.host, tok), qaLINEUser(0x71))
		status, loc, err := w.comeBack(back, "")
		if err != nil || status != http.StatusSeeOther || loc != toFailed {
			t.Errorf("callback without a session = %d to %q, %v; want 303 to %q", status, loc, err, toFailed)
		}
		if _, _, _, ok := w.link(o, p.ID); ok {
			t.Error("linked without a session")
		}
	})

	t.Run("AC-09/signing out ends the request", func(t *testing.T) {
		p := w.person(o, "Jun")
		tok := w.signedIn(o, p)
		back := w.atLINE(w.start(o.host, tok), qaLINEUser(0x61))
		if resp, body := qaDo(t, w.url, http.MethodDelete, o.host, "/api/v1/session", "", tok); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("sign out = %d %s", resp.StatusCode, body)
		}
		if n := w.count(o, "SELECT count(*) FROM line_link_requests WHERE person_id = $1", p.ID); n != 0 {
			t.Errorf("%d requests outlive the session", n)
		}
		tok2 := w.passwordSignIn(o, p)
		if got := w.mustComeBack(back, tok2); got != toFailed {
			t.Errorf("old state after signing in again → %q, want %q", got, toFailed)
		}
	})

	t.Run("AC-09/declining at LINE links nothing and uses up the state", func(t *testing.T) {
		p := w.person(o, "Kai")
		tok := w.signedIn(o, p)
		a := w.start(o.host, tok)
		if got := w.mustComeBack(w.atLINE(a, "decline"), tok); got != toCancelled {
			t.Errorf("declined → %q, want %q", got, toCancelled)
		}
		if got := w.mustComeBack(w.atLINE(a, qaLINEUser(0x51)), tok); got != toFailed {
			t.Errorf("same state after declining → %q, want %q", got, toFailed)
		}
		if w.lineLinked(o.host, tok) {
			t.Error("linked after declining")
		}
	})

	t.Run("AC-09/a code LINE refuses links nothing", func(t *testing.T) {
		p := w.person(o, "Lux")
		tok := w.signedIn(o, p)
		back := w.atLINE(w.start(o.host, tok), qaLINEUser(0x41))
		w.line.mu.Lock()
		w.line.refuse = true
		w.line.mu.Unlock()
		defer func() { w.line.mu.Lock(); w.line.refuse = false; w.line.mu.Unlock() }()
		if got := w.mustComeBack(back, tok); got != toFailed {
			t.Errorf("refused code → %q, want %q", got, toFailed)
		}
		if w.lineLinked(o.host, tok) {
			t.Error("linked with a refused code")
		}
	})

	t.Run("AC-09/two people linking the same LINE account at once: one is linked, the other is told it is taken", func(t *testing.T) {
		const shared = 0x5a
		p1, p2 := w.person(o, "Mo"), w.person(o, "Ned")
		t1, t2 := w.signedIn(o, p1), w.signedIn(o, p2)
		b1, b2 := w.atLINE(w.start(o.host, t1), qaLINEUser(shared)), w.atLINE(w.start(o.host, t2), qaLINEUser(shared))
		var wg sync.WaitGroup
		locs := make([]string, 2)
		errs := make([]error, 2)
		for i, c := range []struct {
			back *url.URL
			tok  string
		}{{b1, t1}, {b2, t2}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var status int
				status, locs[i], errs[i] = w.comeBack(c.back, c.tok)
				if errs[i] == nil && status != http.StatusSeeOther {
					errs[i] = fmt.Errorf("status %d", status)
				}
			}()
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		if !(locs[0] == toLinked && locs[1] == toTaken) && !(locs[0] == toTaken && locs[1] == toLinked) {
			t.Errorf("callbacks → %q, want one linked and one taken", locs)
		}
		if n := w.count(o, "SELECT count(*) FROM line_links WHERE line_user_id = $1", qaLINEUser(shared)); n != 1 {
			t.Errorf("%d people linked to one LINE account, want 1", n)
		}
	})

	t.Run("AC-09/relinking another account replaces the link and frees the old one", func(t *testing.T) {
		p1, p2 := w.person(o, "Oda"), w.person(o, "Pia")
		t1, t2 := w.signedIn(o, p1), w.signedIn(o, p2)
		w.mustComeBack(w.atLINE(w.start(o.host, t1), qaLINEUser(0x31)), t1)
		if got := w.mustComeBack(w.atLINE(w.start(o.host, t1), qaLINEUser(0x32)), t1); got != toLinked {
			t.Fatalf("relink → %q, want %q", got, toLinked)
		}
		if user, _, _, _ := w.link(o, p1.ID); user != qaLINEUser(0x32) {
			t.Errorf("link = %s, want %s", user, qaLINEUser(0x32))
		}
		if got := w.mustComeBack(w.atLINE(w.start(o.host, t2), qaLINEUser(0x31)), t2); got != toLinked {
			t.Errorf("old account for another person → %q, want %q", got, toLinked)
		}
	})

	t.Run("AC-09/unlinking ends the link, and unlinking again is harmless", func(t *testing.T) {
		p := w.person(o, "Quy")
		tok := w.signedIn(o, p)
		w.mustComeBack(w.atLINE(w.start(o.host, tok), qaLINEUser(0x21)), tok)
		for i := 0; i < 2; i++ {
			if resp, body := qaDo(t, w.url, http.MethodDelete, o.host, "/api/v1/line/link", "", tok); resp.StatusCode != http.StatusNoContent {
				t.Errorf("unlink #%d = %d %s, want 204", i+1, resp.StatusCode, body)
			}
		}
		if w.lineLinked(o.host, tok) {
			t.Error("lineLinked = true after unlinking")
		}
	})

	t.Run("AC-58/another organisation's host knows neither the session nor the state", func(t *testing.T) {
		other := newQAOrg(t, pool)
		p := w.person(o, "Rex")
		tok := w.signedIn(o, p)
		back := w.atLINE(w.start(o.host, tok), qaLINEUser(0x11))
		resp, body := qaDo(t, w.url, http.MethodPost, other.host, "/api/v1/line/link", `{"consent":true}`, tok)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		elsewhere := *back
		elsewhere.Host = other.host
		if status, loc, err := w.comeBack(&elsewhere, tok); err != nil || status != http.StatusSeeOther || loc != toFailed {
			t.Errorf("callback at another organisation's host = %d to %q, %v; want 303 to %q", status, loc, err, toFailed)
		}
		q := w.person(other, "Sol")
		otherTok := w.signedIn(other, q)
		if got := w.mustComeBack(&elsewhere, otherTok); got != toFailed {
			t.Errorf("another organisation's person with this state → %q, want %q", got, toFailed)
		}
		if got := w.mustComeBack(back, tok); got != toLinked {
			t.Errorf("the state still works for its own session → %q, want %q", got, toLinked)
		}
		if _, _, _, ok := w.link(other, q.ID); ok {
			t.Error("the other organisation's person was linked")
		}
	})
}

// AC-09: without a LINE channel, linking is unavailable and the callback
// fails safe.
func TestAC09WithoutALINEChannel(t *testing.T) {
	pool := testdb.New(t)
	w := newLineWorld(t, pool, false)
	o := newQAOrg(t, pool)
	tok := w.signedIn(o, w.person(o, "Tam"))
	t.Run("AC-09/starting is 503 line_unavailable", func(t *testing.T) {
		resp, body := qaDo(t, w.url, http.MethodPost, o.host, "/api/v1/line/link", `{"consent":true}`, tok)
		qaWant(t, resp, body, http.StatusServiceUnavailable, "line_unavailable")
	})
	t.Run("AC-09/the callback sends the browser back with failed", func(t *testing.T) {
		back, _ := url.Parse("http://" + o.host + "/api/v1/line/callback?code=x&state=" + strings.Repeat("A", 43))
		if got := w.mustComeBack(back, tok); got != toFailed {
			t.Errorf("callback → %q, want %q", got, toFailed)
		}
	})
}

// AC-50: linking and unlinking are audited, by the person, with the time
// they consented, and without their LINE user ID; attempts that link
// nothing leave no event.
func TestAC50LINELinkAuditRecordsTheConsentTime(t *testing.T) {
	pool := testdb.New(t)
	w := newLineWorld(t, pool, true)
	o := newQAOrg(t, pool)
	ann, bea := w.person(o, "Ann"), w.person(o, "Bea")
	ta, tb := w.signedIn(o, ann), w.signedIn(o, bea)
	before := w.count(o, "SELECT count(*) FROM audit_events")

	// Attempts that link nothing.
	w.mustComeBack(w.atLINE(w.start(o.host, tb), "decline"), tb)
	expired := w.atLINE(w.start(o.host, tb), qaLINEUser(0xb0))
	w.clock.advance(11 * time.Minute)
	w.mustComeBack(expired, tb)
	resp, body := qaDo(t, w.url, http.MethodDelete, o.host, "/api/v1/line/link", "", tb) // nothing to unlink
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unlink = %d %s", resp.StatusCode, body)
	}
	t.Run("AC-50/attempts that link nothing leave no event", func(t *testing.T) {
		if n := w.count(o, "SELECT count(*) FROM audit_events"); n != before {
			t.Errorf("%d events after failed attempts, want %d", n, before)
		}
	})

	consentAt := w.clock.Now()
	back := w.atLINE(w.start(o.host, ta), qaLINEUser(0xa0))
	w.clock.advance(5 * time.Minute)
	w.mustComeBack(back, ta)
	// Bea is refused Ann's account: no event.
	w.mustComeBack(w.atLINE(w.start(o.host, tb), qaLINEUser(0xa0)), tb)
	if resp, body := qaDo(t, w.url, http.MethodDelete, o.host, "/api/v1/line/link", "", ta); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unlink = %d %s", resp.StatusCode, body)
	}

	type event struct {
		action, actorKind, actor, target, targetType, label string
		before, after                                       *string
	}
	var got []event
	testdb.InOrg(t, pool, o.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `SELECT action, actor_kind, coalesce(actor_person_id::text, ''), coalesce(target_id::text, ''),
			target_type, target_label, before::text, after::text FROM audit_events WHERE action LIKE '%line%' ORDER BY occurred_at`)
		if err != nil {
			return err
		}
		got, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (event, error) {
			var e event
			return e, r.Scan(&e.action, &e.actorKind, &e.actor, &e.target, &e.targetType, &e.label, &e.before, &e.after)
		})
		return err
	})
	t.Run("AC-50/one link event and one unlink event, by the person, about themselves", func(t *testing.T) {
		if len(got) != 2 || got[0].action != "person.line_linked" || got[1].action != "person.line_unlinked" {
			t.Fatalf("events = %+v, want line_linked then line_unlinked", got)
		}
		for _, e := range got {
			if e.actorKind != "person" || e.actor != ann.ID || e.target != ann.ID || e.targetType != "person" {
				t.Errorf("event %+v: want by Ann about Ann", e)
			}
		}
	})
	t.Run("AC-50/the link event records the consent time, not the link time", func(t *testing.T) {
		if len(got) == 0 || got[0].after == nil {
			t.Fatalf("events = %+v", got)
		}
		var after map[string]string
		if err := json.Unmarshal([]byte(*got[0].after), &after); err != nil {
			t.Fatal(err)
		}
		at, err := time.Parse(time.RFC3339, after["consentedAt"])
		if err != nil || !at.Equal(consentAt) {
			t.Errorf("after = %s, want consentedAt %s", *got[0].after, consentAt.Format(time.RFC3339))
		}
	})
	t.Run("AC-50/no event carries a LINE user ID", func(t *testing.T) {
		if n := w.count(o, "SELECT count(*) FROM audit_events WHERE concat_ws(' ', target_label, before::text, after::text, actor_name) ~ 'U[0-9a-f]{32}'"); n != 0 {
			t.Errorf("%d events carry a LINE user ID", n)
		}
	})
}
