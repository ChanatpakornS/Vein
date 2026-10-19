package httpapi_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// qaBaseDomain is the base domain of the black-box server.
const qaBaseDomain = "vein.qa"

// qaOrg is one organisation reached through the exported server over real
// HTTP.
type qaOrg struct {
	pool  *db.AppPool
	org   org.Org
	unit  org.Unit
	track track.Track
	host  string
}

func newQAOrg(t *testing.T, pool *db.AppPool) qaOrg {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	slug := "qa-" + hex.EncodeToString(b)
	o, err := org.Create(context.Background(), pool, org.NewOrg{Name: "QA " + slug, Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	q := qaOrg{pool: pool, org: o, host: slug + "." + qaBaseDomain}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if q.unit, err = org.AddUnit(context.Background(), tx, o.RootUnitID, "Ward"); err != nil {
			return err
		}
		q.track, err = track.Create(context.Background(), tx, "Nursing", []string{"RN"})
		return err
	})
	return q
}

// invited adds a person with staffID and returns their one-time code.
func (q qaOrg) invited(t *testing.T, staffID string) string {
	t.Helper()
	var code string
	testdb.InOrg(t, q.pool, q.org.ID, func(tx pgx.Tx) error {
		p, err := people.Create(context.Background(), tx, people.NewPerson{
			StaffID: staffID, Name: "Person " + staffID, TrackID: q.track.ID, RankID: q.track.Ranks[0].ID, HomeUnitID: q.unit.ID,
		})
		if err != nil {
			return err
		}
		code, _, err = auth.Invite(context.Background(), tx, qaHasher, p.ID, time.Now())
		return err
	})
	return code
}

var qaHasher = auth.Hasher{Memory: 64, Time: 1, Threads: 1}

// qaDo sends a request to the server at url for host, with body as JSON
// when it is not empty and the session token when it is not empty.
func qaDo(t *testing.T, url, method, host, path, body, token string) (*http.Response, string) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url+path, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: token})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

// qaWant fails the test unless resp is status with error code code.
func qaWant(t *testing.T, resp *http.Response, body string, status int, code string) {
	t.Helper()
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &e); err != nil || resp.StatusCode != status || e.Error.Code != code {
		t.Fatalf("response = %d %s, want %d %q", resp.StatusCode, body, status, code)
	}
}

// qaToken returns the session token resp sets.
func qaToken(t *testing.T, resp *http.Response) string {
	t.Helper()
	for _, ck := range resp.Cookies() {
		if ck.Name == "vein_dev_session" && ck.Value != "" {
			return ck.Value
		}
	}
	t.Fatalf("no session cookie in %v", resp.Header.Values("Set-Cookie"))
	return ""
}

