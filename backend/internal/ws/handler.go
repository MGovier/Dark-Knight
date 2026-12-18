package ws

import (
	"darkknight/internal/game"
	"darkknight/internal/hub"
	"log"
	"net/http"

	"github.com/coder/websocket"
)

// maxMessageBytes caps a single incoming message. The largest is a chat
// message of game.MaxChatLen characters.
const maxMessageBytes = 16 * 1024

// Reasons sent with a policy-violation close. The frontend matches on them,
// and doesn't try to reconnect after one.
const (
	InvalidSession     = "invalid session"
	ConnectedElsewhere = "connected elsewhere"
)

type Handler struct {
	Hub      *hub.Hub
	Registry *ClientRegistry

	// OriginPatterns lists extra origins (host patterns such as
	// "localhost:5173") allowed to open a WebSocket. Same-host origins are
	// always allowed; everything else is rejected, so other sites can't
	// connect on a player's behalf.
	OriginPatterns []string
}

func NewHandler(h *hub.Hub, registry *ClientRegistry, originPatterns []string) *Handler {
	return &Handler{Hub: h, Registry: registry, OriginPatterns: originPatterns}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The origin check happens here, before anything about the session is
	// looked at: a cross-site request is refused with a 403.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: h.OriginPatterns,
	})
	if err != nil {
		log.Printf("websocket accept error: %v", err)
		return
	}
	conn.SetReadLimit(maxMessageBytes)

	// Give the same answer whether the game or the token is wrong, so this
	// endpoint can't be used to find out which game codes exist. It is a
	// close status rather than an HTTP error because browsers hide HTTP
	// errors from a WebSocket: this way a client trying to reconnect can tell
	// that its session is gone, rather than its network.
	token := r.URL.Query().Get("token")
	gameCode := r.URL.Query().Get("game")
	var g *game.Game
	var player *game.Player
	if token != "" && gameCode != "" {
		if g = h.Hub.GetGame(gameCode); g != nil {
			player = g.AttachClient(token)
		}
	}
	if player == nil {
		conn.Close(websocket.StatusPolicyViolation, InvalidSession)
		return
	}

	client := NewClient(player.ID, gameCode, conn)
	// One connection per player: a new one (e.g. a second tab) replaces the
	// old, so a single token can't hold open any number of connections.
	if old := h.Registry.Add(client); old != nil {
		go old.CloseWith(ConnectedElsewhere)
	}
	defer func() {
		h.Registry.Remove(client)
		// If this was the player's last connection they have
		// game.ReconnectGrace to reconnect before they are removed.
		g.DetachClient(player.ID)
		client.Close()
		if g.IsEmpty() {
			h.Hub.RemoveGame(gameCode)
		}
	}()

	for _, msg := range g.InitialState(player.ID) {
		client.Send(msg)
	}

	ctx := r.Context()
	for {
		msg, err := client.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() == nil && websocket.CloseStatus(err) == -1 {
				log.Printf("read error from %s: %v", player.ID, err)
			}
			return
		}
		g.HandleMessage(player.ID, msg)
	}
}
