<!--
  The period switch (Day, Week, Month) of the wallet pages (pages with wallet: true in lib/pages.ts). On desk it sits in
  the top bar; on the phone at the head of the page, under the top bar, across the width (44 px, the phone's control
  height). It sets shell.period, which is carried in the address. The sample wallet has one month of trades, so Day or
  Week on it says so once.
-->
<script lang="ts">
  import { shell } from './shell.svelte';
  import { session } from '../session.svelte';
  import { toast } from '../toast.svelte';

  let { wide = false }: { wide?: boolean } = $props();
  const periods = [['day', 'Day'], ['week', 'Week'], ['month', 'Month']] as const;
  function setPeriod(p: 'day' | 'week' | 'month') {
    if (p === shell.period) return;
    shell.period = p;
    if (session.wallet?.demo && p !== 'month') toast('The sample wallet has one month of trades.');
  }
</script>

<div class="seg period" class:wide role="group" aria-label="Period">
  {#each periods as [k, w] (k)}
    <button type="button" aria-pressed={shell.period === k} onclick={() => setPeriod(k)}>{w}</button>
  {/each}
</div>

<style>
  .wide { display: flex; width: 100%; }
  .wide button { flex: 1; }
</style>
