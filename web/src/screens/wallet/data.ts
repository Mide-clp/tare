/**
 * Your wallet and One token: the API shapes these two screens read (core/internal/api/summary.go, token.go,
 * costs.go) and the small word helpers they share. Every figure comes from the API; nothing here is fixed data.
 * The shapes themselves are shared (lib/types.ts, re-exported by lib/api.ts).
 */
import { api, seg, type Range, type Summary, type Costs, type TokenView, type Swap, type SwapDetail, type TokenResult, type Wallet } from '../../lib/api';
import { MINUS, THIN, dayMonth, spanDates, num, partWords, partsAt, short, sol, solD } from '../../lib/format';
import type { CostPart } from '../../lib/components/CostCard.svelte';

/** The network fees and tips together, at the decimals of What it cost's card for the same period (its parts follow
 *  its total), so the same total reads the same on both pages: "under 0.01 SOL" beside a 16.18 SOL card. */
export function feesTogether(sum: Summary | null, costs: Costs | null): string {
  const all = walletFees(sum, costs).reduce((a, f) => a + f.sol, 0), card = costs?.totals?.cost_sol;
  return all === 0 || !card ? sol(all) : `${partWords(all, solD(card))}${THIN}SOL`;
}

export { periodQuery } from '../../lib/period';
const withQ = (path: string, q: string) => (q ? `${path}${path.includes('?') ? '&' : '?'}${q}` : path);

export const getSummary = (id: string, q: string, signal?: AbortSignal) => api.get<Summary>(withQ(`/api/wallets/${seg(id)}/summary`, q), { signal });
export const getCosts = (id: string, q: string, extra = '', signal?: AbortSignal) =>
  api.get<Costs>(withQ(`/api/wallets/${seg(id)}/costs${extra ? '?' + extra : ''}`, q), { signal });
/** GET /api/wallets/{id}/trips: each token bought from nothing and sold back to nothing is one trade. */
export type Trip = { mint: string; symbol: string; opened_at: string; closed_at: string; hold_s: number; buys: number; sells: number;
  bought_sol: number; sold_sol: number; fees_sol: number; result_sol: number; cost_sol: number | null; rule_sol: number | null; token_age_s: number | null; signatures: string[] };
/** The buys since sold in the order they were sold, added up (Profit and loss): the deepest fall runs from trade fall_from_n
 *  (after it, 1 is the first) to the low after it, fall_to_n; the typical buy and its likely range (95 in 100). */
export type Money = { closed: number; wins: number; net_sol: number; typical_sol: number; typical_lo_sol: number; typical_hi_sol: number;
  fall_sol: number; fall_from_n: number; fall_to_n: number; fall_from_at: string | null; fall_to_at: string | null };
export type OpenTrip = { mint: string; symbol: string; opened_at: string; buys: number; sells: number; bought_sol: number; sold_sol: number; fees_sol: number; tokens: number; value_sol: number | null };
export type CutCell = { key: string; label: string; trades: number; wins: number; result_sol: number; avg_sol: number; bought_sol: number; cost_known: number; cost_sol: number; cost_share: number | null; too_few: boolean };
export type Cut = { key: string; label: string; cells: CutCell[] };
export type Finding = { cut: string; cell: string; trades: number; wins: number; result_sol: number; others: number; others_wins: number; lead: string; sentence: string; compare: string };
export type RuleCompare = { trades: number; left_out: number; actual_sol: number; rule_sol: number; diff_sol: number; lo_sol: number; hi_sol: number };
/** What exit would have suited you (GET .../trips, exit_report; review.ExitsOf): the wallet's sold buys replayed against simple exits. */
/** One exit: buys it could be priced on (the 15-minute and 1-hour exits need 5-minute prices) and what those made as sold. */
export type ExitResult = { key: string; label: string; buys: number; actual_sol: number; result_sol: number; diff_sol: number; lo_sol: number; hi_sol: number; sure: 'likely' | 'cant_tell';
  /** the wallet typically holds under an hour and most of these buys have prices only to the hour */
  to_hour?: boolean };
export type ExitReport = {
  buys: number; actual_sol: number; exits: ExitResult[]; best: string; waiting: number; to_hour: number; to_day?: number; no_prices?: number;
  habits: { wins: number; losses: number; win_hold_s: number; loss_hold_s: number; up_then_loss: number; up_of: number; given_back: number | null };
};
export type Trips = { exit_report?: ExitReport; trades: number; range: Range; cuts: Cut[]; where: Finding[] | null; rule: RuleCompare; rule_hold_h: number; money: Money; apps?: AppCompare; min_trades: number; tz_min: number;
  totals: { closed: number; wins: number; result_sol: number; cost_known: number; cost_sol: number; result_known: number; before_costs_sol: number; open: number; unknown: number; unknown_trades: number; unchecked?: Record<string, number> };
  closed: Trip[]; open: OpenTrip[]; unknown: { mint: string; symbol: string; reason: string; trades: number }[] };
