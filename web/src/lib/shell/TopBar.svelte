<!--
  Top bar: the page name. It is not a heading, because the one h1 of the page is its verdict, the Lede.
  On wallet pages: the read status of the wallet (ReadStatus) and the period switch.
  Then light or dark, then the account button (AccountButton: the You menu, signed in or not).
  On the phone: only the page name and the same account button (44 px; only the glyph when signed in).
  The period switch is at the head of the page (App). Light or dark and Find a page are in the More sheet.
  No service figures.
-->
<script lang="ts">
  import { Tip } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import AccountButton from './AccountButton.svelte';
  import { firstRead } from '../period';
  import { session } from '../session.svelte';
  import { theme } from '../theme.svelte';
  import { fullHistory, router } from '../router.svelte';
  import { pageById } from '../pages';
  import Period from './Period.svelte';
  import ReadStatus from './ReadStatus.svelte';
  import { YOU, youOpen } from './you';

  const page = $derived(pageById(router.route.id));
  // on Account, the name is that of the open place (Account, Your wallets, Shared links, Your data)
  const you = $derived(youOpen(router.route));
  const name = $derived(you ? YOU.find((y) => y.key === you)!.name : page?.name ?? 'Tare');
  // a wallet page with no available report shows no report and no period
  const gone = $derived(!!page?.wallet && session.none);
</script>

<header class="topbar">
  <div class="tb-title">
    <span class="tb-name">{name}</span>
  </div>
  <div class="tb-grow"></div>
  {#if page?.period && !gone && session.wallet}
    <span class="tb-status"><ReadStatus form="bar" /></span>
  {/if}
  {#if page?.period && !gone && !firstRead(session.wallet) && !fullHistory(router.route)}
    <span class="tb-period"><Period form="bar" /></span>
  {/if}
  <span class="no-hand">
    <Tip text="Light or dark" keys="t">
      {#snippet trigger(p)}
        <button {...p} class="tool" type="button" aria-label="Light or dark" onclick={() => theme.toggle()}>
          <Icon name={theme.current === 'night' ? 'sun' : 'moon'} size={16} />
        </button>
      {/snippet}
    </Tip>
  </span>
  {#if session.loaded}<AccountButton />{/if}
</header>

<style>
  .topbar { grid-area: top; display: flex; align-items: center; gap: 12px; padding: 0 var(--space-gutter-desk) 0 calc(var(--space-gutter-desk) - 12px); min-width: 0; }
  .tb-title { font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); letter-spacing: 0; display: flex; align-items: center; gap: 8px; min-width: 0; margin: 0; }
  .tb-name { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .tb-grow { flex: 1; min-width: 0; }
  .tb-status { min-width: 0; display: flex; }
  @media (width < 1100px) { .tb-period, .tb-status { display: none; } }
  @media (width < 1024px) {
    .topbar { gap: 8px; padding: 0 12px 0 16px; border-bottom: 1px solid var(--border-subtle); background: var(--bg-card); }
    .tb-title { font-size: 15px; }
  }
</style>
