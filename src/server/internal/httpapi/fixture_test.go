package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fastHasher keeps the tests quick; the parameters travel in each hash.
var fastHasher = auth.Hasher{Memory: 64, Time: 1, Threads: 1}

// testBaseDomain is the base domain of every test server.
const testBaseDomain = "vein.test"

// testPassword is the password signedIn sets.
const testPassword = "correct horse 1"

// clock is a settable time source for a test server.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// orgFixture is one organisation, Hospital → Surgery → Ward 5A, with a
// Nursing track, and a server that answers at its host.
type orgFixture struct {
	pool          *db.AppPool
	org           org.Org
	surgery, ward org.Unit
	track         track.Track
	host          string
	clock         *clock
	srv           http.Handler
}

// newOrgFixture creates the organisation, and a server over table, or over
// the API's routes when table is nil.
func newOrgFixture(t *testing.T, pool *db.AppPool, table []route) orgFixture {
	t.Helper()
	ctx := context.Background()
	slug := "api-" + randomHex(t, 6)
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital " + slug, Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	f := orgFixture{pool: pool, org: o, host: slug + "." + testBaseDomain,
		clock: &clock{now: time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)}}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if f.surgery, err = org.AddUnit(ctx, tx, o.RootUnitID, "Surgery"); err != nil {
			return err
		}
		if f.ward, err = org.AddUnit(ctx, tx, f.surgery.ID, "Ward 5A"); err != nil {
			return err
		}
		f.track, err = track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"})
		return err
	})
	if table == nil {
		table = routes
	}
	f.srv = newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now}, table)
	return f
}

// withLINE returns the fixture with its server answering LINE linking
// through p.
func (f orgFixture) withLINE(p line.Provider) orgFixture {
	f.srv = newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now, LINE: p}, routes)
	return f
}

// addPerson commits a person at home in unit home.
func (f orgFixture) addPerson(t *testing.T, staffID, name, home string) people.Person {
	t.Helper()
	var p people.Person
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Create(context.Background(), tx, people.NewPerson{
			StaffID: staffID, Name: name, TrackID: f.track.ID, RankID: f.track.Ranks[0].ID, HomeUnitID: home,
		})
		return err
	})
	return p
}

// invite commits a one-time code for person personID and returns it.
func (f orgFixture) invite(t *testing.T, personID string) string {
	t.Helper()
	var code string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(context.Background(), tx, fastHasher, personID, f.clock.Now())
		return err
	})
	return code
}

// assign commits an assignment of role to person personID at unit unitID.
func (f orgFixture) assign(t *testing.T, personID, unitID string, role rbac.RoleRef) rbac.Assignment {
	t.Helper()
	var a rbac.Assignment
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		a, err = rbac.Assign(context.Background(), tx, personID, unitID, role)
		return err
	})
	return a
}

// client returns a browser for the organisation's host, with no session.
func (f orgFixture) client(t *testing.T) *client {
	return &client{t: t, h: f.srv, host: f.host, cookies: map[string]*http.Cookie{}}
}

// signedIn invites p, signs them in with the code, sets testPassword, and
// returns the browser.
func (f orgFixture) signedIn(t *testing.T, p people.Person) *client {
	t.Helper()
	c := f.client(t)
	c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)}, http.StatusOK)
	c.mustDo(http.MethodPut, "/api/v1/session/password", map[string]string{"password": testPassword}, http.StatusOK)
	return c
}

// client is a browser: it sends requests to one host and keeps the cookies
// the server sets.
type client struct {
	t       *testing.T
	h       http.Handler
	host    string
	cookies map[string]*http.Cookie
	header  http.Header // extra headers for every request
	remote  string      // the address requests come from; empty is httptest's, 192.0.2.1:1234
}

// do sends a request with body, as JSON if it is not nil, and returns the
// response.
func (c *client) do(method, path string, body any) *http.Response {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Host = c.host
	if c.remote != "" {
		req.RemoteAddr = c.remote
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, vs := range c.header {
		req.Header[k] = vs
	}
	for _, ck := range c.cookies {
		req.AddCookie(&http.Cookie{Name: ck.Name, Value: ck.Value})
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	resp := rec.Result()
	for _, ck := range resp.Cookies() {
		if ck.MaxAge < 0 {
			delete(c.cookies, ck.Name)
		} else {
			c.cookies[ck.Name] = ck
		}
	}
	return resp
}

// mustDo sends a request and fails the test unless it gets status; it
// returns the body.
func (c *client) mustDo(method, path string, body any, status int) []byte {
	c.t.Helper()
	resp := c.do(method, path, body)
	b := readBody(c.t, resp)
	if resp.StatusCode != status {
		c.t.Fatalf("%s %s = %d %s, want %d", method, path, resp.StatusCode, b, status)
	}
	return b
}

// readBody returns resp's body.
func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// expectError fails the test unless resp is status with the error code.
func expectError(t *testing.T, resp *http.Response, status int, code string) errorDetail {
	t.Helper()
	b := readBody(t, resp)
	var body errorBody
	if err := json.Unmarshal(b, &body); err != nil || resp.StatusCode != status || body.Error.Code != code {
		t.Fatalf("response = %d %s, want %d with error code %q", resp.StatusCode, b, status, code)
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want JSON", got)
	}
	return body.Error
}

// decodeBody unmarshals b into a value of type T, failing the test if it
// cannot.
func decodeBody[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("body %s: %v", b, err)
	}
	return v
}

// randomHex returns n random bytes in hex.
func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
