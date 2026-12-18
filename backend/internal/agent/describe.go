package agent

import (
	"fmt"
	"strings"

	"darkknight/internal/rules"
)

// PowerName is a power's name as players see it.
func PowerName(p rules.Power) string {
	switch p {
	case rules.PowerInterrogate:
		return "Interrogation"
	case rules.PowerScry:
		return "the Scrying Glass"
	case rules.PowerHeir:
		return "Name the Heir"
	case rules.PowerBanish:
		return "Banishment"
	}
	return "no power"
}

// OrderName is an order's name as players see it.
func OrderName(o rules.Order) string {
	if o == rules.Noble {
		return "Noble"
	}
	return "Shadow"
}

// OrderList describes a hand of orders, e.g. "2 Shadow and 1 Noble".
func OrderList(orders []rules.Order) string {
	n, s := 0, 0
	for _, o := range orders {
		if o == rules.Noble {
			n++
		} else {
			s++
		}
	}
	switch {
	case n == 0:
		return fmt.Sprintf("%d Shadow", s)
	case s == 0:
		return fmt.Sprintf("%d Noble", n)
	}
	return fmt.Sprintf("%d Noble and %d Shadow", n, s)
}

// FactionName is a faction's name as players see it.
func FactionName(f rules.Faction) string {
	if f == rules.FactionLoyal {
		return "Loyal"
	}
	return "the Shadow"
}

// ReasonText describes how a game was won.
func ReasonText(r rules.WinReason) string {
	switch r {
	case rules.ReasonRealmRestored:
		return "Five Noble orders are in force. The realm is restored, and the Loyal win!"
	case rules.ReasonUnmasked:
		return "The Dark Knight has been banished. The usurper is unmasked, and the Loyal win!"
	case rules.ReasonDarknessFalls:
		return "Six Shadow orders are in force. Darkness falls over the castle, and the Shadow wins!"
	case rules.ReasonUsurpation:
		return "The Dark Knight has been elected Champion with three Shadow orders in force. The castle is theirs, and the Shadow wins!"
	}
	return "The game is over."
}

// Describe narrates an event for the knight in viewer, using names for the
// knights. flavour is the title of an enacted order, if any.
func Describe(e rules.Event, names []string, viewer int, flavour string) string {
	name := func(seat int) string {
		if seat < 0 || seat >= len(names) {
			return "nobody"
		}
		if seat == viewer {
			return names[seat] + " (you)"
		}
		return names[seat]
	}
	switch e.Type {
	case rules.EvRegency:
		if e.Regent == viewer {
			return "You take the Regent's chair."
		}
		return fmt.Sprintf("%s takes the Regent's chair.", name(e.Regent))
	case rules.EvNomination:
		return fmt.Sprintf("%s nominates %s as Champion.", name(e.Regent), name(e.Champion))
	case rules.EvVotes:
		var ayes, nays []string
		for seat, v := range e.Votes {
			switch v {
			case rules.VoteAye:
				ayes = append(ayes, name(seat))
			case rules.VoteNay:
				nays = append(nays, name(seat))
			}
		}
		result := "The council approves"
		if !e.Passed {
			result = fmt.Sprintf("The council rejects (unrest %d/%d)", e.Unrest, rules.MaxUnrest)
		}
		return fmt.Sprintf("%s %s and %s. Aye: %s. Nay: %s.", result, name(e.Regent), name(e.Champion),
			listOrNone(ayes), listOrNone(nays))
	case rules.EvVetoProposed:
		return fmt.Sprintf("%s proposes a Royal Veto.", name(e.Champion))
	case rules.EvVetoAnswered:
		if e.Passed {
			return fmt.Sprintf("%s agrees to the veto. Both orders are burned (unrest %d/%d).", name(e.Regent), e.Unrest, rules.MaxUnrest)
		}
		return fmt.Sprintf("%s refuses the veto. The Champion must seal an order.", name(e.Regent))
	case rules.EvEnacted:
		what := OrderName(e.Order) + " order"
		if flavour != "" {
			what = fmt.Sprintf("%s order: %q", OrderName(e.Order), flavour)
		}
		if e.ByRiot {
			return fmt.Sprintf("The castle riots! The mob enacts a %s.", what)
		}
		return fmt.Sprintf("%s and %s enact a %s.", name(e.Regent), name(e.Champion), what)
	case rules.EvReshuffle:
		return "The hearth's ashes are swept back into the Order Chest and shuffled."
	case rules.EvPowerUsed:
		switch e.Power {
		case rules.PowerInterrogate:
			return fmt.Sprintf("%s interrogates %s.", name(e.Regent), name(e.Target))
		case rules.PowerScry:
			return fmt.Sprintf("%s looks into the Scrying Glass at the top three orders of the chest.", name(e.Regent))
		case rules.PowerHeir:
			return fmt.Sprintf("%s names %s as heir to the next Regency.", name(e.Regent), name(e.Target))
		case rules.PowerBanish:
			return fmt.Sprintf("%s banishes %s from the castle!", name(e.Regent), name(e.Target))
		}
	case rules.EvBanished:
		if e.Target == viewer {
			return "You have been banished. You may watch, but no longer speak or vote."
		}
		return fmt.Sprintf("%s leaves the castle in disgrace.", name(e.Target))
	case rules.EvNotDark:
		return fmt.Sprintf("With three Shadow orders in force, %s's election proves they are not the Dark Knight.", name(e.Target))
	case rules.EvGameOver:
		return ReasonText(e.Reason)
	case rules.EvDrew:
		return fmt.Sprintf("(Secret) You draw %s.", OrderList(e.Orders))
	case rules.EvHanded:
		return fmt.Sprintf("(Secret) You are handed %s.", OrderList(e.Orders))
	case rules.EvBurned:
		return fmt.Sprintf("(Secret) You burn a %s order.", OrderName(e.Order))
	case rules.EvInterrogation:
		return fmt.Sprintf("(Secret) Your interrogation reveals that %s serves %s.", name(e.Target), FactionName(e.Faction))
	case rules.EvScried:
		parts := make([]string, len(e.Orders))
		for i, o := range e.Orders {
			parts[i] = OrderName(o)
		}
		return fmt.Sprintf("(Secret) The Scrying Glass shows the next orders: %s.", strings.Join(parts, ", "))
	}
	return string(e.Type)
}

func listOrNone(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