func TestAC09AndAC58SignInJourneyOverRealHTTP(t *testing.T) {
	pool := testdb.New(t)
	a, b := newQAOrg(t, pool), newQAOrg(t, pool)
	srv := httptest.NewServer(httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher}))
	defer srv.Close()

	t.Run("AC-09/the session cookie on the wire is host-only, HttpOnly and SameSite=Lax", func(t *testing.T) {
		code := a.invited(t, "Q0001")
		resp, body := qaDo(t, srv.URL, http.MethodPost, a.host, "/api/v1/session/code", `{"staffId":"Q0001","code":"`+code+`"}`, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("code sign-in = %d %s", resp.StatusCode, body)
		}
		raw := strings.Join(resp.Header.Values("Set-Cookie"), "\n")
		low := strings.ToLower(raw)
		if !strings.Contains(low, "httponly") || !strings.Contains(low, "samesite=lax") || strings.Contains(low, "domain=") || !strings.Contains(low, "path=/") {
			t.Errorf("Set-Cookie = %q, want host-only (no Domain) HttpOnly SameSite=Lax on /", raw)
		}
	})

	t.Run("AC-09/sign-out ends the session on the server, so the old token is no session", func(t *testing.T) {
		code := a.invited(t, "Q0002")
		resp, _ := qaDo(t, srv.URL, http.MethodPost, a.host, "/api/v1/session/code", `{"staffId":"Q0002","code":"`+code+`"}`, "")
		tok := qaToken(t, resp)
		if resp, body := qaDo(t, srv.URL, http.MethodDelete, a.host, "/api/v1/session", "", tok); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("sign out = %d %s, want 204", resp.StatusCode, body)
		}
		resp, body := qaDo(t, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", tok)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		resp, body = qaDo(t, srv.URL, http.MethodPut, a.host, "/api/v1/session/password", `{"password":"correct horse 1"}`, tok)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
	})

	t.Run("AC-58/another organisation's host cannot sign out a session, which stays live at its own", func(t *testing.T) {
		code := a.invited(t, "Q0003")
		resp, _ := qaDo(t, srv.URL, http.MethodPost, a.host, "/api/v1/session/code", `{"staffId":"Q0003","code":"`+code+`"}`, "")
		tok := qaToken(t, resp)
		resp, body := qaDo(t, srv.URL, http.MethodDelete, b.host, "/api/v1/session", "", tok)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		resp, body = qaDo(t, srv.URL, http.MethodPut, b.host, "/api/v1/session/password", `{"password":"correct horse 1"}`, tok)
		qaWant(t, resp, body, http.StatusUnauthorized, "no_session")
		if resp, body := qaDo(t, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", tok); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"passwordSet":false`) {
			t.Errorf("own host after another's attempts = %d %s, want 200 with no password set", resp.StatusCode, body)
		}
	})

	t.Run("AC-58/locking a staff ID in one organisation leaves the same staff ID in another unlocked", func(t *testing.T) {
		aCode, bCode := a.invited(t, "Q0004"), b.invited(t, "Q0004")
		for range auth.MaxFailedAttempts {
			resp, body := qaDo(t, srv.URL, http.MethodPost, a.host, "/api/v1/session/code", `{"staffId":"Q0004","code":"00000-00000"}`, "")
			qaWant(t, resp, body, http.StatusUnauthorized, "invalid_credentials")
		}
		resp, body := qaDo(t, srv.URL, http.MethodPost, a.host, "/api/v1/session/code", `{"staffId":"Q0004","code":"`+aCode+`"}`, "")
		qaWant(t, resp, body, http.StatusTooManyRequests, "locked")
		if resp, body := qaDo(t, srv.URL, http.MethodPost, b.host, "/api/v1/session/code", `{"staffId":"Q0004","code":"`+bCode+`"}`, ""); resp.StatusCode != http.StatusOK {
			t.Errorf("other organisation's Q0004 = %d %s, want 200", resp.StatusCode, body)
		}
	})

	t.Run("AC-58/an unknown host answers 404 not_found to a sign-in and sets no cookie", func(t *testing.T) {
		for _, host := range []string{"nobody-qa." + qaBaseDomain, qaBaseDomain, "127.0.0.1"} {
			resp, body := qaDo(t, srv.URL, http.MethodPost, host, "/api/v1/session", `{"staffId":"Q0001","password":"correct horse 1"}`, "")
			qaWant(t, resp, body, http.StatusNotFound, "not_found")
			if v := resp.Header.Values("Set-Cookie"); len(v) != 0 {
				t.Errorf("host %s set cookies %v", host, v)
			}
		}
	})

	t.Run("AC-58/a refused unsafe request leaves the session live", func(t *testing.T) {
		code := a.invited(t, "Q0005")
		resp, _ := qaDo(t, srv.URL, http.MethodPost, a.host, "/api/v1/session/code", `{"staffId":"Q0005","code":"`+code+`"}`, "")
		tok := qaToken(t, resp)
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/session", nil)
		req.Host = a.host
		req.Header.Set("Origin", "https://"+b.host)
		req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: tok})
		r2, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b2, _ := io.ReadAll(r2.Body)
		r2.Body.Close()
		qaWant(t, r2, string(b2), http.StatusForbidden, "bad_origin")
		if resp, body := qaDo(t, srv.URL, http.MethodGet, a.host, "/api/v1/session", "", tok); resp.StatusCode != http.StatusOK {
			t.Errorf("session after a refused cross-origin sign-out = %d %s, want 200", resp.StatusCode, body)
		}
	})
}
