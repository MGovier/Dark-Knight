package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// DefaultModel is the Claude model AI knights use unless AI_MODEL says
// otherwise.
const DefaultModel = "claude-opus-5-5"

// maxConcurrentCalls caps LLM requests in flight at once, across all games.
const maxConcurrentCalls = 16

// queueTimeout is how long a call waits for a free slot before giving up.
const queueTimeout = 20 * time.Second

var (
	errBudgetExhausted = errors.New("daily AI call limit reached")
	errBusy            = errors.New("too many AI calls in progress")
	errRefused         = errors.New("the model declined to answer")
)

// Claude is a Brain that asks a Claude model for each decision.
type Claude struct {
	client anthropic.Client
	model  string
	effort anthropic.BetaOutputConfigEffort
	budget *budget
}

// NewClaude returns a Claude brain. dailyLimit caps the calls made across all
// games in each 24-hour period (0 = unlimited); once it's reached, Decide
// fails and the game falls back to the rule-based brain until the period
// ends, so abuse can't run up an unbounded bill.
func NewClaude(apiKey, model, effort string, dailyLimit int, opts ...option.RequestOption) *Claude {
	if model == "" {
		model = DefaultModel
	}
	if effort == "" {
		effort = "low"
	}
	return &Claude{
		client: anthropic.NewClient(append([]option.RequestOption{option.WithAPIKey(apiKey), option.WithMaxRetries(1)}, opts...)...),
		model:  model,
		effort: anthropic.BetaOutputConfigEffort(effort),
		budget: newBudget(dailyLimit, 24*time.Hour, maxConcurrentCalls),
	}
}

// supportsFallbacks reports whether the model accepts server-side refusal
// fallbacks, which re-serve a declined request on another model.
func supportsFallbacks(model string) bool {
	for _, p := range []string{"claude-opus-5", "claude-sonnet-5-5", "claude-fable-5"} {
		if strings.HasPrefix(model, p) {
			return true
		}
	}
	return false
}

func (c *Claude) Decide(ctx context.Context, s *Situation) (Decision, error) {
	release, err := c.budget.acquire(ctx)
	if err != nil {
		return Decision{}, err
	}
	defer release()

	params := anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: 4000,
		System: []anthropic.BetaTextBlockParam{
			// The rules are the same for every knight, so they are cached;
			// the persona follows the cache breakpoint.
			{Text: rulesPrompt, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()},
			{Text: personaPrompt(s.Persona)},
		},
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(SituationPrompt(s))),
		},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: c.effort,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: Schema(s)},
		},
	}
	if supportsFallbacks(c.model) {
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}

	start := time.Now()
	msg, err := c.client.Beta.Messages.New(ctx, params)
	if err != nil {
		return Decision{}, fmt.Errorf("claude request: %w", err)
	}
	if msg.StopReason == anthropic.BetaStopReasonRefusal {
		return Decision{}, errRefused
	}
	var text string
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text += t.Text
		}
	}
	var answer map[string]any
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		return Decision{}, fmt.Errorf("unparseable answer %q: %w", text, err)
	}
	d, err := ParseAnswer(s, answer)
	if err != nil {
		return Decision{}, err
	}
	log.Printf("[agent] %s %s in %s (in=%d cached=%d out=%d)", s.Persona.Name, s.Kind,
		time.Since(start).Round(time.Millisecond), msg.Usage.InputTokens, msg.Usage.CacheReadInputTokens, msg.Usage.OutputTokens)
	return d, nil
}

// budget limits LLM calls: at most limit per window, and at most concurrent
// at once.
type budget struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	windowStart time.Time
	used        int
	slots       chan struct{}
	now         func() time.Time
}

func newBudget(limit int, window time.Duration, concurrent int) *budget {
	return &budget{
		limit:  limit,
		window: window,
		slots:  make(chan struct{}, concurrent),
		now:    time.Now,
	}
}

// acquire reserves one call, waiting for a free slot if needed. On success
// the caller must call the returned release func when the call is done.
func (b *budget) acquire(ctx context.Context) (release func(), err error) {
	b.mu.Lock()
	now := b.now()
	if now.Sub(b.windowStart) >= b.window {
		b.windowStart = now
		b.used = 0
	}
	if b.limit > 0 && b.used >= b.limit {
		b.mu.Unlock()
		return nil, errBudgetExhausted
	}
	b.used++
	b.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	select {
	case b.slots <- struct{}{}:
		return func() { <-b.slots }, nil
	case <-ctx.Done():
		return nil, errBusy
	}
}
