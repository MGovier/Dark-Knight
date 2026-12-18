package game

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"darkknight/internal/agent"
	"darkknight/internal/rules"
)

// recorder collects the messages sent to each player.
type recorder struct {
	mu   sync.Mutex
	msgs map[string][]OutgoingMessage
}

func (r *recorder) send(id string, m OutgoingMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.msgs == nil {
		r.msgs = map[string][]OutgoingMessage{}
	}
	r.msgs[id] = append(r.msgs[id], m)
}

func newTestGame(t *testing.T, brain agent.Brain) (*Game, *Player, *recorder) {
	t.Helper()
	rec := &recorder{}
	host := NewHumanPlayer("Hostia")
	g := NewGame("TEST1", host, rec.send, brain)
	g.timeScale = 0.002
	g.reconnectGrace = 20 * time.Millisecond
	t.Cleanup(g.Stop)
	return g, host, rec
}

func msg(t string, data any) IncomingMessage {
	b, _ := json.Marshal(data)
	return IncomingMessage{Type: t, Data: b}
}

func waitForStage(t *testing.T, g *Game, stage Stage, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		g.mu.Lock()
		s := g.stage
		g.mu.Unlock()
		if s == stage {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	phase := rules.Phase("")
	if g.eng != nil {
		phase = g.eng.Phase
	}
	t.Fatalf("stage %s not reached (stage %s, phase %s)", stage, g.stage, phase)
}

func TestLobby(t *testing.T) {
	g, host, rec := newTestGame(t, nil)
	guest := NewHumanPlayer("hostia")
	if err := g.HandleJoin(guest); err != nil {
		t.Fatal(err)
	}
	if guest.Name != "hostia II" {
		t.Errorf("duplicate name became %q", guest.Name)
	}
	g.HandleMessage(guest.ID, msg(MsgSetSeats, map[string]int{"seats": 5}))
	if g.seatCount != DefaultSeats {
		t.Error("a guest changed the council size")
	}
	g.HandleMessage(host.ID, msg(MsgSetSeats, map[string]int{"seats": 11}))
	g.HandleMessage(host.ID, msg(MsgSetSeats, map[string]int{"seats": 5}))
	if g.seatCount != 5 {
		t.Errorf("seats %d, want 5", g.seatCount)
	}
	for range 3 {
		if err := g.HandleJoin(NewHumanPlayer("X")); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.HandleJoin(NewHumanPlayer("Y")); !errors.Is(err, ErrGameFull) {
		t.Errorf("joining a full council: %v", err)
	}
	g.HandleMessage(host.ID, msg(MsgKick, map[string]string{"playerId": guest.ID}))
	if g.findPlayer(guest.ID) != nil {
		t.Error("kicked player still in the game")
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.msgs[guest.ID]) == 0 || rec.msgs[guest.ID][len(rec.msgs[guest.ID])-1].Type != MsgRemoved {
		t.Error("kicked player wasn't told")
	}
}

// TestAbsentHumanGame plays a game where the human never acts: the clocks
// make their moves, and the rule-based AI plays everyone else.
func TestAbsentHumanGame(t *testing.T) {
	for _, seats := range []int{5, 7, 10} {
		g, host, _ := newTestGame(t, nil)
		g.HandleMessage(host.ID, msg(MsgSetSeats, map[string]int{"seats": seats}))
		g.HandleMessage(host.ID, msg(MsgStart, nil))
		waitForStage(t, g, StageOver, 20*time.Second)
		g.mu.Lock()
		if g.eng.Winner == rules.FactionNone {
			t.Error("no winner")
		}
		if len(g.players) != seats {
			t.Errorf("%d players, want %d", len(g.players), seats)
		}
		g.mu.Unlock()
	}
}

// TestPlayingHuman plays a game where a human makes random legal moves from
// what their view shows, through the message handler.
func TestPlayingHuman(t *testing.T) {
	g, host, _ := newTestGame(t, nil)
	g.AttachClient(host.Token) // connected, so debates wait for them to be ready
	g.HandleMessage(host.ID, msg(MsgStart, nil))
	r := rand.New(rand.NewPCG(1, 2))
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		g.mu.Lock()
		v := g.view(host)
		g.mu.Unlock()
		if v.Stage == StageOver {
			if v.Result == nil || len(v.Result.Roles) != DefaultSeats {
				t.Fatal("no result")
			}
			return
		}
		gv, me := v.Game, v.Me
		pick := func(seats []int) int { return seats[r.IntN(len(seats))] }
		switch {
		case gv.Phase == rules.PhaseNomination && gv.Regent == me.Seat:
			g.HandleMessage(host.ID, msg(MsgNominate, map[string]int{"seat": pick(gv.Eligible)}))
		case gv.Phase == rules.PhaseVote && gv.YourVote == "" && v.Players[me.Seat].Alive:
			g.HandleMessage(host.ID, msg(MsgVote, map[string]string{"vote": "aye"}))
		case gv.Phase == rules.PhaseDraw && len(gv.Hand) == 3:
			g.HandleMessage(host.ID, msg(MsgDiscard, map[string]int{"index": r.IntN(3)}))
		case gv.Phase == rules.PhaseSeal && len(gv.Hand) == 2:
			g.HandleMessage(host.ID, msg(MsgSeal, map[string]int{"index": r.IntN(2)}))
		case gv.Phase == rules.PhaseVeto && gv.Regent == me.Seat:
			g.HandleMessage(host.ID, msg(MsgVetoAnswer, map[string]bool{"accept": true}))
		case gv.Phase == rules.PhasePower && gv.Regent == me.Seat:
			target := -1
			if len(gv.PowerTargets) > 0 {
				target = pick(gv.PowerTargets)
			}
			g.HandleMessage(host.ID, msg(MsgPower, map[string]int{"seat": target}))
		case gv.Phase == rules.PhaseDebate && v.Players[me.Seat].Alive && !v.Players[me.Seat].Ready:
			g.HandleMessage(host.ID, msg(MsgChat, map[string]string{"text": "I trust nobody, Sir Gareth."}))
			g.HandleMessage(host.ID, msg(MsgReady, nil))
		}
		time.Sleep(3 * time.Millisecond)
	}
	t.Fatal("game didn't finish")
}

// spyBrain records every situation it is asked about and answers with the
// rule-based brain, except that it sometimes gives an illegal answer.
type spyBrain struct {
	mu    sync.Mutex
	seen  []*agent.Situation
	calls int
}

func (b *spyBrain) Decide(_ context.Context, s *agent.Situation) (agent.Decision, error) {
	b.mu.Lock()
	b.seen = append(b.seen, s)
	b.calls++
	n := b.calls
	b.mu.Unlock()
	d := agent.DecideHeuristic(s)
	switch {
	case n%7 == 0:
		return d, errors.New("pretend the API failed")
	case n%5 == 0:
		d.Target = 99 // illegal; the game must recover
	}
	d.Say = "Hear me!"
	d.Thought = "thinking"
	return d, nil
}

// TestAIsOnlySeeTheirOwnSecrets checks that no situation given to an AI
// holds anything its knight shouldn't know, and that failing or illegal AI
// answers don't stall the game.
func TestAIsOnlySeeTheirOwnSecrets(t *testing.T) {
	brain := &spyBrain{}
	g, host, _ := newTestGame(t, brain)
	g.HandleMessage(host.ID, msg(MsgSetSeats, map[string]int{"seats": 8}))
	g.HandleMessage(host.ID, msg(MsgStart, nil))
	waitForStage(t, g, StageOver, 20*time.Second)

	g.mu.Lock()
	roles := g.eng.Roles
	thoughts := len(g.thoughts)
	g.mu.Unlock()
	brain.mu.Lock()
	defer brain.mu.Unlock()
	if len(brain.seen) == 0 {
		t.Fatal("the brain was never asked")
	}
	if thoughts == 0 {
		t.Error("no thoughts kept for the reveal")
	}
	for _, s := range brain.seen {
		if s.Role != roles[s.Seat] {
			t.Fatalf("seat %d told role %s, is %s", s.Seat, s.Role, roles[s.Seat])
		}
		if roles[s.Seat] == rules.RoleLoyal && (len(s.Allies) > 0 || s.DarkKnight >= 0) {
			t.Fatalf("loyal seat %d told of allies %v / dark knight %d", s.Seat, s.Allies, s.DarkKnight)
		}
		if roles[s.Seat] == rules.RoleDarkKnight && len(s.Allies) > 0 {
			t.Fatalf("8-seat Dark Knight told of allies %v", s.Allies)
		}
		for _, e := range s.Chronicle {
			if e.Event != nil && e.Event.Private && e.Event.To != s.Seat {
				t.Fatalf("seat %d saw seat %d's secret %s", s.Seat, e.Event.To, e.Event.Type)
			}
		}
		if s.Kind == agent.KindDiscard || s.Kind == agent.KindSeal {
			if len(s.Hand) == 0 {
				t.Fatalf("%s with no hand", s.Kind)
			}
		}
		prompt := agent.SituationPrompt(s)
		if roles[s.Seat] == rules.RoleLoyal && (strings.Contains(prompt, "is a Traitor") || strings.Contains(prompt, "is the Dark Knight")) {
			t.Fatalf("loyal prompt reveals roles:\n%s", prompt)
		}
	}
}

// TestSquireTakesOver checks a human who leaves mid-game is replaced by an
// AI, and that the game stops once no humans remain.
func TestSquireTakesOver(t *testing.T) {
	g, host, _ := newTestGame(t, nil)
	guest := NewHumanPlayer("Guest")
	if err := g.HandleJoin(guest); err != nil {
		t.Fatal(err)
	}
	g.HandleMessage(host.ID, msg(MsgStart, nil))
	g.AttachClient(guest.Token)
	g.DetachClient(guest.ID)
	time.Sleep(100 * time.Millisecond)
	g.mu.Lock()
	if guest.Human || !guest.Squire || guest.Persona == nil {
		t.Error("guest wasn't replaced by a squire")
	}
	if g.stopped {
		t.Error("game stopped with a human left")
	}
	g.mu.Unlock()

	g.AttachClient(host.Token)
	g.DetachClient(host.ID)
	time.Sleep(100 * time.Millisecond)
	if !g.IsEmpty() {
		t.Error("game should be empty")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.stopped {
		t.Error("game should stop with no humans left")
	}
}

func TestPlayAgain(t *testing.T) {
	g, host, _ := newTestGame(t, nil)
	g.HandleMessage(host.ID, msg(MsgSetSeats, map[string]int{"seats": 5}))
	g.HandleMessage(host.ID, msg(MsgStart, nil))
	waitForStage(t, g, StageOver, 20*time.Second)
	g.HandleMessage(host.ID, msg(MsgPlayAgain, nil))
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stage != StageLobby || len(g.players) != 1 || g.players[0] != host || host.Seat != -1 {
		t.Errorf("after play again: stage %s, %d players", g.stage, len(g.players))
	}
}

func TestChatRules(t *testing.T) {
	g, host, rec := newTestGame(t, nil)
	g.HandleMessage(host.ID, msg(MsgChat, map[string]string{"text": "hello"}))
	rec.mu.Lock()
	last := rec.msgs[host.ID][len(rec.msgs[host.ID])-1]
	rec.mu.Unlock()
	if last.Type != MsgError {
		t.Error("lobby chat should be refused")
	}
	if got := CleanChat("  a\x00b \n c  "); got != "a b c" {
		t.Errorf("CleanChat = %q", got)
	}
}
