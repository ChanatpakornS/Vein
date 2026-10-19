package httpapi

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
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// fakeLINE stands in for LINE Login: its consent screen is a URL carrying
// the state and nonce, and it confirms a code of the form
// "code-for-<user ID>", whatever the nonce; lineLoginServer checks it.
type fakeLINE struct{}

func (fakeLINE) AuthorizeURL(state, nonce, redirectURI string) string {
	return "https://line.test/authorize?" + url.Values{"state": {state}, "nonce": {nonce}, "redirect_uri": {redirectURI}}.Encode()
}

func (fakeLINE) UserID(_ context.Context, code, _, _ string) (string, error) {
	if id, ok := strings.CutPrefix(code, "code-for-"); ok {
		return id, nil
	}
	return "", fmt.Errorf("fake LINE: unknown code: %w", line.ErrExchange)
}

// lineUserID returns a LINE user ID made from n.
func lineUserID(n int) string { return fmt.Sprintf("U%032x", n) }

// startLink consents for c and returns the state LINE was given, and the
// redirect URI.
func startLink(t *testing.T, c *client) (state, redirectURI string) {
	t.Helper()
	b := decodeBody[authorizeBody](t, c.mustDo(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK))
	u, err := url.Parse(b.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state"), u.Query().Get("redirect_uri")
}

// comeBack follows LINE's redirect back to the callback with query q, and
// returns where the server sends the browser.
func comeBack(t *testing.T, c *client, q url.Values) string {
	t.Helper()
	resp := c.do(http.MethodGet, "/api/v1/line/callback?"+q.Encode(), nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("callback = %d %s, want 303", resp.StatusCode, readBody(t, resp))
	}
	return resp.Header.Get("Location")
}

func linked(t *testing.T, c *client) bool {
	t.Helper()
	return decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)).LineLinked
}

