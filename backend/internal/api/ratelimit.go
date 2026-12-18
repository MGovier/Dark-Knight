package api

import (
	"darkknight/internal/geo"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// RateLimiter is a sliding-window limiter keyed by client IP, with an
// optional global cap across all clients. A limit of 0 disables that check.
type RateLimiter struct {
	mu          sync.Mutex
	perIP       map[string][]time.Time
	global      []time.Time
	ipLimit     int
	globalLimit int
	window      time.Duration
	now         func() time.Time
}

func NewRateLimiter(ipLimit, globalLimit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		perIP:       make(map[string][]time.Time),
		ipLimit:     ipLimit,
		globalLimit: globalLimit,
		window:      window,
		now:         time.Now,
	}
}

// Allow records an event for ip and reports whether it is within the limits.
// Rejected attempts are not recorded.
func (rl *RateLimiter) Allow(ip string) bool {
	ip = limitKey(ip)
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	cutoff := now.Add(-rl.window)

	// Prune everything so the map can't grow without bound.
	rl.global = pruneOld(rl.global, cutoff)
	for k, v := range rl.perIP {
		if v = pruneOld(v, cutoff); len(v) == 0 {
			delete(rl.perIP, k)
		} else {
			rl.perIP[k] = v
		}
	}

	if rl.globalLimit > 0 && len(rl.global) >= rl.globalLimit {
		return false
	}
	if rl.ipLimit > 0 && len(rl.perIP[ip]) >= rl.ipLimit {
		return false
	}

	rl.global = append(rl.global, now)
	rl.perIP[ip] = append(rl.perIP[ip], now)
	return true
}

// limitKey is the key an address is rate limited under. IPv6 addresses are
// grouped by their /64: one home or server connection is usually given a
// whole /64, so limiting single addresses would let one client rotate through
// billions of them.
func limitKey(ip string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr.WithZone(""), 64).Masked().String()
	}
	return addr.String()
}

func pruneOld(times []time.Time, cutoff time.Time) []time.Time {
	var kept []time.Time
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	return kept
}

// IPResolver works out the real client IP for a request.
//
// The connecting peer is taken from Fly-Client-IP (set by Fly.io's edge,
// which overwrites any client-supplied value) or the TCP remote address.
// If that peer is a Cloudflare proxy, the client is taken from
// CF-Connecting-IP instead. That header is only trusted from Cloudflare
// addresses, so it can't be spoofed by hitting the Fly app directly.
// X-Forwarded-For is never used because clients can prepend to it.
type IPResolver struct {
	Cloudflare *geo.Allowlist // nil = don't trust CF-Connecting-IP
}

func (res *IPResolver) ClientIP(r *http.Request) string {
	ip, _ := res.Resolve(r)
	return ip
}

// Resolve returns the client IP and, for requests proxied by Cloudflare, the
// country Cloudflare geolocated them to (CF-IPCountry, e.g. "GB"). country is
// empty when the request didn't come via Cloudflare or Cloudflare doesn't know
// ("XX").
func (res *IPResolver) Resolve(r *http.Request) (ip, country string) {
	peer := res.peerIP(r)
	if res != nil && res.Cloudflare != nil && res.Cloudflare.Contains(peer) {
		ip = peer
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			ip = cf
		}
		country = strings.ToUpper(strings.TrimSpace(r.Header.Get("CF-IPCountry")))
		if country == "XX" {
			country = ""
		}
		return ip, country
	}
	return peer, ""
}

func (res *IPResolver) peerIP(r *http.Request) string {
	peer := strings.TrimSpace(r.Header.Get("Fly-Client-IP"))
	if peer == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		peer = host
	}
	return peer
}

// RateLimitMiddleware rejects requests that exceed rl, keyed by client IP.
func RateLimitMiddleware(ips *IPResolver, rl *RateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !rl.Allow(ips.ClientIP(r)) {
			httpError(w, "too many attempts, try again later", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
