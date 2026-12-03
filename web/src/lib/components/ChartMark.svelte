<!--
  ChartMark: a help mark for words drawn inside a chart's SVG (an axis title, a line's label), which can not hold a
  button. It sits over the chart beside those words, in the chart's own pixel space: put it next to the <svg>, inside
  the positioned box the chart measures (the bind:clientWidth div), and give it the same x, y and anchor as the
  <text>. It measures the words (the .chart text style) and goes after them, or before them with before (a title that
  ends at the chart's right edge, HANDOFF section 4). An axis title at the foot of the chart passes side="bottom", so
  the tip opens below the chart, not over it.
  <text class="ax-unit" x={box.x - 10} y={box.y - 10} text-anchor="end">Cost</text>
  ...</svg><ChartMark label="Cost" x={box.x - 10} y={box.y - 10} />
  The sentence is looked up as HelpMark does (kind axis by default); words with no sentence get no mark.
  Props: label (the words, as drawn), kind ('axis' default, or 'legend' for a line's label), key, x, y (the text's),
  anchor ('end' default, 'start', 'middle': the text's text-anchor), before, side.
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
  // The mark is 16 px with 4 px before it (InfoTip's own margin).
  const left = $derived(before ? start - 24 : start + width + 2);
</script>

<span class="chart-mark" bind:this={host} style:left="{left}px" style:top="{y - 12}px"><HelpMark {label} {kind} {key} {side} /></span>

<style>
  /* y is the text's baseline, so the 16 px mark's middle lines up with 12 px words. */
  .chart-mark { position: absolute; z-index: 1; display: inline-flex; height: 16px; line-height: 16px; }
</style>
