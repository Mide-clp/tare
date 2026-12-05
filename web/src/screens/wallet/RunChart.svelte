<!--
  Running total, trade by trade (Profit and loss, money.js drawTime; You against a simple rule, rule.js): each closed
  trade is one step, in the order it was sold; the line steps up by what it made and down by what it lost. One or two
  lines (this wallet in ink; the rule as a dashed line). A shaded stretch marks the deepest fall when given. A click,
  or Enter on a focused step, picks that trade. The line traces once per session; under reduced motion it is drawn.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { num } from '../../lib/format';
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import { firstView, stepDec, ticks as tickOf } from './data';
  import { reducedMotion } from '../../lib/theme.svelte';

  type Line = { key: string; label: string; values: number[]; dashed?: boolean };
  let { lines, labels, picked = -1, onpick, fall = null, inkKey, aria }: {
    /** per-trade results; each line is added up in order */
    lines: Line[];
    /** what each step is, for its hover and screen reader text ("TANGO, sold 30 Nov") */
    labels: string[];
    picked?: number;
    onpick: (i: number) => void;
    /** the deepest fall: trade numbers from the high (1 is the first) to the low after it */
    fall?: { from: number; to: number } | null;
    inkKey: string;
    aria: string;
  } = $props();

  let w = $state(0), h = $state(0);
  const hand = $derived(w > 0 && w < 600);
  const n = $derived(Math.max(1, labels.length));
  const runs = $derived(lines.map((l) => { let r = 0; return [0, ...l.values.map((v) => (r += v))]; }));
  const all = $derived(runs.flat());
  const Y = $derived(tickOf(Math.min(0, ...all), Math.max(0, ...all), 5));
  const m = $derived({ l: hand ? 44 : 56, r: 20, t: 40, b: 30 });
  const box = $derived({ x: m.l, y: m.t, w: Math.max(40, w - m.l - m.r), h: Math.max(40, h - m.t - m.b) });
  const x = (i: number) => box.x + (i / n) * box.w; // i = trades counted so far (0 to n)
  const y = (v: number) => box.y + box.h - ((v - Y.lo) / Math.max(1e-12, Y.hi - Y.lo)) * box.h;
  const px = (v: number) => Math.round(v) + 0.5;
  /** a step line: flat across each trade, then up or down at its end */
  const pathOf = (r: number[]) => r.map((v, i) => (i === 0 ? `M${x(0).toFixed(1)} ${y(v).toFixed(1)}` : `H${x(i).toFixed(1)}V${y(v).toFixed(1)}`)).join('');
  const every = $derived(Math.max(1, Math.ceil(n / (hand ? 4 : 8))));
  const xTicks = $derived(Array.from({ length: n }, (_, i) => i + 1).filter((k) => k === 1 || k === n || k % every === 0));
  const trace = firstView(untrack(() => inkKey) + '-run') && !reducedMotion();
  let els = $state<SVGPathElement[]>([]);
  $effect(() => {
    if (!trace) return;
    for (const el of els) {
      if (!el) continue;
      const L = el.getTotalLength();
      el.animate([{ strokeDasharray: `${L}`, strokeDashoffset: `${L}` }, { strokeDasharray: `${L}`, strokeDashoffset: '0' }], { duration: 500, easing: 'cubic-bezier(.2,.8,.2,1)' });
    }
  });
  function key(e: KeyboardEvent, i: number) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onpick(i); } }
  const signed = (v: number) => `${v > 0 ? '+' : v < 0 ? '−' : ''}${num(Math.abs(v), 2)}`;
</script>

<div class="run-chart" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0 && h > 0}
    <svg class="chart" width={w} height={h} viewBox="0 0 {w} {h}" role="group" aria-label={aria}>
      {#each Y.list as v (v)}
        <line class={v === 0 ? 'rc-zero' : 'grid-line'} x1={box.x} x2={box.x + box.w} y1={px(y(v))} y2={px(y(v))} />
        <text x={box.x - 10} y={y(v) + 4} text-anchor="end">{v < 0 ? '−' : ''}{num(Math.abs(v), stepDec(Y.step))}</text>
      {/each}
      <text class="ax-unit" x="12" y={box.y - 18}>Running total, SOL</text>
      {#each xTicks as k (k)}<text x={x(k) - (x(1) - x(0)) / 2} y={box.y + box.h + 20} text-anchor="middle">{k}</text>{/each}
      {#if fall && fall.to > fall.from}
        <rect class="rc-fall" x={x(fall.from)} y={box.y} width={Math.max(1, x(fall.to) - x(fall.from))} height={box.h} />
      {/if}
      {#if picked >= 0 && picked < n}
        <rect class="rc-pick" x={x(picked)} y={box.y} width={Math.max(2, x(picked + 1) - x(picked))} height={box.h} rx="3" />
      {/if}
      {#each runs as r, li (lines[li].key)}
        <path class="rc-line" class:dashed={lines[li].dashed} d={pathOf(r)} bind:this={els[li]} />
      {/each}
      {#if picked >= 0 && picked < n}
        {#each runs as r, li (lines[li].key)}
          <circle class="rc-on" class:dashed={lines[li].dashed} cx={x(picked + 1)} cy={y(r[picked + 1])} r="4.5" />
        {/each}
        {#if !hand}
          {@const fx = Math.min(Math.max(x(picked + 1), box.x + 110), box.x + box.w - 110)}
          <g class="flag">
            <rect x={fx - 106} y={box.y - 34} width="212" height="22" rx="6" />
            <text x={fx} y={box.y - 19} text-anchor="middle">{labels[picked]}: {signed(lines[0].values[picked])} SOL</text>
          </g>
        {/if}
      {/if}
      {#each labels as l, i (i)}
        <rect class="hit" x={x(i)} y={box.y} width={Math.max(1, x(i + 1) - x(i))} height={box.h} role="button" tabindex="-1"
          aria-label="Trade {i + 1} of {n}, {l}: {lines.map((ln) => `${ln.label} ${signed(ln.values[i])} SOL`).join(', ')}"
          onclick={() => onpick(i)} onkeydown={(e) => key(e, i)}><title>{l}: {lines.map((ln) => `${ln.label} ${signed(ln.values[i])} SOL`).join(', ')}</title></rect>
      {/each}
    </svg>
    <ChartMark label="Running total, SOL" x={12} y={box.y - 18} anchor="start" />
  {/if}
</div>

<style>
  .run-chart { position: absolute; inset: 0; }
  .rc-zero { stroke: var(--border-strong); stroke-width: 1; shape-rendering: crispEdges; }
  .rc-line { fill: none; stroke: var(--fg); stroke-width: 2; stroke-linejoin: round; }
  .rc-line.dashed { stroke: var(--fg-muted); stroke-width: 1.5; stroke-dasharray: 5 4; }
  .rc-fall { fill: var(--tare-4, var(--bg-card)); opacity: 0.25; }
  .rc-pick { fill: var(--bg-card); }
  .rc-on { fill: var(--fg); stroke: var(--bg-card); stroke-width: 2; }
  .rc-on.dashed { fill: var(--bg-card); stroke: var(--fg-muted); }
  .hit { fill: transparent; cursor: pointer; outline: none; }
  .flag rect { fill: var(--bg-card); stroke: var(--border-subtle); }
  .flag text { fill: var(--fg); font-weight: 500; }
</style>
