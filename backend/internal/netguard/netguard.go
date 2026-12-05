// Package netguard rejects addresses that could be used for SSRF.
package netguard

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

var blocked = func() []netip.Prefix {
	var p []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23",
		"2001:db8::/32", "2002::/16", "fec0::/10",
	} {
		p = append(p, netip.MustParsePrefix(s))
	}
	return p
}()

// PublicAddr reports whether a is a globally routable unicast address.
// The torrent engine must also apply this at dial time, after DNS resolution.
func PublicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.Zone() != "" || !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range blocked {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// AllowedTracker performs the static (no DNS) checks on a tracker URL.
func AllowedTracker(raw string) bool {
	if len(raw) > 2048 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https", "udp", "ws", "wss":
	default:
		return false
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return false
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return PublicAddr(a)
	}
	// Single-label names resolve inside container networks.
	if !strings.Contains(host, ".") {
		return false
	}
	for _, s := range []string{".localhost", ".local", ".internal", ".home.arpa", ".lan"} {
		if strings.HasSuffix(host, s) {
			return false
		}
	}
	// Reject numeric forms such as 127.1 that some resolvers accept.
	last := host[strings.LastIndex(host, ".")+1:]
	if last == "" || (last[0] >= '0' && last[0] <= '9') {
		return false
	}
	return true
}

// FilterTrackers keeps allowed, unique trackers (at most limit).
func FilterTrackers(in []string, limit int) (kept []string, rejected int) {
	kept = []string{}
	seen := map[string]bool{}
	for _, t := range in {
		switch {
		case seen[t]:
		case len(kept) >= limit || !AllowedTracker(t):
			rejected++
		default:
			kept = append(kept, t)
		}
		seen[t] = true
	}
	return kept, rejected
}
