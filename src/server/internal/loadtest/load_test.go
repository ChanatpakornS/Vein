package loadtest

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The limit AC-75 sets, and how it is measured: the median of samples
// sequential requests, after warmUps that fill the caches a running server
// has warm. The median keeps one slow sample on a shared runner, such as a
// garbage collection or a noisy neighbour, from failing the test, while a
// read that is slow every time still does; the limit itself is never
// padded.
const (
	limit   = time.Second
	warmUps = 2
	samples = 9
)

// hasher is a fast password hasher: sign-in is not what is timed.
var hasher = auth.Hasher{Memory: 64, Time: 1, Threads: 1}

// read is one read AC-75 times, as the app makes it, by whom, and the most
// statements it may run: a cap that fails the test the day a change makes
// the read grow with the data, whatever the runner's speed.
type read struct {
	name, path    string
	who           func(h hospital) person
	maxStatements int64
}

// person is someone the test signs in as.
type person struct{ id, staffID string }

var reads = []read{
	{"Open for me for a month in the 50-person unit, with rule results",
		"/api/v1/open-shifts?from=2026-11-01&to=2026-11-30", func(h hospital) person { return h.memberAt() }, 30},
	{"the dashboard's open shifts: six weeks from today",
		"/api/v1/open-shifts?from=2026-10-31&to=2026-12-11", func(h hospital) person { return h.memberAt() }, 30},
	{"the first page of the approvals queue",
		"/api/v1/approvals", func(h hospital) person { return h.approverAt() }, 20},
	{"the first page of People",
		"/api/v1/people", func(h hospital) person { return h.adminAt() }, 15},
	{"a search of People on the server",
		"/api/v1/people?q=" + url.QueryEscape("nurse 17-"), func(h hospital) person { return h.adminAt() }, 15},
	{"the first page of the role assignments",
		"/api/v1/role-assignments", func(h hospital) person { return h.adminAt() }, 15},
}

func (h hospital) memberAt() person   { return person{h.member.ID, h.member.StaffID} }
func (h hospital) approverAt() person { return person{h.approver.ID, h.approver.StaffID} }
func (h hospital) adminAt() person    { return person{h.admin.ID, h.admin.StaffID} }

// statementsHeader is the header in which the timed test's server reports
// the statements a request ran.
const statementsHeader = "X-Load-Test-Statements"

// countKey is the context key under which a request carries its count of
// statements.
type countKey struct{}

// statements counts the statements of each request whose context carries
// a count.
type statements struct{}

func (statements) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	if n, ok := ctx.Value(countKey{}).(*atomic.Int64); ok {
		n.Add(1)
	}
	return ctx
}

func (statements) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// AC-75: in an organisation of 5,000 staff and 200 units, Open for me for
// a month in a 50-person unit with rule results, the dashboard's open
// shifts, and the first pages of the approvals queue and of People each
// answer in under a second, within their statement caps. It runs only with
// VEIN_LOAD_TEST set, as CI's load step runs it: without -race, in a
// scratch database of its own.
func TestAC75LoadAtHospitalScale(t *testing.T) {
	if os.Getenv("VEIN_LOAD_TEST") == "" {
		t.Skip("set VEIN_LOAD_TEST=1 to run the load test")
	}
	owner := testdb.Scratch(t)
	pool := appPool(t, owner)
	h := seed(t, pool)
	api := httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: "vein.test", Hasher: hasher,
		Now: func() time.Time { return now }})
	// Each answer is held until the handler returns, so its header carries
	// every statement the request ran before the client sees any of it.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := &atomic.Int64{}
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), countKey{}, n)))
		maps.Copy(w.Header(), rec.Header())
		w.Header().Set(statementsHeader, strconv.FormatInt(n.Load(), 10))
		w.WriteHeader(rec.Code)
		// A failed write is the client's to see: it fails its read.
		_, _ = w.Write(rec.Body.Bytes())
	}))
	t.Cleanup(srv.Close)
	b := browser{t: t, srv: srv, host: h.org.Slug + ".vein.test"}
	signedIn := map[string]*browser{}
	for _, r := range reads {
		p := r.who(h)
		c, ok := signedIn[p.id]
		if !ok {
			c = b.signIn(pool, h, p)
			signedIn[p.id] = c
		}
		t.Run("AC-75/"+r.name, func(t *testing.T) {
			// The most statements any request of the read ran, warm-ups
			// included: a cold cache must not hide a read that grows.
			var n int64
			for range warmUps {
				_, s := c.get(t, r.path)
				n = max(n, s)
			}
			times := make([]time.Duration, 0, samples)
			for range samples {
				took, s := c.get(t, r.path)
				times = append(times, took)
				n = max(n, s)
			}
			slices.Sort(times)
			median := times[samples/2]
			t.Logf("median %v (min %v, max %v), %d statements: %.1f× under the limit",
				median.Round(time.Millisecond), times[0].Round(time.Millisecond), times[samples-1].Round(time.Millisecond),
				n, float64(limit)/float64(median))
			if median >= limit {
				t.Errorf("median %v, want under %v", median, limit)
			}
			if n == 0 || n > r.maxStatements {
				t.Errorf("%d statements, want 1 to %d", n, r.maxStatements)
			}
		})
	}
}

