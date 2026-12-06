/**
 * Screen helpers for figures that lib/format does not have. Precision by size itself (sol, pct, solD, partWords,
 * partsAt, pctRange) is in lib/format; import it from there.
 */
import { spanDates, windowWords } from '../lib/format';

/** The dates in view for a kicker, as covered: "2 Sep to 3 Dec". */
export function periodRange(_period: string, from: string | null, to: string | null): string {
  if (!from || !to) return windowWords(from, to);
  return spanDates(from, to);
}
