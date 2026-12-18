package ws

import (
	"context"
	"darkknight/internal/game"
	"log"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// writeTimeout bounds how long a single message write may take.
const writeTimeout = 10 * time.Second

type Client struct {
	PlayerID string
	GameCode string
	conn     *websocket.Conn
	mu       sync.Mutex
}

func NewClient(playerID, gameCode string, conn *websocket.Conn) *Client {
	return &Client{
		PlayerID: playerID,
		GameCode: gameCode,
		conn:     conn,
	}
}

func (c *Client) Send(msg game.OutgoingMessage) error {
	data, err := EncodeMessage(msg)
	if err != nil {
		return err
	}
	return c.SendRaw(data)
}

// SendRaw sends an already-encoded message.
func (c *Client) SendRaw(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A client that stops reading must not block senders forever; on timeout
	// the library closes the connection, which ends the client's read loop.
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return c.conn.Write(ctx, websocket.MessageText, data)
}

func (c *Client) ReadMessage(ctx context.Context) (game.IncomingMessage, error) {
	_, data, err := c.conn.Read(ctx)
	if err != nil {
		return game.IncomingMessage{}, err
	}
	return DecodeMessage(data)
}

func (c *Client) Close() {
	c.conn.Close(websocket.StatusNormalClosure, "")
}

// CloseWith closes the connection with a policy-violation status and reason.
func (c *Client) CloseWith(reason string) {
	c.conn.Close(websocket.StatusPolicyViolation, reason)
}

// ClientRegistry tracks all connected clients.
type ClientRegistry struct {
	mu      sync.RWMutex
	clients map[string]*Client // playerID -> client
}

func NewClientRegistry() *ClientRegistry {
	return &ClientRegistry{
		clients: make(map[string]*Client),
	}
}

// Add registers c as the connection for its player, returning the client it
// replaced, if any. Each player has at most one connection.
func (cr *ClientRegistry) Add(c *Client) (replaced *Client) {
	cr.mu.Lock()
	defer cr.mu.Unlock()
	replaced = cr.clients[c.PlayerID]
	cr.clients[c.PlayerID] = c
	return replaced
}

// Remove unregisters c, unless its player has since connected again. It
// reports whether c was the player's current connection.
func (cr *ClientRegistry) Remove(c *Client) bool {
	cr.mu.Lock()
	defer cr.mu.Unlock()
	if cr.clients[c.PlayerID] != c {
		return false
	}
	delete(cr.clients, c.PlayerID)
	return true
}

// Disconnect tells a player they were removed from their game and closes
// their connection. It may block, so call it in its own goroutine.
func (cr *ClientRegistry) Disconnect(playerID, reason string) {
	c := cr.Get(playerID)
	if c == nil {
		return
	}
	c.Send(game.OutgoingMessage{Type: game.MsgError, Data: map[string]string{"message": reason}})
	c.CloseWith(reason)
}

func (cr *ClientRegistry) Get(playerID string) *Client {
	cr.mu.RLock()
	defer cr.mu.RUnlock()
	return cr.clients[playerID]
}

func (cr *ClientRegistry) SendTo(playerID string, msg game.OutgoingMessage) {
	c := cr.Get(playerID)
	if c != nil {
		c.Send(msg)
	}
}

// BroadcastToGame sends msg to every client in a game. The message is
// encoded here, synchronously, because it may reference live game state
// (player lists, score maps) that the caller holds the game lock for;
// encoding it in the send goroutines would race with later game updates.
func (cr *ClientRegistry) BroadcastToGame(gameCode string, msg game.OutgoingMessage) {
	data, err := EncodeMessage(msg)
	if err != nil {
		log.Printf("[ws] encoding %s broadcast: %v", msg.Type, err)
		return
	}
	cr.mu.RLock()
	defer cr.mu.RUnlock()
	for _, c := range cr.clients {
		if c.GameCode == gameCode {
			go c.SendRaw(data)
		}
	}
}
