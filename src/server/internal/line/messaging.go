package line

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"unicode/utf16"
)

// Messenger sends a text message to one LINE user through an
// organisation's LINE Official Account (AC-47), or stands in for LINE in
// tests. Nothing else in Vein talks to the Messaging API.
type Messenger interface {
	// Push sends text to LINE user to with the channel access token.
	// retryKey, a UUID, makes a retry the same message: LINE takes each key
	// once, so a message whose answer was lost is not sent twice. An error
	// wraps ErrPushRefused when trying again cannot help, and ErrPushFailed
	// when it may.
	Push(ctx context.Context, token, to, retryKey, text string) error
}

// PushEndpoint is the Messaging API's push endpoint
// (https://developers.line.biz/en/reference/messaging-api/#send-push-message).
const PushEndpoint = "https://api.line.me/v2/bot/message/push"

// MaxTextLength is the most characters LINE takes in one text message.
// Push counts them as UTF-16 units, which is never fewer than the
// characters LINE counts, so a cut text always fits.
const MaxTextLength = 5000

// retryKeyFormat is the form of a retry key: a UUID, in either case.
var retryKeyFormat = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Errors a push returns. Neither ever carries the token or the text.
var (
	// ErrPushRefused reports a message LINE will never take as it is: a
	// malformed request, a token LINE does not accept, or a user who
	// cannot be reached, such as one who blocked the Official Account.
	ErrPushRefused = errors.New("LINE refused the message")
	// ErrPushFailed reports a message LINE did not take this time: it was
	// busy, over a rate limit or out of reach.
	ErrPushFailed = errors.New("LINE did not take the message")
)

// MessagingClient is the Messaging API. Its endpoint defaults to LINE's;
// tests point it at a server that answers as LINE does.
type MessagingClient struct {
	// Endpoint is the push endpoint; empty means PushEndpoint.
	Endpoint string
	// HTTP sends the requests; nil means a shared client with a 10-second
	// timeout. A client given here must set its own Timeout: only ctx
	// bounds a push otherwise. Push never follows a redirect, whatever the
	// client's CheckRedirect says, so the token goes to Endpoint alone.
	HTTP *http.Client
}

// Push sends text, cut to MaxTextLength UTF-16 units, to user to. It
// refuses an empty token, one that is not printable ASCII, a malformed user
// ID and a retry key that is not a UUID before LINE is asked. LINE's 409,
// which says a message with retryKey was already taken, counts as sent; a
// redirect is a refusal. A push whose ctx is done returns ctx's error,
// wrapped with ErrPushFailed, as the message may be sent later.
func (c *MessagingClient) Push(ctx context.Context, token, to, retryKey, text string) error {
	if !validToken(token) {
		return fmt.Errorf("push: token: %w", ErrPushRefused)
	}
	if !userIDFormat.MatchString(to) {
		return fmt.Errorf("push: user ID: %w", ErrPushRefused)
	}
	if !retryKeyFormat.MatchString(retryKey) {
		return fmt.Errorf("push: retry key: %w", ErrPushRefused)
	}
	text = truncateUTF16(text, MaxTextLength)
	type message struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	// The error is ignored because a struct of strings always marshals.
	body, _ := json.Marshal(struct {
		To       string    `json:"to"`
		Messages []message `json:"messages"`
	}{To: to, Messages: []message{{Type: "text", Text: text}}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, or(c.Endpoint, PushEndpoint), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("push: %w: %v", ErrPushRefused, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Line-Retry-Key", retryKey)
	client := *httpClient(c.HTTP) // a copy, so the caller's client is not changed
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("push: %w: %w", ErrPushFailed, cerr)
		}
		// The error names the endpoint only; the token is in a header and
		// was checked above, so it cannot be echoed as a malformed value.
		return fmt.Errorf("push: %w: %v", ErrPushFailed, err)
	}
	defer func() { _ = resp.Body.Close() }() // drained best-effort, capped at 64 KiB
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode == http.StatusOK, resp.StatusCode == http.StatusConflict:
		return nil
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode == http.StatusRequestTimeout, resp.StatusCode >= 500:
		return fmt.Errorf("push: status %d: %w", resp.StatusCode, ErrPushFailed)
	default:
		return fmt.Errorf("push: status %d: %w", resp.StatusCode, ErrPushRefused)
	}
}

// validToken reports whether token can be sent as a bearer token: not
// empty, and printable ASCII without spaces, as LINE's tokens are.
func validToken(token string) bool {
	if token == "" {
		return false
	}
	for i := 0; i < len(token); i++ {
		if b := token[i]; b <= ' ' || b > '~' {
			return false
		}
	}
	return true
}

// truncateUTF16 cuts s to at most limit UTF-16 units, never inside a
// character. A string of at most limit bytes is returned as it is, as a
// character never takes more UTF-16 units than UTF-8 bytes.
func truncateUTF16(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	units := 0
	for i, r := range s {
		n := utf16.RuneLen(r)
		if n < 0 { // invalid UTF-8 decodes as U+FFFD, one unit
			n = 1
		}
		if units+n > limit {
			return s[:i]
		}
		units += n
	}
	return s
}
