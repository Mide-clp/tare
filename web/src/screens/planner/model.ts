/**
 * Plan a trade's data: POST /api/plan/estimate (core/internal/api/plan.go) and the reading of its model.
 *
 * The API answers for one token, side and size, and returns the model it read the estimate from (`bands`: the cost
 * at the median size of each band of the pool's own trades). `at()` and `curve()` read that model the way the
 * server does (core/internal/planner/planner.go, Model.At and Model.Curve: log-size interpolation between bands,
 * flat beyond the last), so the weight can move and the figures follow while the pointer is down without spending a
 * plan from the user's hourly allowance. When the size settles, the screen asks the API again and shows its answer.
 */
import { api, ApiError } from '../../lib/api';

export type Side = 'buy' | 'sell';
/** A token the picker offers: its mint and the label to show (the symbol, or a short address in mono). */
export type TokenOption = { mint: string; label: string; mono: boolean; traded: number };
export type Est = { size_sol: number; cost_bps: number; low_bps: number; high_bps: number; beyond_data: boolean };
export type Band = { size_sol: number; cost_bps: number; low_bps: number; high_bps: number; trades: number };
export type Split = { trades: number; size_sol_each: number; cost_bps: number; cost_sol: number; saves_sol: number; note: string };

export type Plan = {
  mint: string; symbol?: string; side: Side; size_sol: number; pool: string;
  window_from: string | null; window_to: string | null; trades_read: number; side_trades: number;
  partial: boolean; partial_words?: string; note: string; data_source: string;
  enough: boolean; words?: string; trades: number;
  estimate?: Est; cost_sol?: number; split?: Split; sizes?: Est[]; curve?: Est[]; bands?: Band[]; beyond_words?: string;
  /** The largest recent trade the fit used: a size above it is bigger than any recent trade. */
  max_sol?: number;
  /** The pool's money in SOL, from its size as CoinGecko last gave it: a size's share of the pool (Your limits). */
  pool_reserve_sol?: number;
  /** Every size the API was asked about is past the largest recent trade; the words say so instead of a table. */
  all_beyond?: boolean; all_beyond_words?: string;
  /** The pool's own size answers where recent trades do not: the impact at this size and the largest sizes under 1% and 5%. */
  pool_estimate?: { reserve_sol: number; impact_pct: number; under_1pct_sol: number; under_5pct_sol: number };
  /** Where the line comes from the pool's size (from pool_from_sol up), in words. */
  pool_words?: string; pool_from_sol?: number;
  /** Over 5% price impact: the size is too big for the pool, with the largest sizes that are not. */
  too_big_words?: string;
  /** The largest pool paired with SOL is nearly empty: it is not weighed. */
  pool_empty_words?: string;
  jupiter_largest?: JupLargest;
} & Route;

/** The same size in 3 smaller trades, quoted by Jupiter. */
export type JupSplit = { trades: number; size_sol_each: number; impact_pct: number; cost_sol: number; saves_sol: number };
/** Jupiter's quote for a trade across all pools (the headline), or why there is none (then the largest pool alone).
 *  gap_words: why Jupiter and the largest single pool differ, when they differ by much. */
export type Route = {
  jupiter?: { impact_pct: number; cost_sol: number; venues: string[] | null; pools?: string[] | null; at: string; split?: JupSplit };
  jupiter_words?: string;
  gap_words?: string;
};
/** The largest sizes Jupiter quotes under 1% and 5% price impact; more_*: no size asked reached it, so it is more. */
export type JupLargest = { under_1pct_sol: number; under_5pct_sol: number; below_1pct_sol?: number; below_5pct_sol?: number; more_1pct?: boolean; more_5pct?: boolean };

/** Jupiter's quote alone for a size read off a plan already in hand (no plan spent). poolPct is the largest single
 *  pool's estimate for the size, so the answer can say why the two differ. */
export async function route(mint: string, side: Side, size: number, poolPct: number | null, pool: string, signal?: AbortSignal): Promise<Route & { size_sol: number }> {
  const extra = poolPct != null && poolPct >= 0 ? `&pool_pct=${poolPct}&pool=${encodeURIComponent(pool)}` : '';
  return api.get(`/api/plan/jupiter?mint=${encodeURIComponent(mint)}&side=${side}&size_sol=${size}${extra}`, { signal });
}

/** A largest size under a price impact, as the page writes it (plan.go largestWords). */
export function largestWords(under: number, below: number | undefined, more: boolean | undefined): string {
  if (under > 0) return `${more ? 'more than' : 'about'} ${sizeWords(under)} SOL`;
  if (below) return `under ${sizeWords(below)} SOL`;
  return 'not known';
}

/** The price impact, in percent, of a trade of size in a pool holding reserve SOL in all (planner.PoolImpact). */
export const poolImpact = (reserve: number, size: number) => (reserve > 0 && size > 0 ? (100 * size) / (reserve / 2 + size) : 0);
/** The largest size whose pool impact stays under pct (planner.LargestUnder). */
export const largestUnder = (reserve: number, pct: number) => (reserve > 0 && pct > 0 && pct < 100 ? ((reserve / 2) * pct) / (100 - pct) : 0);

/** What the screen shows for one size: the API's answer when it was for this size, else read from its model. */
export type Reading = { size: number; est: Est; cost_sol: number; split: Split; sizes: Est[]; curve: Est[]; fromApi: boolean };

export const MIN_SIZE = 0.01;
export const MAX_SIZE = 100000; // plan.go MaxPlanSOL

