/**
 * Tare's API client: small typed fetch wrappers over the Go app's JSON (core/internal/api/server.go).
 *
 * - Same origin only: every call goes to /api on this page's own host, with the session cookie (credentials:
 *   'same-origin'). The server refuses writes whose Origin is another site, so never point this at another host.
 * - Writes send Content-Type: application/json (the server refuses anything else with 415).
 * - A failed call throws ApiError, whose message is the API's own plain `error` words when it sent them, else a
 *   plain sentence for the status (401, 403, 404, 409, 429, 5xx, no answer). Show err.message to the user as is.
 *
 * Screens call the typed helpers below (getStatus, getWallets...) or api.get<T>(path) for routes not wrapped yet.
 * - Opened through a share link (/r/<report>?share=<token>), every call for that report carries share=<token>, so
 *   the API lets someone without an account read it (setShare, called once by the router; withShare for plain links
 *   such as a CSV download).
 */

export class ApiError extends Error {
  /** HTTP status; 0 when the server did not answer. */
  readonly status: number;
  /** The API's machine code (e.g. "not_found", "rate_limited"), when it sent one. */
  readonly code: string | null;
  /** Seconds to wait before trying again (429). */
  readonly retryAfter: number | null;
  /** For a 429 on new wallets: "busy" when Tare as a whole has read all it may today, "yours" for this person's own allowance. */
  readonly why: string | null;
  constructor(message: string, status: number, code: string | null = null, retryAfter: number | null = null, why: string | null = null) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.retryAfter = retryAfter;
    this.why = why;
  }
}

const WORDS: Record<number, string> = {
  400: 'That did not work. Reload the page, then try again.',
  401: 'Sign in to do this.',
  403: "Only the owner of this wallet's report can do this. Sign in with that wallet.",
  404: 'There is nothing at this address.',
  409: 'That cannot be done right now.',
  415: 'That did not work. Reload the page, then try again.',
  429: 'You can try again in a minute.',
};
const wordsFor = (status: number) => WORDS[status] ?? (status >= 500 ? 'Tare is not answering right now. Try again in a minute.' : 'That did not work. Try again.');

// ---- share links -----------------------------------------------------------------------------------------------

