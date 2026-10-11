package line_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
)

// roundTripFunc lets a test answer requests without any network.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// QA acceptance tests for VEIN-100 (AC-47, plan 9 Task 2): the boundaries
// the ticket names that the developer's tests do not pin.
func TestAC47QAPushBoundaries(t *testing.T) {
	ctx := context.Background()

	for _, c := range []struct {
		name    string
		runes   int
		wantLen int
	}{
		{"AC-47/a text of exactly 5000 characters is sent whole", line.MaxTextLength, line.MaxTextLength},
		{"AC-47/a text of 5001 characters is cut to 5000", line.MaxTextLength + 1, line.MaxTextLength},
		{"AC-47/a short text is sent whole", 1, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, got := fakeLINE(t, http.StatusOK)
			text := strings.Repeat("เ", c.runes)
			if err := (&line.MessagingClient{Endpoint: srv.URL}).Push(ctx, pushToken, pushUser, pushKey, text); err != nil {
				t.Fatal(err)
			}
			sent := (*got)[0].Messages[0].Text
			if n := utf8.RuneCountInString(sent); n != c.wantLen || !utf8.ValidString(sent) || !strings.HasPrefix(text, sent) {
				t.Errorf("sent %d characters (valid %v), want the first %d", n, utf8.ValidString(sent), c.wantLen)
			}
		})
	}

	for _, c := range []struct {
		name   string
		status int
		want   error
	}{
		{"AC-47/any 5xx is tried again (502)", http.StatusBadGateway, line.ErrPushFailed},
		{"AC-47/any 5xx is tried again (503)", http.StatusServiceUnavailable, line.ErrPushFailed},
		{"AC-47/any other refusal is refused (404)", http.StatusNotFound, line.ErrPushRefused},
		{"AC-47/any other refusal is refused (413)", http.StatusRequestEntityTooLarge, line.ErrPushRefused},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, got := fakeLINE(t, c.status)
			err := (&line.MessagingClient{Endpoint: srv.URL}).Push(ctx, pushToken, pushUser, pushKey, "x")
			if !errors.Is(err, c.want) {
				t.Fatalf("Push = %v, want %v", err, c.want)
			}
			other := line.ErrPushRefused
			if c.want == line.ErrPushRefused {
				other = line.ErrPushFailed
			}
			if errors.Is(err, other) {
				t.Errorf("Push = %v is both refused and failed", err)
			}
			if strings.Contains(err.Error(), pushToken) {
				t.Errorf("error %q carries the token", err)
			}
			if len(*got) != 1 {
				t.Errorf("LINE got %d pushes, want 1", len(*got))
			}
		})
	}

	for _, to := range []string{
		"",
		"U0123456789ABCDEF0123456789ABCDEF",  // upper-case hex
		"U0123456789abcdef0123456789abcde",   // 31 hex digits
		"U0123456789abcdef0123456789abcdef0", // 33 hex digits
		"C0123456789abcdef0123456789abcdef",  // a group, not a user
	} {
		t.Run(fmt.Sprintf("AC-47/malformed user ID %q is refused before LINE is asked", to), func(t *testing.T) {
			srv, got := fakeLINE(t, http.StatusOK)
			err := (&line.MessagingClient{Endpoint: srv.URL}).Push(ctx, pushToken, to, pushKey, "x")
			if !errors.Is(err, line.ErrPushRefused) || len(*got) != 0 {
				t.Errorf("Push = %v with %d requests, want ErrPushRefused and none", err, len(*got))
			}
		})
	}

	t.Run("AC-47/an empty endpoint pushes to LINE's push API", func(t *testing.T) {
		var url, method string
		c := &line.MessagingClient{HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			url, method = r.URL.String(), r.Method
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}, Request: r}, nil
		})}}
		if err := c.Push(ctx, pushToken, pushUser, pushKey, "x"); err != nil {
			t.Fatal(err)
		}
		if method != http.MethodPost || url != "https://api.line.me/v2/bot/message/push" {
			t.Errorf("push = %s %s, want POST https://api.line.me/v2/bot/message/push", method, url)
		}
	})

	t.Run("AC-47/a token that cannot be sent is not echoed in the error", func(t *testing.T) {
		srv, got := fakeLINE(t, http.StatusOK)
		bad := "secret-token\r\nX-Evil: 1"
		err := (&line.MessagingClient{Endpoint: srv.URL}).Push(ctx, bad, pushUser, pushKey, "x")
		if err == nil {
			t.Fatalf("Push with a header-breaking token = nil, want an error; LINE got %d pushes", len(*got))
		}
		if strings.Contains(err.Error(), "secret-token") {
			t.Errorf("error %q carries the token", err)
		}
	})

	t.Run("AC-47/a cancelled push is tried again without the token", func(t *testing.T) {
		srv, _ := fakeLINE(t, http.StatusOK)
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		err := (&line.MessagingClient{Endpoint: srv.URL}).Push(cctx, pushToken, pushUser, pushKey, "x")
		if !errors.Is(err, line.ErrPushFailed) || strings.Contains(err.Error(), pushToken) {
			t.Errorf("Push = %v, want ErrPushFailed without the token", err)
		}
	})
}

// The stand-in records every push, also those it fails, and is safe to use
// from many goroutines.
func TestAC47QALinetestMessengerConcurrent(t *testing.T) {
	m := &linetest.Messenger{Fail: func(p linetest.Push) error {
		if p.To == "Ufail" {
			return line.ErrPushRefused
		}
		return nil
	}}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			to := pushUser
			if i%2 == 0 {
				to = "Ufail"
			}
			err := m.Push(context.Background(), pushToken, to, fmt.Sprint(i), "x")
			if (to == "Ufail") != errors.Is(err, line.ErrPushRefused) {
				t.Errorf("push %d to %s = %v", i, to, err)
			}
		}(i)
	}
	wg.Wait()
	if n := len(m.Pushes()); n != 50 {
		t.Errorf("recorded %d pushes, want 50", n)
	}
	if n, f := len(m.To(pushUser)), len(m.To("Ufail")); n != 25 || f != 25 {
		t.Errorf("recorded %d and %d, want 25 each", n, f)
	}
	// Pushes returns a copy: changing it does not change the record.
	ps := m.Pushes()
	ps[0].Text = "changed"
	if m.Pushes()[0].Text == "changed" {
		t.Error("Pushes returned the record itself, not a copy")
	}
}
