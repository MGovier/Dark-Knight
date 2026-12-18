package api

import (
	"context"
	"darkknight/internal/ws"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestLimitKey_GroupsIPv6By64(t *testing.T) {
	tests := map[string]string{
		"203.0.113.7":                 "203.0.113.7",
		"::ffff:203.0.113.7":          "203.0.113.7",
		"2001:db8:1:2:aaaa::1":        "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff:ffff::abc": "2001:db8:1:2::/64",
		"not an ip":                   "not an ip",
	}
	for in, want := range tests {
		if got := limitKey(in); got != want {
			t.Errorf("limitKey(%q) = %q, want %q", in, got, want)
		}
	}

	rl := NewRateLimiter(1, 0, time.Minute)
	if !rl.Allow("2001:db8::1") || rl.Allow("2001:db8::2") {
		t.Error("addresses in one /64 should share a limit")
	}
}

func TestAPI_RejectsNonJSONAndCrossSite(t *testing.T) {
	srv, _ := newTestServer(t, nil)

	resp, err := http.Post(srv.URL+"/api/games", "text/plain", strings.NewReader(`{"playerName":"A"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: status = %d, want 415", resp.StatusCode)
	}

	req, _ := http.NewRequest("POST", srv.URL+"/api/games", strings.NewReader(`{"playerName":"A"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://evil.example")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site: status = %d, want 403", resp.StatusCode)
	}
}

func TestJoinGame_FullGameRejected(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	g := createGame(t, srv.URL)
	for i := 1; i < 8; i++ {
		post(t, srv.URL+"/api/games/join", `{"code":"`+g.Code+`","playerName":"P"}`)
	}
	resp := post(t, srv.URL+"/api/games/join", `{"code":"`+g.Code+`","playerName":"P"}`)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("status = %d, want 409", resp.StatusCode)
	}
}

// The handshake must not reveal whether a game code exists.
func TestWebSocket_InvalidSessionLooksTheSame(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	g := createGame(t, srv.URL)
	for _, tt := range []struct{ token, code string }{
		{"wrong", g.Code},
		{"wrong", "ZZZZZ"},
		{"", g.Code},
	} {
		conn, _, err := dialWS(srv.URL, tt.token, tt.code, "")
		if err != nil {
			t.Fatalf("token=%q code=%q: dial: %v", tt.token, tt.code, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _, err = conn.Read(ctx)
		cancel()
		var ce websocket.CloseError
		if !errors.As(err, &ce) || ce.Code != websocket.StatusPolicyViolation || ce.Reason != ws.InvalidSession {
			t.Errorf("token=%q code=%q: want policy-violation close %q, got %v", tt.token, tt.code, ws.InvalidSession, err)
		}
		conn.CloseNow()
	}
}

// A player whose connection drops can reconnect with the same token and
// carry on in the game.
func TestWebSocket_Reconnect(t *testing.T) {
	srv, h := newTestServer(t, nil)
	g := createGame(t, srv.URL)
	first, _, err := dialWS(srv.URL, g.Token, g.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	readUntil(t, first, "state")
	first.CloseNow()
	time.Sleep(100 * time.Millisecond)

	if game := h.Hub.GetGame(g.Code); game == nil || game.FindPlayerByToken(g.Token) == nil {
		t.Fatal("player was removed as soon as their connection dropped")
	}
	second, _, err := dialWS(srv.URL, g.Token, g.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer second.CloseNow()
	readUntil(t, second, "state")
}

func TestWebSocket_RateLimited(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	for i := 0; i < 70; i++ {
		_, resp, _ := dialWS(srv.URL, "x", "ZZZZZ", "")
		if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
			if i < 60 {
				t.Fatalf("limited after %d attempts", i)
			}
			return
		}
	}
	t.Error("WebSocket handshakes were never rate limited")
}

func readUntil(t *testing.T, c *websocket.Conn, typ string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %s: %v", typ, err)
		}
		var m struct{ Type string }
		json.Unmarshal(data, &m)
		if m.Type == typ {
			return
		}
	}
}

func TestWebSocket_KickedPlayerDisconnected(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	g := createGame(t, srv.URL)
	resp := post(t, srv.URL+"/api/games/join", `{"code":"`+g.Code+`","playerName":"Bob"}`)
	var bob joinGameResponse
	json.NewDecoder(resp.Body).Decode(&bob)

	host, _, err := dialWS(srv.URL, g.Token, g.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer host.CloseNow()
	readUntil(t, host, "state")
	guest, _, err := dialWS(srv.URL, bob.Token, g.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer guest.CloseNow()
	readUntil(t, guest, "state")

	kick, _ := json.Marshal(map[string]any{"type": "kick", "data": map[string]string{"playerId": bob.PlayerID}})
	host.Write(context.Background(), websocket.MessageText, kick)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := guest.Read(ctx); err != nil {
			if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
				t.Errorf("kicked player's connection ended with %v, want policy-violation close", err)
			}
			return
		}
	}
}

// A second connection with the same token replaces the first, and the first
// closing doesn't remove the player from the game.
func TestWebSocket_SecondConnectionReplacesFirst(t *testing.T) {
	srv, h := newTestServer(t, nil)
	g := createGame(t, srv.URL)
	first, _, err := dialWS(srv.URL, g.Token, g.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer first.CloseNow()
	readUntil(t, first, "state")
	second, _, err := dialWS(srv.URL, g.Token, g.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer second.CloseNow()
	readUntil(t, second, "state")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var err2 error
	for err2 == nil {
		_, _, err2 = first.Read(ctx)
	}
	if websocket.CloseStatus(err2) != websocket.StatusPolicyViolation {
		t.Fatalf("first connection: err = %v, want policy-violation close", err2)
	}
	time.Sleep(100 * time.Millisecond)
	if game := h.Hub.GetGame(g.Code); game == nil || game.FindPlayerByToken(g.Token) == nil {
		t.Error("player was removed when their replaced connection closed")
	}
}

func TestStaticHandler_NoDirectoryListing(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("INDEX"), 0o644)
	os.Mkdir(filepath.Join(dir, "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("JS"), 0o644)
	h := staticHandler(dir)

	for path, want := range map[string]string{
		"/":              "INDEX",
		"/assets/":       "INDEX",
		"/assets/app.js": "JS",
		"/some/route":    "INDEX",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if got := w.Body.String(); got != want {
			t.Errorf("GET %s = %q (status %d), want %q", path, got, w.Code, want)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST / status = %d, want 405", w.Code)
	}
}

func TestStaticHandler_ContentTypes(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"index.html":             "text/html; charset=utf-8",
		"assets/index-abc.js":    "text/javascript; charset=utf-8",
		"assets/index-abc.css":   "text/css; charset=utf-8",
		"favicon.ico":            "image/x-icon",
		"robots.txt":             "text/plain; charset=utf-8",
		"site.webmanifest":       "application/manifest+json",
		"assets/font-abc.woff2":  "font/woff2",
		"assets/font-abc.woff":   "font/woff",
		"assets/logo-abc.svg":    "image/svg+xml",
		"assets/drawing-abc.png": "image/png",
		"assets/index-abc.json":  "application/json",
	}
	for name := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	h := staticHandler(dir)
	for name, want := range files {
		path := "/" + name
		if name == "index.html" {
			path = "/" // the file server redirects /index.html to /
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if got := w.Header().Get("Content-Type"); got != want {
			t.Errorf("%s: Content-Type = %q, want %q", name, got, want)
		}
	}
}