export type ShareLink = { wallet: string; token: string };
let share: ShareLink | null = null;
/** The share link this page was opened through (the router calls it once, at load). */
export function setShare(s: ShareLink | null) { share = s; }
/** A path with share=<token> added when it is about the shared report (/api/wallets/<that id>...); else as given. */
export function withShare(path: string): string {
  if (!share) return path;
  const m = /^\/api\/wallets\/([^/?#]+)(?=[/?#]|$)/.exec(path);
  if (!m) return path;
  let id = m[1];
  try { id = decodeURIComponent(id); } catch { /* as written */ }
  if (id !== share.wallet || /[?&]share=/.test(path)) return path;
  return `${path}${path.includes('?') ? '&' : '?'}share=${encodeURIComponent(share.token)}`;
}

type Method = 'GET' | 'POST' | 'PUT' | 'DELETE';
export type RequestOptions = { signal?: AbortSignal; headers?: Record<string, string> };

async function request<T>(method: Method, path: string, body?: unknown, opt: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json', ...opt.headers };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  let res: Response;
  try {
    res = await fetch(withShare(path), {
      method, headers, credentials: 'same-origin', signal: opt.signal,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    if ((e as Error).name === 'AbortError') throw e;
    throw new ApiError('Tare did not answer. Check your connection, then try again.', 0);
  }
  const text = await res.text();
  let data: unknown = null;
  if (text) { try { data = JSON.parse(text); } catch { data = null; } }
  if (!res.ok) {
    const d = (data ?? {}) as { error?: string; code?: string; retry_after_s?: number; why?: string };
    const retry = d.retry_after_s ?? (Number(res.headers.get('Retry-After')) || null);
    throw new ApiError(d.error || wordsFor(res.status), res.status, d.code ?? null, retry, d.why ?? null);
  }
  return data as T;
}

export const api = {
  get: <T>(path: string, opt?: RequestOptions) => request<T>('GET', path, undefined, opt),
  post: <T>(path: string, body?: unknown, opt?: RequestOptions) => request<T>('POST', path, body ?? {}, opt),
  put: <T>(path: string, body?: unknown, opt?: RequestOptions) => request<T>('PUT', path, body ?? {}, opt),
  del: <T>(path: string, opt?: RequestOptions) => request<T>('DELETE', path, undefined, opt),
};

/** A path segment, escaped. */
export const seg = (s: string | number) => encodeURIComponent(String(s));

// ---- shapes (the API contract as of core/internal/api; extend as screens need more) ----------------------------

/** GET /api/status: what any user may see about the service. */
export type Status = {
  /** Tare is waiting for its keys: the only page is Setup, naming them (needs). */
  setup?: boolean;
  needs?: string[];
  /** Which keys are set, yes or no (never their values). */
  keys?: { coingecko: boolean; solana_rpc: boolean };
  /** Paused for everyone (the operator's switch). */
  stopped: boolean;
  signed_in: boolean;
  /** Practice mode: Plan a trade builds and checks an order but never opens the wallet (always on for a visitor). */
  practice: boolean;
  public_mode: boolean;
  can_add_wallet: boolean;
  last_read: string | null;
};

export type Allowance = { kind: 'report_hour' | 'report_day' | string; limit: number; used: number; window_s: number };

/** GET /api/me: who is asking (a visitor until signed in). */
export type Me = {
  signed_in: boolean;
  address: string | null;
  addresses: string[];
  /** Practice mode (see Status.practice). */
  practice: boolean;
  /** The period this person last chose (7d, 1m, 3m, 6m, 1y), kept with the account. */
  period?: string;
  reports: number;
  calls_today: number;
  allowances: Allowance[];
  max_txs_per_report: number;
  price_lookups_per_report: number;
};

/** One report (a wallet Tare read). id is the report's token. */
export type Wallet = {
  id: string;
  address: string;
  label: string | null;
  public: boolean;
  private: boolean;
  /** the caller checked it: it is in their list */
  yours: boolean;
  /** the signed-in caller chose to keep it in their account */
  saved?: boolean;
  can_make_private: boolean;
  status: 'queued' | 'reading' | 'pricing' | 'ready' | 'error' | string;
  status_note: string | null;
  queue_position: number | null;
  txs_read: number;
  txs_total: number;
  swaps_found: number;
  swaps_priced: number;
  /** not priced: the report used its CoinGecko calls (a visitor's allowance) */
  swaps_unchecked: number;
  /** under 0.01 SOL, too small to measure */
  swaps_too_small: number;
  /** read, waiting to be checked */
  swaps_waiting?: number;
  /** set on a report that stopped at a day's limit: its waiting trades are checked from then on, by itself */
  resume_at?: string | null;
  max_txs: number;
  window_from: string | null;
  window_to: string | null;
  /** the start of the longest period asked for; window_from is later when the stored history is shorter */
  want_from?: string | null;
  /** older history is being read for a longer period */
  extending?: boolean;
  /** how far back the stored transactions go */
  read_back_to?: string | null;
  /** while the wallet is read: the date the read goes back to, and about how many seconds it has left */
  read_to?: string | null;
  eta_s?: number | null;
  /** the price after each buy (What exit would have suited you): buys whose 24 hours have passed, how many are priced, and whether they are being priced now */
  buy_prices?: { total: number; done: number; running: boolean };
  /** why a report with resume_at stopped for the day: its own share of calls, or the day's calls for every report; and its calls that day */
  paused_why?: 'wallet' | 'day' | 'retry' | null;
  paused_calls?: number | null;
  /** one wallet's price calls a day */
  calls_cap?: number;
  created_at: string;
  updated_at: string;
};

export type Rows<T> = { rows: T[]; total: number };

// The report shapes (summary, costs, swaps, one swap, one token) live in types.ts.
export type * from './types';

// ---- shell calls ----------------------------------------------------------------------------------------------

export const getStatus = (o?: RequestOptions) => api.get<Status>('/api/status', o);
export const getMe = (o?: RequestOptions) => api.get<Me>('/api/me', o);
export const getWallets = (o?: RequestOptions) => api.get<Rows<Wallet>>('/api/wallets', o);
export const getWallet = (id: string, o?: RequestOptions) => api.get<Wallet>(`/api/wallets/${seg(id)}`, o);

/** POST /api/auth/nonce: the message the wallet signs (it names the address, a nonce and its expiry). */
export const authNonce = (address: string) => api.post<{ nonce: string; message: string }>('/api/auth/nonce', { address });
/** POST /api/auth/verify: signature is base58. Starts the session cookie and answers with /api/me. */
export const authVerify = (address: string, message: string, signature: string) =>
  api.post<Me>('/api/auth/verify', { address, message, signature });
export const signOut = () => api.del<{ signed_in: false }>('/api/auth');
/** The user's own stop switch: Tare builds and signs nothing for them while it is on. */
/** Keeps the chosen period with the signed-in person's account. */
export const setMyPeriod = (period: string) => api.put<Me>('/api/me/period', { period });
/** Asks for a report that covers a longer period; only the missing older history is read. */
export const reachWallet = (id: string, period: string) => api.post<{ asked: boolean }>(`/api/wallets/${seg(id)}/reach`, { period });

/** Turns practice mode on or off; off needs confirm (the person said yes in a dialog). */
export const setPractice = (on: boolean, confirm = false) => api.put<Me>('/api/me/practice', { on, confirm });

/** What a Solana address is: a token, a wallet, or '' when Tare cannot tell (GET /api/address/{address}/kind). Asked once per address. */
const kinds = new Map<string, Promise<'token' | 'wallet' | ''>>();
export function addressKind(address: string): Promise<'token' | 'wallet' | ''> {
  let k = kinds.get(address);
  if (!k) {
    k = api.get<{ kind: 'token' | 'wallet' | '' }>(`/api/address/${encodeURIComponent(address)}/kind`).then((r) => r.kind, () => '' as const);
    kinds.set(address, k);
  }
  return k;
}
