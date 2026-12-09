/**
 * The report shapes that the screens read, as the Go app sends them (core/internal/api/summary.go, costs.go,
 * detail.go, token.go). api.ts re-exports them. Import from there: `import { type Swap, type Costs } from '../lib/api'`.
 * Each figure on a screen comes from these responses. Nothing here is fixed data.
 */
import type { Wallet } from './api';

export type Range = { from: string; to: string };
export type Grade = 'A' | 'B' | 'C';

/** One token's result in GET /api/wallets/{id}/summary (pnl_by_token). */
export type TokenResult = {
  mint: string | null;
  symbol: string | null;
  name?: string | null;
  /** open (still held), closed (sold out), inherited (arrived by transfer), complex, other */
  state: string;
  bought_sol: number;
  sold_sol: number;
  fees_sol: number;
  /** SOL from sells, minus SOL into buys and the fees of those trades, in the period */
  result_sol: number | null;
  /** false for a token that arrived by transfer, because its sales are not a result */
  in_money?: boolean;
  why_not_counted?: string | null;
  /** how many of its trades are checked */
  priced?: number;
  /** costs of every priced trade of the token, sold or not */
  cost_sol?: number;
  qty?: string;
  decimals?: number;
  mark_usd?: number | null;
  marked_at?: string | null;
};

/** The one set of numbers for the period. It is the same on every page (core/internal/api/walletpnl.go, Figures). */
export type Figures = {
  trades: number; bought_sol: number; sold_sol: number; fees_sol: number;
  realised_sol: number; unrealised_sol: number; total_sol: number; total_usd: number; received_sold_sol: number; no_price: number; words: string;
  /** what is still held: its cost, and its value now (tokens with no reliable price at Jupiter's quote, else their last pool trade, else 0) */
  held_cost_sol?: number; held_value_sol?: number;
  /** how many held tokens have no reliable price, and what they are counted at */
  fallback_n?: number; fallback_sol?: number;
  /** what tokens held when the dates began were worth then (or first cost, until Tare has that), cost that left with tokens sent away or traded for another token,
   * and the result on the tokens held at the start */
  cost_in_sol?: number; cost_out_sol?: number; earlier_sol?: number; earlier_n?: number;
  /** what the tokens held at the start first cost; how many have no value then yet; the result counted at what they first cost (null when none has a value then) */
  first_cost_sol?: number; open_waiting?: number; first_total_sol?: number | null; first_total_usd?: number | null;
  /** the steps from what was sold to the result, in order; cents as printed, so they add up to the result */
  bridge?: { key: BridgeKey; sol: number; cents: number }[];
};
export type BridgeKey = 'sold' | 'unknown' | 'bought' | 'fees' | 'earlier' | 'away' | 'held';

/** GET /api/wallets/{id}/summary */
export type Summary = {
  wallet: Wallet;
  figures?: Figures | null;
  range: Range;
  totals: {
    sol_in: number; sol_out: number; transfers_in_sol: number; transfers_out_sol: number; fees_sol: number; tips_sol: number;
    net_sol: number; txs: number; swaps: number; cost_sol_all: number; cost_sol_closed: number; cost_usd: number;
    cost_bps: number | null; priced: number; left_out: number;
  };
  money: {
    all: { net_sol: number; bought_sol: number; sold_sol: number; fees_sol: number; cost_sol_all: number; cost_sol_closed: number };
    closed: { net_sol: number; cost_sol: number; before_costs_sol: number; trades: number; tokens: number };
    words: string;
  };
  by_day: { day: string; sol_in: number; sol_out: number; txs: number }[];
  balance: { day: string; sol: number }[];
  pnl_by_token: TokenResult[];
  by_kind: { kind: string; count: number; sol: number }[];
  by_venue: { venue: string; count: number; volume_sol: number }[];
  by_counterparty: { counterparty: string; label: string | null; count: number; sol_in: number; sol_out: number }[];
  fees: { kind: string; sol: number; count: number }[];
  largest: { signature: string; at: string; kind: string; sol: number; symbol: string | null }[];
  missing: string[];
};

/** The cost totals of a set of trades (a report, a period, a token). */
export type CostTotals = {
  swaps: number; priced: number; left_out: number; pending: number;
  cost_sol: number; cost_usd: number; cost_bps: number | null; median_bps: number | null; volume_sol: number; priced_volume_sol: number;
  impact_sol: number; impact_bps: number | null; timing_sol: number; timing_bps: number | null;
  fees_sol: number; fees_bps: number | null;
  impact_timing_joined_sol: number; impact_timing_joined_bps: number | null;
  /** The full cost: chain fees for each trade read, and failed transactions for the whole wallet. */
  network_sol?: number; tips_sol?: number; bot_sol?: number; bot_n?: number; failed_sol?: number; failed_n?: number;
  priced_cost_bps?: number | null;
  lines?: CostLine[];
};
/** One line of the full cost, with its source. The lines add up to cost_sol. */
export type CostLine = {
  key: 'impact' | 'timing' | 'joined' | 'bot' | 'tips' | 'network' | 'failed';
  source: string; sol: number; bps: number | null; n: number; where: { label: string; sol: number; n: number }[];
};
/** GET /api/wallets/{id}/failed: the period's failed transactions. */
export type FailedTx = { signature: string; at: string; tried: string; fee_sol: number; fee_usd: number | null; why: string };
export type SizeBand = { band: string; lo: number; hi: number | null; n: number; median_bps: number | null; cost_sol: number };
export type CostGroup = { key: string; n: number; priced: number; volume_sol: number; cost_sol: number; cost_bps: number | null; median_bps: number | null };

