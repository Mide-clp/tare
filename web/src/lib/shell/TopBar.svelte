<!--
  Top bar: the page name (not a heading: the page's one h1 is its verdict, the Lede); the period switch on wallet pages; light or dark; then the account button (AccountButton: Sign in, or the signed-in wallet, which opens Account).
  On the phone: only the page name and the same account button (44 px; the glyph only when signed in); the period
  switch is desk only. Light or dark is at the foot of the More sheet.
  No status line: service figures live on Admin only.
-->
<script lang="ts">
  import { Tip } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import AccountButton from './AccountButton.svelte';
  import { session } from '../session.svelte';
  import { theme } from '../theme.svelte';
  import { router } from '../router.svelte';
  import { pageById } from '../pages';
  import Period from './Period.svelte';

  const page = $derived(pageById(router.route.id));
  const name = $derived(page?.name ?? 'Tare');
  // a wallet page whose report is not available here shows no report: no period
  const gone = $derived(!!page?.wallet && (session.unavailable || session.none));
</script>

<header class="topbar">
  <div class="tb-title">
    <span class="tb-name">{name}</span>
  </div>
  <div class="tb-grow"></div>
  {#if page?.period && !gone}
    <span class="tb-period no-hand"><Period /></span>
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
  @media (width < 1024px) {
    .topbar { gap: 8px; padding: 0 12px 0 16px; border-bottom: 1px solid var(--border-subtle); background: var(--bg-card); }
    .tb-title { font-size: 15px; }
    .tb-period :global(.seg button) { padding: 0 8px; }
  }
</style>
