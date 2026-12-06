<!--
  How exact the market prices are in the period shown: a four-part bar and one line of counts. It shows only when
  some trades have an hourly or daily market price, which makes their slippage a guide.
-->
<script lang="ts">
  import { EXACT, EXACTS, exactWords, type Exact } from '../../screens/costs/data';

  let { exact }: { exact: Partial<Record<Exact, number>> | undefined } = $props();
  const coarse = $derived((exact?.hour ?? 0) + (exact?.day ?? 0));
  const total = $derived(EXACTS.reduce((a, k) => a + (exact?.[k] ?? 0), 0));
</script>

{#if coarse > 0 && total > 0}
  <div class="exl">
    <div class="exl-bar" aria-hidden="true">
      {#each EXACTS as k (k)}{#if exact?.[k]}<span class="p-{k}" style:flex-grow={exact[k]} title="{EXACT[k].word}: {exact[k]}"></span>{/if}{/each}
    </div>
    <p class="note">How exact the market prices are: {exactWords(exact)}. On the older trades, slippage is a guide and reads “about”.</p>
  </div>
{/if}

<style>
  .exl { display: flex; flex-direction: column; gap: 6px; margin: 0 0 12px; max-width: 86ch; }
  .exl-bar { display: flex; gap: 2px; height: 6px; border-radius: 3px; overflow: hidden; }
  .exl-bar span { flex-basis: 0; min-width: 3px; }
  .p-second { background: var(--fg); }
  .p-minute { background: var(--fg-muted); }
  .p-hour { background: var(--warning, #b7791f); }
  .p-day { background: repeating-linear-gradient(135deg, var(--warning, #b7791f) 0 3px, transparent 3px 6px); }
  .note { margin: 0; }
</style>
