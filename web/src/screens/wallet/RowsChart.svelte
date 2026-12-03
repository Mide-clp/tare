<!--
  Rows on one scale (Your wallet: by token, fees and tips, who it traded with), drawn as the prototype draws them
  (wallet.js drawRows): a name at the left, a bar from zero with its value beside it, then two columns at the right.
  Soft vertical gridlines with their labels on top, no axis box. A click or Enter on a row picks it; the picked row
  sits on the cursor layer. Marks ink in once per session (opacity only under reduced motion).
-->
<script lang="ts" module>
  export type ChartRow = {
    key: string;
    label: string;
    mono?: boolean;
    /** bars from a to b on the value scale, each with its class (wl-made, wl-lost, tp-fees) */
    bars: { a: number; b: number; cls: string }[];
    /** the value printed beside the bar (desk), at value `at` */
    text?: string;
    at?: number;
    /** words in place of a bar (a value not known) */
    note?: string;
    noteShort?: string;
    colA?: string;
    colB?: string;
    colBClass?: string;
    title: string;
  };
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import { num } from '../../lib/format';
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import { firstView, ticks as tickOf } from './data';
  import { reducedMotion } from '../../lib/theme.svelte';

  let { rows, lo, hi, fmtTick = (v: number) => num(v), head, colA, colB, colBShort, picked = null, onpick, label, inkKey, zero = true, rh = 30, empty }: {
    rows: ChartRow[]; lo: number; hi: number; fmtTick?: (v: number) => string; head: string; colA?: string; colB?: string; colBShort?: string;
    picked?: string | null; onpick: (key: string | null) => void; label: string; inkKey: string; zero?: boolean; rh?: number; empty?: string;
  } = $props();

  let w = $state(0);
  const hand = $derived(w > 0 && w < 600);
  const m = $derived({ l: hand ? 76 : 120, r: hand ? 112 : 250, t: 34, b: 12 });
  const bx = $derived({ x: m.l, w: Math.max(40, w - m.l - m.r) });
  const H = $derived(m.t + rh * Math.max(1, rows.length) + m.b);
  const T = $derived(tickOf(lo, hi, hand ? 3 : 6));
  const x = (v: number) => bx.x + ((v - T.lo) / Math.max(1e-12, T.hi - T.lo)) * bx.w;
  const px = (v: number) => Math.round(v) + 0.5;
  const cA = $derived(bx.x + bx.w + (hand ? 0 : 70));
  const cB = $derived(w - 16);
  const zx = $derived(px(x(0)));
  const ink = firstView(untrack(() => inkKey));
  const stagger = Math.min(12, 400 / Math.max(1, 20));

  function key(e: KeyboardEvent, k: string) {
    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onpick(picked === k ? null : k); }
  }
</script>

