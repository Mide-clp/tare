<!--
  Top bar (HANDOFF section 3): the page name, and the "Sample data" chip when the API's status says replay (desk
  only, on pages that show the sample's data); the period switch on wallet pages; light or dark; then Sign in, Stop
  signing, or Resume signing when stopped. On the phone: the mark, the page name, and Sign in or the account menu.
  No status line: service figures live on Admin only.
-->
<script lang="ts">
  import { Button, Tip } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import StateChip from '../components/StateChip.svelte';
  import AccountButton from './AccountButton.svelte';
  import { shell } from './shell.svelte';
  import { session } from '../session.svelte';
  import { theme } from '../theme.svelte';
  import { router } from '../router.svelte';
  import { pageById, showsSample } from '../pages';
  import { toast } from '../toast.svelte';

  const page = $derived(pageById(router.route.id));
  const name = $derived(page?.name ?? 'Tare');
  const sample = $derived(session.replay && showsSample(page));
  const periods = [['day', 'Day'], ['week', 'Week'], ['month', 'Month']] as const;
  function setPeriod(p: 'day' | 'week' | 'month') {
    shell.period = p;
    if (session.wallet?.demo && p !== 'month') toast('The sample wallet has one month of trades.');
  }
</script>

<header class="topbar">
  <a class="mark hand-only" href="#/start" aria-label="Tare, check a wallet"><Icon name="scale" size={16} /></a>
  <h1 class="tb-title">
    <span class="tb-name">{name}</span>
    {#if sample}
      <span class="no-hand" title="These pages show recorded trades so you can look around. Paste a wallet to see your own.">
        <StateChip tone="muted" icon="box">Sample data</StateChip>
      </span>
    {/if}
  </h1>
  <div class="tb-grow"></div>
  {#if page?.wallet}
    <div class="seg no-hand" role="group" aria-label="Period">
      {#each periods as [k, w] (k)}
        <button type="button" aria-pressed={shell.period === k} onclick={() => setPeriod(k)}>{w}</button>
      {/each}
    </div>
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
  {#if session.signedIn}
    <span class="no-hand">
      {#if session.stopped}
        <Button variant="neutral" glyph="play" onclick={() => (shell.resume = true)}>Resume signing</Button>
      {:else}
        <Tip text="Stop Tare building orders for you. It acts on your account only.">
          {#snippet trigger(p)}<Button {...p} variant="destructive" glyph="octagon-alert" onclick={() => (shell.stop = true)}>Stop signing</Button>{/snippet}
        </Tip>
      {/if}
    </span>
    <span class="hand-only"><AccountButton compact /></span>
  {:else if session.loaded}
    <span class="no-hand"><Button variant="primary" onclick={() => (shell.signIn = true)}>Sign in</Button></span>
    <span class="hand-only"><Button variant="neutral" size="sm" onclick={() => (shell.signIn = true)}>Sign in</Button></span>
  {/if}
</header>

<style>
  .topbar { grid-area: top; display: flex; align-items: center; gap: 12px; padding: 0 var(--space-gutter-desk) 0 calc(var(--space-gutter-desk) - 12px); min-width: 0; }
  .tb-title { font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); letter-spacing: 0; display: flex; align-items: center; gap: 8px; min-width: 0; margin: 0; }
  .tb-name { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .tb-grow { flex: 1; min-width: 0; }
  .mark { width: 28px; height: 28px; border-radius: var(--radius-sm); background: var(--primary); color: var(--on-primary); align-items: center; justify-content: center; flex: none; text-decoration: none; }
  @media (width < 1024px) {
    .topbar { gap: 8px; padding: 0 12px 0 16px; border-bottom: 1px solid var(--border-subtle); background: var(--bg-card); }
    .tb-title { font-size: 15px; }
  }
</style>
