// Package game runs one Dark Knight game room: the lobby, the rules engine,
// phase timers, chat, reconnection, and the AI knights.
package game

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"math/rand/v2"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"darkknight/internal/agent"
	"darkknight/internal/rules"
)

// ReconnectGrace is how long a player whose connection drops keeps their
// place. In the lobby they are then removed; mid-game a squire (an AI)
// takes over their seat.
const ReconnectGrace = 30 * time.Second

// DefaultSeats is the council size a new game starts with.
const DefaultSeats = 7

var (
	ErrGameStarted = errors.New("game already started")
	ErrGameFull    = errors.New("game is full")
	ErrDailyLimit  = errors.New("daily game limit reached, try again tomorrow")
)

// Stage is the stage of a game room.
type Stage string

const (
	StageLobby   Stage = "lobby"
	StagePlaying Stage = "playing"
	StageOver    Stage = "over"
)

// Message types.
const (
	// Client -> Server
	MsgSetSeats   = "set_seats"
	MsgKick       = "kick"
	MsgStart      = "start"
	MsgNominate   = "nominate"
	MsgVote       = "vote"
	MsgDiscard    = "discard"
	MsgSeal       = "seal"
	MsgVeto       = "veto"
	MsgVetoAnswer = "veto_answer"
	MsgPower      = "power"
	MsgReady      = "ready"
	MsgChat       = "chat"
	MsgPlayAgain  = "play_again"

	// Server -> Client
	MsgState     = "state"
	MsgChronicle = "chronicle"
	MsgError     = "error"
	MsgRemoved   = "removed"
)

type IncomingMessage struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type OutgoingMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// SendFunc sends a message to one player's connection, if they have one.
type SendFunc func(playerID string, msg OutgoingMessage)

// Thought is an AI knight's private reasoning, revealed after the game.
type Thought struct {
	Seat  int        `json:"seat"`
	Round int        `json:"round"`
	Kind  agent.Kind `json:"kind"`
	Text  string     `json:"text"`
}

type Game struct {
	mu sync.Mutex

	Code string

	send  SendFunc
	brain agent.Brain // nil = rule-based AI only
	rng   *rand.Rand

	stage     Stage
	hostID    string
	seatCount int
	// players is in join order in the lobby, and in seat order once the game
	// starts.
	players []*Player

	eng       *rules.Engine
	lastStep  int
	seq       int
	chronicle []agent.Entry
	titles    []string // order titles used this game
	notes     [][]string
	thoughts  []Thought

	timer    *time.Timer
	deadline time.Time
	phaseLen time.Duration
	// ready marks seats that have asked to end the debate.
	ready map[int]bool
	// pending marks seats with an AI decision in flight for the current step.
	pending map[int]bool
	// speakQueue is the AI knights waiting to speak; speaking is set while
	// one of them is.
	speakQueue []speakRequest
	speaking   bool
	// aiLines counts the AI chat lines this step, which are capped.
	aiLines  int
	lastChat map[string]time.Time

	// timeScale multiplies every phase length and AI delay; tests shrink it.
	timeScale float64

	ctx     context.Context
	cancel  context.CancelFunc
	stopped bool

	// games counts the games started in this room. startLimit, if set, is
	// asked (with the host's IP) before every game after the first, which
	// was already counted when the room was created; it reports whether the
	// host may start another.
	games      int
	startLimit func(ip string) bool
	// aiCalls counts the calls to the brain this game, which are capped at
	// maxAICallsPerGame.
	aiCalls int

	// onRemove is called (with the lock held) when a player is kicked, so the
	// connection layer can drop their connection.
	onRemove func(playerID string)

	// conns counts open connections; idleSince is when it last became 0.
	conns     int
	idleSince time.Time
	// playerConns counts each player's open connections. graceTimers holds,
	// for each player with none, the timer that removes them once
	// reconnectGrace passes.
	playerConns    map[string]int
	graceTimers    map[string]*time.Timer
	reconnectGrace time.Duration
}

// NewGame creates a lobby hosted by host. brain plays the AI knights; nil
// means the rule-based brain only.
func NewGame(code string, host *Player, send SendFunc, brain agent.Brain) *Game {
	ctx, cancel := context.WithCancel(context.Background())
	g := &Game{
		Code:           code,
		send:           send,
		brain:          brain,
		rng:            rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		stage:          StageLobby,
		hostID:         host.ID,
		seatCount:      DefaultSeats,
		players:        []*Player{host},
		timeScale:      1,
		ctx:            ctx,
		cancel:         cancel,
		idleSince:      time.Now(),
		playerConns:    make(map[string]int),
		graceTimers:    make(map[string]*time.Timer),
		reconnectGrace: ReconnectGrace,
		lastChat:       make(map[string]time.Time),
	}
	return g
}

// SetStartLimit registers the check made before each game after the first.
// It is called with the game lock held, so it must not block.
func (g *Game) SetStartLimit(fn func(ip string) bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.startLimit = fn
}