// appPool returns a pool of the application role on owner's database, with
// each request's statements counted.
func appPool(t *testing.T, owner *pgxpool.Pool) *db.AppPool {
	t.Helper()
	u, err := url.Parse(owner.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("vein_app", "vein_app")
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = statements{}
	pool, err := db.OpenAppConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	owners.Store(pool, owner)
	t.Cleanup(func() { owners.Delete(pool) })
	return pool
}

// owners holds, for each pool appPool opened, the owner's pool it was opened
// from, so seed can analyse what it seeded.
var owners sync.Map // *db.AppPool → *pgxpool.Pool

// browser sends requests to the test server as one organisation's host,
// keeping the cookies it sets, whatever their names.
type browser struct {
	t       *testing.T
	srv     *httptest.Server
	host    string
	cookies []*http.Cookie
}

// do sends a request and returns how long the answer took and the answer's
// headers, failing the test on any status but 200.
func (b *browser) do(t *testing.T, method, path, body string) (time.Duration, http.Header) {
	t.Helper()
	req, err := http.NewRequest(method, b.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = b.host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Origin", "http://"+b.host)
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	start := time.Now()
	resp, err := b.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	took := time.Since(start)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s = %d %s", method, path, resp.StatusCode, raw)
	}
	for _, c := range resp.Cookies() {
		b.cookies = slices.DeleteFunc(b.cookies, func(o *http.Cookie) bool { return o.Name == c.Name })
		b.cookies = append(b.cookies, c)
	}
	return took, resp.Header
}

// get times a GET of path and returns the statements it ran, as the timed
// test's server reports them.
func (b *browser) get(t *testing.T, path string) (time.Duration, int64) {
	t.Helper()
	took, h := b.do(t, http.MethodGet, path, "")
	n, err := strconv.ParseInt(h.Get(statementsHeader), 10, 64)
	if err != nil {
		t.Fatalf("GET %s: statements header %q: %v", path, h.Get(statementsHeader), err)
	}
	return took, n
}

// signIn returns a browser of its own signed in as p, with a one-time code
// and then a password, as a person first signs in.
func (b browser) signIn(pool *db.AppPool, h hospital, p person) *browser {
	b.t.Helper()
	ctx := context.Background()
	var code string
	if err := db.InOrg(ctx, pool, h.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(ctx, tx, hasher, p.id, now)
		return err
	}); err != nil {
		b.t.Fatal(err)
	}
	c := &browser{t: b.t, srv: b.srv, host: b.host}
	body, err := json.Marshal(map[string]string{"staffId": p.staffID, "code": code})
	if err != nil {
		b.t.Fatal(err)
	}
	c.do(b.t, http.MethodPost, "/api/v1/session/code", string(body))
	c.do(b.t, http.MethodPut, "/api/v1/session/password", `{"password":"correct horse 1"}`)
	return c
}
