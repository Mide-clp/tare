/**
 * Where the data comes from: the user's view of the sources (GET /api/sources, core/internal/api/server.go `sources`)
 * and the two checks of one report against CoinGecko (GET /api/wallets/{id}/cross-check, cross.go; GET
 * /api/wallets/{id}/pnl-check, pnl.go). Users never see call counts, credits, hosts or versions: those are on Admin.
 */
import { zoneName } from '../wallet/data';
export type Source = { name: string; kind: 'coingecko' | 'rpc' | string; provides: string; last_read: string | null; ok: boolean };
export type Sources = {
  sources: Source[];
  cross_check: { status: string; reason: string };
  pnl_check: { status: string; reason: string };
  data_label: string | null;
};

export type CrossRow = { signature: string; at: string; token: string; detail: string };
export type Cross = {
  status: 'done' | 'pending' | 'not_in_recording' | 'unavailable' | string;
  checked_at: string | null; note: string; data_source: string; words?: string;
  /** In trades, as every other page counts them: Tare's trades, those whose transaction CoinGecko lists, the ones only
   *  CoinGecko lists, and CoinGecko's list in trades (both plus its own). `words` is the one headline with both sides. */
  found_by_tare?: number; found_by_coingecko?: number; both?: number; agree_pct?: number; trades?: number; only_coingecko_count?: number;
  only_tare?: CrossRow[]; only_coingecko?: CrossRow[];
};

export type PnlToken = {
  mint: string; symbol: string | null; tare_buys: number; tare_sells: number; tare_realised_usd: number | null; tare_state: string | null;
  coingecko_buys: number | null; coingecko_sells: number | null; coingecko_realised_usd: number | null;
  comparable: boolean; why?: string; gap_usd?: number; gap_pct?: number | null; marked: boolean;
};
export type PnlCheck = {
  status: 'done' | 'pending' | 'not_in_recording' | 'unavailable' | string;
  checked_at: string | null; note: string; data_source: string; words?: string;
  totals?: { tokens: number; tare_realised_usd: number; coingecko_realised_usd: number; gap_pct: number | null; marked: number };
  tokens?: PnlToken[];
};

/** What each kind of source gives, in the user's words (the prototype's labels; the sentence under it is the API's). */
export const KIND: Record<string, { what: string; icon: 'chart-line' | 'wallet' | 'database' }> = {
  coingecko: { what: 'Prices', icon: 'chart-line' },
  rpc: { what: 'Your trades', icon: 'wallet' },
};
export const kindOf = (k: string) => KIND[k] ?? { what: 'Data', icon: 'database' as const };

/** A source's name in running text: "CoinGecko API" reads as "CoinGecko". */
export const plainName = (n: string) => n.replace(/\s+API$/i, '');

/** When something was last read, in the reader's time zone, named (HANDOFF 5 Dec, E5): "17:31 UTC+1" today, else
 *  "3 December 2026, 17:31 UTC+1". */
export function readAt(iso: string | null | undefined): string {
  if (!iso) return 'Not read yet';
  const d = new Date(iso), now = new Date();
  const hm = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')} ${zoneName()}`;
  const same = d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate();
  if (same) return hm;
  const M = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  return `${d.getDate()} ${M[d.getMonth()]} ${d.getFullYear()}, ${hm}`;
}
