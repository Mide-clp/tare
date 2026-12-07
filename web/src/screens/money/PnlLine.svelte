<!--
  The running profit and loss over the period, by day: the total (ink) and the part from sales (muted). Plain SVG.
  Props: days (day, realised, total), usd (a multiplier to dollars, or null for SOL).
-->
<script lang="ts">
  import { num, MINUS } from '../../lib/format';

  type D = { day: string; realised_sol: number; total_sol: number };
  let { days, rate = null }: { days: D[]; rate?: number | null } = $props();
  const W = 720, H = 200, L = 56, R = 8, T = 10, B = 26;
  const v = (x: number) => (rate ? x * rate : x);
  const ys = $derived(days.flatMap((d) => [v(d.realised_sol), v(d.total_sol)]).concat(0));
  const lo = $derived(Math.min(...ys)), hi = $derived(Math.max(...ys));
  const span = $derived(hi - lo || 1);
  const x = (i: number) => L + (days.length < 2 ? 0 : (i / (days.length - 1)) * (W - L - R));
  const y = (val: number) => T + (1 - (val - lo) / span) * (H - T - B);
  const path = (k: 'realised_sol' | 'total_sol') => days.map((d, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v(d[k])).toFixed(1)}`).join('');
  const fmt = (n: number) => (n < 0 ? MINUS : '') + (rate ? '$' : '') + num(Math.abs(n), Math.abs(n) >= 100 ? 0 : 2) + (rate ? '' : ' SOL');
  const label = (s: string) => { const d = new Date(s + 'T00:00:00Z'); return `${d.getUTCDate()} ${d.toLocaleString('en-GB', { month: 'short', timeZone: 'UTC' })}`; };
  const ticks = $derived(days.length ? [0, Math.floor((days.length - 1) / 2), days.length - 1].filter((v, i, a) => a.indexOf(v) === i) : []);
  const last = $derived(days.at(-1));
</script>

{#if days.length}
  <figure class="pl">
    <svg viewBox="0 0 {W} {H}" role="img" aria-label="Running profit and loss by day: {last ? `total ${fmt(v(last.total_sol))}, on sales ${fmt(v(last.realised_sol))} at the end` : ''}">
      <line class="zero" x1={L} x2={W - R} y1={y(0)} y2={y(0)} />
      <text class="ax" x={L - 6} y={y(hi) + 4} text-anchor="end">{fmt(hi)}</text>
      <text class="ax" x={L - 6} y={y(lo) + 4} text-anchor="end">{fmt(lo)}</text>
      {#each ticks as i (i)}<text class="ax" x={x(i)} y={H - 6} text-anchor={i === 0 ? 'start' : i === days.length - 1 ? 'end' : 'middle'}>{label(days[i].day)}</text>{/each}
      <path class="real" d={path('realised_sol')} />
      <path class="tot" d={path('total_sol')} />
    </svg>
    <figcaption class="key"><span class="k-tot"></span>Total, with what you hold at your last trade's price<span class="k-real"></span>On sales alone</figcaption>
  </figure>
{/if}

<style>
  .pl { margin: 0; }
  svg { width: 100%; height: auto; display: block; }
  .zero { stroke: var(--border); stroke-width: 1; }
  .ax { font: 11px var(--font-sans); fill: var(--fg-muted); font-variant-numeric: tabular-nums; }
  path { fill: none; stroke-width: 2; stroke-linejoin: round; }
  .tot { stroke: var(--fg); }
  .real { stroke: var(--fg-muted); stroke-dasharray: 4 3; }
  .key { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; font-size: var(--text-caption); color: var(--fg-muted); margin-top: 4px; }
  .key span { display: inline-block; width: 16px; height: 0; border-top: 2px solid var(--fg); }
  .key .k-real { border-top: 2px dashed var(--fg-muted); margin-left: 12px; }
</style>
