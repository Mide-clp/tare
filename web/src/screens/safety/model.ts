/**
 * Check a token's data: GET /api/token-check/{mint} (core/internal/api/tokencheck.go, core/internal/tokencheck).
 * Every sentence comes from the API in the product's words; this file only names shapes, tones and glyphs.
 */
import { zoneName } from '../wallet/data';
import { api, ApiError, seg } from '../../lib/api';
import type { IconName } from '../../lib/components/Icon.svelte';

export type Result = 'passed' | 'warning' | 'failed' | 'not_known';
export type Check = {
  id: string; name: string; group: string; source: 'solana' | 'coingecko'; read_from: string;
  result: Result; word: string; says: string; found: string;
};
export type Pool = { name: string; exchange: string; liquidity_usd: number; volume_24h_usd: number; created_at: string };
export type Report = {
  mint: string; symbol: string; name?: string; kind: string; decimals: number; supply: number; checked_at: string;
  verdict: 'avoid' | 'careful' | 'clear' | 'unknown'; verdict_word: string; sentence: string; tally: string;
  ran: number; total: number; ran_words: string;
  counts: Record<Result, number>; checks: Check[]; groups: { key: string; name: string }[]; pools: Pool[];
  not_yet: number; not_yet_words: string; not_yet_list: string[];
};
export type Reply = { report: Report; cached: boolean; sample: boolean; data_label?: string | null; data_source: string };

/** What went wrong, for the page's states: the API's own words in message. */
export type Trouble = { kind: 'limit' | 'sample' | 'unknown' | 'bad' | 'error'; message: string };

export const getCheck = (mint: string, signal?: AbortSignal) => api.get<Reply>(`/api/token-check/${seg(mint)}`, { signal });

export function troubleOf(e: unknown): Trouble {
  if (!(e instanceof ApiError)) return { kind: 'error', message: 'Tare could not check this token just now. Try again in a minute.' };
  const kind: Trouble['kind'] = e.status === 429 ? 'limit' : e.code === 'sample_only' ? 'sample'
    : e.code === 'no_token' || e.code === 'not_token' ? 'unknown' : e.status === 400 ? 'bad' : 'error';
  return { kind, message: e.message };
}

export const looksLikeMint = (s: string) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(s);

export type Tone = 'ok' | 'warning' | 'danger' | 'muted';
export const TONE: Record<Result, Tone> = { passed: 'ok', warning: 'warning', failed: 'danger', not_known: 'muted' };
export const GLYPH: Record<Result, IconName> = { passed: 'check', warning: 'triangle-alert', failed: 'octagon-x', not_known: 'square-dashed' };
export const VERDICT: Record<Report['verdict'] | 'pending', { tone: Tone; icon: IconName }> = {
  avoid: { tone: 'danger', icon: 'octagon-x' },
  careful: { tone: 'warning', icon: 'triangle-alert' },
  clear: { tone: 'ok', icon: 'check' },
  unknown: { tone: 'muted', icon: 'minus' },
  pending: { tone: 'muted', icon: 'ellipsis' },
};
/** The order of the result words, worst first (the panel's counts, the reasons). */
export const ORDER: Result[] = ['failed', 'warning', 'passed', 'not_known'];

/** "3 Dec 2026, 10:13 UTC+1": in the reader's time zone, named (HANDOFF 5 Dec, E5) */
export function checkedWords(iso: string): string {
  const d = new Date(iso);
  const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getDate()} ${MON[d.getMonth()]} ${d.getFullYear()}, ${p(d.getHours())}:${p(d.getMinutes())} ${zoneName()}`;
}
