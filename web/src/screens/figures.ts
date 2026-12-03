/**
 * Screen helpers for figures that lib/format does not have. Precision by size itself (sol, pct, solD, partWords,
 * partsAt, pctRange) is in lib/format; import it from there.
 */
import { dayMonth, windowWords } from '../lib/format';

/** The period in view for a kicker: the month's window as words; a day or a week as its dates ("2 Dec to 3 Dec"). */
export function periodRange(period: 'day' | 'week' | 'month', from: string | null, to: string | null): string {
  if (period === 'month' || !from || !to) return windowWords(from, to);
  const a = dayMonth(from), b = dayMonth(to);
  return a === b ? a : `${a} to ${b}`;
}
