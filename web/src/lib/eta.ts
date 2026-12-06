/**
 * How long a report still takes, one estimate for every page. Measured on a live wallet: 1,000 transactions were read
 * in 5 minutes 18 seconds (0.32 s each) and prices came at about one trade a second after that; the first checked
 * trade showed in 11 to 38 seconds. While reading, the trades still to come are estimated from the share of
 * transactions that were trades so far (one in two before any is read).
 */
import type { Wallet } from './api';

type W = Pick<Wallet, 'status' | 'txs_read' | 'txs_total' | 'swaps_found' | 'swaps_priced'>;

const READ_S = 0.32, PRICE_S = 1.0;

/** Seconds left, or null before the wallet's transaction count is known. */
export function etaSeconds(w: W): number | null {
  if (w.status === 'pricing') return 20 + PRICE_S * Math.max(0, w.swaps_found - w.swaps_priced);
  if (!w.txs_total) return null;
  const left = Math.max(0, w.txs_total - w.txs_read);
  const rate = w.txs_read > 0 ? w.swaps_found / w.txs_read : 0.5;
  const trades = w.swaps_found + rate * left;
  return 20 + READ_S * left + PRICE_S * Math.max(0, trades - w.swaps_priced);
}

const mins = (secs: number) => { const m = Math.max(1, Math.round(secs / 60)); return m === 1 ? 'a minute' : `${m} minutes`; };

/** "Your first trades show in under a minute. The full report takes about 12 minutes." then "About 9 minutes left." */
export function etaWords(w: W): string {
  const s = etaSeconds(w);
  const first = w.status === 'queued' || (w.status === 'reading' && w.swaps_priced === 0);
  if (first) return s == null ? 'Your first trades show in under a minute.' : `Your first trades show in under a minute. The full report takes about ${mins(s)}.`;
  if (s == null) return 'Your first trades are showing.';
  return `About ${mins(s)} left.`;
}
