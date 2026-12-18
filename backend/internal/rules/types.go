// Package rules is the Dark Knight rules engine: a deterministic state
// machine with no timers, networking or AI. Every action checks the phase and
// the acting seat, so an illegal move is rejected whatever a client sends.
// Seats are numbered from 0.
package rules

import "errors"

// Role is a knight's secret role.
type Role string

const (
	RoleLoyal      Role = "loyal"
	RoleTraitor    Role = "traitor"
	RoleDarkKnight Role = "dark_knight"
)

// Faction is a side of the game.
type Faction string

const (
	FactionNone   Faction = ""
	FactionLoyal  Faction = "loyal"
	FactionShadow Faction = "shadow"
)

// Faction returns the side r plays for.
func (r Role) Faction() Faction {
	if r == RoleLoyal {
		return FactionLoyal
	}
	return FactionShadow
}

// Order is a Royal Order card.
type Order string

const (
	Noble  Order = "noble"
	Shadow Order = "shadow"
)

// Phase is a step of a round.
type Phase string

const (
	PhaseNomination Phase = "nomination"
	PhaseVote       Phase = "vote"
	PhaseDraw       Phase = "draw" // Regent burns 1 of 3
	PhaseSeal       Phase = "seal" // Champion seals 1 of 2 (or proposes a veto)
	PhaseVeto       Phase = "veto" // Regent accepts or refuses a proposed veto
	PhaseDebate     Phase = "debate"
	PhasePower      Phase = "power"
	PhaseOver       Phase = "over"
)

// Power is a Royal Power granted by a Shadow order.
type Power string

const (
	PowerNone        Power = ""
	PowerInterrogate Power = "interrogate"
	PowerScry        Power = "scry"
	PowerHeir        Power = "heir"
	PowerBanish      Power = "banish"
)

// Vote is one knight's council vote.
type Vote string

const (
	VoteNone Vote = ""
	VoteAye  Vote = "aye"
	VoteNay  Vote = "nay"
)

// WinReason says how a game was won.
type WinReason string

const (
	ReasonRealmRestored WinReason = "realm_restored" // 5 Noble orders
	ReasonUnmasked      WinReason = "unmasked"       // the Dark Knight was banished
	ReasonDarknessFalls WinReason = "darkness_falls" // 6 Shadow orders
	ReasonUsurpation    WinReason = "usurpation"     // the Dark Knight elected Champion after 3 Shadow orders
)

// DebateCause says what led to a debate, which affects how long it runs.
type DebateCause string

const (
	DebateAfterEnactment DebateCause = "enacted"
	DebateAfterRejection DebateCause = "rejected"
	DebateAfterRiot      DebateCause = "riot"
	DebateAfterVeto      DebateCause = "veto"
)

const (
	MinSeats = 5
	MaxSeats = 10

	NobleToWin  = 5
	ShadowToWin = 6
	// UsurpationThreshold is how many Shadow orders must be in force for the
	// Dark Knight's election as Champion to win the game.
	UsurpationThreshold = 3
	// VetoThreshold is how many Shadow orders unlock the Royal Veto.
	VetoThreshold = 5
	// MaxUnrest failed votes in a row cause a riot.
	MaxUnrest = 3

	NobleCards  = 6
	ShadowCards = 11
)

var (
	ErrWrongPhase    = errors.New("that can't be done now")
	ErrNotYourTurn   = errors.New("it isn't your turn to do that")
	ErrBadTarget     = errors.New("that knight can't be chosen")
	ErrBadCard       = errors.New("no such order in hand")
	ErrAlreadyVoted  = errors.New("already voted")
	ErrBanished      = errors.New("banished knights can't act")
	ErrVetoLocked    = errors.New("the Royal Veto isn't available")
	ErrBadSeatNumber = errors.New("councils have 5 to 10 knights")
)

// RoleCounts returns how many Traitors (besides the Dark Knight) a council of
// n knights has. The rest, apart from the Dark Knight, are Loyal.
func TraitorCount(n int) int {
	switch {
	case n <= 6:
		return 1
	case n <= 8:
		return 2
	default:
		return 3
	}
}

// DarkKnightKnowsAllies reports whether, in a council of n, the Dark Knight
// knows who the Traitors are.
func DarkKnightKnowsAllies(n int) bool { return n <= 6 }

// PowerFor returns the power granted when the shadowCount'th Shadow order is
// enacted in a council of n knights.
func PowerFor(n, shadowCount int) Power {
	switch shadowCount {
	case 1:
		if n >= 9 {
			return PowerInterrogate
		}
	case 2:
		if n >= 7 {
			return PowerInterrogate
		}
	case 3:
		if n <= 6 {
			return PowerScry
		}
		return PowerHeir
	case 4, 5:
		return PowerBanish
	}
	return PowerNone
}

// PowerTrack returns the powers on each space of the Shadow track (index 0 is
// the first Shadow order) for a council of n knights.
func PowerTrack(n int) []Power {
	track := make([]Power, ShadowToWin)
	for i := range track {
		track[i] = PowerFor(n, i+1)
	}
	return track
}
