package rules

import "math/rand/v2"

// Engine holds the state of one game. It is not safe for concurrent use; the
// game room serialises access to it.
type Engine struct {
	Seats int
	Roles []Role
	Alive []bool

	Phase Phase
	// Step changes on every phase change, so callers can tell when a decision
	// they were waiting on is no longer wanted.
	Step int
	// Round counts nominations, starting at 1.
	Round int

	NobleEnacted  int
	ShadowEnacted int
	Unrest        int

	Regent   int
	Nominee  int // the nominated, then elected, Champion; -1 when none
	Champion int // the elected Champion during legislation; -1 otherwise
	// LastRegent and LastChampion are the last elected government, who are
	// term-limited. -1 when none.
	LastRegent   int
	LastChampion int

	Votes []Vote
	// Hand is the orders held by the Regent (3) or Champion (2) during
	// legislation.
	Hand []Order

	// PendingPower is the power the Regent must use after the debate.
	PendingPower Power
	// DebateCause says what the current debate follows.
	DebateCause DebateCause

	// ProvenNotDark marks knights elected Champion with 3+ Shadow orders in
	// force, who therefore can't be the Dark Knight.
	ProvenNotDark []bool
	Interrogated  []bool

	Winner Faction
	Reason WinReason

	// History is every event so far, oldest first.
	History []Event

	deck   []Order
	hearth []Order
	// rotation is the seat whose turn it is in the normal order of Regents.
	// Name the Heir sets heir, which takes the chair once without moving it.
	rotation    int
	heir        int
	vetoRefused bool
	events      []Event
	rng         *rand.Rand
}

// New sets up a game for seats knights: deals roles, shuffles the chest and
// picks the first Regent. rng is used for every random choice, so a seeded
// one gives a reproducible game.
func New(seats int, rng *rand.Rand) (*Engine, error) {
	if seats < MinSeats || seats > MaxSeats {
		return nil, ErrBadSeatNumber
	}
	g := &Engine{
		Seats:         seats,
		Roles:         make([]Role, seats),
		Alive:         make([]bool, seats),
		Votes:         make([]Vote, seats),
		ProvenNotDark: make([]bool, seats),
		Interrogated:  make([]bool, seats),
		Nominee:       -1,
		Champion:      -1,
		LastRegent:    -1,
		LastChampion:  -1,
		heir:          -1,
		rng:           rng,
	}
	for i := range g.Alive {
		g.Alive[i] = true
	}

	roles := []Role{RoleDarkKnight}
	for range TraitorCount(seats) {
		roles = append(roles, RoleTraitor)
	}
	for len(roles) < seats {
		roles = append(roles, RoleLoyal)
	}
	rng.Shuffle(len(roles), func(i, j int) { roles[i], roles[j] = roles[j], roles[i] })
	copy(g.Roles, roles)

	for range NobleCards {
		g.deck = append(g.deck, Noble)
	}
	for range ShadowCards {
		g.deck = append(g.deck, Shadow)
	}
	g.shuffle(g.deck)

	g.rotation = rng.IntN(seats)
	g.startNomination(g.rotation)
	return g, nil
}

func (g *Engine) shuffle(o []Order) {
	g.rng.Shuffle(len(o), func(i, j int) { o[i], o[j] = o[j], o[i] })
}

func (g *Engine) setPhase(p Phase) {
	g.Phase = p
	g.Step++
}

// DeckSize and HearthSize are the cards left to draw and burned.
func (g *Engine) DeckSize() int   { return len(g.deck) }
func (g *Engine) HearthSize() int { return len(g.hearth) }

// DarkKnight returns the Dark Knight's seat.
func (g *Engine) DarkKnight() int {
	for i, r := range g.Roles {
		if r == RoleDarkKnight {
			return i
		}
	}
	return -1
}

// AliveCount is the number of knights not banished.
func (g *Engine) AliveCount() int {
	n := 0
	for _, a := range g.Alive {
		if a {
			n++
		}
	}
	return n
}

// KnownAllies returns the seats the knight in seat knows to be on the Shadow,
// not counting themselves. Loyal knights know nobody.
func (g *Engine) KnownAllies(seat int) []int {
	switch g.Roles[seat] {
	case RoleTraitor:
	case RoleDarkKnight:
		if !DarkKnightKnowsAllies(g.Seats) {
			return nil
		}
	default:
		return nil
	}
	var allies []int
	for i, r := range g.Roles {
		if i != seat && r != RoleLoyal {
			allies = append(allies, i)
		}
	}
	return allies
}

