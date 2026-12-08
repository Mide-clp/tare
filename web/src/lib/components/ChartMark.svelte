<!--
  ChartMark: a help mark for words in the SVG of a chart (an axis title, a line label). SVG cannot hold a button.
  The mark sits over the chart beside those words, in the pixel space of the chart.
  Put it next to the <svg>, in the positioned box that the chart measures (the bind:clientWidth div).
  Give it the same x, y and anchor as the <text>. It measures the words (the .chart text style) and goes after them.
  Use before to put it before them, for a title that ends at the right edge of the chart.
  For an axis title at the foot of the chart, pass side="bottom", so the tip opens below the chart.
  <text class="ax-unit" x={box.x - 10} y={box.y - 10} text-anchor="end">Cost</text>
  ...</svg><ChartMark label="Cost" x={box.x - 10} y={box.y - 10} />
  The sentence lookup is as in HelpMark (kind axis by default). Words with no sentence get no mark.
  Props: label (the words, as drawn), kind ('axis' default, or 'legend' for a line label), key, x, y (of the text),
  anchor ('end' default, 'start', 'middle': the text-anchor of the text), before, side.
-->
<script lang="ts">
  import HelpMark from './HelpMark.svelte';
  import type { HelpKey, HelpKind } from '../copy/help';
  let { label, kind = 'axis', key, x, y, anchor = 'end', before = false, side = 'top' }: {
    label: string; kind?: HelpKind; key?: HelpKey; x: number; y: number; anchor?: 'start' | 'middle' | 'end'; before?: boolean; side?: 'top' | 'bottom';
  } = $props();

  let host = $state<HTMLElement | null>(null);
  let width = $state(0);
  $effect(() => {
    if (!host) return;
    const ctx = document.createElement('canvas').getContext('2d');
    if (!ctx) return;
    const cs = getComputedStyle(host);
    ctx.font = `400 ${cs.getPropertyValue('--text-caption').trim() || '12px'} ${cs.getPropertyValue('--font-sans').trim() || 'sans-serif'}`;
    width = ctx.measureText(label).width;
  });
  const start = $derived(anchor === 'start' ? x : anchor === 'middle' ? x - width / 2 : x - width);
  // The mark is 16 px, with 4 px before it (the InfoTip margin).
  const left = $derived(before ? start - 24 : start + width + 2);
</script>

<span class="chart-mark" bind:this={host} style:left="{left}px" style:top="{y - 12}px"><HelpMark {label} {kind} {key} {side} /></span>

<style>
  /* y is the text baseline. This aligns the middle of the 16 px mark with 12 px words. */
  .chart-mark { position: absolute; z-index: 1; display: inline-flex; height: 16px; line-height: 16px; }
</style>
