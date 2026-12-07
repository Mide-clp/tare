/**
 * Which of a wallet's trades Plan a trade can estimate: GET /api/wallets/{id}/plan-pick (core/internal/api/planpick.go).
 *
 * `pick` is the costliest priced trade in the period whose pool has recent trades of its size, or null when none has;
 * "Plan a cheaper trade" opens it, and is not shown when it is null. `tokens` says, for each token the wallet traded
 * in the period, whether a plan of it can be estimated (the planner's "Plan another token instead" offers only these).
 * The answer costs no CoinGecko call and no plan from the hourly allowance.
 */
import { api, seg } from '../../lib/api';

export type PlanPick = {
  pick: { mint: string; symbol: string | null; side: 'buy' | 'sell'; size_sol: number; cost_sol: number; signature: string } | null;
  tokens: { mint: string; can_plan: boolean }[];
  /** The wallet's median buy in the period, in SOL (0 with no buys): the size Plan a trade opens on. */
  median_buy_sol: number;
};

/** `range` is the same query the cost page sends (costs/data.ts rangeQuery), so the pick is from the period on screen. */
export const getPlanPick = (id: string, range = '', signal?: AbortSignal) =>
  api.get<PlanPick>(`/api/wallets/${seg(id)}/plan-pick${range ? `?${range}` : ''}`, { signal });

/** The planner's address for the pick; `token` is the symbol when `symbolOk`, else the token address. */
export function pickHref(p: PlanPick['pick'], token?: string): string | null {
  if (!p) return null;
  return `#/planner?token=${encodeURIComponent(token ?? p.mint)}&size=${p.size_sol}&side=${p.side}`;
}