// VetoUnlocked reports whether the Royal Veto is available.
func (g *Engine) VetoUnlocked() bool { return g.ShadowEnacted >= VetoThreshold }

// CanProposeVeto reports whether the Champion may propose a veto now.
func (g *Engine) CanProposeVeto() bool {
	return g.Phase == PhaseSeal && g.VetoUnlocked() && !g.vetoRefused
}

// HasVoted reports whether seat has voted in the current council vote.
func (g *Engine) HasVoted(seat int) bool { return g.Votes[seat] != VoteNone }

// Eligible reports whether seat may be nominated Champion by the current
// Regent.
func (g *Engine) Eligible(seat int) bool {
	if seat < 0 || seat >= g.Seats || !g.Alive[seat] || seat == g.Regent || seat == g.LastChampion {
		return false
	}
	// With only 5 knights left, only the last Champion is term-limited.
	return seat != g.LastRegent || g.AliveCount() <= 5
}

// EligibleChampions lists the seats the Regent may nominate.
func (g *Engine) EligibleChampions() []int {
	var out []int
	for i := range g.Seats {
		if g.Eligible(i) {
			out = append(out, i)
		}
	}
	return out
}

// ValidPowerTarget reports whether the Regent may use the pending power on
// target.
func (g *Engine) ValidPowerTarget(target int) bool {
	if g.Phase != PhasePower {
		return false
	}
	if g.PendingPower == PowerScry {
		return true // no target
	}
	if target < 0 || target >= g.Seats || target == g.Regent || !g.Alive[target] {
		return false
	}
	return g.PendingPower != PowerInterrogate || !g.Interrogated[target]
}

// PowerTargets lists the valid targets for the pending power (none for
// Scrying).
func (g *Engine) PowerTargets() []int {
	if g.Phase != PhasePower || g.PendingPower == PowerScry {
		return nil
	}
	var out []int
	for i := range g.Seats {
		if g.ValidPowerTarget(i) {
			out = append(out, i)
		}
	}
	return out
}

func (g *Engine) startNomination(regent int) {
	g.Round++
	g.Regent = regent
	g.Nominee = -1
	g.Champion = -1
	g.Hand = nil
	g.vetoRefused = false
	for i := range g.Votes {
		g.Votes[i] = VoteNone
	}
	g.setPhase(PhaseNomination)
	e := g.newEvent(EvRegency)
	e.Regent = regent
	g.emit(e)
}

func (g *Engine) nextAlive(from int) int {
	for i := 1; i <= g.Seats; i++ {
		s := (from + i) % g.Seats
		if g.Alive[s] {
			return s
		}
	}
	return from
}

// advanceRegency passes the chair to the next Regent: the named heir if
// there is one, otherwise the next living knight in rotation.
func (g *Engine) advanceRegency() {
	if g.heir >= 0 {
		heir := g.heir
		g.heir = -1
		g.startNomination(heir)
		return
	}
	g.rotation = g.nextAlive(g.rotation)
	g.startNomination(g.rotation)
}

// Nominate has the Regent in seat nominate target as Champion.
func (g *Engine) Nominate(seat, target int) error {
	if g.Phase != PhaseNomination {
		return ErrWrongPhase
	}
	if seat != g.Regent {
		return ErrNotYourTurn
	}
	if !g.Eligible(target) {
		return ErrBadTarget
	}
	g.Nominee = target
	g.setPhase(PhaseVote)
	e := g.newEvent(EvNomination)
	e.Regent, e.Champion = g.Regent, target
	g.emit(e)
	return nil
}

// CastVote records seat's vote. Once every living knight has voted the vote
// is resolved.
func (g *Engine) CastVote(seat int, v Vote) error {
	if g.Phase != PhaseVote {
		return ErrWrongPhase
	}
	if seat < 0 || seat >= g.Seats || !g.Alive[seat] {
		return ErrBanished
	}
	if v != VoteAye && v != VoteNay {
		return ErrBadTarget
	}
	if g.Votes[seat] != VoteNone {
		return ErrAlreadyVoted
	}
	g.Votes[seat] = v
	for i, a := range g.Alive {
		if a && g.Votes[i] == VoteNone {
			return nil
		}
	}
	g.resolveVote()
	return nil
}

// ForceVotes casts v for every living knight who hasn't voted, which
// resolves the vote. It is used when the vote's time runs out.
func (g *Engine) ForceVotes(v Vote) {
	if g.Phase != PhaseVote {
		return
	}
	for i, a := range g.Alive {
		if a && g.Votes[i] == VoteNone {
			g.Votes[i] = v
		}
	}
	g.resolveVote()
}

