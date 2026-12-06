/**
 * The signed-in user's share links: GET /api/me/shares lists every one, wherever it was made (Account, a wallet's
 * panel, Share this result). POST /api/wallets/{id}/share answers {token, url, expires_at} once, so the address of a
 * link is known only for the ones made on this visit (kept in memory, never stored); the others still show, with how
 * often they were opened, and can be turned off with DELETE /api/me/shares/{id}.
 */
import { api, seg, type Wallet } from '../../lib/api';
import { short } from '../../lib/format';

/** token is the link's id in the list (the start of its fingerprint, never the secret); url only when made here. */
export type ShareLink = { walletId: string; name: string; token: string; url: string | null; madeAt: string; off: boolean; ended: boolean; endsAt: string | null; opens: number };
type Row = { id: string; report_id: string; address: string; label: string | null; made_at: string; opens: number; turned_off: boolean; ends_at: string | null; ended: boolean };

class Shares {
  made = $state<ShareLink[]>([]);
  loaded = $state(false);
  /** the addresses of links made on this visit, by the link's id */
  #urls = new Map<string, string>();

  /** Reads the list again. */
  async load(): Promise<void> {
    const r = await api.get<{ rows: Row[] }>('/api/me/shares');
    this.made = r.rows.map((x) => ({ walletId: x.report_id, name: x.label || short(x.address), token: x.id, url: this.#urls.get(x.id) ?? null,
      madeAt: x.made_at, off: x.turned_off, ended: x.ended, endsAt: x.ends_at, opens: x.opens }));
    this.loaded = true;
  }

  async make(w: Wallet, name: string): Promise<ShareLink> {
    const before = new Set(this.loaded ? this.made.map((l) => l.token) : (await this.load().catch(() => undefined), this.made.map((l) => l.token)));
    const r = await api.post<{ token: string; url: string; expires_at: string | null }>(`/api/wallets/${seg(w.id)}/share`);
    const url = new URL(r.url, location.origin).href;
    await this.load().catch(() => undefined);
    // the new link is the one this wallet did not have a moment ago
    const fresh = this.made.find((l) => l.walletId === w.id && !before.has(l.token));
    if (fresh) {
      this.#urls.set(fresh.token, url);
      this.made = this.made.map((l) => (l.token === fresh.token ? { ...l, url } : l));
      return { ...fresh, url };
    }
    const link: ShareLink = { walletId: w.id, name, token: r.token.slice(0, 8), url, madeAt: new Date().toISOString(), off: false, ended: false, endsAt: r.expires_at, opens: 0 };
    this.made = [link, ...this.made];
    return link;
  }

  async turnOff(link: ShareLink): Promise<void> {
    await api.del(`/api/me/shares/${seg(link.token)}`);
    this.made = this.made.map((l) => (l.token === link.token ? { ...l, off: true } : l));
  }

  forget() { this.made = []; this.loaded = false; this.#urls.clear(); }
}

export const shares = new Shares();

/** Copies text; true when the browser allowed it. */
export async function copy(text: string): Promise<boolean> {
  try { await navigator.clipboard.writeText(text); return true; } catch { return false; }
}
