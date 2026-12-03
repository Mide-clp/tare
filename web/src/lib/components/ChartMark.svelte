<!--
  ChartMark: a help mark for words drawn inside a chart's SVG (an axis title, a line's label), which can not hold a
  button. It sits over the chart at the end of those words, in the chart's own pixel space: put it next to the <svg>,
  inside the box the chart measures (the bind:clientWidth div, which sits at the Stage well's top left), and give it
  the same x and y as the <text>. With anchor 'end' (the text's text-anchor) the mark goes just right of x; with
  'start' it measures the words (12 px sans, the .chart text style) and goes after them.
  <text class="ax-unit" x={box.x - 10} y={box.y - 10} text-anchor="end">Cost</text>
  ...</svg><ChartMark label="Cost" x={box.x - 10} y={box.y - 10} />
  The sentence is looked up as HelpMark does (kind axis by default); words with no sentence get no mark. An axis title
  at the foot of a chart passes side="bottom", so the tip opens below the chart, not over it.
  Props: label (the words, as drawn), kind ('axis' default, or 'legend' for a line's label), key, x, y (the text's),
  anchor ('end' default, 'start', 'middle'), side.
-->
<script lang="ts">
  import HelpMark from './HelpMark.svelte';
  import type { HelpKey, HelpKind } from '../copy/help';
  let { label, kind = 'axis', key, x, y, anchor = 'end', side = 'top' }: {
    label: string; kind?: HelpKind; key?: HelpKey; x: number; y: number; anchor?: 'start' | 'middle' | 'end'; side?: 'top' | 'bottom';
  } = $props();

  let host = $state<HTMLElement | null>(null);
  let width = $state(0);
  $effect(() => {
    if (anchor === 'end' || !host) return;
    const ctx = document.createElement('canvas').getContext('2d');
    if (!ctx) return;
    const cs = getComputedStyle(host);
    ctx.font = `400 ${cs.getPropertyValue('--text-caption').trim() || '12px'} ${cs.getPropertyValue('--font-sans').trim() || 'sans-serif'}`;
    width = ctx.measureText(label).width;
  });
  const left = $derived(x + (anchor === 'start' ? width : anchor === 'middle' ? width / 2 : 0) + 2);
</script>

<span class="chart-mark" bind:this={host} style:left="{left}px" style:top="{y - 12}px"><HelpMark {label} {kind} {key} {side} /></span>

<style>
  /* The mark's box is 16 px; y is the text's baseline, so its middle lines up with 12 px words. */
  .chart-mark { position: absolute; z-index: 1; display: inline-flex; height: 16px; line-height: 16px; }
</style>