/** GET /api/wallets/{id}/costs (?group=token|venue|hour fills groups). */
export type Exact = 'second' | 'minute' | 'hour' | 'day';

export type Costs = {
  wallet: Wallet;
  /** the one set of numbers for the period; null when filtered to one token */
  figures?: Figures | null;
  range: Range;
  priced_back_to: string | null;
  totals: CostTotals;
  left_out_by_reason: { reason: string; words: string; count: number }[];
  grades: { A: number; B: number; C: number; none: number };
  /** The count of checked trades with a market price exact to the second, minute, hour or day */
  exact?: Partial<Record<Exact, number>>;
  by_size: SizeBand[];
  scatter: { signature: string; size_sol: number; cost_bps: number; grade: Grade | null }[];
  groups: CostGroup[] | null;
};

/** One row of GET /api/wallets/{id}/swaps. */
export type Swap = {
  id: number; signature: string; at: string; slot: number; mint: string; symbol: string | null; side: 'buy' | 'sell';
  size_sol: number | null; size_usd: number | null; token_amount: number; quote: string; price_unit: string;
  venue: string | null; router: string | null; route_label: string | null;
  /** The trading app this trade paid a fee to; null for direct or unknown */
  app?: string | null;
  swap_price: number | null; fair_price: number | null;
  cost_bps: number | null; cost_bps_lo: number | null; cost_bps_hi: number | null; cost_sol: number | null; cost_usd: number | null;
  impact_bps: number | null; timing_bps: number | null; fees_bps: number | null; impact_timing_joined: boolean;
  grade: Grade | 'none' | null;
  /** How exact the market price is in time; null when the trade has none */
  price_exact?: Exact | null;
  status: 'priced' | 'left_out' | 'pending' | string;
  left_out_reason: string | null; left_out_words: string | null; estimated_bps: number | null;
};

export type TradePoint = { trade_id: string; at: string; block_number: number; side: string; size_sol: number | null; price: number; cost_bps?: number; tx_hash_short: string };

/** GET /api/wallets/{id}/swaps/{sig}: one trade, how it was priced, and what it is compared with. */
export type SwapDetail = {
  swap: Swap;
  pool: { address: string; name: string | null; dex: string | null; reserve_usd: number | null; source: string | null; multi_pool: boolean } | null;
  grade_line: string; grade_reason: string; method: string | null;
  arrival: { trade_id: string; at: string; price: number; gap_s: number | null; block_number: number } | null;
  split: { impact_bps: number | null; timing_bps: number | null; fees_bps: number | null; total_bps: number | null; impact_sol: number; timing_sol: number; fees_sol: number; total_sol: number; joined: boolean } | null;
  fees: { kind: 'bot' | 'tip' | 'network' | 'priority' | string; source?: string; lamports: number; sol: number; bps: number | null }[];
  pool_fee_note: string;
  comparables: TradePoint[]; median_bps: number | null; mad_bps: number | null;
  series: TradePoint[]; band: { lo: number; hi: number } | null;
  other_pools: { address: string; name: string | null; dex: string | null; cost_bps: number; trades_in_minute: number }[];
  other_pools_note: string;
  snapshots: { hash: string; url: string; fetched_at: string; source: string }[];
  explorer: { tx: string; token: string; pool?: string };
};

/** GET /api/wallets/{id}/tokens/{mint}: one token's trades and costs in the period. */
export type TokenView = {
  mint: string; symbol: string | null; name: string | null; trades: number; buys: number; sells: number; first_at: string; last_at: string;
  /** Tare reads older trades of the token, from before the stored history of the wallet */
  reading_back?: boolean;
  totals: CostTotals;
  position: { state: string; qty: number; cost_usd: number | null; realised_usd: number | null; mark_usd: number | null } | null;
  price_move: { from: string; to: string; price_from_usd: number; price_to_usd: number; pct: number; words: string } | null;
  data_source: string;
  /** the hourly market price in SOL over the period, when Tare holds candles for the main pool of the token */
  series?: { at: string; price_sol: number }[];
  /** what the page calls it: the symbol, else the name, else "Unnamed token Gt9b…EeAp" */
  label: string;
  links: { explorer: string; geckoterminal: string };
  /** all trades of the token in the report, for any period. trades is 0 when none is in the period. */
  ever: { trades: number; first_at: string | null; last_at: string | null };
};
