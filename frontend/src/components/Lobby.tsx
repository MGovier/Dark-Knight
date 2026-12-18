import { useState } from 'react';
import { MAX_SEATS, MIN_SEATS, MSG_KICK, MSG_SET_SEATS, MSG_START, StateView } from '../lib/protocol';
import { Shield } from './Shield';

interface Props {
  view: StateView;
  send: (type: string, data?: any) => void;
  onLeave: () => void;
}

const TRAITORS: Record<number, number> = { 5: 1, 6: 1, 7: 2, 8: 2, 9: 3, 10: 3 };

export function Lobby({ view, send, onLeave }: Props) {
  const isHost = view.you === view.hostId;
  const [copied, setCopied] = useState(false);
  const link = `${window.location.origin}/?join=${encodeURIComponent(view.code)}`;
  const empty = Math.max(view.seatCount - view.players.length, 0);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(link);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      window.prompt('Copy this invite link', link);
    }
  };

  return (
    <main className="lobby">
      <header className="topbar">
        <h1 className="title title--small">Dark Knight</h1>
        <button className="btn btn-ghost" onClick={onLeave}>Leave</button>
      </header>

      <section className="panel">
        <p className="eyebrow">Game code</p>
        <div className="code-row">
          <span className="code">{view.code}</span>
          <button className="btn" onClick={copy}>{copied ? 'Copied!' : 'Copy invite link'}</button>
        </div>
      </section>

      <section className="panel">
        <div className="lobby-head">
          <h2>The council ({view.players.length} of {view.seatCount})</h2>
          {isHost ? (
            <label className="seat-picker">
              Council size{' '}
              <select value={view.seatCount} onChange={e => send(MSG_SET_SEATS, { seats: Number(e.target.value) })}>
                {Array.from({ length: MAX_SEATS - MIN_SEATS + 1 }, (_, i) => MIN_SEATS + i).map(n => (
                  <option key={n} value={n} disabled={n < view.players.length}>{n} knights</option>
                ))}
              </select>
            </label>
          ) : (
            <span className="muted">{view.seatCount} knights</span>
          )}
        </div>
        <p className="muted">
          {view.seatCount - TRAITORS[view.seatCount] - 1} Loyal, {TRAITORS[view.seatCount]} Traitor{TRAITORS[view.seatCount] > 1 ? 's' : ''} and the Dark Knight.
        </p>
        <ul className="seat-list">
          {view.players.map(p => (
            <li key={p.id} className="seat-row">
              <Shield name={p.name} colour={p.colour || '#8a7f6a'} size={28} />
              <span className="seat-name">
                {p.name}{p.id === view.you && ' (you)'}{p.id === view.hostId && ' · host'}
              </span>
              {!p.connected && <span className="muted">away</span>}
              {isHost && p.id !== view.you && (
                <button className="btn btn-small btn-ghost" onClick={() => send(MSG_KICK, { playerId: p.id })}>Remove</button>
              )}
            </li>
          ))}
          {Array.from({ length: empty }, (_, i) => (
            <li key={`empty-${i}`} className="seat-row seat-row--empty">
              <Shield name="?" colour="#b9ad94" size={28} />
              <span className="muted">An AI knight will take this seat</span>
            </li>
          ))}
        </ul>
        {isHost ? (
          <button className="btn btn-primary" onClick={() => send(MSG_START)}>Convene the council</button>
        ) : (
          <p className="muted">Waiting for the host to convene the council…</p>
        )}
      </section>
    </main>
  );
}