// AC-09: after the first sign-in the person is asked to link LINE, and
// linking requires their explicit consent.
func TestAC09LinkingLINENeedsExplicitConsent(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})

	t.Run("AC-09/after the first sign-in, the session says LINE is not linked, so the app asks", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0001", "Ann", f.ward.ID))
		if linked(t, c) {
			t.Error("lineLinked = true for a new person")
		}
	})
	t.Run("AC-09/without consent nothing starts", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0002", "Bee", f.ward.ID))
		for _, body := range []any{map[string]bool{"consent": false}, map[string]any{}} {
			expectError(t, c.do(http.MethodPost, "/api/v1/line/link", body), http.StatusUnprocessableEntity, "consent_required")
		}
	})
	t.Run("AC-09/with consent, the person goes to LINE and comes back linked, with the consent recorded", func(t *testing.T) {
		cat := f.addPerson(t, "N0003", "Cat", f.ward.ID)
		c := f.signedIn(t, cat)
		consentAt := f.clock.Now()
		state, redirectURI := startLink(t, c)
		if want := "http://" + f.host + "/api/v1/line/callback"; redirectURI != want {
			t.Errorf("redirect URI = %q, want %q", redirectURI, want)
		}
		f.clock.advance(2 * time.Minute)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(3)}, "state": {state}}); got != lineLinked {
			t.Errorf("callback sends the browser to %q, want %q", got, lineLinked)
		}
		if !linked(t, c) {
			t.Error("lineLinked = false after linking")
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var userID string
			var consented, at time.Time
			if err := tx.QueryRow(context.Background(), "SELECT line_user_id, consented_at, linked_at FROM line_links WHERE person_id = $1",
				cat.ID).Scan(&userID, &consented, &at); err != nil {
				return err
			}
			if userID != lineUserID(3) || !consented.Equal(consentAt) || !at.Equal(f.clock.Now()) {
				t.Errorf("link = %s consented %v linked %v; want %s consented %v linked %v", userID, consented, at, lineUserID(3), consentAt, f.clock.Now())
			}
			return nil
		})
	})
	t.Run("AC-09/declining at LINE links nothing", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0004", "Dee", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"error": {"access_denied"}, "state": {state}}); got != lineCancelled {
			t.Errorf("callback sends the browser to %q, want %q", got, lineCancelled)
		}
		if linked(t, c) {
			t.Error("lineLinked = true after declining")
		}
	})
	t.Run("AC-09/a state from another session links nothing", func(t *testing.T) {
		eve := f.signedIn(t, f.addPerson(t, "N0005", "Eve", f.ward.ID))
		fay := f.signedIn(t, f.addPerson(t, "N0006", "Fay", f.ward.ID))
		state, _ := startLink(t, eve)
		if got := comeBack(t, fay, url.Values{"code": {"code-for-" + lineUserID(6)}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
		if linked(t, eve) || linked(t, fay) {
			t.Error("someone was linked by another session's state")
		}
	})
	t.Run("AC-09/a code LINE does not confirm links nothing, and the state is used up", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0007", "Gus", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"forged"}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(7)}, "state": {state}}); got != lineFailed {
			t.Errorf("reusing the state sends the browser to %q, want %q", got, lineFailed)
		}
	})
	t.Run("AC-09/a LINE account linked to another person is refused", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0008", "Hal", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(3)}, "state": {state}}); got != lineTaken {
			t.Errorf("callback sends the browser to %q, want %q", got, lineTaken)
		}
	})
	t.Run("AC-09/the person can unlink", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0009", "Ida", f.ward.ID))
		state, _ := startLink(t, c)
		comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(9)}, "state": {state}})
		c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent)
		if linked(t, c) {
			t.Error("lineLinked = true after unlinking")
		}
	})
	t.Run("AC-09/without a LINE channel, linking is unavailable", func(t *testing.T) {
		g := newOrgFixture(t, pool, nil) // no LINE provider
		c := g.signedIn(t, g.addPerson(t, "N0010", "Jo", g.ward.ID))
		expectError(t, c.do(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}), http.StatusServiceUnavailable, "line_unavailable")
	})
	t.Run("AC-58/a state of another organisation's session links nothing", func(t *testing.T) {
		other := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
		otherClient := other.signedIn(t, other.addPerson(t, "N0011", "Kim", other.ward.ID))
		state, _ := startLink(t, otherClient)
		mine := f.signedIn(t, f.addPerson(t, "N0012", "Lee", f.ward.ID))
		if got := comeBack(t, mine, url.Values{"code": {"code-for-" + lineUserID(12)}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
	})
}

// AC-50: linking and unlinking LINE are recorded, by the person, without
// their LINE user ID.
func TestAC50LINELinksAreAudited(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.signedIn(t, ann)
	state, _ := startLink(t, c)
	comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {state}})
	c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent)
	c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent) // nothing left to unlink

	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			"SELECT action || ' by ' || actor_name || ' of ' || target_label || ' ' || coalesce(after::text, '') FROM audit_events ORDER BY occurred_at")
		if err != nil {
			return err
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(got) != 2 || !strings.HasPrefix(got[0], "person.line_linked by Ann of Ann ") || got[1] != "person.line_unlinked by Ann of Ann " {
			t.Errorf("audit events = %q, want one line_linked and one line_unlinked, by Ann", got)
		}
		for _, e := range got {
			if strings.Contains(e, lineUserID(1)) {
				t.Errorf("event %q carries the LINE user ID", e)
			}
		}
		return nil
	})
}

// recordingLINE is fakeLINE that records the redirect URIs it is given.
type recordingLINE struct {
	fakeLINE
	mu   sync.Mutex
	uris []string
}

func (r *recordingLINE) AuthorizeURL(state, nonce, redirectURI string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.uris = append(r.uris, redirectURI)
	return r.fakeLINE.AuthorizeURL(state, nonce, redirectURI)
}

func (r *recordingLINE) UserID(ctx context.Context, code, redirectURI, nonce string) (string, error) {
	r.mu.Lock()
	r.uris = append(r.uris, redirectURI)
	r.mu.Unlock()
	return r.fakeLINE.UserID(ctx, code, redirectURI, nonce)
}

