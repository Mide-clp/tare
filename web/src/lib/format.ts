/**
 * The words and figures every screen shares: percent of the trade instead of bps, how sure as
 * words, a real minus sign, tabular figures. Keep every user-facing number going through these.
 *
 * Precision by size: a small number never looks more exact
 * than a large one beside it, and the same figure has the same decimals everywhere.
 *   SOL      sol(x): no decimals from 1,000; 2 from 1; 3 under 1; "under 0.001 SOL" below that
 *   dollars  usd(x): "$1.2 million" from a million; whole dollars from 100; cents under 100
 *   percent  pct(bps): 1 decimal from 1%, 2 under 1%, "under 0.01%"; pct(bps, true) in a sentence, whole from 10%
 *   parts    partsAt(values): parts of a total at the total's decimals, rounded so they add up as printed; a part
 *            too small to show reads "under 0.01"
 * Pass explicit decimals (sol(x, 4), pct(bps, 2)) only for chart ticks, or where a line-by-line breakdown the user
 * opened shows an exact tiny figure.
 */
export const MINUS = '−';
export const THIN = ' ';

/** A number with fixed decimals and a real minus; '' for null. */
export function num(x: number | null | undefined, d = 0): string {
  if (x == null || Number.isNaN(x)) return '';
  const a = Math.abs(x).toLocaleString('en-US', { minimumFractionDigits: d, maximumFractionDigits: d });
  return (x < 0 && Number(a.replace(/,/g, '')) !== 0 ? MINUS : '') + a;
}
export const signed = (x: number | null | undefined, d = 0) => (x == null ? '' : (x < 0 ? MINUS : '+') + num(Math.abs(x), d));

/**
 * bps from the API to percent of the trade. With no second argument, precision by size: 1 decimal from 1%, 2 under
 * 1%, "under 0.01%" for a trace, "0%" for none. pct(bps, true) is the form for a sentence (whole from 10%).
 * pct(bps, d) prints d decimals (chart ticks).
 */
export function pct(bps: number | null | undefined, d?: number | boolean): string {
  if (bps == null || Number.isNaN(bps)) return '';
  const p = bps / 100;
  if (typeof d === 'number') return `${num(p, d)}%`;
  const a = Math.abs(p);
  if (a === 0) return '0%';
  if (a < 0.01) return 'under 0.01%';
  const dd = a >= 10 ? (d ? 0 : 1) : a >= 1 ? 1 : 2;
  return `${num(p, dd)}%`;
}
/** A likely range of a cost, never with a negative low end: "0% to 1.5%", or with upTo "up to 1.5%" from zero. */
export function pctRange(loBps: number, hiBps: number, upTo = false): string {
  const lo = Math.max(0, loBps), hi = Math.max(0, hiBps);
  // "under 0.01%" already says how high it can be: never "up to under 0.01%"
  if (pct(hi).startsWith('under')) return pct(hi);
  return upTo && lo === 0 ? `up to ${pct(hi)}` : `${pct(lo)} to ${pct(hi)}`;
}

/** Decimals for an amount of SOL by its size: none from 1,000, 2 from 1, 3 below. */
export const solD = (x: number | null | undefined): number => {
  const a = Math.abs(x ?? 0);
  return a >= 1000 ? 0 : a >= 1 ? 2 : 3;
};
/** SOL with its unit (thin space), precision by size, "under 0.001 SOL" for a trace; sol(x, d) for exact decimals. */
export function sol(x: number | null | undefined, d?: number): string {
  if (x == null || Number.isNaN(x)) return '';
  if (d == null && x === 0) return `0${THIN}SOL`;
  if (d == null && Math.abs(x) < 0.001) return `under 0.001${THIN}SOL`;
  return `${num(x, d ?? solD(x))}${THIN}SOL`;
}
/** A figure at given decimals; one too small to show at them reads "under 0.01" (for 2). */
export function partWords(x: number | null | undefined, d: number): string {
  if (x == null || Number.isNaN(x)) return '';
  if (x !== 0 && Math.abs(x) < 10 ** -d / 2) return `under ${num(10 ** -d, d)}`;
  return num(x, d);
}
/** One count of decimals for a list of SOL figures, from its largest. */
export const listD = (xs: (number | null | undefined)[]): number => solD(Math.max(0, ...xs.map((v) => Math.abs(v ?? 0))));
/** A SOL figure in such a list: at the list's decimals, "under 0.001 SOL" (or under the smallest it can show). */
export function solIn(x: number | null | undefined, d: number): string {
  if (x == null || Number.isNaN(x)) return '';
  if (x === 0) return `0${THIN}SOL`;
  if (Math.abs(x) < 0.001) return `under 0.001${THIN}SOL`;
  return `${partWords(x, d)}${THIN}SOL`;
}
/** Dollars by size: "$1.2 million" from a million, whole dollars from 100, cents under 100; usd(x, d) for exact. */
export function usd(x: number | null | undefined, d?: number): string {
  if (x == null || Number.isNaN(x)) return '';
  const a = Math.abs(x), sign = x < 0 ? MINUS : '';
  if (d == null && a >= 1e6) return `${sign}$${num(a / 1e6, 1)} million`;
  if (d == null && a > 0 && a < 0.005) return 'under $0.01';
  return `${sign}$${num(a, d ?? (a >= 100 ? 0 : 2))}`;
}

