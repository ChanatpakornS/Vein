package line_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
)

const (
	pushUser  = "U0123456789abcdef0123456789abcdef"
	pushToken = "channel-access-token-0123456789"
	pushKey   = "123e4567-e89b-42d3-a456-426614174000"
)

// pushRequest is what a push sends LINE.
type pushRequest struct {
	Auth, RetryKey, ContentType string
	To                          string
	Messages                    []struct{ Type, Text string }
}

// fakeLINE answers pushes with status and records each request.
func fakeLINE(t *testing.T, status int) (*httptest.Server, *[]pushRequest) {
	t.Helper()
	var got []pushRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p pushRequest
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&p) != nil {
			t.Errorf("push = %s with an unreadable body", r.Method)
		}
		p.Auth, p.RetryKey, p.ContentType = r.Header.Get("Authorization"), r.Header.Get("X-Line-Retry-Key"), r.Header.Get("Content-Type")
		got = append(got, p)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"echo ` + pushToken + `"}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

// AC-47: a notice reaches the person's LINE as one text message, sent with
// the organisation's token and a retry key, so a retried push is one
// message.
func TestAC47APushSendsOneTextMessage(t *testing.T) {
	srv, got := fakeLINE(t, http.StatusOK)
	c := &line.MessagingClient{Endpoint: srv.URL}
	if err := c.Push(context.Background(), pushToken, pushUser, pushKey, "มีคนขอรับเวรของคุณ"); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 {
		t.Fatalf("LINE got %d pushes, want 1", len(*got))
	}
	p := (*got)[0]
	if p.Auth != "Bearer "+pushToken || p.RetryKey != pushKey || p.ContentType != "application/json" || p.To != pushUser {
		t.Errorf("push = %+v", p)
	}
	if len(p.Messages) != 1 || p.Messages[0].Type != "text" || p.Messages[0].Text != "มีคนขอรับเวรของคุณ" {
		t.Errorf("messages = %+v", p.Messages)
	}
}

// AC-47: LINE takes at most MaxTextLength characters, so a longer text is
// cut there, never inside a character.
func TestAC47ALongTextIsCutToLINEsLimit(t *testing.T) {
	srv, got := fakeLINE(t, http.StatusOK)
	c := &line.MessagingClient{Endpoint: srv.URL}
	if err := c.Push(context.Background(), pushToken, pushUser, pushKey, strings.Repeat("เวร", line.MaxTextLength)); err != nil {
		t.Fatal(err)
	}
	text := (*got)[0].Messages[0].Text
	if n := utf8.RuneCountInString(text); n != line.MaxTextLength || !utf8.ValidString(text) {
		t.Errorf("text has %d characters, valid %v; want %d", n, utf8.ValidString(text), line.MaxTextLength)
	}
}

// AC-47: what LINE answers says whether to try again; neither error
// carries the token or LINE's body.
func TestAC47PushErrorsSayWhetherToTryAgain(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		want   error
	}{
		{"AC-47/a retry LINE already took is sent", http.StatusConflict, nil},
		{"AC-47/a malformed request is refused", http.StatusBadRequest, line.ErrPushRefused},
		{"AC-47/a token LINE does not accept is refused", http.StatusUnauthorized, line.ErrPushRefused},
		{"AC-47/a user who cannot be reached is refused", http.StatusForbidden, line.ErrPushRefused},
		{"AC-47/a rate limit is tried again", http.StatusTooManyRequests, line.ErrPushFailed},
		{"AC-47/LINE's failure is tried again", http.StatusInternalServerError, line.ErrPushFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := fakeLINE(t, c.status)
			err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, pushUser, pushKey, "x")
			if !errors.Is(err, c.want) || (c.want == nil) != (err == nil) {
				t.Fatalf("Push = %v, want %v", err, c.want)
			}
			if err != nil && strings.Contains(err.Error(), pushToken) {
				t.Errorf("error %q carries the token", err)
			}
		})
	}
	t.Run("AC-47/LINE out of reach is tried again", func(t *testing.T) {
		srv, _ := fakeLINE(t, http.StatusOK)
		srv.Close()
		err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, pushUser, pushKey, "x")
		if !errors.Is(err, line.ErrPushFailed) || strings.Contains(err.Error(), pushToken) {
			t.Errorf("Push = %v, want ErrPushFailed without the token", err)
		}
	})
	t.Run("AC-47/a malformed user ID is refused before LINE is asked", func(t *testing.T) {
		srv, got := fakeLINE(t, http.StatusOK)
		err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, "someone", pushKey, "x")
		if !errors.Is(err, line.ErrPushRefused) || len(*got) != 0 {
			t.Errorf("Push = %v with %d requests, want ErrPushRefused and none", err, len(*got))
		}
	})
}

// The stand-in records every push and answers as the test says.
func TestLinetestMessengerRecordsPushes(t *testing.T) {
	var m line.Messenger = &linetest.Messenger{Fail: func(p linetest.Push) error {
		if p.Text == "fail" {
			return line.ErrPushFailed
		}
		return nil
	}}
	ctx := context.Background()
	if err := m.Push(ctx, pushToken, pushUser, pushKey, "ok"); err != nil {
		t.Fatal(err)
	}
	if err := m.Push(ctx, pushToken, pushUser, pushKey, "fail"); !errors.Is(err, line.ErrPushFailed) {
		t.Fatalf("Push = %v, want ErrPushFailed", err)
	}
	got := m.(*linetest.Messenger).To(pushUser)
	if len(got) != 2 || got[0].Text != "ok" || got[1].Text != "fail" || got[0].Token != pushToken {
		t.Errorf("pushes = %+v", got)
	}
}
