package rules

import (
	"math/rand/v2"
	"testing"
)

func newTestGame(t *testing.T, seats int, seed uint64) *Engine {
	t.Helper()
	g, err := New(seats, rand.New(rand.NewPCG(seed, seed)))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// setDeck replaces the chest with orders, top first.
func setDeck(g *Engine, orders ...Order) {
	g.deck = append([]Order(nil), orders...)
	g.hearth = nil
}

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// voteAll has every living knight vote v.
func voteAll(t *testing.T, g *Engine, v Vote) {
	t.Helper()
	for i := range g.Seats {
		if g.Alive[i] {
			mustOK(t, g.CastVote(i, v))
		}
	}
}

// elect nominates the first eligible knight and has everyone vote Aye.
func elect(t *testing.T, g *Engine) int {
	t.Helper()
	c := g.EligibleChampions()[0]
	mustOK(t, g.Nominate(g.Regent, c))
	voteAll(t, g, VoteAye)
	return c
}

func seatWithRole(g *Engine, r Role) int {
	for i, x := range g.Roles {
		if x == r {
			return i
		}
	}
	return -1
}

func TestRoleDistribution(t *testing.T) {
	want := map[int][3]int{ // loyal, traitor, dark
		5: {3, 1, 1}, 6: {4, 1, 1}, 7: {4, 2, 1}, 8: {5, 2, 1}, 9: {5, 3, 1}, 10: {6, 3, 1},
	}
	for n, w := range want {
		g := newTestGame(t, n, uint64(n))
		var got [3]int
		for _, r := range g.Roles {
			switch r {
			case RoleLoyal:
				got[0]++
			case RoleTraitor:
				got[1]++
			case RoleDarkKnight:
				got[2]++
			}
		}
		if got != w {
			t.Errorf("%d seats: got %v, want %v", n, got, w)
		}
		if g.DeckSize() != NobleCards+ShadowCards {
			t.Errorf("deck size %d", g.DeckSize())
		}
	}
	if _, err := New(4, rand.New(rand.NewPCG(1, 1))); err == nil {
		t.Error("4 seats should be refused")
	}
	if _, err := New(11, rand.New(rand.NewPCG(1, 1))); err == nil {
		t.Error("11 seats should be refused")
	}
}

func TestKnownAllies(t *testing.T) {
	g := newTestGame(t, 7, 3)
	dk := g.DarkKnight()
	if a := g.KnownAllies(dk); a != nil {
		t.Errorf("7-seat Dark Knight should know nobody, knows %v", a)
	}
	tr := seatWithRole(g, RoleTraitor)
	if a := g.KnownAllies(tr); len(a) != 2 {
		t.Errorf("traitor allies %v, want the other traitor and the Dark Knight", a)
	}
	if a := g.KnownAllies(seatWithRole(g, RoleLoyal)); a != nil {
		t.Errorf("loyal knight knows %v", a)
	}

	g6 := newTestGame(t, 6, 3)
	if a := g6.KnownAllies(g6.DarkKnight()); len(a) != 1 {
		t.Errorf("6-seat Dark Knight should know the Traitor, knows %v", a)
	}
}

func TestPowerTrack(t *testing.T) {
	cases := map[int][]Power{
		5:  {"", "", PowerScry, PowerBanish, PowerBanish, ""},
		7:  {"", PowerInterrogate, PowerHeir, PowerBanish, PowerBanish, ""},
		10: {PowerInterrogate, PowerInterrogate, PowerHeir, PowerBanish, PowerBanish, ""},
	}
	for n, want := range cases {
		got := PowerTrack(n)
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%d seats: track %v, want %v", n, got, want)
				break
			}
		}
	}
}

