<!--
  Fig: a figure in running text (tabular, never wrapping); inside a Lede it prints in --tare-ink. Pass unit to print
  it muted after a thin space. A null value prints the "not settled yet" ring, never a made-up zero.
  <Fig value={5.2} d={2} unit="SOL" />  or  <Fig>{sol(cost)}</Fig>
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { num, THIN } from '../format';
  let { value, d = 2, unit, children }: { value?: number | null; d?: number; unit?: string; children?: Snippet } = $props();
</script>

{#if children}<span class="fig">{@render children()}</span>
{:else if value == null}<span class="fig"><span class="ring" role="img" aria-label="Not known yet"></span></span>
{:else}<span class="fig"><span class="fig-v">{num(value, d)}</span>{#if unit}<span class="fig-u">{THIN}{unit}</span>{/if}</span>{/if}
