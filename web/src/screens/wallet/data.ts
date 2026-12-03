/**
 * Your wallet and One token: the API shapes these two screens read (core/internal/api/summary.go, token.go,
 * costs.go) and the small word helpers they share. Every figure comes from the API; nothing here is fixed data.
 * Local to the screens until api.ts carries these types (see the screens' report).
 */
import { api, seg, type Wallet } from '../../lib/api';
import { dayMonth, short } from '../../lib/format';

export type Range = { from: string; to: string };

export type TokenResult = {
  mint: string | null;
  symbol: string | null;
  name?: string | null;
  /** open (still held), closed (sold out), inherited (arrived by transfer), complex, other */
  state: string;
  bought_sol: number;
  sold_sol: number;
  fees_sol: number;
  /** SOL from sells less SOL into buys and those trades' fees, in the period */
  result_sol: number;
  /** false for a token that arrived by transfer: its sales are not a result */
  in_money?: boolean;
  why_not_counted?: string | null;
  /** costs of every priced trade of the token, sold or not */
  cost_sol?: number;
  qty?: string;
  decimals?: number;
  mark_usd?: number | null;
  marked_at?: string | null;
};

export type Summary = {
  wallet: Wallet;
  range: Range;
  totals: {
    sol_in: number; sol_out: number; transfers_in_sol: number; transfers_out_sol: number; fees_sol: number; tips_sol: number;
    net_sol: number; txs: number; swaps: number; cost_sol_all: number; cost_sol_closed: number; cost_usd: number;
    cost_bps: number | null; priced: number; left_out: number;
  };
  money: {
    all: { net_sol: number; bought_sol: number; sold_sol: number; fees_sol: number; cost_sol_all: number; cost_sol_closed: number };
    closed: { net_sol: number; cost_sol: number; before_costs_sol: number; trades: number; tokens: number };
    words: string;
  };
  by_day: { day: string; sol_in: number; sol_out: number; txs: number }[];
  balance: { day: string; sol: number }[];
  pnl_by_token: TokenResult[];
  by_kind: { kind: string; count: number; sol: number }[];
  by_venue: { venue: string; count: number; volume_sol: number }[];
  by_counterparty: { counterparty: string; label: string | null; count: number; sol_in: number; sol_out: number }[];
  fees: { kind: string; sol: number; count: number }[];
  largest: { signature: string; at: string; kind: string; sol: number; symbol: string | null }[];
  missing: string[];
};

export type CostTotals = {
  swaps: number; priced: number; left_out: number; pending: number; cost_sol: number; cost_usd: number; cost_bps: number | null;
  median_bps: number | null; volume_sol: number; impact_sol: number; impact_bps: number | null; timing_sol: number;
  timing_bps: number | null; fees_sol: number; fees_bps: number | null; impact_timing_joined_sol: number; impact_timing_joined_bps: number | null;
};
export type CostGroup = { key: string; n: number; priced: number; volume_sol: number; cost_sol: number; cost_bps: number | null; median_bps: number | null };
export type Costs = { range: Range; totals: CostTotals; groups: CostGroup[] | null; left_out_by_reason: { reason: string; words: string; count: number }[]; grades: Record<string, number> };

export type Swap = {
  signature: string; at: string; mint: string; symbol: string | null; side: 'buy' | 'sell'; size_sol: number | null; size_usd: number | null;
  quote: string; price_unit: string; venue: string | null; route_label: string | null; swap_price: number | null; fair_price: number | null;
  cost_bps: number | null; cost_sol: number | null; cost_usd: number | null; impact_bps: number | null; timing_bps: number | null; fees_bps: number | null;
  impact_timing_joined: boolean; grade: string | null; status: string; left_out_reason: string | null; left_out_words: string | null;
};

