/**
 * Admin's data, operator only (core/internal/api/server.go adminService, auth.go adminUsage, adminStop, adminBlock).
 * Every call carries the operator's token (lib/api.ts `admin`); anyone else gets 404 from these routes.
 */
import { admin } from '../../lib/api';

export type Endpoint = { path: string; calls: number; last: string | null; errors: number };
export type SourceUse = {
  name: string; kind: 'coingecko' | 'rpc' | string; provides: string; host?: string; last_read: string | null;
  calls_today: number; credits_today?: number; errors_today: number; last_error: string | null; ok: boolean; endpoints: Endpoint[];
};
export type Service = {
  mode: 'live' | 'replay' | string;
  cg: { plan: string | null; calls_today: number; credits_today: number; monthly_limit: number | null; used: number | null; remaining: number | null; analyst: boolean };
  rpc_ok: boolean; rpc_host: string; version: string; stopped: boolean;
  sources: SourceUse[];
  snapshots: { hash: string; url: string; fetched_at: string; source: string }[];
};
export type Usage = {
  users: number; sessions: number; reports: number; working: number; calls_today: number; stopped: boolean;
  top_owners_today: { owner: string; calls: number }[];
};

export const getService = (signal?: AbortSignal) => admin.get<Service>('/api/admin/service', { signal });
export const getUsage = (signal?: AbortSignal) => admin.get<Usage>('/api/admin/usage', { signal });
/** Pause or resume reading and pricing for everyone (the service's own switch). Answers with /api/status. */
export const setPaused = (on: boolean) => admin.post<{ stopped: boolean }>(on ? '/api/admin/stop' : '/api/admin/resume');
export const setBlocked = (address: string, blocked: boolean) => admin.post<{ changed: number }>('/api/admin/block', { address, blocked });

/** Who an owner is, without an address: "user:12", "visitor:<hash>", "ip:<hash>", or "" (the service's own reads). */
export function ownerOf(o: string): { kind: string; id: string; mono: boolean } {
  if (!o) return { kind: 'Tare itself', id: 'The sample and Tare\'s own reads', mono: false };
  const [k, v = ''] = o.split(/:(.*)/s);
  if (k === 'user') return { kind: 'Signed in', id: `User ${v}`, mono: false };
  if (k === 'visitor') return { kind: 'Visitor', id: v.slice(0, 10), mono: true };
  if (k === 'ip') return { kind: 'Network', id: v.slice(0, 10), mono: true };
  return { kind: 'Other', id: o.slice(0, 16), mono: true };
}

/** The source's name for the operator. */
export const sourceName = (k: string) => (k === 'coingecko' ? 'CoinGecko' : k === 'rpc' ? 'Solana node' : k);
