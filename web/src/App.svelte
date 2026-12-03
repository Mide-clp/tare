<!--
  Tare's shell (HANDOFF section 3): the floating sidebar, the top bar, the notice line, the page, and on the phone the
  tab bar; the dialogs that belong to no page (sign in, stop and resume, search, the keys sheet, the More sheet, All terms) and
  the toast. Routes come from lib/pages.ts. Keys: / or Cmd K search, ? keys, T light or dark, G then a letter jumps.
-->
<script lang="ts">
  import type { Component } from 'svelte';
  import { UiProvider } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Sidebar from './lib/shell/Sidebar.svelte';
  import TopBar from './lib/shell/TopBar.svelte';
  import Notice from './lib/shell/Notice.svelte';
  import TabBar from './lib/shell/TabBar.svelte';
  import MoreSheet from './lib/shell/MoreSheet.svelte';
  import SignIn from './lib/shell/SignIn.svelte';
  import SigningDialogs from './lib/shell/SigningDialogs.svelte';
  import Search from './lib/shell/Search.svelte';
  import Keys from './lib/shell/Keys.svelte';
  import Terms from './lib/shell/Terms.svelte';
  import Toast from './lib/shell/Toast.svelte';
  import Page from './lib/components/Page.svelte';
  import Lede from './lib/components/Lede.svelte';
  import { shell } from './lib/shell/shell.svelte';
  import { session } from './lib/session.svelte';
  import { router } from './lib/router.svelte';
  import { theme } from './lib/theme.svelte';
  import { PAGES, hrefOf, pageById } from './lib/pages';

  ui.showKeys = true; // keys live in tooltips and the keys sheet, never as chips on the page

  const DEV_PAGES: Record<string, () => Promise<{ default: Component }>> = import.meta.env.DEV ? { kit: () => import('./screens/Kit.svelte') } : {};

  void session.refresh().then(() => {
    if (!router.route.id) router.replace(session.signedIn || session.wallets.some((w) => w.yours) ? '#/costs' : '#/start');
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
      const p = PAGES.find((x) => x.keys === k && (x.place !== 'admin' || session.isAdmin));
      if (p) { e.preventDefault(); router.go(hrefOf(p)); }
      return;
    }
    if (k === 'g') { gAt = performance.now(); return; }
    if (k === '/') { e.preventDefault(); shell.search = true; return; }
    if (e.key === '?') { e.preventDefault(); shell.keys = true; return; }
    if (k === 't') { theme.toggle(); }
  }
</script>

<svelte:window onkeydown={onkey} />

<UiProvider>
  <a class="skip" href="#main" onclick={(e) => { e.preventDefault(); main?.focus(); }}>Skip to the page</a>
  <div class="app">
    <Sidebar />
    <TopBar />
    <div class="band-slot"><Notice /></div>
    <main class="main" id="main" tabindex="-1" bind:this={main}>
      {#if missing}
        <Page>
          {#snippet lede()}<Lede sentence="There is no page at this address." />{/snippet}
          <p><a class="lnk" href="#/start">Check a wallet</a></p>
        </Page>
      {:else if Screen}
        {#key shown}<Screen />{/key}
      {/if}
    </main>
    <TabBar />
  </div>
  <MoreSheet />
  <SignIn />
  <SigningDialogs />
  <Search />
  <Keys />
  <Terms />
  <Toast />
</UiProvider>
