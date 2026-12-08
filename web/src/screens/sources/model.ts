/**
 * Where the data comes from: the user view of the sources (GET /api/sources, core/internal/api/server.go `sources`).
 * Also the two checks of one report against CoinGecko (GET /api/wallets/{id}/cross-check, cross.go;
 * GET /api/wallets/{id}/pnl-check, pnl.go). Users never see call counts, credits, hosts or versions.
 */
import { zoneName } from '../wallet/data';
export type Source = { name: string; kind: 'coingecko' | 'rpc' | string; provides: string; last_read: string | null; ok: boolean };
export type Sources = {
  sources: Source[];
  cross_check: { status: string; reason: string };
  pnl_check: { status: string; reason: string };
};

export type CrossRow = { signature: string; at: string; token: string; detail: string };
export type Cross = {
  status: 'done' | 'pending' | 'unavailable' | string;
  checked_at: string | null; note: string; data_source: string; words?: string;
  /** In trades, counted as on all other pages: the Tare trades, those with a transaction that CoinGecko lists,
   *  those only CoinGecko lists, and the CoinGecko list in trades (both plus its own).
   *  `words` is the one headline with both sides. */
  found_by_tare?: number; found_by_coingecko?: number; both?: number; agree_pct?: number; trades?: number; only_coingecko_count?: number;
  only_tare?: CrossRow[]; only_coingecko?: CrossRow[];
};

export type PnlToken = {
  mint: string; symbol: string | null; tare_buys: number; tare_sells: number; tare_realised_usd: number | null; tare_state: string | null;
  coingecko_buys: number | null; coingecko_sells: number | null; coingecko_realised_usd: number | null;
  comparable: boolean; why?: string; gap_usd?: number; gap_pct?: number | null; marked: boolean;
};
export type PnlCheck = {
  status: 'done' | 'pending' | 'unavailable' | string;
  checked_at: string | null; note: string; data_source: string; words?: string;
  totals?: { tokens: number; tare_realised_usd: number; coingecko_realised_usd: number; gap_pct: number | null; marked: number };
  tokens?: PnlToken[];
};

/** What each kind of source gives, in user words. The sentence under it comes from the API. */
export const KIND: Record<string, { what: string; icon: 'chart-line' | 'wallet' | 'database' }> = {
  coingecko: { what: 'Prices', icon: 'chart-line' },
  rpc: { what: 'Your trades', icon: 'wallet' },
};
export const kindOf = (k: string) => KIND[k] ?? { what: 'Data', icon: 'database' as const };

/** The name of a source in running text: "CoinGecko API" reads as "CoinGecko". */
export const plainName = (n: string) => n.replace(/\s+API$/i, '');

/** The time of the last read, in the local time zone, with its name: "17:31 UTC+1" today,
 *  else "3 December 2026, 17:31 UTC+1". */
export function readAt(iso: string | null | undefined): string {
  if (!iso) return 'Not read yet';
  const d = new Date(iso), now = new Date();
  const hm = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')} ${zoneName()}`;
  const same = d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate();
  if (same) return hm;
  const M = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  return `${d.getDate()} ${M[d.getMonth()]} ${d.getFullYear()}, ${hm}`;
}
