package game

import (
	"math/rand/v2"
	"slices"

	"darkknight/internal/rules"
)

// Order titles, so the chronicle reads like a story. Purely cosmetic.
var nobleTitles = []string{
	"Repair the Castle Walls", "Feed the Villages", "Pardon the Poachers",
	"Fund the Healers' Hall", "Fair Tithes for All", "Open the Granaries",
	"Rebuild the Mill", "Honour the Fallen", "Free the Debtors",
	"Light the Beacons", "Mend the King's Road", "School for the Squires",
}

var shadowTitles = []string{
	"Double the Tithe", "Seize the Granaries", "Silence the Bards",
	"Hang the Dissenters", "Poison the Well", "Burn the Library",
	"Bar the Gates to Pilgrims", "Conscript the Farmers", "Raise the Gallows",
	"Sell the Relics", "Curfew at Dusk", "Hire the Black Company",
}

// orderTitle picks a title for an order that hasn't been used this game.
func orderTitle(o rules.Order, used []string, rng *rand.Rand) string {
	pool := nobleTitles
	if o == rules.Shadow {
		pool = shadowTitles
	}
	var free []string
	for _, t := range pool {
		if !slices.Contains(used, t) {
			free = append(free, t)
		}
	}
	if len(free) == 0 {
		free = pool
	}
	return free[rng.IntN(len(free))]
}
