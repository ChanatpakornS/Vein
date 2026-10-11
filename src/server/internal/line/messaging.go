package line

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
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
const MaxTextLength = 5000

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
	// HTTP sends the requests; nil means a client with a 10-second timeout.
	HTTP *http.Client
}

// Push sends text, cut to MaxTextLength characters, to user to. LINE's
// 409, which says a message with retryKey was already taken, counts as
// sent.
func (c *MessagingClient) Push(ctx context.Context, token, to, retryKey, text string) error {
	if !userIDFormat.MatchString(to) {
		return fmt.Errorf("push: user ID: %w", ErrPushRefused)
	}
	if r := []rune(text); len(r) > MaxTextLength {
		text = string(r[:MaxTextLength])
	}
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
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		// The error names the endpoint only; the token is in a header.
		return fmt.Errorf("push: %w: %v", ErrPushFailed, err)
	}
	defer func() { _ = resp.Body.Close() }() // drained below
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode == http.StatusOK, resp.StatusCode == http.StatusConflict:
		return nil
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode >= 500:
		return fmt.Errorf("push: status %d: %w", resp.StatusCode, ErrPushFailed)
	default:
		return fmt.Errorf("push: status %d: %w", resp.StatusCode, ErrPushRefused)
	}
}
