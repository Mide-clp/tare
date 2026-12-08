/**
 * The words for a report with no buy matched to a sale. Either nothing was sold, or Tare could not follow the trades
 * (sold with no buy in the dates, or one token traded for another). Never write "bought 0 times".
 */
import { num, plural } from '../../lib/format';

type T = { open?: { buys: number }[] | null; totals: { unknown: number; unknown_trades: number } };

/** waiting: trades with prices that Tare still checks. If there are any, the body says so in place of "ready now". */
export function noSaleWords(trips: T | null | undefined, you: boolean, dates = '', waiting = 0): { head: string; body: string } {
  const nb = (trips?.open ?? []).reduce((a, o) => a + o.buys, 0);
  const when = dates ? `, ${dates}` : '';
  if (nb > 0) return {
    head: `Nothing sold yet${when}.`,
    body: `${you ? 'You' : 'This wallet'} bought ${nb === 1 ? 'once' : `${num(nb)} times`} and ${you ? 'have' : 'has'} not sold any of it yet, so there is nothing made or lost to show. ${waiting > 0 ? `Tare is still checking ${plural(waiting, 'trade')}.` : 'What those buys cost is ready now.'}`,
  };
  const u = trips?.totals.unknown ?? 0, ut = trips?.totals.unknown_trades ?? 0;
  if (u > 0) return {
    head: `Nothing made or lost to show${when}.`,
    body: `Tare found ${plural(ut, 'trade')} in ${plural(u, 'token')}, but no buy it could match with its sale. Each was sold with no buy in these dates, sold past what was bought, or traded for another token. What those trades cost is ready now.`,
  };
  return { head: `Nothing made or lost to show${when}.`, body: 'No buy in these dates has been matched with a sale yet. What the trades cost is ready now.' };
}
