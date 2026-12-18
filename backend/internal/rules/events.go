package rules

// EventType names something that happened in the game.
type EventType string

const (
	// Public events.
	EvRegency      EventType = "regency"       // Regent: a new Regent takes the chair
	EvNomination   EventType = "nomination"    // Regent nominated Champion
	EvVotes        EventType = "votes"         // Votes, Passed, Unrest
	EvVetoProposed EventType = "veto_proposed" // Champion proposed a veto
	EvVetoAnswered EventType = "veto_answered" // Passed = whether the Regent agreed
	EvEnacted      EventType = "enacted"       // Order sealed by Regent and Champion, or ByRiot
	EvReshuffle    EventType = "reshuffle"     // the hearth was shuffled back into the chest
	EvPowerUsed    EventType = "power_used"    // Regent used Power on Target (no secret result)
	EvBanished     EventType = "banished"      // Target was banished
	EvNotDark      EventType = "not_dark"      // Target was elected Champion with 3+ Shadow orders, so isn't the Dark Knight
	EvGameOver     EventType = "game_over"     // Winner, Reason

	// Private events, for one seat (To) only.
	EvDrew          EventType = "drew"          // the Regent drew Orders
	EvHanded        EventType = "handed"        // the Champion was handed Orders
	EvBurned        EventType = "burned"        // the Regent or Champion burned Order
	EvInterrogation EventType = "interrogation" // Target's Faction
	EvScried        EventType = "scried"        // the top three Orders of the chest
)

// Event is a record of something that happened. Private events are only for
// seat To; everyone sees public ones. Unused fields are -1 for seats and zero
// values otherwise.
type Event struct {
	Type    EventType `json:"type"`
	Private bool      `json:"private,omitempty"`
	To      int       `json:"to"`

	Round    int       `json:"round"`
	Regent   int       `json:"regent"`
	Champion int       `json:"champion"`
	Target   int       `json:"target"`
	Order    Order     `json:"order,omitempty"`
	Orders   []Order   `json:"orders,omitempty"`
	Votes    []Vote    `json:"votes,omitempty"`
	Passed   bool      `json:"passed,omitempty"`
	Unrest   int       `json:"unrest"`
	ByRiot   bool      `json:"byRiot,omitempty"`
	Power    Power     `json:"power,omitempty"`
	Faction  Faction   `json:"faction,omitempty"`
	Winner   Faction   `json:"winner,omitempty"`
	Reason   WinReason `json:"reason,omitempty"`
}

// VisibleTo reports whether the knight in seat may see e.
func (e Event) VisibleTo(seat int) bool {
	return !e.Private || e.To == seat
}

func (g *Engine) emit(e Event) {
	e.Round = g.Round
	g.events = append(g.events, e)
	g.History = append(g.History, e)
}

func (g *Engine) newEvent(t EventType) Event {
	return Event{Type: t, To: -1, Regent: -1, Champion: -1, Target: -1, Unrest: g.Unrest}
}

// TakeEvents returns the events since the last call, oldest first.
func (g *Engine) TakeEvents() []Event {
	ev := g.events
	g.events = nil
	return ev
}
