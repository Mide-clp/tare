/**
 * Ready for bigger trades?: the API shape (core/internal/api/ready.go) and the help each check opens. The server
 * works every check out from what Tare already stored and writes its words; the page asks CoinGecko for nothing.
 */
import { api, seg } from '../../lib/api';
import type { HelpKey } from '../../lib/copy/help';

export type CheckKey = 'history' | 'checked' | 'usual' | 'size' | 'estimate' | 'limits' | 'exits' | 'moves';
export type Check = {
  n: number; key: CheckKey;
  /** the block's name, the start of `name` */
  short: string;
  /** what it takes, in full */
  name: string;
  met: boolean;
  /** false: Tare could not work it out, so it reads not yet */
  known: boolean;
  has: string; value: number | null; needs: string; reason: string;
  /** the page that helps, and the button to it */
  href: string; action: string;
};
export type Ready = {
  range: { from: string; to: string };
  size_sol: number; sizes: number[]; checks: Check[]; met: number; total: number; ready: boolean;
  you: boolean; note: string;
};

const withQ = (path: string, q: string) => (q ? `${path}${path.includes('?') ? '&' : '?'}${q}` : path);
/** size null: the server asks about the step above the wallet's own largest trade. */
export const getReady = (id: string, size: number | null, q = '', signal?: AbortSignal) =>
  api.get<Ready>(withQ(`/api/wallets/${seg(id)}/ready${size ? `?size=${size}` : ''}`, q), { signal });

/** Each check's help, by key: the designer's sentence for its full name. */
export const HELP_OF: Record<CheckKey, HelpKey> = {
  history: 'A month of trading history',
  checked: 'At least 100 trades with a market price',
  usual: 'Your usual trades cost under 1.5%',
  size: 'ready:Trades of this size cost under 2%',
  estimate: 'Made one planned trade in your own wallet, and it landed near its estimate',
  limits: 'No trades over your limits for 14 days',
  exits: 'An exit plan for every token held',
  moves: 'No unexpected moves left open',
};
