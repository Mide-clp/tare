/**
 * What it cost (#/costs): the API shapes this screen reads and the small helpers it shares between its parts.
 * Shapes follow core/internal/api/costs.go and detail.go. Every figure on the screen comes from these responses.
 */
import { api, seg, withShare, type CostGroup, type CostTotals, type Costs, type Exact, type Grade, type Swap, type SwapDetail, type Wallet } from '../../lib/api';
import { num, short } from '../../lib/format';
import type { HelpKey } from '../../lib/copy/help';

export type { Exact, Grade, SizeBand, Costs, Swap, SwapDetail, TradePoint } from '../../lib/api';
export type Totals = CostTotals;
export type Group = CostGroup;

export type Tab = 'all' | 'token' | 'venue' | 'hour';
export type { Period } from '../../lib/period';
export { periodQuery as rangeQuery, periodWords } from '../../lib/period';

const q = (...parts: string[]) => { const s = parts.filter(Boolean).join('&'); return s ? `?${s}` : ''; };

export const getCosts = (id: string, group: Tab, range: string, signal?: AbortSignal) =>
  api.get<Costs>(`/api/wallets/${seg(id)}/costs${q(group === 'all' ? '' : group === 'hour' ? `group=hour&tz=${-new Date().getTimezoneOffset()}` : `group=${group}`, range)}`, { signal });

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

export const csvHref = (id: string, range: string) => withShare(`/api/wallets/${seg(id)}/costs.csv${q(range)}`);

// ---- words -------------------------------------------------------------------------------------------------------

export const SURE: Record<Grade, { word: string; tone: 'ok' | 'muted' | 'warning'; icon: 'check' | 'minus' | 'triangle-alert'; why: string }> = {
  A: { word: 'Very sure', tone: 'ok', icon: 'check', why: 'A trade in the same pool seconds before yours, and trades of your size to compare' },
  B: { word: 'Fairly sure', tone: 'muted', icon: 'minus', why: 'A trade in the same pool within a minute' },
  C: { word: 'Rough', tone: 'warning', icon: 'triangle-alert', why: 'Few people traded then, so Tare used the average price for that minute' },
};
/** How exact a trade's market price is in time. Hour and day prices make the slippage a guide, said as "about". */
export const EXACT: Record<Exact, { word: string; tone: 'ok' | 'muted' | 'warning'; icon: 'check' | 'minus' | 'triangle-alert'; why: string }> = {
  second: { word: 'To the second', tone: 'ok', icon: 'check', why: 'Exact to the second: the market price is another trade in the same pool, seconds before yours.' },
  minute: { word: 'To the minute', tone: 'muted', icon: 'minus', why: "Exact to the minute: the market price is the pool's average price in the minute of your trade." },
  hour: { word: 'To the hour', tone: 'warning', icon: 'triangle-alert', why: "Exact to the hour: this trade is older than minute prices go, so the market price is the pool's range in that hour. The slippage is a guide." },
  day: { word: 'To the day', tone: 'warning', icon: 'triangle-alert', why: "Exact to the day: this trade is older than hourly prices go, so the market price is the pool's range on that day. The slippage is a guide." },
};
export const EXACTS = ['second', 'minute', 'hour', 'day'] as const;
/** A checked trade's exactness; a trade stored before exactness was kept reads from how it was compared. */
export const exactOf = (x: { price_exact?: Exact | null; grade?: string | null; status?: string }): Exact | null =>
  x.status !== undefined && x.status !== 'priced' ? null : x.price_exact ?? (x.grade === 'A' || x.grade === 'B' ? 'second' : x.grade === 'C' ? 'minute' : null);
/** True when the slippage is a guide: the market price is an hourly or daily range. */
export const isAbout = (x: { price_exact?: Exact | null }) => x.price_exact === 'hour' || x.price_exact === 'day';
/** "61 to the second, 771 to the minute, 118 to the hour": the counts that are not zero. */
export function exactWords(e: Partial<Record<Exact, number>> | undefined): string {
  return EXACTS.filter((k) => (e?.[k] ?? 0) > 0).map((k) => `${(e![k] as number).toLocaleString('en-GB')} ${EXACT[k].word.toLowerCase()}`).join(', ');
}
export const isGrade = (g: unknown): g is Grade => g === 'A' || g === 'B' || g === 'C';

