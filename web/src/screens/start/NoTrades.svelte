<!--
  NoTrades: the empty state of a wallet page (What it cost, Your wallet) when the wallet made no trades in the period
  (review finding 15). No zero figure and no chart: one card with the next step (Check another wallet, once; See the
  last month when a shorter period is on), then the sample wallet's answer as Start shows it.
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import { shell } from '../../lib/shell/shell.svelte';
  import ExampleAnswer from './ExampleAnswer.svelte';
</script>

<div class="nt">
  <section class="card card-pad nt-card" aria-label="No trades">
    <p class="nt-t">Paste another address to see what its trades cost, or look at the sample wallet below.</p>
    <div class="nt-act">
      <Button variant="primary" glyph="arrow-right" href="#/start">Check another wallet</Button>
      {#if shell.period !== 'month'}<Button variant="neutral" onclick={() => (shell.period = 'month')}>See the last month</Button>{/if}
    </div>
  </section>
  <ExampleAnswer />
</div>

<style>
  .nt { display: flex; flex-direction: column; gap: 20px; max-width: 760px; }
  .nt-card { display: flex; align-items: center; justify-content: space-between; gap: 12px 24px; flex-wrap: wrap; }
  .nt-t { margin: 0; max-width: 46ch; }
  .nt-act { display: flex; gap: 8px; flex-wrap: wrap; }
  @media (width < 1024px) { .nt { gap: 16px; } .nt-act, .nt-act :global(.btn-wrap), .nt-act :global(.btn) { width: 100%; } }
</style>
