/**
 * The shell's reactive state: /api/status, /api/me and /api/wallets, the report the user is looking at, and whether
 * the operator's token works. Read it anywhere (`session.status`, `session.me`, `session.wallet`); call
 * `session.refresh()` after anything that changes who is signed in or which reports they hold.
 */
import { admin, ApiError, getMe, getStatus, getWallet, getWallets, type Me, type Status, type Wallet } from './api';
import { router } from './router.svelte';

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
  /** Kept on this browser: the report last picked, used when the address names none. */
  private stored = $state<string | null>(read(WALLET_KEY));
  /** The report in view: the address's wallet=, else a share link's report, else the one last picked. */
  get walletId(): string | null { return router.carry.wallet ?? router.share?.wallet ?? this.stored; }
  /** The person opened a share link (/r/<report>?share=<token>): that report is read only, nothing of theirs is shown. */
  readonly shared = !!router.share;
  /** The API's words when the share link's report did not open (turned off, or never made); null when it did. */
  shareError = $state<string | null>(null);

  /** Tare is waiting for its keys: only the setup page shows. */
  readonly setup = $derived(!!this.status?.setup);
  readonly signedIn = $derived(!!this.me?.signed_in);
  /** This user's own stop switch is on. */
  /** Practice mode: Plan a trade never opens the wallet. On for a visitor and by default. */
  readonly practice = $derived(this.me?.practice ?? this.status?.practice ?? true);
  /** The report wallet pages show, once the list is in. */
  readonly wallet = $derived<Wallet | null>(this.pick());

  private pick(): Wallet | null {
    const all = this.wallets;
    if (!all.length) return null;
    const id = this.walletId;
    // The report the address, a share link or this browser names; never another wallet's figures in its place.
    if (id) return all.find((w) => w.id === id || w.address === id) ?? null;
    return all.find((w) => w.yours) ?? all[0];
  }
  /** Nothing is ever being asked for by id: a wallet= that names no report of this visitor is dropped (dropStale). */
  readonly asking = false;
  /** A wallet page with no wallet to show: none pasted or saved, none named in the address (the shell's one
   *  "no wallet yet" state). Not on a share link. */
  readonly none = $derived(this.loaded && !this.wallet && !router.share);

  /** Drops a wallet= in the address or a pick kept on this browser that names no report this visitor has (an old
   *  sample's "demo", a removed report, anything that is not a report id): from the address bar and from storage,
   *  with no error. An address of one of their reports becomes its id. Run once the visitor's list is in, and again whenever the address names another wallet. */
  dropStale() {
    if (router.share) return;
    const find = (x: string) => this.wallets.find((w) => w.id === x || w.address === x);
    const c = router.carry.wallet;
    if (c) { const w = find(c); if (!w) router.setCarry('wallet', null); else if (w.id !== c) router.setCarry('wallet', w.id); }
    if (this.stored && !find(this.stored)) { this.stored = null; try { localStorage.removeItem(WALLET_KEY); } catch { /* not kept */ } }
  }

  /** Switches the report wallet pages show; kept on this browser (not when looking through a share link). */
  useWallet(id: string, known?: Wallet) {
    if (known && !this.wallets.some((w) => w.id === known.id)) this.wallets = [known, ...this.wallets];
    if (!this.shared) { this.stored = id; write(WALLET_KEY, id); }
    router.setCarry('wallet', id);
  }

  async refresh(): Promise<void> {
    const sh = router.share;
    // Waiting for its keys, Tare answers nothing but its status: ask nothing else (the Setup page shows)
    if (!this.status || this.status.setup) {
      try { const s = await getStatus(); if (s.setup) { this.status = s; this.error = null; this.loaded = true; return; } } catch { /* asked again below */ }
    }
    const [st, me, ws, one] = await Promise.allSettled([getStatus(), getMe(), getWallets(), sh ? getWallet(sh.wallet) : Promise.resolve(null)]);
    if (st.status === 'fulfilled') this.status = st.value;
    if (me.status === 'fulfilled') this.me = me.value;
    if (ws.status === 'fulfilled') this.wallets = ws.value.rows;
    // The shared report is not in the visitor's list: add it, so the wallet pages and the switcher show it.
    if (sh) {
      if (one.status === 'fulfilled' && one.value) {
        const w = one.value;
        this.wallets = [w, ...this.wallets.filter((x) => x.id !== w.id)];
        this.shareError = null;
      } else if (one.status === 'rejected') {
        this.shareError = one.reason instanceof ApiError ? one.reason.message : 'This share link did not open.';
      }
    }
    if (ws.status === 'fulfilled') this.dropStale();
    const bad = this.setup ? undefined : [st, me, ws].find((r) => r.status === 'rejected') as PromiseRejectedResult | undefined;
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
  setMe(me: Me) { this.me = me; if (this.status) this.status = { ...this.status, signed_in: me.signed_in, practice: me.practice }; }
}

export const session = new Session();
