package addrlimit_test

import (
	"fmt"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
)

// AC-68 (QA): the window is fixed from the first failure. Later failures
// do not extend it, and a failure at the exact end starts a fresh window
// counted from 1.
func TestAC68QAWindowIsFixedFromTheFirstFailure(t *testing.T) {
	a := netip.MustParseAddr("198.51.100.20")
	l := addrlimit.New(2, 10*time.Minute)

	t.Run("AC-68/later failures do not move the window's end", func(t *testing.T) {
		if until, _ := l.Fail(a, t0); !until.Equal(t0.Add(10 * time.Minute)) {
			t.Errorf("first failure until %v, want %v", until, t0.Add(10*time.Minute))
		}
		until, reached := l.Fail(a, t0.Add(9*time.Minute))
		if !reached || !until.Equal(t0.Add(10*time.Minute)) {
			t.Errorf("second failure = %v, %v; want reached until %v", until, reached, t0.Add(10*time.Minute))
		}
	})
	t.Run("AC-68/a failure exactly at the window's end begins a new window", func(t *testing.T) {
		end := t0.Add(10 * time.Minute)
		until, reached := l.Fail(a, end)
		if reached || !until.Equal(end.Add(10*time.Minute)) {
			t.Errorf("failure at the end = %v, %v; want a new window until %v, not reached", until, reached, end.Add(10*time.Minute))
		}
		if _, refused := l.Refused(a, end); refused {
			t.Error("refused after one failure in the new window")
		}
	})
	t.Run("AC-68/IPv6 outside the /64 is a different key, inside it the same", func(t *testing.T) {
		l := addrlimit.New(1, time.Minute)
		l.Fail(netip.MustParseAddr("2001:db8:0:1:aaaa::1"), t0)
		if _, refused := l.Refused(netip.MustParseAddr("2001:db8:0:1:ffff:ffff:ffff:ffff"), t0); !refused {
			t.Error("an address in the same /64 is not refused")
		}
		if _, refused := l.Refused(netip.MustParseAddr("2001:db8:0:0:ffff:ffff:ffff:ffff"), t0); refused {
			t.Error("an address in the neighbouring /64 is refused")
		}
		if _, refused := l.Refused(netip.MustParseAddr("fe80::1%eth0"), t0); refused {
			t.Error("an unrelated link-local address is refused")
		}
	})
}

// AC-68 (QA): when the table is full, only ended windows are dropped; live
// ones keep counting and stay refused.
func TestAC68QAAFullTableDropsOnlyEndedWindows(t *testing.T) {
	l := addrlimit.New(2, time.Minute)
	addrlimit.SetMaxTracked(l, 3)
	old := netip.MustParseAddr("192.0.2.1")
	live1 := netip.MustParseAddr("192.0.2.2")
	live2 := netip.MustParseAddr("192.0.2.3")
	l.Fail(old, t0)
	l.Fail(live1, t0.Add(30*time.Second))
	l.Fail(live1, t0.Add(30*time.Second))
	l.Fail(live2, t0.Add(30*time.Second))

	now := t0.Add(time.Minute) // old has ended, live1 and live2 have not
	n1, n2 := netip.MustParseAddr("192.0.2.4"), netip.MustParseAddr("192.0.2.5")
	if until, _ := l.Fail(n1, now); until.IsZero() {
		t.Fatal("a new address was not counted although an ended window could be dropped")
	}
	if got := addrlimit.Tracked(l); got != 3 {
		t.Errorf("tracked %d, want 3 (ended window dropped, live ones kept)", got)
	}
	if _, refused := l.Refused(live1, now); !refused {
		t.Error("a live refused address lost its count when the table was pruned")
	}
	if _, reached := l.Fail(live2, now); !reached {
		t.Error("a live address under the limit lost its count when the table was pruned")
	}
	if until, reached := l.Fail(n2, now); reached || !until.IsZero() {
		t.Errorf("a new address was counted in a full table of live windows: %v, %v", until, reached)
	}
	if got := addrlimit.Tracked(l); got != 3 {
		t.Errorf("tracked %d, want the bound of 3", got)
	}
}

// AC-68 (QA): a client cannot choose its key by writing X-Forwarded-For.
func TestAC68QAClientCannotSpoofItsAddress(t *testing.T) {
	none, err := addrlimit.ParseTrusted("")
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := addrlimit.ParseTrusted("10.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		peer    string
		xff     []string
		trusted []netip.Prefix
		want    string
	}{
		{"no proxy trusted: a private peer's header is ignored", "10.0.0.1:443", []string{"198.51.100.1"}, none, "10.0.0.1"},
		{"no proxy trusted: many headers ignored", "203.0.113.7:5000", []string{"10.0.0.1", "198.51.100.1, 192.0.2.1"}, none, "203.0.113.7"},
		{"untrusted peer naming a trusted proxy in its header", "203.0.113.7:5000", []string{"10.0.0.1"}, proxy, "203.0.113.7"},
		{"client writes a trusted proxy address left of its own", "10.0.0.1:443", []string{"10.0.0.1, 203.0.113.7"}, proxy, "203.0.113.7"},
		{"a malformed hop right of everything stops at the peer", "10.0.0.1:443", []string{"198.51.100.1, garbage"}, proxy, "10.0.0.1"},
		{"an empty hop stops at the peer", "10.0.0.1:443", []string{"198.51.100.1, "}, proxy, "10.0.0.1"},
		{"an IPv4-mapped hop is its IPv4 address", "10.0.0.1:443", []string{"::ffff:203.0.113.7"}, proxy, "203.0.113.7"},
	}
	for _, tc := range tests {
		t.Run("AC-68/"+tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/session", nil)
			r.RemoteAddr = tc.peer
			for _, line := range tc.xff {
				r.Header.Add("X-Forwarded-For", line)
			}
			if got := addrlimit.ClientAddr(r, tc.trusted); got != netip.MustParseAddr(tc.want) {
				t.Errorf("ClientAddr = %v, want %s", got, tc.want)
			}
		})
	}
}

// AC-68 (QA): ParseTrusted refuses junk, naming the position only.
func TestAC68QAParseTrustedRefusesJunk(t *testing.T) {
	for i, list := range []string{"10.0.0.1/", "10.0.0.256", "10.0.0.0/8/8", "abc", "10.0.0.1 10.0.0.2", "[2001:db8::1]", "10.0.0.1:443"} {
		t.Run(fmt.Sprintf("AC-68/junk %d", i), func(t *testing.T) {
			if _, err := addrlimit.ParseTrusted(list); err == nil {
				t.Errorf("ParseTrusted(%q) accepted junk", list)
			}
		})
	}
}
