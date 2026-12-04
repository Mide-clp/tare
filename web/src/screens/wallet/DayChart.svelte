<!--
  Day by day (Your wallet, wallet.js drawFlow): SOL in above the zero line, SOL out below it, one pair of bars a day,
  and the balance at the end of each day as a line on its own scale at the right. Days with no transaction keep the
  last balance (nothing moved). A click, or Enter on a focused day, picks it. Bars ink in and the line traces once per
  session; under reduced motion the bars fade in and the line is drawn.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { num } from '../../lib/format';
  import { dayMonth } from '../../lib/format';
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import { firstView, stepDec, ticks as tickOf } from './data';
  import { reducedMotion } from '../../lib/theme.svelte';

  type Day = { day: string; sol_in: number; sol_out: number; txs: number };
  let { days, balance, showBal = true, picked = -1, onpick, inkKey }: {
    days: Day[]; balance: { day: string; sol: number }[]; showBal?: boolean; picked?: number; onpick: (i: number) => void; inkKey: string;
  } = $props();

  let w = $state(0), h = $state(0);
  const hand = $derived(w > 0 && w < 600);
  const m = $derived({ l: hand ? 40 : 52, r: showBal ? (hand ? 48 : 64) : 20, t: 40, b: 30 });
  const box = $derived({ x: m.l, y: m.t, w: Math.max(40, w - m.l - m.r), h: Math.max(40, h - m.t - m.b) });
  const n = $derived(Math.max(1, days.length));
  const Y = $derived(tickOf(-Math.max(0, ...days.map((d) => d.sol_out)), Math.max(0, ...days.map((d) => d.sol_in)), 5));
  /** the balance carried over days without a transaction, from the first day that has one */
  const bal = $derived.by(() => {
    const byDay = new Map(balance.map((b) => [b.day, b.sol]));
    let last: number | null = null;
    return days.map((d) => { const v = byDay.get(d.day); if (v != null) last = v; return last; });
  });
  const B = $derived(tickOf(0, Math.max(0, ...bal.filter((v): v is number => v != null)), 4));
  const x = (i: number) => box.x + ((i + 0.5) / n) * box.w;
  const y = (v: number) => box.y + box.h - ((v - Y.lo) / Math.max(1e-12, Y.hi - Y.lo)) * box.h;
  const yb = (v: number) => box.y + box.h - ((v - B.lo) / Math.max(1e-12, B.hi - B.lo)) * box.h;
  const px = (v: number) => Math.round(v) + 0.5;
  const bw = $derived(Math.max(3, Math.floor((box.w / n) * 0.5)));
  const every = $derived(hand ? 10 : 5);
  /** day labels on the 1st and every 5th (10th on the phone), never closer than 44 px (28 on the phone) */
  const dayTicks = $derived.by(() => {
    const out: number[] = [];
    days.forEach((d, i) => {
      const dd = new Date(d.day + 'T00:00:00Z').getUTCDate();
      if (!(dd === 1 || dd % every === 0)) return;
      const prev = out[out.length - 1];
      if (prev != null && x(i) - x(prev) < (hand ? 28 : 44)) { if (dd === 1) out[out.length - 1] = i; return; }
      out.push(i);
    });
    return out;
  });
  const line = $derived(bal.map((v, i) => (v == null ? null : [x(i), yb(v)] as const)).filter((p): p is readonly [number, number] => !!p));
  const path = $derived(line.map((p, i) => `${i ? 'L' : 'M'}${p[0].toFixed(1)} ${p[1].toFixed(1)}`).join(''));
  const ink = firstView(untrack(() => inkKey));
  const trace = firstView(untrack(() => inkKey) + '-line') && !reducedMotion();
  let pathEl = $state<SVGPathElement | null>(null);
  $effect(() => {
    if (!pathEl || !trace) return;
    const L = pathEl.getTotalLength();
    pathEl.animate([{ strokeDasharray: `${L}`, strokeDashoffset: `${L}` }, { strokeDasharray: `${L}`, strokeDashoffset: '0' }], { duration: 400, easing: 'cubic-bezier(.2,.8,.2,1)' });
  });
  function key(e: KeyboardEvent, i: number) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onpick(i); } }
</script>