func TestNominationEligibility(t *testing.T) {
	g := newTestGame(t, 7, 1)
	regent := g.Regent
	if g.Eligible(regent) {
		t.Error("Regent can't nominate themselves")
	}
	if err := g.Nominate((regent+1)%7, (regent+2)%7); err != ErrNotYourTurn {
		t.Errorf("non-Regent nominating: %v", err)
	}
	champ := elect(t, g)
	// Finish legislation with a Noble so no power interferes.
	setDeck(g, Noble, Noble, Noble, Noble, Noble, Noble)
	g.Hand = []Order{Noble, Noble, Noble}
	mustOK(t, g.Discard(regent, 0))
	mustOK(t, g.Seal(champ, 0))
	mustOK(t, g.EndDebate())

	if g.Regent == regent {
		t.Fatal("regency didn't pass")
	}
	if g.Eligible(champ) && champ != g.Regent {
		t.Error("last Champion should be term-limited")
	}
	if regent != g.Regent && g.Eligible(regent) {
		t.Error("last Regent should be term-limited with 7 alive")
	}
	if err := g.Nominate(g.Regent, champ); err != ErrBadTarget && champ != g.Regent {
		t.Errorf("nominating the last Champion: %v", err)
	}
}

func TestLastRegentEligibleWithFiveAlive(t *testing.T) {
	g := newTestGame(t, 6, 2)
	g.Alive[(g.Regent+3)%6] = false // 5 alive
	g.LastRegent = (g.Regent + 1) % 6
	g.LastChampion = (g.Regent + 2) % 6
	if !g.Eligible(g.LastRegent) {
		t.Error("with 5 alive, the last Regent should be eligible")
	}
	if g.Eligible(g.LastChampion) {
		t.Error("the last Champion is always term-limited")
	}
}

func TestTieVoteFails(t *testing.T) {
	g := newTestGame(t, 6, 4)
	mustOK(t, g.Nominate(g.Regent, g.EligibleChampions()[0]))
	for i := range 6 {
		v := VoteAye
		if i%2 == 0 {
			v = VoteNay
		}
		mustOK(t, g.CastVote(i, v))
	}
	if g.Phase != PhaseDebate || g.Unrest != 1 || g.DebateCause != DebateAfterRejection {
		t.Errorf("3-3 should fail: phase %s unrest %d", g.Phase, g.Unrest)
	}
	if err := g.CastVote(0, VoteAye); err != ErrWrongPhase {
		t.Errorf("voting after resolution: %v", err)
	}
}

func TestDoubleVoteRejected(t *testing.T) {
	g := newTestGame(t, 5, 4)
	mustOK(t, g.Nominate(g.Regent, g.EligibleChampions()[0]))
	mustOK(t, g.CastVote(0, VoteAye))
	if err := g.CastVote(0, VoteNay); err != ErrAlreadyVoted {
		t.Errorf("double vote: %v", err)
	}
	if err := g.CastVote(1, "maybe"); err == nil {
		t.Error("invalid vote accepted")
	}
}

func TestRiotAfterThreeFailures(t *testing.T) {
	g := newTestGame(t, 7, 5)
	setDeck(g, Shadow, Noble, Noble, Noble, Noble)
	first := g.Regent
	for i := range 3 {
		mustOK(t, g.Nominate(g.Regent, g.EligibleChampions()[0]))
		voteAll(t, g, VoteNay)
		if i < 2 {
			mustOK(t, g.EndDebate())
		}
	}
	if g.ShadowEnacted != 1 || g.Unrest != 0 || g.DebateCause != DebateAfterRiot {
		t.Fatalf("riot: shadow %d unrest %d cause %s", g.ShadowEnacted, g.Unrest, g.DebateCause)
	}
	if g.LastRegent != -1 || g.LastChampion != -1 {
		t.Error("riot should clear term limits")
	}
	if g.PendingPower != PowerNone {
		t.Error("riot grants no power")
	}
	mustOK(t, g.EndDebate())
	if g.Regent != (first+3)%7 {
		t.Errorf("regent %d, want %d", g.Regent, (first+3)%7)
	}
}