// SetOnRemove registers a callback run when a player is kicked. It is called
// with the game lock held, so it must not block or call back into the game.
func (g *Game) SetOnRemove(fn func(playerID string)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.onRemove = fn
}

// recoverPanic logs and swallows a panic. It is deferred at the top of every
// goroutine the game starts, so a bug ends at most this game, not the
// server.
func (g *Game) recoverPanic(where string) {
	if r := recover(); r != nil {
		log.Printf("[game %s] recovered panic in %s: %v\n%s", g.Code, where, r, debug.Stack())
	}
}

func (g *Game) sendError(playerID, message string) {
	g.send(playerID, OutgoingMessage{Type: MsgError, Data: map[string]string{"message": message}})
}

func (g *Game) findPlayer(id string) *Player {
	for _, p := range g.players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (g *Game) humans() []*Player {
	var out []*Player
	for _, p := range g.players {
		if p.Human {
			out = append(out, p)
		}
	}
	return out
}

// HandleJoin adds player to the lobby, or reports why it can't.
func (g *Game) HandleJoin(player *Player) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stage != StageLobby || g.stopped {
		return ErrGameStarted
	}
	if len(g.players) >= g.seatCount {
		return ErrGameFull
	}
	player.Name = g.uniqueName(player.Name)
	g.players = append(g.players, player)
	g.sendStates()
	return nil
}

// uniqueName adds a regnal number to a name already taken: "Ann", "Ann II".
func (g *Game) uniqueName(name string) string {
	taken := func(n string) bool {
		for _, p := range g.players {
			if strings.EqualFold(p.Name, n) {
				return true
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	for _, numeral := range []string{"II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X"} {
		n := Truncate(name, MaxNameLen-len(numeral)-1) + " " + numeral
		if !taken(n) {
			return n
		}
	}
	return name
}

// FindPlayerByToken returns the human player holding token, or nil.
func (g *Game) FindPlayerByToken(token string) *Player {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.findByToken(token)
}

func (g *Game) findByToken(token string) *Player {
	if token == "" {
		return nil
	}
	for _, p := range g.players {
		if p.Human && p.Token != "" && subtle.ConstantTimeCompare([]byte(p.Token), []byte(token)) == 1 {
			return p
		}
	}
	return nil
}

// InitialState is what a player is sent when they connect: their view of the
// game and the chronicle so far.
func (g *Game) InitialState(playerID string) []OutgoingMessage {
	g.mu.Lock()
	defer g.mu.Unlock()
	p := g.findPlayer(playerID)
	if p == nil {
		return nil
	}
	msgs := []OutgoingMessage{{Type: MsgState, Data: g.view(p)}}
	var entries []entryView
	for _, e := range g.chronicle {
		if e.VisibleTo(p.Seat) {
			entries = append(entries, g.entryView(e, p.Seat))
		}
	}
	msgs = append(msgs, OutgoingMessage{Type: MsgChronicle, Data: map[string]any{"entries": entries, "reset": true}})
	return msgs
}

// AttachClient is called when a connection opens with token. It returns the
// player holding the token, or nil, and ends any grace period they were in.
func (g *Game) AttachClient(token string) *Player {
	g.mu.Lock()
	defer g.mu.Unlock()
	p := g.findByToken(token)
	if p == nil {
		return nil
	}
	g.conns++
	g.playerConns[p.ID]++
	if t := g.graceTimers[p.ID]; t != nil {
		t.Stop()
		delete(g.graceTimers, p.ID)
	}
	g.sendStates()
	return p
}

// DetachClient is called when a connection AttachClient accepted closes. If
// it was the player's last one, their grace period starts.
func (g *Game) DetachClient(playerID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.conns--
	if g.conns <= 0 {
		g.conns = 0
		g.idleSince = time.Now()
	}
	g.playerConns[playerID]--
	if g.playerConns[playerID] > 0 {
		return
	}
	delete(g.playerConns, playerID)
	if g.stopped || g.findPlayer(playerID) == nil {
		return
	}
	g.sendStates()
	var t *time.Timer
	t = time.AfterFunc(g.reconnectGrace, func() {
		defer g.recoverPanic("reconnect grace")
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.graceTimers[playerID] != t {
			return // they reconnected in the meantime
		}
		delete(g.graceTimers, playerID)
		log.Printf("[game %s] player %s did not reconnect in time", g.Code, playerID)
		g.removePlayer(playerID)
	})
	g.graceTimers[playerID] = t
}

func (g *Game) connected(p *Player) bool {
	return p.Human && g.playerConns[p.ID] > 0
}

// IsEmpty reports whether no human players remain.
func (g *Game) IsEmpty() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.humans()) == 0
}

// IdleFor reports how long the game has had no open connections.
func (g *Game) IdleFor(now time.Time) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.conns > 0 {
		return 0
	}
	return now.Sub(g.idleSince)
}

