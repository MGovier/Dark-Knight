import { useRef, useCallback, useEffect } from 'react';
import { ServerMessage } from '../lib/protocol';

// Reasons the server gives when it closes a connection on purpose (with
// status 1008). A connection closed this way is not retried.
export const CLOSE_INVALID_SESSION = 'invalid session';
export const CLOSE_CONNECTED_ELSEWHERE = 'connected elsewhere';
export const CLOSE_TOO_MANY_MESSAGES = 'too many messages';
const CLOSE_POLICY_VIOLATION = 1008;

// The server keeps a dropped player's place for 30 seconds, and after that
// refuses the session with a 1008 close, so retrying stops on its own. This
// cap only matters when the server can't be reached at all.
const RECONNECT_FOR_MS = 45_000;
const RETRY_DELAYS_MS = [500, 1000, 2000, 4000];
// Messages sent while reconnecting are held and sent once reconnected.
const MAX_QUEUED = 20;

export interface ConnectionEvents {
  // An open connection dropped and is being retried.
  onReconnecting?: () => void;
  // A retry succeeded. The server sends the game state again.
  onReconnected?: () => void;
  // The connection is gone for good: the server closed or refused it, or
  // retrying ran out. reason is the server's close reason, if it gave one.
  // Not called after disconnect().
  onLost?: (reason: string) => void;
}

export function useWebSocket(onMessage: (msg: ServerMessage) => void, events: ConnectionEvents = {}) {
  const wsRef = useRef<WebSocket | null>(null);
  const sessionRef = useRef<{ token: string; gameCode: string } | null>(null);
  // Set while reconnecting: when the connection dropped and the next try.
  const retryRef = useRef<{ since: number; attempt: number; timer?: ReturnType<typeof setTimeout> } | null>(null);
  const queueRef = useRef<string[]>([]);
  const onMessageRef = useRef(onMessage);
  onMessageRef.current = onMessage;
  const eventsRef = useRef(events);
  eventsRef.current = events;

  const stop = useCallback(() => {
    clearTimeout(retryRef.current?.timer);
    retryRef.current = null;
    sessionRef.current = null;
    queueRef.current = [];
    const ws = wsRef.current;
    wsRef.current = null;
    ws?.close();
  }, []);

  const open = useCallback(() => {
    const session = sessionRef.current;
    if (!session) return;
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const params = new URLSearchParams({ token: session.token, game: session.gameCode });
    const ws = new WebSocket(`${protocol}//${window.location.host}/ws?${params}`);
    let opened = false;

    ws.onopen = () => {
      opened = true;
      if (!retryRef.current) return;
      retryRef.current = null;
      for (const data of queueRef.current) ws.send(data);
      queueRef.current = [];
      eventsRef.current.onReconnected?.();
    };

    ws.onmessage = (e) => {
      onMessageRef.current(JSON.parse(e.data) as ServerMessage);
    };

    ws.onclose = (e) => {
      // Closed by stop(), or replaced by a newer connection.
      if (wsRef.current !== ws) return;
      wsRef.current = null;

      const retry = retryRef.current;
      // A first connection that never opened isn't retried: the game never
      // loaded, so there is nothing to get back to.
      const canRetry = e.code !== CLOSE_POLICY_VIOLATION
        && (opened || retry !== null)
        && (retry === null || Date.now() - retry.since < RECONNECT_FOR_MS);
      if (!canRetry) {
        stop();
        eventsRef.current.onLost?.(e.reason);
        return;
      }
      if (!retry) {
        retryRef.current = { since: Date.now(), attempt: 0 };
        eventsRef.current.onReconnecting?.();
      }
      const r = retryRef.current!;
      r.timer = setTimeout(open, RETRY_DELAYS_MS[Math.min(r.attempt, RETRY_DELAYS_MS.length - 1)]);
      r.attempt++;
    };

    wsRef.current = ws;
  }, [stop]);

  const connect = useCallback((token: string, gameCode: string) => {
    stop();
    sessionRef.current = { token, gameCode };
    open();
  }, [stop, open]);

  const send = useCallback((type: string, data?: any) => {
    const msg = JSON.stringify({ type, data: data || {} });
    if (wsRef.current?.readyState === WebSocket.OPEN) {
      wsRef.current.send(msg);
    } else if (retryRef.current && queueRef.current.length < MAX_QUEUED) {
      queueRef.current.push(msg);
    }
  }, []);

  // When the browser comes back online, try again straight away instead of
  // waiting for the next scheduled retry.
  useEffect(() => {
    const retryNow = () => {
      const r = retryRef.current;
      if (!r || wsRef.current) return; // not reconnecting, or a try is in flight
      clearTimeout(r.timer);
      open();
    };
    window.addEventListener('online', retryNow);
    return () => window.removeEventListener('online', retryNow);
  }, [open]);

  useEffect(() => stop, [stop]);

  return { connect, send, disconnect: stop };
}
