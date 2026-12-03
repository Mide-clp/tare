<!--
  Tip (HANDOFF section 4): one sentence on how to pay less, in a --tare-soft box with a lightbulb. Not a tooltip:
  for hover help use the platform's Tip (import { Tip as Tooltip } from '@platform/ui/components').
  <Tip>Most of it came from size. Splitting your bigger trades would have cost less.</Tip>
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  let { children }: { children: Snippet } = $props();
</script>

<div class="tip"><Icon name="lightbulb" size={16} /><p>{@render children()}</p></div>

<style>
  .tip { display: flex; gap: 10px; align-items: flex-start; background: var(--tare-soft); color: var(--fg); border-radius: var(--radius-md); padding: 12px 14px; }
  .tip :global(.ic) { color: var(--tare-ink); margin-top: 1px; }
  p { margin: 0; font-size: var(--text-small); line-height: var(--text-small-lh); }
</style>
