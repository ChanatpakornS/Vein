package line_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
)

const (
	channelID     = "1660000000"
	channelSecret = "c0ffee0123456789abcdef0123456789"
	redirectURI   = "https://wattana.vein.example/api/v1/line/callback"
	lineUser      = "U4af4980629f9b4d4b3d7c4f2a2b4c6d8"
)

// verifiedAt is the time the clients of these tests check ID tokens at.
var verifiedAt = time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)

// requestNonce is the nonce issued for the link request these tests answer.
var requestNonce = line.Nonce("Ckk8x3S7n1Lr2u0yQe5WmTq9Zp4Hd6Va1Bf3Gj7Kc2M")

// lineServer answers as LINE Login v2.1 does, in the shapes its reference
// documents (https://developers.line.biz/en/reference/line-login/): the
// token endpoint turns a code into tokens, and the verify endpoint turns an
// ID token into its claims: LINE's issuer, the channel aud, the subject
// sub, an expiry an hour after verifiedAt and the nonce the call sends,
// which claims, if set, changes first. It fails the test on a request LINE
// would refuse.
type lineServer struct {
	t                *testing.T
	code, idToken    string
	aud, sub         string
	claims           func(map[string]any)
	tokenStatus      int
	tokenError       string // the error body of a refused token call; empty means invalid_grant's
	verifyStatus     int
	verifyError      string // the error body of a refused verify call
	tokens, verifies int
	nonceSent        string // the nonce the verify call sent
}

func (s *lineServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		s.t.Errorf("%s %s with %q, want a form POST", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
	}
	if err := r.ParseForm(); err != nil {
		s.t.Fatal(err)
	}
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/oauth2/v2.1/token":
		s.tokens++
		want := url.Values{"grant_type": {"authorization_code"}, "code": {s.code}, "redirect_uri": {redirectURI},
			"client_id": {channelID}, "client_secret": {channelSecret}}
		if r.PostForm.Encode() != want.Encode() {
			s.t.Errorf("token form = %q, want %q", r.PostForm.Encode(), want.Encode())
		}
		if s.tokenStatus != 0 {
			w.WriteHeader(s.tokenStatus)
			body := s.tokenError
			if body == "" {
				body = `{"error":"invalid_grant","error_description":"invalid authorization code"}`
			}
			_, _ = w.Write([]byte(body))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"bNl4YEFPI/hjFWhTqexp4MuEw5YPs","expires_in":2592000,"id_token":"` + s.idToken +
			`","refresh_token":"Aa1FdeggRhTnPNNpxr8p","scope":"openid","token_type":"Bearer"}`))
	case "/oauth2/v2.1/verify":
		s.verifies++
		if r.PostForm.Get("id_token") != s.idToken || r.PostForm.Get("client_id") != channelID {
			s.t.Errorf("verify form = %q", r.PostForm.Encode())
		}
		s.nonceSent = r.PostForm.Get("nonce")
		if s.verifyStatus != 0 {
			w.WriteHeader(s.verifyStatus)
			_, _ = w.Write([]byte(s.verifyError))
			return
		}
		claims := map[string]any{"iss": "https://access.line.me", "sub": s.sub, "aud": s.aud,
			"exp": verifiedAt.Add(time.Hour).Unix(), "iat": verifiedAt.Unix(), "nonce": s.nonceSent, "amr": []string{"pwd"}}
		if s.claims != nil {
			s.claims(claims)
		}
		_ = json.NewEncoder(w).Encode(claims)
	default:
		http.NotFound(w, r)
	}
}

func newClient(t *testing.T, s *lineServer) *line.LoginClient {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	return &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret,
		TokenEndpoint: srv.URL + "/oauth2/v2.1/token", VerifyEndpoint: srv.URL + "/oauth2/v2.1/verify", HTTP: srv.Client(),
		Now: func() time.Time { return verifiedAt }}
}

func TestAC09AuthorizeURLAsksLINEForTheUserIDOnly(t *testing.T) {
	c := &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret}
	u, err := url.Parse(c.AuthorizeURL("st4te", "n0nce", redirectURI))
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme+"://"+u.Host+u.Path != line.AuthorizeEndpoint {
		t.Errorf("endpoint = %s, want %s", u.Scheme+"://"+u.Host+u.Path, line.AuthorizeEndpoint)
	}
	want := url.Values{"response_type": {"code"}, "client_id": {channelID}, "redirect_uri": {redirectURI},
		"state": {"st4te"}, "scope": {"openid"}, "nonce": {"n0nce"}}
	if u.Query().Encode() != want.Encode() {
		t.Errorf("query = %q, want %q", u.Query().Encode(), want.Encode())
	}
	if strings.Contains(u.String(), channelSecret) {
		t.Error("the authorize URL carries the channel secret")
	}
}

func TestAC09UserIDExchangesTheCodeAndVerifiesTheToken(t *testing.T) {
	s := &lineServer{t: t, code: "abcd1234", idToken: "eyJhbGciOiJIUzI1NiJ9.e30.sig", aud: channelID, sub: lineUser}
	got, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce)
	if err != nil || got != lineUser {
		t.Fatalf("UserID = %q, %v; want %s", got, err, lineUser)
	}
	if s.nonceSent != requestNonce {
		t.Errorf("verify sent nonce %q, want the request's, for LINE to check too", s.nonceSent)
	}
	if s.tokens != 1 || s.verifies != 1 {
		t.Errorf("token calls %d, verify calls %d; want one each", s.tokens, s.verifies)
	}
}