/** `max` is the largest recent trade (Plan.max_sol); without it, the last band's size marks where the data ends. */
export function at(bands: Band[], size: number, max = 0): Est {
  const e: Est = { size_sol: size, cost_bps: 0, low_bps: 0, high_bps: 0, beyond_data: false };
  if (!bands.length || size <= 0) return e;
  const set = (b: Band) => { e.cost_bps = b.cost_bps; e.low_bps = b.low_bps; e.high_bps = b.high_bps; };
  const last = bands[bands.length - 1];
  if (size <= bands[0].size_sol) set(bands[0]);
  else if (size >= last.size_sol) set(last);
  else {
    for (let i = 1; i < bands.length; i++) {
      if (size <= bands[i].size_sol) {
        const a = bands[i - 1], b = bands[i];
        const f = b.size_sol > a.size_sol ? (Math.log(size) - Math.log(a.size_sol)) / (Math.log(b.size_sol) - Math.log(a.size_sol)) : 0;
        e.cost_bps = a.cost_bps + f * (b.cost_bps - a.cost_bps);
        e.low_bps = a.low_bps + f * (b.low_bps - a.low_bps);
        e.high_bps = a.high_bps + f * (b.high_bps - a.high_bps);
        break;
      }
    }
  }
  e.beyond_data = size > Math.max(max, last.size_sol) * 1.0001;
  return e;
}

export function curve(bands: Band[], upTo: number, n = 20, max = 0): Est[] {
  if (!bands.length) return [];
  const lo = bands[0].size_sol, hi = Math.max(upTo, bands[bands.length - 1].size_sol);
  if (lo <= 0 || hi <= lo) return [at(bands, lo, max)];
  return Array.from({ length: n }, (_, i) => at(bands, Math.exp(Math.log(lo) + (i / (n - 1)) * (Math.log(hi) - Math.log(lo))), max));
}

/** The reading for `size` from a plan (same token and side). Null when the plan has no model (too few trades). */
export function read(p: Plan, size: number): Reading | null {
  if (!p.enough || !p.bands?.length || !p.estimate || !p.split) return null;
  if (Math.abs(p.size_sol - size) < 1e-9) {
    return { size, est: p.estimate, cost_sol: p.cost_sol ?? 0, split: p.split, sizes: p.sizes ?? [], curve: p.curve ?? [], fromApi: true };
  }
  const mx = p.max_sol ?? 0;
  const est = at(p.bands, size, mx), each = at(p.bands, size / 3, mx);
  return {
    size, est, cost_sol: (size * est.cost_bps) / 1e4, fromApi: false,
    split: { ...p.split, size_sol_each: size / 3, cost_bps: each.cost_bps, cost_sol: (size * each.cost_bps) / 1e4, saves_sol: (size * (est.cost_bps - each.cost_bps)) / 1e4 },
    sizes: [0.25, 0.5, 1, 2, 4].map((f) => at(p.bands!, size * f, mx)),
    curve: curve(p.bands, size, 20, mx),
  };
}

/** Answers kept for this tab, so going back to a size or token costs no plan. */
const kept = new Map<string, Plan>();
const keyOf = (mint: string, side: Side, size: number) => `${mint}|${side}|${size}`;

export async function estimate(mint: string, side: Side, size: number, signal?: AbortSignal): Promise<Plan> {
  const k = keyOf(mint, side, size);
  const hit = kept.get(k);
  if (hit) return hit;
  const p = await api.post<Plan>('/api/plan/estimate', { mint, side, size_sol: size }, { signal });
  kept.set(k, p);
  return p;
}

/** A plan of the same token and side at any size: its model reads every other size. */
export function anyKept(mint: string, side: Side, beyond = false): Plan | null {
  for (const [k, p] of kept) if (k.startsWith(`${mint}|${side}|`) && (!beyond || p.beyond_words)) return p;
  return null;
}

/** why "busy": Tare as a whole has used the day's price lookups; else this person's own limit. */
export type PlanError = { words: string; code: string | null; status: number; retryAt: number | null; why?: string | null };
export function planError(e: unknown): PlanError {
  if (e instanceof ApiError) return { words: e.message, code: e.code, status: e.status, retryAt: e.retryAfter ? Date.now() + e.retryAfter * 1000 : null, why: e.why };
  return { words: 'Tare did not answer. Check your connection, then try again.', code: null, status: 0, retryAt: null };
}

/** A token address as Solana writes them: base58, 32 to 44 characters. */
export const looksLikeMint = (s: string) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(s.trim());

/** Sizes the weight steps through with the keys, in SOL. */
export const STEPS = [0.05, 0.1, 0.25, 0.5, 0.75, 1, 1.5, 2, 2.5, 3, 4, 5, 6, 6.5, 8, 10, 12, 16, 20, 24, 32, 48, 64, 100, 150, 250, 500, 1000];

/** A size as a person writes it: 0.25, 1.5, 5, 6.5. */
export function sizeWords(v: number): string {
  const d = v < 1 ? 2 : Math.abs(v - Math.round(v)) < 1e-9 ? 0 : Math.abs(v * 10 - Math.round(v * 10)) < 1e-9 ? 1 : 2;
  return v.toLocaleString('en-US', { minimumFractionDigits: 0, maximumFractionDigits: d });
}

/** Decimals for a SOL cost: enough to show two significant figures of a small cost. */
export const solD = (v: number) => (Math.abs(v) >= 1 ? 2 : Math.abs(v) >= 0.1 ? 3 : Math.abs(v) >= 0.01 ? 3 : 4);

/** The API sends some token symbols HTML-escaped ("A&amp;B"); show them as written. */
export function unescape(s: string | null | undefined): string {
  if (!s) return '';
  return s.replace(/&(amp|lt|gt|quot|#39);/g, (_, k: string) => ({ amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'" })[k] ?? _);
}
