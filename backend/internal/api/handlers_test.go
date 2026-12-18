package api

import (
	"bytes"
	"darkknight/internal/geo"
	"darkknight/internal/hub"
	"darkknight/internal/ws"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestHandlers() *Handlers {
	return &Handlers{
		Hub:      hub.New(),
		Registry: ws.NewClientRegistry(),
	}
}

func createAs(h *Handlers, ip string) int {
	req := httptest.NewRequest("POST", "/api/games", bytes.NewBufferString(`{"playerName":"Alice"}`))
	req.Header.Set("Fly-Client-IP", ip)
	w := httptest.NewRecorder()
	h.CreateGame(w, req)
	return w.Code
}

func TestCreateGame_CloudflareCountry(t *testing.T) {
	cfFile := filepath.Join(t.TempDir(), "cf")
	os.WriteFile(cfFile, []byte("173.245.48.0/20\n"), 0o644)
	cf, err := geo.LoadFiles(cfFile)
	if err != nil {
		t.Fatal(err)
	}

	h := newTestHandlers()
	h.IP = &IPResolver{Cloudflare: cf}
	h.AllowedCountries = []string{"GB"}

	create := func(peer, client, country string) int {
		req := httptest.NewRequest("POST", "/api/games", bytes.NewBufferString(`{"playerName":"Alice"}`))
		req.Header.Set("Fly-Client-IP", peer)
		if client != "" {
			req.Header.Set("CF-Connecting-IP", client)
		}
		if country != "" {
			req.Header.Set("CF-IPCountry", country)
		}
		w := httptest.NewRecorder()
		h.CreateGame(w, req)
		return w.Code
	}

	cases := []struct {
		name, peer, client, country string
		want                        int
	}{
		// iCloud Private Relay: Cloudflare-registered IP, geolocated to GB.
		{"relay in GB", "173.245.48.9", "2a09:bac3:377f:294b::41d:4c", "GB", 200},
		{"lowercase country", "173.245.48.9", "2a09:bac3:377f::1", "gb", 200},
		{"CF says US", "173.245.48.9", "81.0.1.2", "US", 403},
		{"CF unknown", "173.245.48.9", "81.0.1.3", "XX", 403},
		{"CF sends no country", "173.245.48.9", "81.0.1.3", "", 403},
		{"spoofed country direct to Fly", "8.8.4.4", "81.0.1.4", "GB", 403},
		{"direct, no country", "81.0.1.5", "", "", 403},
		{"local dev, loopback", "127.0.0.1", "", "", 200},
		{"local dev, private", "192.168.1.20", "", "", 200},
		{"local dev, IPv6 loopback", "::1", "", "", 200},
	}
	for _, c := range cases {
		if got := create(c.peer, c.client, c.country); got != c.want {
			t.Errorf("%s: status = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestCreateGame_NoCountryRestriction(t *testing.T) {
	h := newTestHandlers()
	if code := createAs(h, "8.8.8.8"); code != http.StatusOK {
		t.Errorf("status = %d, want 200 with no AllowedCountries", code)
	}
}

func TestCreateGame_DailyLimit(t *testing.T) {
	h := newTestHandlers()
	h.GameLimit = NewRateLimiter(5, 0, 24*time.Hour)

	for i := 0; i < 5; i++ {
		if code := createAs(h, "81.0.1.2"); code != http.StatusOK {
			t.Fatalf("game %d: status = %d, want 200", i+1, code)
		}
	}
	if code := createAs(h, "81.0.1.2"); code != http.StatusTooManyRequests {
		t.Errorf("6th game: status = %d, want 429", code)
	}
	if code := createAs(h, "81.0.9.9"); code != http.StatusOK {
		t.Errorf("other IP: status = %d, want 200", code)
	}
}

func TestCreateGame_InvalidRequestNotCounted(t *testing.T) {
	h := newTestHandlers()
	h.GameLimit = NewRateLimiter(1, 0, 24*time.Hour)

	req := httptest.NewRequest("POST", "/api/games", bytes.NewBufferString(`{"playerName":" "}`))
	req.Header.Set("Fly-Client-IP", "81.0.1.2")
	h.CreateGame(httptest.NewRecorder(), req)

	if code := createAs(h, "81.0.1.2"); code != http.StatusOK {
		t.Errorf("status = %d, want 200", code)
	}
}

func TestRateLimiter_WindowExpires(t *testing.T) {
	rl := NewRateLimiter(1, 0, 24*time.Hour)
	now := time.Now()
	rl.now = func() time.Time { return now }
	if !rl.Allow("a") || rl.Allow("a") {
		t.Fatal("expected first allowed, second rejected")
	}
	now = now.Add(24*time.Hour + time.Second)
	if !rl.Allow("a") {
		t.Error("expected allowed after window")
	}
	if len(rl.perIP) != 1 {
		t.Errorf("perIP entries = %d, want 1", len(rl.perIP))
	}
}

func TestClientIP(t *testing.T) {
	f := filepath.Join(t.TempDir(), "cf")
	os.WriteFile(f, []byte("173.245.48.0/20\n"), 0o644)
	cf, err := geo.LoadFiles(f)
	if err != nil {
		t.Fatal(err)
	}
	res := &IPResolver{Cloudflare: cf}

	cases := []struct {
		name, remote, fly, cfIP, xff, want string
		resolver                           *IPResolver
	}{
		{name: "remote addr", remote: "203.0.113.5:1", want: "203.0.113.5", resolver: res},
		{name: "xff ignored", remote: "203.0.113.5:1", xff: "81.0.1.2", want: "203.0.113.5", resolver: res},
		{name: "fly header", remote: "10.0.0.1:1", fly: "198.51.100.7", want: "198.51.100.7", resolver: res},
		{name: "via cloudflare", remote: "10.0.0.1:1", fly: "173.245.48.9", cfIP: "81.0.1.2", want: "81.0.1.2", resolver: res},
		{name: "spoofed cf header", remote: "10.0.0.1:1", fly: "198.51.100.7", cfIP: "81.0.1.2", want: "198.51.100.7", resolver: res},
		{name: "spoofed cf header locally", remote: "127.0.0.1:1", cfIP: "81.0.1.2", want: "127.0.0.1", resolver: res},
		{name: "nil resolver", remote: "10.0.0.1:1", fly: "173.245.48.9", cfIP: "81.0.1.2", want: "173.245.48.9", resolver: nil},
	}
	for _, c := range cases {
		req := httptest.NewRequest("POST", "/", nil)
		req.RemoteAddr = c.remote
		for k, v := range map[string]string{"Fly-Client-IP": c.fly, "CF-Connecting-IP": c.cfIP, "X-Forwarded-For": c.xff} {
			if v != "" {
				req.Header.Set(k, v)
			}
		}
		if got := c.resolver.ClientIP(req); got != c.want {
			t.Errorf("%s: ClientIP = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCreateGame_Success(t *testing.T) {
	h := newTestHandlers()
	body := `{"playerName":"Alice"}`
	req := httptest.NewRequest("POST", "/api/games", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.CreateGame(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var resp createGameResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if resp.Code == "" {
		t.Error("Code should not be empty")
	}
	if resp.Token == "" {
		t.Error("Token should not be empty")
	}
	if resp.PlayerID == "" {
		t.Error("PlayerID should not be empty")
	}
}

func TestCreateGame_MissingName(t *testing.T) {
	h := newTestHandlers()
	body := `{"playerName":"  "}`
	req := httptest.NewRequest("POST", "/api/games", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.CreateGame(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestJoinGame_Success(t *testing.T) {
	h := newTestHandlers()

	// Create a game first
	createBody := `{"playerName":"Alice"}`
	createReq := httptest.NewRequest("POST", "/api/games", bytes.NewBufferString(createBody))
	createW := httptest.NewRecorder()
	h.CreateGame(createW, createReq)

	var createResp createGameResponse
	json.NewDecoder(createW.Body).Decode(&createResp)

	// Join the game
	joinBody, _ := json.Marshal(joinGameRequest{Code: createResp.Code, PlayerName: "Bob"})
	joinReq := httptest.NewRequest("POST", "/api/games/join", bytes.NewBuffer(joinBody))
	joinW := httptest.NewRecorder()

	h.JoinGame(joinW, joinReq)

	if joinW.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", joinW.Code)
	}
	var joinResp joinGameResponse
	json.NewDecoder(joinW.Body).Decode(&joinResp)
	if joinResp.Token == "" {
		t.Error("Token should not be empty")
	}
}

func TestJoinGame_MissingFields(t *testing.T) {
	h := newTestHandlers()
	body := `{"code":"","playerName":""}`
	req := httptest.NewRequest("POST", "/api/games/join", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.JoinGame(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestJoinGame_GameNotFound(t *testing.T) {
	h := newTestHandlers()
	body := `{"code":"ZZZZZ","playerName":"Bob"}`
	req := httptest.NewRequest("POST", "/api/games/join", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.JoinGame(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestCreateGame_InvalidJSON(t *testing.T) {
	h := newTestHandlers()
	req := httptest.NewRequest("POST", "/api/games", bytes.NewBufferString("not json"))
	w := httptest.NewRecorder()

	h.CreateGame(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}
