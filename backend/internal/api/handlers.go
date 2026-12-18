package api

import (
	"darkknight/internal/agent"
	"darkknight/internal/game"
	"darkknight/internal/hub"
	"darkknight/internal/ws"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"strings"
)

type Handlers struct {
	Hub      *hub.Hub
	Registry *ws.ClientRegistry
	AI       agent.Brain // nil = rule-based AI knights only
	IP       *IPResolver // nil = use the connecting peer's IP

	// AllowedCountries are ISO codes (e.g. "GB") that may create games,
	// checked against Cloudflare's CF-IPCountry. Empty = anywhere.
	AllowedCountries []string
	GameLimit        *RateLimiter // nil = no limit on game creation
}

// errNameRequired is the answer to a name with no letters or digits left
// once it is cleaned.
const errNameRequired = "please choose a name with letters or numbers"

type createGameRequest struct {
	PlayerName string `json:"playerName"`
}

type createGameResponse struct {
	Code     string `json:"code"`
	Token    string `json:"token"`
	PlayerID string `json:"playerId"`
}

func (h *Handlers) CreateGame(w http.ResponseWriter, r *http.Request) {
	ip, country := h.IP.Resolve(r)
	if !h.locationAllowed(ip, country) {
		log.Printf("[api] create rejected: ip=%s country=%q outside allowed region", ip, country)
		httpError(w, "sorry, new games can only be created from the UK", http.StatusForbidden)
		return
	}

	var req createGameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpError(w, "invalid request", http.StatusBadRequest)
		return
	}

	req.PlayerName = game.CleanName(req.PlayerName)
	if req.PlayerName == "" {
		httpError(w, errNameRequired, http.StatusBadRequest)
		return
	}

	if h.GameLimit != nil && !h.GameLimit.Allow(ip) {
		log.Printf("[api] create rejected: ip=%s hit daily game limit", ip)
		httpError(w, "daily game limit reached, try again tomorrow", http.StatusTooManyRequests)
		return
	}

	host := game.NewHumanPlayer(req.PlayerName)
	host.IP = ip
	send := func(playerID string, msg game.OutgoingMessage) {
		h.Registry.SendTo(playerID, msg)
	}

	g, err := h.Hub.CreateGame(host, send, h.AI)
	if err != nil {
		log.Printf("[api] create rejected: %v", err)
		httpError(w, "the server is busy, try again later", http.StatusServiceUnavailable)
		return
	}
	gameCode := g.Code
	if h.GameLimit != nil {
		// Creating the room counted its first game; every later one
		// ("play again") counts against the host's daily limit too.
		g.SetStartLimit(h.GameLimit.Allow)
	}
	g.SetOnRemove(func(playerID string) {
		go h.Registry.Disconnect(playerID, "you were removed from the game")
	})
	log.Printf("[api] game created code=%s host=%q", gameCode, req.PlayerName)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(createGameResponse{
		Code:     g.Code,
		Token:    host.Token,
		PlayerID: host.ID,
	})
}

// locationAllowed checks Cloudflare's geolocation of the request, which
// also handles VPN/relay egress such as iCloud Private Relay (addresses
// registered to Cloudflare rather than the user's country). Requests with no
// country (not proxied by Cloudflare, or Cloudflare doesn't know) are refused,
// except from loopback/private addresses so local development keeps working.
func (h *Handlers) locationAllowed(ip, country string) bool {
	if len(h.AllowedCountries) == 0 {
		return true
	}
	if country == "" {
		addr, err := netip.ParseAddr(ip)
		return err == nil && (addr.Unmap().IsLoopback() || addr.Unmap().IsPrivate())
	}
	for _, c := range h.AllowedCountries {
		if strings.EqualFold(c, country) {
			return true
		}
	}
	return false
}

type joinGameRequest struct {
	Code       string `json:"code"`
	PlayerName string `json:"playerName"`
}

type joinGameResponse struct {
	Token    string `json:"token"`
	PlayerID string `json:"playerId"`
}

func (h *Handlers) JoinGame(w http.ResponseWriter, r *http.Request) {
	var req joinGameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpError(w, "invalid request", http.StatusBadRequest)
		return
	}
	req.PlayerName = game.CleanName(req.PlayerName)
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	if req.PlayerName == "" {
		httpError(w, errNameRequired, http.StatusBadRequest)
		return
	}
	if req.Code == "" {
		httpError(w, "code required", http.StatusBadRequest)
		return
	}

	g := h.Hub.GetGame(req.Code)
	if g == nil {
		httpError(w, "game not found", http.StatusNotFound)
		return
	}

	player := game.NewHumanPlayer(req.PlayerName)
	ip, _ := h.IP.Resolve(r)
	player.IP = ip
	if err := g.HandleJoin(player); err != nil {
		status := http.StatusConflict
		if !errors.Is(err, game.ErrGameStarted) && !errors.Is(err, game.ErrGameFull) {
			status = http.StatusInternalServerError
		}
		httpError(w, err.Error(), status)
		return
	}
	log.Printf("[api] player %q joined game %s", req.PlayerName, req.Code)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(joinGameResponse{
		Token:    player.Token,
		PlayerID: player.ID,
	})
}

func httpError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