func TestUserIDRefusesWhatLINEDoesNotConfirm(t *testing.T) {
	tests := []struct {
		name string
		s    lineServer
	}{
		{"LINE refuses the code", lineServer{code: "abcd1234", tokenStatus: http.StatusBadRequest}},
		{"a token for another channel", lineServer{code: "abcd1234", idToken: "x.y.z", aud: "1999999999", sub: lineUser}},
		{"no user ID in the token", lineServer{code: "abcd1234", idToken: "x.y.z", aud: channelID, sub: ""}},
		{"no ID token at all", lineServer{code: "abcd1234", idToken: "", aud: channelID, sub: lineUser}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.s
			s.t = t
			_, err := newClient(t, &s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce)
			if !errors.Is(err, line.ErrExchange) {
				t.Errorf("UserID = %v, want ErrExchange", err)
			}
			if err != nil && strings.Contains(err.Error(), channelSecret) {
				t.Errorf("error %q carries the channel secret", err)
			}
		})
	}
	t.Run("LINE cannot be reached", func(t *testing.T) {
		c := &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret,
			TokenEndpoint: "http://127.0.0.1:1/oauth2/v2.1/token"}
		if _, err := c.UserID(context.Background(), "abcd1234", redirectURI, requestNonce); !errors.Is(err, line.ErrExchange) {
			t.Errorf("UserID = %v, want ErrExchange", err)
		}
	})
}

// A refusal names LINE's error code, so a wrong channel secret or an outage
// can be told apart from a bad code in the log.
func TestUserIDNamesLINEsError(t *testing.T) {
	tests := []struct {
		name, body string
		status     int
		want       []string
		notWant    []string
	}{
		{"a bad code", "", http.StatusBadRequest, []string{"status 400", "invalid_grant"}, nil},
		{"a wrong channel secret", `{"error":"invalid_client","error_description":"invalid client secret"}`,
			http.StatusUnauthorized, []string{"status 401", "invalid_client"}, []string{"invalid client secret"}},
		{"an outage with no JSON", "<html>Service Unavailable</html>", http.StatusServiceUnavailable,
			[]string{"status 503"}, []string{"html"}},
		{"an error that is not a plain code is not quoted", `{"error":"x ` + channelSecret + `"}`, http.StatusBadRequest,
			[]string{"status 400"}, []string{channelSecret}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &lineServer{t: t, code: "abcd1234", tokenStatus: tc.status, tokenError: tc.body}
			_, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce)
			if !errors.Is(err, line.ErrExchange) {
				t.Fatalf("UserID = %v, want ErrExchange", err)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not name %q", err, w)
				}
			}
			for _, w := range append(tc.notWant, channelSecret) {
				if strings.Contains(err.Error(), w) {
					t.Errorf("error %q carries %q", err, w)
				}
			}
		})
	}
}

// AC-69: LINE's ID token links no one unless it carries the nonce issued
// for this link request, LINE is its issuer, the organisation's LOGIN
// channel its audience, and it has not expired. The error says which check
// failed and quotes no claim.
func TestAC69UserIDRefusesAnIDTokenNotIssuedForThisRequest(t *testing.T) {
	const otherNonce = "bm9uY2Utb2YtYW5vdGhlci1yZXF1ZXN0LXMzY3JldA"
	tests := []struct {
		name   string
		claims func(map[string]any)
		want   string
	}{
		{"another request's nonce", func(c map[string]any) { c["nonce"] = otherNonce }, "nonce"},
		{"no nonce", func(c map[string]any) { delete(c, "nonce") }, "nonce"},
		{"another issuer", func(c map[string]any) { c["iss"] = "https://access.line.me.s3cret.example" }, "issuer"},
		{"no issuer", func(c map[string]any) { delete(c, "iss") }, "issuer"},
		{"another channel", func(c map[string]any) { c["aud"] = "1999999999" }, "another channel"},
		{"expired as it is checked", func(c map[string]any) { c["exp"] = verifiedAt.Unix() }, "expired"},
		{"expired an hour ago", func(c map[string]any) { c["exp"] = verifiedAt.Add(-time.Hour).Unix() }, "expired"},
		{"no expiry", func(c map[string]any) { delete(c, "exp") }, "expired"},
	}
	for _, tc := range tests {
		t.Run("AC-69/"+tc.name, func(t *testing.T) {
			s := &lineServer{t: t, code: "abcd1234", idToken: "x.y.z", aud: channelID, sub: lineUser, claims: tc.claims}
			got, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce)
			if got != "" || !errors.Is(err, line.ErrExchange) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("UserID = %q, %v; want no user and ErrExchange naming the %s", got, err, tc.want)
			}
			for _, v := range []string{otherNonce, "s3cret", "1999999999", lineUser, "x.y.z"} {
				if strings.Contains(err.Error(), v) {
					t.Errorf("error %q quotes %q", err, v)
				}
			}
		})
	}
	t.Run("AC-69/LINE's own refusal of the nonce", func(t *testing.T) {
		s := &lineServer{t: t, code: "abcd1234", idToken: "x.y.z", aud: channelID, sub: lineUser, verifyStatus: http.StatusBadRequest,
			verifyError: `{"error":"invalid_request","error_description":"Invalid IdToken Nonce."}`}
		if got, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce); got != "" ||
			!errors.Is(err, line.ErrExchange) || !strings.Contains(err.Error(), "invalid_request") {
			t.Errorf("UserID = %q, %v; want ErrExchange with LINE's code", got, err)
		}
	})
	t.Run("AC-69/no nonce to check against asks LINE nothing", func(t *testing.T) {
		s := &lineServer{t: t, code: "abcd1234", idToken: "x.y.z", aud: channelID, sub: lineUser}
		if _, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, ""); !errors.Is(err, line.ErrExchange) || s.tokens != 0 {
			t.Errorf("UserID with no nonce = %v after %d token calls; want ErrExchange and none", err, s.tokens)
		}
	})
}
