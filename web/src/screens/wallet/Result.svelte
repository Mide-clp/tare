<!--
  A result (made or lost) is never coloured: a sign, a glyph and a word (wallet.js `result`). null prints the word
  given in `none` ("not counted", "not known") muted.
-->
<script lang="ts">
  import TrendingUp from '@lucide/svelte/icons/trending-up';
  import TrendingDown from '@lucide/svelte/icons/trending-down';
  import { signed, THIN } from '../../lib/format';
  let { value, d = 2, unit = 'SOL', none = 'not known', word = true }: { value: number | null | undefined; d?: number; unit?: string; none?: string; word?: boolean } = $props();
</script>

{#if value == null}<span class="muted">{none}</span>
{:else}
  <span class="res">
    {#if value < 0}<TrendingDown size={12} strokeWidth={1.75} class="ic" aria-hidden="true" />{:else}<TrendingUp size={12} strokeWidth={1.75} class="ic" aria-hidden="true" />{/if}
    <span class="fig"><span class="fig-v">{signed(value, d)}</span>{#if unit}<span class="fig-u">{THIN}{unit}</span>{/if}</span>
    {#if word}<span class="res-w">{value < 0 ? 'lost' : 'made'}</span>{/if}
  </span>
{/if}

<style>
  .res { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .res :global(.ic) { color: var(--fg-muted); }
  .res-w { font: 400 var(--text-small)/1 var(--font-sans); color: var(--fg-muted); min-width: 28px; text-align: left; }
  @media (width < 1024px) { .res-w { min-width: 0; } }
</style>
