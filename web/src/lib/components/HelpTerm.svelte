<!--
  HelpTerm: the dotted-word form of a help mark. Use it for a column head, a status word, or a term in a sentence or
  a heading. The words keep their place and width, and a dotted rule shows that there is more.
  The words open the same tip as HelpMark (hover, keyboard focus, tap; Escape or a tap outside closes it).
  Words with no sentence print as they are. The lookup is as in HelpMark (label as shown, kind, or a typed key).
  <HelpTerm label="Cost" kind="column">Cost</HelpTerm>     <HelpTerm key="Market price">market price</HelpTerm>
  Props: label (defaults to nothing: give it unless you give key), kind, key, screen, side, children (the words).
-->
<script lang="ts">
  import { liftTips } from './tipLayer';
  liftTips();
  import type { Snippet } from 'svelte';
  import { InfoTip } from '@platform/ui/components';
  import { helpKey, type HelpKey, type HelpKind } from '../copy/help';
  import { router } from '../router.svelte';
  let { label = '', kind, key, screen, side = 'top', children }: { label?: string; kind?: HelpKind; key?: HelpKey; screen?: string; side?: 'top' | 'bottom'; children: Snippet } = $props();
  const k = $derived(key ?? helpKey(label, screen ?? router.route.id, kind));
</script>

{#if k}<InfoTip helpKey={k} label={label || k} {side}>{@render children()}</InfoTip>{:else}{@render children()}{/if}
