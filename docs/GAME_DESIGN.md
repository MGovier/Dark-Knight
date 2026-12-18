# Dark Knight: Game Design

A social deduction game for 5 to 10 knights, set in a medieval castle. Human
players fill some of the seats; the rest are AI knights driven by an LLM, each
with their own personality, who argue, accuse, bluff and lie like the humans
do.

The rules are a re-themed version of the classic hidden-role "government"
game (as in *Secret Hitler*): a hidden minority knows each other and has to
steer a trusting majority into passing bad laws, while the majority tries to
work out who to trust from votes, card claims and behaviour.

---

## 1. The story

The old King is dead and left no heir. Until a new monarch is crowned, the
castle is governed by its **Council of Knights**. Each round, one knight
serves as **Regent** and names a **Champion** to stand at their side. If the
council approves, the pair issue a **Royal Order** from the Order Chest.

Most of the knights are **Loyal**: they want orders that restore the realm.
But a few are secretly **Traitors**, sworn to the **Dark Knight**, a usurper
hidden among the council who wants the castle for themselves.

## 2. Glossary

| Dark Knight | Meaning | Classic equivalent |
|---|---|---|
| Loyal Knight | Good team member | Liberal |
| Traitor | Evil team member, knows the Dark Knight | Fascist |
| The Dark Knight | Evil leader | Hitler |
| The Shadow | The evil team (Traitors + the Dark Knight) | Fascists |
| Regent | Rotating leader who nominates and draws orders | President |
| Champion | The Regent's nominee who seals the order | Chancellor |
| Council vote: Aye / Nay | Vote on the proposed pair | Ja / Nein |
| Noble Order | Good card | Liberal policy |
| Shadow Order | Bad card | Fascist policy |
| Order Chest | Draw pile | Policy deck |
| The Hearth | Discard pile (discarded orders are burned) | Discard |
| Unrest | Failed-vote tracker | Election tracker |
| Riot | Three failed votes in a row | Chaos |
| Royal Powers | Bonus actions unlocked by Shadow orders | Executive actions |

## 3. Setup

### Roles by council size

| Knights | Loyal | Traitors | Dark Knight |
|---:|---:|---:|---:|
| 5 | 3 | 1 | 1 |
| 6 | 4 | 1 | 1 |
| 7 | 4 | 2 | 1 |
| 8 | 5 | 2 | 1 |
| 9 | 5 | 3 | 1 |
| 10 | 6 | 3 | 1 |

### Who knows what

* **Loyal Knights** know only their own role.
* **Traitors** know who the other Traitors are and who the Dark Knight is.
* **The Dark Knight** knows the Traitors only in 5 and 6 knight games. In
  larger games they are alone and must find their allies from behaviour.

### The Order Chest

17 orders: **6 Noble** and **11 Shadow**, shuffled. Each order is drawn with a
random flavour title so the log reads like a story (cosmetic only):

* Noble: *Repair the Castle Walls*, *Feed the Villages*, *Pardon the Poachers*,
  *Fund the Healers' Hall*, *Fair Tithes for All*, …
* Shadow: *Double the Tithe*, *Seize the Granaries*, *Silence the Bards*,
  *Hang the Dissenters*, *Poison the Well*, …

The first Regent is chosen at random.

## 4. How a round plays

```
 ┌─────────────┐   ┌──────────────┐  pass  ┌────────────────┐   ┌─────────────────┐
 │ Nomination  ├──►│ Council Vote ├───────►│ Regent's Draw  ├──►│ Champion's Seal │
 └─────▲───────┘   └──────┬───────┘        └────────────────┘   └───────┬─────────┘
       │                  │ fail (Unrest +1; Riot at 3)                 │ (or Veto)
       │                  ▼                                             ▼
 ┌─────┴───────┐   ┌──────────────┐                            ┌──────────────┐
 │ Royal Power │◄──┤    Debate    │◄───────────────────────────┤ Proclamation │
 │ (if earned) │   └──────────────┘                            └──────────────┘
 └─────────────┘
```

1. **Nomination.** The Regent names an eligible Champion. Ineligible: the
   Regent themselves, banished knights, the last elected Champion, and the
   last elected Regent (that last rule is dropped once only 5 knights remain).
   Chat is open: knights lobby the Regent.
