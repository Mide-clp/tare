/**
 * The words for "What exit would have suited you" (ExitReport from GET .../trips): one source for the page and
 * Review's block. Plain words, SOL figures rounded for reading; how sure is always in words.
 */
import { num, plural } from '../../lib/format';
import { atWords, hm } from '../../lib/when';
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
  sl30: 'Selling each at \u221230%, or after 24 hours if it never fell that far,',
  tp50sl30: 'Selling each at +50% or \u221230%, whichever came first,',
};

const madeLost = (v: number) => (v >= 0 ? 'made' : 'lost');

/** One end of a range of differences: "12 SOL worse", "80 SOL better". */
const endWords = (v: number) => `${solWords(v)} ${v >= 0 ? 'better' : 'worse'}`;

/** How sure, in words: "That is likely: ..." or "Tare can't tell yet: the range runs from X to Y." */
export function sureWords(e: ExitResult): string {
  const range = `the range runs from ${endWords(e.lo_sol)} to ${endWords(e.hi_sol)}`;
  return e.sure === 'likely' ? `That is likely: ${range}.` : `Tare can't tell yet: ${range}.`;
}

/** The range alone, for beside a How sure chip: "The range runs from 1.10 SOL better to 6.60 SOL better." */
export const rangeWords = (e: ExitResult) => `The range runs from ${endWords(e.lo_sol)} to ${endWords(e.hi_sol)}.`;

export const bestOf = (r: ExitReport) => r.exits.find((e) => e.key === r.best) ?? null;

/**
 * What all the buys would have made with this exit where it could be priced, and as sold where not (the short exits
 * need 5-minute prices): comparable with what was done on every buy.
 */
export const exitTotal = (r: ExitReport, e: ExitResult) => r.actual_sol + e.diff_sol;

/** "on 40 of 133 buys" for an exit priced on fewer than all, else "". */
export const partWords = (r: ExitReport, e: ExitResult) => (e.buys && e.buys < r.buys ? `on ${num(e.buys)} of ${num(r.buys)} buys` : '');

/** The headline: what was done, then the best exit and its difference, then how sure. */
export function exitSentence(r: ExitReport, you: boolean): string {
  const who = you ? 'You' : 'This wallet';
  const lead = `${who} ${madeLost(r.actual_sol)} ${solWords(r.actual_sol)} on these ${plural(r.buys, 'buy')}.`;
  const b = bestOf(r);
  if (!b) return lead;
  if (b.diff_sol <= 0) {
    return `${lead} None of these exits would have done better than ${you ? 'the way you sold' : 'the way it sold'}. The closest, ${EXIT_PHRASE[b.key].replace(/,$/, '').replace(/^Selling/, 'selling')}, would have ${madeLost(exitTotal(r, b))} ${solWords(exitTotal(r, b))}.`;
  }
  const t = exitTotal(r, b);
  return `${lead} ${EXIT_PHRASE[b.key]} would have ${madeLost(t)} ${solWords(t)}, about ${solWords(b.diff_sol)} better. ${sureWords(b)}`;
}

/** Too few to compare: the count, plainly. How far the pricing has come is the status line's, said once. */
export function tooFewWords(r: ExitReport, you: boolean): string {
  const have = r.buys === 0 ? 'none yet' : `only ${r.buys} so far`;
  const of = r.waiting ? `, of ${num(r.buys + r.waiting)} sold buys in these dates` : '';
  return `Tare compares exits once ${MIN_EXIT_BUYS} sold buys have prices for the 24 hours after them. ${you ? 'You have' : 'This wallet has'} ${have}${of}.`;
}

/** The buys priced only to the hour, for a note: "" when none. */
export function toHourWords(r: ExitReport): string {
  if (!r.to_hour) return '';
  const all = r.to_hour === r.buys;
  return `${all ? `All ${num(r.buys)} buys are` : `${num(r.to_hour)} of ${num(r.buys)} buys are`} known only to the hour, so the 15-minute and 1-hour exits leave ${all ? 'them' : 'those'} out.`;
}

/** The buys priced only to the day (their pool has daily prices only), for a note: "" when none. */
export function toDayWords(r: ExitReport): string {
  const n = r.to_day ?? 0;
  if (!n) return '';
  return `${n === r.buys ? `All ${num(n)} buys are` : `${num(n)} of ${num(r.buys)} buys are`} known only to the day, because their pool has only daily prices. Only the price exits count ${n === 1 ? 'it' : 'them'}.`;
}

/** Sold buys left out because their token has no prices to compare, for a note: "" when none. */
export function noPricesWords(r: ExitReport): string {
  const n = r.no_prices ?? 0;
  if (!n) return '';
  return `${plural(n, 'more sold buy')} ${n === 1 ? 'is' : 'are'} left out: ${n === 1 ? 'its token has' : 'their tokens have'} no SOL pool prices for the 24 hours after.`;
}

/** How many sold buys have their prices so far, and when the rest arrive: the reset time when the day's limit
 *  stopped them, else the time the current pace reaches the last one, else no time yet. */
export function soFarWords(r: ExitReport, you: boolean, resume: Date | null, eta: Date | null): string {
  const lead = `Tare has prices for ${num(r.buys)} of ${you ? 'your' : 'its'} ${plural(r.buys + r.waiting, 'sold buy')} so far.`;
  if (resume) return `${lead} The rest arrive once the day’s limit resets, ${atWords(resume)}.`;
  if (eta) return `${lead} The rest arrive by ${hm(eta)}.`;
  return `${lead} The rest are on their way.`;
}

/** A hold in plain words: "40 minutes", "3.5 hours", "2 days". */
export function holdWords(s: number): string {
  if (s < 3600) return `${Math.max(1, Math.round(s / 60))} minutes`;
  if (s < 86400) return `${num(s / 3600, s < 36000 ? 1 : 0)} hours`;
  return `${num(s / 86400, 1)} days`;
}

/**
 * The plan a held token starts from, from the exit that suited the wallet best: a plan is prices to sell at, so it
 * starts at +50% (sell it all at 1.5× what was paid), with why in one or two sentences.
 */
export function planFrom(r: ExitReport | null, you: boolean): { steps: { at_multiple: number; sell: 'share' | 'stake'; share_pct: number | null }[]; words: string; start: string } {
  const steps = [{ at_multiple: 1.5, sell: 'share' as const, share_pct: 100 }];
  const b = r && r.buys >= MIN_EXIT_BUYS ? bestOf(r) : null;
  if (!b) return { steps: [{ at_multiple: 2, sell: 'share', share_pct: 50 }], words: 'A first target to start from: sell half at 2× what was paid.', start: '' };
  const who = you ? 'you' : 'this wallet';
  if (b.key === 'tp50' || b.key === 'tp50sl30') return { steps, start: 'sell at +50%', words: `Selling at +50% suited ${who} best, so a new plan starts there: sell it all at 1.5× what was paid.` };
  // a plan sells at a price; the best exit was a time or a stop, so it starts from the price exit instead
  const tp = r!.exits.find((e) => e.key === 'tp50');
  const how = tp && tp.buys ? ` On the same buys, selling at +50% did ${solWords(tp.diff_sol)} ${tp.diff_sol >= 0 ? 'better' : 'worse'} than what was done.` : '';
  const what = b.key === 'sl30' ? 'Selling at \u221230% suited' : `${b.label} suited`;
  return { steps, start: 'sell at +50%', words: `${what} ${who} best. A plan here sets a price to sell at, never a time or a stop, so it starts at +50%.${how}` };
}
