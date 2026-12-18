import { useState } from 'react';

interface Props {
  onCreate: (name: string) => void;
  onJoin: (name: string, code: string) => void;
  error: string;
  pending: 'create' | 'join' | null;
}

export function Home({ onCreate, onJoin, error, pending }: Props) {
  const [joinCode] = useState(() => {
    const params = new URLSearchParams(window.location.search);
    return (params.get('join') || '').toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 5);
  });
  const [name, setName] = useState('');
  const [code, setCode] = useState(joinCode);
  const [mode, setMode] = useState<'create' | 'join'>(joinCode ? 'join' : 'create');

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || pending) return;
    if (mode === 'create') onCreate(name.trim());
    else if (code.trim()) onJoin(name.trim(), code.trim());
  };

  return (
    <main className="home">
      <h1 className="title">Dark Knight</h1>
      <p className="subtitle">A game of loyalty and treachery at the castle council</p>

      <form className="panel home-form" onSubmit={submit}>
        {error && <div className="alert" role="alert">{error}</div>}
        <div className="tabs" role="tablist">
          <button type="button" role="tab" aria-selected={mode === 'create'} className={mode === 'create' ? 'tab active' : 'tab'} onClick={() => setMode('create')}>
            Create a game
          </button>
          <button type="button" role="tab" aria-selected={mode === 'join'} className={mode === 'join' ? 'tab active' : 'tab'} onClick={() => setMode('join')}>
            Join a game
          </button>
        </div>
        <label className="field">
          <span>Your knightly name</span>
          <input value={name} onChange={e => setName(e.target.value)} maxLength={20} placeholder="e.g. Sir Lancelot" autoFocus autoComplete="nickname" />
        </label>
        {mode === 'join' && (
          <label className="field">
            <span>Game code</span>
            <input className="code-input" value={code} onChange={e => setCode(e.target.value.toUpperCase())} maxLength={5} placeholder="ABCDE" autoComplete="off" spellCheck={false} />
          </label>
        )}
        <button className="btn btn-primary" type="submit" disabled={!name.trim() || (mode === 'join' && !code.trim()) || !!pending}>
          {pending ? 'Opening the gates…' : mode === 'create' ? 'Create game' : 'Join game'}
        </button>
      </form>

      <section className="panel how-to">
        <h2>How to play</h2>
        <p>
          The King is dead, and the council of knights governs the castle. Most knights are <b className="loyal">Loyal</b>.
          A few are secretly <b className="shadow">Traitors</b>, serving <b className="shadow">the Dark Knight</b>, a usurper hidden among you.
        </p>
        <ol>
          <li>Each round, the <b>Regent</b> nominates a <b>Champion</b>, and the council votes <i>Aye</i> or <i>Nay</i>.</li>
          <li>If elected, the Regent draws three orders, burns one in secret, and hands two to the Champion, who seals one.</li>
          <li>Then the council debates: who is lying about what they drew?</li>
        </ol>
        <p>
          The Loyal win with 5 <b className="loyal">Noble</b> orders, or by banishing the Dark Knight.
          The Shadow wins with 6 <b className="shadow">Shadow</b> orders, or by electing the Dark Knight Champion once 3 Shadow orders are in force.
        </p>
        <p className="muted">Empty seats are filled by AI knights, each with their own personality. They argue, accuse and lie like the rest of you.</p>
      </section>
    </main>
  );
}
