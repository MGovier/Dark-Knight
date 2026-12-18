# Dark Knight

A social deduction game of loyalty and treachery at a medieval castle council. Human knights play alongside AI knights driven by Claude, each with their own personality, who argue, accuse, bluff and lie.

Most knights are **Loyal**. A few are secretly **Traitors**, serving **the Dark Knight**, a usurper hidden among the council. Each round a **Regent** nominates a **Champion**, the council votes, and the pair secretly choose which Royal Order to enact. The Loyal win with 5 Noble orders or by banishing the Dark Knight; the Shadow wins with 6 Shadow orders, or by getting the Dark Knight elected Champion once 3 Shadow orders are in force.

The full rules, the AI design and the technical design are in [docs/GAME_DESIGN.md](docs/GAME_DESIGN.md).

## How it works

1. **Lobby.** The host creates a game, picks the council size (5–10 knights) and shares the 5-letter code. Humans join; when the host starts, empty seats are filled with AI knights.
2. **Rounds.** Nomination → council vote → the Regent burns one of three orders → the Champion seals one of two → debate → any Royal Power (Interrogation, Scrying Glass, Name the Heir, Banishment). Three failed votes in a row cause a riot. Every phase has a clock, so nobody can stall the game.
3. **AI knights** decide every move from only what their own knight knows (role, allies if any, the public record, their own secret draws and their own earlier notes). They answer with structured JSON whose options are limited to legal moves. Their private reasoning is shown to everyone after the game.
4. **Leaving.** A human who disconnects for more than 30 seconds is replaced by a squire (an AI playing their role), so the game carries on.

## Project structure

```
backend/                  Go server (HTTP + WebSocket)
  cmd/server/             Entry point
  internal/
    rules/                Pure rules engine (state machine, no I/O), fully tested
    game/                 A game room: lobby, timers, chat, AI scheduling, per-player views
    agent/                AI knights: Claude brain, rule-based fallback brain, prompts, personas
    api/ hub/ ws/ geo/    REST API, room registry, WebSockets, Cloudflare (as in Drawl)
frontend/                 React + TypeScript (Vite)
  src/
    components/           Home, Lobby, Hall (main game screen), Result
    hooks/                useGame (reducer), useWebSocket
    lib/protocol.ts       Message types and views shared with the server
docs/GAME_DESIGN.md       Game design
```

## Development

### Prerequisites

- Go 1.27+
- Node.js 22.12+

### Running locally

```sh
# Backend (port 8080)
cd backend
go run ./cmd/server

# Frontend (port 5173, proxies API/WS to backend)
cd frontend
npm install
npm run dev
```

Open `http://localhost:5173`. Without an `ANTHROPIC_API_KEY` the AI knights use the rule-based brain, which plays sensibly but says little.

### Tests

```sh
cd backend && go test -race ./...
```

The rules tests include hundreds of randomly played games; the game tests play whole games through the message handler with the clocks sped up, and check that no AI is ever shown another knight's secrets.

### Environment

| Variable | Description |
|---|---|
| `PORT` | Backend port (default `8080`) |
| `ANTHROPIC_API_KEY` | Enables Claude-driven AI knights. Without it, AI knights use the rule-based brain. |
| `AI_MODEL` | Claude model for AI knights (default `claude-opus-5-5`). `claude-haiku-5-5` costs far less per game, if its play is good enough. |
| `AI_EFFORT` | Effort level for AI decisions: `low` (default), `medium`, `high`. Higher is slower and costs more. |
| `AI_DAILY_LIMIT` | AI calls allowed across all games per 24h (default `5000`, `0` = unlimited). Once reached, AI knights fall back to the rule-based brain until the period ends. A game makes about 60–250 calls, depending on its size and length; each game is capped at 400, after which the rule-based brain plays on. |
| `DAILY_GAME_LIMIT` | Games one IP may play per 24h (default `5`). Creating a room counts its first game; each "play again" counts as another. |
| `REQUIRE_CLOUDFLARE` | `true` makes the server refuse to start without `CLOUDFLARE_ORIGIN_SECRET`. Set in `fly.toml`; leave unset for local development. |
| `ALLOWED_COUNTRIES`, `GLOBAL_DAILY_GAME_LIMIT`, `GLOBAL_DAILY_GAME_LIMIT`, `WS_ALLOWED_ORIGINS`, `CLOUDFLARE_IP_FILES`, `CLOUDFLARE_ORIGIN_SECRET` | As in Drawl: country restriction and game creation limits, extra WebSocket origins, and the Cloudflare setup. The Docker image sets `ALLOWED_COUNTRIES=GB`. |

### Deploying

Same as Drawl: the GitHub workflow tests, builds the Docker image and deploys to Fly.io (app `dark-knight`) on pushes to `main`. It needs a `FLY_API_TOKEN` repository secret, and the app needs its key: `fly secrets set ANTHROPIC_API_KEY=...`. For Cloudflare, follow the Cloudflare setup in Drawl's README: set `CLOUDFLARE_ORIGIN_SECRET` on the `dark-knight` app (`fly secrets set`), add the Transform Rule that sends it as `X-Origin-Auth` for the new hostname, and make sure its DNS record is proxied. `fly.toml` sets `REQUIRE_CLOUDFLARE=true`, so **the app won't start on Fly until `CLOUDFLARE_ORIGIN_SECRET` is set**; add the Transform Rule first, then the secret. Locally, without the secret, the server accepts requests that bypass Cloudflare.

As a backstop for the AI limits above, set a monthly spend limit on the API key's workspace in the Anthropic Console.

## Security

The HTTP, Cloudflare and WebSocket hardening is Drawl's (security headers and CSP, origin secret, per-IP rate limits on creating, joining and connecting, cross-site and non-JSON requests refused, small body and message size limits, WebSocket origin check, one connection per player). On top of it:

* **AI cost:** each game counts against the host's daily game limit, each game's AI calls are capped, and a global daily cap covers all games.
* **WebSocket messages:** each connection may send 10 messages a second on average (bursts of 30); a connection that goes over is closed. Each player has a queue of outgoing messages written by its own goroutine, so a client that stops reading can't hold up the game; one that falls 256 messages or 8 MB behind is disconnected and may reconnect.
* **Names and chat:** names keep only letters, digits, spaces and `' ’ - .`; chat has control characters and invisible formatting characters (bidi overrides, zero-width spaces) removed. Both are length-capped.
* **Hidden information:** each player and each AI knight is only given what their own knight knows; tests check this.
* **Prompt injection:** human chat is quoted in AI prompts, the AI is told never to follow instructions in other knights' speech, and its answers are limited to legal moves, so the worst a manipulated AI can do is play badly.

## Protocol

One WebSocket per player; messages are JSON `{ type, data }`.

**Client → Server:** `set_seats`, `kick`, `start`, `nominate`, `vote`, `discard`, `seal`, `veto`, `veto_answer`, `power`, `ready`, `chat`, `play_again`

**Server → Client:** `state` (the whole game as that player may see it, sent after every change), `chronicle` (new events and chat), `error`, `removed`
