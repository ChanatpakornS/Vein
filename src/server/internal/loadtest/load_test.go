package loadtest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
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
	{"Open for me for a month in the 50-person unit, with rule results (AC-59)",
		"/api/v1/open-shifts?from=2026-11-01&to=2026-11-30", func(h hospital) person { return h.memberAt() }, 30},
	{"the dashboard's open shifts: six weeks from today",
		"/api/v1/open-shifts?from=2026-10-31&to=2026-12-11", func(h hospital) person { return h.memberAt() }, 30},
	{"the first page of the approvals queue (AC-72)",
		"/api/v1/approvals", func(h hospital) person { return h.approverAt() }, 20},
	{"the first page of People (AC-73)",
		"/api/v1/people", func(h hospital) person { return h.adminAt() }, 15},
	{"a search of People on the server (AC-73)",
		"/api/v1/people?q=" + url.QueryEscape("nurse 17-"), func(h hospital) person { return h.adminAt() }, 15},
	{"the first page of the role assignments (AC-73)",
		"/api/v1/role-assignments", func(h hospital) person { return h.adminAt() }, 15},
}

func (h hospital) memberAt() person   { return person{h.member.ID, h.member.StaffID} }
func (h hospital) approverAt() person { return person{h.approver.ID, h.approver.StaffID} }
func (h hospital) adminAt() person    { return person{h.admin.ID, h.admin.StaffID} }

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
	ctx := context.Background()
	owner := testdb.Scratch(t)
	pool := appPool(t, owner)
	h := seed(t, pool)
	// Fresh statistics, as autovacuum keeps them on a running server.
	if _, err := owner.Exec(ctx, "VACUUM ANALYZE"); err != nil {
		t.Fatal(err)
	}
	api := httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: "vein.test", Hasher: hasher,
		Now: func() time.Time { return now }})
	var last atomic.Int64 // the statements of the last request served
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := &atomic.Int64{}
		api.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), countKey{}, n)))
		last.Store(n.Load())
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
			for range warmUps {
				c.get(t, r.path)
			}
			times := make([]time.Duration, 0, samples)
			for range samples {
				times = append(times, c.get(t, r.path))
			}
			slices.Sort(times)
			median, n := times[samples/2], last.Load()
			t.Logf("median %v (min %v, max %v), %d statements: %.1f× under the limit",
				median.Round(time.Millisecond), times[0].Round(time.Millisecond), times[samples-1].Round(time.Millisecond),
				n, float64(limit)/float64(median))
			if median >= limit {
				t.Errorf("median %v, want under %v", median, limit)
			}
			if n > r.maxStatements {
				t.Errorf("%d statements, want at most %d", n, r.maxStatements)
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
	return pool
}

// browser sends requests to the test server as one organisation's host,
// keeping the cookies it sets, whatever their names.
type browser struct {
	t       *testing.T
	srv     *httptest.Server
	host    string
	cookies []*http.Cookie
}

// do sends a request and returns how long the answer took, failing the
// test on any status but 200.
func (b *browser) do(t *testing.T, method, path, body string) time.Duration {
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
	return took
}

// get times a GET of path.
func (b *browser) get(t *testing.T, path string) time.Duration {
	t.Helper()
	return b.do(t, http.MethodGet, path, "")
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
