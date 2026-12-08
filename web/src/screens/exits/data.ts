/**
 * Exits, Plan your next sells: the API shapes (core/internal/api/exits.go, core/internal/exits) and the shared words.
 * Each price comes from the wallet (the SOL of each trade divided by its tokens). The page makes no CoinGecko call.
 */
import { api, seg } from '../../lib/api';
import { num } from '../../lib/format';

export type Step = { at_multiple: number; sell: 'share' | 'stake'; share_pct: number | null };
export type Status = 'FILLED' | 'WAITING' | 'SOLD EARLY' | 'MISSED';
export type Sell = { signature: string; at: string; tokens: number; sol: number; price_sol: number; multiple: number; share_pct: number;
  cost_bps: number | null; step: number; off?: 'early' | 'after' };
export type StepResult = Step & { n: number; planned_pct: number; planned_price_sol: number; status: Status; sold: Sell | null;
  reached_at: string | null; late_min: number | null };
export type Match = { bought: boolean; opened_at: string | null; sold_out_at: string | null; buys: number; bought_tokens: number; bought_sol: number;
  held_tokens: number; avg_price_sol: number; last_multiple: number; last_at: string | null; steps: StepResult[]; sells: Sell[];
  count: Record<Status, number> };
export type Plan = { mint: string; version: number; created_at: string; replaced_at: string | null; steps: Step[]; sentence: string };
export type ExitToken = { mint: string; symbol: string; held: boolean; plan: Plan | null; match: Match };
export type ExitList = { tokens: ExitToken[]; planned: number; count: Record<Status, number>; can_edit: boolean;
  edit_words: string; max_steps: number };
export type ExitOne = { token: ExitToken; history: Plan[]; can_edit: boolean; edit_words: string; max_steps: number };

export const getExits = (id: string, query: string, signal?: AbortSignal) => api.get<ExitList>(`/api/wallets/${seg(id)}/exits${query ? `?${query}` : ''}`, { signal });
export const getExit = (id: string, mint: string, signal?: AbortSignal) => api.get<ExitOne>(`/api/wallets/${seg(id)}/exits/${seg(mint)}`, { signal });
export const putExit = (id: string, mint: string, steps: Step[]) => api.put<ExitOne>(`/api/wallets/${seg(id)}/exits/${seg(mint)}`, { steps });

/** The status words on screen (the help marks explain each). */
export const WORD: Record<Status, string> = { FILLED: 'On plan', 'SOLD EARLY': 'Sold early', MISSED: 'Missed', WAITING: 'Waiting' };
export const TONE: Record<Status, 'ok' | 'warning' | 'muted'> = { FILLED: 'ok', 'SOLD EARLY': 'warning', MISSED: 'warning', WAITING: 'muted' };
export const ICON = { FILLED: 'check', 'SOLD EARLY': 'triangle-alert', MISSED: 'x', WAITING: 'ellipsis' } as const;

/** A multiple: "1.5×", "3×", up to 2 decimals. */
/** A multiple of the buy price: "2×", "0.5×". A value too small to print is "under 0.01×", never "0×". */
export const times = (v: number, d = 2) => (v > 0 && v < 0.5 / 10 ** d ? `under ${num(1 / 10 ** d, d)}×` : `${num(v, d).replace(/\.?0+$/, '')}×`);
/** A share: "25%", "66.7%". */
export const share = (v: number) => `${num(v, Math.abs(v - Math.round(v)) < 0.05 ? 0 : 1)}%`;
/** What a step sells, in words: "25% of what you bought" or "enough to take your stake back". */
export const sellWords = (s: Step, you = true) => (s.sell === 'stake' ? `enough to take ${you ? 'your' : 'its'} stake back` : `${share(s.share_pct ?? 0)} of what ${you ? 'you' : 'it'} bought`);
/** A token price far below 1 SOL: 4 significant figures. */
export function priceSol(x: number | null | undefined): string {
  if (x == null || !Number.isFinite(x) || x <= 0) return '';
  if (x >= 1) return `${num(x, x >= 1000 ? 0 : 2)} SOL`;
  const d = Math.min(12, Math.max(2, 3 - Math.floor(Math.log10(x))));
  return `${x.toFixed(d)} SOL`;
}
/** How late, in words: "on time" under half a minute, then minutes, hours. */
export function lateWords(min: number | null): string {
  if (min == null) return '';
  if (min < 0.5) return 'on time';
  if (min < 90) return `${Math.round(min)} min late`;
  const h = min / 60;
  return h < 48 ? `${num(h, h < 10 ? 1 : 0)} hours late` : `${num(h / 24, 0)} days late`;
}
/** The sum of the plan. A stake step counts 100 / its multiple: the share sold to take the stake back at that price. */
export const plannedPct = (s: Step) => (s.sell === 'stake' ? (s.at_multiple > 0 ? 100 / s.at_multiple : 100) : s.share_pct ?? 0);
