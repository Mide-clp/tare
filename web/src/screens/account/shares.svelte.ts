/**
 * Share links made on this visit. POST /api/wallets/{id}/share answers {token, url, expires_at} once; the API has no
 * list of a user's links yet, so Account keeps the ones made here (in memory, never stored) to show, copy and turn off
 * with DELETE /api/wallets/{id}/share/{token}.
 */
import { api, seg, type Wallet } from '../../lib/api';

export type ShareLink = { walletId: string; name: string; token: string; url: string; madeAt: string; off: boolean };

class Shares {
  made = $state<ShareLink[]>([]);

  async make(w: Wallet, name: string): Promise<ShareLink> {
    const r = await api.post<{ token: string; url: string; expires_at: string | null }>(`/api/wallets/${seg(w.id)}/share`);
    const link: ShareLink = { walletId: w.id, name, token: r.token, url: new URL(r.url, location.origin).href, madeAt: new Date().toISOString(), off: false };
    this.made = [link, ...this.made];
    return link;
  }

  async turnOff(link: ShareLink): Promise<void> {
    await api.del(`/api/wallets/${seg(link.walletId)}/share/${seg(link.token)}`);
    this.made = this.made.map((l) => (l.token === link.token ? { ...l, off: true } : l));
  }

  forget() { this.made = []; }
}

export const shares = new Shares();

/** Copies text; true when the browser allowed it. */
export async function copy(text: string): Promise<boolean> {
  try { await navigator.clipboard.writeText(text); return true; } catch { return false; }
}
