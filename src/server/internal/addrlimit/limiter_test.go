package addrlimit_test

import (
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
)

var t0 = time.Date(2026, 10, 18, 7, 0, 0, 0, time.UTC)

// failN counts n failures from addr at now and reports which of them, from
// 1, brought it to the limit; 0 if none did.
func failN(l *addrlimit.Limiter, addr netip.Addr, now time.Time, n int) int {
	reachedAt := 0
	for i := 1; i <= n; i++ {
		if _, reached := l.Fail(addr, now); reached {
			reachedAt = i
		}
	}
	return reachedAt
}

// AC-68: an address that passes the limit within the window is refused,
// whatever it tries next, until the window that began at its first
// failure ends; then it starts again.
func TestAC68ALimiterRefusesAnAddressUntilTheWindowEnds(t *testing.T) {
	ward := netip.MustParseAddr("203.0.113.7")
	l := addrlimit.New(3, 15*time.Minute)

	t.Run("AC-68/failures under the limit are not refused", func(t *testing.T) {
		if at := failN(l, ward, t0, 2); at != 0 {
			t.Errorf("failure %d reached the limit of 3", at)
		}
		if _, refused := l.Refused(ward, t0.Add(time.Minute)); refused {
			t.Error("refused after 2 failures, under the limit of 3")
		}
	})
	t.Run("AC-68/the failure that reaches the limit says so, once, and until when", func(t *testing.T) {
		until, reached := l.Fail(ward, t0.Add(10*time.Minute))
		if !reached || !until.Equal(t0.Add(15*time.Minute)) {
			t.Errorf("third failure = %v, %v; want the limit reached until the window's end, %v", until, reached, t0.Add(15*time.Minute))
		}
		if _, reached := l.Fail(ward, t0.Add(11*time.Minute)); reached {
			t.Error("a failure past the limit reported reaching it again")
		}
	})
	t.Run("AC-68/the address is refused until the window ends", func(t *testing.T) {
		for _, at := range []time.Duration{11 * time.Minute, 15*time.Minute - time.Nanosecond} {
			until, refused := l.Refused(ward, t0.Add(at))
			if !refused || !until.Equal(t0.Add(15*time.Minute)) {
				t.Errorf("at +%v: Refused = %v, %v; want refused until %v", at, until, refused, t0.Add(15*time.Minute))
			}
		}
	})
	t.Run("AC-68/when the window ends the address starts again", func(t *testing.T) {
		if _, refused := l.Refused(ward, t0.Add(15*time.Minute)); refused {
			t.Error("refused at the window's end")
		}
		if at := failN(l, ward, t0.Add(16*time.Minute), 3); at != 3 {
			t.Errorf("in the new window, failure %d reached the limit; want the third", at)
		}
	})
}

// AC-68: each network counts apart: another address, and another IPv6
// /64, is not refused for this one's failures; one /64 counts as one, and
// an IPv4-mapped IPv6 address as its IPv4 address.
func TestAC68EachNetworkCountsApart(t *testing.T) {
	tests := []struct {
		name          string
		failing, same string
		other         string
	}{
		{"IPv4", "203.0.113.7", "203.0.113.7", "203.0.113.8"},
		{"IPv6 in one /64", "2001:db8:1:2::10", "2001:db8:1:2:ffff::1", "2001:db8:1:3::10"},
		{"IPv4 mapped in IPv6", "::ffff:203.0.113.7", "203.0.113.7", "::ffff:203.0.113.9"},
	}
	for _, tc := range tests {
		t.Run("AC-68/"+tc.name, func(t *testing.T) {
			l := addrlimit.New(2, time.Hour)
			failN(l, netip.MustParseAddr(tc.failing), t0, 2)
			if _, refused := l.Refused(netip.MustParseAddr(tc.same), t0); !refused {
				t.Errorf("%s not refused after %s's failures; want them counted as one", tc.same, tc.failing)
			}
			if _, refused := l.Refused(netip.MustParseAddr(tc.other), t0); refused {
				t.Errorf("%s refused for %s's failures", tc.other, tc.failing)
			}
		})
	}
}

// AC-68: the limiter's memory is bounded. When it is full of live windows
// a new address is not counted, while those counted stay refused; a
// window that ended makes room.
func TestAC68TheLimiterTracksABoundedNumberOfAddresses(t *testing.T) {
	l := addrlimit.New(1, time.Minute)
	addrlimit.SetMaxTracked(l, 2)
	a, b, c := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2"), netip.MustParseAddr("192.0.2.3")
	l.Fail(a, t0)
	l.Fail(b, t0)
	t.Run("AC-68/a new address is not counted while the table is full", func(t *testing.T) {
		if _, reached := l.Fail(c, t0); reached {
			t.Error("a third address was counted in a table of 2")
		}
		if _, refused := l.Refused(c, t0); refused {
			t.Error("the uncounted address is refused")
		}
		if _, refused := l.Refused(a, t0); !refused {
			t.Error("a counted address is no longer refused")
		}
	})
	t.Run("AC-68/an ended window makes room", func(t *testing.T) {
		if _, reached := l.Fail(c, t0.Add(time.Minute)); !reached {
			t.Error("the third address is not counted after the others' windows ended")
		}
		if n := addrlimit.Tracked(l); n != 1 {
			t.Errorf("%d addresses tracked, want the ended ones dropped and 1 left", n)
		}
	})
}

// AC-68: failures that arrive at the same time are each counted, and
// exactly one of them reaches the limit.
func TestAC68ConcurrentFailuresAreEachCounted(t *testing.T) {
	l := addrlimit.New(50, time.Minute)
	ward := netip.MustParseAddr("203.0.113.7")
	var wg sync.WaitGroup
	var mu sync.Mutex
	reached := 0
	for range 100 {
		wg.Go(func() {
			if _, r := l.Fail(ward, t0); r {
				mu.Lock()
				reached++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if _, refused := l.Refused(ward, t0); !refused || reached != 1 {
		t.Errorf("after 100 concurrent failures: refused %v, the limit reached %d times; want refused, reached once", refused, reached)
	}
}

func TestNewRefusesALimitOrWindowThatIsNotPositive(t *testing.T) {
	for _, tc := range []struct {
		limit  int
		window time.Duration
	}{{0, time.Minute}, {1, 0}, {-1, -time.Minute}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("New(%d, %v) did not panic", tc.limit, tc.window)
				}
			}()
			addrlimit.New(tc.limit, tc.window)
		}()
	}
}
