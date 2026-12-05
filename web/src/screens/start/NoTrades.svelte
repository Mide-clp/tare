<!--
  NoTrades: the empty state of a wallet page (What it cost, Your wallet) when the wallet made no trades in the period
  (design review finding 15, product review finding 10). The page's verdict says what did not happen ("No trades in
  the last day."); this adds no zero figure and no chart: one card with one action (See the last month when a
  shorter period is on, else Check another wallet when Tare can read new wallets), then the sample wallet's answer as
  Start shows it, unless the page is already on the sample wallet. Props: sample (the page shows the sample wallet).
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import ExampleAnswer from './ExampleAnswer.svelte';

  let { sample = false, dates = '' }: { sample?: boolean; dates?: string } = $props();
  /** "from 1 Nov to 30 Nov", "in November 2026" or "on 3 Dec" (HANDOFF 5 Dec, design review 15) */
  const when = $derived(!dates ? '' : dates.includes(' to ') ? ` from ${dates}` : /^\d/.test(dates) ? ` on ${dates}` : ` in ${dates}`);
  const action = $derived(shell.period !== 'month' ? 'month' : session.status?.can_add_wallet ? 'another' : null);
</script>

<div class="nt">
  {#if dates || action}
    <section class="card card-pad nt-card" aria-label="What to do next">
      <p class="nt-t">Tare read this wallet and found no trades{when}. Sends and other moves are not trades.{action === 'month' ? ' The last month may have some.' : ''}</p>
      {#if action === 'month'}<Button variant="primary" onclick={() => (shell.period = 'month')}>See the last month</Button>
      {:else if action === 'another'}<Button variant="primary" glyph="arrow-right" href="#/review">Check another wallet</Button>{/if}
    </section>
  {/if}
  {#if !sample}<p class="nt-lead">What this page shows, from the sample wallet:</p><ExampleAnswer />{/if}
</div>

<style>
  .nt { display: flex; flex-direction: column; gap: 20px; max-width: 760px; }
  .nt-card { display: flex; align-items: center; justify-content: space-between; gap: 12px 24px; flex-wrap: wrap; }
  .nt-t { margin: 0; max-width: 46ch; }
  .nt-lead { margin: 0 0 -8px; color: var(--fg-muted); font-size: var(--text-small); }
  @media (width < 1024px) { .nt { gap: 16px; } .nt-card :global(.btn-wrap), .nt-card :global(.btn) { width: 100%; } }
</style>