/** Each trading app's fee on the review's trades, against Jupiter's published rates (GET .../trips, apps). */
export type AppRate = { app: string; pct: number; source: string; read: string; assumed: boolean; note: string };
export type AppUse = { app: string; trades: number; volume_sol: number; fee_sol: number; fee_pct: number | null; published: AppRate | null; route_sol: number; saved_sol: number; new_trades: number };
export type AppCompare = { apps: AppUse[]; range: Range; unchecked: number; route: { name: string; pct: number; new_pct: number; new_hours: number; source: string; read: string; assumed: boolean; note: string }; note: string };
/** The hour cut is in the reader's time zone (tz: minutes east of UTC). */
export const getTrips = (id: string, q: string, signal?: AbortSignal) => api.get<Trips>(withQ(`/api/wallets/${seg(id)}/trips?tz=${-new Date().getTimezoneOffset()}`, q), { signal });

/** How long a trade was held, in words: "under a minute", "12 minutes", "3 hours 5 minutes", "2 days 4 hours". */
export function heldWords(s: number): string {
  if (s < 60) return 'under a minute';
  const m = Math.floor(s / 60), h = Math.floor(m / 60), dd = Math.floor(h / 24);
  const n = (v: number, w: string) => `${v} ${w}${v === 1 ? '' : 's'}`;
  if (m < 60) return n(m, 'minute');
  if (h < 24) return m % 60 ? `${n(h, 'hour')} ${n(m % 60, 'minute')}` : n(h, 'hour');
  return h % 24 ? `${n(dd, 'day')} ${n(h % 24, 'hour')}` : n(dd, 'day');
}

