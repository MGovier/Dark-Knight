package agent

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"

	"darkknight/internal/rules"
)

// Heuristic is a rule-based brain. It keeps a suspicion score for every
// knight from governments, votes and interrogations, and plays its role's
// obvious strategy. It never fails.
type Heuristic struct{}

func (Heuristic) Decide(_ context.Context, s *Situation) (Decision, error) {
	return DecideHeuristic(s), nil
}

// DecideHeuristic is Heuristic.Decide without a context.
func DecideHeuristic(s *Situation) Decision {
	a := analyse(s)
	shadow := s.Role != rules.RoleLoyal
	d := Decision{Target: -1}
	switch s.Kind {
	case KindNominate:
		d.Target = a.nominate(s)
		d.Thought = fmt.Sprintf("I'll put forward %s.", s.Name(d.Target))
	case KindVote:
		d.Vote = a.vote(s)
		d.Thought = fmt.Sprintf("Voting %s on %s and %s.", d.Vote, s.Name(s.Board.Regent), s.Name(s.Board.Nominee))
	case KindDiscard:
		burn := rules.Shadow
		if shadow && slices.Contains(s.Hand, rules.Noble) && slices.Contains(s.Hand, rules.Shadow) {
			burn = rules.Noble
		}
		d.Index = indexOf(s.Hand, burn)
		d.Thought = fmt.Sprintf("I drew %s and burned a %s.", OrderList(s.Hand), OrderName(s.Hand[d.Index]))
	case KindSeal:
		want := rules.Noble
		if shadow {
			want = rules.Shadow
			// The Dark Knight sometimes passes a Noble early on, to build trust.
			if s.Role == rules.RoleDarkKnight && s.Board.Shadow < 2 && rand.IntN(2) == 0 {
				want = rules.Noble
			}
		}
		if !shadow && s.CanVeto && !slices.Contains(s.Hand, rules.Noble) {
			d.Veto = true
			d.Thought = "Two Shadow orders. I'll ask for a veto."
			return d
		}
		d.Index = indexOf(s.Hand, want)
		d.Thought = fmt.Sprintf("I was handed %s and sealed a %s.", OrderList(s.Hand), OrderName(s.Hand[d.Index]))
	case KindVeto:
		// The Loyal accept (they would rather burn two orders than risk a
		// Shadow one); the Shadow refuse.
		d.Veto = !shadow
		d.Thought = "Answering the veto."
	case KindPower:
		d.Target = a.powerTarget(s)
		d.Thought = fmt.Sprintf("Using %s on %s.", PowerName(s.Power), s.Name(d.Target))
	case KindSpeak:
		d.Say = a.speak(s)
	}
	return d
}

func indexOf(hand []rules.Order, o rules.Order) int {
	if i := slices.Index(hand, o); i >= 0 {
		return i
	}
	return 0
}

type analysis struct {
	suspicion []float64
	ally      []bool
	// Things this knight saw in its last government.
	lastDrew, lastHanded []rules.Order
	lastEnacted          rules.Order
	lastRole             string // "regent", "champion" or ""
}

func analyse(s *Situation) *analysis {
	n := len(s.Knights)
	a := &analysis{suspicion: make([]float64, n), ally: make([]bool, n)}
	for _, seat := range s.Allies {
		a.ally[seat] = true
	}
	var lastVotes []rules.Vote
	for _, entry := range s.Chronicle {
		e := entry.Event
		if e == nil {
			continue
		}
		switch e.Type {
		case rules.EvVotes:
			lastVotes = e.Votes
		case rules.EvEnacted:
			if e.ByRiot {
				continue
			}
			delta := -1.0
			if e.Order == rules.Shadow {
				delta = 2
			}
			a.suspicion[e.Regent] += delta
			a.suspicion[e.Champion] += delta
			for seat, v := range lastVotes {
				if v == rules.VoteAye {
					a.suspicion[seat] += delta / 4
				}
			}
			if e.Regent == s.Seat {
				a.lastRole = "regent"
			} else if e.Champion == s.Seat {
				a.lastRole = "champion"
			} else {
				a.lastRole = ""
			}
			a.lastEnacted = e.Order
		case rules.EvInterrogation:
			if e.Faction == rules.FactionShadow {
				a.suspicion[e.Target] += 10
			} else {
				a.suspicion[e.Target] -= 10
			}
		case rules.EvDrew:
			a.lastDrew = e.Orders
		case rules.EvHanded:
			a.lastHanded = e.Orders
		}
	}
	a.suspicion[s.Seat] = -100 // a knight trusts themselves
	return a
}

