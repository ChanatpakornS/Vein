package line_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"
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

// fakeLINE answers pushes with status and records each request. A test
// reads the record only after its pushes have returned.
func fakeLINE(t *testing.T, status int) (*httptest.Server, *[]pushRequest) {
	t.Helper()
	var (
		mu  sync.Mutex
		got []pushRequest
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p pushRequest
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&p) != nil {
			t.Errorf("push = %s with an unreadable body", r.Method)
		}
		p.Auth, p.RetryKey, p.ContentType = r.Header.Get("Authorization"), r.Header.Get("X-Line-Retry-Key"), r.Header.Get("Content-Type")
		mu.Lock()
		got = append(got, p)
		mu.Unlock()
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
		{"AC-47/a request LINE timed out is tried again", http.StatusRequestTimeout, line.ErrPushFailed},
		{"AC-47/a moved endpoint is refused (301)", http.StatusMovedPermanently, line.ErrPushRefused},
		{"AC-47/a redirect is refused, not followed (307)", http.StatusTemporaryRedirect, line.ErrPushRefused},
		{"AC-47/a redirect is refused, not followed (308)", http.StatusPermanentRedirect, line.ErrPushRefused},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, got := fakeLINE(t, c.status)
			err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, pushUser, pushKey, "x")
			if !errors.Is(err, c.want) || (c.want == nil) != (err == nil) {
				t.Fatalf("Push = %v, want %v", err, c.want)
			}
			if err != nil && strings.Contains(err.Error(), pushToken) {
				t.Errorf("error %q carries the token", err)
			}
			if len(*got) != 1 {
				t.Errorf("LINE got %d pushes, want 1", len(*got))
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

// AC-47: a token, user ID or retry key that LINE can never take is refused
// before LINE is asked, and the error does not carry the token.
func TestAC47PushRefusesWhatLINECannotTake(t *testing.T) {
	for _, c := range []struct {
		name, token, to, key string
	}{
		{"AC-47/an empty token is refused", "", pushUser, pushKey},
		{"AC-47/a token with a line break is refused", pushToken + "\r\nX-Evil: 1", pushUser, pushKey},
		{"AC-47/a token with a control byte is refused", pushToken + "\x00", pushUser, pushKey},
		{"AC-47/a token with a space is refused", "channel access token", pushUser, pushKey},
		{"AC-47/a token with a non-ASCII byte is refused", pushToken + "é", pushUser, pushKey},
		{"AC-47/an empty retry key is refused", pushToken, pushUser, ""},
		{"AC-47/a retry key that is not a UUID is refused", pushToken, pushUser, "notice-42"},
		{"AC-47/a retry key with a line break is refused", pushToken, pushUser, pushKey + "\r\n"},
		{"AC-47/a UUID without dashes is refused", pushToken, pushUser, "123e4567e89b42d3a456426614174000"},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, got := fakeLINE(t, http.StatusOK)
			err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), c.token, c.to, c.key, "x")
			if !errors.Is(err, line.ErrPushRefused) || errors.Is(err, line.ErrPushFailed) || len(*got) != 0 {
				t.Fatalf("Push = %v with %d requests, want ErrPushRefused alone and none", err, len(*got))
			}
			if c.token != "" && strings.Contains(err.Error(), c.token) || strings.Contains(err.Error(), pushToken) {
				t.Errorf("error %q carries the token", err)
			}
		})
	}
	t.Run("AC-47/an upper-case UUID retry key is sent", func(t *testing.T) {
		srv, got := fakeLINE(t, http.StatusOK)
		key := strings.ToUpper(pushKey)
		if err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, pushUser, key, "x"); err != nil {
			t.Fatal(err)
		}
		if len(*got) != 1 || (*got)[0].RetryKey != key {
			t.Errorf("pushes = %+v", *got)
		}
	})
}

// AC-47: a push whose context is done says so, and is still worth trying
// again; it is not reported as LINE refusing the message.
func TestAC47PushHonoursTheContext(t *testing.T) {
	srv, _ := fakeLINE(t, http.StatusOK)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := (&line.MessagingClient{Endpoint: srv.URL}).Push(ctx, pushToken, pushUser, pushKey, "x")
	if !errors.Is(err, context.Canceled) || !errors.Is(err, line.ErrPushFailed) || errors.Is(err, line.ErrPushRefused) {
		t.Errorf("Push = %v, want context.Canceled and ErrPushFailed", err)
	}
	if err != nil && strings.Contains(err.Error(), pushToken) {
		t.Errorf("error %q carries the token", err)
	}
}

// AC-47: a redirect is never followed, so the token is never sent to a
// host other than the endpoint, even with a caller's own client.
func TestAC47PushDoesNotFollowARedirect(t *testing.T) {
	other, otherGot := fakeLINE(t, http.StatusOK)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)
	for _, c := range []struct {
		name   string
		client *http.Client
	}{
		{"AC-47/the default client does not follow a redirect", nil},
		{"AC-47/a caller's client does not follow a redirect", &http.Client{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := (&line.MessagingClient{Endpoint: srv.URL, HTTP: c.client}).Push(context.Background(), pushToken, pushUser, pushKey, "x")
			if !errors.Is(err, line.ErrPushRefused) {
				t.Errorf("Push = %v, want ErrPushRefused", err)
			}
			if len(*otherGot) != 0 {
				t.Errorf("the redirect target got %d pushes, want none", len(*otherGot))
			}
			if c.client != nil && c.client.CheckRedirect != nil {
				t.Error("the caller's client was changed")
			}
		})
	}
}

// AC-47: LINE's limit is cut by UTF-16 units, which is never more than the
// characters LINE counts, so astral emoji cannot push a text past it, and a
// cut never splits a character.
func TestAC47ALongTextIsCutByUTF16Units(t *testing.T) {
	for _, c := range []struct {
		name, text string
		wantUnits  int
	}{
		{"AC-47/astral emoji are cut to 5000 UTF-16 units", strings.Repeat("😀", line.MaxTextLength), line.MaxTextLength},
		{"AC-47/an emoji that would cross the limit is left out", "a" + strings.Repeat("😀", line.MaxTextLength/2), line.MaxTextLength - 1},
		{"AC-47/2500 astral emoji are sent whole", strings.Repeat("😀", line.MaxTextLength/2), line.MaxTextLength},
		{"AC-47/a long Thai text is cut to 5000", strings.Repeat("เวร", line.MaxTextLength), line.MaxTextLength},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, got := fakeLINE(t, http.StatusOK)
			if err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, pushUser, pushKey, c.text); err != nil {
				t.Fatal(err)
			}
			sent := (*got)[0].Messages[0].Text
			if n := len(utf16.Encode([]rune(sent))); n != c.wantUnits || !utf8.ValidString(sent) || !strings.HasPrefix(c.text, sent) {
				t.Errorf("sent %d UTF-16 units (valid %v), want the first %d", n, utf8.ValidString(sent), c.wantUnits)
			}
		})
	}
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