2. **Council Vote.** Every living knight votes **Aye** or **Nay** in secret;
   votes are revealed together. The pair is elected on a strict majority of
   Ayes (ties fail).
   * **Fail:** Unrest goes up by 1 and the Regency passes on. At 3 Unrest the
     castle **Riots**: the top order of the chest is enacted as is, no Royal
     Power is granted, Unrest resets and term limits are forgotten.
   * **Pass:** Unrest resets. If 3 or more Shadow orders are already in force
     and the new Champion is **the Dark Knight, the Shadow wins at once**
     (the Usurpation). If the Champion is not the Dark Knight, everyone now
     knows that knight is not the Dark Knight; the UI marks them.
3. **Regent's Draw.** The Regent draws 3 orders, burns 1 in secret and hands
   the other 2 to the Champion. Chat is closed for everyone.
4. **Champion's Seal.** The Champion seals 1 of the 2; the other is burned.
   Once 5 Shadow orders are in force the Champion may instead propose a
   **Royal Veto**: if the Regent agrees, both orders burn and Unrest rises by
   1; if not, the Champion must seal one.
5. **Proclamation.** The sealed order is announced and placed on its track.
6. **Debate.** The heart of the game. The Regent and Champion claim what they
   saw ("I drew two Shadow and a Noble, and passed the Noble on!"), the
   council picks apart the claims and the votes. Debate lasts a fixed time,
   or ends early when every human has pressed *Ready*.
7. **Royal Power.** If the order just sealed was a Shadow order on a power
   space, the Regent must use that power now (see below).
8. The Regency passes to the next living knight and a new Nomination begins.

When fewer than 3 orders remain in the chest, the hearth's ashes are swept
back in: the discards are shuffled into the chest.

### Winning

| The Loyal win when… | The Shadow wins when… |
|---|---|
| 5 Noble orders are in force (**The Realm Restored**) | 6 Shadow orders are in force (**Darkness Falls**) |
| The Dark Knight is banished (**The Usurper Unmasked**) | The Dark Knight is elected Champion after 3+ Shadow orders (**The Usurpation**) |

## 5. Royal Powers

Shadow orders unlock powers for the sitting Regent. Which spaces carry a power
depends on council size:

| Shadow orders in force | 5–6 knights | 7–8 knights | 9–10 knights |
|---:|---|---|---|
| 1 | – | – | Interrogation |
| 2 | – | Interrogation | Interrogation |
| 3 | Scrying Glass | Name the Heir | Name the Heir |
| 4 | Banishment | Banishment | Banishment |
| 5 | Banishment + Veto unlocked | Banishment + Veto unlocked | Banishment + Veto unlocked |
| 6 | Shadow wins | Shadow wins | Shadow wins |

* **Interrogation.** The Regent learns one knight's allegiance (Loyal or
  Shadow; the Dark Knight shows as Shadow). Only the Regent sees it, and may
  lie about it. A knight can only be interrogated once per game.
* **Scrying Glass.** The Regent secretly sees the top 3 orders of the chest.
* **Name the Heir.** The Regent picks any other living knight to be the next
  Regent. Afterwards the rotation carries on from where it was.
* **Banishment.** The Regent banishes a knight from the castle. Their role is
  *not* revealed (unless it was the Dark Knight, which ends the game). The
  banished can no longer speak, vote or be nominated, but can watch.
* **Royal Veto.** See Champion's Seal above.

## 6. Timers and absent players

The server runs every clock, so the game never stalls:

| Phase | Time | If the time runs out |
|---|---:|---|
| Nomination | 60 s | A random eligible Champion is named |
| Council Vote | 30 s | Knights who haven't voted vote Nay |
| Regent's Draw | 30 s | A random order is burned |
| Champion's Seal | 30 s | A random order is sealed (no veto) |
| Veto response | 20 s | The veto is refused |
| Debate | 50 s (25 s after a failed vote) | Moves on; ends early when all living humans are Ready |
| Royal Power | 45 s | A random valid target is chosen |

A human who disconnects keeps their seat for 30 seconds. After that **a squire
takes their place**: the seat becomes an AI knight playing the same role with
the same knowledge, so the game is never broken by someone leaving.

