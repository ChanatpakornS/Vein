package pdpa_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// syncBuffer is a bytes.Buffer safe for the anonymiser's goroutine to write
// while the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// AC-61: the anonymiser logs how many it erased and a lister's failure, and
// carries on past a lister that returns an error, not only one that panics;
// it leaves a person not yet a year deactivated in the organisation it runs
// in.
func TestAC61TheAnonymiserLogsAndCarriesOnPastAnError(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	f.deactivate(t, f.ann)
	var logs syncBuffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	failure := errors.New("listing organisations failed")
	var calls atomic.Int32
	due := func(ctx context.Context, now time.Time) ([]string, error) {
		if calls.Add(1) == 1 {
			return nil, failure
		}
		return []string{f.org.ID}, nil
	}

	t.Run("AC-61/a day short of a year, the anonymiser erases no one", func(t *testing.T) {
		short := func() time.Time { return time.Now().AddDate(1, 0, -1) }
		var shortCalls atomic.Int32
		dueShort := func(ctx context.Context, now time.Time) ([]string, error) {
			shortCalls.Add(1)
			return []string{f.org.ID}, nil
		}
		sctx, scancel := context.WithCancel(context.Background())
		wait := pdpa.StartAnonymiser(sctx, pool, 5*time.Millisecond, short, dueShort, log)
		deadline := time.Now().Add(5 * time.Second)
		for shortCalls.Load() < 3 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		scancel()
		wait()
		if shortCalls.Load() < 3 {
			t.Fatalf("the anonymiser ran %d rounds, want at least 3", shortCalls.Load())
		}
		if n := f.count(t, "SELECT count(*) FROM persons WHERE id = $1 AND erased_at IS NOT NULL"); n != 0 {
			t.Error("Ann was erased a day short of a year after her deactivation")
		}
	})

	t.Run("AC-61/a year on, it logs the error, then erases and logs the count", func(t *testing.T) {
		yearOn := func() time.Time { return time.Now().AddDate(1, 0, 1) }
		wait := pdpa.StartAnonymiser(ctx, pool, 10*time.Millisecond, yearOn, due, log)
		deadline := time.Now().Add(5 * time.Second)
		for f.count(t, "SELECT count(*) FROM persons WHERE id = $1 AND erased_at IS NOT NULL") == 0 {
			if time.Now().After(deadline) {
				cancel()
				wait()
				t.Fatal("the anonymiser did not erase Ann after a failed round")
			}
			time.Sleep(10 * time.Millisecond)
		}
		// The count is logged after the round's commit; give it a moment.
		for !strings.Contains(logs.String(), "count=1") && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
		wait()
		out := logs.String()
		if !strings.Contains(out, "level=ERROR") || !strings.Contains(out, failure.Error()) {
			t.Errorf("logs = %q, want the lister's failure logged as an error", out)
		}
		if !strings.Contains(out, "pdpa: anonymised people") || !strings.Contains(out, "count=1") {
			t.Errorf("logs = %q, want how many it erased: 1", out)
		}
		if strings.Count(out, "count=") != 1 {
			t.Errorf("logs = %q, want the count logged once, for the round that erased someone", out)
		}
	})
}