// Stop cancels the game's timers and pending AI calls. It is called when the
// game is removed from the hub.
func (g *Game) Stop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopLocked()
}

func (g *Game) stopLocked() {
	g.stopped = true
	g.cancel()
	g.stopTimer()
	for id, t := range g.graceTimers {
		t.Stop()
		delete(g.graceTimers, id)
	}
}

// removePlayer handles a human leaving for good. In the lobby they are
// removed; mid-game a squire takes over their seat.
func (g *Game) removePlayer(playerID string) {
	p := g.findPlayer(playerID)
	if p == nil || !p.Human {
		return
	}
	if t := g.graceTimers[playerID]; t != nil {
		t.Stop()
		delete(g.graceTimers, playerID)
	}
	if g.stage == StagePlaying {
		p.Human = false
		p.Squire = true
		p.Token = ""
		p.Persona = agent.SquirePersona(p.Name)
		g.addNotice(p.Name + " has left the castle. A squire takes their seat.")
	} else {
		for i, q := range g.players {
			if q == p {
				g.players = append(g.players[:i], g.players[i+1:]...)
				break
			}
		}
	}
	if g.hostID == playerID {
		if hs := g.humans(); len(hs) > 0 {
			g.hostID = hs[0].ID
		}
	}
	// With no humans left, stop: otherwise AI knights would keep calling
	// the paid AI API, for nobody.
	if len(g.humans()) == 0 {
		g.stopLocked()
		return
	}
	if g.stage == StagePlaying {
		// The squire may owe a move.
		g.scheduleAI()
		g.maybeEndDebate()
	}
	g.sendStates()
}

// HandleMessage handles a message from a player's connection.
func (g *Game) HandleMessage(playerID string, msg IncomingMessage) {
	g.mu.Lock()
	defer g.mu.Unlock()
	p := g.findPlayer(playerID)
	if p == nil || !p.Human || g.stopped {
		return
	}
	var err error
	switch msg.Type {
	case MsgSetSeats:
		err = g.handleSetSeats(p, msg.Data)
	case MsgKick:
		err = g.handleKick(p, msg.Data)
	case MsgStart:
		err = g.handleStart(p)
	case MsgPlayAgain:
		err = g.handlePlayAgain(p)
	case MsgChat:
		err = g.handleChat(p, msg.Data)
	default:
		err = g.handleMove(p, msg)
	}
	if err != nil {
		g.sendError(p.ID, err.Error())
	}
}

func (g *Game) handleSetSeats(p *Player, data json.RawMessage) error {
	if p.ID != g.hostID {
		return errors.New("only the host can change the council size")
	}
	if g.stage != StageLobby {
		return ErrGameStarted
	}
	var d struct {
		Seats int `json:"seats"`
	}
	if json.Unmarshal(data, &d) != nil || d.Seats < rules.MinSeats || d.Seats > rules.MaxSeats {
		return rules.ErrBadSeatNumber
	}
	if d.Seats < len(g.players) {
		return errors.New("more knights have joined than that")
	}
	g.seatCount = d.Seats
	g.sendStates()
	return nil
}

func (g *Game) handleKick(p *Player, data json.RawMessage) error {
	if p.ID != g.hostID {
		return errors.New("only the host can remove players")
	}
	if g.stage != StageLobby {
		return ErrGameStarted
	}
	var d struct {
		PlayerID string `json:"playerId"`
	}
	if json.Unmarshal(data, &d) != nil || d.PlayerID == p.ID {
		return errors.New("invalid player")
	}
	target := g.findPlayer(d.PlayerID)
	if target == nil {
		return errors.New("invalid player")
	}
	g.send(target.ID, OutgoingMessage{Type: MsgRemoved, Data: nil})
	if g.onRemove != nil {
		g.onRemove(target.ID)
	}
	for i, q := range g.players {
		if q == target {
			g.players = append(g.players[:i], g.players[i+1:]...)
			break
		}
	}
	g.sendStates()
	return nil
}

func (g *Game) handlePlayAgain(p *Player) error {
	if p.ID != g.hostID {
		return errors.New("only the host can start a new game")
	}
	if g.stage != StageOver {
		return errors.New("the game isn't over")
	}
	g.stage = StageLobby
	g.eng = nil
	g.chronicle = nil
	g.thoughts = nil
	g.notes = nil
	g.titles = nil
	var humans []*Player
	for _, q := range g.players {
		if q.Human {
			q.Seat = -1
			q.Colour = ""
			humans = append(humans, q)
		}
	}
	g.players = humans
	g.seatCount = max(g.seatCount, len(humans), rules.MinSeats)
	g.sendStates()
	for _, q := range g.players {
		g.send(q.ID, OutgoingMessage{Type: MsgChronicle, Data: map[string]any{"entries": []entryView{}, "reset": true}})
	}
	return nil
}
