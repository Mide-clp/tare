/**
 * Precision by size, the product voice's one rule for figures (PRODUCT-VOICE section 3), for the screens that show
 * costs: a small number never looks more exact than a large one beside it, and the same figure has the same
 * decimals on the card and in the panel. Kept here until lib/format takes it.
 */
import { MINUS, THIN, dayMonth, num, windowWords } from '../lib/format';

/** Decimals for an amount of SOL: none from 1,000, 2 from 1, else 3. */
export const solD = (v: number | null | undefined): number => {
  const a = Math.abs(v ?? 0);
  return a >= 1000 ? 0 : a >= 1 ? 2 : 3;
};

/** A part of a total, at the total's decimals; a part too small to show at them reads "under 0.01". */
export function partWords(v: number, d: number): string {
  if (v !== 0 && Math.abs(v) < 10 ** -d) return `under ${num(10 ** -d, d)}`;
  return num(v, d);
}

/** SOL with its unit at the size rule; under 0.001 in words. */
export function solWords(v: number | null | undefined, d = solD(v)): string {
  if (v == null || Number.isNaN(v)) return '';
  if (v !== 0 && Math.abs(v) < 0.001 && d >= 3) return `under 0.001${THIN}SOL`;
  return `${partWords(v, d)}${THIN}SOL`;
}

/**
 * Percent from bps at the size rule: 1 decimal from 1%, 2 below it, "under 0.01%" for a trace. In a sentence a
 * figure of 10% and over is whole (`sentence`).
 */
export function pct(bps: number | null | undefined, sentence = false): string {
  if (bps == null || Number.isNaN(bps)) return '';
  const p = bps / 100, a = Math.abs(p);
  if (a === 0) return '0%';
  if (a < 0.01) return `under 0.01%`;
  const d = a >= 10 ? (sentence ? 0 : 1) : a >= 1 ? 1 : 2;
  return `${p < 0 ? MINUS : ''}${num(a, d)}%`;
}

/** A likely range of a cost, never with a negative low end: "0% to 1.5%" (a trade can land better than fair). */
export const pctRange = (lo: number, hi: number): string => `${pct(Math.max(0, lo))} to ${pct(Math.max(0, hi))}`;

/** The period in view for a kicker: the month's window as words; a day or a week as its dates ("2 Dec to 3 Dec"). */
export function periodRange(period: 'day' | 'week' | 'month', from: string | null, to: string | null): string {
  if (period === 'month' || !from || !to) return windowWords(from, to);
  const a = dayMonth(from), b = dayMonth(to);
  return a === b ? a : `${a} to ${b}`;
}
