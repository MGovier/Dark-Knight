// Package agent decides moves for AI knights. A Brain is given a Situation
// built for one seat, holding only what that knight may know, and returns a
// Decision. The LLM brain plays in character; the rule-based brain is the
// fallback when the LLM is unavailable, and what tests use.
package agent

import (
	"context"

	"darkknight/internal/rules"
)

// Kind is the kind of decision wanted.
type Kind string

const (
	KindNominate Kind = "nominate" // the Regent names a Champion: Target
	KindVote     Kind = "vote"     // Vote
	KindDiscard  Kind = "discard"  // the Regent burns Hand[Index]
	KindSeal     Kind = "seal"     // the Champion seals Hand[Index], or proposes a veto (Veto)
	KindVeto     Kind = "veto"     // the Regent answers a proposed veto: Veto = accept
	KindPower    Kind = "power"    // the Regent uses Power on Target
	KindSpeak    Kind = "speak"    // say something in chat (Say may be empty)
)

// SpeakReason says why a knight is asked to speak.
type SpeakReason string

const (
	// SpeakClaim asks the outgoing Regent or Champion to say what they saw.
	SpeakClaim SpeakReason = "claim"
	// SpeakComment asks for a comment on the debate.
	SpeakComment SpeakReason = "comment"
	// SpeakReply asks for a reply to the latest chat, which may name them.
	SpeakReply SpeakReason = "reply"
)

// EntryKind is the kind of chronicle entry.
type EntryKind string

const (
	EntryEvent  EntryKind = "event"
	EntryChat   EntryKind = "chat"
	EntryNotice EntryKind = "notice" // a note from the castle, such as a knight leaving
)

// Entry is one line of the chronicle: a game event or a chat message.
type Entry struct {
	Seq   int          `json:"seq"`
	Round int          `json:"round"`
	Kind  EntryKind    `json:"kind"`
	Event *rules.Event `json:"event,omitempty"`
	// Flavour is the title an enacted order was given, for the story.
	Flavour string `json:"flavour,omitempty"`
	Speaker int    `json:"speaker"`
	Text    string `json:"text,omitempty"`
}

// VisibleTo reports whether the knight in seat may see the entry.
func (e Entry) VisibleTo(seat int) bool {
	return e.Event == nil || e.Event.VisibleTo(seat)
}

// Knight is what everyone knows about one seat.
type Knight struct {
	Seat          int
	Name          string
	Alive         bool
	ProvenNotDark bool
	Interrogated  bool
}

// Situation is everything one knight knows when a decision is wanted.
type Situation struct {
	Kind    Kind
	Seat    int
	Persona *Persona

	Role rules.Role
	// Allies are the seats this knight knows to be on the Shadow.
	Allies []int
	// DarkKnight is the Dark Knight's seat if this knight knows it, else -1.
	DarkKnight int

	Knights []Knight
	Board   Board
	// Chronicle is the events and chat this knight has seen, oldest first.
	Chronicle []Entry
	// Notes are this knight's own earlier private thoughts, oldest first.
	Notes []string

	// Options are the seats that may be chosen (nominate, power).
	Options []int
	// Hand is the orders held (discard, seal).
	Hand    []rules.Order
	CanVeto bool
	Power   rules.Power

	Speak SpeakReason
}

// Board is the public state of the game.
type Board struct {
	Seats        int
	Round        int
	Noble        int
	Shadow       int
	Unrest       int
	Deck         int
	PowerTrack   []rules.Power
	Regent       int
	Nominee      int
	LastRegent   int
	LastChampion int
}

// Name returns the name of the knight in seat.
func (s *Situation) Name(seat int) string {
	if seat < 0 || seat >= len(s.Knights) {
		return "nobody"
	}
	return s.Knights[seat].Name
}

// Decision is a knight's answer. Which fields matter depends on the Kind.
type Decision struct {
	// Thought is private reasoning, kept as the knight's notes and revealed
	// after the game.
	Thought string
	// Say is in-character chat to post, or empty.
	Say    string
	Target int
	Vote   rules.Vote
	Index  int
	Veto   bool
}

// Brain decides moves.
type Brain interface {
	Decide(ctx context.Context, s *Situation) (Decision, error)
}