export type TokenView = {
  mint: string; symbol: string | null; name: string | null; trades: number; buys: number; sells: number; first_at: string; last_at: string;
  totals: CostTotals;
  position: { state: string; qty: number; cost_usd: number | null; realised_usd: number | null; mark_usd: number | null } | null;
  price_move: { from: string; to: string; price_from_usd: number; price_to_usd: number; pct: number; words: string } | null;
  data_source: string;
};

export type SwapDetail = {
  pool: { address: string; name: string | null; dex: string | null; reserve_usd: number | null; multi_pool: boolean } | null;
  grade_line: string | null;
  split: { impact_sol: number; timing_sol: number; fees_sol: number; total_sol: number; joined: boolean } | null;
  explorer: { pool?: string; token?: string; tx?: string } | null;
};

/** The period switch (Day, Week, Month) as from= and to= on the report's window; Month is the whole window. */
export function periodQuery(w: Wallet | null, period: 'day' | 'week' | 'month'): string {
  if (!w || period === 'month' || !w.window_to) return '';
  const to = new Date(w.window_to);
  const from = new Date(to.getTime() - (period === 'day' ? 1 : 7) * 864e5);
  return `from=${encodeURIComponent(from.toISOString())}&to=${encodeURIComponent(to.toISOString())}`;
}
const withQ = (path: string, q: string) => (q ? `${path}${path.includes('?') ? '&' : '?'}${q}` : path);

export const getSummary = (id: string, q: string, signal?: AbortSignal) => api.get<Summary>(withQ(`/api/wallets/${seg(id)}/summary`, q), { signal });
export const getCosts = (id: string, q: string, extra = '', signal?: AbortSignal) =>
  api.get<Costs>(withQ(`/api/wallets/${seg(id)}/costs${extra ? '?' + extra : ''}`, q), { signal });
export const getToken = (id: string, mint: string, q: string, signal?: AbortSignal) => api.get<TokenView>(withQ(`/api/wallets/${seg(id)}/tokens/${seg(mint)}`, q), { signal });
export const getSwaps = (id: string, mint: string, q: string, signal?: AbortSignal) =>
  api.get<{ rows: Swap[]; total: number }>(withQ(`/api/wallets/${seg(id)}/swaps?mint=${seg(mint)}&limit=500`, q), { signal });
export const getSwapDetail = (id: string, sig: string, signal?: AbortSignal) => api.get<SwapDetail>(`/api/wallets/${seg(id)}/swaps/${seg(sig)}`, { signal });

/** A report still being read or priced: the page shows how far it got. */
export const stillReading = (w: Wallet | null) => !!w && (w.status === 'queued' || w.status === 'reading' || w.status === 'pricing');

// ---- words ------------------------------------------------------------------------------------------------------

