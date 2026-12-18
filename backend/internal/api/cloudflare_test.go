package api

import (
	"darkknight/internal/geo"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func testCloudflareResolver(t *testing.T) *IPResolver {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cf.txt")
	if err := os.WriteFile(path, []byte("173.245.48.0/20\n2400:cb00::/32\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cf, err := geo.LoadFiles(path)
	if err != nil {
		t.Fatal(err)
	}
	return &IPResolver{Cloudflare: cf}
}

func TestRequireCloudflareMiddleware(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := RequireCloudflareMiddleware(testCloudflareResolver(t), secret, ok)

	tests := []struct {
		name   string
		peer   string // Fly-Client-IP; empty = use the connection address
		auth   string
		method string
		path   string
		want   int
	}{
		{"cloudflare with secret", "173.245.48.1", secret, "GET", "/", http.StatusNoContent},
		{"cloudflare IPv6 with secret", "2400:cb00::1", secret, "GET", "/", http.StatusNoContent},
		{"cloudflare with secret, API", "173.245.48.1", secret, "POST", "/api/games", http.StatusNoContent},
		{"cloudflare with secret, websocket", "173.245.48.1", secret, "GET", "/ws", http.StatusNoContent},
		{"cloudflare without secret", "173.245.48.1", "", "GET", "/", http.StatusForbidden},
		{"cloudflare with wrong secret", "173.245.48.1", secret + "x", "GET", "/", http.StatusForbidden},
		{"cloudflare with secret prefix", "173.245.48.1", secret[:16], "GET", "/", http.StatusForbidden},
		{"direct with secret", "203.0.113.7", secret, "GET", "/", http.StatusForbidden},
		{"direct without secret", "203.0.113.7", "", "POST", "/api/games", http.StatusForbidden},
		{"loopback with secret", "", secret, "GET", "/", http.StatusForbidden},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.peer != "" {
				r.Header.Set("Fly-Client-IP", tc.peer)
			}
			if tc.auth != "" {
				r.Header.Set(OriginAuthHeader, tc.auth)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Errorf("status = %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestRequireCloudflareMiddleware_PanicsWithoutConfig(t *testing.T) {
	ok := http.NotFoundHandler()
	for name, fn := range map[string]func(){
		"no ranges": func() { RequireCloudflareMiddleware(&IPResolver{}, "secret", ok) },
		"no secret": func() { RequireCloudflareMiddleware(testCloudflareResolver(t), "", ok) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("expected a panic")
				}
			}()
			fn()
		})
	}
}