/**
 * Parts that add up to a total, as printed: every part at the total's decimals (d, by
 * default the SOL rule for the total), rounded by largest remainder so the printed parts sum to the printed total; a
 * part too small to show reads "under 0.01" and takes no share of the rounding. total defaults to the parts' sum.
 * Returns each part's words (no unit), the total's words and the decimals used.
 *   partsAt([10.861, 4.153, 1.171, 0.00054]) gives d 2, total '16.19', parts '10.86', '4.15', '1.18', 'under 0.01'
 */
export function partsAt(values: (number | null | undefined)[], total?: number | null, d?: number): { d: number; total: string; parts: string[] } {
  const vs = values.map((v) => (v == null || Number.isNaN(v) ? 0 : v));
  const sum = total ?? vs.reduce((a, v) => a + v, 0);
  const dd = d ?? solD(sum);
  const unit = 10 ** dd;
  const T = Math.round(sum * unit);
  const tiny = vs.map((v) => v !== 0 && Math.abs(v) * unit < 0.5);
  const raw = vs.map((v) => v * unit);
  const r = raw.map((v, i) => (tiny[i] ? 0 : Math.trunc(v)));
  let left = T - r.reduce((a, v) => a + v, 0);
  const step = Math.sign(left);
  // Hand the units still owed to the parts whose dropped remainder was largest in that direction.
  const order = raw.map((v, i) => [i, (v - r[i]) * step] as const).filter(([i]) => !tiny[i] && vs[i] !== 0).sort((a, b) => b[1] - a[1]);
  for (let k = 0; left !== 0 && order.length; k = (k + 1) % order.length) { r[order[k][0]] += step; left -= step; }
  return {
    d: dd,
    total: num(T / unit, dd),
    parts: r.map((v, i) => (tiny[i] ? `under ${num(1 / unit, dd)}` : num(v / unit, dd))),
  };
}

export const plural = (n: number, one: string, many = `${one}s`) => `${num(n)} ${n === 1 ? one : many}`;

/** A short address for a label: first 4 and last 4. Render it in .mono. */
export const short = (a: string | null | undefined) => (a ? `${a.slice(0, 4)}…${a.slice(-4)}` : '');
/** A sentence with "your" made about the wallet: "Price impact" to "Price impact". */
export const whose = (s: string) => s.replace(/^Your /, 'Its ').replace(/\byour\b/g, 'its').replace(/^You /, 'It ');
/** A report’s name: its label, the short address, or "Shared report" when a share link hides the
 *  address. */
export const walletName = (w: { label: string | null; address: string }) =>
  w.label || (w.address ? short(w.address) : 'Shared report');

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const MON = MONTHS.map((m) => m.slice(0, 3));
export const monthName = (iso: string) => MONTHS[new Date(iso).getUTCMonth()];
export const dayMonth = (iso: string) => { const d = new Date(iso); return `${d.getUTCDate()} ${MON[d.getUTCMonth()]}`; };
/** "14 October": a day with its month in full. */
/** "6 Nov to 6 Dec"; a span that crosses a new year carries the years: "6 Dec 2025 to 6 Dec 2026". One day reads once. */
export function spanDates(from: string, to: string): string {
  const a = new Date(from), b = new Date(to);
  if (a.getUTCFullYear() !== b.getUTCFullYear()) return `${dayMonth(from)} ${a.getUTCFullYear()} to ${dayMonth(to)} ${b.getUTCFullYear()}`;
  return dayMonth(from) === dayMonth(to) ? dayMonth(from) : `${dayMonth(from)} to ${dayMonth(to)}`;
}
/** Always "X to Y", with the years when the span crosses a new year. */
export function fromTo(from: string, to: string): string {
  const a = new Date(from), b = new Date(to);
  return a.getUTCFullYear() !== b.getUTCFullYear() ? `${dayMonth(from)} ${a.getUTCFullYear()} to ${dayMonth(to)} ${b.getUTCFullYear()}` : `${dayMonth(from)} to ${dayMonth(to)}`;
}
export const dayMonthLong = (iso: string) => { const d = new Date(iso); return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`; };
export const dateLong = (iso: string) => { const d = new Date(iso); return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}`; };

/** A report's window in its own dates (UTC, like every date and time in Tare): "3 Nov to 3 Dec"; "3 Dec" when it
 *  sits in one day (a busy wallet whose latest transactions span a few hours); "November 2026" only when it covers
 *  that month nearly whole. */
export function windowWords(from: string | null, to: string | null): string {
  if (!from || !to) return '';
  const a = new Date(from), b = new Date(to);
  if (dayMonth(from) === dayMonth(to) && b.getTime() - a.getTime() < 2 * 864e5) return dayMonth(from);
  if (a.getUTCFullYear() === b.getUTCFullYear() && a.getUTCMonth() === b.getUTCMonth() && b.getTime() - a.getTime() >= 27 * 864e5) return `${MONTHS[a.getUTCMonth()]} ${a.getUTCFullYear()}`;
  return spanDates(from, to);
}

/** "151 trades in November", "40 trades since 3 Nov" or "477 trades since 7 Dec 2025". */
export function tradesWords(n: number, from: string | null, to: string | null): string {
  const t = plural(n, 'trade');
  if (!from || !to) return t;
  const a = new Date(from), b = new Date(to);
  if (a.getUTCMonth() === b.getUTCMonth() && a.getUTCFullYear() === b.getUTCFullYear()) return `${t} in ${MONTHS[a.getUTCMonth()]}`;
  return `${t} since ${dayMonth(from)}${a.getUTCFullYear() !== b.getUTCFullYear() ? ` ${a.getUTCFullYear()}` : ''}`;
}