<div class="rows-chart" bind:clientWidth={w} style:height="{H}px">
  {#if w > 0}
    <svg class="chart" width={w} height={H} viewBox="0 0 {w} {H}" role="group" aria-label={label}>
      {#each T.list as v (v)}
        {@const xx = px(x(v))}
        <line class="grid-line" x1={xx} x2={xx} y1={m.t} y2={m.t + rh * rows.length} />
        <text x={xx} y={m.t - 10} text-anchor="middle">{fmtTick(v)}</text>
      {/each}
      <text class="ax-unit" x="12" y={m.t - 10}>{head}</text>
      {#if colA && !hand}<text class="ax-unit" x={cA} y={m.t - 10} text-anchor="end">{colA}</text>{/if}
      {#if colB}<text class="ax-unit" x={cB} y={m.t - 10} text-anchor="end">{hand ? (colBShort ?? colB) : colB}</text>{/if}
      {#if !rows.length}
        <text class="lbl-m" x={w / 2} y={m.t + rh / 2 + 4} text-anchor="middle">{empty ?? 'Nothing here yet.'}</text>
      {:else}
        {#if zero}<line class="wl-zero" x1={zx} x2={zx} y1={m.t} y2={m.t + rh * rows.length} />{/if}
        {#each rows as r, i (r.key)}
          {@const cy = Math.round(m.t + rh * i + rh / 2) + 0.5}
          {@const on = picked === r.key}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <g class="wl-row" class:is-on={on} role="button" tabindex="0" aria-pressed={on} aria-label={r.title}
            onclick={() => onpick(on ? null : r.key)} onkeydown={(e) => key(e, r.key)}>
            {#if on}<rect class="row-cur" x="0" y={cy - rh / 2 + 1} width={w} height={rh - 2} rx="8" />{/if}
            <rect class="hit" x="0" y={cy - rh / 2} width={w} height={rh} />
            {#if i < rows.length - 1}<line class="grid-line" x1="8" x2={w - 8} y1={cy + rh / 2 - 0.5} y2={cy + rh / 2 - 0.5} />{/if}
            <text class="lbl" class:mono={r.mono} x="12" y={cy + 4}>{r.label}</text>
            {#if r.note}
              <text class="lbl-m" x={zx + 8} y={cy + 4}>{hand ? (r.noteShort ?? r.note) : r.note}</text>
            {/if}
            {#each r.bars as b, j (j)}
              {@const x0 = Math.min(x(b.a), x(b.b))}
              <rect class="bar {b.cls}" class:ink style:animation-delay={ink && !reducedMotion() ? `${Math.min(400, i * stagger)}ms` : undefined}
                x={x0} y={cy - 6} width={Math.max(2, Math.abs(x(b.b) - x(b.a)))} height="12" rx="4" />
            {/each}
            {#if r.text && r.at != null && !hand}
              <text class="num" x={r.at < 0 ? x(r.at) - 8 : x(r.at) + 8} y={cy + 4} text-anchor={r.at < 0 ? 'end' : 'start'}>{r.text}</text>
            {/if}
            {#if r.colA != null && !hand}<text class="num" x={cA} y={cy + 4} text-anchor="end">{r.colA}</text>{/if}
            {#if r.colB != null}<text class="num {r.colBClass ?? ''}" x={cB} y={cy + 4} text-anchor="end">{r.colB}</text>{/if}
            <title>{r.title}</title>
          </g>
        {/each}
      {/if}
    </svg>
    <!-- the column titles sit over right-aligned figures, so their marks go before them -->
    <ChartMark label={head} x={12} y={m.t - 10} anchor="start" />
    {#if colA && !hand}<ChartMark label={colA} x={cA} y={m.t - 10} before />{/if}
    {#if colB}<ChartMark label={hand ? (colBShort ?? colB) : colB} x={cB} y={m.t - 10} before />{/if}
  {/if}
</div>

<style>
  .rows-chart { position: relative; width: 100%; }
  .wl-row { cursor: pointer; outline: none; }
  .wl-row:focus-visible .hit { stroke: var(--ring); stroke-width: 2; }
  .hit { fill: transparent; }
  .row-cur { fill: var(--layer-cursor); }
  .wl-zero { stroke: var(--border); stroke-width: 1; shape-rendering: crispEdges; }
  :global(.chart) .mono { font-family: var(--font-mono); font-size: 12px; }
  .bar.wl-made { fill: var(--fg); }
  .bar.wl-lost { fill: var(--border-strong); }
  .wl-row.is-on .bar.wl-lost { fill: var(--fg-muted); }
  .num.cost { fill: var(--tare-ink); }
  .num { fill: var(--fg); }
  .ink { animation: ink-in 120ms var(--ease-enter, ease-out) both; }
  @keyframes ink-in { from { opacity: 0; transform: scaleX(0.6); } }
  .bar { transform-box: fill-box; transform-origin: left center; }
  @media (prefers-reduced-motion: reduce) { .ink { animation-name: ink-fade; } @keyframes ink-fade { from { opacity: 0; } } }
</style>
