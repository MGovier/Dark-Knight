import { useReducer } from 'react';
import {
  Entry, ServerMessage, StateView,
  MSG_CHRONICLE, MSG_ERROR, MSG_REMOVED, MSG_STATE,
} from '../lib/protocol';

export interface GameState {
  view: StateView | null;
  chronicle: Entry[];
  error: string;
  // A transient message about a move the server refused.
  notice: string;
}

const initialState: GameState = { view: null, chronicle: [], error: '', notice: '' };

type Action =
  | { type: 'ws_message'; msg: ServerMessage }
  | { type: 'left'; error?: string }
  | { type: 'set_error'; error: string }
  | { type: 'clear_notice' };

function reducer(state: GameState, action: Action): GameState {
  switch (action.type) {
    case 'left':
      return { ...initialState, error: action.error ?? '' };
    case 'set_error':
      return { ...state, error: action.error };
    case 'clear_notice':
      return { ...state, notice: '' };
    case 'ws_message':
      return onMessage(state, action.msg);
  }
}

function onMessage(state: GameState, msg: ServerMessage): GameState {
  switch (msg.type) {
    case MSG_STATE:
      return { ...state, view: msg.data as StateView, error: '' };
    case MSG_CHRONICLE: {
      const entries = (msg.data.entries ?? []) as Entry[];
      if (msg.data.reset) return { ...state, chronicle: entries };
      // Ignore entries already held (e.g. after a reconnect).
      const last = state.chronicle.length ? state.chronicle[state.chronicle.length - 1].seq : 0;
      return { ...state, chronicle: [...state.chronicle, ...entries.filter(e => e.seq > last)] };
    }
    case MSG_REMOVED:
      return { ...initialState, error: 'You were removed from the game' };
    case MSG_ERROR:
      // Before the game loads, errors belong on the home screen.
      if (!state.view) return { ...state, error: msg.data.message };
      return { ...state, notice: msg.data.message };
  }
  return state;
}

export function useGame() {
  return useReducer(reducer, initialState);
}
