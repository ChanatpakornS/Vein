package addrlimit_test

import (
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
)

// AC-68: the client's address is the peer's, unless the peer is a trusted
// proxy; then it is the right-most address in X-Forwarded-For that is not
// a trusted proxy, so a client cannot choose the address it is counted
// under by writing the header itself.
func TestAC68TheClientAddressBelievesOnlyTrustedProxies(t *testing.T) {
	proxies, err := addrlimit.ParseTrusted("10.0.0.0/8, 2001:db8:ffff::1")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		peer    string
		xff     []string
		trusted bool
		want    string
	}{
		{"no proxy trusted: the peer, whatever the header says", "203.0.113.7:51234", []string{"198.51.100.1"}, false, "203.0.113.7"},
		{"a peer that is not a trusted proxy: the peer", "203.0.113.7:51234", []string{"198.51.100.1"}, true, "203.0.113.7"},
		{"a trusted proxy: the address it was connected from", "10.0.0.1:443", []string{"203.0.113.7"}, true, "203.0.113.7"},
		{"a client's own header is ignored", "10.0.0.1:443", []string{"198.51.100.1, 192.0.2.99, 203.0.113.7"}, true, "203.0.113.7"},
		{"a chain of trusted proxies", "10.0.0.1:443", []string{"198.51.100.1, 203.0.113.7, 10.0.0.2"}, true, "203.0.113.7"},
		{"several header lines are one list", "10.0.0.1:443", []string{"198.51.100.1", "203.0.113.7", "10.0.0.2"}, true, "203.0.113.7"},
		{"a trusted proxy with no header", "10.0.0.1:443", nil, true, "10.0.0.1"},
		{"only trusted proxies in the header", "10.0.0.1:443", []string{"10.0.0.3, 10.0.0.2"}, true, "10.0.0.3"},
		{"a word that is not an address stops at the last proxy", "10.0.0.1:443", []string{"203.0.113.7, unknown, 10.0.0.2"}, true, "10.0.0.2"},
		{"an address with a port", "10.0.0.1:443", []string{"203.0.113.7:61000"}, true, "203.0.113.7"},
		{"IPv6 in brackets with a port", "10.0.0.1:443", []string{"[2001:db8::7]:61000"}, true, "2001:db8::7"},
		{"IPv6 bare", "[2001:db8:ffff::1]:443", []string{"2001:db8::7"}, true, "2001:db8::7"},
		{"an IPv4-mapped peer", "[::ffff:10.0.0.1]:443", []string{"203.0.113.7"}, true, "203.0.113.7"},
	}
	for _, tc := range tests {
		t.Run("AC-68/"+tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/session", nil)
			r.RemoteAddr = tc.peer
			for _, line := range tc.xff {
				r.Header.Add("X-Forwarded-For", line)
			}
			var trusted []netip.Prefix
			if tc.trusted {
				trusted = proxies
			}
			if got := addrlimit.ClientAddr(r, trusted); got != netip.MustParseAddr(tc.want) {
				t.Errorf("ClientAddr = %v, want %s", got, tc.want)
			}
		})
	}
}

// AC-68: the trusted proxies are a list of addresses and prefixes; a bad
// item is named by its position, never quoted.
func TestAC68TheTrustedProxiesAreAddressesAndPrefixes(t *testing.T) {
	got, err := addrlimit.ParseTrusted(" 10.1.2.3/8 ,192.0.2.10, 2001:db8::/32,::ffff:192.0.2.11 ")
	want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.10/32"),
		netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("192.0.2.11/32")}
	if err != nil || len(got) != len(want) {
		t.Fatalf("ParseTrusted = %v, %v; want %v", got, err, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d = %v, want %v", i+1, got[i], want[i])
		}
	}
	if got, err := addrlimit.ParseTrusted("  "); err != nil || got != nil {
		t.Errorf("an empty list = %v, %v; want none trusted", got, err)
	}
	for _, tc := range []struct{ list, want string }{
		{"10.0.0.1,s3cret.example", "item 2 is not an IP address or a CIDR prefix"},
		{"10.0.0.1,,10.0.0.2", "item 2 is not an IP address or a CIDR prefix"},
		{"10.0.0.0/33", "item 1 is not an IP address or a CIDR prefix"},
		{"fe80::1%eth0", "item 1 is not an IP address or a CIDR prefix"},
	} {
		_, err := addrlimit.ParseTrusted(tc.list)
		if err == nil || err.Error() != tc.want || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("ParseTrusted(%q) = %v, want %q", tc.list, err, tc.want)
		}
	}
}

// AC-68: an IPv4-mapped prefix would never match a hop, which is read as
// its IPv4 address, so it is refused rather than silently trusting none.
func TestAC68AnIPv4MappedTrustedPrefixIsRefused(t *testing.T) {
	for _, tc := range []struct{ list, want string }{
		{"::ffff:10.0.0.0/104", "item 1 is an IPv4-mapped prefix; write the IPv4 prefix"},
		{"192.0.2.1, ::ffff:192.0.2.0/120", "item 2 is an IPv4-mapped prefix; write the IPv4 prefix"},
		{"::ffff:192.0.2.11/128", "item 1 is an IPv4-mapped prefix; write the IPv4 prefix"},
	} {
		if _, err := addrlimit.ParseTrusted(tc.list); err == nil || err.Error() != tc.want {
			t.Errorf("ParseTrusted(%q) = %v, want %q", tc.list, err, tc.want)
		}
	}
}