<div class="day-chart" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0 && h > 0}
    <svg class="chart" width={w} height={h} viewBox="0 0 {w} {h}" role="group" aria-label="SOL in and out by day, with the balance">
      {#each Y.list as v (v)}
        <line class={v === 0 ? 'wl-zero' : 'grid-line'} x1={box.x} x2={box.x + box.w} y1={px(y(v))} y2={px(y(v))} />
        <text x={box.x - 10} y={y(v) + 4} text-anchor="end">{num(Math.abs(v), stepDec(Y.step))}</text>
      {/each}
      {#if showBal}
        {#each B.list as v (v)}<text x={box.x + box.w + 10} y={yb(v) + 4}>{num(v, stepDec(B.step))}</text>{/each}
        <text class="ax-unit" x={w - 52} y={box.y - 18} text-anchor="end">Balance, SOL</text>
      {/if}
      <text class="ax-unit" x="12" y={box.y - 18}>In and out, SOL</text>
      {#each dayTicks as i (i)}
        {@const dd = new Date(days[i].day + 'T00:00:00Z').getUTCDate()}
        <text x={x(i)} y={box.y + box.h + 20} text-anchor="middle">{hand ? String(dd) : dayMonth(days[i].day + 'T00:00:00Z')}</text>
      {/each}
      {#if picked >= 0 && picked < days.length}
        <rect class="wl-daybg" x={x(picked) - bw / 2 - 5} y={box.y} width={bw + 10} height={box.h} rx="6" />
      {/if}
      {#each days as d, i (d.day)}
        {@const on = i === picked}
        {@const cx = Math.round(x(i))}
        {@const delay = ink ? `${Math.min(400, i * 12)}ms` : undefined}
        {#if d.sol_in > 0}<rect class="wl-in" class:is-on={on} class:ink style:animation-delay={delay} x={cx - bw / 2} y={y(d.sol_in)} width={bw} height={Math.max(1, y(0) - y(d.sol_in) - 1)} rx={Math.min(3, bw / 2)} />{/if}
        {#if d.sol_out > 0}<rect class="wl-out" class:is-on={on} class:ink style:animation-delay={delay} x={cx - bw / 2} y={y(0) + 1} width={bw} height={Math.max(1, y(-d.sol_out) - y(0) - 1)} rx={Math.min(3, bw / 2)} />{/if}
      {/each}
      {#if showBal && path}
        <path class="ln" d={path} bind:this={pathEl} />
        {#each line as p, i (i)}<circle class="wl-bal-dot" cx={p[0]} cy={p[1]} r="2.5" />{/each}
      {/if}
      {#if picked >= 0 && picked < days.length}
        {@const d = days[picked]}
        {@const b = bal[picked]}
        {#if showBal && b != null}
          <circle class="wl-bal-on" cx={x(picked)} cy={yb(b)} r="5" />
        {/if}
        {#if !hand}
          {@const fx = Math.min(Math.max(x(picked), box.x + 90), box.x + box.w - 90)}
          <g class="flag">
            <rect x={fx - 86} y={box.y - 34 + 0} width="172" height="22" rx="6" />
            <text x={fx} y={box.y - 19} text-anchor="middle">+{num(d.sol_in, 2)} in, {num(-d.sol_out, 2)} out</text>
          </g>
        {/if}
      {/if}
      {#each days as d, i (d.day)}
        <rect class="hit" x={box.x + (i / n) * box.w} y={box.y} width={box.w / n} height={box.h} role="button" tabindex="-1"
          aria-label="{dayMonth(d.day + 'T00:00:00Z')}: in {num(d.sol_in, 2)} SOL, out {num(d.sol_out, 2)} SOL, {d.txs} transactions"
          onclick={() => onpick(i)} onkeydown={(e) => key(e, i)}><title>{dayMonth(d.day + 'T00:00:00Z')}: in {num(d.sol_in, 2)}, out {num(d.sol_out, 2)} SOL, {d.txs} transactions</title></rect>
      {/each}
    </svg>
    <ChartMark label="In and out, SOL" x={12} y={box.y - 18} anchor="start" />
    {#if showBal}<ChartMark label="Balance, SOL" x={w - 52} y={box.y - 18} before />{/if}
  {/if}
</div>

<style>
  .day-chart { position: absolute; inset: 0; }
  .wl-zero { stroke: var(--border); stroke-width: 1; shape-rendering: crispEdges; }
  .wl-in { fill: var(--border-strong); }
  .wl-out { fill: var(--border); }
  .wl-in.is-on { fill: var(--fg); } .wl-out.is-on { fill: var(--fg-muted); }
  .wl-daybg { fill: var(--bg-card); }
  .wl-bal-dot { fill: var(--fg); stroke: var(--bg-sunk); stroke-width: 1; }
  .wl-bal-on { fill: var(--fg); stroke: var(--bg-card); stroke-width: 2; }
  .hit { fill: transparent; cursor: pointer; outline: none; }
  .flag rect { fill: var(--bg-card); stroke: var(--border-subtle); }
  .flag text { fill: var(--fg); font-weight: 500; }
  .ink { animation: ink-in 120ms ease-out both; }
  @keyframes ink-in { from { opacity: 0; } }
</style>
