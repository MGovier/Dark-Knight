import { PlayerView, ROLE_NAMES, StateView } from '../lib/protocol';
import { Shield } from './Shield';

interface Props {
  view: StateView;
  players: PlayerView[];
  isHost: boolean;
  onPlayAgain: () => void;
  onLeave: () => void;
}

const KIND_LABELS: Record<string, string> = {
  nominate: 'nominating',
  vote: 'voting',
  discard: 'burning',
  seal: 'sealing',
  veto: 'on the veto',
  power: 'using a power',
  speak: 'in debate',
};

export function Result({ view, players, isHost, onPlayAgain, onLeave }: Props) {
  const result = view.result!;
  const won = view.me && (result.winner === 'loyal') === (view.me.role === 'loyal');
  const aiSeats = players.filter(p => !p.human && result.thoughts.some(t => t.seat === p.seat));

  return (
    <section className={`panel result result--${result.winner}`}>
      <h2>{result.winner === 'loyal' ? 'The Loyal triumph!' : 'The Shadow prevails!'}</h2>
      <p>{result.text}</p>
      <p><b>{won ? 'Your side won.' : 'Your side lost.'}</b></p>

      <h3>Who was who</h3>
      <ul className="roles">
        {players.map(p => (
          <li key={p.id} className={`role-row role-row--${result.roles[p.seat] === 'loyal' ? 'loyal' : 'shadow'}`}>
            <Shield name={p.name} colour={p.colour} size={24} />
            <span>{p.name}</span>
            <b>{ROLE_NAMES[result.roles[p.seat]]}</b>
          </li>
        ))}
      </ul>

      {aiSeats.length > 0 && (
        <details className="thoughts">
          <summary>What were the AI knights thinking?</summary>
          {aiSeats.map(p => (
            <div key={p.id} className="thought-block">
              <h4>{p.name} <span className="muted">({ROLE_NAMES[result.roles[p.seat]]})</span></h4>
              <ol>
                {result.thoughts.filter(t => t.seat === p.seat).map((t, i) => (
                  <li key={i}><span className="muted">Round {t.round}, {KIND_LABELS[t.kind] ?? t.kind}:</span> {t.text}</li>
                ))}
              </ol>
            </div>
          ))}
        </details>
      )}

      <div className="choices">
        {isHost ? <button className="btn btn-primary" onClick={onPlayAgain}>Play again</button> : <span className="muted">Waiting for the host to play again…</span>}
        <button className="btn btn-ghost" onClick={onLeave}>Leave</button>
      </div>
    </section>
  );
}