// AC-09: the redirect URI is built from the host the organisation was
// found by, lowercased and without a trailing dot, so LINE, which matches it
// exactly, accepts it; the authorize and token calls send the same one.
func TestAC09TheRedirectURIUsesTheNormalisedHost(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	for i, tc := range []struct{ host, want string }{
		{strings.ToUpper(f.host), "http://" + f.host + "/api/v1/line/callback"},
		{f.host + ".", "http://" + f.host + "/api/v1/line/callback"},
		{strings.ToUpper(f.host) + ".:8080", "http://" + f.host + ":8080/api/v1/line/callback"},
	} {
		t.Run("AC-09/"+tc.host, func(t *testing.T) {
			rec := &recordingLINE{}
			g := f.withLINE(rec)
			c := g.signedIn(t, g.addPerson(t, fmt.Sprintf("H%04d", i), "Hal", g.ward.ID))
			c.host = tc.host
			state, _ := startLink(t, c)
			if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(100+i)}, "state": {state}}); got != lineLinked {
				t.Errorf("callback sends the browser to %q, want %q", got, lineLinked)
			}
			if len(rec.uris) != 2 || rec.uris[0] != tc.want || rec.uris[1] != tc.want {
				t.Errorf("redirect URIs sent to LINE = %q, want %q for both calls", rec.uris, tc.want)
			}
		})
	}
}

// AC-09: a callback without a session is a browser coming back from LINE,
// so it is sent to the app's failure page, not answered with JSON, and a
// stale cookie is cleared.
func TestAC09ACallbackWithoutASessionGoesToTheFailurePage(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
	for _, tc := range []struct {
		name   string
		cookie string
	}{
		{"AC-09/no cookie", ""},
		{"AC-09/a cookie naming no session", "stale-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := f.client(t)
			if tc.cookie != "" {
				c.cookies[devSessionCookie] = &http.Cookie{Name: devSessionCookie, Value: tc.cookie}
			}
			resp := c.do(http.MethodGet, "/api/v1/line/callback?state=x&code=y", nil)
			if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != lineFailed {
				t.Fatalf("callback = %d to %q, want 303 to %q", resp.StatusCode, resp.Header.Get("Location"), lineFailed)
			}
			if _, kept := c.cookies[devSessionCookie]; kept {
				t.Error("the session cookie was not cleared")
			}
		})
	}
}

// AC-09: starting again replaces the session's earlier request, so only the
// latest state links.
func TestAC09OnlyTheLatestStartLinks(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
	c := f.signedIn(t, f.addPerson(t, "N0001", "Ann", f.ward.ID))
	first, _ := startLink(t, c)
	second, _ := startLink(t, c)
	if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {first}}); got != lineFailed {
		t.Errorf("the earlier state sends the browser to %q, want %q", got, lineFailed)
	}
	if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {second}}); got != lineLinked {
		t.Errorf("the latest state sends the browser to %q, want %q", got, lineLinked)
	}
}

// AC-09: an unknown or expired state is logged at warn, with the route and
// the person, and never the state.
func TestAC09AnUnknownStateIsLoggedWithoutTheState(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.signedIn(t, ann)
	expired, _ := startLink(t, c)
	f.clock.advance(line.RequestLifetime)
	for _, tc := range []struct{ name, state string }{
		{"AC-09/unknown", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"AC-09/expired", expired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLog(t)
			if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {tc.state}}); got != lineFailed {
				t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
			}
			var entry map[string]any
			if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
				t.Fatalf("log = %q, want one entry: %v", logs.String(), err)
			}
			if entry["level"] != "WARN" || entry["route"] != "/api/v1/line/callback" || entry["person"] != ann.ID {
				t.Errorf("log entry = %v, want WARN with the route and person", entry)
			}
			if strings.Contains(logs.String(), tc.state) {
				t.Errorf("log %q carries the state", logs.String())
			}
		})
	}
}

