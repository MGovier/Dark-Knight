import { useEffect, useRef, useState } from 'react';
import {
  Entry, GameView, MeView, Order, PlayerView, StateView,
  MSG_CHAT, MSG_DISCARD, MSG_NOMINATE, MSG_PLAY_AGAIN, MSG_POWER, MSG_READY,
  MSG_SEAL, MSG_VETO, MSG_VETO_ANSWER, MSG_VOTE,
  MAX_UNREST, NOBLE_TO_WIN, POWER_HELP, POWER_NAMES, ROLE_NAMES, SHADOW_TO_WIN,
} from '../lib/protocol';
import { Shield } from './Shield';
import { Result } from './Result';

type Send = (type: string, data?: any) => void;

interface Props {
  view: StateView;
  chronicle: Entry[];
  send: Send;
  onLeave: () => void;
}

// useNow re-renders every quarter second, for the countdown.
function useNow() {
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(t);
  }, []);
  return now;
}

export function Hall({ view, chronicle, send, onLeave }: Props) {
  const game = view.game!;
  const me = view.me!;
  const players = [...view.players].sort((a, b) => a.seat - b.seat);
  const name = (seat: number) => players[seat]?.name ?? 'nobody';

  return (
    <main className="hall">
      <header className="topbar">
        <h1 className="title title--small">Dark Knight</h1>
        <span className="muted">Round {game.round}</span>
        <button className="btn btn-ghost" onClick={onLeave}>Leave</button>
      </header>
      <RoleStrip me={me} name={name} />
      <div className="hall-grid">
        <div className="hall-main">
          {view.stage === 'over' && view.result ? (
            <Result view={view} players={players} isHost={view.you === view.hostId} onPlayAgain={() => send(MSG_PLAY_AGAIN)} onLeave={onLeave} />
          ) : (
            <ActionPanel game={game} me={me} players={players} name={name} send={send} />
          )}
          <Board game={game} />
          <Council game={game} me={me} players={players} stage={view.stage} roles={view.result?.roles} />
        </div>
        <Chronicle entries={chronicle} players={players} game={game} me={me} send={send} />
      </div>
    </main>
  );
}

function RoleStrip({ me, name }: { me: MeView; name: (s: number) => string }) {
  const [hidden, setHidden] = useState(false);
  const shadow = me.role !== 'loyal';
  return (
    <section className={`role-strip ${shadow ? 'role-strip--shadow' : 'role-strip--loyal'}`}>
      {hidden ? (
        <span>Your role is hidden.</span>
      ) : (
        <span>
          You are <b>{me.role === 'traitor' ? 'a Traitor' : me.role === 'loyal' ? 'a Loyal Knight' : 'the Dark Knight'}</b>.{' '}
          {me.role === 'loyal' && 'Enact Noble orders and find the Dark Knight.'}
          {me.role === 'traitor' && <>The Dark Knight is <b>{name(me.darkKnight)}</b>.{' '}
            {me.allies.filter(a => a !== me.darkKnight).length > 0 && <>Your fellow Traitors: <b>{me.allies.filter(a => a !== me.darkKnight).map(name).join(', ')}</b>. </>}
            Pass Shadow orders and protect the Dark Knight.</>}
          {me.role === 'dark_knight' && (me.allies.length > 0
            ? <>Your Traitors: <b>{me.allies.map(name).join(', ')}</b>. Win their trust, and be elected Champion once 3 Shadow orders are in force.</>
            : <>You don't know your Traitors. Win the council's trust, and be elected Champion once 3 Shadow orders are in force.</>)}
        </span>
      )}
      <button className="btn btn-small btn-ghost" onClick={() => setHidden(h => !h)}>{hidden ? 'Show' : 'Hide'}</button>
    </section>
  );
}

function Countdown({ game }: { game: GameView }) {
  const now = useNow();
  if (!game.deadline) return null;
  const left = Math.max(0, Math.ceil((game.deadline - now) / 1000));
  const frac = game.phaseMs ? Math.max(0, Math.min(1, (game.deadline - now) / game.phaseMs)) : 0;
  return (
    <div className="countdown" aria-label={`${left} seconds left`}>
      <div className="countdown-bar" style={{ width: `${frac * 100}%` }} />
      <span>{left}s</span>
    </div>
  );
}

