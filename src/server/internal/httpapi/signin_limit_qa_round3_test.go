package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance tests for AC-68 (VEIN-142), round 3: only a sign-in reads
// the clock before its body; every other route judges its deadlines from a
// time read after the body and the prepare, once per request.

// qaSlowBody calls onEOF once, when its body has been read to the end, as a
// client that sends its body slowly would leave time to pass.
type qaSlowBody struct {
	r     io.Reader
	onEOF func()
	done  *bool
}

func (b qaSlowBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err == io.EOF && !*b.done {
		*b.done = true
		b.onEOF()
	}
	return n, err
}

// qaSend sends c's request with a body that calls onEOF once it is read,
// and returns the recorded response.
func qaSend(c *client, method, path, body string, onEOF func()) *httptest.ResponseRecorder {
	var done bool
	req := httptest.NewRequest(method, path, qaSlowBody{r: strings.NewReader(body), onEOF: onEOF, done: &done})
	req.Host = c.host
	req.Header.Set("Content-Type", "application/json")
	for _, ck := range c.cookies {
		req.AddCookie(&http.Cookie{Name: ck.Name, Value: ck.Value})
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

// qaExpect fails unless rec answers status with error code.
func qaExpect(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), `"`+code+`"`) {
		t.Errorf("answer = %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

// TestAC68QAADeadlineIsJudgedAfterTheBody: a deadline that passes while a
// non-sign-in request's body is read, or while it waits to be prepared, has
// passed for that request.
func TestAC68QAADeadlineIsJudgedAfterTheBody(t *testing.T) {
	pool := testdb.New(t)

	t.Run("AC-68/a session that expires while the body is read is not honoured", func(t *testing.T) {
		f := newOrgFixture(t, pool, nil)
		signedAt := f.clock.Now()
		ann := f.signedIn(t, f.addPerson(t, "N0001", "Ann", f.ward.ID))
		f.clock.advance(signedAt.Add(auth.SessionLifetime).Sub(f.clock.Now()) - time.Second)
		body := `{"currentPassword":"` + testPassword + `","password":"` + testPassword + `-new"}`
		rec := qaSend(ann, http.MethodPut, "/api/v1/session/password", body, func() { f.clock.advance(2 * time.Second) })
		qaExpect(t, rec, http.StatusUnauthorized, "no_session")
	})

	t.Run("AC-68/a release whose cutoff passes while the body is read is refused", func(t *testing.T) {
		tr := setUpTrading(t)
		cutoff := tradeOf(t, tr.annC, tr.annShift.ID).CutoffAt
		tr.clock.advance(cutoff.Sub(tr.clock.Now()) - time.Second)
		// The cutoff is further off than a session lasts: Ann signs in again.
		ann := tr.client(t)
		ann.mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": tr.ann.StaffID, "password": testPassword}, http.StatusOK)
		if !tradeOf(t, ann, tr.annShift.ID).CanRelease {
			t.Fatal("a second before the cutoff, Ann may not release her shift")
		}
		rec := qaSend(ann, http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release", `{"reason":"Family"}`,
			func() { tr.clock.advance(2 * time.Second) })
		qaExpect(t, rec, http.StatusConflict, "cutoff_passed")
	})

	t.Run("AC-68/a session that expires while the body waits to be prepared is not honoured", func(t *testing.T) {
		f := newOrgFixture(t, pool, nil)
		signedAt := f.clock.Now()
		ann := f.signedIn(t, f.addPerson(t, "N0001", "Ann", f.ward.ID))
		f.clock.advance(signedAt.Add(auth.SessionLifetime).Sub(f.clock.Now()) - time.Second)
		srv := newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now}, routes)
		ann.h = srv
		for range maxPrepares {
			srv.prepareSlots <- struct{}{}
		}
		read := make(chan struct{})
		answered := make(chan *httptest.ResponseRecorder)
		go func() {
			answered <- qaSend(ann, http.MethodPost, "/api/v1/people/import", `{"file":"AAAA"}`, func() { close(read) })
		}()
		<-read
		// The body is read; the request now waits for a prepare slot.
		f.clock.advance(2 * time.Second)
		for range maxPrepares {
			<-srv.prepareSlots
		}
		// Without a session the answer is no_session; with the session
		// still honoured Ann, who lacks people.manage, would be forbidden.
		qaExpect(t, <-answered, http.StatusUnauthorized, "no_session")
	})
}

// TestAC68QAOtherRoutesReadTheClockOnce: a route without a body, and a
// route with one that is prepared, each read the clock exactly once.
func TestAC68QAOtherRoutesReadTheClockOnce(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	ann := f.signedIn(t, f.addPerson(t, "N0001", "Ann", f.ward.ID))
	var reads int
	counting := func() time.Time {
		reads++
		return f.clock.Now()
	}
	ann.h = newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: counting,
		SignInLimit: 1, SignInWindow: 15 * time.Minute}, routes)
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"AC-68/a route without a body", http.MethodGet, "/api/v1/session", "", http.StatusOK},
		{"AC-68/a route whose body is prepared", http.MethodPost, "/api/v1/people/import", `{"file":"AAAA"}`, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reads = 0
			rec := qaSend(ann, tc.method, tc.path, tc.body, func() {})
			if rec.Code != tc.status {
				t.Fatalf("answer = %d %s, want %d", rec.Code, rec.Body, tc.status)
			}
			if reads != 1 {
				t.Errorf("clock read %d times, want 1", reads)
			}
		})
	}
}
