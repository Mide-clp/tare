<!--
  The groups (By token, By exchange, By time of day): one row for each group, most costly first.
  The dot is the typical trade of the group (median cost, percent of the trade).
  The dashed line is the typical trade of the wallet.
  Then the trade count (desk only), the cost in SOL, and the cost as a percent of the amount traded in the group.
  A click, Enter or Space picks a row, and the card and the table follow it. A second pick clears it.
-->
<script lang="ts">
  import { pct, solD } from '../../lib/format';
  import { num, pct as pctTick } from '../../lib/format';
  import { lin, px } from './chart';
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import { unescape, type Group } from './data';

  let { rows, picked = null, typical = null, whose = 'This wallet’s', label = unescape, onpick }: { rows: Group[]; picked?: string | null; typical?: number | null; whose?: string; label?: (key: string) => string; onpick: (key: string | null) => void } = $props();
  let w = $state(0), h = $state(0);
  const narrow = $derived(w < 600);
  const m = $derived(narrow ? { l: 92, r: 96, t: 64, b: 30 } : { l: 168, r: 316, t: 40, b: 30 });
  const box = $derived({ x: m.l, y: m.t, w: Math.max(10, w - m.l - m.r), h: Math.max(10, h - m.t - m.b) });
  const rh = $derived(rows.length ? Math.min(34, box.h / rows.length) : 34);
  const maxBps = $derived(Math.max(100, ...rows.map((r) => r.median_bps ?? 0), typical ?? 0));
  const step = $derived([100, 200, 250, 500, 1000, 2000, 5000].find((s) => maxBps / s <= (narrow ? 3 : 5)) ?? 10000);
  const xMax = $derived(Math.ceil(maxBps / step) * step);
  const x = $derived(lin(0, xMax, box.x, box.x + box.w));
  const ticks = $derived(Array.from({ length: Math.round(xMax / step) + 1 }, (_, i) => i * step));
  const cN = $derived(box.x + box.w + 96), cS = $derived(narrow ? w - 12 : box.x + box.w + 176), cB = $derived(box.x + box.w + 262);
  const clip = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1)}…` : s);
  const key = (e: KeyboardEvent, k: string) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onpick(picked === k ? null : k); } };
</script>

<div class="fill" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0}
    <svg class="chart" width={w} height={h} role="group" aria-label="Cost by group, most costly first">
      {#each ticks as t (t)}<text x={x(t)} y={box.y - 14} text-anchor="middle">{pctTick(t, 0)}</text>{/each}
      {#if !narrow}<text class="ax-unit" x={cN} y={box.y - 14} text-anchor="end">Trades</text>{/if}
      <text class="ax-unit" x={cS} y={box.y - 14} text-anchor="end">Cost, SOL</text>
      {#if !narrow}<text class="ax-unit" x={cB} y={box.y - 14} text-anchor="end">Cost, %</text>{/if}
      {#each ticks as t (t)}<line class="grid-line" x1={px(x(t))} x2={px(x(t))} y1={box.y - 6} y2={box.y + rh * rows.length} />{/each}
      {#each rows as r, i (r.key)}
        {@const cy = Math.round(box.y + rh * i + rh / 2) + 0.5}
        {@const on = picked === r.key}
        <g class="grow" class:on role="button" tabindex="0" aria-pressed={on}
          aria-label="{label(r.key)}: {num(r.priced)} trades checked, cost {num(r.cost_sol, solD(r.cost_sol))} SOL, {pct(r.cost_bps)} of the SOL traded; {pct(r.median_bps)} for a typical trade"
          onclick={() => onpick(on ? null : r.key)} onkeydown={(e) => key(e, r.key)}>
          <rect class="hit" x="0" y={cy - rh / 2} width={w} height={rh} />
          {#if on}<rect class="cur" x="0" y={cy - rh / 2} width={w} height={rh} /><rect class="edge" x="0" y={cy - rh / 2} width="3" height={rh} />{/if}
          <line class="rule" x1="0" x2={w} y1={cy + rh / 2 - 0.5} y2={cy + rh / 2 - 0.5} />
          <text class="lbl" x="12" y={cy + 4}>{clip(label(r.key), narrow ? 11 : 22)}</text>
          {#if r.median_bps != null}
            <line class="ln-thin" x1={x(0)} x2={x(r.median_bps)} y1={cy} y2={cy} />
            <circle class={on ? 'dot is-cost' : 'mk'} cx={x(r.median_bps)} cy={cy} r="4.5" />
          {:else}<text class="lbl-m" x={x(0)} y={cy + 4}>Could not be checked</text>{/if}
          {#if !narrow}<text class="num" x={cN} y={cy + 4} text-anchor="end">{num(r.priced)}</text>{/if}
          <text class="num" x={cS} y={cy + 4} text-anchor="end">{num(r.cost_sol, 2)}</text>
          {#if !narrow}<text class="num cost" x={cB} y={cy + 4} text-anchor="end">{pct(r.cost_bps)}</text>{/if}
        </g>
      {/each}
      {#if typical != null}
        {@const mx = px(x(typical))}
        <line class="ln-ref" x1={mx} x2={mx} y1={box.y - 6} y2={box.y + rh * rows.length} />
        <text class="lbl-m" x={mx + 5} y={box.y + rh * rows.length + 18}>{whose} typical trade, {pct(typical)}</text>
      {/if}
    </svg>
    <!-- the titles sit over right-aligned figure columns, so each mark goes before its title -->
    {#if !narrow}<ChartMark label="Trades" x={cN} y={box.y - 14} before />{/if}
    <ChartMark label="Cost, SOL" x={cS} y={box.y - 14} before />
    {#if !narrow}<ChartMark label="Cost, %" x={cB} y={box.y - 14} before />{/if}
  {/if}
</div>

<style>
  .fill { position: absolute; inset: 0; }
  .grow { cursor: pointer; outline: none; }
  .grow:focus-visible .hit { stroke: var(--ring); stroke-width: 2; }
  .hit { fill: transparent; }
  @media (hover: hover) { .grow:hover .hit { fill: var(--bg-hover); } }
  .cur { fill: var(--layer-cursor); }
  .edge { fill: var(--tare); }
  .rule { stroke: var(--border-subtle); shape-rendering: crispEdges; }
  .mk { fill: var(--fg); }
  .chart .num { fill: var(--fg); }
  .chart .num.cost { fill: var(--tare-ink); }
</style>
