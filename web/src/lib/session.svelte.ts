/**
 * The reactive state of the shell: /api/status, /api/me, /api/wallets, and the report in view.
 * Read it anywhere (`session.status`, `session.me`, `session.wallet`).
 * Call `session.refresh()` after a change to who is signed in or to the reports they hold.
 */
import { ApiError, getMe, getStatus, getWallet, getWallets, type Me, type Status, type Wallet } from './api';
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
  /** The report link being opened; until it answers, the page is not "no wallet yet". */
  linking = $state<string | null>(null);
  /** Kept on this browser: the last report picked. It applies when the address names none. */
  private stored = $state<string | null>(read(WALLET_KEY));
  /** The report in view: wallet= in the address, else the report of a share link, else the last one picked. */
  get walletId(): string | null { return router.carry.wallet ?? router.share?.wallet ?? this.stored; }
  /** The person opened a share link (/r/<report>?share=<token>). That report is read only, and none of their own data shows. */
  readonly shared = !!router.share;
  /** The API message when the report of a share link did not open (turned off, or not made); null when it opened. */
  shareError = $state<string | null>(null);
  /** The address named a wallet with no report that opens (a mistyped or removed wallet=). The shell tells this once. */
  unknownWallet = $state<string | null>(null);

  /** Tare waits for its keys, so only the setup page shows. */
  readonly setup = $derived(!!this.status?.setup);
  readonly signedIn = $derived(!!this.me?.signed_in);
  /** The report that wallet pages show, after the list loads. */
  readonly wallet = $derived<Wallet | null>(this.pick());

  private pick(): Wallet | null {
    const all = this.wallets;
    if (!all.length) return null;
    const id = this.walletId;
    // Use the report that the address, a share link or this browser names. Never show figures of another wallet.
    if (id) return all.find((w) => w.id === id || w.address === id) ?? null;
    return all.find((w) => w.yours) ?? all[0];
  }
  /** Always false: dropStale removes a wallet= that names no report of this visitor. */
  readonly asking = false;
  /** A wallet page with no wallet to show: none pasted or saved, none named in the address.
   *  This is the one "no wallet yet" state of the shell. It never applies on a share link. */
  readonly none = $derived(this.loaded && !this.wallet && !router.share && !this.linking);

  /** Opens a wallet= in the address that is not among this visitor's reports (a report's link), and removes it
   *  when it names no report at all: "demo", a removed report, any value that is not a report id.
   *  An address of one of their reports changes to its id.
   *  Run it when the list of the visitor loads, and again when the address names another wallet. */
  dropStale() {
    if (router.share) return;
    const find = (x: string) => this.wallets.find((w) => w.id === x || w.address === x);
    const c = router.carry.wallet;
    if (c) { const w = find(c); if (!w) void this.openLink(c); else if (w.id !== c) router.setCarry('wallet', w.id); }
    if (this.stored && !find(this.stored)) { this.stored = null; try { localStorage.removeItem(WALLET_KEY); } catch { /* not kept */ } }
  }

  /** A report's link (wallet=<report>) opens it for anyone, signed out too: the report is read, never made again,
   *  so no wallet check of the day is spent. Only a link that names no report it can open is removed. */
  private async openLink(id: string) {
    if (this.linking === id) return;
    this.linking = id;
    try {
      const w = await getWallet(id);
      if (!this.wallets.some((x) => x.id === w.id)) this.wallets = [...this.wallets, w];
      if (router.carry.wallet === id && w.id !== id) router.setCarry('wallet', w.id);
    } catch {
      if (router.carry.wallet === id) { this.unknownWallet = id; router.setCarry('wallet', null); }
    } finally {
      if (this.linking === id) this.linking = null;
    }
  }

  /** Changes the report that wallet pages show. This browser keeps it, except on a share link. */
  useWallet(id: string, known?: Wallet) {
    this.unknownWallet = null;
    if (known && !this.wallets.some((w) => w.id === known.id)) this.wallets = [known, ...this.wallets];
    if (!this.shared) { this.stored = id; write(WALLET_KEY, id); }
    router.setCarry('wallet', id);
  }

  async refresh(): Promise<void> {
    const sh = router.share;
    // While Tare waits for its keys, it answers only its status. Ask nothing else; the Setup page shows.
    if (!this.status || this.status.setup) {
      try { const s = await getStatus(); if (s.setup) { this.status = s; this.error = null; this.loaded = true; return; } } catch { /* asked again below */ }
    }
    const [st, me, ws, one] = await Promise.allSettled([getStatus(), getMe(), getWallets(), sh ? getWallet(sh.wallet) : Promise.resolve(null)]);
    if (st.status === 'fulfilled') this.status = st.value;
    if (me.status === 'fulfilled') this.me = me.value;
    if (ws.status === 'fulfilled') this.wallets = ws.value.rows;
    // The shared report is not in the list of the visitor. Add it, so the wallet pages and the switcher show it.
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
  }

  /** Only the status and the user (after sign-in, sign-out, stop and resume). */
  async refreshMe(): Promise<void> {
    const [st, me] = await Promise.allSettled([getStatus(), getMe()]);
    if (st.status === 'fulfilled') this.status = st.value;
    if (me.status === 'fulfilled') this.me = me.value;
  }

  /** Writes a fresh /api/me from an API answer. verify, stop and resume all return it. */
  setMe(me: Me) { this.me = me; if (this.status) this.status = { ...this.status, signed_in: me.signed_in }; }
}

export const session = new Session();
