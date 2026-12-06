/**
 * What Check a wallet and Account share about reports: the address check as you type, the words and glyph for a
 * report's status, the user's allowance, and a small cache of each report's cost (GET /api/wallets/{id}/costs, its
 * totals), because the wallet list (GET /api/wallets) carries no cost of its own yet.
 */
import { api, seg, type Allowance, type Me, type Wallet } from '../../lib/api';
import type { IconName } from '../../lib/components/Icon.svelte';
import { plural, short } from '../../lib/format';

const B58 = /^[1-9A-HJ-NP-Za-km-z]+$/;

/** The field's check as you type: base58, 32 to 44 characters. ok is null while the field is empty. */
export function checkAddress(raw: string): { ok: boolean | null; words: string } {
  const v = raw.trim();
  if (!v) return { ok: null, words: '' };
  if (!B58.test(v)) return { ok: false, words: 'That does not look like a Solana address. Check it was copied whole.' };
  if (v.length < 32) return { ok: false, words: `${v.length} characters so far. A Solana address has 32 to 44.` };
  if (v.length > 44) return { ok: false, words: `${v.length} characters. A Solana address has 32 to 44, so this may be a signature, not an address.` };
  return { ok: true, words: 'Looks like a wallet address.' };
}

/** A report is still being made. */
export const working = (w: Pick<Wallet, 'status'>) => w.status === 'queued' || w.status === 'reading' || w.status === 'pricing';

export type StatusLook = { tone: 'ok' | 'warning' | 'danger' | 'muted'; icon: IconName; word: string };
/** A report's status as a chip: colour, glyph and word. */
export function statusLook(w: Pick<Wallet, 'status' | 'queue_position'> & Partial<Pick<Wallet, 'swaps_found' | 'swaps_waiting' | 'resume_at'>>): StatusLook {
  // stopped at a day's limit with trades waiting: a report, part of it still to come
  if (w.status === 'ready' && w.resume_at && (w.swaps_waiting ?? 0) > 0) return { tone: 'warning', icon: 'clock', word: 'Partly checked' };
  switch (w.status) {
    // a wallet with no trades is done, not "ready": there is no report to promise
    case 'ready': return { tone: 'ok', icon: 'check', word: w.swaps_found === 0 ? 'Done' : 'Ready' };
    case 'queued': return { tone: 'muted', icon: 'pause', word: w.queue_position ? `In line, ${w.queue_position} ahead` : 'Up next' };
    case 'reading': return { tone: 'muted', icon: 'loader-circle', word: 'Reading' };
    case 'pricing': return { tone: 'muted', icon: 'loader-circle', word: 'Checking prices' };
    case 'error': return { tone: 'danger', icon: 'octagon-x', word: 'Could not read' };
    default: return { tone: 'muted', icon: 'minus', word: w.status };
  }
}

/** Who can open a report, as a chip. */
export function standing(w: Pick<Wallet, 'private'>): StatusLook & { title: string } {
  if (w.private) return { tone: 'muted', icon: 'lock', word: 'Private', title: 'Only you, and anyone you send a link to' };
  return { tone: 'warning', icon: 'eye', word: 'Public', title: 'Anyone who pastes this address into Tare can open its report' };
}

/** The name a report goes by: its label, else its short address (render in .mono when it is the address). */
export const nameOf = (w: Pick<Wallet, 'label' | 'address'>) => w.label || short(w.address);

/** The allowance that is used up now, the day's first. */
export function cappedBy(me: Me | null): Allowance | null {
  const a = me?.allowances ?? [];
  return a.find((x) => x.kind === 'report_day' && x.used >= x.limit) ?? a.find((x) => x.kind === 'report_hour' && x.used >= x.limit) ?? null;
}

/** "3 an hour and 10 a day" from the allowances. */
export function allowanceWords(me: Me | null): string {
  const a = me?.allowances ?? [];
  const h = a.find((x) => x.kind === 'report_hour'), d = a.find((x) => x.kind === 'report_day');
  const parts = [h ? `${h.limit} an hour` : '', d ? `${d.limit} a day` : ''].filter(Boolean);
  return parts.join(' and ');
}

/** Wallets left in an allowance window. */
export const left = (a: Allowance | undefined) => (a ? Math.max(0, a.limit - a.used) : null);

/** "an hour", "a day", else "3 hours" from window_s. */
export function windowWords(s: number): string {
  if (s === 3600) return 'an hour';
  if (s === 86400) return 'a day';
  return s % 86400 === 0 ? plural(s / 86400, 'day') : plural(Math.round(s / 3600), 'hour');
}

/** The cost totals of one report (GET /api/wallets/{id}/costs). */
export type CostTotals = {
  swaps: number; priced: number; left_out: number; pending: number;
  cost_sol: number | null; cost_usd: number | null; cost_bps: number | null; median_bps: number | null; volume_sol: number | null;
  impact_sol: number | null; timing_sol: number | null; fees_sol: number | null; impact_timing_joined_sol: number | null;
};
export type SizeBand = { band: string; lo: number; hi: number | null; n: number; cost_sol: number; median_bps: number | null };
export type Costs = { totals: CostTotals; by_size: SizeBand[]; range: { from: string; to: string }; wallet: Wallet };

const cache = new Map<string, Promise<Costs>>();
/** One report's costs, asked once per report and status (a report that finishes is asked again). */
export function costsOf(w: Pick<Wallet, 'id' | 'status' | 'updated_at'>): Promise<Costs> {
  const key = `${w.id}:${w.status}:${w.updated_at}`;
  let p = cache.get(key);
  if (!p) {
    p = api.get<Costs>(`/api/wallets/${seg(w.id)}/costs`);
    p.catch(() => cache.delete(key));
    cache.set(key, p);
  }
  return p;
}

/** A size band in words, without the API's dash: "0.5 to 2 SOL", "under 0.5 SOL", "20 SOL and over". */
export function bandWords(b: Pick<SizeBand, 'lo' | 'hi'>): string {
  if (b.hi == null) return `${b.lo} SOL and over`;
  if (!b.lo) return `under ${b.hi} SOL`;
  return `${b.lo} to ${b.hi} SOL`;
}
