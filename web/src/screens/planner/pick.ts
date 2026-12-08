/**
 * Which trades of a wallet Plan a trade can estimate: GET /api/wallets/{id}/plan-pick (core/internal/api/planpick.go).
 *
 * `pick` is the costliest priced trade in the period with a pool that has recent trades of its size, or null.
 * "Plan a cheaper trade" opens it, and does not show when it is null.
 * `tokens` tells, for each token traded in the period, if a plan of it can be estimated.
 * "Plan another token instead" in the planner offers only these.
 * The answer costs no CoinGecko call and no plan from the hourly allowance.
 */
import { api, seg } from '../../lib/api';

export type PlanPick = {
  pick: { mint: string; symbol: string | null; side: 'buy' | 'sell'; size_sol: number; cost_sol: number; signature: string } | null;
  tokens: { mint: string; can_plan: boolean }[];
  /** The median buy of the wallet in the period, in SOL (0 with no buys). Plan a trade opens on this size. */
  median_buy_sol: number;
};

/** `range` is the same query as on the cost page (costs/data.ts rangeQuery), so the pick is from the period on screen. */
export const getPlanPick = (id: string, range = '', signal?: AbortSignal) =>
  api.get<PlanPick>(`/api/wallets/${seg(id)}/plan-pick${range ? `?${range}` : ''}`, { signal });

/** The planner address for the pick. `token` is the symbol when `symbolOk`, else the token address. */
export function pickHref(p: PlanPick['pick'], token?: string): string | null {
  if (!p) return null;
  return `#/planner?token=${encodeURIComponent(token ?? p.mint)}&size=${p.size_sol}&side=${p.side}`;
}
