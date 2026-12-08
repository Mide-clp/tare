/**
 * Older history in a read for a longer period: when the rest comes, in plain words.
 * It gives minutes while Tare reads and checks now. It gives a day when the report stopped for today.
 */
import type { Wallet } from './api';
import { etaSeconds } from './eta';
import { dayMonthLong } from './format';

const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
/** The approximate number of trades that one daily share checks for one wallet. */
const PER_DAY = 500;

/** The report stopped for today and continues by itself on later days. */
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
