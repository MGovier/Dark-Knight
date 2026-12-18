// Messages and views shared with the server (backend/internal/game).

// Client -> Server
export const MSG_SET_SEATS = 'set_seats';
export const MSG_KICK = 'kick';
export const MSG_START = 'start';
export const MSG_NOMINATE = 'nominate';
export const MSG_VOTE = 'vote';
export const MSG_DISCARD = 'discard';
export const MSG_SEAL = 'seal';
export const MSG_VETO = 'veto';
export const MSG_VETO_ANSWER = 'veto_answer';
export const MSG_POWER = 'power';
export const MSG_READY = 'ready';
export const MSG_CHAT = 'chat';
export const MSG_PLAY_AGAIN = 'play_again';

// Server -> Client
export const MSG_STATE = 'state';
export const MSG_CHRONICLE = 'chronicle';
export const MSG_ERROR = 'error';
export const MSG_REMOVED = 'removed';

export type Stage = 'lobby' | 'playing' | 'over';
export type Phase = 'nomination' | 'vote' | 'draw' | 'seal' | 'veto' | 'debate' | 'power' | 'over';
export type Role = 'loyal' | 'traitor' | 'dark_knight';
export type Order = 'noble' | 'shadow';
export type Vote = '' | 'aye' | 'nay';
export type Power = '' | 'interrogate' | 'scry' | 'heir' | 'banish';
export type Faction = '' | 'loyal' | 'shadow';

export interface PlayerView {
  id: string;
  name: string;
  human: boolean;
  squire?: boolean;
  seat: number;
  colour: string;
  tagline?: string;
  connected: boolean;
  alive: boolean;
  provenNotDark?: boolean;
  interrogated?: boolean;
  voted?: boolean;
  ready?: boolean;
}

export interface GameView {
  phase: Phase;
  round: number;
  regent: number;
  nominee: number;
  champion: number;
  lastRegent: number;
  lastChampion: number;
  noble: number;
  shadow: number;
  unrest: number;
  deck: number;
  hearth: number;
  powerTrack: Power[];
  vetoUnlocked: boolean;
  debateCause?: string;
  pendingPower?: Power;
  deadline: number;
  phaseMs: number;
  eligible?: number[];
  powerTargets?: number[];
  hand?: Order[];
  canVeto?: boolean;
  yourVote?: Vote;
  lastVotes?: Vote[];
  chatOpen: boolean;
}

export interface MeView {
  seat: number;
  role: Role;
  allies: number[];
  darkKnight: number;
}

export interface Thought {
  seat: number;
  round: number;
  kind: string;
  text: string;
}

export interface ResultView {
  winner: Faction;
  reason: string;
  text: string;
  roles: Role[];
  thoughts: Thought[];
}

export interface StateView {
  code: string;
  stage: Stage;
  hostId: string;
  you: string;
  seatCount: number;
  players: PlayerView[];
  game?: GameView;
  me?: MeView;
  result?: ResultView;
}

export interface Entry {
  seq: number;
  round: number;
  kind: 'event' | 'chat' | 'notice';
  speaker: number;
  text: string;
  event?: string;
  order?: Order;
  private?: boolean;
}

export interface ServerMessage {
  type: string;
  data: any;
}

export const MIN_SEATS = 5;
export const MAX_SEATS = 10;
export const NOBLE_TO_WIN = 5;
export const SHADOW_TO_WIN = 6;
export const MAX_UNREST = 3;

export const ROLE_NAMES: Record<Role, string> = {
  loyal: 'Loyal Knight',
  traitor: 'Traitor',
  dark_knight: 'The Dark Knight',
};

export const POWER_NAMES: Record<Power, string> = {
  '': '',
  interrogate: 'Interrogation',
  scry: 'Scrying Glass',
  heir: 'Name the Heir',
  banish: 'Banishment',
};

export const POWER_HELP: Record<Power, string> = {
  '': '',
  interrogate: 'Learn one knight’s allegiance in secret.',
  scry: 'See the next three orders in the chest.',
  heir: 'Choose who will be the next Regent.',
  banish: 'Banish a knight from the castle. If it is the Dark Knight, the Loyal win.',
};
