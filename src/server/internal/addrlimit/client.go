package addrlimit

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// ClientAddr returns the network address of the client that sent r: the
// peer that connected, from r.RemoteAddr, unless the peer is in trusted, a
// proxy in front of Vein. Then it is the right-most address in
// X-Forwarded-For that is not in trusted. Each proxy appends the address
// it was connected from, so the addresses right of that one were written
// by trusted proxies, and any left of it by the client, who can write
// anything, and are never read. A trusted peer whose X-Forwarded-For names
// only trusted proxies, or is missing, is the client; a word there that is
// not an address stops the reading at the last trusted proxy before it.
// With trusted empty, X-Forwarded-For is never read. The zero Addr comes
// only from a RemoteAddr that is not an address, which net/http never sets.
func ClientAddr(r *http.Request, trusted []netip.Prefix) netip.Addr {
	client := parseHop(r.RemoteAddr)
	if !isTrusted(client, trusted) {
		return client
	}
	hops := forwardedFor(r.Header)
	for i := len(hops) - 1; i >= 0; i-- {
		hop := parseHop(hops[i])
		if !hop.IsValid() {
			return client
		}
		if !isTrusted(hop, trusted) {
			return hop
		}
		client = hop
	}
	return client
}

// forwardedFor returns the addresses of every X-Forwarded-For line of h,
// in order, as one list.
func forwardedFor(h http.Header) []string {
	var hops []string
	for _, line := range h.Values("X-Forwarded-For") {
		for hop := range strings.SplitSeq(line, ",") {
			hops = append(hops, strings.TrimSpace(hop))
		}
	}
	return hops
}

// parseHop returns the IP address s names, with or without a port, an
// IPv6 address in brackets or not; and the zero Addr if it names none. An
// IPv4-mapped IPv6 address is returned as its IPv4 address.
func parseHop(s string) netip.Addr {
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap()
	}
	if a, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")); err == nil {
		return a.Unmap()
	}
	return netip.Addr{}
}

// isTrusted reports whether a is a valid address in one of trusted.
func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	if !a.IsValid() {
		return false
	}
	a = a.WithZone("")
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ParseTrusted reads list, the proxies whose X-Forwarded-For ClientAddr
// believes: IP addresses and CIDR prefixes, such as 10.0.0.0/8, separated
// by commas, with any spaces around each. An empty list trusts none. An
// item that is neither returns an error naming its position, never the
// item. An IPv4-mapped address is read as its IPv4 address, as hops are;
// an IPv4-mapped prefix, such as ::ffff:10.0.0.0/104, would match no hop,
// so it is refused the same way.
func ParseTrusted(list string) ([]netip.Prefix, error) {
	if strings.TrimSpace(list) == "" {
		return nil, nil
	}
	var trusted []netip.Prefix
	for i, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		p, err := netip.ParsePrefix(item)
		if err == nil && p.Addr().Is4In6() {
			return nil, fmt.Errorf("item %d is an IPv4-mapped prefix; write the IPv4 prefix", i+1)
		}
		if err != nil {
			a, aerr := netip.ParseAddr(item)
			if aerr != nil || a.Zone() != "" {
				return nil, fmt.Errorf("item %d is not an IP address or a CIDR prefix", i+1)
			}
			a = a.Unmap()
			p = netip.PrefixFrom(a, a.BitLen())
		}
		trusted = append(trusted, p.Masked())
	}
	return trusted, nil
}
