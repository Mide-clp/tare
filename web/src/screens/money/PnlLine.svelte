<!--
  The running profit and loss over the period, by day: the result on sales each day (ink), ending on the headline
  total, which adds what is held at the price now (a dot, joined by a dashed step on the last day, with a chip "Today
  +14.44 SOL"). There is no price for each day of what is held, so the line never guesses one. Plain SVG, drawn at
  the width it is given: 220 px tall on the desk, 180 on the phone. Four gridlines with signed labels, dates a week
  apart (every other one on the phone), and a key under it.
  Props: days (day, realised, total), rate (a multiplier to dollars, or null for SOL), who ('you' or 'it', for the key).
-->
<script lang="ts">
  import { num, MINUS, THIN } from '../../lib/format';

  type D = { day: string; realised_sol: number; total_sol: number };
  let { days, rate = null, who = 'you' }: { days: D[]; rate?: number | null; who?: 'you' | 'it' } = $props();

  let W = $state(720);
  const hand = $derived(W < 600);
  const H = $derived(hand ? 180 : 220);
  const L = $derived(hand ? 56 : 72), R = $derived(hand ? 12 : 20), T = 12, B = 28;
  const v = (x: number) => (rate ? x * rate : x);
  const ys = $derived(days.flatMap((d) => [v(d.realised_sol), v(d.total_sol)]).concat(0));
  /** round steps that hold every value: four gridlines on the desk, three on the phone */
  const scale = $derived.by(() => {
    const a = Math.min(...ys), b = Math.max(...ys), want = hand ? 2 : 3;
    const raw = (b - a || 1) / want, mag = 10 ** Math.floor(Math.log10(raw));
    const step = [1, 2, 2.5, 5, 10].map((k) => k * mag).find((k) => k >= raw - 1e-12) ?? raw;
    const lo = Math.floor(a / step + 1e-9) * step, hi = Math.ceil(b / step - 1e-9) * step;
    return { lo, hi: hi > lo ? hi : lo + step, step };
  });
  const grid = $derived.by(() => {
    const out: number[] = [];
    for (let g = scale.lo; g <= scale.hi + scale.step / 1e6 && out.length < 8; g += scale.step) out.push(Math.abs(g) < scale.step / 1e6 ? 0 : +g.toPrecision(10));
    return out;
  });
  const x = (i: number) => L + (days.length < 2 ? 0 : (i / (days.length - 1)) * (W - L - R));
  const y = (val: number) => T + (1 - (val - scale.lo) / (scale.hi - scale.lo)) * (H - T - B);
  const path = $derived(days.map((d, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v(d.realised_sol)).toFixed(1)}`).join(''));
  const amt = (n: number, d: number) => (rate ? '$' + num(Math.abs(n), d) : num(Math.abs(n), d) + THIN + 'SOL');
  const sign = (n: number) => (n < 0 ? MINUS : n > 0 ? '+' : '');
  const fmt = (n: number) => sign(n) + amt(n, Math.abs(n) >= 100 ? 0 : 2);
  const gl = (n: number) => (n === 0 ? '0' : sign(n) + amt(n, Number.isInteger(n) || Math.abs(n) >= 10 ? 0 : Math.abs(n) >= 1 ? 1 : 2));
  const label = (s: string) => { const d = new Date(s + 'T00:00:00Z'); return `${d.getUTCDate()} ${d.toLocaleString('en-GB', { month: 'short', timeZone: 'UTC' })}`; };
  // dates every week from the first day, and the last; every other one on the phone
  const ticks = $derived.by(() => {
    const n = days.length, every = n <= 10 ? 2 : n <= 45 ? 7 : n <= 120 ? 21 : 60;
    let out: number[] = [];
    for (let i = 0; i < n; i += every) out.push(i);
    if (n && n - 1 - (out.at(-1) ?? 0) < every / 2) out.pop();
    if (n) out.push(n - 1);
    if (hand && out.length > 3) out = out.filter((_, k) => k % 2 === 0 || k === out.length - 1).filter((i, k, a) => k === a.length - 1 || a[a.length - 1] - i >= every);
    return out;
  });
  const last = $derived(days.at(-1));
  const chip = $derived(last ? `Today ${fmt(v(last.total_sol))}` : '');
  const chipW = $derived(Math.ceil(chip.length * 6.5) + 16);
</script>

{#if days.length}
  <figure class="pl">
    <div class="box" style="height: {H}px" bind:clientWidth={W}>
      <svg width={W} height={H} viewBox="0 0 {W} {H}" role="img" aria-label="Made or lost on sales, day by day{last ? `, ending at ${fmt(v(last.total_sol))} with what is held at the price now` : ''}">
        {#each grid as g (g)}
          <line class={g === 0 ? 'zero' : 'grid'} x1={L} x2={W - R} y1={y(g)} y2={y(g)} />
          <text class="ax" x={L - 10} y={y(g) + 4} text-anchor="end">{gl(g)}</text>
        {/each}
        {#each ticks as i (i)}<text class="ax" x={x(i)} y={H - 8} text-anchor={i === 0 ? 'start' : i === days.length - 1 ? 'end' : 'middle'}>{label(days[i].day)}</text>{/each}
        <path class="tot" d={path} />
        {#if last}
          {@const ex = x(days.length - 1)}
          {@const ey = y(v(last.total_sol))}
          <line class="held" x1={ex} x2={ex} y1={y(v(last.realised_sol))} y2={ey} />
          <circle class="end" cx={ex} cy={ey} r="4.5" />
          <g class="chip" transform="translate({Math.round(ex - 10 - chipW)} {Math.round(Math.max(T, Math.min(H - B - 22, ey - 11)))})">
            <rect width={chipW} height="22" rx="11" /><text x="8" y="15">{chip}</text>
          </g>
        {/if}
      </svg>
    </div>
    <figcaption class="key"><span class="k"><i class="k-line"></i>On sales, day by day</span><span class="k"><i class="k-dash"></i><i class="k-dot"></i>Today, with what {who} still {who === 'you' ? 'hold' : 'holds'} at the price now</span></figcaption>
  </figure>
{/if}

<style>
  .pl { margin: 8px 0 0; }
  .box { position: relative; width: 100%; }
  svg { display: block; overflow: visible; }
  .zero { stroke: var(--border); stroke-width: 1; }
  .grid { stroke: var(--border-subtle); stroke-width: 1; }
  .chip rect { fill: var(--bg-card); stroke: var(--border); }
  .chip text { font: 600 11px var(--font-sans); fill: var(--fg); font-variant-numeric: tabular-nums; }
  .ax { font: 11px var(--font-sans); fill: var(--fg-muted); font-variant-numeric: tabular-nums; }
  path { fill: none; stroke-width: 2; stroke-linejoin: round; }
  .tot { stroke: var(--fg); }
  .held { stroke: var(--fg-muted); stroke-width: 1.5; stroke-dasharray: 3 3; }
  .end { fill: var(--fg); stroke: var(--bg-card); stroke-width: 2; }
  .key { display: flex; gap: 18px; align-items: center; flex-wrap: wrap; font-size: var(--text-caption); color: var(--fg-muted); margin-top: 8px; }
  .k { display: inline-flex; align-items: center; gap: 6px; }
  .k i { display: inline-block; }
  .k-line { width: 18px; height: 2px; background: var(--fg); }
  .k-dash { width: 2px; height: 12px; border-left: 2px dashed var(--fg-muted); }
  .k-dot { width: 9px; height: 9px; border-radius: 50%; background: var(--fg); }
</style>