// pick returns the option with the lowest score, breaking ties at
// random.
func (a *analysis) pick(options []int, score func(int) float64) int {
	if len(options) == 0 {
		return -1
	}
	best := []int{options[0]}
	for _, o := range options[1:] {
		switch so, sb := score(o), score(best[0]); {
		case so < sb:
			best = []int{o}
		case so == sb:
			best = append(best, o)
		}
	}
	return best[rand.IntN(len(best))]
}

func (a *analysis) nominate(s *Situation) int {
	if s.Role != rules.RoleLoyal {
		if s.DarkKnight >= 0 && s.Board.Shadow >= rules.UsurpationThreshold && slices.Contains(s.Options, s.DarkKnight) {
			return s.DarkKnight
		}
		if rand.IntN(5) < 3 {
			var allies []int
			for _, o := range s.Options {
				if a.ally[o] {
					allies = append(allies, o)
				}
			}
			if len(allies) > 0 {
				return allies[rand.IntN(len(allies))]
			}
		}
	}
	danger := s.Board.Shadow >= rules.UsurpationThreshold
	return a.pick(s.Options, func(seat int) float64 {
		score := a.suspicion[seat]
		if danger && !s.Knights[seat].ProvenNotDark {
			score += 3
		}
		return score
	})
}

func (a *analysis) vote(s *Situation) rules.Vote {
	regent, nominee := s.Board.Regent, s.Board.Nominee
	if s.Role != rules.RoleLoyal {
		if nominee == s.DarkKnight && s.Board.Shadow >= rules.UsurpationThreshold {
			return rules.VoteAye
		}
		if a.ally[regent] || a.ally[nominee] || regent == s.Seat || nominee == s.Seat {
			return rules.VoteAye
		}
		if rand.IntN(2) == 0 {
			return rules.VoteAye
		}
		return rules.VoteNay
	}
	if regent == s.Seat || nominee == s.Seat {
		return rules.VoteAye
	}
	risk := a.suspicion[regent] + a.suspicion[nominee]
	if s.Board.Shadow >= rules.UsurpationThreshold && !s.Knights[nominee].ProvenNotDark && a.suspicion[nominee] > 0 {
		return rules.VoteNay
	}
	if risk < 2 || s.Board.Unrest == rules.MaxUnrest-1 {
		return rules.VoteAye
	}
	return rules.VoteNay
}

func (a *analysis) powerTarget(s *Situation) int {
	if len(s.Options) == 0 {
		return -1
	}
	shadow := s.Role != rules.RoleLoyal
	switch s.Power {
	case rules.PowerHeir:
		if shadow {
			for _, o := range s.Options {
				if a.ally[o] {
					return o
				}
			}
		}
		return a.pick(s.Options, func(seat int) float64 { return a.suspicion[seat] })
	default: // interrogate or banish
		if shadow {
			// Strike at whoever looks most trusted, never an ally.
			var others []int
			for _, o := range s.Options {
				if !a.ally[o] {
					others = append(others, o)
				}
			}
			if len(others) == 0 {
				others = s.Options
			}
			return a.pick(others, func(seat int) float64 { return a.suspicion[seat] })
		}
		return a.pick(s.Options, func(seat int) float64 { return -a.suspicion[seat] })
	}
}

// speak makes a simple claim about the last government, or accuses the most
// suspicious knight.
func (a *analysis) speak(s *Situation) string {
	shadow := s.Role != rules.RoleLoyal
	if s.Speak == SpeakClaim && a.lastRole != "" {
		if a.lastRole == "regent" && a.lastDrew != nil {
			if shadow && a.lastEnacted == rules.Shadow {
				return "I drew three Shadow orders. There was nothing I could do."
			}
			return fmt.Sprintf("I drew %s.", OrderList(a.lastDrew))
		}
		if a.lastRole == "champion" && a.lastHanded != nil {
			if shadow && a.lastEnacted == rules.Shadow {
				return "I was handed two Shadow orders. Ask the Regent why."
			}
			return fmt.Sprintf("I was handed %s.", OrderList(a.lastHanded))
		}
	}
	var others []int
	for _, k := range s.Knights {
		if k.Alive && k.Seat != s.Seat && !(shadow && a.ally[k.Seat]) {
			others = append(others, k.Seat)
		}
	}
	if len(others) == 0 || rand.IntN(3) == 0 {
		return ""
	}
	suspect := a.pick(others, func(seat int) float64 { return -a.suspicion[seat] })
	if a.suspicion[suspect] <= 0 {
		return ""
	}
	return fmt.Sprintf("I don't trust %s.", s.Name(suspect))
}
