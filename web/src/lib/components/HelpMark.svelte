<!--
  HelpMark: the help mark (?) after a label: a section or card heading, a panel heading, a chart legend entry, a named
  figure's label. It is the platform's InfoTip with the words in lib/copy/help.ts: give
  the label as shown and its kind, and the sentence is looked up most specific first (this screen and kind first,
  then the plain label, then the patterns for labels that carry a figure). A label with no sentence, or one that is
  data (a token name, a date), gets no mark. Or name the key (typed: a key not in help.ts is a type error).
  Opens on hover (250 ms) and keyboard focus on desk, on a tap on a phone, above the label (below when there is no
  room), never over the data; Escape or a tap outside closes it. The bubble opens in the browser's top layer
  (tipLayer.ts), so it works the same inside a panel, a sheet, a dialog or a table. The mark is a button named "More about <label>"
  whose description is the sentence. The tip's glossary link goes to #/guide?term=<word>, which a click opens as
  All terms over the page.
  Later copies of a term on the same page stand down; the mark rides on the label's last word.
  Column heads and status words take the dotted word instead (HelpTerm; Table and StateChip do it themselves).
  <h2 class="card-t">Your tokens<HelpMark label="Your tokens" kind="heading" /></h2>
  <dt>Market price<HelpMark label="Market price" kind="figure" /></dt>
  Props: label, kind (heading, legend, axis, figure, column, badge), key (instead of the lookup), screen (defaults to
  the page in view), side ('top' default, 'bottom' where the data sits above the label).
-->
<script module lang="ts">
  import { liftTips } from './tipLayer';
  /** Every bubble opens in the top layer, so a panel, a sheet or a dialog can't misplace, clip or cover it. */
  liftTips();
  /** One mark per term per screen: the first copy on a page holds the term. */
  const holders = new Map<string, symbol>();
</script>

<script lang="ts">
  import { InfoTip } from '@platform/ui/components';
  import { helpKey, type HelpKey, type HelpKind } from '../copy/help';
  import { router } from '../router.svelte';
  let { label, kind, key, screen, side = 'top' }: { label: string; kind?: HelpKind; key?: HelpKey; screen?: string; side?: 'top' | 'bottom' } = $props();
  const k = $derived(key ?? helpKey(label, screen ?? router.route.id, kind));
  const me = Symbol('mark');
  let held = $state(false);
  $effect(() => {
    if (!k) return;
    const id = `${router.route.id}|${k}`;
    if (!holders.has(id)) holders.set(id, me);
    held = holders.get(id) === me;
    return () => { if (holders.get(id) === me) holders.delete(id); held = false; };
  });
</script>

<!-- The word joiner keeps the mark on the label's last word, so it never sits alone on a line. -->
{#if k && held}<span class="hm">&#8288;<InfoTip helpKey={k} {label} {side} /></span>{/if}

<style>
  .hm { white-space: nowrap; }
</style>