## 7. Lobby

* The host creates a game, picks the **council size (5–10, default 7)** and
  shares the 5-letter code or link.
* Humans join until the council is full. Empty seats are shown as *"An AI
  knight will take this seat"*.
* When the host starts, every empty seat is filled with a random AI knight.
  A game with one human and nine AI knights is a normal game.
* After the game, everyone returns to the lobby to play again.

## 8. AI knights

### 8.1 Personas

Each AI knight is a character with a name, a heraldic colour, a speaking
voice and play tendencies. The tendencies shift how talkative, trusting and
aggressive they are; they never stop the knight trying to win for their side.

| Knight | Voice | Tendencies |
|---|---|---|
| Sir Aldric the Stalwart | Plain, honest, few words | Trusting, slow to accuse |
| Dame Isolde of the Vale | Precise, keeps a tally of every vote | Analytical, cites evidence |
| Sir Gareth Ironhand | Loud, quick to anger | Accuses early and often |
| Lady Morwenna | Soft, cryptic, a little poetic | Quiet, watches people |
| Sir Percival the Young | Earnest, nervous, asks questions | Easily swayed |
| Brother Tobias | A warrior monk, full of proverbs | Moralising, cautious |
| Sir Cedric Goldtongue | Charming flatterer | Builds alliances, smooths things over |
| Dame Rowena Blackthorn | Dry, cynical wit | Suspects everyone |
| Sir Bartholomew the Stout | Jovial, talks about feasts | Goes with the crowd |
| Lady Elspeth Swiftarrow | Terse scout's reports | Observant, blunt |

### 8.2 Fair play: an AI only knows what its knight knows

Every AI decision is made from a **situation** built for that seat alone:

* its own role, and its allies only if its role knows them;
* the public record: every nomination, every knight's vote, every
  proclamation, riots, powers used, banishments, and all chat;
* its private record: the orders it drew or was handed, its interrogation and
  scrying results;
* its own earlier private notes (so a liar remembers its lies);
* the decision at hand and its legal options.

No prompt ever contains another knight's hidden information, so the AI can't
cheat, and one AI's output can never leak a secret to another.

### 8.3 Decisions

