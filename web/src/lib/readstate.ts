/**
 * One status for the whole wallet, the same words in the top bar and on the page: "Up to date to 12:41", or, while
 * it is read, "Reading older trades: 3 of 12 months, about 2 minutes left" with how much is read (0 to 1) for a bar.
 * The months are counted from the report's last read back to where the read goes; the time left comes from the
 * server (eta_s), at this wallet's own pace.
 */
import type { Wallet } from './api';
import { dayMonth } from './format';
import { restWords } from './history';

type W = Pick<Wallet, 'status' | 'window_from' | 'window_to' | 'extending' | 'swaps_found' | 'swaps_priced'> &
  Partial<Pick<Wallet, 'read_to' | 'read_back_to' | 'eta_s' | 'swaps_waiting' | 'resume_at' | 'txs_read'>>;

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
    const waiting = w.swaps_waiting ?? 0;
    let more: string | null = null;
    if (waiting > 0 && w.resume_at) more = `Prices of ${waiting.toLocaleString('en-GB')} older trades are still to check. ${restWords(w as Wallet, now)}`;
    else if (waiting > 0) more = `Prices of ${waiting.toLocaleString('en-GB')} trades are still being checked. The numbers fill in on their own.`;
    return { reading: false, words: `Up to date to ${upTo(w.window_to, now)}`, more, frac: null };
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
