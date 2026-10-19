// Package line links people's LINE accounts (AC-09): the consent flow with
// LINE Login, and the links it makes; and sends them messages through the
// Messaging API (Messenger, AC-47), which the notifier, internal/notify, is
// to use.
package line

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Provider is LINE Login, or a stand-in for it in tests.
type Provider interface {
	// AuthorizeURL returns the address of LINE's consent screen, which sends
	// the person back to redirectURI with a code and the given state, and
	// has LINE put nonce in the ID token it issues for the code.
	AuthorizeURL(state, nonce, redirectURI string) string
	// UserID exchanges the code LINE sent back to redirectURI for the LINE
	// user ID of the person who consented. It refuses an ID token that does
	// not carry nonce, the one issued for this request (AC-69).
	UserID(ctx context.Context, code, redirectURI, nonce string) (string, error)
}

// LINE Login v2.1 endpoints
// (https://developers.line.biz/en/reference/line-login/).
const (
	AuthorizeEndpoint = "https://access.line.me/oauth2/v2.1/authorize"
	TokenEndpoint     = "https://api.line.me/oauth2/v2.1/token"
	VerifyEndpoint    = "https://api.line.me/oauth2/v2.1/verify"
)

// Issuer is the issuer of every ID token LINE Login issues.
const Issuer = "https://access.line.me"

// ErrExchange reports that LINE did not turn a code into a user ID: the code
// was wrong, used or old, or LINE could not be reached. Its text never
// carries a token or the channel secret.
var ErrExchange = errors.New("LINE did not confirm the sign-in")

// userIDFormat is the form of a LINE user ID.
var userIDFormat = regexp.MustCompile(`^U[0-9a-f]{32}$`)

// LoginClient is LINE Login for one channel. Its endpoints default to LINE's;
// tests point them at a server that answers as LINE does.
type LoginClient struct {
	ChannelID     string
	ChannelSecret string
	// The endpoints; empty means LINE's own.
	AuthorizeEndpoint, TokenEndpoint, VerifyEndpoint string
	// HTTP sends the requests; nil means a shared client with a 10-second
	// timeout. A client given here must set its own Timeout: only ctx
	// bounds a request otherwise.
	HTTP *http.Client
	// Now returns the current time, which an ID token must not have
	// expired at; nil means time.Now.
	Now func() time.Time
}

// AuthorizeURL returns LINE's consent screen for the channel, asking only
// for the openid scope: Vein needs the user ID, nothing else. LINE puts
// nonce in the ID token it issues for the person's answer.
func (c *LoginClient) AuthorizeURL(state, nonce, redirectURI string) string {
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {c.ChannelID},
		"redirect_uri":  {redirectURI},
		"state":         {state},
		"scope":         {"openid"},
		"nonce":         {nonce},
	}
	return or(c.AuthorizeEndpoint, AuthorizeEndpoint) + "?" + q.Encode()
}

// UserID exchanges code for an ID token at the token endpoint, has LINE
// verify the token for the channel and nonce, and returns its subject, the
// user ID, once it has checked the claims LINE answers itself, as OpenID
// Connect asks (AC-69): the issuer is LINE, the audience is the channel,
// the token has not expired, and its nonce is nonce, so a token LINE issued
// for another request is refused. Every failure returns an error wrapping
// ErrExchange, which says which check failed and quotes no claim.
func (c *LoginClient) UserID(ctx context.Context, code, redirectURI, nonce string) (string, error) {
	if nonce == "" {
		return "", fmt.Errorf("no nonce to check the ID token against: %w", ErrExchange)
	}
	var token struct {
		IDToken string `json:"id_token"`
	}
	if err := c.post(ctx, or(c.TokenEndpoint, TokenEndpoint), url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {c.ChannelID},
		"client_secret": {c.ChannelSecret},
	}, &token); err != nil {
		return "", fmt.Errorf("token: %w", err)
	}
	if token.IDToken == "" {
		return "", fmt.Errorf("token: no ID token: %w", ErrExchange)
	}
	var claims struct {
		Iss   string `json:"iss"`
		Sub   string `json:"sub"`
		Aud   string `json:"aud"`
		Exp   int64  `json:"exp"`
		Nonce string `json:"nonce"`
	}
	if err := c.post(ctx, or(c.VerifyEndpoint, VerifyEndpoint), url.Values{
		"id_token":  {token.IDToken},
		"client_id": {c.ChannelID},
		"nonce":     {nonce},
	}, &claims); err != nil {
		return "", fmt.Errorf("verify: %w", err)
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	var refused string
	switch {
	case claims.Iss != Issuer:
		refused = "the ID token's issuer is not LINE"
	case claims.Aud != c.ChannelID:
		refused = "the ID token is for another channel"
	case !now().Before(time.Unix(claims.Exp, 0)):
		refused = "the ID token has expired"
	case claims.Nonce != nonce:
		refused = "the ID token's nonce is not this request's"
	case !userIDFormat.MatchString(claims.Sub):
		refused = "the ID token has no user ID"
	default:
		return claims.Sub, nil
	}
	return "", fmt.Errorf("verify: %s: %w", refused, ErrExchange)
}

// post sends form to endpoint and decodes a 200 response's JSON into v.
func (c *LoginClient) post(ctx context.Context, endpoint string, form url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrExchange, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := httpClient(c.HTTP).Do(req)
	if err != nil {
		// The error names the endpoint only; the form is in the body.
		return fmt.Errorf("%w: %v", ErrExchange, err)
	}
	defer func() { _ = resp.Body.Close() }() // read in full below, or failed reading
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrExchange, err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d%s", ErrExchange, resp.StatusCode, lineError(body))
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%w: %v", ErrExchange, err)
	}
	return nil
}

// errorCodeFormat is the form of an OAuth error code, such as
// invalid_client.
var errorCodeFormat = regexp.MustCompile(`^[a-z_]{1,64}$`)

// lineError returns ": <code>" for the error code a refusal's body names,
// so an error can tell invalid_client from invalid_grant, or "" when the
// body names none. Only a plain code is quoted: the description and any
// other text are left out, so the error never carries what LINE echoed.
func lineError(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil || !errorCodeFormat.MatchString(e.Error) {
		return ""
	}
	return ": " + e.Error
}

func or(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
