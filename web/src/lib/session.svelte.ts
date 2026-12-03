/**
 * The shell's reactive state: /api/status, /api/me and /api/wallets, the report the user is looking at, and whether
 * the operator's token works. Read it anywhere (`session.status`, `session.me`, `session.wallet`); call
 * `session.refresh()` after anything that changes who is signed in or which reports they hold.
 */
import { admin, ApiError, getMe, getStatus, getWallets, type Me, type Status, type Wallet } from './api';

const WALLET_KEY = 'tare.wallet';
const read = (k: string) => { try { return localStorage.getItem(k); } catch { return null; } };
const write = (k: string, v: string) => { try { localStorage.setItem(k, v); } catch { /* not kept */ } };

class Session {
  status = $state<Status | null>(null);
  me = $state<Me | null>(null);
  wallets = $state<Wallet[]>([]);
  /** The first load finished (with or without errors). */
  loaded = $state(false);
  /** A plain sentence when the shell could not load; null when fine. */
  error = $state<string | null>(null);
  /** The operator's token works (GET /api/admin/service answered). */
  isAdmin = $state(false);
  /** The report wallet pages show: a report id ("demo" is the sample). */
  walletId = $state<string | null>(read(WALLET_KEY));

  /** Recorded data: the "Sample data" chip shows. */
  readonly replay = $derived(this.status?.mode === 'replay');
  readonly signedIn = $derived(!!this.me?.signed_in);
  /** This user's own stop switch is on. */
  readonly stopped = $derived(!!(this.me?.stopped ?? this.status?.you_stopped));
  /** The report wallet pages show, once the list is in. */
  readonly wallet = $derived<Wallet | null>(this.pick());

  private pick(): Wallet | null {
    const all = this.wallets;
    if (!all.length) return null;
    return all.find((w) => w.id === this.walletId) ?? all.find((w) => w.yours) ?? all.find((w) => w.demo) ?? all[0];
  }

  /** Switches the report wallet pages show; kept on this browser. */
  useWallet(id: string) {
    this.walletId = id;
    write(WALLET_KEY, id);
  }

  async refresh(): Promise<void> {
    const [st, me, ws] = await Promise.allSettled([getStatus(), getMe(), getWallets()]);
    if (st.status === 'fulfilled') this.status = st.value;
    if (me.status === 'fulfilled') this.me = me.value;
    if (ws.status === 'fulfilled') this.wallets = ws.value.rows;
    const bad = [st, me, ws].find((r) => r.status === 'rejected') as PromiseRejectedResult | undefined;
    this.error = bad ? (bad.reason instanceof ApiError ? bad.reason.message : 'Tare did not answer. Try again.') : null;
    this.loaded = true;
    void this.checkAdmin();
  }

  /** Only the status and the user (after sign-in, sign-out, stop and resume). */
  async refreshMe(): Promise<void> {
    const [st, me] = await Promise.allSettled([getStatus(), getMe()]);
    if (st.status === 'fulfilled') this.status = st.value;
    if (me.status === 'fulfilled') this.me = me.value;
  }

  async checkAdmin(): Promise<void> {
    if (!admin.hasToken()) { this.isAdmin = false; return; }
    try { await admin.get('/api/admin/service'); this.isAdmin = true; }
    catch { this.isAdmin = false; }
  }

  /** Writes a fresh /api/me the API answered with (verify, stop, resume all return it). */
  setMe(me: Me) { this.me = me; if (this.status) this.status = { ...this.status, signed_in: me.signed_in, you_stopped: me.stopped }; }
}

export const session = new Session();