/** The cost parts in the term list's words, in the order they are listed and drawn. */
export const PART_WORDS = {
  impact: 'Price impact',
  timing: 'Delay',
  joined: "Not sure which",
  fees: 'Fees and tips',
} as const;
export const PART_ORDER = ['impact', 'timing', 'joined', 'fees'] as const;
/**
 * The help sentence for each part, until lib/copy/help.ts has the new labels: the old label's key (fees: the draft
 * that does not claim the pool's fee is in it).
 */
export const PART_HELP: Record<keyof typeof PART_WORDS, HelpKey> = {
  impact: 'Price impact', timing: 'Delay', joined: "Not sure which", fees: 'Fees and tips',
};

export const FEE_WORDS: Record<string, string> = { bot: 'Trading app fee', tip: 'Tip', network: 'Network fee', priority: 'Priority fee', front_end: 'Trading app fee' };
/** The full cost's fee lines in the term list's words, in their order under Fees and tips. */
export const LINE_WORDS: Record<string, string> = { bot: 'Trading app fees', tips: 'Tips', network: 'Network fees', failed: 'Failed transactions' };
export const FEE_LINES = ['bot', 'tips', 'network', 'failed'] as const;
export const PRICE_SOURCE = "Compared with other people's trades in the same pool at the same moment.";

/** Why trades could not be priced, as a sentence; the API's own words when Tare has none for the reason. */
export function leftOutWords(r: { reason: string; words: string; count: number }): string {
  const n = r.count === 1 ? '1 trade' : `${num(r.count)} trades`;
  const why = r.reason === 'token_to_token'
    ? `${r.count === 1 ? 'It' : 'They'} swapped one token straight for another, so there was no SOL price to compare.`
    : `${r.words.charAt(0).toUpperCase()}${r.words.slice(1)}.`;
  return `${n} could not be checked. ${why}`;
}

/** A token's name for a label; a missing or blank symbol falls back to the short mint. */
export function symbolOf(x: { symbol: string | null; mint: string }): string {
  const s = x.symbol?.replace(/[\sㅤᅟᅠ​]/g, '');
  return s ? unescape(x.symbol!.trim()) : short(x.mint);
}
/** Token names sometimes arrive HTML-escaped from the source ("A&amp;B"); show them as written. */
const ENT: Record<string, string> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'" };
export const unescape = (v: string) => v.replace(/&(amp|lt|gt|quot|#39);/g, (m) => ENT[m]);
export const sideWord = (x: { side: string }) => (x.side === 'buy' ? 'Buy' : 'Sell');
/** The By exchange group key, as the API names it (its key for no exchange is "Unknown venue"; groupLabel words it). */
export const venueOf = (x: Swap) => x.venue || 'Unknown venue';
/** the hour a trade landed, in the reader's own time zone, as the API's hour groups key it */
export const hourOf = (x: Swap) => `${String(new Date(x.at).getHours()).padStart(2, '0')}:00`;
export const exchangeOf = (x: Swap) => x.route_label || x.venue || 'Exchange not known';
/** The trading app a trade paid a fee to, or "Direct or unknown". */
export const DIRECT = 'Direct or unknown';
export const DIRECT_HOVER = 'Tare found no fee to a trading app it knows. The trade went straight to the pool, or through an app Tare does not recognise.';
export const appOf = (x: Swap) => x.app || DIRECT;

const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
/** "30 Nov 13:17", in the reader's own time zone. */
export function when(iso: string): string {
  const d = new Date(iso);
  return `${d.getDate()} ${MON[d.getMonth()]} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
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
  return share > 0.85 ? 'Nearly all' : share > 0.7 ? 'About three quarters' : share > 0.58 ? 'About two thirds' : share > 0.47 ? 'About half'
    : share > 0.4 ? 'Almost half' : share > 0.28 ? 'About a third' : share > 0.2 ? 'About a quarter' : 'A small part';
}

/**
 * What the trade would have returned at the market price, and what it did return, in the unit the trade was paid out
 * in. Worked from the swap's own token amount and prices (the API does not send it yet). null when unknown.
 */
export function weigh(x: Swap): { gross: number; net: number; unit: string } | null {
  if (x.swap_price == null || x.fair_price == null || !x.fair_price || !x.token_amount) return null;
  if (x.side === 'sell') return { gross: x.token_amount * x.fair_price, net: x.token_amount * x.swap_price, unit: x.price_unit };
  return { gross: (x.token_amount * x.swap_price) / x.fair_price, net: x.token_amount, unit: symbolOf(x) };
}

/** Decimals for an amount that may be a token count in the millions or a few SOL: none from 1000 up. */
