<!--
  The running profit and loss over the period, by day: the result on sales each day (ink), ending on the headline
  total, which adds what is held at the price now (a dot, joined by a dashed step on the last day). There is no
  price for each day of what is held, so the line never guesses one. Plain SVG.
  Props: days (day, realised, total), rate (a multiplier to dollars, or null for SOL).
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
  const path = $derived(days.map((d, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v(d.realised_sol)).toFixed(1)}`).join(''));
  const fmt = (n: number) => (n < 0 ? MINUS : '') + (rate ? '$' : '') + num(Math.abs(n), Math.abs(n) >= 100 ? 0 : 2) + (rate ? '' : ' SOL');
  const label = (s: string) => { const d = new Date(s + 'T00:00:00Z'); return `${d.getUTCDate()} ${d.toLocaleString('en-GB', { month: 'short', timeZone: 'UTC' })}`; };
  const ticks = $derived(days.length ? [0, Math.floor((days.length - 1) / 2), days.length - 1].filter((v, i, a) => a.indexOf(v) === i) : []);
  const last = $derived(days.at(-1));
</script>

{#if days.length}
  <figure class="pl">
    <svg viewBox="0 0 {W} {H}" role="img" aria-label="Profit and loss on sales by day, {last ? `${fmt(v(last.realised_sol))} at the end; with what is held at today's price, ${fmt(v(last.total_sol))}` : ''}">
      <line class="zero" x1={L} x2={W - R} y1={y(0)} y2={y(0)} />
      <text class="ax" x={L - 6} y={y(hi) + 4} text-anchor="end">{fmt(hi)}</text>
      <text class="ax" x={L - 6} y={y(lo) + 4} text-anchor="end">{fmt(lo)}</text>
      {#each ticks as i (i)}<text class="ax" x={x(i)} y={H - 6} text-anchor={i === 0 ? 'start' : i === days.length - 1 ? 'end' : 'middle'}>{label(days[i].day)}</text>{/each}
      <path class="tot" d={path} />
      {#if last}
        <line class="held" x1={x(days.length - 1)} x2={x(days.length - 1)} y1={y(v(last.realised_sol))} y2={y(v(last.total_sol))} />
        <circle class="end" cx={x(days.length - 1)} cy={y(v(last.total_sol))} r="4" />
      {/if}
    </svg>
    <figcaption class="key"><span class="k-tot"></span>On sales, day by day<span class="k-end"></span>Today, with what you still hold at today's price</figcaption>
  </figure>
{/if}

<style>
  .pl { margin: 0; }
  svg { width: 100%; height: auto; display: block; }
  .zero { stroke: var(--border); stroke-width: 1; }
  .ax { font: 11px var(--font-sans); fill: var(--fg-muted); font-variant-numeric: tabular-nums; }
  path { fill: none; stroke-width: 2; stroke-linejoin: round; }
  .tot { stroke: var(--fg); }
  .held { stroke: var(--fg-muted); stroke-width: 2; stroke-dasharray: 4 3; }
  .end { fill: var(--fg); stroke: var(--bg-card); stroke-width: 2; }
  .key { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; font-size: var(--text-caption); color: var(--fg-muted); margin-top: 4px; }
  .key span { display: inline-block; width: 16px; height: 0; border-top: 2px solid var(--fg); }
  .key .k-end { width: 8px; height: 8px; border: 0; border-radius: 50%; background: var(--fg); margin-left: 12px; }
</style>
