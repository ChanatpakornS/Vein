package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// serve answers the API at each organisation's subdomain of
// VEIN_BASE_DOMAIN, and marks the session cookie Secure off localhost.
func TestServeAnswersTheAPIAtAnOrganisationsSubdomain(t *testing.T) {
	pool := testdb.New(t)
	slug := "srv-" + randomHexString(t, 5)
	o, err := org.Create(context.Background(), pool, org.NewOrg{Name: "Serve Hospital", Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	addr, _, _ := startServe(t, envOf(map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_ADDR":         "127.0.0.1:0",
		"VEIN_BASE_DOMAIN":  "vein.example",
	}))
	client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/v1/org", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = slug + ".vein.example"
	a := do(client, req)
	if a.err != nil || a.status != http.StatusOK || a.body != `{"name":"Serve Hospital","slug":"`+slug+`"}` {
		t.Errorf("GET /api/v1/org at %s = %d %q (error %v), want %s", req.Host, a.status, a.body, a.err, o.Name)
	}
	req.Host = slug + ".localhost"
	if a := do(client, req); a.status != http.StatusNotFound {
		t.Errorf("GET /api/v1/org at %s = %d %q, want 404: the base domain is vein.example", req.Host, a.status, a.body)
	}
}

func TestServerDepsMarksCookiesSecureOffLocalhost(t *testing.T) {
	for _, tc := range []struct {
		env    map[string]string
		domain string
		secure bool
	}{
		{nil, "localhost", false},
		{map[string]string{"VEIN_BASE_DOMAIN": "vein.example"}, "vein.example", true},
	} {
		d := serverDeps(nil, envOf(tc.env))
		if d.BaseDomain != tc.domain || d.SecureCookies != tc.secure {
			t.Errorf("serverDeps(%v) = domain %q, secure %v; want %q, %v", tc.env, d.BaseDomain, d.SecureCookies, tc.domain, tc.secure)
		}
	}
}

// do sends req with client and returns the answer, its body trimmed.
func do(client *http.Client, req *http.Request) answer {
	resp, err := client.Do(req)
	if err != nil {
		return answer{err: err}
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // read in full above, or failed reading, reported below
	return answer{status: resp.StatusCode, body: strings.TrimSpace(string(body)), err: err}
}
