/**
 * Your limits: the API shapes (core/internal/api/limits.go, core/internal/limits) and the words the page and Plan a
 * trade share. Everything the API sends is read from what Tare already stored; the page asks CoinGecko for nothing.
 */
import { api, seg } from '../../lib/api';
import { num, sol } from '../../lib/format';

export type Key = 'largest_trade' | 'pool_share' | 'daily_loss' | 'price_impact';
export type LimitSet = { max_trade_sol: number; max_pool_pct: number; daily_loss_sol: number; max_impact_pct: number };
export type Version = LimitSet & { version: number; created_at: string; replaced_at: string | null };
export type Reading = {
  key: Key; name: string; unit: 'SOL' | '%'; cap: number; value: number | null; over: boolean;
  signature: string | null; at: string | null; mint: string | null; symbol: string | null; day?: string; counted: number; breaks: number;
};
export type Break = {
  key: Key; name: string; unit: 'SOL' | '%'; value: number; cap: number; signature: string; at: string; mint: string; symbol: string;
  cost_sol: number | null; day?: string;
};
export type Limits = {
  range: { from: string; to: string };
  /** The limits in force; version 0 (created_at null) when none were saved: the starting limits. */
  limits: LimitSet & { version: number; created_at: string | null };
  saved: boolean; can_edit: boolean; edit_words: string;
  history: Version[]; readings: Reading[]; breaks: Break[]; trades: number; sold_in_full: number;
  /** the limits the readings and breaks were weighed against */
  weighed: LimitSet;
  bounds: { max_sol: number; max_pct: number }; note: string;
};

const withQ = (path: string, q: string) => (q ? `${path}${path.includes('?') ? '&' : '?'}${q}` : path);
/** The limits and the trades weighed against set (the limits on the page, saved or not); none: the saved or starting ones. */
export const getLimits = (id: string, q = '', signal?: AbortSignal, set?: LimitSet) =>
  api.get<Limits>(withQ(`/api/wallets/${seg(id)}/limits?tz=${-new Date().getTimezoneOffset()}${set ? `&max_trade_sol=${set.max_trade_sol}&max_pool_pct=${set.max_pool_pct}&daily_loss_sol=${set.daily_loss_sol}&max_impact_pct=${set.max_impact_pct}` : ''}`, q), { signal });
export const putLimits = (id: string, set: LimitSet, q = '') => api.put<Limits>(withQ(`/api/wallets/${seg(id)}/limits?tz=${-new Date().getTimezoneOffset()}`, q), set);

export const KEYS: Key[] = ['largest_trade', 'pool_share', 'daily_loss', 'price_impact'];
export const FIELD: Record<Key, keyof LimitSet> = { largest_trade: 'max_trade_sol', pool_share: 'max_pool_pct', daily_loss: 'daily_loss_sol', price_impact: 'max_impact_pct' };
export const NAME: Record<Key, string> = { largest_trade: 'Largest trade', pool_share: 'Share of a pool', daily_loss: 'Daily loss', price_impact: 'Price impact limit' };
export const UNIT: Record<Key, 'SOL' | '%'> = { largest_trade: 'SOL', pool_share: '%', daily_loss: 'SOL', price_impact: '%' };
/** What each limit guards, in one sentence. */
export const SAYS: Record<Key, string> = {
  largest_trade: 'No single trade bigger than this.',
  pool_share: 'No trade that takes more than this share of a pool’s money.',
  daily_loss: 'Stop for the day once this much is lost on tokens sold in full. The day starts at midnight, your time.',
  price_impact: 'The most price impact one trade may have.',
};

/** The sizes the minus and plus step through, per limit. */
const SOL_STEPS = [0.1, 0.25, 0.5, 1, 1.5, 2, 2.5, 3, 4, 5, 6, 7.5, 8, 10, 12, 15, 20, 25, 30, 40, 50, 75, 100, 150, 200, 250, 500, 1000, 2500, 5000, 10000];
const PCT_STEPS = [0.1, 0.25, 0.5, 0.75, 1, 1.5, 2, 2.5, 3, 4, 5, 6, 7.5, 10, 12.5, 15, 20, 25, 30, 40, 50, 75, 100];
export const stepsOf = (k: Key) => (UNIT[k] === 'SOL' ? SOL_STEPS : PCT_STEPS);
export function nudge(k: Key, v: number, d: number): number {
  const s = stepsOf(k);
  const next = d > 0 ? s.find((x) => x > v * 1.0001) : s.slice().reverse().find((x) => x < v * 0.9999);
  return next ?? v;
}

/** A limit as it was set: no trailing zeros ("10 SOL", "2.5%"). */
export function capWords(v: number, unit: 'SOL' | '%'): string {
  const d = Math.abs(v - Math.round(v)) < 1e-9 ? 0 : Math.abs(v * 10 - Math.round(v * 10)) < 1e-9 ? 1 : 2;
  return unit === '%' ? `${num(v, d)}%` : `${num(v, d)} SOL`;
}
/** A figure weighed against a limit: SOL at the size rule, a percent with one decimal. */
export function valWords(v: number | null, unit: 'SOL' | '%'): string {
  if (v == null) return 'not known';
  if (unit === '%') return v > 0 && v < 0.05 ? 'under 0.1%' : `${num(v, 1)}%`;
  return sol(v);
}
/** The limits lane's short words: "10 SOL max", "3% price impact", "2% of a pool". */
export function laneWords(k: Key, cap: number): string {
  return k === 'largest_trade' ? `${capWords(cap, 'SOL')} max` : k === 'price_impact' ? `${capWords(cap, '%')} price impact` : `${capWords(cap, '%')} of a pool`;
}

/** What a reading names, before its dates: "Your largest trade", "This wallet's worst day". */
export function readingLead(k: Key, you: boolean): string {
  const who = you ? 'Your' : 'This wallet’s';
  switch (k) {
    case 'largest_trade': return `${who} largest trade`;
    case 'pool_share': return 'The largest share of a pool one trade took';
    case 'daily_loss': return `${who} worst day`;
    default: return 'The most price impact one trade had';
  }
}
