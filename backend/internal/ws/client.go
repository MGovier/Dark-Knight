package ws

import (
	"context"
	"darkknight/internal/game"
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// writeTimeout bounds how long a single message write may take.
const writeTimeout = 10 * time.Second

// A client may have at most sendQueueSize messages, and at most
// maxQueuedBytes of them, waiting to be written. A client that falls further
// behind is disconnected (it may reconnect and be sent the whole state
// again), so it can't hold up the game or hold on to unbounded memory. A
// message is always queued when the queue is empty, however large.
const (
	sendQueueSize  = 256
	maxQueuedBytes = 8 << 20
)

// TooSlow is the reason given when a client is disconnected for not reading
// its messages. It is not a policy violation, so the frontend reconnects.
const TooSlow = "connection too slow"

// Client is one player's connection. Messages are queued and written by the
// client's own goroutine, so sending never blocks the caller: the game sends
// while holding its lock, and one client that stops reading must not stall
// the game for everyone else.
type Client struct {
	PlayerID string
	GameCode string
	conn     *websocket.Conn

	out    chan []byte
	queued atomic.Int64  // bytes in out
	done   chan struct{} // closed when the connection is to be closed

	closeOnce   sync.Once
	closeStatus websocket.StatusCode
	closeReason string
}

func NewClient(playerID, gameCode string, conn *websocket.Conn) *Client {
	c := &Client{
		PlayerID: playerID,
		GameCode: gameCode,
		conn:     conn,
		out:      make(chan []byte, sendQueueSize),
		done:     make(chan struct{}),
	}
	go c.writeLoop()
	return c
}

func (c *Client) Send(msg game.OutgoingMessage) error {
	data, err := EncodeMessage(msg)
	if err != nil {
		return err
	}
	return c.SendRaw(data)
}

var (
	errClosed  = errors.New("connection closed")
	errTooSlow = errors.New("send queue full")
)

// SendRaw queues an already-encoded message. It never blocks: if the queue
// is full the client is disconnected.
func (c *Client) SendRaw(data []byte) error {
	select {
	case <-c.done:
		return errClosed
	default:
	}
	// Concurrent senders may each pass this check, so the byte limit can
	// be overshot by a few messages; it only needs to bound memory.
	n := int64(len(data))
	if q := c.queued.Load(); q > 0 && q+n > maxQueuedBytes {
		c.closeWith(websocket.StatusTryAgainLater, TooSlow)
		return errTooSlow
	}
	c.queued.Add(n)
	select {
	case c.out <- data:
		return nil
	default:
		c.queued.Add(-n)
		c.closeWith(websocket.StatusTryAgainLater, TooSlow)
		return errTooSlow
	}
}

// writeLoop writes queued messages until the client is closed, then writes
// whatever is still queued (such as the reason for a kick) and closes the
// connection.
func (c *Client) writeLoop() {
	for {
		select {
		case data := <-c.out:
			if !c.write(data) {
				return
			}
		case <-c.done:
			for {
				select {
				case data := <-c.out:
					if !c.write(data) {
						return
					}
				default:
					c.conn.Close(c.closeStatus, c.closeReason)
					return
				}
			}
		}
	}
}

// write writes one message. On failure the connection is closed at once,
// which ends the client's read loop.
func (c *Client) write(data []byte) bool {
	defer c.queued.Add(-int64(len(data)))
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if err := c.conn.Write(ctx, websocket.MessageText, data); err != nil {
		c.closeOnce.Do(func() { close(c.done) })
		c.conn.CloseNow()
		return false
	}
	return true
}

func (c *Client) ReadMessage(ctx context.Context) (game.IncomingMessage, error) {
	_, data, err := c.conn.Read(ctx)
	if err != nil {
		return game.IncomingMessage{}, err
	}
	return DecodeMessage(data)
}

// Close closes the connection normally, once queued messages are written.
func (c *Client) Close() {
	c.closeWith(websocket.StatusNormalClosure, "")
}

// CloseWith closes the connection with a policy-violation status and reason,
// once queued messages are written. The frontend doesn't reconnect after it.
func (c *Client) CloseWith(reason string) {
	c.closeWith(websocket.StatusPolicyViolation, reason)
}

func (c *Client) closeWith(status websocket.StatusCode, reason string) {
	c.closeOnce.Do(func() {
		c.closeStatus = status
		c.closeReason = reason
		close(c.done)
	})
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
// their connection.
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
// encoding it in the clients' writer goroutines would race with later game updates.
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
			c.SendRaw(data)
		}
	}
}
