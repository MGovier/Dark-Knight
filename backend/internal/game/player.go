package game

import (
	crand "crypto/rand"
	"strings"
	"unicode"
	"unicode/utf8"

	"darkknight/internal/agent"

	"github.com/google/uuid"
)

const (
	// MaxNameLen caps a player name, in characters.
	MaxNameLen = 20
	// MaxChatLen caps a chat message, in characters.
	MaxChatLen = 200
)

// Colours are the heraldic colours of the seats, one per seat.
var Colours = []string{
	"#b3261e", // gules
	"#1f5fbf", // azure
	"#c9a227", // or
	"#2e7d32", // vert
	"#6a3d9a", // purpure
	"#d9731a", // tenné
	"#1b8a8a", // teal
	"#c2497a", // rose
	"#5a6b7d", // slate
	"#7a4e2d", // brunâtre
}

type Player struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Human bool   `json:"human"`
	Token string `json:"-"`
	// IP is the address a human joined from, for the daily game limit.
	IP string `json:"-"`
	// Seat is the player's seat at the council, or -1 in the lobby.
	Seat   int    `json:"seat"`
	Colour string `json:"colour"`
	// Tagline describes an AI knight's character; empty for humans.
	Tagline string `json:"tagline,omitempty"`
	// Squire is set when an AI has taken over a human's seat.
	Squire bool `json:"squire,omitempty"`
	// Persona is the character an AI knight plays; nil for humans.
	Persona *agent.Persona `json:"-"`
}

// NewHumanPlayer creates a player with a public ID and a separate secret
// token. The ID is shared with every player in the game, so it must not be
// derived from the token.
func NewHumanPlayer(name string) *Player {
	return &Player{
		ID:    uuid.New().String()[:8],
		Name:  name,
		Human: true,
		Token: crand.Text(),
		Seat:  -1,
	}
}

func newAIPlayer(p *agent.Persona) *Player {
	return &Player{
		ID:      uuid.New().String()[:8],
		Name:    p.Name,
		Tagline: p.Tagline,
		Persona: p,
		Seat:    -1,
	}
}

// CleanName tidies a player name: it keeps only letters, digits, spaces and
// the punctuation names use (' ’ - .), collapses spaces, and allows at most
// MaxNameLen characters. Everything else is dropped, including invisible
// characters that would let a name look like another ("Ann" and "Ann" with a
// zero-width space) and right-to-left overrides that would reverse the text
// around it. Names also go into the AI knights' prompts, where this keeps
// them from carrying quotes or other markup.
func CleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case invisibleLetter(r):
			return -1
		case unicode.IsLetter(r), unicode.IsDigit(r):
			return r
		case r == '\'' || r == '’' || r == '-' || r == '.':
			return r
		case unicode.IsSpace(r):
			return ' '
		}
		return -1
	}, s)
	return Truncate(strings.Join(strings.Fields(s), " "), MaxNameLen)
}

// CleanChat tidies a chat message: control and invisible formatting
// characters removed, spaces collapsed, and at most MaxChatLen characters.
func CleanChat(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r) || r == utf8.RuneError:
			return ' '
		case unicode.Is(unicode.Cf, r) && !emojiFormat(r):
			// Bidi overrides, zero-width spaces and the like.
			return -1
		}
		return r
	}, s)
	return Truncate(strings.Join(strings.Fields(s), " "), MaxChatLen)
}

// emojiFormat reports whether r is a formatting character that emoji are
// built with: the zero-width joiner (👨‍👩‍👧) and the tag characters of
// flags such as England's and Scotland's.
func emojiFormat(r rune) bool {
	return r == '\u200d' || (r >= 0xe0020 && r <= 0xe007f)
}

// invisibleLetter reports whether r is one of the blank characters Unicode
// counts as a letter.
func invisibleLetter(r rune) bool {
	switch r {
	case '\u115f', '\u1160', '\u3164', '\uffa0':
		return true
	}
	return false
}

// Truncate shortens s to at most n characters without splitting a multi-byte
// character.
func Truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}
