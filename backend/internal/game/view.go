package game

import (
	"darkknight/internal/agent"
	"darkknight/internal/rules"
)

// The state a player is sent. It holds only what that player may see.
type stateView struct {
	Code      string       `json:"code"`
	Stage     Stage        `json:"stage"`
	HostID    string       `json:"hostId"`
	You       string       `json:"you"`
	SeatCount int          `json:"seatCount"`
	Players   []playerView `json:"players"`
	Game      *gameView    `json:"game,omitempty"`
	Me        *meView      `json:"me,omitempty"`
	Result    *resultView  `json:"result,omitempty"`
}

type playerView struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Human         bool   `json:"human"`
	Squire        bool   `json:"squire,omitempty"`
	Seat          int    `json:"seat"`
	Colour        string `json:"colour"`
	Tagline       string `json:"tagline,omitempty"`
	Connected     bool   `json:"connected"`
	Alive         bool   `json:"alive"`
	ProvenNotDark bool   `json:"provenNotDark,omitempty"`
	Interrogated  bool   `json:"interrogated,omitempty"`
	Voted         bool   `json:"voted,omitempty"`
	Ready         bool   `json:"ready,omitempty"`
}

type gameView struct {
	Phase        rules.Phase       `json:"phase"`
	Round        int               `json:"round"`
	Regent       int               `json:"regent"`
	Nominee      int               `json:"nominee"`
	Champion     int               `json:"champion"`
	LastRegent   int               `json:"lastRegent"`
	LastChampion int               `json:"lastChampion"`
	Noble        int               `json:"noble"`
	Shadow       int               `json:"shadow"`
	Unrest       int               `json:"unrest"`
	Deck         int               `json:"deck"`
	Hearth       int               `json:"hearth"`
	PowerTrack   []rules.Power     `json:"powerTrack"`
	VetoUnlocked bool              `json:"vetoUnlocked"`
	DebateCause  rules.DebateCause `json:"debateCause,omitempty"`
	PendingPower rules.Power       `json:"pendingPower,omitempty"`
	// Deadline is when the phase's time runs out (Unix ms), and PhaseMs how
	// long the phase was given.
	Deadline int64 `json:"deadline"`
	PhaseMs  int64 `json:"phaseMs"`
	// Eligible and PowerTargets are the legal choices for the Regent.
	Eligible     []int `json:"eligible,omitempty"`
	PowerTargets []int `json:"powerTargets,omitempty"`
	// Hand is the orders this player holds, if any.
	Hand     []rules.Order `json:"hand,omitempty"`
	CanVeto  bool          `json:"canVeto,omitempty"`
	YourVote rules.Vote    `json:"yourVote,omitempty"`
	// LastVotes is the most recent council vote, revealed.
	LastVotes []rules.Vote `json:"lastVotes,omitempty"`
	ChatOpen  bool         `json:"chatOpen"`
}

type meView struct {
	Seat       int        `json:"seat"`
	Role       rules.Role `json:"role"`
	Allies     []int      `json:"allies"`
	DarkKnight int        `json:"darkKnight"`
}

type resultView struct {
	Winner   rules.Faction   `json:"winner"`
	Reason   rules.WinReason `json:"reason"`
	Text     string          `json:"text"`
	Roles    []rules.Role    `json:"roles"`
	Thoughts []Thought       `json:"thoughts"`
}

// entryView is a chronicle entry as a player sees it.
type entryView struct {
	Seq     int             `json:"seq"`
	Round   int             `json:"round"`
	Kind    agent.EntryKind `json:"kind"`
	Speaker int             `json:"speaker"`
	Text    string          `json:"text"`
	Event   rules.EventType `json:"event,omitempty"`
	Order   rules.Order     `json:"order,omitempty"`
	Private bool            `json:"private,omitempty"`
}

func (g *Game) entryView(e agent.Entry, viewer int) entryView {
	v := entryView{Seq: e.Seq, Round: e.Round, Kind: e.Kind, Speaker: e.Speaker, Text: e.Text}
	if e.Event != nil {
		v.Text = agent.Describe(*e.Event, g.names(), viewer, e.Flavour)
		v.Event = e.Event.Type
		v.Order = e.Event.Order
		v.Private = e.Event.Private
	}
	return v
}

