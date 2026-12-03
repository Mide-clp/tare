<!--
  Disclosure (HANDOFF section 4): detail one click away (method, how sure, proof). A native details element: a 44 px
  summary, a chevron that turns 90 degrees in 150 ms (at once under reduced motion), a hairline above.
  <Disclosure summary="How sure are these numbers?" open={false}>...</Disclosure>
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  let { summary, open = $bindable(false), children }: { summary: string; open?: boolean; children: Snippet } = $props();
</script>

<details class="disc" bind:open>
  <summary><Icon name="chevron-right" size={14} /><span>{summary}</span></summary>
  <div class="disc-b">{@render children()}</div>
</details>

<style>
  .disc { border-top: 1px solid var(--border-subtle); }
  summary { list-style: none; display: flex; align-items: center; gap: 8px; min-height: 44px; cursor: pointer; font-weight: 500; }
  summary::-webkit-details-marker { display: none; }
  summary :global(.ic) { color: var(--fg-muted); transition: transform var(--motion-base) var(--ease-in-place); }
  .disc[open] summary :global(.ic) { transform: rotate(90deg); }
  .disc-b { padding: 0 0 12px; display: flex; flex-direction: column; gap: 8px; }
  @media (prefers-reduced-motion: reduce) { summary :global(.ic) { transition: none; } }
</style>