/** A time in the reader's own time zone: "4 Nov 14:05". */
export function localClock(iso: string): string {
  const d = new Date(iso);
  return `${d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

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
  open: 'Still holding', closed: 'Sold all', inherited: 'Sent to you', complex: 'Could not follow', other: 'Other',
};
export const stateWord = (s: string) => STATE_WORDS[s] ?? s.charAt(0).toUpperCase() + s.slice(1);

export const FEE_WORDS: Record<string, { name: string; short: string; about: string }> = {
  bot: { name: 'Trading app fees', short: 'App', about: 'What the trading app took on each trade placed through it.' },
  tips: { name: 'Tips', short: 'Tips', about: 'Extra SOL paid so trades went through sooner.' },
  network: { name: 'Network fees', short: 'Network', about: 'The fee Solana charges for every transaction, with any priority fee.' },
  failed: { name: 'Failed transactions', short: 'Failed', about: 'Fees paid on transactions that did not go through.' },
};
const FEE_ORDER = ['bot', 'tips', 'network', 'failed'];
const OLD_KIND: Record<string, string> = { front_end: 'bot', tip: 'tips', priority: 'network', network: 'network' };

/** The fee lines Your wallet shows: the same four as What it cost, every one listed so a reader
 *  knows it was looked for. From the full cost's lines when the report has them, else from the summary's kinds. */
export function walletFees(sum: Summary | null, costs: Costs | null): { kind: string; sol: number; count: number }[] {
  const lines = costs?.totals?.lines;
  const by: Record<string, { kind: string; sol: number; count: number }> = {};
  for (const k of FEE_ORDER) by[k] = { kind: k, sol: 0, count: 0 };
  if (lines) {
    for (const l of lines) if (by[l.key]) { by[l.key].sol += l.sol; by[l.key].count += l.n; }
  } else {
    for (const f of sum?.fees ?? []) { const k = OLD_KIND[f.kind]; if (k) { by[k].sol += f.sol; by[k].count = Math.max(by[k].count, f.count); } }
  }
  return FEE_ORDER.map((k) => by[k]);
}
export const feeWord = (k: string) => FEE_WORDS[k] ?? { name: k, short: k, about: '' };

export const KIND_WORDS: Record<string, string> = { swap: 'trade', transfer_in: 'came in', transfer_out: 'went out', failed: 'failed', other: 'other' };

/** "in November" when the window sits in one month, else "from 3 Nov to 3 Dec". */
export function whenWords(r: Range | null | undefined): string {
  if (!r) return '';
  const a = new Date(r.from), b = new Date(r.to);
  if (a.getUTCFullYear() === b.getUTCFullYear() && a.getUTCMonth() === b.getUTCMonth()) return `in ${a.toLocaleString('en-GB', { month: 'long', timeZone: 'UTC' })}`;
  return `from ${spanDates(r.from, r.to)}`;
}

/** "13 Nov 15:39" in the reader's own time zone (one clock, named once per page with zoneName). */
export const clock = (iso: string): string => localClock(iso);

/** The reader's time zone as an offset: "UTC", "UTC+1", "UTC+5:30". */
export function zoneName(): string {
  const off = -new Date().getTimezoneOffset();
  if (off === 0) return 'UTC';
  const a = Math.abs(off);
  return `UTC${off > 0 ? '+' : '\u2212'}${Math.floor(a / 60)}${a % 60 ? `:${String(a % 60).padStart(2, '0')}` : ''}`;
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

/** Marks that ink in once per screen per session. */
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
export type TokenRow = TokenResult & { key: string; label: string; mono: boolean; trades: number | null; href: string; counted: boolean; held: boolean };

/** The One token route for a token: its symbol when that is plain and names one token, else its mint. */
export function tokenHref(t: { symbol?: string | null; mint?: string | null }, all: { symbol?: string | null }[]): string {
  const s = t.symbol ?? '';
  const plain = /^[A-Za-z0-9]{1,16}$/.test(s) && all.filter((x) => x.symbol === s).length === 1;
  return '#/token/' + encodeURIComponent(plain ? s : (t.mint ?? s));
}

/**
 * The closed trades' figures as printed, one rounding for the sentence, the card and the panel.
 * When the card's two parts add up to the result (lost before costs plus costs), they are rounded as one set so they
 * add up as printed; otherwise each prints at the result's decimals. Words are magnitudes; sign() gives the minus.
 */
export function closedWords(c: { net_sol: number; before_costs_sol: number; cost_sol: number }) {
  const d = solD(c.net_sol);
  const adds = c.net_sol < 0 && c.before_costs_sol <= 0;
  const r = adds ? partsAt([-c.before_costs_sol, c.cost_sol], -c.net_sol, d) : null;
  return {
    d, adds,
    net: num(Math.abs(c.net_sol), d),
    before: r ? r.parts[0] : num(Math.abs(c.before_costs_sol), d),
    cost: r ? r.parts[1] : num(c.cost_sol, d),
  };
}
export const sign = (v: number, plus = true) => (v < 0 ? MINUS : plus ? '+' : '');

/** Decimals that tell an axis's ticks apart: 0.5 → 1, 0.002 → 3 (no row of "0.0" labels). */
export const stepDec = (step: number) => Math.max(0, Math.min(6, -Math.floor(Math.log10(step) + 1e-9)));

/**
 * The result of the buys since sold, split the way Review shows it (one source for Review and Profit and loss):
 * before is the checked buys' own result before costs; rest and restSol are the buys Tare could not check and
 * what they made or lost, never folded into the tokens rising or falling. parts feeds the cost card: three parts
 * only when all three point the same way as the result, so the bar adds up; else none and the sentences say it.
 */
export function resultSplit(tt: Trips['totals'], you: boolean, d: number): { before: number; rest: number; restSol: number; parts: CostPart[] } {
  const before = tt.result_known + tt.cost_sol, rest = tt.closed - tt.cost_known, restSol = tt.result_sol - tt.result_known;
  const out = { before, rest, restSol, parts: [] as CostPart[] };
  if (!tt.closed) return out;
  const c: CostPart = { key: 'impact', label: 'Slippage, fees and tips', value: tt.cost_sol, d };
  if (rest > 0) {
    const u: CostPart = { key: 'joined', label: `${rest === 1 ? '1 buy' : `${num(rest)} buys`} not checked`, value: Math.abs(restSol), d, help: null };
    if (tt.result_sol < 0 && before <= 0 && restSol <= 0) out.parts = [{ key: 'ink', label: 'Tokens fell in price', value: -before, d }, c, u];
    return out;
  }
  if (tt.result_sol >= 0) out.parts = [{ key: 'ink', label: you ? 'You kept' : 'This wallet kept', value: tt.result_sol, d }, c];
  else if (before > 0) out.parts = [{ key: 'ink', label: 'Tokens rose in price', value: before, d }, c];
  else out.parts = [{ key: 'ink', label: 'Tokens fell in price', value: -before, d }, c];
  return out;
}
