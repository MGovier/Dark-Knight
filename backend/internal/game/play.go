package game

import (
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"

	"darkknight/internal/agent"
	"darkknight/internal/rules"
)

// Phase lengths. A phase ends early once everyone has acted; when the time
// runs out a default move is made (see onTimeout).
var phaseLengths = map[rules.Phase]time.Duration{
	rules.PhaseNomination: 60 * time.Second,
	rules.PhaseVote:       30 * time.Second,
	rules.PhaseDraw:       30 * time.Second,
	rules.PhaseSeal:       30 * time.Second,
	rules.PhaseVeto:       20 * time.Second,
	rules.PhasePower:      45 * time.Second,
}

var debateLengths = map[rules.DebateCause]time.Duration{
	rules.DebateAfterEnactment: 50 * time.Second,
	rules.DebateAfterVeto:      40 * time.Second,
	rules.DebateAfterRiot:      35 * time.Second,
	rules.DebateAfterRejection: 25 * time.Second,
}

// submitGrace is how long past a deadline moves are still accepted, so one
// sent as the clock runs out isn't lost to the default.
const submitGrace = 2 * time.Second

// chatInterval is the shortest time between one player's chat messages.
const chatInterval = time.Second

func (g *Game) scaled(d time.Duration) time.Duration {
	return time.Duration(float64(d) * g.timeScale)
}

func (g *Game) handleStart(p *Player) error {
	if p.ID != g.hostID {
		return errors.New("only the host can start the game")
	}
	if g.stage != StageLobby {
		return ErrGameStarted
	}
	if len(g.players) > g.seatCount {
		return errors.New("too many knights for the council")
	}
	// Each game costs AI calls, so "play again" counts against the same
	// daily limit as creating a game.
	if g.games > 0 && g.startLimit != nil && !g.startLimit(p.IP) {
		return ErrDailyLimit
	}
	g.games++
	g.fillWithAI()
	g.rng.Shuffle(len(g.players), func(i, j int) { g.players[i], g.players[j] = g.players[j], g.players[i] })
	for i, q := range g.players {
		q.Seat = i
		q.Colour = Colours[i%len(Colours)]
	}
	eng, err := rules.New(g.seatCount, g.rng)
	if err != nil {
		return err
	}
	log.Printf("[game %s] starting with %d knights (%d human)", g.Code, g.seatCount, len(g.humans()))
	g.eng = eng
	g.stage = StagePlaying
	g.lastStep = -1
	g.chronicle = nil
	g.titles = nil
	g.thoughts = nil
	g.notes = make([][]string, g.seatCount)
	g.seq = 0
	g.aiCalls = 0
	for _, q := range g.players {
		g.send(q.ID, OutgoingMessage{Type: MsgChronicle, Data: map[string]any{"entries": []entryView{}, "reset": true}})
	}
	g.addNotice("The council convenes in the Great Hall. Somewhere among you sits the Dark Knight.")
	g.afterChange()
	return nil
}

// fillWithAI adds AI knights until the council is full.
func (g *Game) fillWithAI() {
	var free []*agent.Persona
	for i := range agent.Personas {
		p := &agent.Personas[i]
		taken := false
		for _, q := range g.players {
			if strings.EqualFold(q.Name, p.Name) {
				taken = true
			}
		}
		if !taken {
			free = append(free, p)
		}
	}
	g.rng.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	for len(g.players) < g.seatCount && len(free) > 0 {
		g.players = append(g.players, newAIPlayer(free[0]))
		free = free[1:]
	}
}

func (g *Game) seatPlayer(seat int) *Player {
	if seat < 0 || seat >= len(g.players) {
		return nil
	}
	return g.players[seat]
}

func (g *Game) names() []string {
	out := make([]string, len(g.players))
	for i, p := range g.players {
		out[i] = p.Name
	}
	return out
}

// handleMove applies a game move from a human player.
func (g *Game) handleMove(p *Player, msg IncomingMessage) error {
	if g.stage != StagePlaying || p.Seat < 0 {
		return errors.New("the game isn't in progress")
	}
	var d struct {
		Seat   int    `json:"seat"`
		Index  int    `json:"index"`
		Vote   string `json:"vote"`
		Accept bool   `json:"accept"`
	}
	if len(msg.Data) > 0 {
		if err := json.Unmarshal(msg.Data, &d); err != nil {
			return errors.New("invalid message")
		}
	}
	e := g.eng
	var err error
	switch msg.Type {
	case MsgNominate:
		err = e.Nominate(p.Seat, d.Seat)
	case MsgVote:
		err = e.CastVote(p.Seat, rules.Vote(d.Vote))
	case MsgDiscard:
		err = e.Discard(p.Seat, d.Index)
	case MsgSeal:
		err = e.Seal(p.Seat, d.Index)
	case MsgVeto:
		err = e.ProposeVeto(p.Seat)
	case MsgVetoAnswer:
		err = e.AnswerVeto(p.Seat, d.Accept)
	case MsgPower:
		err = e.UsePower(p.Seat, d.Seat)
	case MsgReady:
		if e.Phase != rules.PhaseDebate || !e.Alive[p.Seat] {
			return rules.ErrWrongPhase
		}
		if g.ready[p.Seat] {
			return nil // already ready: nothing changes, so nothing to send
		}
		g.ready[p.Seat] = true
		g.maybeEndDebate()
		g.sendStates()
		return nil
	default:
		return errors.New("unknown message")
	}
	if err != nil {
		return err
	}
	g.afterChange()
	return nil
}

