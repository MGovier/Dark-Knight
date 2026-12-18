package api

import (
	"darkknight/internal/hub"
	"darkknight/internal/ws"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

func NewRouter(h *hub.Hub, registry *ws.ClientRegistry, wsHandler *ws.Handler, handlers *Handlers) http.Handler {
	mux := http.NewServeMux()

	// Burst limits: creating is expensive, joining is cheap but limited so
	// game codes can't be brute-forced. A whole party may share one IP.
	createLimit := NewRateLimiter(5, 30, time.Minute)
	joinLimit := NewRateLimiter(30, 600, time.Minute)
	// WebSocket handshakes are checked against a game code and token, so
	// they're limited too, or they could be used to guess codes instead.
	wsLimit := NewRateLimiter(60, 0, time.Minute)

	// Reject cross-site requests to the API, so other sites can't make a
	// visitor's browser create or join games (using up their daily limit).
	csrf := http.NewCrossOriginProtection()
	api := func(limit *RateLimiter, fn http.HandlerFunc) http.Handler {
		return csrf.Handler(RequireJSON(APIRequestMiddleware(RateLimitMiddleware(handlers.IP, limit, fn))))
	}
	mux.Handle("POST /api/games", api(createLimit, handlers.CreateGame))
	mux.Handle("POST /api/games/join", api(joinLimit, handlers.JoinGame))
	mux.Handle("/ws", RateLimitMiddleware(handlers.IP, wsLimit, wsHandler))

	// Serve static frontend if the directory exists
	staticDir := "./static"
	if _, err := os.Stat(staticDir); err == nil {
		mux.Handle("/", staticHandler(staticDir))
	}

	return SecurityHeadersMiddleware(mux)
}

// staticTypes covers file types a frontend commonly ships that Go's built-in
// MIME table lacks, so they're served correctly without the system's
// mime.types (the distroless image has none).
var staticTypes = map[string]string{
	".ico":         "image/x-icon",
	".txt":         "text/plain; charset=utf-8",
	".webmanifest": "application/manifest+json",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
}

func init() {
	for ext, typ := range staticTypes {
		if err := mime.AddExtensionType(ext, typ); err != nil {
			panic(err)
		}
	}
}

// staticHandler serves the built frontend from dir. Paths that aren't a file
// (including directories, so their contents are never listed) get
// index.html, for client-side routing. Lookups go through an fs.FS, which
// refuses paths that would leave dir.
func staticHandler(dir string) http.Handler {
	root := os.DirFS(dir)
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if info, err := fs.Stat(root, name); err != nil || info.IsDir() {
			setStaticCacheHeaders(w, "/index.html")
			http.ServeFileFS(w, r, root, "index.html")
			return
		}
		setStaticCacheHeaders(w, r.URL.Path)
		files.ServeHTTP(w, r)
	})
}

// setStaticCacheHeaders lets browsers keep Vite's content-hashed assets
// forever, but makes them revalidate everything else (index.html above all),
// so a deploy reaches players on their next page load instead of whenever
// the browser's heuristic cache happens to expire.
func setStaticCacheHeaders(w http.ResponseWriter, urlPath string) {
	if strings.HasPrefix(urlPath, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
}
