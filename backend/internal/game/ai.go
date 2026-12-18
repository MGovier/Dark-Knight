package game

import (
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"darkknight/internal/agent"
	"darkknight/internal/rules"
)

const (
	// aiTimeout bounds one AI decision. A late answer is replaced by the
	// rule-based brain's.
	aiTimeout = 25 * time.Second
	// maxAILines caps the AI chat lines in one step, to keep the chat
	// readable and the cost bounded.
	maxAILines = 8
	// maxNotes is how many of its own earlier thoughts an AI is reminded of.
	maxNotes = 10
	// maxSayLen caps an AI chat line, in characters.
	maxSayLen = 240
	// maxAICallsPerGame caps the calls to the brain (the paid AI API) in one
	// game; past it the rule-based brain plays the AI knights. A full game
	// usually takes far fewer, so this only stops a game being stretched
	// out, with endless chat, to run up the bill.
	maxAICallsPerGame = 400
)

// speakRequest is an AI knight waiting for its turn to speak.
type speakRequest struct {
	seat   int
	reason agent.SpeakReason
}

// thinkTime is how long an AI waits before acting, so it feels like a person
// at the table (and so a Regent hears some lobbying before nominating).
func (g *Game) thinkTime(kind agent.Kind) time.Duration {
	lo, hi := 1500, 3500 // ms
	switch kind {
	case agent.KindNominate:
		lo, hi = 5000, 9000
	case agent.KindVote:
		lo, hi = 2000, 6000
	case agent.KindPower:
		lo, hi = 3000, 6000
	case agent.KindSpeak:
		lo, hi = 800, 2200
	}
	return g.scaled(time.Duration(lo+g.rng.IntN(hi-lo)) * time.Millisecond)
}

func (g *Game) isAI(seat int) bool {
	p := g.seatPlayer(seat)
	return p != nil && !p.Human
}

// scheduleAI asks every AI knight that owes a move in the current step for
// one.
func (g *Game) scheduleAI() {
	if g.stopped || g.stage != StagePlaying {
		return
	}
	e := g.eng
	switch e.Phase {
	case rules.PhaseNomination:
		g.askAI(e.Regent, agent.KindNominate)
	case rules.PhaseVote:
		for seat := range e.Seats {
			if e.Alive[seat] && !e.HasVoted(seat) {
				g.askAI(seat, agent.KindVote)
			}
		}
	case rules.PhaseDraw:
		g.askAI(e.Regent, agent.KindDiscard)
	case rules.PhaseSeal:
		g.askAI(e.Champion, agent.KindSeal)
	case rules.PhaseVeto:
		g.askAI(e.Regent, agent.KindVeto)
	case rules.PhasePower:
		g.askAI(e.Regent, agent.KindPower)
	}
}

// askAI starts an AI decision for seat, unless it is human or already
// deciding. The result is only applied if the step hasn't moved on.
func (g *Game) askAI(seat int, kind agent.Kind) {
	if !g.isAI(seat) || g.pending[seat] {
		return
	}
	g.pending[seat] = true
	step := g.eng.Step
	delay := g.thinkTime(kind)
	go func() {
		defer g.recoverPanic("AI decision")
		select {
		case <-time.After(delay):
		case <-g.ctx.Done():
			return
		}
		g.mu.Lock()
		if g.stopped || g.eng == nil || g.eng.Step != step {
			g.mu.Unlock()
			return
		}
		s := g.situation(seat, kind)
		useBrain := g.reserveAICall(s)
		g.mu.Unlock()

		d := g.decide(s, useBrain)

		g.mu.Lock()
		defer g.mu.Unlock()
		if g.stopped || g.eng == nil || g.eng.Step != step {
			return
		}
		g.applyAI(seat, kind, d)
	}()
}