// AC-50: relinking is recorded as replacing a link: the event's before
// carries the earlier consent time, and neither event the LINE user ID.
func TestAC50ARelinkRecordsTheConsentItReplaces(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.signedIn(t, ann)
	firstConsent := f.clock.Now()
	state, _ := startLink(t, c)
	comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {state}})
	f.clock.advance(time.Hour)
	secondConsent := f.clock.Now()
	state, _ = startLink(t, c)
	if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(2)}, "state": {state}}); got != lineLinked {
		t.Fatalf("relink sends the browser to %q, want %q", got, lineLinked)
	}
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			"SELECT coalesce(before::text, ''), coalesce(after::text, '') FROM audit_events WHERE action = 'person.line_linked' ORDER BY occurred_at")
		if err != nil {
			return err
		}
		type ba struct{ Before, After string }
		got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ba])
		if err != nil {
			return err
		}
		consent := func(at time.Time) string { return `{"consentedAt": "` + at.UTC().Format(time.RFC3339) + `"}` }
		want := []ba{{"", consent(firstConsent)}, {consent(firstConsent), consent(secondConsent)}}
		if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("line_linked events (before, after) = %q, want %q", got, want)
		}
		for _, e := range got {
			if strings.Contains(e.Before+e.After, lineUserID(1)) || strings.Contains(e.Before+e.After, lineUserID(2)) {
				t.Errorf("event %q carries a LINE user ID", e)
			}
		}
		return nil
	})
}

// stalledLINE is LINE Login whose token endpoint waits until release is
// closed, telling entered when a call arrives.
type stalledLINE struct {
	srv              *httptest.Server
	entered, release chan struct{}
	once             sync.Once
}

// unstall lets the token endpoint answer.
func (s *stalledLINE) unstall() { s.once.Do(func() { close(s.release) }) }

func newStalledLINE(t *testing.T) *stalledLINE {
	s := &stalledLINE{entered: make(chan struct{}, 1), release: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		s.entered <- struct{}{}
		<-s.release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id_token":"x.y.z","token_type":"Bearer"}`))
	})
	mux.HandleFunc("POST /verify", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"iss": line.Issuer, "sub": lineUserID(1), "aud": "1660000000",
			"exp": time.Now().Add(time.Hour).Unix(), "nonce": r.PostFormValue("nonce")})
	})
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	t.Cleanup(s.unstall) // runs before the server closes
	return s
}

func (s *stalledLINE) client() *line.LoginClient {
	return &line.LoginClient{ChannelID: "1660000000", ChannelSecret: "secret",
		TokenEndpoint: s.srv.URL + "/token", VerifyEndpoint: s.srv.URL + "/verify", HTTP: s.srv.Client()}
}

// While LINE is slow to answer the callback, the request holds no database
// connection, so a slow LINE cannot starve the pool every organisation
// shares; the state is already used up, and the link is made once LINE
// answers.
func TestASlowLINEHoldsNoDatabaseConnection(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	signed := f.signedIn(t, ann)
	cfg := pool.Config()
	cfg.MaxConns = 1
	one, err := db.OpenAppConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(one.Close)
	stalled := newStalledLINE(t)
	srv := newServer(Deps{Pool: one, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now, LINE: stalled.client()}, routes)
	c := &client{t: t, h: srv, host: f.host, cookies: signed.cookies}
	state, _ := startLink(t, c)

	done := make(chan *http.Response, 1)
	go func() {
		done <- c.do(http.MethodGet, "/api/v1/line/callback?"+url.Values{"code": {"c"}, "state": {state}}.Encode(), nil)
	}()
	select {
	case <-stalled.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the callback never reached LINE")
	}

	t.Run("another request is answered while LINE stalls", func(t *testing.T) {
		answered := make(chan int, 1)
		other := &client{t: t, h: srv, host: f.host, cookies: map[string]*http.Cookie{}}
		go func() { answered <- other.do(http.MethodGet, "/api/v1/org", nil).StatusCode }()
		select {
		case status := <-answered:
			if status != http.StatusOK {
				t.Errorf("GET /org = %d, want 200", status)
			}
		case <-time.After(2 * time.Second):
			t.Error("GET /org got no answer while LINE stalls; the callback holds the only connection")
		}
	})
	t.Run("the state is already used up", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var n int
			if err := tx.QueryRow(context.Background(), "SELECT count(*) FROM line_link_requests WHERE person_id = $1", ann.ID).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("%d requests left while LINE stalls, want the claim committed", n)
			}
			return nil
		})
	})
	stalled.unstall()
	select {
	case resp := <-done:
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != lineLinked {
			t.Errorf("callback = %d to %q, want 303 to %q", resp.StatusCode, resp.Header.Get("Location"), lineLinked)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the callback did not finish after LINE answered")
	}
	if !linked(t, c) {
		t.Error("lineLinked = false after LINE answered")
	}
}
