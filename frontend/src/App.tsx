import { useCallback, useEffect, useState } from 'react';
import { useWebSocket, CLOSE_CONNECTED_ELSEWHERE, CLOSE_TOO_MANY_MESSAGES } from './hooks/useWebSocket';
import { useGame } from './hooks/useGame';
import { Home } from './components/Home';
import { Lobby } from './components/Lobby';
import { Hall } from './components/Hall';

export default function App() {
  const [state, dispatch] = useGame();
  const [pending, setPending] = useState<'create' | 'join' | null>(null);
  const [reconnecting, setReconnecting] = useState(false);

  useEffect(() => {
    if (state.error || state.view) setPending(null);
  }, [state.error, state.view]);

  const { connect, send, disconnect } = useWebSocket(
    useCallback((msg) => dispatch({ type: 'ws_message', msg }), [dispatch]),
    {
      onReconnecting: () => setReconnecting(true),
      onReconnected: () => setReconnecting(false),
      onLost: (reason) => {
        setReconnecting(false);
        dispatch({
          type: 'left',
          error: reason === CLOSE_CONNECTED_ELSEWHERE
            ? 'You opened this game in another tab or window'
            : reason === CLOSE_TOO_MANY_MESSAGES
              ? 'Disconnected for sending too many messages'
              : 'Lost connection to the game',
        });
      },
    },
  );

  // Moves the server refuses come back as a notice; clear it after a while.
  useEffect(() => {
    if (!state.notice) return;
    const t = setTimeout(() => dispatch({ type: 'clear_notice' }), 4000);
    return () => clearTimeout(t);
  }, [state.notice, dispatch]);

  const enter = async (kind: 'create' | 'join', url: string, body: object) => {
    setPending(kind);
    dispatch({ type: 'set_error', error: '' });
    try {
      const res = await fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || 'Something went wrong, please try again');
      return data;
    } catch (e) {
      const message = e instanceof TypeError ? 'Could not reach the castle' : (e as Error).message;
      dispatch({ type: 'set_error', error: message });
      return null;
    }
  };

  const handleCreate = async (name: string) => {
    const data = await enter('create', '/api/games', { playerName: name });
    if (data) connect(data.token, data.code);
  };

  const handleJoin = async (name: string, code: string) => {
    const data = await enter('join', '/api/games/join', { playerName: name, code });
    if (data) connect(data.token, code.toUpperCase());
  };

  const handleLeave = () => {
    disconnect();
    setReconnecting(false);
    window.history.replaceState({}, '', '/');
    dispatch({ type: 'left' });
  };

  const view = state.view;
  return (
    <div className="app">
      {reconnecting && view && (
        <div className="toast" role="status">Connection lost. Reconnecting…</div>
      )}
      {state.notice && <div className="toast toast--warn" role="alert">{state.notice}</div>}

      {!view && (
        <Home onCreate={handleCreate} onJoin={handleJoin} error={state.error} pending={pending} />
      )}
      {view?.stage === 'lobby' && (
        <Lobby view={view} send={send} onLeave={handleLeave} />
      )}
      {view && view.stage !== 'lobby' && (
        <Hall view={view} chronicle={state.chronicle} send={send} onLeave={handleLeave} />
      )}
    </div>
  );
}
