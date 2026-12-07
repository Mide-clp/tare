/**
 * One status for the whole wallet, the same words in the top bar and on the page: "Up to date to 12:41", or, while
 * it is read, "Reading older trades: 3 of 12 months, about 2 minutes left" with how much is read (0 to 1) for a bar.
 * While prices still come it is never "Up to date": "Checking 300 trades: 120 done" or "Pricing 133 buys: 40 done",
 * with a bar, and when the day's limit stopped them, which limit and how many calls.
 * The months are counted from the report's last read back to where the read goes; the time left comes from the
 * server (eta_s), at this wallet's own pace.
 */
import type { Wallet } from './api';
import { dayMonth } from './format';

type W = Pick<Wallet, 'status' | 'window_from' | 'window_to' | 'extending' | 'swaps_found' | 'swaps_priced'> &
  Partial<Pick<Wallet, 'read_to' | 'read_back_to' | 'eta_s' | 'swaps_waiting' | 'resume_at' | 'txs_read' | 'buy_prices' | 'paused_why' | 'paused_calls' | 'calls_cap'>>;

export type ReadState = {
  reading: boolean;
  /** the status line */
  words: string;
  /** a second line: prices still being checked, or when the rest follows */
  more: string | null;
  /** how much of the read is done, 0 to 1; null when not reading */
  frac: number | null;
};

const MONTH = 30.44 * 864e5;

/** "12:41" today, "6 Dec 12:41" before. */
export function upTo(at: string | null | undefined, now = new Date()): string {
  const d = at ? new Date(at) : now;
  const hm = d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
  return d.toDateString() === now.toDateString() ? hm : `${dayMonth(d.toISOString())} ${hm}`;
}

const n = (v: number) => v.toLocaleString('en-GB');

/**
 * Why the prices stopped for today, with the calls: "Stopped for today: this wallet used its 1,000 price calls. It
 * goes on at 01:01." Only a report the day's limit really stopped has resume_at.
 */
export function pausedWords(w: W, now = new Date()): string {
  const at = `It goes on at ${upTo(w.resume_at, now)}.`;
  if (w.paused_why === 'retry') return `Prices did not come just now. Tare tries again at ${upTo(w.resume_at, now)}.`;
  const calls = w.paused_calls ?? w.calls_cap ?? null;
  if (w.paused_why === 'day') {
    return `Stopped for today: Tare used its price calls for every wallet${calls ? `, ${n(calls)} of them for this one` : ''}. ${at}`;
  }
  return `Stopped for today: this wallet used its ${calls ? `${n(calls)} ` : ''}price calls. ${at}`;
}

/** "about 2 minutes left", "under a minute left", "about 3 hours left". */
export function leftWords(s: number | null | undefined): string | null {
  if (s == null) return null;
  if (s < 50) return 'under a minute left';
  const m = Math.round(s / 60);
  if (m < 90) return `about ${m <= 1 ? 'a minute' : `${m} minutes`} left`;
  const h = Math.round(m / 60);
  return `about ${h} hours left`;
}

export function readState(w: W | null, now = new Date()): ReadState | null {
  if (!w || w.status === 'error') return null;
  const reading = w.status === 'queued' || w.status === 'reading';
  if (!reading) {
    // prices still coming: what is being priced and how far it has come, never "Up to date"
    const trades = w.swaps_waiting ?? 0;
    const bp = w.buy_prices;
    const buys = bp ? Math.max(0, bp.total - bp.done) : 0;
    if (trades > 0 || buys > 0) {
      const paused = !!w.resume_at;
      let words: string, frac: number;
      if (trades > 0) {
        const all = w.swaps_priced + trades;
        words = `Checking ${n(all)} trades: ${n(w.swaps_priced)} done`;
        frac = w.swaps_priced / all;
      } else {
        words = `Pricing ${n(bp!.total)} buys: ${n(bp!.done)} done`;
        frac = bp!.done / Math.max(1, bp!.total);
      }
      let more: string | null = null;
      if (paused) more = pausedWords(w, now);
      else if (trades > 0 && buys > 0) more = `Then the prices after ${n(buys)} buys.`;
      return { reading: !paused, words, more, frac };
    }
    return { reading: false, words: `Up to date to ${upTo(w.window_to, now)}`, more: null, frac: null };
  }
  const to = w.window_to ? new Date(w.window_to).getTime() : now.getTime();
  const target = w.read_to ? new Date(w.read_to).getTime() : w.window_from ? new Date(w.window_from).getTime() : to - MONTH;
  const back = Math.max(target, Math.min(to, w.read_back_to ? new Date(w.read_back_to).getTime() : to));
  const span = Math.max(1, to - target);
  const frac = Math.max(0, Math.min(1, (to - back) / span));
  const first = !w.extending && !(w.txs_read ?? 0);
  const what = w.extending ? 'Reading older trades' : 'Reading this wallet';
  let part: string;
  if (span <= 1.5 * MONTH) {
    const days = Math.max(1, Math.round(span / 864e5));
    part = `${Math.min(days, Math.floor((to - back) / 864e5))} of ${days} days`;
  } else {
    const months = Math.max(1, Math.round(span / MONTH));
    part = `${Math.min(months, Math.floor((to - back) / MONTH))} of ${months} months`;
  }
  const left = leftWords(w.eta_s);
  const words = first && !w.read_back_to ? `${what}: starting` : `${what}: ${part}${left ? `, ${left}` : ''}`;
  return { reading: true, words, more: null, frac };
}
