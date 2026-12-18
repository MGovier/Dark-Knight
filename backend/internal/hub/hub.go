package hub

import (
	"darkknight/internal/agent"
	"darkknight/internal/game"
	"errors"
	"log"
	"sync"
	"time"
)

const (
	// MaxGames caps the games held in memory at once, so game creation can't
	// exhaust the server's memory however the rate limits are configured.
	MaxGames = 2000
	// idleTimeout is how long a game may have nobody connected before it is
	// removed. Covers games created (or joined) through the API whose players
	// never open a WebSocket, which would otherwise be kept forever.
	idleTimeout = 10 * time.Minute
	// cleanupInterval is how often expired games are looked for.
	cleanupInterval = time.Minute
)

// ErrTooManyGames is returned by CreateGame when MaxGames are in progress.
var ErrTooManyGames = errors.New("too many games in progress")

type Hub struct {
	mu    sync.RWMutex
	games map[string]*game.Game
}

func New() *Hub {
	h := &Hub{
		games: make(map[string]*game.Game),
	}
	go h.cleanupLoop()
	return h
}

func (h *Hub) CreateGame(host *game.Player, send game.SendFunc, brain agent.Brain) (*game.Game, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if len(h.games) >= MaxGames {
		return nil, ErrTooManyGames
	}

	var code string
	for {
		code = game.GenerateCode()
		if _, exists := h.games[code]; !exists {
			break
		}
	}

	g := game.NewGame(code, host, send, brain)
	h.games[code] = g
	return g, nil
}

func (h *Hub) GetGame(code string) *game.Game {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.games[code]
}

func (h *Hub) RemoveGame(code string) {
	h.mu.Lock()
	g := h.games[code]
	delete(h.games, code)
	h.mu.Unlock()
	if g != nil {
		g.Stop()
	}
}

func (h *Hub) cleanupLoop() {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for now := range ticker.C {
		h.cleanup(now)
	}
}

func (h *Hub) cleanup(now time.Time) {
	var removed []*game.Game
	h.mu.Lock()
	for code, g := range h.games {
		if g.IsEmpty() || g.IdleFor(now) > idleTimeout {
			delete(h.games, code)
			removed = append(removed, g)
		}
	}
	h.mu.Unlock()
	for _, g := range removed {
		g.Stop()
	}
	if len(removed) > 0 {
		log.Printf("[hub] removed %d empty or idle games", len(removed))
	}
}

// Len returns the number of games in progress.
func (h *Hub) Len() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.games)
}