func (g *Engine) resolveVote() {
	ayes := 0
	for _, v := range g.Votes {
		if v == VoteAye {
			ayes++
		}
	}
	passed := ayes*2 > g.AliveCount()
	if passed {
		g.Unrest = 0
	} else {
		g.Unrest++
	}
	e := g.newEvent(EvVotes)
	e.Regent, e.Champion = g.Regent, g.Nominee
	e.Votes = append([]Vote(nil), g.Votes...)
	e.Passed = passed
	g.emit(e)

	if !passed {
		if g.Unrest >= MaxUnrest {
			g.riot()
		} else {
			g.startDebate(DebateAfterRejection)
		}
		return
	}

	g.Champion = g.Nominee
	g.LastRegent, g.LastChampion = g.Regent, g.Champion
	if g.ShadowEnacted >= UsurpationThreshold {
		if g.Roles[g.Champion] == RoleDarkKnight {
			g.end(FactionShadow, ReasonUsurpation)
			return
		}
		if !g.ProvenNotDark[g.Champion] {
			g.ProvenNotDark[g.Champion] = true
			e := g.newEvent(EvNotDark)
			e.Target = g.Champion
			g.emit(e)
		}
	}
	g.ensureDeck(3)
	g.Hand = append([]Order(nil), g.deck[:3]...)
	g.deck = g.deck[3:]
	g.setPhase(PhaseDraw)
	d := g.newEvent(EvDrew)
	d.Private, d.To = true, g.Regent
	d.Orders = append([]Order(nil), g.Hand...)
	g.emit(d)
}

// riot enacts the top order of the chest after three failed votes. No power
// is granted and term limits are forgotten.
func (g *Engine) riot() {
	g.ensureDeck(1)
	order := g.deck[0]
	g.deck = g.deck[1:]
	g.Unrest = 0
	g.LastRegent, g.LastChampion = -1, -1
	g.enact(order, true)
	if g.Phase == PhaseOver {
		return
	}
	g.refillDeck()
	g.startDebate(DebateAfterRiot)
}

// Discard has the Regent burn hand[idx] and pass the rest to the Champion.
func (g *Engine) Discard(seat, idx int) error {
	if g.Phase != PhaseDraw {
		return ErrWrongPhase
	}
	if seat != g.Regent {
		return ErrNotYourTurn
	}
	if idx < 0 || idx >= len(g.Hand) {
		return ErrBadCard
	}
	burned := g.Hand[idx]
	g.hearth = append(g.hearth, burned)
	g.Hand = append(g.Hand[:idx:idx], g.Hand[idx+1:]...)
	g.setPhase(PhaseSeal)
	b := g.newEvent(EvBurned)
	b.Private, b.To, b.Order = true, g.Regent, burned
	g.emit(b)
	h := g.newEvent(EvHanded)
	h.Private, h.To = true, g.Champion
	h.Orders = append([]Order(nil), g.Hand...)
	g.emit(h)
	return nil
}

// Seal has the Champion enact hand[idx] and burn the other order.
func (g *Engine) Seal(seat, idx int) error {
	if g.Phase != PhaseSeal {
		return ErrWrongPhase
	}
	if seat != g.Champion {
		return ErrNotYourTurn
	}
	if idx < 0 || idx >= len(g.Hand) {
		return ErrBadCard
	}
	order := g.Hand[idx]
	for i, o := range g.Hand {
		if i != idx {
			g.hearth = append(g.hearth, o)
			b := g.newEvent(EvBurned)
			b.Private, b.To, b.Order = true, g.Champion, o
			g.emit(b)
		}
	}
	g.Hand = nil
	g.enact(order, false)
	if g.Phase == PhaseOver {
		return nil
	}
	g.refillDeck()
	if order == Shadow {
		g.PendingPower = PowerFor(g.Seats, g.ShadowEnacted)
	}
	g.startDebate(DebateAfterEnactment)
	return nil
}

// ProposeVeto has the Champion propose burning both orders.
func (g *Engine) ProposeVeto(seat int) error {
	if g.Phase != PhaseSeal {
		return ErrWrongPhase
	}
	if seat != g.Champion {
		return ErrNotYourTurn
	}
	if !g.CanProposeVeto() {
		return ErrVetoLocked
	}
	g.setPhase(PhaseVeto)
	e := g.newEvent(EvVetoProposed)
	e.Regent, e.Champion = g.Regent, g.Champion
	g.emit(e)
	return nil
}

