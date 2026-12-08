/**
 * The period that all wallet pages follow: 7 days, 1 month, 3 months, 6 months or 1 year.
 * It ends at the last read of the report. The address carries it (period=7d|1m|3m|6m|1y). The default is 1 month.
 * A page shows the dates covered. If the stored history starts after the period start, the dates start there.
 */
import type { Wallet } from './api';
import { dayMonth, spanDates } from './format';

export type Period = '7d' | '1m' | '3m' | '6m' | '1y';
export const PERIODS: { id: Period; label: string; days: number; last: string }[] = [
  { id: '7d', label: '7 days', days: 7, last: 'in the last 7 days' },
  { id: '1m', label: '1 month', days: 30, last: 'in the last month' },
  { id: '3m', label: '3 months', days: 90, last: 'in the last 3 months' },
  { id: '6m', label: '6 months', days: 180, last: 'in the last 6 months' },
  { id: '1y', label: '1 year', days: 365, last: 'in the last year' },
];
const BY = new Map(PERIODS.map((p) => [p.id, p]));
export const DEFAULT_PERIOD: Period = '1m';

/** A period id from the address or the account. The legacy values day, week and month also open. */
export function periodOf(v: string | null | undefined): Period | null {
  if (v && BY.has(v as Period)) return v as Period;
  return v === 'day' || v === 'week' ? '7d' : v === 'month' ? '1m' : null;
}
export const periodLabel = (p: Period) => BY.get(p)!.label;
export const periodDays = (p: Period) => BY.get(p)!.days;
/** "in the last 3 months": one phrase for each period, the same on every page. */
export const periodWords = (p: Period) => BY.get(p)!.last;

type W = Pick<Wallet, 'window_from' | 'window_to'> & Partial<Pick<Wallet, 'want_from' | 'extending' | 'read_back_to' | 'swaps_found' | 'swaps_priced' | 'status' | 'txs_read'>>;
/** The first day and last moment of the period. It ends at the last read of the report, or now before a read. */
export function periodSpan(w: W | null, p: Period): { from: Date; to: Date } {
  const to = w?.window_to ? new Date(w.window_to) : new Date();
  return { from: new Date(to.getTime() - periodDays(p) * 864e5), to };
}
/**
 * Tells if the period is only partly read. That is when the stored history starts more than a day after the
 * period start, and older trades are still to come. The read runs or extends, or nobody asked for the longer period yet.
 * The numbers are "so far": { got: 1, of: 3, unit: 'month' } is "1 month of 3 read".
 * Null when the period is fully read, or when the history of the wallet starts later.
 */
export function partRead(w: W | null, p: Period): { from: Date; got: number; of: number; unit: 'day' | 'month' } | null {
  if (!w?.read_back_to) return null;
  const s = periodSpan(w, p), back = new Date(w.read_back_to);
  if (back.getTime() - s.from.getTime() <= 864e5) return null;
  const asked = !!w.want_from && new Date(w.want_from).getTime() - s.from.getTime() <= 864e5;
  if (!reading(w) && !w.extending && asked) return null;
  const span = s.to.getTime() - s.from.getTime(), got = Math.max(0, s.to.getTime() - back.getTime());
  const MONTH = 30.44 * 864e5;
  if (span <= 1.5 * MONTH) return { from: back, got: Math.floor(got / 864e5), of: periodDays(p), unit: 'day' };
  const of = Math.round(span / MONTH);
  return { from: back, got: Math.min(of - 1, Math.floor(got / MONTH)), of, unit: 'month' };
}
/** "1 month of 3 read", "12 days of 30 read". */
export const partWords = (x: { got: number; of: number; unit: 'day' | 'month' }) => `${x.got} ${x.unit}${x.got === 1 ? '' : 's'} of ${x.of} read`;
/** The dates the report covers in the period. They start at the report start when that is later.
 *  While older trades are still read (partRead), they start at the oldest stored transaction. */
export function coveredSpan(w: W | null, p: Period): { from: Date; to: Date } {
  const s = periodSpan(w, p);
  let start = w?.window_from ? new Date(w.window_from) : null;
  const part = partRead(w, p);
  if (part && (!start || part.from > start)) start = part.from;
  return start && start > s.from ? { from: start, to: s.to } : s;
}
const reading = (w: W) => w.status === 'queued' || w.status === 'reading';
/** from= and to= for a request about the period. */
export function periodQuery(w: W | null, p: Period): string {
  if (!w || !w.window_to) return '';
  const s = coveredSpan(w, p);
  // During a read or check, the request changes as trades are found and checked, and as the history goes back.
  // Thus the page asks again and its numbers fill in.
  const live = w.status !== 'ready' || w.extending;
  return `from=${encodeURIComponent(s.from.toISOString())}&to=${encodeURIComponent(s.to.toISOString())}${live ? `&n=${w.swaps_found ?? 0}.${w.swaps_priced ?? 0}` : ''}`;
}
/** The report starts more than a day after the period start. Older history is still to read, or there is none. */
export function shortOf(w: W | null, p: Period): boolean {
  if (!w?.window_from) return false;
  return new Date(w.window_from).getTime() - periodSpan(w, p).from.getTime() > 864e5;
}
/** "1 Jun to 30 Nov": the dates of the period, for the picker. */
export const periodDates = (w: W | null, p: Period) => { const s = periodSpan(w, p); return spanDates(s.from.toISOString(), s.to.toISOString()); };

/** The first read of a report still runs and found no trade yet, so there is no period to pick from. */
export const firstRead = (w: Pick<Wallet, 'status' | 'extending' | 'swaps_found'> | null) => !!w && w.status !== 'ready' && !w.extending && (w.swaps_found ?? 0) === 0;