// trivial reports whether a decision has only one sensible answer, so no
// LLM call is needed.
func trivial(s *agent.Situation) bool {
	switch s.Kind {
	case agent.KindDiscard:
		return !slices.Contains(s.Hand, rules.Noble) || !slices.Contains(s.Hand, rules.Shadow)
	case agent.KindSeal:
		return !s.CanVeto && (!slices.Contains(s.Hand, rules.Noble) || !slices.Contains(s.Hand, rules.Shadow))
	case agent.KindNominate:
		return len(s.Options) <= 1
	case agent.KindPower:
		return s.Power == rules.PowerScry || len(s.Options) <= 1
	}
	return false
}

// reserveAICall reports whether the brain should make the decision for s,
// and if so counts the call against the game's cap. Called with the lock
// held.
func (g *Game) reserveAICall(s *agent.Situation) bool {
	if g.brain == nil || trivial(s) {
		return false
	}
	if g.aiCalls >= maxAICallsPerGame {
		if g.aiCalls == maxAICallsPerGame {
			log.Printf("[game %s] reached %d AI calls; the rule-based brain plays on", g.Code, maxAICallsPerGame)
			g.aiCalls++ // log once
		}
		return false
	}
	g.aiCalls++
	return true
}

// decide asks the brain if useBrain is set, falling back to the rule-based
// brain if it fails. It is called without the game lock.
func (g *Game) decide(s *agent.Situation, useBrain bool) agent.Decision {
	if !useBrain {
		return agent.DecideHeuristic(s)
	}
	ctx, cancel := context.WithTimeout(g.ctx, aiTimeout)
	defer cancel()
	d, err := g.brain.Decide(ctx, s)
	if err != nil {
		if g.ctx.Err() == nil {
			log.Printf("[game %s] AI %s (%s) failed, using rule-based move: %v", g.Code, s.Persona.Name, s.Kind, err)
		}
		return agent.DecideHeuristic(s)
	}
	return d
}

// applyAI makes an AI knight's move. Called with the lock held.
func (g *Game) applyAI(seat int, kind agent.Kind, d agent.Decision) {
	e := g.eng
	g.remember(seat, kind, d.Thought)
	if d.Say != "" && kind != agent.KindSpeak {
		g.aiSay(seat, d.Say)
	}
	var err error
	switch kind {
	case agent.KindNominate:
		err = e.Nominate(seat, d.Target)
	case agent.KindVote:
		v := d.Vote
		if v != rules.VoteAye {
			v = rules.VoteNay
		}
		err = e.CastVote(seat, v)
	case agent.KindDiscard:
		err = e.Discard(seat, d.Index)
	case agent.KindSeal:
		if d.Veto && e.CanProposeVeto() {
			err = e.ProposeVeto(seat)
		} else {
			err = e.Seal(seat, d.Index)
		}
	case agent.KindVeto:
		err = e.AnswerVeto(seat, d.Veto)
	case agent.KindPower:
		err = e.UsePower(seat, d.Target)
	}
	if err != nil {
		// A bad answer: fall back to a rule-based move for the same
		// situation, which is always legal.
		log.Printf("[game %s] AI move %s for seat %d rejected (%v); using rule-based move", g.Code, kind, seat, err)
		g.applyHeuristic(seat, kind, agent.DecideHeuristic(g.situation(seat, kind)))
	}
	g.afterChange()
}

// applyHeuristic makes a rule-based move, whose answers are always legal.
func (g *Game) applyHeuristic(seat int, kind agent.Kind, d agent.Decision) {
	e := g.eng
	var err error
	switch kind {
	case agent.KindNominate:
		err = e.Nominate(seat, d.Target)
	case agent.KindVote:
		err = e.CastVote(seat, d.Vote)
	case agent.KindDiscard:
		err = e.Discard(seat, d.Index)
	case agent.KindSeal:
		if d.Veto {
			err = e.ProposeVeto(seat)
		} else {
			err = e.Seal(seat, d.Index)
		}
	case agent.KindVeto:
		err = e.AnswerVeto(seat, d.Veto)
	case agent.KindPower:
		err = e.UsePower(seat, d.Target)
	}
	if err != nil {
		log.Printf("[game %s] rule-based move %s for seat %d failed: %v", g.Code, kind, seat, err)
	}
}