// AnswerVeto has the Regent accept or refuse the Champion's veto.
func (g *Engine) AnswerVeto(seat int, accept bool) error {
	if g.Phase != PhaseVeto {
		return ErrWrongPhase
	}
	if seat != g.Regent {
		return ErrNotYourTurn
	}
	e := g.newEvent(EvVetoAnswered)
	e.Regent, e.Champion, e.Passed = g.Regent, g.Champion, accept
	if !accept {
		g.vetoRefused = true
		g.setPhase(PhaseSeal)
		g.emit(e)
		return nil
	}
	g.hearth = append(g.hearth, g.Hand...)
	g.Hand = nil
	g.Unrest++
	e.Unrest = g.Unrest
	g.emit(e)
	if g.Unrest >= MaxUnrest {
		g.riot()
		return nil
	}
	g.refillDeck()
	g.startDebate(DebateAfterVeto)
	return nil
}

func (g *Engine) enact(o Order, byRiot bool) {
	if o == Noble {
		g.NobleEnacted++
	} else {
		g.ShadowEnacted++
	}
	e := g.newEvent(EvEnacted)
	e.Order, e.ByRiot = o, byRiot
	if !byRiot {
		e.Regent, e.Champion = g.Regent, g.Champion
	}
	g.emit(e)
	switch {
	case g.NobleEnacted >= NobleToWin:
		g.end(FactionLoyal, ReasonRealmRestored)
	case g.ShadowEnacted >= ShadowToWin:
		g.end(FactionShadow, ReasonDarknessFalls)
	}
}

// ensureDeck makes sure at least n orders can be drawn.
func (g *Engine) ensureDeck(n int) {
	if len(g.deck) >= n {
		return
	}
	g.deck = append(g.deck, g.hearth...)
	g.hearth = nil
	g.shuffle(g.deck)
	e := g.newEvent(EvReshuffle)
	g.emit(e)
}

// refillDeck shuffles the hearth back in once fewer than 3 orders are left,
// so the next government can always draw.
func (g *Engine) refillDeck() { g.ensureDeck(3) }

func (g *Engine) startDebate(cause DebateCause) {
	g.DebateCause = cause
	g.setPhase(PhaseDebate)
}

// EndDebate closes the debate: the Regent uses any pending power, otherwise
// the chair passes on.
func (g *Engine) EndDebate() error {
	if g.Phase != PhaseDebate {
		return ErrWrongPhase
	}
	if g.PendingPower != PowerNone {
		g.setPhase(PhasePower)
		return nil
	}
	g.advanceRegency()
	return nil
}

// UsePower has the Regent use the pending power on target (ignored for
// Scrying).
func (g *Engine) UsePower(seat, target int) error {
	if g.Phase != PhasePower {
		return ErrWrongPhase
	}
	if seat != g.Regent {
		return ErrNotYourTurn
	}
	if !g.ValidPowerTarget(target) {
		return ErrBadTarget
	}
	power := g.PendingPower
	g.PendingPower = PowerNone
	e := g.newEvent(EvPowerUsed)
	e.Regent, e.Power, e.Target = g.Regent, power, target
	if power == PowerScry {
		e.Target = -1
	}
	g.emit(e)

	switch power {
	case PowerInterrogate:
		g.Interrogated[target] = true
		r := g.newEvent(EvInterrogation)
		r.Private, r.To, r.Target = true, g.Regent, target
		r.Faction = g.Roles[target].Faction()
		g.emit(r)
	case PowerScry:
		r := g.newEvent(EvScried)
		r.Private, r.To = true, g.Regent
		r.Orders = append([]Order(nil), g.deck[:3]...)
		g.emit(r)
	case PowerHeir:
		g.heir = target
	case PowerBanish:
		g.Alive[target] = false
		b := g.newEvent(EvBanished)
		b.Target = target
		g.emit(b)
		if g.Roles[target] == RoleDarkKnight {
			g.end(FactionLoyal, ReasonUnmasked)
			return nil
		}
	}
	g.advanceRegency()
	return nil
}

func (g *Engine) end(w Faction, r WinReason) {
	g.Winner, g.Reason = w, r
	g.Hand = nil
	g.PendingPower = PowerNone
	g.setPhase(PhaseOver)
	e := g.newEvent(EvGameOver)
	e.Winner, e.Reason = w, r
	g.emit(e)
}

// TopOrders returns the top n orders of the chest, for tests and for the
// Scrying power's view. It doesn't change the chest.
func (g *Engine) TopOrders(n int) []Order {
	n = min(n, len(g.deck))
	return append([]Order(nil), g.deck[:n]...)
}
