<!--
  Tare's shell: the floating sidebar, the top bar, the notice line, the page, and on the phone the
  tab bar and, on wallet pages, the period switch at the head of the page; the dialogs that belong to no page (sign in, search, the keys sheet, the More sheet, All terms) and
  the toast. Routes come from lib/pages.ts. Keys: / or Cmd K search, ? keys, T light or dark, G then a letter jumps.
-->
<script lang="ts">
  import { untrack, type Component } from 'svelte';
  import { Button, UiProvider } from '@platform/ui/components';
  import { setGlossary, setHelp, ui } from '@platform/ui/context';
  import { HELP_ENTRIES } from './lib/copy/help';
  import { TERMS } from './lib/copy/glossary';
  import Sidebar from './lib/shell/Sidebar.svelte';
  import TopBar from './lib/shell/TopBar.svelte';
  import Notice from './lib/shell/Notice.svelte';
  import Period from './lib/shell/Period.svelte';
  import ReadStatus from './lib/shell/ReadStatus.svelte';
  import { firstRead, periodOf, shortOf, periodSpan } from './lib/period';
  import { reachWallet, setMyPeriod } from './lib/api';
  import TabBar from './lib/shell/TabBar.svelte';
  import MoreSheet from './lib/shell/MoreSheet.svelte';
  import SignIn from './lib/shell/SignIn.svelte';
  import Search from './lib/shell/Search.svelte';
  import Keys from './lib/shell/Keys.svelte';
  import Terms from './lib/shell/Terms.svelte';
  import Toast from './lib/shell/Toast.svelte';
  import Page from './lib/components/Page.svelte';
  import Lede from './lib/components/Lede.svelte';
  import NoWallet from './lib/components/NoWallet.svelte';
  import { shell } from './lib/shell/shell.svelte';
  import { session } from './lib/session.svelte';
  import { fullHistory, router } from './lib/router.svelte';
  import { theme } from './lib/theme.svelte';
  import { PAGES, hrefOf, pageById } from './lib/pages';
  import Setup from './screens/Setup.svelte';

  ui.showKeys = true; // keys live in tooltips and the keys sheet, never as chips on the page

  // Help marks (lib/components/HelpMark, HelpTerm, and the shared parts): the platform InfoTip reads Tare's copy file
  // (lib/copy), with the words around the sentence: "More about <label>", "‘pool’ in the
  // glossary", and the link #/guide?term=<word>.
  setGlossary(TERMS.map((t) => ({ term: t.word, def: t.meaning, group: t.group })));
  setHelp(HELP_ENTRIES, {
    markLabel: (label) => `More about ${label}`,
    moreLabel: (word) => `‘${word}’ in the glossary`,
    termHref: (slug) => `#/guide?term=${slug}`,
  });
  // A plain click on a tip's glossary link opens All terms here, over the page, at that word; the href is the same
  // place in the Guide (a new tab, or a link copied). Focus goes back to the mark when the dialog closes.
  function termLink(e: MouseEvent) {
    const a = (e.target as HTMLElement | null)?.closest?.('[data-infotip-bubble] a[href^="#/guide?term="]');
    if (!a || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
    const key = new URLSearchParams((a.getAttribute('href') ?? '').split('?')[1]).get('term');
    if (!key) return;
    e.preventDefault();
    shell.termsBack = a.closest('[data-component="InfoTip"]')?.querySelector('button') ?? null;
    shell.terms = key;
  }

  const DEV_PAGES: Record<string, () => Promise<{ default: Component }>> = import.meta.env.DEV ? { kit: () => import('./screens/Kit.svelte') } : {};

  void session.refresh().then(() => {
    // Review is the home
    if (!router.route.id) router.replace('#/review');
  });

  // ---- the period ---------------------------------------------------------------------------------------------
  // A signed-in person's period is kept with their account and opens with them anywhere.
  $effect(() => { shell.kept = periodOf(session.me?.period); });
  shell.onperiod = (p) => { if (session.signedIn) void setMyPeriod(p).then((me) => session.setMe(me)).catch(() => { /* kept in the address all the same */ }); };
  // A period longer than the report covers: ask once for the older history (only the missing part is read).
  const asked = new Set<string>();
  $effect(() => {
    const w = session.wallet, p = shell.period;
    if (!w || !w.yours || session.shared || !page?.period || !w.window_from || !shortOf(w, p)) return;
    const from = periodSpan(w, p).from.getTime();
    if (w.want_from && new Date(w.want_from).getTime() - from < 864e5) return; // asked before: the history stops where it stops
    const key = `${w.id}:${p}`;
    if (asked.has(key)) return;
    asked.add(key);
    untrack(() => void reachWallet(w.id, p).then((r) => { if (r.asked) void session.refresh(); }).catch(() => asked.delete(key)));
  });
  // While the wallet is read or checked, it is asked again every few seconds: the status moves on, and the pages'
  // numbers fill in where they are (their requests change as it does, lib/period periodQuery).
  $effect(() => {
    const w = session.wallet;
    const pricing = w && w.status === 'ready' && !w.resume_at && (w.buy_prices?.done ?? 0) < (w.buy_prices?.total ?? 0);
    if (!w || session.shared || (w.status === 'ready' && !w.extending && !pricing) || w.status === 'error') return;
    const t = setInterval(() => void session.refresh(), w.status === 'pricing' || w.status === 'ready' ? 8000 : 3000);
    return () => clearInterval(t);
  });

  // A wallet= typed or followed in an open tab is checked against the visitor's reports too, once they are in.
  $effect(() => {
    void router.carry.wallet;
    if (session.loaded && !session.setup) untrack(() => session.dropStale());
  });
  // period= travels with a wallet: with none in view (none pasted, or a stale one just dropped) it leaves the address.
  $effect(() => {
    if (session.loaded && !session.setup && !session.wallet && router.carry.period) router.setCarry('period', null);
  });
  // The old Check a wallet and Your wallet addresses open Review, keeping what they carried
  // (?report=…, the wallet and period); Your wallet's own tab and day mean nothing on Review.
  // What exit would have suited you is the top of Exits now: #/rule opens it, keeping the exit picked.
  $effect(() => {
    if (router.route.id !== 'rule') return;
    const s = new URLSearchParams(router.route.query).toString();
    router.replace('#/exits' + (s ? '?' + s : ''));
  });
  $effect(() => {
    const id = router.route.id;
    if (id !== 'start' && id !== 'wallet') return;
    const q = new URLSearchParams(router.route.query);
    if (id === 'wallet') { q.delete('tab'); q.delete('day'); }
    const s = q.toString();
    router.replace('#/review' + (s ? '?' + s : ''));
  });

  const page = $derived(pageById(router.route.id));
  // The screen in view and the page it belongs to: the old screen stays until the new one's code has loaded, so a
  // page change never shows an empty frame or mounts the old screen under the new address.
  let Screen = $state<Component | null>(null);
  let shown = $state('');
  let missing = $state(false);
  let main = $state<HTMLElement | null>(null);
  $effect(() => {
    const id = router.route.id;
    const load = pageById(id)?.screen ?? DEV_PAGES[id];
    if (!id) return;
    if (!load) { Screen = null; missing = true; return; }
    missing = false;
    let live = true;
    void load().then((m) => { if (live) { Screen = m.default; shown = id; main?.scrollTo({ top: 0 }); } });
    return () => { live = false; };
  });
  $effect(() => { document.title = page ? `${page.name} · Tare` : 'Tare'; });

  // Global keys: never while typing, never while a dialog holds the keys (ui.blocking).
  let gAt = 0;
  function typing(e: KeyboardEvent) {
    const t = e.target as HTMLElement | null;
    return !!t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable);
  }
  function onkey(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); shell.search = true; return; }
    if (e.metaKey || e.ctrlKey || e.altKey || typing(e) || ui.blocking > 0 || shell.signIn || shell.more || shell.terms != null) return;
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    if (performance.now() - gAt < 1200) {
      gAt = 0;
      const p = PAGES.find((x) => x.keys === k);
      if (p) { e.preventDefault(); router.go(hrefOf(p)); }
      return;
    }
    if (k === 'g') { gAt = performance.now(); return; }
    if (k === '/') { e.preventDefault(); shell.search = true; return; }
    if (e.key === '?') { e.preventDefault(); shell.keys = true; return; }
    if (k === 't') { theme.toggle(); }
  }
