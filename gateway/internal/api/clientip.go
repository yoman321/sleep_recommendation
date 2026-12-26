package api

import (
	"net/http"
	"net/netip"
	"strings"
)

// DefaultTrustedProxies are the peers whose X-Forwarded-For is read when
// Config.TrustedProxies is nil: loopback and private ranges. Safe because
// every published port is on 127.0.0.1, so only local processes and stack
// containers reach the gateway; Docker shows the edge as a bridge address
// (plans/public-api.md, D1).
var DefaultTrustedProxies = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("fc00::/7"),
}

// clientKey names the caller for the per-IP limits. The peer is the client
// unless it is trusted; then X-Forwarded-For is walked right to left and the
// first untrusted entry is the client, since only the entries our own
// proxies appended can be believed. An entry that does not parse ends the
// walk at the last trusted address. IPv6 is keyed by its /64, because one
// host often owns a whole /64. The key is never logged.
func clientKey(r *http.Request, trusted []netip.Prefix) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr // not ip:port, so no address to trust either
	}
	client := plainAddr(peer.Addr())
	if !isTrusted(client, trusted) {
		return addrKey(client)
	}
	var entries []string
	for _, line := range r.Header.Values("X-Forwarded-For") {
		entries = append(entries, strings.Split(line, ",")...)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := strings.TrimSpace(entries[i])
		if e == "" {
			continue
		}
		a, ok := parseForwarded(e)
		if !ok {
			break
		}
		client = a
		if !isTrusted(a, trusted) {
			break
		}
	}
	return addrKey(client)
}

// parseForwarded reads one X-Forwarded-For entry: an address, or an
// address with a port (IPv6 in brackets).
func parseForwarded(e string) (netip.Addr, bool) {
	if a, err := netip.ParseAddr(e); err == nil {
		return plainAddr(a), true
	}
	if ap, err := netip.ParseAddrPort(e); err == nil {
		return plainAddr(ap.Addr()), true
	}
	return netip.Addr{}, false
}

// plainAddr drops the zone and unmaps ::ffff:a.b.c.d, so a mapped address
// meets the IPv4 prefixes and keys as IPv4.
func plainAddr(a netip.Addr) netip.Addr {
	return a.WithZone("").Unmap()
}

func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func addrKey(a netip.Addr) string {
	if a.Is4() {
		return a.String()
	}
	return netip.PrefixFrom(a, 64).Masked().String()
}
