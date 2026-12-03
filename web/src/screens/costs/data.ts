/**
 * What it cost (#/costs): the API shapes this screen reads and the small helpers it shares between its parts.
 * Shapes follow core/internal/api/costs.go and detail.go. Every figure on the screen comes from these responses.
 */
import { api, seg, type Wallet } from '../../lib/api';
import { num, short } from '../../lib/format';

export type Grade = 'A' | 'B' | 'C';

export type Totals = {
  swaps: number; priced: number; left_out: number; pending: number;
  cost_sol: number; cost_usd: number; cost_bps: number | null; median_bps: number | null; volume_sol: number;
  impact_sol: number; impact_bps: number | null; timing_sol: number; timing_bps: number | null;
  fees_sol: number; fees_bps: number | null;
  impact_timing_joined_sol: number; impact_timing_joined_bps: number | null;
};
export type SizeBand = { band: string; lo: number; hi: number | null; n: number; median_bps: number | null; cost_sol: number };
export type Group = { key: string; n: number; priced: number; volume_sol: number; cost_sol: number; cost_bps: number | null; median_bps: number | null };
export type Costs = {
  wallet: Wallet;
  range: { from: string; to: string };
  priced_back_to: string | null;
  totals: Totals;
  left_out_by_reason: { reason: string; words: string; count: number }[];
  grades: { A: number; B: number; C: number; none: number };
  by_size: SizeBand[];
  scatter: { signature: string; size_sol: number; cost_bps: number; grade: Grade | null }[];
  groups: Group[] | null;
};

export type Swap = {
  id: number; signature: string; at: string; slot: number; mint: string; symbol: string | null; side: 'buy' | 'sell';
  size_sol: number | null; size_usd: number | null; token_amount: number; quote: string; price_unit: string;
  venue: string | null; router: string | null; route_label: string | null;
  swap_price: number | null; fair_price: number | null;
  cost_bps: number | null; cost_bps_lo: number | null; cost_bps_hi: number | null; cost_sol: number | null; cost_usd: number | null;
  impact_bps: number | null; timing_bps: number | null; fees_bps: number | null; impact_timing_joined: boolean;
  grade: Grade | 'none' | null; status: 'priced' | 'left_out' | 'pending' | string;
  left_out_reason: string | null; left_out_words: string | null; estimated_bps: number | null;
};

export type TradePoint = { trade_id: string; at: string; block_number: number; side: string; size_sol: number | null; price: number; cost_bps?: number; tx_hash_short: string };
export type SwapDetail = {
  swap: Swap;
  pool: { address: string; name: string | null; dex: string | null; reserve_usd: number | null; source: string | null; multi_pool: boolean } | null;
  grade_line: string; grade_reason: string; method: string | null;
  arrival: { trade_id: string; at: string; price: number; gap_s: number | null; block_number: number } | null;
  split: { impact_bps: number | null; timing_bps: number | null; fees_bps: number | null; total_bps: number | null; impact_sol: number; timing_sol: number; fees_sol: number; total_sol: number; joined: boolean } | null;
  fees: { kind: 'network' | 'priority' | 'tip' | 'front_end' | string; lamports: number; sol: number; bps: number | null }[];
  pool_fee_note: string;
  comparables: TradePoint[]; median_bps: number | null; mad_bps: number | null;
  series: TradePoint[]; band: { lo: number; hi: number } | null;
  other_pools: { address: string; name: string | null; dex: string | null; cost_bps: number; trades_in_minute: number }[];
  other_pools_note: string;
  snapshots: { hash: string; url: string; fetched_at: string; source: string }[];
  explorer: { tx: string; token: string; pool?: string };
};

export type Tab = 'all' | 'token' | 'venue' | 'hour';
export type Period = 'day' | 'week' | 'month';

/** The query for the period switch: the month is the wallet's whole read window; a week or a day ends where it ends. */
export function rangeQuery(w: Wallet | null, period: Period): string {
  if (!w || period === 'month' || !w.window_to) return '';
  const to = new Date(w.window_to);
  const from = new Date(to.getTime() - (period === 'week' ? 7 : 1) * 86400e3);
  return `from=${encodeURIComponent(from.toISOString())}&to=${encodeURIComponent(to.toISOString())}`;
}
export const periodWords = (p: Period) => (p === 'day' ? 'in the last day' : p === 'week' ? 'in the last week' : 'this month');
export const periodKicker = (p: Period) => (p === 'day' ? 'Last day' : p === 'week' ? 'Last week' : 'This month');

const q = (...parts: string[]) => { const s = parts.filter(Boolean).join('&'); return s ? `?${s}` : ''; };

export const getCosts = (id: string, group: Tab, range: string, signal?: AbortSignal) =>
  api.get<Costs>(`/api/wallets/${seg(id)}/costs${q(group === 'all' ? '' : `group=${group}`, range)}`, { signal });

