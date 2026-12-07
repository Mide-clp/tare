/**
 * The words for "What exit would have suited you" (ExitReport from GET .../trips): one source for the page and
 * Review's block. Plain words, SOL figures rounded for reading; how sure is always in words.
 */
import { num, plural } from '../../lib/format';
import type { ExitReport, ExitResult } from './data';

/** The fewest sold buys with prices for the 24 hours after them before exits are compared (review.MinExitBuys). */
export const MIN_EXIT_BUYS = 5;

/** A SOL amount for a sentence: "90.4 SOL", "59 SOL", "0.42 SOL". */
export function solWords(v: number): string {
  const a = Math.abs(v);
  return `${num(a, a >= 10 ? 0 : a >= 1 ? 1 : 2)} SOL`;
}

/** "Selling each after 1 hour": the exit as the subject of a sentence. */
export const EXIT_PHRASE: Record<string, string> = {
  '15m': 'Selling each after 15 minutes',
  '1h': 'Selling each after 1 hour',
  '2h': 'Selling each after 2 hours',
  '6h': 'Selling each after 6 hours',
  '24h': 'Selling each after 24 hours',
  tp50: 'Selling each at +50%, or after 24 hours if it never got there,',
  sl30: 'Selling each at -30%, or after 24 hours if it never fell that far,',
  tp50sl30: 'Selling each at +50% or -30%, whichever came first,',
};

const madeLost = (v: number) => (v >= 0 ? 'made' : 'lost');

/** One end of a range of differences: "12 SOL worse", "80 SOL better". */
const endWords = (v: number) => `${solWords(v)} ${v >= 0 ? 'better' : 'worse'}`;

/** How sure, in words: "That is likely: ..." or "Tare can't tell yet: the range runs from X to Y." */
export function sureWords(e: ExitResult): string {
  const range = `the range runs from ${endWords(e.lo_sol)} to ${endWords(e.hi_sol)}`;
  return e.sure === 'likely' ? `That is likely: ${range}.` : `Tare can't tell yet: ${range}.`;
}

export const bestOf = (r: ExitReport) => r.exits.find((e) => e.key === r.best) ?? null;

/** The headline: what was done, then the best exit and its difference, then how sure. */
export function exitSentence(r: ExitReport, you: boolean): string {
  const who = you ? 'You' : 'This wallet';
  const lead = `${who} ${madeLost(r.actual_sol)} ${solWords(r.actual_sol)} on these ${plural(r.buys, 'buy')}.`;
  const b = bestOf(r);
  if (!b) return lead;
  if (b.diff_sol <= 0) {
    return `${lead} None of these exits would have done better than ${you ? 'the way you sold' : 'the way it sold'}. The closest, ${EXIT_PHRASE[b.key].replace(/,$/, '').replace(/^Selling/, 'selling')}, would have ${madeLost(b.result_sol)} ${solWords(b.result_sol)}.`;
  }
  return `${lead} ${EXIT_PHRASE[b.key]} would have ${madeLost(b.result_sol)} ${solWords(b.result_sol)}, about ${solWords(b.diff_sol)} better. ${sureWords(b)}`;
}

/** Too few to compare: the count, plainly. */
export function tooFewWords(r: ExitReport, you: boolean): string {
  const have = r.buys === 0 ? 'none' : `only ${r.buys}`;
  return `Tare compares exits once ${MIN_EXIT_BUYS} sold buys have prices for the 24 hours after them. ${you ? 'You have' : 'This wallet has'} ${have}${r.waiting ? `; ${plural(r.waiting, 'more buy')} ${r.waiting === 1 ? 'is' : 'are'} waiting for theirs` : ''}.`;
}

/** A hold in plain words: "40 minutes", "3.5 hours", "2 days". */
export function holdWords(s: number): string {
  if (s < 3600) return `${Math.max(1, Math.round(s / 60))} minutes`;
  if (s < 86400) return `${num(s / 3600, s < 36000 ? 1 : 0)} hours`;
  return `${num(s / 86400, 1)} days`;
}