func TestUsurpation(t *testing.T) {
	g := newTestGame(t, 7, 6)
	g.ShadowEnacted = 3
	dk := g.DarkKnight()
	if dk == g.Regent {
		g.Regent = (dk + 1) % 7
	}
	mustOK(t, g.Nominate(g.Regent, dk))
	voteAll(t, g, VoteAye)
	if g.Phase != PhaseOver || g.Winner != FactionShadow || g.Reason != ReasonUsurpation {
		t.Errorf("phase %s winner %s reason %s", g.Phase, g.Winner, g.Reason)
	}
}

func TestProvenNotDark(t *testing.T) {
	g := newTestGame(t, 7, 7)
	g.ShadowEnacted = 3
	loyal := -1
	for i, r := range g.Roles {
		if r == RoleLoyal && i != g.Regent {
			loyal = i
			break
		}
	}
	mustOK(t, g.Nominate(g.Regent, loyal))
	voteAll(t, g, VoteAye)
	if !g.ProvenNotDark[loyal] {
		t.Error("elected champion should be proven not dark")
	}
	if g.Phase != PhaseDraw {
		t.Errorf("phase %s", g.Phase)
	}
}

func TestLegislationAndPowers(t *testing.T) {
	g := newTestGame(t, 7, 8)
	g.ShadowEnacted = 1 // the next Shadow order grants Interrogation
	setDeck(g, Shadow, Shadow, Noble, Noble, Noble, Noble)
	regent := g.Regent
	champ := elect(t, g)
	if len(g.Hand) != 3 {
		t.Fatalf("hand %v", g.Hand)
	}
	if err := g.Discard(champ, 0); err != ErrNotYourTurn {
		t.Errorf("champion discarding: %v", err)
	}
	mustOK(t, g.Discard(regent, 2)) // burn the Noble
	if len(g.Hand) != 2 || g.Phase != PhaseSeal {
		t.Fatalf("hand %v phase %s", g.Hand, g.Phase)
	}
	if err := g.ProposeVeto(champ); err != ErrVetoLocked {
		t.Errorf("early veto: %v", err)
	}
	mustOK(t, g.Seal(champ, 0))
	if g.ShadowEnacted != 2 || g.PendingPower != PowerInterrogate {
		t.Fatalf("shadow %d power %q", g.ShadowEnacted, g.PendingPower)
	}
	mustOK(t, g.EndDebate())
	if g.Phase != PhasePower {
		t.Fatalf("phase %s", g.Phase)
	}
	if err := g.UsePower(regent, regent); err != ErrBadTarget {
		t.Errorf("self-interrogation: %v", err)
	}
	target := (regent + 1) % 7
	g.TakeEvents()
	mustOK(t, g.UsePower(regent, target))
	var found bool
	for _, e := range g.TakeEvents() {
		if e.Type == EvInterrogation {
			found = true
			if !e.Private || e.To != regent || e.Faction != g.Roles[target].Faction() {
				t.Errorf("interrogation event %+v", e)
			}
		}
	}
	if !found {
		t.Error("no interrogation result")
	}
	if !g.Interrogated[target] {
		t.Error("target not marked interrogated")
	}
	if g.Phase != PhaseNomination || g.Regent == regent {
		t.Error("regency should pass after the power")
	}
}

func TestNameTheHeir(t *testing.T) {
	g := newTestGame(t, 8, 9)
	g.ShadowEnacted = 2
	setDeck(g, Shadow, Shadow, Shadow, Noble, Noble, Noble)
	regent := g.Regent
	champ := elect(t, g)
	mustOK(t, g.Discard(regent, 0))
	mustOK(t, g.Seal(champ, 0))
	if g.PendingPower != PowerHeir {
		t.Fatalf("power %q", g.PendingPower)
	}
	mustOK(t, g.EndDebate())
	heir := (regent + 4) % 8
	mustOK(t, g.UsePower(regent, heir))
	if g.Regent != heir {
		t.Fatalf("regent %d, want heir %d", g.Regent, heir)
	}
	// The heir's government fails; the chair returns to the rotation.
	mustOK(t, g.Nominate(g.Regent, g.EligibleChampions()[0]))
	voteAll(t, g, VoteNay)
	mustOK(t, g.EndDebate())
	if want := (regent + 1) % 8; g.Regent != want {
		t.Errorf("after the heir, regent %d, want %d", g.Regent, want)
	}
}

