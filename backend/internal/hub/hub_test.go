package hub

import (
	"darkknight/internal/game"
	"errors"
	"testing"
	"time"
)

func create(t *testing.T, h *Hub) (*game.Game, error) {
	t.Helper()
	g, _, err := createWithHost(h)
	return g, err
}

func createWithHost(h *Hub) (*game.Game, *game.Player, error) {
	host := game.NewHumanPlayer("A")
	g, err := h.CreateGame(host, func(string, game.OutgoingMessage) {}, nil)
	return g, host, err
}

func TestCleanup_RemovesIdleGames(t *testing.T) {
	h := &Hub{games: map[string]*game.Game{}}
	idle, _ := create(t, h)
	active, host, _ := createWithHost(h)
	active.AttachClient(host.Token)

	h.cleanup(time.Now().Add(idleTimeout - time.Minute))
	if h.Len() != 2 {
		t.Fatalf("games = %d before timeout, want 2", h.Len())
	}
	h.cleanup(time.Now().Add(idleTimeout + time.Minute))
	if h.GetGame(idle.Code) != nil {
		t.Error("game nobody connected to was kept")
	}
	if h.GetGame(active.Code) == nil {
		t.Error("game with a connection was removed")
	}
}

func TestCreateGame_Cap(t *testing.T) {
	h := &Hub{games: map[string]*game.Game{}}
	for i := 0; i < MaxGames; i++ {
		if _, err := create(t, h); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := create(t, h); !errors.Is(err, ErrTooManyGames) {
		t.Errorf("err = %v, want ErrTooManyGames", err)
	}
}
