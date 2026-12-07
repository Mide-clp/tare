/**
 * When a limit lifts, in the reader's own clock: "at 15:00", "at 01:00 tomorrow",
 * or "after midnight, your time". Never a count or a limit's number. Wallet allowances run on whole clock hours and
 * whole UTC days; the other limits send retry_after_s.
 */
import type { Allowance } from './api';

export const hm = (d: Date) => d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });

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

/*
 * A limit reads as the product's own allowance, the same for everyone: "You've reached today's limit for new
 * wallets. More at 01:00." Never about what this person did before.
 */

/** "today's limit" or "the hourly limit": a wait past the hour is the day's allowance. */
export const limitName = (retryS: number | null) => (retryS != null && retryS > 3600 ? 'today’s limit' : 'the hourly limit');
const allowanceName = (a: Allowance) => (a.kind === 'report_day' ? 'today’s limit' : 'the hourly limit');

/** A refused new wallet, in one line: the limit and when more come. "busy": Tare's own limit for every wallet. */
export function newWalletRefused(why: string | null, retryS: number | null, _signedIn?: boolean): string {
  const at = retryS ? atWords(afterSeconds(retryS)) : 'later';
  if (why === 'busy') return `Tare has reached today’s limit for new wallets. More ${at}.`;
  return `You’ve reached ${limitName(retryS)} for new wallets. More ${at}.`;
}

/** "You've reached today's limit for new wallets." for a used allowance. */
export const walletLimitWords = (a: Allowance) => `You’ve reached ${allowanceName(a)} for new wallets.`;

/** "More at 15:00." or "More after midnight, your time." */
export function walletsAgain(a: Allowance | null, retryS: number | null = null): string {
  if (a) return `More ${atWords(allowanceEnds(a))}.`;
  if (retryS) return `More ${atWords(afterSeconds(retryS))}.`;
  return 'Try again later.';
}

/** "You've reached the hourly limit for token checks. More at 15:00." from a 429's retry_after_s. */
export const askAgain = (retryS: number | null, what = 'requests') =>
  (retryS ? `You’ve reached ${limitName(retryS)} for ${what}. More ${atWords(afterSeconds(retryS))}.` : 'Try again later.');
