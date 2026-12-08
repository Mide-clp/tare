/**
 * The API client: small typed fetch wrappers over the JSON of the Go app (core/internal/api/server.go).
 *
 * - Same origin only. Every call goes to /api on the host of this page, with the session cookie
 *   (credentials: 'same-origin'). The server refuses writes from another Origin. Do not point this at another host.
 * - Writes send Content-Type: application/json. The server refuses other types with 415.
 * - A failed call throws ApiError. Its message is the plain `error` text from the API, if the API sent one.
 *   Else it is a plain sentence for the status (401, 403, 404, 409, 429, 5xx, no answer).
 *   Show err.message to the user as it is.
 *
 * Screens call the typed helpers below (getStatus, getWallets...), or api.get<T>(path) for other routes.
 * - On a share link (/r/<report>?share=<token>), each call for that report adds share=<token>.
 *   Then the API lets a person with no account read it. The router calls setShare once.
 *   Use withShare for plain links, for example a CSV download.
 */

export class ApiError extends Error {
  /** HTTP status; 0 when the server did not answer. */
  readonly status: number;
  /** The API's machine code (e.g. "not_found", "rate_limited"), when it sent one. */
  readonly code: string | null;
  /** Seconds to wait before trying again (429). */
  readonly retryAfter: number | null;
  /** For a 429 on new wallets: "busy" when Tare used its full daily allowance; "yours" when this person used theirs. */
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
/** Sets the share link that opened this page. The router calls it once, at load. */
export function setShare(s: ShareLink | null) { share = s; }
/** Adds share=<token> to a path for the shared report (/api/wallets/<that id>...). Other paths stay as they are. */
export function withShare(path: string): string {
  if (!share) return path;
  const m = /^\/api\/wallets\/([^/?#]+)(?=[/?#]|$)/.exec(path);
  if (!m) return path;
  let id = m[1];
  try { id = decodeURIComponent(id); } catch { /* keep the id as written */ }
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

// ---- shapes (the API contract in core/internal/api) --------------------------------------------------------------

/** GET /api/status: what any user may see about the service. */
export type Status = {
  /** Tare waits for its keys. The only page is Setup, and needs names the missing keys. */
  setup?: boolean;
  needs?: string[];
  /** Which keys are set, yes or no. It never gives their values. */
  keys?: { coingecko: boolean; solana_rpc: boolean };
  /** Paused for all users by a service-wide switch. */
  stopped: boolean;
  signed_in: boolean;
  /** Practice mode: Plan a trade builds and checks an order, but never opens the wallet. Always on for a visitor. */
  practice: boolean;
  public_mode: boolean;
  can_add_wallet: boolean;
  last_read: string | null;
};

export type Allowance = { kind: 'report_hour' | 'report_day' | string; limit: number; used: number; window_s: number };

/** GET /api/me: who asks. This is a visitor until they sign in. */
export type Me = {
  signed_in: boolean;
  address: string | null;
  addresses: string[];
  /** Practice mode (see Status.practice). */
  practice: boolean;
  /** The last period this person chose (7d, 1m, 3m, 6m, 1y). The account keeps it. */
  period?: string;
  reports: number;
  calls_today: number;
  allowances: Allowance[];
  max_txs_per_report: number;
  price_lookups_per_report: number;
};

/** One report on a wallet that Tare read. id is the token of the report. */
export type Wallet = {
  id: string;
  address: string;
  label: string | null;
  public: boolean;
  private: boolean;
  /** the caller checked it, so it is in their list */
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
  /** not priced, because the report used all its CoinGecko calls (the allowance of a visitor) */
  swaps_unchecked: number;
  /** under 0.01 SOL, too small to measure */
  swaps_too_small: number;
  /** read, waiting to be checked */
  swaps_waiting?: number;
  /** set when a report stops at a daily limit. From this time, the report checks its waiting trades itself. */
  resume_at?: string | null;
  max_txs: number;
  window_from: string | null;
  window_to: string | null;
  /** the start of the longest period asked for. window_from is later when the stored history is shorter. */
  want_from?: string | null;
  /** older history is being read for a longer period */
  extending?: boolean;
  /** how far back the stored transactions go */
  read_back_to?: string | null;
  /** during a read: the date the read goes back to, and the approximate seconds left */
  read_to?: string | null;
  eta_s?: number | null;
  /** the price after each buy, for Exits: buys older than 24 hours, the number priced, and if pricing runs now */
  buy_prices?: { total: number; done: number; running: boolean };
  /** why a report with resume_at stopped for the day: its own call share, or the daily calls for all reports.
   *  paused_calls is its calls that day. */
  paused_why?: 'wallet' | 'day' | 'retry' | null;
  paused_calls?: number | null;
  /** the daily price calls for one wallet */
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
/** Keeps the chosen period with the signed-in person's account. */
export const setMyPeriod = (period: string) => api.put<Me>('/api/me/period', { period });
/** Asks for a report that covers a longer period. Tare reads only the missing older history. */
export const reachWallet = (id: string, period: string) => api.post<{ asked: boolean }>(`/api/wallets/${seg(id)}/reach`, { period });

/** Turns practice mode on or off. Off needs confirm: the person said yes in a dialog. */
export const setPractice = (on: boolean, confirm = false) => api.put<Me>('/api/me/practice', { on, confirm });

/** The kind of a Solana address: a token, a wallet, or '' when Tare cannot tell (GET /api/address/{address}/kind).
 *  It asks once for each address. */
const kinds = new Map<string, Promise<'token' | 'wallet' | ''>>();
export function addressKind(address: string): Promise<'token' | 'wallet' | ''> {
  let k = kinds.get(address);
  if (!k) {
    k = api.get<{ kind: 'token' | 'wallet' | '' }>(`/api/address/${encodeURIComponent(address)}/kind`).then((r) => r.kind, () => '' as const);
    kinds.set(address, k);
  }
  return k;
}