func TestBanishment(t *testing.T) {
	g := newTestGame(t, 7, 10)
	g.ShadowEnacted = 3
	g.PendingPower = PowerBanish
	g.startDebate(DebateAfterEnactment)
	mustOK(t, g.EndDebate())
	dk := g.DarkKnight()
	victim := -1
	for i := range 7 {
		if i != g.Regent && i != dk {
			victim = i
			break
		}
	}
	mustOK(t, g.UsePower(g.Regent, victim))
	if g.Alive[victim] || g.Phase != PhaseNomination {
		t.Fatal("victim should be banished and play continue")
	}
	if err := g.Nominate(g.Regent, victim); err != ErrBadTarget {
		t.Errorf("nominating the banished: %v", err)
	}
	// The vote resolves without the banished knight.
	mustOK(t, g.Nominate(g.Regent, g.EligibleChampions()[0]))
	if err := g.CastVote(victim, VoteAye); err != ErrBanished {
		t.Errorf("banished voting: %v", err)
	}

	// Banishing the Dark Knight wins for the Loyal.
	g2 := newTestGame(t, 7, 11)
	g2.PendingPower = PowerBanish
	g2.startDebate(DebateAfterEnactment)
	mustOK(t, g2.EndDebate())
	if g2.DarkKnight() == g2.Regent {
		t.Skip("seed made the Dark Knight Regent")
	}
	mustOK(t, g2.UsePower(g2.Regent, g2.DarkKnight()))
	if g2.Winner != FactionLoyal || g2.Reason != ReasonUnmasked {
		t.Errorf("winner %s reason %s", g2.Winner, g2.Reason)
	}
}

func TestVeto(t *testing.T) {
	g := newTestGame(t, 7, 12)
	g.ShadowEnacted = 5
	setDeck(g, Shadow, Shadow, Shadow, Shadow, Shadow, Shadow)
	regent := g.Regent
	champ := elect(t, g)
	mustOK(t, g.Discard(regent, 0))
	mustOK(t, g.ProposeVeto(champ))
	if g.Phase != PhaseVeto {
		t.Fatalf("phase %s", g.Phase)
	}
	mustOK(t, g.AnswerVeto(regent, false))
	if g.Phase != PhaseSeal || g.CanProposeVeto() {
		t.Fatal("refused veto: champion must seal and can't veto again")
	}
	if err := g.ProposeVeto(champ); err != ErrVetoLocked {
		t.Errorf("second veto: %v", err)
	}
	mustOK(t, g.Seal(champ, 0))
	if g.Winner != FactionShadow || g.Reason != ReasonDarknessFalls {
		t.Errorf("winner %s reason %s", g.Winner, g.Reason)
	}

	// An accepted veto burns both and raises unrest.
	g2 := newTestGame(t, 7, 13)
	g2.ShadowEnacted = 5
	r2 := g2.Regent
	c2 := elect(t, g2)
	mustOK(t, g2.Discard(r2, 0))
	mustOK(t, g2.ProposeVeto(c2))
	mustOK(t, g2.AnswerVeto(r2, true))
	if g2.Unrest != 1 || g2.Phase != PhaseDebate || g2.ShadowEnacted != 5 || g2.HearthSize() != 3 {
		t.Errorf("accepted veto: unrest %d phase %s shadow %d hearth %d", g2.Unrest, g2.Phase, g2.ShadowEnacted, g2.HearthSize())
	}
}

func TestNobleVictory(t *testing.T) {
	g := newTestGame(t, 5, 14)
	g.NobleEnacted = 4
	setDeck(g, Noble, Shadow, Shadow, Noble)
	regent := g.Regent
	champ := elect(t, g)
	mustOK(t, g.Discard(regent, 1))
	mustOK(t, g.Seal(champ, 0))
	if g.Winner != FactionLoyal || g.Reason != ReasonRealmRestored {
		t.Errorf("winner %s reason %s", g.Winner, g.Reason)
	}
}