// remember keeps an AI knight's private thought, for its later decisions
// and for the reveal after the game.
func (g *Game) remember(seat int, kind agent.Kind, thought string) {
	thought = strings.TrimSpace(thought)
	if thought == "" {
		return
	}
	thought = Truncate(thought, 400)
	round := g.eng.Round
	g.notes[seat] = append(g.notes[seat], thought)
	if len(g.notes[seat]) > maxNotes {
		g.notes[seat] = g.notes[seat][1:]
	}
	g.thoughts = append(g.thoughts, Thought{Seat: seat, Round: round, Kind: kind, Text: thought})
}

// aiSay posts an AI knight's chat line, if chat is open and the cap allows.
func (g *Game) aiSay(seat int, text string) {
	text = Truncate(CleanChat(text), maxSayLen)
	if text == "" || !g.chatOpen() || g.aiLines >= maxAILines || !g.eng.Alive[seat] {
		return
	}
	g.aiLines++
	g.addEntry(agent.Entry{Kind: agent.EntryChat, Speaker: seat, Text: text})
}

// situation builds what the knight in seat knows. Called with the lock held.
func (g *Game) situation(seat int, kind agent.Kind) *agent.Situation {
	e := g.eng
	p := g.players[seat]
	s := &agent.Situation{
		Kind:       kind,
		Seat:       seat,
		Persona:    p.Persona,
		Role:       e.Roles[seat],
		Allies:     e.KnownAllies(seat),
		DarkKnight: -1,
		Board: agent.Board{
			Seats:        e.Seats,
			Round:        e.Round,
			Noble:        e.NobleEnacted,
			Shadow:       e.ShadowEnacted,
			Unrest:       e.Unrest,
			Deck:         e.DeckSize(),
			PowerTrack:   rules.PowerTrack(e.Seats),
			Regent:       e.Regent,
			Nominee:      e.Nominee,
			LastRegent:   e.LastRegent,
			LastChampion: e.LastChampion,
		},
		Notes: slices.Clone(g.notes[seat]),
	}
	if s.Role == rules.RoleDarkKnight {
		s.DarkKnight = seat
	}
	for _, a := range s.Allies {
		if e.Roles[a] == rules.RoleDarkKnight {
			s.DarkKnight = a
		}
	}
	for i, q := range g.players {
		s.Knights = append(s.Knights, agent.Knight{
			Seat:          i,
			Name:          q.Name,
			Alive:         e.Alive[i],
			ProvenNotDark: e.ProvenNotDark[i],
			Interrogated:  e.Interrogated[i],
		})
	}
	for _, entry := range g.chronicle {
		if entry.VisibleTo(seat) {
			s.Chronicle = append(s.Chronicle, entry)
		}
	}
	switch kind {
	case agent.KindNominate:
		s.Options = e.EligibleChampions()
	case agent.KindDiscard, agent.KindSeal:
		s.Hand = slices.Clone(e.Hand)
		s.CanVeto = kind == agent.KindSeal && e.CanProposeVeto()
	case agent.KindPower:
		s.Power = e.PendingPower
		s.Options = e.PowerTargets()
	}
	return s
}

// startDebate lines up the AI knights who will speak: the outgoing
// government first, to claim what they saw, then a few others.
func (g *Game) startDebate() {
	e := g.eng
	var queue []speakRequest
	queued := map[int]bool{}
	if e.DebateCause == rules.DebateAfterEnactment || e.DebateCause == rules.DebateAfterVeto {
		for _, seat := range []int{e.LastRegent, e.LastChampion} {
			if seat >= 0 && e.Alive[seat] && g.isAI(seat) {
				queue = append(queue, speakRequest{seat, agent.SpeakClaim})
				queued[seat] = true
			}
		}
	}
	commenters := 2
	if e.DebateCause == rules.DebateAfterRejection {
		commenters = 1
	}
	for _, seat := range g.pickSpeakers(commenters, queued) {
		queue = append(queue, speakRequest{seat, agent.SpeakComment})
	}
	g.speakQueue = queue
	g.pumpSpeech()
}

