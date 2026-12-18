package api

import (
	"mime"
	"net/http"
	"time"
)

// contentSecurityPolicy only allows the app's own scripts, styles and
// connections, and images from itself or data: URLs (drawings).
const contentSecurityPolicy = "default-src 'self'; " +
	"img-src 'self' data:; " +
	"connect-src 'self'; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// SecurityHeadersMiddleware sets browser security headers on every response.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// maxAPIBodyBytes caps JSON request bodies for the HTTP API.
const maxAPIBodyBytes = 4 * 1024

// apiTimeout bounds how long a client may take to send an API request body
// and read the response.
const apiTimeout = 10 * time.Second

// APIRequestMiddleware limits request body size and sets read/write
// deadlines, so slow or oversized API requests can't tie up the server.
// It's applied to the JSON API only, not the long-lived WebSocket.
func APIRequestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		deadline := time.Now().Add(apiTimeout)
		_ = rc.SetReadDeadline(deadline)
		_ = rc.SetWriteDeadline(deadline)
		r.Body = http.MaxBytesReader(w, r.Body, maxAPIBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// RequireJSON rejects requests whose body isn't declared as JSON. Browsers
// can only send a cross-site JSON content type after a CORS preflight, which
// this server never approves, so this stops other sites making a visitor's
// browser call the API (as does http.CrossOriginProtection, which relies on
// headers some older browsers don't send).
func RequireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mt != "application/json" {
			httpError(w, "content type must be application/json", http.StatusUnsupportedMediaType)
			return
		}
		next.ServeHTTP(w, r)
	})
}