func TestReshuffle(t *testing.T) {
	g := newTestGame(t, 5, 15)
	setDeck(g, Noble, Noble, Noble, Shadow)
	g.hearth = []Order{Shadow, Shadow}
	regent := g.Regent
	champ := elect(t, g)
	mustOK(t, g.Discard(regent, 0))
	mustOK(t, g.Seal(champ, 0))
	if g.DeckSize() < 3 {
		t.Errorf("deck %d after refill", g.DeckSize())
	}
	if g.DeckSize()+g.HearthSize() != 5 {
		t.Errorf("cards lost: deck %d hearth %d", g.DeckSize(), g.HearthSize())
	}
}

// TestRandomGames plays many games with random legal moves and checks that
// they always end, cards are never lost and the state stays consistent.
func TestRandomGames(t *testing.T) {
	reasons := map[WinReason]int{}
	for seed := range uint64(600) {
		seats := MinSeats + int(seed%6)
		g := newTestGame(t, seats, seed)
		r := rand.New(rand.NewPCG(seed, 99))
		for steps := 0; g.Phase != PhaseOver; steps++ {
			if steps > 2000 {
				t.Fatalf("seed %d: game didn't end", seed)
			}
			playRandom(t, g, r)
			checkInvariants(t, g, seed)
		}
		reasons[g.Reason]++
	}
	for _, reason := range []WinReason{ReasonRealmRestored, ReasonUnmasked, ReasonDarknessFalls, ReasonUsurpation} {
		if reasons[reason] == 0 {
			t.Errorf("no random game ended by %s: %v", reason, reasons)
		}
	}
}

func playRandom(t *testing.T, g *Engine, r *rand.Rand) {
	t.Helper()
	switch g.Phase {
	case PhaseNomination:
		el := g.EligibleChampions()
		mustOK(t, g.Nominate(g.Regent, el[r.IntN(len(el))]))
	case PhaseVote:
		for i := range g.Seats {
			if g.Alive[i] && !g.HasVoted(i) {
				v := VoteAye
				if r.IntN(3) == 0 {
					v = VoteNay
				}
				mustOK(t, g.CastVote(i, v))
			}
		}
	case PhaseDraw:
		mustOK(t, g.Discard(g.Regent, r.IntN(3)))
	case PhaseSeal:
		if g.CanProposeVeto() && r.IntN(3) == 0 {
			mustOK(t, g.ProposeVeto(g.Champion))
			return
		}
		mustOK(t, g.Seal(g.Champion, r.IntN(2)))
	case PhaseVeto:
		mustOK(t, g.AnswerVeto(g.Regent, r.IntN(2) == 0))
	case PhaseDebate:
		mustOK(t, g.EndDebate())
	case PhasePower:
		targets := g.PowerTargets()
		target := -1
		if len(targets) > 0 {
			target = targets[r.IntN(len(targets))]
		}
		mustOK(t, g.UsePower(g.Regent, target))
	}
}

func checkInvariants(t *testing.T, g *Engine, seed uint64) {
	t.Helper()
	total := g.DeckSize() + g.HearthSize() + len(g.Hand) + g.NobleEnacted + g.ShadowEnacted
	if total != NobleCards+ShadowCards {
		t.Fatalf("seed %d: %d cards in play", seed, total)
	}
	if g.Phase == PhaseOver {
		return
	}
	if !g.Alive[g.Regent] {
		t.Fatalf("seed %d: banished Regent", seed)
	}
	if g.Phase == PhaseNomination && len(g.EligibleChampions()) == 0 {
		t.Fatalf("seed %d: no eligible champions", seed)
	}
	if !g.Alive[g.DarkKnight()] {
		t.Fatalf("seed %d: banished Dark Knight but game continues", seed)
	}
	if g.NobleEnacted >= NobleToWin || g.ShadowEnacted >= ShadowToWin {
		t.Fatalf("seed %d: track full but game continues", seed)
	}
}