// pickSpeakers picks up to n living AI knights not in exclude, at random,
// weighted by how talkative they are.
func (g *Game) pickSpeakers(n int, exclude map[int]bool) []int {
	var out []int
	chosen := map[int]bool{}
	for range n {
		total := 0
		for seat, p := range g.players {
			if g.isAI(seat) && g.eng.Alive[seat] && !exclude[seat] && !chosen[seat] {
				total += max(p.Persona.Talkative, 1)
			}
		}
		if total == 0 {
			break
		}
		r := g.rng.IntN(total)
		for seat, p := range g.players {
			if !g.isAI(seat) || !g.eng.Alive[seat] || exclude[seat] || chosen[seat] {
				continue
			}
			r -= max(p.Persona.Talkative, 1)
			if r < 0 {
				chosen[seat] = true
				out = append(out, seat)
				break
			}
		}
	}
	return out
}

// queueReply lines up an AI reply to a human's chat message: from a knight
// it names if there is one, otherwise, some of the time, from anyone.
func (g *Game) queueReply(text string) {
	if g.aiLines+len(g.speakQueue) >= maxAILines {
		return
	}
	for _, r := range g.speakQueue {
		if r.reason == agent.SpeakReply {
			return // one reply waiting is enough
		}
	}
	lower := strings.ToLower(text)
	seat := -1
	for i, p := range g.players {
		if !g.isAI(i) || !g.eng.Alive[i] {
			continue
		}
		for _, word := range strings.Fields(strings.ToLower(p.Name)) {
			if len(word) > 3 && strings.Contains(lower, word) {
				seat = i
			}
		}
	}
	if seat < 0 {
		if g.rng.IntN(10) >= 6 {
			return
		}
		picked := g.pickSpeakers(1, nil)
		if len(picked) == 0 {
			return
		}
		seat = picked[0]
	}
	g.speakQueue = append(g.speakQueue, speakRequest{seat, agent.SpeakReply})
	g.pumpSpeech()
}

// pumpSpeech lets the next AI knight in the queue speak, one at a time so
// each hears what was said before.
func (g *Game) pumpSpeech() {
	if g.speaking || g.stopped || g.stage != StagePlaying {
		return
	}
	if len(g.speakQueue) == 0 {
		g.maybeEndDebate()
		return
	}
	req := g.speakQueue[0]
	g.speakQueue = g.speakQueue[1:]
	g.speaking = true
	step := g.eng.Step
	delay := g.thinkTime(agent.KindSpeak)
	go func() {
		defer g.recoverPanic("AI speech")
		var d agent.Decision
		ok := false
		select {
		case <-time.After(delay):
			g.mu.Lock()
			if !g.stopped && g.eng != nil && g.eng.Step == step && g.chatOpen() && g.eng.Alive[req.seat] {
				s := g.situation(req.seat, agent.KindSpeak)
				s.Speak = req.reason
				useBrain := g.reserveAICall(s)
				g.mu.Unlock()
				d = g.decide(s, useBrain)
				ok = true
				g.mu.Lock()
			}
		case <-g.ctx.Done():
			g.mu.Lock()
		}
		defer g.mu.Unlock()
		g.speaking = false
		if ok && !g.stopped && g.eng != nil && g.eng.Step == step {
			g.remember(req.seat, agent.KindSpeak, d.Thought)
			g.aiSay(req.seat, d.Say)
		}
		g.pumpSpeech()
	}()
}

// maybeEndDebate ends the debate early once every AI knight has had their
// say and every living, connected human has asked to move on.
func (g *Game) maybeEndDebate() {
	e := g.eng
	if g.stage != StagePlaying || e.Phase != rules.PhaseDebate || g.speaking || len(g.speakQueue) > 0 {
		return
	}
	for _, p := range g.players {
		if g.connected(p) && e.Alive[p.Seat] && !g.ready[p.Seat] {
			return
		}
	}
	if err := e.EndDebate(); err != nil {
		return
	}
	g.afterChange()
}