function OrderCard({ order, onClick, label }: { order: Order; onClick?: () => void; label?: string }) {
  return (
    <button className={`order-card order-card--${order}`} onClick={onClick} disabled={!onClick}>
      <span className="order-card-name">{order === 'noble' ? 'Noble' : 'Shadow'}</span>
      {label && <span className="order-card-label">{label}</span>}
    </button>
  );
}

interface ActionProps {
  game: GameView;
  me: MeView;
  players: PlayerView[];
  name: (s: number) => string;
  send: Send;
}

function ActionPanel({ game, me, players, name, send }: ActionProps) {
  const alive = players[me.seat]?.alive;
  const isRegent = game.regent === me.seat;
  const isChampion = game.champion === me.seat;
  let title = '';
  let body: React.ReactNode = null;

  switch (game.phase) {
    case 'nomination':
      title = `${isRegent ? 'You are' : `${name(game.regent)} is`} Regent`;
      body = isRegent ? (
        <>
          <p>Nominate a Champion:</p>
          <div className="choices">
            {(game.eligible ?? []).map(s => (
              <button key={s} className="btn" onClick={() => send(MSG_NOMINATE, { seat: s })}>{name(s)}</button>
            ))}
          </div>
        </>
      ) : <p>{name(game.regent)} is choosing a Champion. Lobby them in the chat!</p>;
      break;
    case 'vote':
      title = 'Council vote';
      body = (
        <>
          <p>Elect <b>{name(game.regent)}</b> as Regent and <b>{name(game.nominee)}</b> as Champion?</p>
          {game.shadow >= 3 && <p className="warn">Three Shadow orders are in force: if {name(game.nominee)} is the Dark Knight, the Shadow wins.</p>}
          {!alive ? <p className="muted">The banished don't vote.</p> : game.yourVote ? (
            <p>You voted <b>{game.yourVote === 'aye' ? 'Aye' : 'Nay'}</b>. Waiting for the others…</p>
          ) : (
            <div className="choices">
              <button className="btn btn-aye" onClick={() => send(MSG_VOTE, { vote: 'aye' })}>Aye</button>
              <button className="btn btn-nay" onClick={() => send(MSG_VOTE, { vote: 'nay' })}>Nay</button>
            </div>
          )}
        </>
      );
      break;
    case 'draw':
      title = 'The Regent draws';
      body = isRegent && game.hand ? (
        <>
          <p>You drew three orders. Choose one to <b>burn</b>; the other two go to {name(game.nominee)}.</p>
          <div className="choices">
            {game.hand.map((o, i) => <OrderCard key={i} order={o} label="Burn" onClick={() => send(MSG_DISCARD, { index: i })} />)}
          </div>
        </>
      ) : <p>{name(game.regent)} is drawing three orders and burning one. Silence in the hall!</p>;
      break;
    case 'seal':
      title = 'The Champion seals';
      body = isChampion && game.hand ? (
        <>
          <p>{name(game.regent)} handed you two orders. Choose one to <b>seal</b>; the other is burned.</p>
          <div className="choices">
            {game.hand.map((o, i) => <OrderCard key={i} order={o} label="Seal" onClick={() => send(MSG_SEAL, { index: i })} />)}
          </div>
          {game.canVeto && <button className="btn" onClick={() => send(MSG_VETO)}>Propose a Royal Veto</button>}
        </>
      ) : <p>{name(game.champion)} is choosing which order to seal. Silence in the hall!</p>;
      break;
    case 'veto':
      title = 'Royal Veto';
      body = isRegent ? (
        <>
          <p>{name(game.champion)} proposes to burn both orders. Agree?</p>
          <div className="choices">
            <button className="btn" onClick={() => send(MSG_VETO_ANSWER, { accept: true })}>Agree: burn both</button>
            <button className="btn" onClick={() => send(MSG_VETO_ANSWER, { accept: false })}>Refuse</button>
          </div>
        </>
      ) : <p>{name(game.champion)} has proposed a Royal Veto. {name(game.regent)} must decide.</p>;
      break;
    case 'debate': {
      title = 'Debate';
      const ready = players[me.seat]?.ready;
      body = (
        <>
          <p>
            {game.debateCause === 'enacted' && 'An order has been sealed. Who is telling the truth about what they drew?'}
            {game.debateCause === 'rejected' && 'The council rejected the government. Why?'}
            {game.debateCause === 'riot' && 'The castle rioted and the mob enacted an order.'}
            {game.debateCause === 'veto' && 'Both orders were burned by Royal Veto.'}
            {game.pendingPower && ` After the debate, ${name(game.regent)} must use ${POWER_NAMES[game.pendingPower]}.`}
          </p>
          {alive && (ready
            ? <p className="muted">You're ready to move on. Waiting for the others…</p>
            : <button className="btn" onClick={() => send(MSG_READY)}>I've said my piece</button>)}
        </>
      );
      break;
    }
    case 'power':
      title = POWER_NAMES[game.pendingPower ?? ''] || 'Royal Power';
      body = isRegent ? (
        <>
          <p>{POWER_HELP[game.pendingPower ?? '']}</p>
          {game.pendingPower === 'scry' ? (
            <button className="btn" onClick={() => send(MSG_POWER, { seat: -1 })}>Look into the glass</button>
          ) : (
            <div className="choices">
              {(game.powerTargets ?? []).map(s => (
                <button key={s} className="btn" onClick={() => send(MSG_POWER, { seat: s })}>{name(s)}</button>
              ))}
            </div>
          )}
        </>
      ) : <p>{name(game.regent)} must use {POWER_NAMES[game.pendingPower ?? '']}. {POWER_HELP[game.pendingPower ?? '']}</p>;
      break;
  }

  return (
    <section className="panel action-panel">
      <div className="action-head">
        <h2>{title}</h2>
        <Countdown game={game} />
      </div>
      {body}
    </section>
  );
}

function Board({ game }: { game: GameView }) {
  return (
    <section className="panel board">
      <div className="track">
        <span className="track-label loyal">Noble</span>
        {Array.from({ length: NOBLE_TO_WIN }, (_, i) => (
          <span key={i} className={`slot slot--noble ${i < game.noble ? 'filled' : ''}`}>{i === NOBLE_TO_WIN - 1 ? 'Win' : ''}</span>
        ))}
      </div>
      <div className="track">
        <span className="track-label shadow">Shadow</span>
        {Array.from({ length: SHADOW_TO_WIN }, (_, i) => (
          <span key={i} className={`slot slot--shadow ${i < game.shadow ? 'filled' : ''}`} title={POWER_HELP[game.powerTrack[i]] || undefined}>
            {i === SHADOW_TO_WIN - 1 ? 'Win' : POWER_NAMES[game.powerTrack[i]]}
            {i === 2 && <small>Dark Knight danger</small>}
            {i === 4 && <small>+ Veto</small>}
          </span>
        ))}
      </div>
      <div className="board-foot">
        <span>
          Unrest:{' '}
          {Array.from({ length: MAX_UNREST }, (_, i) => <span key={i} className={`pip ${i < game.unrest ? 'on' : ''}`} />)}
        </span>
        <span className="muted">Order chest: {game.deck} · Hearth: {game.hearth}</span>
      </div>
    </section>
  );
}

interface CouncilProps {
  game: GameView;
  me: MeView;
  players: PlayerView[];
  stage: string;
  roles?: string[];
}

function Council({ game, me, players, stage, roles }: CouncilProps) {
  const showLastVotes = game.phase !== 'vote' && game.lastVotes;
  return (
    <section className="panel">
      <h2>The council</h2>
      <ul className="council">
        {players.map(p => {
          const tags: string[] = [];
          if (p.seat === game.regent && stage === 'playing') tags.push('Regent');
          if (p.seat === game.nominee && ['vote', 'draw', 'seal', 'veto'].includes(game.phase)) tags.push(game.phase === 'vote' ? 'Nominee' : 'Champion');
          if ((p.seat === game.lastRegent || p.seat === game.lastChampion) && game.phase === 'nomination') tags.push('Term-limited');
          if (p.provenNotDark) tags.push('Not the Dark Knight');
          if (p.interrogated) tags.push('Interrogated');
          let secret = '';
          if (roles) secret = ROLE_NAMES[roles[p.seat] as keyof typeof ROLE_NAMES];
          else if (p.seat === me.darkKnight && p.seat !== me.seat) secret = 'Dark Knight';
          else if (me.allies.includes(p.seat)) secret = 'Traitor';
          const vote = game.phase === 'vote' ? (p.voted ? 'Voted' : p.alive ? '…' : '') : showLastVotes ? game.lastVotes![p.seat] : '';
          return (
            <li key={p.id} className={`knight ${p.alive ? '' : 'knight--banished'} ${p.seat === me.seat ? 'knight--me' : ''}`}>
              <Shield name={p.name} colour={p.colour} dim={!p.alive} />
              <div className="knight-info">
                <span className="knight-name" title={p.tagline}>
                  {p.name}{p.seat === me.seat && ' (you)'}
                </span>
                <span className="knight-sub muted">
                  {p.human ? (p.connected ? 'Human' : 'Human · away') : p.squire ? 'Squire (AI)' : 'AI'}
                  {!p.alive && ' · Banished'}
                </span>
                <span className="tags">
                  {secret && <span className={`tag ${roles ? (roles[p.seat] === 'loyal' ? 'tag--loyal' : 'tag--shadow') : 'tag--shadow'}`}>{secret}</span>}
                  {tags.map(t => <span key={t} className="tag">{t}</span>)}
                </span>
              </div>
              {vote && <span className={`vote vote--${vote}`}>{vote === 'aye' ? 'Aye' : vote === 'nay' ? 'Nay' : vote}</span>}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

interface ChronicleProps {
  entries: Entry[];
  players: PlayerView[];
  game: GameView;
  me: MeView;
  send: Send;
}

function Chronicle({ entries, players, game, me, send }: ChronicleProps) {
  const [text, setText] = useState('');
  const listRef = useRef<HTMLOListElement>(null);
  const stick = useRef(true);
  const alive = players[me.seat]?.alive;

  useEffect(() => {
    const el = listRef.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  }, [entries.length]);

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!text.trim()) return;
    send(MSG_CHAT, { text });
    setText('');
  };

  const canChat = game.chatOpen && (alive || game.phase === 'over');
  let lastRound = 0;
  return (
    <aside className="panel chronicle">
      <h2>The chronicle</h2>
      <ol
        className="chronicle-list"
        ref={listRef}
        onScroll={e => {
          const el = e.currentTarget;
          stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
        }}
      >
        {entries.map(e => {
          const header = e.round !== lastRound && e.round > 0 ? <li key={`r${e.round}-${e.seq}`} className="round-head">Round {e.round}</li> : null;
          lastRound = e.round;
          const speaker = players[e.speaker];
          return [
            header,
            <li key={e.seq} className={`entry entry--${e.kind} ${e.private ? 'entry--private' : ''} ${e.order ? `entry--${e.order}` : ''}`}>
              {e.kind === 'chat' && speaker && (
                <b className="speaker" style={{ color: speaker.colour }}>{speaker.name}{speaker.seat === me.seat ? ' (you)' : ''}: </b>
              )}
              {e.text}
            </li>,
          ];
        })}
      </ol>
      <form className="chat-form" onSubmit={submit}>
        <input
          value={text}
          onChange={e => setText(e.target.value)}
          maxLength={200}
          disabled={!canChat}
          placeholder={canChat ? 'Speak to the council…' : !alive ? 'The banished cannot speak' : 'Silence while orders are sealed'}
          aria-label="Chat message"
        />
        <button className="btn" type="submit" disabled={!canChat || !text.trim()}>Say</button>
      </form>
    </aside>
  );
}
