/**
 * A report that stopped at a day's limit: it opens with the trades checked so far and goes on by itself. One set of
 * counts for it, the same on every page: trades found = checked + waiting + too small + could not be checked.
 */
import type { Wallet } from './api';
import { num, plural } from './format';

type W = Pick<Wallet, 'status' | 'swaps_found' | 'swaps_priced' | 'swaps_too_small' | 'swaps_unchecked'> & Partial<Pick<Wallet, 'swaps_waiting' | 'resume_at'>>;

/** Stopped for today with trades still waiting; they are checked from resume_at on. */
export const paused = (w: W | null | undefined): boolean => !!w && w.status === 'ready' && !!w.resume_at && (w.swaps_waiting ?? 0) > 0;

export type Counts = { found: number; checked: number; waiting: number; tooSmall: number; other: number };
export function countsOf(w: W): Counts {
  const waiting = (w.swaps_waiting ?? 0) + (w.swaps_unchecked ?? 0);
  const other = Math.max(0, w.swaps_found - w.swaps_priced - waiting - w.swaps_too_small);
  return { found: w.swaps_found, checked: w.swaps_priced, waiting, tooSmall: w.swaps_too_small, other };
}

/** "tomorrow", or "later today" when the reader's clock is already on the day the rest are checked. */
export function restWhen(w: W, now = new Date()): string {
  const at = w.resume_at ? new Date(w.resume_at) : null;
  if (!at || at <= now) return 'soon';
  return at.toDateString() === now.toDateString() ? 'later today' : 'tomorrow';
}

/** "Tare checked 504 of this wallet's 852 trades so far; the rest follow tomorrow." */
export function partlyWords(w: W, you = false): string {
  return `Tare checked ${num(w.swaps_priced)} of ${you ? 'your' : "this wallet's"} ${plural(w.swaps_found, 'trade')} so far; the rest follow ${restWhen(w)}.`;
}

/** The counts as short parts: "504 of 852 trades checked", "253 follow tomorrow", "95 could not be checked". */
export function countParts(w: W): string[] {
  const c = countsOf(w);
  const out = [c.checked < c.found ? `${num(c.checked)} of ${plural(c.found, 'trade')} checked` : `${plural(c.found, 'trade')} checked`];
  if (c.waiting) out.push(paused(w) ? `${num(c.waiting)} ${c.waiting === 1 ? 'follows' : 'follow'} ${restWhen(w)}` : `${num(c.waiting)} still being checked`);
  if (c.tooSmall) out.push(`${num(c.tooSmall)} too small to check`);
  if (c.other) out.push(`${num(c.other)} could not be checked`);
  return out;
}
