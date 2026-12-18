package api

import (
	"bytes"
	"context"
	"darkknight/internal/hub"
	"darkknight/internal/ws"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func newTestServer(t *testing.T, wsOrigins []string) (*httptest.Server, *Handlers) {
	t.Helper()
	h := hub.New()
	registry := ws.NewClientRegistry()
	handlers := &Handlers{Hub: h, Registry: registry, IP: &IPResolver{}}
	srv := httptest.NewServer(NewRouter(h, registry, ws.NewHandler(h, registry, wsOrigins), handlers))
	t.Cleanup(srv.Close)
	return srv, handlers
}

func post(t *testing.T, url, body string) *http.Response {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func createGame(t *testing.T, srvURL string) createGameResponse {
	t.Helper()
	resp := post(t, srvURL+"/api/games", `{"playerName":"Alice"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	var out createGameResponse
	json.NewDecoder(resp.Body).Decode(&out)
	return out
}

func TestRouter_SecurityHeaders(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	resp := post(t, srv.URL+"/api/games/join", `{}`)
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Strict-Transport-Security"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("missing %s header", h)
		}
	}
	if v := resp.Header.Get("Access-Control-Allow-Origin"); v != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want unset", v)
	}
}

func TestRouter_RejectsOversizedBody(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	body := `{"playerName":"` + strings.Repeat("a", 10*1024) + `"}`
	resp := post(t, srv.URL+"/api/games", body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
}

func TestRouter_JoinRateLimited(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	limited := false
	for i := 0; i < 40; i++ {
		resp := post(t, srv.URL+"/api/games/join", `{"code":"ZZZZZ","playerName":"Bob"}`)
		if resp.StatusCode == http.StatusTooManyRequests {
			limited = true
			if i < 30 {
				t.Fatalf("rate limited after only %d requests", i)
			}
			break
		}
	}
	if !limited {
		t.Error("join was never rate limited")
	}
}

func dialWS(srvURL, token, code, origin string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := "ws" + strings.TrimPrefix(srvURL, "http") + "/ws?token=" + token + "&game=" + code
	hdr := http.Header{}
	if origin != "" {
		hdr.Set("Origin", origin)
	}
	return websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: hdr})
}

func TestWebSocket_OriginCheck(t *testing.T) {
	srv, _ := newTestServer(t, []string{"localhost:5173"})

	tests := []struct {
		name   string
		origin string
		ok     bool
	}{
		{"same host", srv.URL, true},
		{"allowed extra origin", "http://localhost:5173", true},
		{"other site", "https://evil.example", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A fresh game each time: closing a connection removes its player.
			game := createGame(t, srv.URL)
			conn, resp, err := dialWS(srv.URL, game.Token, game.Code, tt.origin)
			if tt.ok {
				if err != nil {
					t.Fatalf("dial failed: %v", err)
				}
				conn.Close(websocket.StatusNormalClosure, "")
				return
			}
			if err == nil {
				conn.Close(websocket.StatusNormalClosure, "")
				t.Fatal("cross-origin dial succeeded")
			}
			if resp == nil || resp.StatusCode != http.StatusForbidden {
				t.Errorf("want 403, got %v", resp)
			}
		})
	}
}

func TestWebSocket_RejectsOutOfPhaseMove(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	game := createGame(t, srv.URL)
	conn, _, err := dialWS(srv.URL, game.Token, game.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	read := func() map[string]any {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal(data, &m)
		return m
	}
	write := func(v any) {
		b, _ := json.Marshal(v)
		if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatal(err)
		}
	}

	read() // initial state
	write(map[string]any{"type": "start"})
	// The game opens with a nomination, so a vote is out of phase.
	write(map[string]any{"type": "vote", "data": map[string]string{"vote": "aye"}})

	for {
		m := read()
		if m["type"] == "error" {
			msg, _ := m["data"].(map[string]any)["message"].(string)
			if msg != "that can't be done now" {
				t.Fatalf("error = %q, want the wrong-phase error", msg)
			}
			return
		}
	}
}

func TestWebSocket_RejectsOversizedMessage(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	game := createGame(t, srv.URL)
	conn, _, err := dialWS(srv.URL, game.Token, game.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn.Read(ctx) // initial state
	big := bytes.Repeat([]byte("a"), 3<<20)
	conn.Write(ctx, websocket.MessageText, big)
	// Skip the rest of the initial messages until the connection closes.
	for err == nil {
		_, _, err = conn.Read(ctx)
	}
	if websocket.CloseStatus(err) != websocket.StatusMessageTooBig {
		t.Errorf("close status = %v (err %v), want StatusMessageTooBig", websocket.CloseStatus(err), err)
	}
}

func TestSetStaticCacheHeaders(t *testing.T) {
	cases := map[string]string{
		"/":                       "no-cache",
		"/index.html":             "no-cache",
		"/some/spa/route":         "no-cache",
		"/assets/index-abc123.js": "public, max-age=31536000, immutable",
	}
	for path, want := range cases {
		rec := httptest.NewRecorder()
		setStaticCacheHeaders(rec, path)
		if got := rec.Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control = %q, want %q", path, got, want)
		}
	}
}

// TestWebSocket_FloodIsClosed checks that a connection sending far more
// messages than a person could is closed, and told why.
func TestWebSocket_FloodIsClosed(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	game := createGame(t, srv.URL)
	conn, _, err := dialWS(srv.URL, game.Token, game.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() {
		for range 200 {
			if conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ready"}`)) != nil {
				return
			}
		}
	}()
	for err == nil {
		_, _, err = conn.Read(ctx)
	}
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation || !strings.Contains(err.Error(), ws.TooManyMessages) {
		t.Errorf("closed with %v (%v), want a policy violation for too many messages", websocket.CloseStatus(err), err)
	}
}
