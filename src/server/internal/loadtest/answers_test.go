package loadtest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-75 (QA): the reads the load test times answer what the AC names at
// hospital scale, not an empty or refused page that would be fast for
// nothing: the organisation has 5,000 staff in 200 units, the timed unit
// 50 people, Open for me carries rule results, and the approvals queue and
// People each answer a full first page with a cursor to the next.
func TestAC75TheTimedReadsAnswerHospitalScaleData(t *testing.T) {
	if os.Getenv("VEIN_LOAD_TEST") == "" {
		t.Skip("set VEIN_LOAD_TEST=1 to run the load test")
	}
	ctx := context.Background()
	owner := testdb.Scratch(t)
	pool := appPool(t, owner)
	h := seed(t, pool)

	t.Run("AC-75/the organisation has 5,000 staff, 200 units and a 50-person unit", func(t *testing.T) {
		var staff, units, ward int
		if err := owner.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM persons WHERE org_id = $1),
			       (SELECT count(*) FROM units WHERE org_id = $1),
			       (SELECT count(*) FROM memberships WHERE org_id = $1 AND unit_id = $2 AND is_home)`,
			h.org.ID, h.ward).Scan(&staff, &units, &ward); err != nil {
			t.Fatal(err)
		}
		if staff != 5000 || units != 200 || ward != 50 {
			t.Errorf("%d staff, %d units, %d in the timed unit; want 5000, 200, 50", staff, units, ward)
		}
	})

	api := httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: "vein.test", Hasher: hasher,
		Now: func() time.Time { return now }})
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	b := browser{t: t, srv: srv, host: h.org.Slug + ".vein.test"}
	signedIn := map[string]*browser{}
	as := func(p person) *browser {
		c, ok := signedIn[p.id]
		if !ok {
			c = b.signIn(pool, h, p)
			signedIn[p.id] = c
		}
		return c
	}
	byPath := map[string]read{}
	for _, r := range reads {
		byPath[r.path] = r
	}
	body := func(t *testing.T, path string, into any) {
		t.Helper()
		r, ok := byPath[path]
		if !ok {
			t.Fatalf("%s is not one of the load test's timed reads", path)
		}
		c := as(r.who(h))
		raw := c.body(t, path)
		if err := json.Unmarshal(raw, into); err != nil {
			t.Fatalf("GET %s: %v: %s", path, err, raw)
		}
	}

	type open struct {
		Shifts []struct {
			Report struct {
				Results []json.RawMessage `json:"results"`
			} `json:"report"`
		} `json:"shifts"`
	}
	for _, path := range []string{"/api/v1/open-shifts?from=2026-11-01&to=2026-11-30", "/api/v1/open-shifts?from=2026-10-31&to=2026-12-11"} {
		t.Run("AC-75/"+byPath[path].name+" answers open shifts with rule results", func(t *testing.T) {
			var o open
			body(t, path, &o)
			checked := 0
			for _, s := range o.Shifts {
				if len(s.Report.Results) > 0 {
					checked++
				}
			}
			if len(o.Shifts) < 50 || checked == 0 {
				t.Errorf("%d open shifts, %d with rule results; want at least 50, with rule results", len(o.Shifts), checked)
			}
		})
	}

	t.Run("AC-75/the first page of the approvals queue is a full page with a cursor", func(t *testing.T) {
		var a struct {
			Approvals []json.RawMessage `json:"approvals"`
			Next      string            `json:"next"`
		}
		body(t, "/api/v1/approvals", &a)
		if len(a.Approvals) != 50 || a.Next == "" {
			t.Errorf("%d approvals, next %q; want 50 and a cursor", len(a.Approvals), a.Next)
		}
	})

	t.Run("AC-75/the first page of People is a full page with a cursor", func(t *testing.T) {
		var p struct {
			People []json.RawMessage `json:"people"`
			Next   string            `json:"next"`
		}
		body(t, "/api/v1/people", &p)
		if len(p.People) == 0 || len(p.People) >= 5000 || p.Next == "" {
			t.Errorf("%d people, next %q; want a page of fewer than 5,000 and a cursor", len(p.People), p.Next)
		}
	})
}

// body returns the answer to a GET of path, failing the test on any
// status but 200.
func (b *browser) body(t *testing.T, path string) []byte {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, b.srv.URL+path, strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = b.host
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	resp, err := b.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, resp.StatusCode, raw)
	}
	return raw
}
