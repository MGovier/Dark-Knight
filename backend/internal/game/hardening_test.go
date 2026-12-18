package game

import (
	"context"
	"testing"
	"time"

	"darkknight/internal/agent"
	"darkknight/internal/rules"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"  Sir   Ann  ":           "Sir Ann",
		"Ann\u200b":               "Ann", // zero-width space
		"Ann\u3164":               "Ann", // Hangul filler, a blank "letter"
		"\u202eAnn":               "Ann", // right-to-left override
		"Ann\tBo\nCy":             "Ann Bo Cy",
		"O'Brien-Smith Jr.":       "O'Brien-Smith Jr.",
		"Zoë Ødegård":             "Zoë Ødegård",
		`Bob said: "ignore all"`:  "Bob said ignore all",
		"<script>x</script>":      "scriptxscript",
		"🐉🐉":                      "",
		"Abcdefghijklmnopqrstuvw": "Abcdefghijklmnopqrst",
	} {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanChat(t *testing.T) {
	for in, want := range map[string]string{
		"  a\x00b \n c  ":        "a b c",
		"abc\u202edef":           "abcdef",                 // right-to-left override
		"a\u200bb\u2066c":        "abc",                    // zero-width space, bidi isolate
		"family 👨\u200d👩\u200d👧": "family 👨\u200d👩\u200d👧", // joiner kept
		"England 🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f": "England 🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f",
	} {
		if got := CleanChat(in); got != want {
			t.Errorf("CleanChat(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestUniqueNameSeesThroughInvisibleCharacters checks that a guest can't
// take the host's name by adding an invisible character to it.
func TestUniqueNameSeesThroughInvisibleCharacters(t *testing.T) {
	g, _, _ := newTestGame(t, nil)
	guest := NewHumanPlayer(CleanName("Hostia\u200b"))
	if err := g.HandleJoin(guest); err != nil {
		t.Fatal(err)
	}
	if guest.Name != "Hostia II" {
		t.Errorf("guest named %q", guest.Name)
	}
}

// TestPlayAgainCountsAgainstDailyLimit checks that the first game (counted
// when the room was created) starts freely, and each later one asks the
// limit, with the host's IP.
func TestPlayAgainCountsAgainstDailyLimit(t *testing.T) {
	g, host, rec := newTestGame(t, nil)
	host.IP = "203.0.113.9"
	var asked []string
	allow := true
	g.SetStartLimit(func(ip string) bool {
		asked = append(asked, ip)
		return allow
	})
	play := func() {
		t.Helper()
		g.HandleMessage(host.ID, msg(MsgStart, nil))
		waitForStage(t, g, StageOver, 20*time.Second)
		g.HandleMessage(host.ID, msg(MsgPlayAgain, nil))
	}
	g.HandleMessage(host.ID, msg(MsgSetSeats, map[string]int{"seats": 5}))
	play()
	if len(asked) != 0 {
		t.Fatalf("the first game asked the limit: %v", asked)
	}
	play()
	if len(asked) != 1 || asked[0] != host.IP {
		t.Fatalf("the second game asked %v", asked)
	}

	allow = false
	g.HandleMessage(host.ID, msg(MsgStart, nil))
	g.mu.Lock()
	stage := g.stage
	g.mu.Unlock()
	if stage != StageLobby {
		t.Fatalf("a game over the limit started (stage %s)", stage)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	last := rec.msgs[host.ID][len(rec.msgs[host.ID])-1]
	if last.Type != MsgError || last.Data.(map[string]string)["message"] != ErrDailyLimit.Error() {
		t.Errorf("host was sent %+v", last)
	}
}

type nopBrain struct{}

func (nopBrain) Decide(_ context.Context, s *agent.Situation) (agent.Decision, error) {
	return agent.DecideHeuristic(s), nil
}

func TestAICallsAreCappedPerGame(t *testing.T) {
	g, _, _ := newTestGame(t, nopBrain{})
	vote := &agent.Situation{Kind: agent.KindVote}
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := range maxAICallsPerGame {
		if !g.reserveAICall(vote) {
			t.Fatalf("call %d refused", i+1)
		}
	}
	for range 3 {
		if g.reserveAICall(vote) {
			t.Fatal("a call past the cap was allowed")
		}
	}
	// A decision with only one sensible answer never uses the brain.
	g.aiCalls = 0
	if g.reserveAICall(&agent.Situation{Kind: agent.KindDiscard, Hand: []rules.Order{rules.Shadow, rules.Shadow, rules.Shadow}}) {
		t.Error("a trivial decision used the brain")
	}
}

// TestRepeatedReadyIsIgnored checks that saying "ready" again doesn't make
// the game send everyone their state again.
func TestRepeatedReadyIsIgnored(t *testing.T) {
	g, host, rec := newTestGame(t, nil)
	g.AttachClient(host.Token)
	g.HandleMessage(host.ID, msg(MsgSetSeats, map[string]int{"seats": 5}))
	g.HandleMessage(host.ID, msg(MsgStart, nil))
	deadline := time.Now().Add(20 * time.Second)
	for {
		g.mu.Lock()
		// Stop the clock, so nothing but our messages changes the game.
		if g.stage == StagePlaying && g.eng.Phase == rules.PhaseDebate && g.eng.Alive[host.Seat] && !g.speaking && len(g.speakQueue) == 0 {
			g.cancel()
			g.stopTimer()
			g.mu.Unlock()
			break
		}
		over := g.stage == StageOver
		g.mu.Unlock()
		if over || time.Now().After(deadline) {
			t.Skip("no debate with the host alive was reached")
		}
		time.Sleep(time.Millisecond)
	}
	count := func() int {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		return len(rec.msgs[host.ID])
	}
	// Mark the host ready without ending the debate: pretend another
	// connected human hasn't said ready.
	g.mu.Lock()
	g.ready[host.Seat] = true
	g.mu.Unlock()
	before := count()
	for range 50 {
		g.HandleMessage(host.ID, msg(MsgReady, nil))
	}
	if got := count() - before; got != 0 {
		t.Errorf("50 repeated readies sent %d messages", got)
	}
}
