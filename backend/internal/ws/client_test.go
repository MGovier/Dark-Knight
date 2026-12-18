package ws

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"darkknight/internal/game"

	"github.com/coder/websocket"
)

// pair returns a server-side Client and the browser end of its connection.
func pair(t *testing.T) (*Client, *websocket.Conn) {
	t.Helper()
	clients := make(chan *Client, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		c := NewClient("p1", "GAME1", conn)
		clients <- c
		<-c.done // keep the handler (and connection) alive until closed
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	browser, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { browser.CloseNow() })
	return <-clients, browser
}

// TestSlowClientDoesNotBlockSenders checks that sending to a client that has
// stopped reading never blocks (the game sends with its lock held), and that
// the client is disconnected once it falls too far behind, with a status the
// frontend reconnects after.
func TestSlowClientDoesNotBlockSenders(t *testing.T) {
	c, browser := pair(t)
	big := []byte(`"` + strings.Repeat("x", 64<<10) + `"`)
	start := time.Now()
	var err error
	for i := 0; i < 10*sendQueueSize && err == nil; i++ {
		err = c.SendRaw(big)
	}
	if err == nil {
		t.Fatal("the queue never filled")
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("sending took %v; it must not block", took)
	}

	// The browser now reads: it gets what was queued, then the close.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	browser.SetReadLimit(-1)
	for err == nil || err == errTooSlow {
		_, _, err = browser.Read(ctx)
	}
	if websocket.CloseStatus(err) != websocket.StatusTryAgainLater {
		t.Errorf("closed with %v (%v), want StatusTryAgainLater", websocket.CloseStatus(err), err)
	}
}

// stalled returns a client whose writer isn't running, as if its browser had
// stopped reading and the socket buffers were full.
func stalled() *Client {
	return &Client{out: make(chan []byte, sendQueueSize), done: make(chan struct{})}
}

// TestQueueBytesAreCapped checks that the server holds at most about
// maxQueuedBytes for a client that has stopped reading, and that a single
// larger message still goes to a client that is keeping up.
func TestQueueBytesAreCapped(t *testing.T) {
	c := stalled()
	mb := make([]byte, 1<<20)
	for i := range maxQueuedBytes / len(mb) {
		if err := c.SendRaw(mb); err != nil {
			t.Fatalf("message %d refused: %v", i+1, err)
		}
	}
	if err := c.SendRaw(mb); err != errTooSlow {
		t.Fatalf("message past the byte cap: err = %v, want errTooSlow", err)
	}
	if c.closeStatus != websocket.StatusTryAgainLater {
		t.Errorf("close status %v", c.closeStatus)
	}

	c = stalled()
	if err := c.SendRaw(make([]byte, 2*maxQueuedBytes)); err != nil {
		t.Errorf("a large message to an empty queue was refused: %v", err)
	}
}

// TestDisconnectSendsReasonFirst checks that a kicked player gets the
// message saying why before the connection closes.
func TestDisconnectSendsReasonFirst(t *testing.T) {
	c, browser := pair(t)
	reg := NewClientRegistry()
	reg.Add(c)
	reg.Disconnect("p1", "you were removed from the game")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := browser.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "you were removed") {
		t.Errorf("first message %s", data)
	}
	_, _, err = browser.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Errorf("closed with %v (%v), want StatusPolicyViolation", websocket.CloseStatus(err), err)
	}
	if c.Send(game.OutgoingMessage{Type: game.MsgState}) == nil {
		t.Error("send after close succeeded")
	}
}

func TestTokenBucket(t *testing.T) {
	now := time.Now()
	b := newTokenBucket(now)
	for i := range msgBurst {
		if !b.allow(now) {
			t.Fatalf("message %d of a burst refused", i+1)
		}
	}
	if b.allow(now) {
		t.Fatal("message past the burst allowed")
	}
	// A steady msgRate a second is fine indefinitely.
	for i := range 10 * msgRate {
		now = now.Add(time.Second / msgRate)
		if !b.allow(now) {
			t.Fatalf("steady message %d refused", i+1)
		}
	}
}
