// Package addrlimit slows password spraying, one password tried across
// many staff IDs (AC-68). A Limiter counts the failed sign-ins from each
// client network address, whatever staff IDs they named, and refuses the
// address once it has had its limit within a window, until the window
// ends. ClientAddr finds the address of a request's client, believing
// X-Forwarded-For only from a trusted proxy.
//
// The counts live in the server's memory: a restart forgets them, and two
// servers would count apart. Vein runs as one server (src/deploy).
package addrlimit

import (
	"net/netip"
	"sync"
	"time"
)

// The defaults of the server's limit. A ward, or a whole hospital, may
// reach Vein from one NAT address, so the limit is far above the mistyped
// passwords of its staff in one window, and far below a spray's pace: 400
// guesses an hour from one address at most.
const (
	DefaultLimit  = 100
	DefaultWindow = 15 * time.Minute
)

// maxTracked is the most addresses a Limiter counts at once, about 10 MB of
// memory. When every one of them is in a live window, a new address is not
// counted until a window ends: whoever has that many addresses is beyond a
// limit per address, and each person's own lockout still holds.
const maxTracked = 100_000

// Limiter counts failed sign-ins per client network address. Its methods
// may be called at the same time.
type Limiter struct {
	limit  int
	window time.Duration
	max    int

	mu   sync.Mutex
	seen map[netip.Prefix]count
}

// count is one address's failures in its window, which began at start.
type count struct {
	start    time.Time
	failures int
}

// New returns a Limiter that refuses an address once it has had limit
// failed sign-ins within window, from the first of them until the window
// ends. It panics unless limit and window are positive, a wiring bug.
func New(limit int, window time.Duration) *Limiter {
	if limit < 1 || window <= 0 {
		panic("addrlimit.New: limit and window must be positive")
	}
	return &Limiter{limit: limit, window: window, max: maxTracked, seen: map[netip.Prefix]count{}}
}

// Refused reports whether a sign-in from addr is refused at now, and if so
// until when. It does not count: Fail does, later. Sign-ins from addr in
// flight together are all checked before any of them is counted, so a
// burst can pass the limit by the number of them.
func (l *Limiter) Refused(addr netip.Addr, now time.Time) (until time.Time, refused bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.live(key(addr), now)
	if !ok || c.failures < l.limit {
		return time.Time{}, false
	}
	return c.start.Add(l.window), true
}

// Fail counts a failed sign-in from addr at now. It reports whether this
// failure is the one that brought addr to the limit, and until when addr
// is then refused, so a caller can log the moment once.
func (l *Limiter) Fail(addr netip.Addr, now time.Time) (until time.Time, reached bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := key(addr)
	c, ok := l.live(k, now)
	if !ok {
		if len(l.seen) >= l.max {
			l.prune(now)
		}
		if len(l.seen) >= l.max {
			return time.Time{}, false
		}
		c = count{start: now}
	}
	c.failures++
	l.seen[k] = c
	return c.start.Add(l.window), c.failures == l.limit
}

// live returns k's count if its window has not ended at now, and deletes
// it if it has.
func (l *Limiter) live(k netip.Prefix, now time.Time) (count, bool) {
	c, ok := l.seen[k]
	if ok && !now.Before(c.start.Add(l.window)) {
		delete(l.seen, k)
		return count{}, false
	}
	return c, ok
}

// prune deletes every count whose window has ended at now.
func (l *Limiter) prune(now time.Time) {
	for k, c := range l.seen {
		if !now.Before(c.start.Add(l.window)) {
			delete(l.seen, k)
		}
	}
}

// key returns the network addr is counted under: an IPv4 address itself,
// an IPv4-mapped IPv6 address as its IPv4 address, and any other IPv6
// address as its /64, which a provider gives one home or host whole. The
// zero Addr, which no request over TCP has, is one key of its own.
func key(addr netip.Addr) netip.Prefix {
	addr = addr.Unmap().WithZone("")
	if !addr.IsValid() {
		return netip.Prefix{}
	}
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	p, _ := addr.Prefix(bits) // never fails: bits fits a valid addr of either family
	return p
}