</script>

<svelte:window onkeydown={onkey} onclickcapture={termLink} />

<UiProvider>
  {#if session.setup}
  <main id="main"><Setup keys={session.status?.keys ?? { coingecko: false, solana_rpc: false }} /></main>
  {:else}
  <a class="skip" href="#main" onclick={(e) => { e.preventDefault(); main?.focus(); }}>Skip to the page</a>
  <div class="app">
    <Sidebar />
    <TopBar />
    <div class="band-slot"><Notice /></div>
    <main class="main" id="main" tabindex="-1" bind:this={main}>
      {#if missing}
        <Page>
          {#snippet lede()}<Lede sentence="There is no page at this address." />{/snippet}
          <p><a class="lnk" href="#/review">Check a wallet</a></p>
        </Page>
      {:else if page?.wallet && page.id !== 'review' && session.none}
        <NoWallet page={page.id} />
      {:else if Screen}
        {#if page?.period && session.wallet && !firstRead(session.wallet) && !fullHistory(router.route)}<div class="ph-period"><Period form="page" /></div>{/if}{#if page?.period && session.wallet && !session.none}<ReadStatus />{/if}
        {#key shown}<Screen />{/key}
      {/if}
    </main>
    <TabBar />
  </div>
  <MoreSheet />
  <SignIn />
  <Search />
  <Keys />
  <Terms />
  <Toast />
  {/if}
</UiProvider>

<style>
</style>
