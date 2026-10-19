package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// statementsKey is the context key under which a counted request carries
// its count of statements.
type statementsKey struct{}

// statementTracer counts the statements of each request whose context
// carries a count.
type statementTracer struct{}

func (statementTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	if n, ok := ctx.Value(statementsKey{}).(*atomic.Int64); ok {
		n.Add(1)
	}
	return ctx
}

func (statementTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// countedServer is the API over a pool of one connection that counts the
// statements of each request it serves.
type countedServer struct {
	http.Handler
	last atomic.Int64 // the statements of the last request served
}

// counted returns f's API with each request's statements counted. Its one
// connection is opened by the first request, which counts the
// connection's own checks too: count a request after another.
func (f orgFixture) counted(t *testing.T) *countedServer {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(f.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = statementTracer{}
	cfg.MaxConns = 1
	pool, err := db.OpenAppConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	api := newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now}, routes)
	s := &countedServer{}
	s.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := &atomic.Int64{}
		api.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), statementsKey{}, n)))
		s.last.Store(n.Load())
	})
	return s
}

// through returns a copy of c that sends its requests to s, with c's
// session.
func (c *client) through(s *countedServer) *client {
	d := *c
	d.h = s
	return &d
}

// AC-74: the holder's trade panel and the approver's decision read a
// listing's requesters in a fixed number of statements: two requesters
// cost what eight do, and each is named.
func TestAC74ATradeReadsItsRequestersInAFixedNumberOfStatements(t *testing.T) {
	tr := setUpTrading(t)
	srv := tr.counted(t)
	askers := []people.Person{tr.cat, tr.dee}
	for i := range 6 {
		askers = append(askers, tr.addPerson(t, fmt.Sprintf("Q%04d", i), fmt.Sprintf("Asker %d", i), tr.ward.ID))
	}
	ask := func(listingID string, ps ...people.Person) {
		t.Helper()
		for _, p := range ps {
			testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
				_, _, err := trade.MakeRequest(context.Background(), tx, p.ID, listingID, tr.clock.Now())
				return err
			})
		}
	}
	// statements returns the statements c's GET of path runs, the second
	// time, and the body.
	statements := func(c *client, path string) (int64, []byte) {
		t.Helper()
		c = c.through(srv)
		c.mustDo(http.MethodGet, path, nil, http.StatusOK)
		b := c.mustDo(http.MethodGet, path, nil, http.StatusOK)
		return srv.last.Load(), b
	}
	release := func(c *client, shiftID string) listingBody {
		t.Helper()
		return decodeBody[listingBody](t, c.mustDo(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]any{},
			http.StatusCreated))
	}
	few, many := release(tr.catC, tr.catShift.ID), release(tr.annC, tr.annShift.ID)
	ask(few.ID, askers[2:4]...)
	ask(many.ID, askers...)
	t.Run("AC-74/the holder's panel: two requesters cost what eight do", func(t *testing.T) {
		two, raw := statements(tr.catC, "/api/v1/shifts/"+tr.catShift.ID+"/trade")
		if got := decodeBody[tradeBody](t, raw); len(got.Requests) != 2 {
			t.Fatalf("Cat's panel = %d requests, want 2", len(got.Requests))
		}
		eight, raw := statements(tr.annC, "/api/v1/shifts/"+tr.annShift.ID+"/trade")
		got := decodeBody[tradeBody](t, raw)
		if len(got.Requests) != len(askers) || eight != two {
			t.Errorf("Ann's panel: %d requests in %d statements, Cat's 2 in %d; want the same number", len(got.Requests), eight, two)
		}
		for i, r := range got.Requests {
			if r.Requester.ID != askers[i].ID || r.Requester.Name != askers[i].Name {
				t.Errorf("request %d: requester %+v, want %s", i+1, r.Requester, askers[i].Name)
			}
		}
	})
	pick := func(c *client, l listingBody, by people.Person) {
		t.Helper()
		for _, r := range tradeOf(t, c, l.ShiftID).Requests {
			if r.Requester.ID == by.ID {
				c.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": r.ID}, http.StatusOK)
				return
			}
		}
		t.Fatalf("no request of %s to pick", by.Name)
	}
	pick(tr.catC, few, askers[2])
	pick(tr.annC, many, askers[2])
	t.Run("AC-74/the approver's decision: rechecking two requests costs what eight do", func(t *testing.T) {
		two, raw := statements(tr.approver, "/api/v1/listings/"+few.ID+"/decision")
		if got := decodeBody[decisionBody](t, raw); len(got.Requests) != 1 || got.Requests[0].Requester.Name != askers[2].Name {
			t.Fatalf("decision = %+v, want the picked request, named", got.Requests)
		}
		eight, _ := statements(tr.approver, "/api/v1/listings/"+many.ID+"/decision")
		if eight != two {
			t.Errorf("deciding over 8 live requests took %d statements, over 2 %d; want the same number", eight, two)
		}
	})
}