// sendStates sends every human their view of the game.
func (g *Game) sendStates() {
	for _, p := range g.players {
		if p.Human {
			g.send(p.ID, OutgoingMessage{Type: MsgState, Data: g.view(p)})
		}
	}
}

func (g *Game) view(viewer *Player) stateView {
	v := stateView{
		Code:      g.Code,
		Stage:     g.stage,
		HostID:    g.hostID,
		You:       viewer.ID,
		SeatCount: g.seatCount,
	}
	e := g.eng
	for _, p := range g.players {
		pv := playerView{
			ID:        p.ID,
			Name:      p.Name,
			Human:     p.Human,
			Squire:    p.Squire,
			Seat:      p.Seat,
			Colour:    p.Colour,
			Tagline:   p.Tagline,
			Connected: !p.Human || g.connected(p),
			Alive:     true,
		}
		if e != nil && p.Seat >= 0 {
			pv.Alive = e.Alive[p.Seat]
			pv.ProvenNotDark = e.ProvenNotDark[p.Seat]
			pv.Interrogated = e.Interrogated[p.Seat]
			pv.Voted = e.Phase == rules.PhaseVote && e.HasVoted(p.Seat)
			pv.Ready = g.ready[p.Seat]
		}
		v.Players = append(v.Players, pv)
	}
	if e == nil || g.stage == StageLobby {
		return v
	}

	seat := viewer.Seat
	gv := &gameView{
		Phase:        e.Phase,
		Round:        e.Round,
		Regent:       e.Regent,
		Nominee:      e.Nominee,
		Champion:     e.Champion,
		LastRegent:   e.LastRegent,
		LastChampion: e.LastChampion,
		Noble:        e.NobleEnacted,
		Shadow:       e.ShadowEnacted,
		Unrest:       e.Unrest,
		Deck:         e.DeckSize(),
		Hearth:       e.HearthSize(),
		PowerTrack:   rules.PowerTrack(e.Seats),
		VetoUnlocked: e.VetoUnlocked(),
		ChatOpen:     g.chatOpen(),
	}
	if g.stage == StagePlaying {
		gv.DebateCause = e.DebateCause
		gv.PendingPower = e.PendingPower
		gv.Deadline = g.deadline.UnixMilli()
		gv.PhaseMs = g.phaseLen.Milliseconds()
	}
	switch e.Phase {
	case rules.PhaseNomination:
		gv.Eligible = e.EligibleChampions()
	case rules.PhasePower:
		gv.PowerTargets = e.PowerTargets()
	case rules.PhaseVote:
		gv.YourVote = e.Votes[seat]
	case rules.PhaseDraw:
		if seat == e.Regent {
			gv.Hand = e.Hand
		}
	case rules.PhaseSeal:
		if seat == e.Champion {
			gv.Hand = e.Hand
			gv.CanVeto = e.CanProposeVeto()
		}
	}
	for i := len(g.chronicle) - 1; i >= 0; i-- {
		if ev := g.chronicle[i].Event; ev != nil && ev.Type == rules.EvVotes {
			gv.LastVotes = ev.Votes
			break
		}
	}
	v.Game = gv

	me := &meView{Seat: seat, Role: e.Roles[seat], Allies: e.KnownAllies(seat), DarkKnight: -1}
	if me.Role == rules.RoleDarkKnight {
		me.DarkKnight = seat
	}
	for _, a := range me.Allies {
		if e.Roles[a] == rules.RoleDarkKnight {
			me.DarkKnight = a
		}
	}
	if me.Allies == nil {
		me.Allies = []int{}
	}
	v.Me = me

	if g.stage == StageOver {
		v.Result = &resultView{
			Winner:   e.Winner,
			Reason:   e.Reason,
			Text:     agent.ReasonText(e.Reason),
			Roles:    e.Roles,
			Thoughts: g.thoughts,
		}
		if v.Result.Thoughts == nil {
			v.Result.Thoughts = []Thought{}
		}
	}
	return v
}
