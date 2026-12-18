package api

import (
	"crypto/subtle"
	"net/http"
)

// OriginAuthHeader carries the shared secret that a Cloudflare Transform Rule
// adds to every request it proxies to this server.
const OriginAuthHeader = "X-Origin-Auth"

// RequireCloudflareMiddleware rejects any request that didn't come through
// our Cloudflare zone, so the Fly app can't be reached directly (bypassing
// Cloudflare's country check, WAF and rate limiting).
//
// A request must come from a Cloudflare proxy address and carry the shared
// secret in OriginAuthHeader. The address check alone isn't enough: anyone
// can point their own Cloudflare zone or Worker at the Fly hostname, and
// their requests would also arrive from Cloudflare addresses. Only our zone's
// Transform Rule adds the secret.
//
// ips must have its Cloudflare ranges set; secret must not be empty.
func RequireCloudflareMiddleware(ips *IPResolver, secret string, next http.Handler) http.Handler {
	if ips == nil || ips.Cloudflare == nil || secret == "" {
		panic("api: RequireCloudflareMiddleware needs Cloudflare ranges and a secret")
	}
	want := []byte(secret)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get(OriginAuthHeader))
		if !ips.Cloudflare.Contains(ips.peerIP(r)) || subtle.ConstantTimeCompare(got, want) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
