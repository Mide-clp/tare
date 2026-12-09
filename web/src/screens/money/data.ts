/**
 * Profit and loss by token (GET /api/wallets/{id}/pnl, core/internal/api/walletpnl.go).
 * It is the one source for Profit and loss, the Trades list and the token summary, so the three give the same numbers.
 */
import { api, seg, type Range, type Wallet } from '../../lib/api';
import type { Figures } from '../../lib/types';

export type Tok = {
  mint: string; symbol: string | null; name: string | null; bought_sol: number; sold_sol: number; fees_sol: number; trades: number;
  held_qty: number; held_cost_sol: number; held_value_sol: number | null; realised_sol: number; unrealised_sol: number | null; total_sol: number;
  return_pct: number | null; realised_usd: number; unrealised_usd: number | null; total_usd: number; no_price: boolean;
  /** why a held token has no reliable current price: no price, too little money in its pools, or a holding too big for them */
  no_price_why?: 'none' | 'thin' | 'large';
  /** where a held token with no reliable price got its value instead: Jupiter's quote for selling it, else Jupiter's
   *  price or its last pool trade, never more than its pools could pay now; it then counts in the total */
  valued_by?: 'jupiter' | 'last_trade' | 'no_pool' | 'none';
  /** trades with SOL shared with other tokens in one transaction, which could not be split */
  unsplit?: number;
  received_sold_sol: number; received_qty: number; received_value_sol: number | null; swapped: number;
  /** where a token of unknown cost came from: transfers in (from how many addresses, the latest sender in short),
   *  trades for another token, or sales of more than Tare saw arrive (it came before the history Tare read) */
  came_from?: { sent: number; senders: number; sender?: string; for_token: number; before: boolean; airdrop?: boolean; first_at?: string | null };
  /** the GeckoTerminal logo for the token, or null. The CoinGecko coin id when CoinGecko lists it. */
  image_url?: string | null; coin_id?: string | null;
  /** the trading cost of its checked trades in the period, the checked count, and its first and last trade */
  cost_sol?: number; priced?: number; first_at?: string | null; last_at?: string | null;
};
export type PnL = {
  wallet: Wallet; range: Range;
  totals: { realised_sol: number; unrealised_sol: number; total_sol: number; realised_usd: number; unrealised_usd: number; total_usd: number;
    fees_sol: number; bought_sol: number; sold_sol: number; trades: number;
    held_cost_sol?: number; held_value_sol?: number; fallback_n?: number; fallback_sol?: number; tokens: number; wins: number; losses: number; win_rate_pct: number | null;
    no_price: number; received_sold_sol: number; swapped?: number; unsplit?: number;
    cost_in_sol?: number; cost_out_sol?: number; earlier_sol?: number; earlier_n?: number;
    first_cost_sol?: number; first_total_sol?: number | null; first_total_usd?: number | null };
  /** all trades of the period are in the result. These are the trades with a cost Tare could not check, by reason. */
  counted?: { trades: number; not_checked: { reason: string; count: number; words: string }[] };
  tokens: Tok[]; by_day: { day: string; realised_sol: number; total_sol: number }[]; priced_at: string | null; sol_usd_now: number; words: string; pricing_now?: boolean;
  /** the first transaction in the history Tare read for this wallet */
  history_from?: string | null;
  /** the period's one set of numbers, with the bridge from what was sold to the result */
  figures?: Figures;
  /** tokens sold beyond what arrived, whose older buys Tare reads: how many, and whether any is still being read */
  /** older buys of tokens sold beyond what arrived: being read, or stopped (with the time Tare tries again, when it has one) */
  older_buys?: { tokens: number; reading: boolean; reading_n?: number; stopped?: boolean; resume_at?: string };
  /** tokens held when the dates began, valued at the close of that day: how many, how many have no value then yet (they count at what they first cost),
   * and whether Tare is finding it now or goes on at resume_at */
  opening?: { tokens: number; waiting: number; day?: string; reading?: boolean; resume_at?: string };
};

export const getPnl = (id: string, q: string, signal?: AbortSignal) => api.get<PnL>(`/api/wallets/${seg(id)}/pnl${q ? `?${q}` : ''}`, { signal });

/** A token that partly arrived by transfer. Its result does not count as trading. */
export const notCounted = (t: Tok) => t.received_qty > 0 || t.received_sold_sol > 0;
