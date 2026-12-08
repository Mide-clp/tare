/**
 * The bridge from what was sold to the result (core/internal/api/walletpnl.go, Figures.bridge).
 * One list of lines, read by Profit and loss and by the sum row on Review and What it cost.
 * In SOL the lines are the API's own cents. In dollars they are rounded again here, so they still add up.
 */
import type { BridgeKey, Figures } from '../../lib/types';

export type Line = { key: BridgeKey; v: number; label: string; sub: string };

/** what each line says; `you` picks "you" or "it", `from` is the first day of the dates */
export function lineWords(key: BridgeKey, f: Figures, you: boolean, from: string): { label: string; sub: string } {
  const y = you ? 'you' : 'it';
  const swapped = (f.cost_out_sol ?? 0) > 0;
  switch (key) {
    case 'sold': return { label: 'Sold', sub: '' };
    case 'unknown': return { label: 'Less sales of tokens whose cost Tare does not know', sub: 'Kept out of the result' };
    case 'bought': return { label: `Less what ${y} paid for buys`, sub: '' };
    case 'fees': return { label: 'Less fees and tips', sub: '' };
    case 'earlier': return { label: `Less what tokens bought before ${from} cost`, sub: 'For what was sold or held in these dates' };
    case 'away': return { label: 'Plus the cost of tokens sent away', sub: swapped ? 'Or traded for another token: neither made nor lost' : 'Neither made nor lost' };
    case 'unvalued': return { label: 'Plus the cost of held tokens with no price', sub: 'Left out until they have one' };
    case 'held': return { label: `Plus what ${y} still ${you ? 'hold' : 'holds'}, worth now`, sub: '' };
  }
}

/** a step's value in the unit shown: SOL as the API printed it, or dollars at `rate` */
export function lines(f: Figures, rate: number | null): { key: BridgeKey; v: number }[] {
  const b = f.bridge ?? [];
  if (!rate) return b.map((s) => ({ key: s.key, v: s.cents / 100 }));
  return fit(b.map((s) => ({ key: s.key, raw: s.sol * rate })), f.total_sol * rate);
}

/** round to whole dollars so the lines sum to the rounded total; the small lines take the gap first */
function fit(xs: { key: BridgeKey; raw: number }[], total: number): { key: BridgeKey; v: number }[] {
  const out = xs.map((x) => ({ key: x.key, v: Math.round(x.raw), raw: x.raw }));
  let gap = Math.round(total) - out.reduce((a, x) => a + x.v, 0);
  if (!gap || Math.abs(gap) > out.length) return out;
  const rank: BridgeKey[] = ['away', 'unvalued', 'earlier', 'unknown', 'fees', 'held', 'sold', 'bought'];
  const off = (x: (typeof out)[number]) => (x.raw - x.v) * Math.sign(gap);
  const order = [...out].sort((a, b) => (off(b) > 0 ? 1 : 0) - (off(a) > 0 ? 1 : 0) || rank.indexOf(a.key) - rank.indexOf(b.key) || off(b) - off(a));
  const unit = Math.sign(gap);
  for (let k = 0; gap; k++) { order[k].v += unit; gap -= unit; }
  return out;
}
