/**
 * The words and figures every screen shares (HANDOFF section 1): percent of the trade instead of bps, how sure as
 * words, a real minus sign, tabular figures. Keep every user-facing number going through these.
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

/** bps from the API to percent of the trade, 2 decimals, for anything a user reads. */
export const pct = (bps: number | null | undefined, d = 2) => (bps == null ? '' : `${num(bps / 100, d)}%`);

/** SOL with its unit (thin space). */
export const sol = (x: number | null | undefined, d = 2) => (x == null ? '' : `${num(x, d)}${THIN}SOL`);
export const usd = (x: number | null | undefined, d = 0) => (x == null ? '' : `${x < 0 ? MINUS : ''}$${num(Math.abs(x), d)}`);

/** The how-sure grade as words: A Very sure, B Fairly sure, C Rough. */
export function sure(grade: string | null | undefined): string {
  return grade === 'A' ? 'Very sure' : grade === 'B' ? 'Fairly sure' : grade === 'C' ? 'Rough' : 'Not counted';
}

export const plural = (n: number, one: string, many = `${one}s`) => `${num(n)} ${n === 1 ? one : many}`;

/** A short address for a label: first 4 and last 4. Render it in .mono. */
export const short = (a: string | null | undefined) => (a ? `${a.slice(0, 4)}…${a.slice(-4)}` : '');

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const MON = MONTHS.map((m) => m.slice(0, 3));
export const monthName = (iso: string) => MONTHS[new Date(iso).getUTCMonth()];
export const dayMonth = (iso: string) => { const d = new Date(iso); return `${d.getUTCDate()} ${MON[d.getUTCMonth()]}`; };
export const dateLong = (iso: string) => { const d = new Date(iso); return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}`; };

/** "November 2026" when a window sits in one month, else "3 Nov to 3 Dec". */
export function windowWords(from: string | null, to: string | null): string {
  if (!from || !to) return '';
  const a = new Date(from), b = new Date(to);
  if (a.getUTCFullYear() === b.getUTCFullYear() && a.getUTCMonth() === b.getUTCMonth()) return `${MONTHS[a.getUTCMonth()]} ${a.getUTCFullYear()}`;
  return `${dayMonth(from)} to ${dayMonth(to)}`;
}

/** "151 trades in November" or "40 trades since 3 Nov". */
export function tradesWords(n: number, from: string | null, to: string | null): string {
  const t = plural(n, 'trade');
  if (!from || !to) return t;
  const a = new Date(from), b = new Date(to);
  return a.getUTCMonth() === b.getUTCMonth() && a.getUTCFullYear() === b.getUTCFullYear() ? `${t} in ${MONTHS[a.getUTCMonth()]}` : `${t} since ${dayMonth(from)}`;
}