const ENT: Record<string, string> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'" };
/** A token's symbol as a person reads it: entities decoded, invisible fillers dropped; the short mint when nothing is left. */
export function symOf(t: { symbol?: string | null; mint?: string | null }): string {
  const s = (t.symbol ?? '').replace(/&(amp|lt|gt|quot|#39);/g, (m) => ENT[m]).replace(/[\s\u3164\u115F\u1160\u200B-\u200D\uFEFF]/g, '');
  return s || (t.mint ? short(t.mint) : 'Other');
}
/** True when the symbol shown is the short mint (render it in mono). */
export const symIsMint = (t: { symbol?: string | null; mint?: string | null }) => !!t.mint && symOf(t) === short(t.mint);

/** How costs.go names a token group (symbol, else the short mint), so a group can be matched to its token. */
export const groupKey = (t: { symbol?: string | null; mint?: string | null }) => (t.symbol ? t.symbol : t.mint ? `${t.mint.slice(0, 4)}…${t.mint.slice(-4)}` : 'other');

export const STATE_WORDS: Record<string, string> = {
  open: 'Still held', closed: 'Sold out', inherited: 'Came by transfer', complex: 'Not followed', other: 'Other',
};
export const stateWord = (s: string) => STATE_WORDS[s] ?? s.charAt(0).toUpperCase() + s.slice(1);

export const FEE_WORDS: Record<string, { name: string; short: string; about: string }> = {
  network: { name: 'Network fees', short: 'Network', about: 'The fixed fee Solana charges for every transaction.' },
  priority: { name: 'Priority fees', short: 'Priority', about: 'What was added to be included sooner.' },
  tip: { name: 'Tips', short: 'Tips', about: 'What was paid to have a group of transactions included together.' },
  front_end: { name: 'App fees', short: 'App', about: 'What the app the trade went through kept for itself.' },
};
export const feeWord = (k: string) => FEE_WORDS[k] ?? { name: k, short: k, about: '' };

export const KIND_WORDS: Record<string, string> = { swap: 'trade', transfer_in: 'came in', transfer_out: 'went out', failed: 'failed', other: 'other' };

/** "in November" when the window sits in one month, else "from 3 Nov to 3 Dec". */
export function whenWords(r: Range | null | undefined): string {
  if (!r) return '';
  const a = new Date(r.from), b = new Date(r.to);
  if (a.getUTCFullYear() === b.getUTCFullYear() && a.getUTCMonth() === b.getUTCMonth()) return `in ${a.toLocaleString('en-GB', { month: 'long', timeZone: 'UTC' })}`;
  return `from ${dayMonth(r.from)} to ${dayMonth(r.to)}`;
}

/** "13 Nov 15:39" in UTC. */
export function clock(iso: string): string {
  const d = new Date(iso);
  return `${dayMonth(iso)} ${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')}`;
}

/** Decimals that keep a small SOL figure readable: 2, or more for amounts under a hundredth. */
export const dOf = (v: number | null | undefined) => (v == null ? 2 : Math.abs(v) >= 0.01 || v === 0 ? 2 : Math.abs(v) >= 0.0001 ? 4 : 6);

/** Tidy tick steps over [lo, hi] with about n ticks, always holding 0. */
export function ticks(lo: number, hi: number, n = 5): { lo: number; hi: number; step: number; list: number[] } {
  const span = Math.max(1e-9, hi - lo);
  const raw = span / n, mag = 10 ** Math.floor(Math.log10(raw)), f = raw / mag;
  const step = (f < 1.5 ? 1 : f < 3 ? 2 : f < 7 ? 5 : 10) * mag;
  const a = Math.floor(Math.min(0, lo) / step) * step, b = Math.ceil(Math.max(0, hi) / step) * step;
  const list: number[] = [];
  for (let v = a; v <= b + step / 2; v += step) list.push(Math.abs(v) < step / 1e6 ? 0 : +v.toPrecision(12));
  return { lo: a, hi: b, step, list };
}

/** Marks that ink in once per screen per session (HANDOFF 6: Ink-in and Trace). */
const seen = new Set<string>();
export function firstView(key: string): boolean {
  if (seen.has(key)) return false;
  seen.add(key);
  return true;
}

/** Keys a screen answers: never while typing or when a dialog holds the keys. */
export function screenKey(e: KeyboardEvent, blocking: number): boolean {
  if (e.metaKey || e.ctrlKey || e.altKey || blocking > 0) return false;
  const t = e.target as HTMLElement | null;
  if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable)) return false;
  if (t?.closest('[role="dialog"], [data-sheet]')) return false;
  return true;
}

/** One token as Your wallet lists it: the API's row plus its name for people, its trade count and its page. */
export type TokenRow = TokenResult & { key: string; label: string; mono: boolean; trades: number | null; href: string; counted: boolean };

/** The One token route for a token: its symbol when that is plain and names one token, else its mint. */
export function tokenHref(t: { symbol?: string | null; mint?: string | null }, all: { symbol?: string | null }[]): string {
  const s = t.symbol ?? '';
  const plain = /^[A-Za-z0-9]{1,16}$/.test(s) && all.filter((x) => x.symbol === s).length === 1;
  return '#/token/' + encodeURIComponent(plain ? s : (t.mint ?? s));
}
