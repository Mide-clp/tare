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
  const W = 720, H = 220, L = 64, R = 96, T = 14, B = 26;
  const v = (x: number) => (rate ? x * rate : x);
  const ys = $derived(days.flatMap((d) => [v(d.realised_sol), v(d.total_sol)]).concat(0));
  const lo = $derived(Math.min(...ys)), hi = $derived(Math.max(...ys));
  const span = $derived(hi - lo || 1);
  const x = (i: number) => L + (days.length < 2 ? 0 : (i / (days.length - 1)) * (W - L - R));
  const y = (val: number) => T + (1 - (val - lo) / span) * (H - T - B);
  const path = $derived(days.map((d, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v(d.realised_sol)).toFixed(1)}`).join(''));
  const fmt = (n: number) => (n < 0 ? MINUS : n > 0 ? '+' : '') + (rate ? '$' : '') + num(Math.abs(n), Math.abs(n) >= 100 ? 0 : 2) + (rate ? '' : ' SOL');
  /** four gridlines at round steps, labelled with their sign: "+5 SOL" */
  const grid = $derived.by(() => {
    const raw = span / 3, mag = 10 ** Math.floor(Math.log10(raw || 1));
    const step = [1, 2, 2.5, 5, 10].map((k) => k * mag).find((k) => k >= raw) ?? raw;
    const out: number[] = [];
    for (let g = Math.ceil(lo / step) * step; g <= hi + 1e-9 && out.length < 6; g += step) out.push(Math.abs(g) < 1e-9 ? 0 : g);
    return out;
  });
  const gl = (n: number) => (n < 0 ? MINUS : n > 0 ? '+' : '') + (rate ? '$' : '') + num(Math.abs(n), Math.abs(n) >= 10 || Number.isInteger(n) ? 0 : 1) + (rate ? '' : ' SOL');
  const label = (s: string) => { const d = new Date(s + 'T00:00:00Z'); return `${d.getUTCDate()} ${d.toLocaleString('en-GB', { month: 'short', timeZone: 'UTC' })}`; };
  // dates every week from the first day, and the last
  const ticks = $derived.by(() => {
    const n = days.length, every = n <= 10 ? 2 : n <= 45 ? 7 : n <= 120 ? 21 : 60;
    const out: number[] = [];
    for (let i = 0; i < n; i += every) out.push(i);
    if (n && n - 1 - (out.at(-1) ?? 0) < every / 2) out.pop();
    if (n) out.push(n - 1);
    return out;
  });
  const last = $derived(days.at(-1));
</script>

{#if days.length}
  <figure class="pl">
    <svg viewBox="0 0 {W} {H}" role="img" aria-label="Profit and loss on sales by day, {last ? `${fmt(v(last.realised_sol))} at the end; with what is held at today's price, ${fmt(v(last.total_sol))}` : ''}">
      {#each grid as g (g)}
        <line class={g === 0 ? 'zero' : 'grid'} x1={L} x2={W - R} y1={y(g)} y2={y(g)} />
        <text class="ax" x={L - 6} y={y(g) + 4} text-anchor="end">{gl(g)}</text>
      {/each}
      {#each ticks as i (i)}<text class="ax" x={x(i)} y={H - 6} text-anchor={i === 0 ? 'start' : i === days.length - 1 ? 'end' : 'middle'}>{label(days[i].day)}</text>{/each}
      <path class="tot" d={path} />
      {#if last}
        <line class="held" x1={x(days.length - 1)} x2={x(days.length - 1)} y1={y(v(last.realised_sol))} y2={y(v(last.total_sol))} />
        <circle class="end" cx={x(days.length - 1)} cy={y(v(last.total_sol))} r="4" />
        {@const chip = `Today ${fmt(v(last.total_sol))}`}
        <g class="chip" transform="translate({x(days.length - 1) + 8} {Math.max(T, Math.min(H - B - 22, y(v(last.total_sol)) - 11))})">
          <rect width={chip.length * 6.4 + 14} height="22" rx="11" /><text x="7" y="15">{chip}</text>
        </g>
      {/if}
    </svg>
    <figcaption class="key"><span class="k-tot"></span>On sales, day by day<span class="k-end"></span>Today, with what you still hold at today's price</figcaption>
  </figure>
{/if}

<style>
  .pl { margin: 0; }
  svg { width: 100%; height: auto; display: block; }
  .zero { stroke: var(--border); stroke-width: 1; }
  .grid { stroke: var(--border-subtle); stroke-width: 1; }
  .chip rect { fill: var(--bg-card); stroke: var(--border-subtle); }
  .chip text { font: 600 11px var(--font-sans); fill: var(--fg); font-variant-numeric: tabular-nums; }
  @media (width < 720px) { svg { height: 180px; } }
  .ax { font: 11px var(--font-sans); fill: var(--fg-muted); font-variant-numeric: tabular-nums; }
  path { fill: none; stroke-width: 2; stroke-linejoin: round; }
  .tot { stroke: var(--fg); }
  .held { stroke: var(--fg-muted); stroke-width: 2; stroke-dasharray: 4 3; }
  .end { fill: var(--fg); stroke: var(--bg-card); stroke-width: 2; }
  .key { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; font-size: var(--text-caption); color: var(--fg-muted); margin-top: 4px; }
  .key span { display: inline-block; width: 16px; height: 0; border-top: 2px solid var(--fg); }
  .key .k-end { width: 8px; height: 8px; border: 0; border-radius: 50%; background: var(--fg); margin-left: 12px; }
</style>
