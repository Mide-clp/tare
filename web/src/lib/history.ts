/**
 * Older history being read for a longer period: when the rest follows, in the reader's words. Minutes while Tare is
 * reading and checking now; a day when the report has stopped for today and goes on by itself.
 */
import type { Wallet } from './api';
import { etaSeconds } from './eta';
import { dayMonthLong } from './format';

const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
/** About how many trades one day's share checks for one wallet. */
const PER_DAY = 500;

/** The report stopped for today and goes on by itself on later days. */
export const overDays = (w: Wallet) => w.status === 'ready' && !!w.resume_at && (w.swaps_waiting ?? 0) > 0;

/** "The rest follows in about 5 minutes." or "The rest follows on about Thursday 3 December." */
export function restWords(w: Wallet, now = new Date()): string {
  if (overDays(w)) {
    const first = new Date(w.resume_at!);
    const more = Math.max(0, Math.ceil((w.swaps_waiting ?? 0) / PER_DAY) - 1);
    const d = new Date(Math.max(first.getTime(), now.getTime()) + more * 864e5);
    return `The rest follows on about ${DAYS[d.getDay()]} ${dayMonthLong(new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate())).toISOString())}.`;
  }
  const s = etaSeconds(w);
  if (s == null) return 'The rest follows soon.';
  const m = Math.max(1, Math.round(s / 60));
  return m >= 90 ? `The rest follows in about ${Math.round(m / 60)} hours.` : `The rest follows in about ${m === 1 ? 'a minute' : `${m} minutes`}.`;
}
