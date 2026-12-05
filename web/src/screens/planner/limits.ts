/**
 * Plan a trade against Your limits (HANDOFF 5 Dec; prototype planner.js overLimits and sizeLimits). The wallet's limits
 * come from GET /api/wallets/{id}/limits (screens/limits/data.ts). A size is weighed against three of them: Largest
 * trade (the size itself), Share of a pool (the size over the pool's money, when the estimate carries the pool's size)
 * and Price impact limit (the estimate's slippage for that size). Daily loss is about trades already made, so it is
 * not weighed here. Over a limit never stops an estimate.
 */
import { at, type Band } from './model';
import { capWords, laneWords, type Key, type LimitSet } from '../limits/data';

export type SizeCheck = { key: Key; label: string; value: number | null; cap: number; unit: 'SOL' | '%'; over: boolean };
/** A limit's short name inside a sentence: "Over your limit: largest trade". */
export const SHORT: Record<Key, string> = { largest_trade: 'largest trade', pool_share: 'share of a pool', daily_loss: 'daily loss', price_impact: 'price impact' };
const LABEL: Record<Key, string> = { largest_trade: 'Largest trade', pool_share: 'Share of a pool', daily_loss: 'Daily loss', price_impact: 'Price impact limit' };

/** One trade of `size` SOL with an estimated slippage of `bps`, weighed against the set. */
export function checkSize(set: LimitSet, size: number, bps: number | null, reserveSol: number | null | undefined): SizeCheck[] {
  const one = (key: Key, value: number | null, cap: number, unit: 'SOL' | '%'): SizeCheck =>
    ({ key, label: LABEL[key], value, cap, unit, over: value != null && value > cap * (1 + 1e-9) });
  return [
    one('largest_trade', size, set.max_trade_sol, 'SOL'),
    one('pool_share', reserveSol && reserveSol > 0 ? (100 * size) / reserveSol : null, set.max_pool_pct, '%'),
    one('price_impact', bps == null ? null : Math.max(0, bps) / 100, set.max_impact_pct, '%'),
  ];
}

/** The warning beside the figure: "Over the limit: largest trade" ("your limit" on a reader's own wallet). */
export function overWords(checks: SizeCheck[], you: boolean): string | null {
  const over = checks.filter((c) => c.over);
  if (!over.length) return null;
  const names = over.map((c) => SHORT[c.key]);
  const list = names.length === 1 ? names[0] : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
  return `Over ${you ? 'your' : 'the'} limit${over.length > 1 ? 's' : ''}: ${list}`;
}

/** A check's figure against its limit: "12 SOL, the limit is 10 SOL". */
export function checkWords(c: SizeCheck, you: boolean): string {
  if (c.value == null) return 'not known';
  const v = c.unit === '%' ? `${c.value > 0 && c.value < 0.05 ? 'under 0.1' : c.value.toLocaleString('en-US', { minimumFractionDigits: 1, maximumFractionDigits: 1 })}%` : `${c.value.toLocaleString('en-US', { maximumFractionDigits: 2 })} SOL`;
  return `${v}, ${you ? 'your' : 'the'} limit is ${capWords(c.cap, c.unit)}`;
}

export type LaneLimit = { key: Key; size: number; text: string };
/**
 * Where each limit falls on the size line: Largest trade at its cap; Share of a pool where the size is that share of
 * the pool's money; Price impact limit at the smallest size whose estimate reaches it. A limit the line never reaches
 * is left out.
 */
export function laneLimits(set: LimitSet, bands: Band[], max: number, reserveSol: number | null | undefined): LaneLimit[] {
  const out: LaneLimit[] = [{ key: 'largest_trade', size: set.max_trade_sol, text: laneWords('largest_trade', set.max_trade_sol) }];
  if (reserveSol && reserveSol > 0) out.push({ key: 'pool_share', size: (set.max_pool_pct / 100) * reserveSol, text: laneWords('pool_share', set.max_pool_pct) });
  if (bands.length) {
    const want = set.max_impact_pct * 100;
    for (let i = 0; i <= 400; i++) {
      const s = Math.exp(Math.log(0.001) + (i / 400) * (Math.log(100000) - Math.log(0.001)));
      if (at(bands, s, max).cost_bps >= want) { out.push({ key: 'price_impact', size: s, text: laneWords('price_impact', set.max_impact_pct) }); break; }
    }
  }
  return out.sort((a, b) => a.size - b.size);
}
