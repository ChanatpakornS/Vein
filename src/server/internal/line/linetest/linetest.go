// Package linetest stands in for LINE in tests: a Messenger that records
// what it is given and answers as the test says. No test reaches LINE.
package linetest

import (
	"context"
	"sync"
)

// Push is one message a Messenger was given.
type Push struct {
	Token, To, RetryKey, Text string
}

// Messenger records every push and answers each with Fail's error, if Fail
// is set, else nil. It is safe for concurrent use.
type Messenger struct {
	mu     sync.Mutex
	pushes []Push
	// Fail, if set, decides each push's answer; a push it fails is still
	// recorded.
	Fail func(p Push) error
}

// Push records the message and answers it.
func (m *Messenger) Push(_ context.Context, token, to, retryKey, text string) error {
	p := Push{Token: token, To: to, RetryKey: retryKey, Text: text}
	m.mu.Lock()
	m.pushes = append(m.pushes, p)
	fail := m.Fail
	m.mu.Unlock()
	if fail != nil {
		return fail(p)
	}
	return nil
}

// Pushes returns a copy of the pushes so far, in order.
func (m *Messenger) Pushes() []Push {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Push(nil), m.pushes...)
}

// To returns the pushes so far to LINE user to, in order.
func (m *Messenger) To(to string) []Push {
	var got []Push
	for _, p := range m.Pushes() {
		if p.To == to {
			got = append(got, p)
		}
	}
	return got
}
