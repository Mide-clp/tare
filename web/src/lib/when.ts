/**
 * When a limit lifts, in the reader's own clock: "at 15:00", "at 01:00 tomorrow",
 * or "after midnight, your time". Never a count or a limit's number. Wallet allowances run on whole clock hours and
 * whole UTC days; the other limits send retry_after_s.
 */
import type { Allowance } from './api';

const hm = (d: Date) => d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });

/** "at 15:00" today, "after midnight, your time" at a local midnight, else "at 01:00 tomorrow". */
export function atWords(d: Date, now = new Date()): string {
  if (d.toDateString() === now.toDateString()) return `at ${hm(d)}`;
  if (d.getHours() === 0 && d.getMinutes() === 0) return 'after midnight, your time';
  const t = new Date(now); t.setDate(t.getDate() + 1);
  return d.toDateString() === t.toDateString() ? `at ${hm(d)} tomorrow` : `on ${d.toLocaleDateString([], { day: 'numeric', month: 'short' })} at ${hm(d)}`;
}

/** The moment seconds from now, rounded up to the minute (so "at 15:00" is never a minute early); a few seconds
 *  past the minute is that minute, so a limit that lifts on the hour reads "at 01:00". */
export function afterSeconds(s: number, now = new Date()): Date {
  const d = new Date(now.getTime() + s * 1000);
  const past = d.getSeconds() * 1000 + d.getMilliseconds();
  d.setSeconds(0, 0);
  if (past > 5000) d.setMinutes(d.getMinutes() + 1);
  return d;
}

/** When a wallet allowance lifts: the next clock hour, or the next 00:00 UTC. */
export function allowanceEnds(a: Allowance, now = new Date()): Date {
  const d = new Date(now);
  if (a.kind === 'report_day') { d.setUTCHours(24, 0, 0, 0); return d; }
  d.setUTCMinutes(60, 0, 0);
  return d;
}

/** A refused new wallet, in one line: whose limit it is and when it lifts. "busy": Tare as a whole has read all the
 *  new wallets it may today; else this person's own allowance. */
export function newWalletRefused(why: string | null, retryS: number | null, signedIn: boolean): string {
  const at = retryS ? atWords(afterSeconds(retryS)) : 'later';
  if (why === 'busy') return `Tare has read all the new wallets it can for today. It can read more ${at}.`;
  return `You have checked all the new wallets you can for today. You can check more ${at}.${signedIn ? '' : ' Signed in, you can check more each day.'}`;
}

/** "You can check another wallet at 15:00." or "You can check more after midnight, your time." */
export function walletsAgain(a: Allowance | null, retryS: number | null = null): string {
  if (a?.kind === 'report_day') return `You can check more ${atWords(allowanceEnds(a))}.`;
  if (a) return `You can check another wallet ${atWords(allowanceEnds(a))}.`;
  if (retryS) return `You can check another wallet ${atWords(afterSeconds(retryS))}.`;
  return 'Try again later.';
}

/** "You can ask again at 15:00." from a 429's retry_after_s. */
export const askAgain = (retryS: number | null) => (retryS ? `You can ask again ${atWords(afterSeconds(retryS))}.` : 'Try again later.');
