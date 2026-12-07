/**
 * The period's one result, the headline on Review, Profit and loss, Trades and the share card: sold plus still held,
 * at today's prices (the API's figures.total_sol). One way to print it, so every page reads the same number.
 */
import { MINUS, num, solD, THIN } from './format';

/** "made" or "lost". */
export const madeLost = (v: number) => (v < 0 ? 'lost' : 'made');
/** The amount without its sign, as the headline prints it: "57.46 SOL", "under 0.001 SOL". */
export function headFig(v: number): string {
  const a = Math.abs(v);
  if (a < 1e-9) return `0${THIN}SOL`;
  return a < 0.001 ? `under 0.001${THIN}SOL` : `${num(a, solD(a))}${THIN}SOL`;
}
/** Signed, for a part under the headline: "−43.90 SOL". */
export function signedFig(v: number): string {
  const a = Math.abs(v);
  return `${a < 1e-9 ? '' : v < 0 ? MINUS : '+'}${headFig(v)}`;
}