// afterChange is called after every change to the engine: it records new
// events, sets up a new phase if one began, and sends everyone their view.
func (g *Game) afterChange() {
	for _, e := range g.eng.TakeEvents() {
		g.addEvent(e)
	}
	if g.eng.Step != g.lastStep {
		g.lastStep = g.eng.Step
		g.onNewStep()
	}
	g.sendStates()
}

func (g *Game) onNewStep() {
	g.pending = make(map[int]bool)
	g.ready = make(map[int]bool)
	g.speakQueue = nil
	g.aiLines = 0
	e := g.eng
	if e.Phase == rules.PhaseOver {
		g.finish()
		return
	}
	length := phaseLengths[e.Phase]
	if e.Phase == rules.PhaseDebate {
		length = debateLengths[e.DebateCause]
	}
	g.startTimer(g.scaled(length), e.Step)
	if e.Phase == rules.PhaseDebate {
		g.startDebate()
	}
	g.scheduleAI()
}

func (g *Game) stopTimer() {
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
}

func (g *Game) startTimer(d time.Duration, step int) {
	g.stopTimer()
	g.deadline = time.Now().Add(d)
	g.phaseLen = d
	g.timer = time.AfterFunc(d+g.scaled(submitGrace), func() {
		defer g.recoverPanic("phase timer")
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.stopped || g.eng == nil || g.stage != StagePlaying || g.eng.Step != step {
			return
		}
		g.onTimeout()
		g.afterChange()
	})
}

// onTimeout makes the default move for whoever hasn't acted in time.
func (g *Game) onTimeout() {
	e := g.eng
	pick := func(options []int) int {
		if len(options) == 0 {
			return -1
		}
		return options[g.rng.IntN(len(options))]
	}
	var err error
	switch e.Phase {
	case rules.PhaseNomination:
		err = e.Nominate(e.Regent, pick(e.EligibleChampions()))
	case rules.PhaseVote:
		e.ForceVotes(rules.VoteNay)
	case rules.PhaseDraw:
		err = e.Discard(e.Regent, g.rng.IntN(len(e.Hand)))
	case rules.PhaseSeal:
		err = e.Seal(e.Champion, g.rng.IntN(len(e.Hand)))
	case rules.PhaseVeto:
		err = e.AnswerVeto(e.Regent, false)
	case rules.PhaseDebate:
		err = e.EndDebate()
	case rules.PhasePower:
		err = e.UsePower(e.Regent, pick(e.PowerTargets()))
	}
	if err != nil {
		log.Printf("[game %s] timeout move in %s failed: %v", g.Code, e.Phase, err)
	}
}

func (g *Game) finish() {
	g.stopTimer()
	g.stage = StageOver
	g.speakQueue = nil
	log.Printf("[game %s] over: %s (%s)", g.Code, g.eng.Winner, g.eng.Reason)
}

// addEntry appends to the chronicle and sends it to everyone who may see it.
func (g *Game) addEntry(entry agent.Entry) {
	g.seq++
	entry.Seq = g.seq
	if g.eng != nil {
		entry.Round = g.eng.Round
	}
	g.chronicle = append(g.chronicle, entry)
	for _, p := range g.players {
		if !p.Human || !entry.VisibleTo(p.Seat) {
			continue
		}
		g.send(p.ID, OutgoingMessage{Type: MsgChronicle, Data: map[string]any{
			"entries": []entryView{g.entryView(entry, p.Seat)},
		}})
	}
}

func (g *Game) addEvent(e rules.Event) {
	entry := agent.Entry{Kind: agent.EntryEvent, Event: &e, Speaker: -1}
	if e.Type == rules.EvEnacted {
		entry.Flavour = orderTitle(e.Order, g.titles, g.rng)
		g.titles = append(g.titles, entry.Flavour)
	}
	g.addEntry(entry)
}

func (g *Game) addNotice(text string) {
	g.addEntry(agent.Entry{Kind: agent.EntryNotice, Speaker: -1, Text: text})
}

// chatOpen reports whether knights may talk now. Nobody talks while orders
// are being drawn and sealed.
func (g *Game) chatOpen() bool {
	if g.stage == StageOver {
		return true
	}
	if g.stage != StagePlaying {
		return false
	}
	switch g.eng.Phase {
	case rules.PhaseDraw, rules.PhaseSeal, rules.PhaseVeto:
		return false
	}
	return true
}

func (g *Game) handleChat(p *Player, data json.RawMessage) error {
	var d struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(data, &d) != nil {
		return errors.New("invalid message")
	}
	text := CleanChat(d.Text)
	if text == "" {
		return nil
	}
	if !g.chatOpen() {
		return errors.New("silence! Orders are being sealed")
	}
	if g.stage == StagePlaying && !g.eng.Alive[p.Seat] {
		return errors.New("the banished can't speak")
	}
	if time.Since(g.lastChat[p.ID]) < chatInterval {
		return errors.New("slow down")
	}
	g.lastChat[p.ID] = time.Now()
	g.addEntry(agent.Entry{Kind: agent.EntryChat, Speaker: p.Seat, Text: text})
	if g.stage == StagePlaying {
		g.queueReply(text)
	}
	return nil
}
