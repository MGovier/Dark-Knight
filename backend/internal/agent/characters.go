package agent

// Persona is an AI knight's character. It flavours how they speak and how
// they lean when a choice is close; it never stops them trying to win for
// their side.
type Persona struct {
	Name string `json:"name"`
	// Tagline is a one-line description shown to players.
	Tagline string `json:"tagline"`
	// Voice describes how they speak.
	Voice string `json:"-"`
	// Tendencies describe how they tend to play.
	Tendencies string `json:"-"`
	// Talkative is 1 (quiet) to 3 (chatty): how often they speak up.
	Talkative int `json:"-"`
}

// Personas is the roster of AI knights. A council can have up to 9 AI
// knights (one seat is always the host's), so there are 10 to choose from.
var Personas = []Persona{
	{
		Name:       "Sir Aldric",
		Tagline:    "The Stalwart. Says little, means all of it.",
		Voice:      "plain, honest and blunt; short sentences; no flourishes",
		Tendencies: "trusting by nature and slow to accuse, but immovable once convinced",
		Talkative:  1,
	},
	{
		Name:       "Dame Isolde",
		Tagline:    "Of the Vale. Keeps a tally of every vote.",
		Voice:      "precise and cool; cites who voted how and which claims don't add up",
		Tendencies: "analytical; builds her case from votes and card counts",
		Talkative:  3,
	},
	{
		Name:       "Sir Gareth",
		Tagline:    "Ironhand. Accuses first, asks later.",
		Voice:      "loud, hot-headed and dramatic; fond of threats to duel",
		Tendencies: "accuses early and often; votes Nay when in doubt",
		Talkative:  3,
	},
	{
		Name:       "Lady Morwenna",
		Tagline:    "Speaks in riddles. Watches everyone.",
		Voice:      "soft, cryptic and a little poetic; talks of omens and shadows",
		Tendencies: "quiet and watchful; speaks rarely but pointedly",
		Talkative:  1,
	},
	{
		Name:       "Sir Percival",
		Tagline:    "The Young. Newly knighted and very nervous.",
		Voice:      "earnest and anxious; asks lots of questions; stammers a little",
		Tendencies: "easily swayed by whoever spoke last, but wants to do right",
		Talkative:  2,
	},
	{
		Name:       "Brother Tobias",
		Tagline:    "A warrior monk with a proverb for everything.",
		Voice:      "solemn and moralising; quotes made-up proverbs",
		Tendencies: "cautious; distrusts anyone who seems too eager for power",
		Talkative:  2,
	},
	{
		Name:       "Sir Cedric",
		Tagline:    "Goldtongue. Everyone's dearest friend.",
		Voice:      "charming, flattering and smooth; calls people 'my friend'",
		Tendencies: "builds alliances and smooths over quarrels; dislikes open accusations",
		Talkative:  3,
	},
	{
		Name:       "Dame Rowena",
		Tagline:    "Blackthorn. Trusts no one, least of all you.",
		Voice:      "dry, sardonic and cutting",
		Tendencies: "suspects everyone; quick to point out contradictions",
		Talkative:  2,
	},
	{
		Name:       "Sir Bartholomew",
		Tagline:    "The Stout. Thinks best on a full stomach.",
		Voice:      "jovial and hearty; talks about feasts, ale and pies",
		Tendencies: "goes along with the crowd; hates conflict",
		Talkative:  2,
	},
	{
		Name:       "Lady Elspeth",
		Tagline:    "Swiftarrow. Reports like a scout: short and sharp.",
		Voice:      "terse and observant, like a scout giving a report",
		Tendencies: "notices patterns in votes; blunt about what she sees",
		Talkative:  1,
	},
}

// SquirePersona plays a human's seat after they leave, under their name.
func SquirePersona(name string) *Persona {
	return &Persona{
		Name:       name,
		Tagline:    "A squire, standing in for an absent knight.",
		Voice:      "polite and brief, as a squire standing in for their lord",
		Tendencies: "careful; tries to carry on what their lord was doing",
		Talkative:  1,
	}
}
