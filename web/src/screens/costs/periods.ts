/**
 * What it cost (#/costs): the line under the headline that says how many of the period's trades the total has a
 * known cost for, and the line that says what changed when the reader switched to another period. Every trade is
 * in one of: a known cost, still being checked, too small to check, or could not be checked; none is left unsaid.
 */
import { MINUS, num, plural, sol } from '../../lib/format';
import { periodLabel, type Period } from '../../lib/period';
import type { Costs } from './data';

/** The counts behind a period's total, from the costs answer. */
export type Known = { trades: number; known: number; waiting: number; tooSmall: number; notChecked: number; hour: number; day: number; cost: number };

export function knownOf(c: Costs): Known {
  const t = c.totals;
  const out = (r: string) => c.left_out_by_reason.find((x) => x.reason === r)?.count ?? 0;
  const tooSmall = out('too_small');
  // trades left for a later check (a cap) wait as the ones still being checked do
  const waiting = t.pending + out('call_budget');
  return {
    trades: t.swaps, known: t.priced, waiting, tooSmall,
    notChecked: Math.max(0, t.swaps - t.priced - waiting - tooSmall),
    hour: c.exact?.hour ?? 0, day: c.exact?.day ?? 0, cost: t.cost_sol,
  };
}

/** "92 follow tomorrow, 5 too small to check, 39 could not be checked": the trades without a known cost. */
function restParts(k: Pick<Known, 'waiting' | 'tooSmall' | 'notChecked'>, waitWords: string): string[] {
  const out: string[] = [];
  if (k.waiting) out.push(`${num(k.waiting)} ${k.waiting === 1 ? waitWords.replace(/^follow /, 'follows ') : waitWords}`);
  if (k.tooSmall) out.push(`${num(k.tooSmall)} too small to check`);
  if (k.notChecked) out.push(`${num(k.notChecked)} could not be checked`);
  return out;
}

/**
 * "477 trades, 324 with a known cost. 92 follow tomorrow, 39 could not be checked. The total has the fees of all
 * 477." waitWords is how the waiting ones are said ("follow tomorrow", "still being checked").
 */
export function knownLine(k: Known, waitWords: string): string {
  if (!k.trades) return '';
  if (k.known === k.trades) return `${plural(k.trades, 'trade')}, all with a known cost.`;
  const rest = restParts(k, waitWords);
  return `${plural(k.trades, 'trade')}, ${num(k.known)} with a known cost.${rest.length ? ` ${cap(rest.join(', '))}.` : ''}`
    + ` The total has the fees of all ${num(k.trades)}, and the price cost of the ${num(k.known)}.`;
}

/**
 * What switching from one period to another changed: "Against 6 months: +115 older trades, +5.60 SOL. Of those 115,
 * 1 has a known cost, only to the hour; 92 follow tomorrow; 22 could not be checked." Null when nothing is to compare.
 */
export function changeLine(from: { period: Period; k: Known }, to: { period: Period; k: Known }, waitWords: string): string | null {
  if (from.period === to.period) return null;
  const a = from.k, b = to.k;
  const d = b.trades - a.trades;
  const against = `Against ${periodLabel(from.period)}`;
  if (d === 0) return `${against}: the same ${plural(b.trades, 'trade')}. This wallet has no trades older than that.`;
  const more = d > 0;
  const [big, small] = more ? [b, a] : [a, b];
  const n = Math.abs(d);
  const dc = b.cost - a.cost;
  const sign = (v: number) => (v < 0 ? MINUS : '+');
  const head = `${against}: ${sign(d)}${plural(n, 'older trade')}, ${sign(dc)}${sol(Math.abs(dc), 2)}.`;
  // what the older trades are: how many have a known cost (and how exact), and why the others have none
  const known = big.known - small.known;
  const hour = big.hour - small.hour, day = big.day - small.day;
  const rest = restParts({ waiting: big.waiting - small.waiting, tooSmall: big.tooSmall - small.tooSmall, notChecked: big.notChecked - small.notChecked }, waitWords);
  const exact = hour > 0 && hour === known && !day ? ', only to the hour' : day > 0 && day === known && !hour ? ', only to the day'
    : ((x) => (x.length ? ` (${x.join(', ')})` : ''))([hour > 0 ? `${num(hour)} only to the hour` : '', day > 0 ? `${num(day)} only to the day` : ''].filter(Boolean));
  const knownWords = known === n ? `All ${n === 1 ? 'of it has' : 'of them have'} a known cost` : `${num(known)} ${known === 1 ? 'has' : 'have'} a known cost`;
  const tail = `Of ${n === 1 ? 'it' : `those ${num(n)}`}, ${[`${knownWords.charAt(0).toLowerCase()}${knownWords.slice(1)}${exact}`, ...rest].join('; ')}`;
  return `${head} ${tail}.`;
}

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