/** Every swap in the range, newest first, read in pages of 500. */
export async function getAllSwaps(id: string, range: string, signal?: AbortSignal): Promise<{ rows: Swap[]; total: number }> {
  const rows: Swap[] = [];
  let total = 0;
  for (let page = 0; page < 20; page++) {
    const r = await api.get<{ rows: Swap[]; total: number }>(`/api/wallets/${seg(id)}/swaps${q('sort=time', 'dir=desc', 'limit=500', `offset=${page * 500}`, range)}`, { signal });
    rows.push(...r.rows);
    total = r.total;
    if (rows.length >= total || !r.rows.length) break;
  }
  return { rows, total };
}

export const getSwap = (id: string, sig: string, signal?: AbortSignal) =>
  api.get<SwapDetail>(`/api/wallets/${seg(id)}/swaps/${seg(sig)}`, { signal });

export const csvHref = (id: string, range: string) => `/api/wallets/${seg(id)}/costs.csv${q(range)}`;

// ---- words -------------------------------------------------------------------------------------------------------

export const SURE: Record<Grade, { word: string; tone: 'ok' | 'muted' | 'warning'; icon: 'check' | 'minus' | 'triangle-alert'; why: string }> = {
  A: { word: 'Very sure', tone: 'ok', icon: 'check', why: 'A trade in the same pool seconds before yours, and trades of your size to compare' },
  B: { word: 'Fairly sure', tone: 'muted', icon: 'minus', why: 'A trade in the same pool within a minute' },
  C: { word: 'Rough', tone: 'warning', icon: 'triangle-alert', why: 'Only a rough price for that moment was known' },
};
export const isGrade = (g: unknown): g is Grade => g === 'A' || g === 'B' || g === 'C';

export const PART_WORDS = {
  impact: 'Your size moved the price',
  joined: 'Size and waiting, not told apart',
  timing: 'Price moved while waiting',
  fees: 'Fees and tips',
} as const;

export const FEE_WORDS: Record<string, string> = { network: 'Network fee', priority: 'Priority fee', tip: 'Tip to the block maker', front_end: 'App fee' };

/** A token's name for a label; a missing or blank symbol falls back to the short mint. */
export function symbolOf(x: { symbol: string | null; mint: string }): string {
  const s = x.symbol?.replace(/[\sㅤᅟᅠ​]/g, '');
  return s ? unescape(x.symbol!.trim()) : short(x.mint);
}
/** Token names sometimes arrive HTML-escaped from the source ("A&amp;B"); show them as written. */
const ENT: Record<string, string> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'" };
export const unescape = (v: string) => v.replace(/&(amp|lt|gt|quot|#39);/g, (m) => ENT[m]);
export const sideWord = (x: { side: string }) => (x.side === 'buy' ? 'Buy' : 'Sell');
export const venueOf = (x: Swap) => x.venue || 'Unknown venue';
export const hourOf = (x: Swap) => `${String(new Date(x.at).getUTCHours()).padStart(2, '0')}:00`;
export const exchangeOf = (x: Swap) => x.route_label || x.venue || 'Unknown venue';

const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
/** "30 Nov 13:17", in UTC. */
export function when(iso: string): string {
  const d = new Date(iso);
  return `${d.getUTCDate()} ${MON[d.getUTCMonth()]} ${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')}`;
}
export const dayMon = (iso: string) => { const d = new Date(iso); return `${d.getUTCDate()} ${MON[d.getUTCMonth()]}`; };

/** Decimals that keep at least two significant figures of a small SOL amount (up to 6). */
export function dFor(v: number | null | undefined, base = 2): number {
  if (v == null || v === 0) return base;
  const a = Math.abs(v);
  let d = base;
  while (d < 6 && a < 10 ** (1 - d)) d++;
  return d;
}

/** A price with enough digits to read: 0.00000009746 or 1.52. */
export function price(v: number | null | undefined): string {
  if (v == null) return '';
  const a = Math.abs(v);
  if (a >= 1) return num(v, 4);
  const lead = Math.floor(-Math.log10(a));
  return num(v, Math.min(14, lead + 4));
}

/** Share of the cost from size alone, as words for the lede. */
export function shareWords(share: number): string {
  return share > 0.55 ? 'More than half' : share > 0.45 ? 'Nearly half' : share > 0.3 ? 'About a third' : 'A small part';
}

/**
 * What the trade would have returned at the fair price, and what it did return, in the unit the trade was paid out
 * in. Worked from the swap's own token amount and prices (the API does not send it yet). null when unknown.
 */
export function weigh(x: Swap): { gross: number; net: number; unit: string } | null {
  if (x.swap_price == null || x.fair_price == null || !x.fair_price || !x.token_amount) return null;
  if (x.side === 'sell') return { gross: x.token_amount * x.fair_price, net: x.token_amount * x.swap_price, unit: x.price_unit };
  return { gross: (x.token_amount * x.swap_price) / x.fair_price, net: x.token_amount, unit: symbolOf(x) };
}

/** Decimals for an amount that may be a token count in the millions or a few SOL: none from 1000 up. */
export const amountD = (v: number | null | undefined) => (v == null ? 2 : Math.abs(v) >= 1000 ? 0 : Math.abs(v) >= 1 ? 4 : dFor(v, 4));
