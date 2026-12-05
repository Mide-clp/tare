/**
 * Unexpected moves (H10): the shapes of GET /api/wallets/{id}/moves and POST /api/wallets/{id}/moves/{sig}/known
 * (core/internal/api/moves.go), and the page's words that are not the server's. Every sentence about one move comes
 * from the server (title, words, detail, short); other addresses arrive in their short form only.
 */
import { api, seg, type Range } from '../../lib/api';

export type MoveKind = 'approval' | 'new_address' | 'unknown_program' | 'unasked_tokens';
export type Move = {
  signature: string; at: string; kind: MoveKind; title: string; words: string; short: string; detail: string;
  symbol: string | null; mint: string | null; other: string | null; action: boolean; known: boolean; open: boolean;
};
export type Moves = {
  range: Range; read: { from: string | null; to: string | null; txs: number };
  moves: Move[]; earlier: number; days: { day: string; n: number }[]; counts: Record<MoveKind, number>;
  need_you: number; to_look: number; known: number; can_mark: boolean; read_only: string | null;
};

const withQ = (path: string, q: string) => (q ? `${path}?${q}` : path);
export const getMoves = (id: string, q: string, signal?: AbortSignal) => api.get<Moves>(withQ(`/api/wallets/${seg(id)}/moves`, q), { signal });
export const markMove = (id: string, sig: string, known: boolean, q: string) =>
  api.post<Moves>(withQ(`/api/wallets/${seg(id)}/moves/${seg(sig)}/known`, q), { known });

/** The kind as the panel's kind line and the "What Tare looks for" list name it (moves.js KIND). */
export const KIND: Record<MoveKind, string> = {
  approval: 'An open permission', new_address: 'A send to a new address', unknown_program: 'An unknown program', unasked_tokens: 'Tokens sent without asking',
};
/** Why the kind matters, in one or two sentences (moves.js WHY): "you" on the reader's own wallet, else "this wallet". */
export function whyOf(k: MoveKind, you: boolean): string {
  const your = you ? 'your' : 'its', who = you ? 'you' : 'this wallet';
  switch (k) {
    case 'approval': return `A permission lets another address move ${your} tokens without asking again. It stays open until it is closed in the wallet app.`;
    case 'new_address': return `Money went to an address this wallet never used before. If ${who} did not mean to send it, treat the wallet as at risk.`;
    case 'unknown_program': return 'The transaction used a program Tare does not know. If it moved nothing, it is likely harmless.';
    case 'unasked_tokens': return `Tokens arrived that ${who} did not buy or ask for. They are often bait to get ${you ? 'you' : 'its owner'} to sign something. Do not trade or open them.`;
  }
}
export const KINDS: MoveKind[] = ['approval', 'new_address', 'unknown_program', 'unasked_tokens'];

/** The move's state word and tone (moves.js stateOf). */
export function stateOf(m: Move): { word: string; tone: 'warning' | 'muted'; icon: 'triangle-alert' | 'check' | 'minus' } {
  if (m.known) return { word: 'Known', tone: 'muted', icon: 'check' };
  if (m.action) return { word: 'Look now', tone: 'warning', icon: 'triangle-alert' };
  return { word: 'Probably harmless', tone: 'muted', icon: 'minus' };
}

export type Tab = 'look' | 'known' | 'all';
export const inTab = (m: Move, t: Tab) => (t === 'look' ? !m.known : t === 'known' ? m.known : true);