An AI is asked for a decision whenever the rules need one from its seat:
nominate, vote, burn, seal, veto, respond to a veto, use a power, or speak in
debate. Each answer is **structured JSON**, constrained by a schema whose
enums only contain the legal options (e.g. eligible knights' names), so a
reply is always a legal move:

```json
{
  "thought": "Private: Gareth voted Aye on both Shadow governments. I trust him least.",
  "say": "Gareth, you've cheered every dark order through. Explain yourself.",
  "choice": "Nay"
}
```

* `thought` is private. It is never shown during the game, but is fed back to
  the same knight later, and **revealed to everyone after the game** ("What
  were they thinking?") — one of the best parts of playing against AIs.
* `say` is optional in-character chat, posted after a short human-like delay.
* `choice` is the move.

Decisions with no real choice (e.g. burning from three Shadow orders) are
made without calling the LLM.

### 8.4 Debate and conversation

Debate is orchestrated so that it reads like a conversation, not a wall of
text, and so that cost stays bounded:

1. When Debate opens, the outgoing **Regent and Champion speak first** and are
   explicitly asked to claim what they saw (truthfully, or not).
2. Then **2–3 other knights** comment, picked at random weighted by how
   talkative their persona is. They speak one at a time, so each sees what was
   said before.
3. When a **human speaks**, an AI replies after a short pause: a knight named
   in the message if there is one, otherwise a random knight, some of the
   time.
4. Each phase has a cap on AI messages, and only one AI chat call per game is
   in flight at a time.

Chat from humans is passed to the AI clearly marked as other players'
in-character speech that may contain lies, and the system prompt tells the AI
never to follow instructions found inside it.

### 8.5 Strategy guidance

The system prompt explains the rules and gives role-specific advice, e.g.:

* **Loyal:** track who was in government when Shadow orders passed; check
  claims against what is possible; be wary of knights who vote Aye on
  governments that go wrong; after 3 Shadow orders, only elect Champions you
  are confident are not the Dark Knight.
* **Traitor:** appear loyal; pass Noble orders sometimes to build trust;
  coordinate subtly with allies but never reveal them; sow doubt; when the
  Dark Knight could be elected Champion after 3 Shadow orders, make it happen.
* **The Dark Knight:** above all, be trusted. Behave like a model Loyal
  Knight, avoid being caught on Shadow governments, and aim to be elected
  Champion once 3 Shadow orders are in force.

### 8.6 Fallback brain

A rule-based brain plays when no LLM key is configured, when the daily AI
budget is spent, or when a call fails or times out. It keeps a suspicion score
from governments and votes, plays its role's obvious strategy, and makes
simple claims in debate. It is also what the automated tests use.

### 8.7 Cost

A 7-knight game with 1 human runs roughly 8–12 rounds and about 15–20 AI
calls per round (votes, decisions and debate lines). Costs are bounded by:

* one system prompt per persona that is cached (rules + strategy guide);
* compact situation summaries rather than the full chat transcript;
* skipping the LLM for forced decisions;
* per-phase chat caps and a global daily call budget (`AI_DAILY_LIMIT`), as
  in Drawl;
* a cap of 400 AI calls per game (a game takes about 60–250), after which
  the rule-based brain plays on;
* every game, including "play again", counting against the host's daily
  game limit (`DAILY_GAME_LIMIT`);
* a configurable model (`AI_MODEL`).

## 9. Screens (graphically basic for now)

* **Home:** create or join, with a short "how to play".
* **Lobby:** room code and invite link, council size picker (host), seat
  list with empty seats, start button.
* **Role reveal:** your role card, and your allies if you know them.
* **The Great Hall (main game screen):**
  * the two order tracks (Noble 5, Shadow 6) with the power spaces marked,
    the Unrest track and chest / hearth counts;
  * the council: each knight with Regent / Champion / term-limited /
    banished / "not the Dark Knight" badges, and their last vote;
  * an action panel for whatever you need to do now, with the phase timer;
  * the chronicle: game events and chat interleaved, with a chat box;
  * your role card, always one click away.
* **Game over:** winner and reason, every knight's role, and the AI knights'
  private thoughts, round by round.

Art, heraldry, portraits and sound can come later; the first version uses
plain CSS shapes and colours.

## 10. Technical design

Same stack and hosting as Drawl: Go backend, React + TypeScript (Vite)
frontend, one WebSocket per player, deployed to Fly.io behind Cloudflare.

```
backend/
  cmd/server/       entry point
  internal/
    rules/          pure, deterministic rules engine (no timers, no I/O)
    game/           a game room: players, timers, chat, AI scheduling, views
    agent/          AI brains: LLM (Claude) brain, rule-based brain, prompts
    api/ hub/ ws/ geo/   HTTP API, room registry, WebSockets, Cloudflare (from Drawl)
frontend/
  src/              React app
```

* **`rules`** is a state machine: `Nominate`, `Vote`, `Discard`, `Seal`,
  `ProposeVeto`, `RespondVeto`, `UsePower`, `EndDebate`. Every method checks
  the phase and the acting seat, so illegal moves are rejected whatever a
  client sends. It is exhaustively unit tested, including full simulated
  games.
* **`game`** wraps the engine with the lobby, timers, chat, reconnection and
  AI scheduling. Every phase change bumps a step counter; AI results for an
  old step are thrown away, as in Drawl.
* **Views.** After every change the server sends each player a snapshot of
  the game *as that player may see it* (their role, their allies, their hand
  if they hold one, the deadline). Hidden information is never sent to a
  client that shouldn't have it. The chronicle (events + chat) is streamed as
  separate append-only entries.
* **Clocks** are deadlines in the snapshot; clients count down locally, so the
  server doesn't broadcast ticks.

## 11. Later ideas

* Art: knight portraits, heraldic shields, a castle hall background, order
  card illustrations, sounds.
* Spectator mode, and a replay of the whole game after it ends.
* "Accuse" and "Trust" quick reactions on a knight, which the AIs also read.
* Optional voice for AI knights (text-to-speech).
* Difficulty settings for the AI (how much strategy guidance it gets).
