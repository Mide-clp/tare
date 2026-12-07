<!--
  One token's chart: your trades of the token on a time axis, each at the price it got, as a percent
  from the first one in view. Buys are ink dots, sells hollow rings, trades left out of the costs dashed. The picked
  trade is berry with a ring that breathes when idle, a dashed time line and its cost beside it (desk). The range
  control (1 d, 7 d, 30 d; [ and ]) is the Stage's tools (Token.svelte). Dots ink in once per token and range per session.
  The API has no hourly market price for a token yet (see the report), so no price line is drawn.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { MINUS, num, pct } from '../../lib/format';
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import type { Swap } from '../../lib/api';
  import { clock, firstView, ticks as tickOf } from '../wallet/data';

  let { swaps, series = [], from, to, range, picked = null, onpick, sym, inkKey }: {
    swaps: Swap[]; from: string; to: string; range: number; picked?: string | null;
    /** the market price hour by hour in SOL (TokenView.series), drawn as a line under the trades when they are priced in SOL */
    series?: { at: string; price_sol: number }[];
    onpick: (sig: string | null) => void; sym: string; inkKey: string;
  } = $props();

  let w = $state(0), h = $state(0);
  const AXIS = 'Price, % above or below your first trade shown';
  const hand = $derived(w > 0 && w < 600);
  const m = $derived({ l: hand ? 48 : 60, r: hand ? 56 : 64, t: 44, b: 32 });
  const box = $derived({ x: m.l, y: m.t, w: Math.max(40, w - m.l - m.r), h: Math.max(40, h - m.t - m.b) });
  /** the window: the report's whole span for 30 d, else the last day or week up to just after the last trade */
  const t1 = $derived.by(() => {
    if (range >= 30) return +new Date(to);
    const last = Math.max(...swaps.map((x) => +new Date(x.at)));
    return Math.min(+new Date(to), last + range * 864e5 * 0.06);
  });
  const t0 = $derived(range >= 30 ? Math.min(+new Date(from), t1 - 30 * 864e5) : t1 - range * 864e5);
  /** one price unit only (the one most trades were priced in), so the percents compare */
  const unit = $derived.by(() => {
    const n = new Map<string, number>();
    for (const x of swaps) if (x.swap_price) n.set(x.price_unit, (n.get(x.price_unit) ?? 0) + 1);
    return [...n.entries()].sort((a, b) => b[1] - a[1])[0]?.[0] ?? 'SOL';
  });
  const shown = $derived(swaps.filter((x) => x.swap_price && x.price_unit === unit && +new Date(x.at) >= t0 && +new Date(x.at) <= t1)
    .sort((a, b) => +new Date(a.at) - +new Date(b.at)));
  const line = $derived(unit === 'SOL' ? series.filter((p) => p.price_sol > 0 && +new Date(p.at) >= t0 && +new Date(p.at) <= t1) : []);
  const base = $derived(shown[0]?.swap_price ?? line[0]?.price_sol ?? 1);
  const rel = (p: number) => (p / base - 1) * 100;
  const all = $derived([...shown.map((x) => rel(x.swap_price!)), ...line.map((p) => rel(p.price_sol))]);
  const Y = $derived(tickOf(Math.min(0, ...all), Math.max(0, ...all), hand ? 4 : 6));
  const x = (t: number) => box.x + ((t - t0) / Math.max(1, t1 - t0)) * box.w;
  const y = (v: number) => box.y + box.h - ((v - Y.lo) / Math.max(1e-12, Y.hi - Y.lo)) * box.h;
  const px = (v: number) => Math.round(v) + 0.5;
  const yl = (v: number) => (v === 0 ? '0%' : (v > 0 ? '+' : MINUS) + num(Math.abs(v), Y.step < 1 ? 1 : 0) + '%');
  const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const xticks = $derived.by(() => {
    const out: { t: number; l: string }[] = [];
    if (range === 1) {
      const s = Math.ceil(t0 / (6 * 36e5)) * 6 * 36e5;
      for (let t = s; t <= t1; t += 6 * 36e5) out.push({ t, l: String(new Date(t).getHours()).padStart(2, '0') + ':00' });
    } else {
      const every = range === 7 ? (hand ? 2 : 1) : hand ? 10 : 5;
      const s = Math.ceil(t0 / 864e5) * 864e5;
      for (let t = s; t <= t1; t += 864e5) {
        const d = new Date(t), dd = d.getDate();
        if (range === 7 ? Math.round((t - s) / 864e5) % every === 0 : dd === 1 || dd % every === 0) out.push({ t, l: hand ? String(dd) : `${dd} ${MON[d.getMonth()]}` });
      }
    }
    // a label too close to the one before it (30 Nov beside 1 Dec) is dropped
    const keep: { t: number; l: string }[] = [];
    for (const k of out.filter((k) => x(k.t) > box.x + 8 && x(k.t) < box.x + box.w - 8)) if (!keep.length || x(k.t) - x(keep[keep.length - 1].t) >= 44) keep.push(k);
    return keep;
  });
  const sel = $derived(swaps.find((s) => s.signature === picked) ?? null);
  const selIn = $derived(!!sel && shown.includes(sel));
  const ink = $derived(firstView(untrack(() => inkKey) + ':' + range + ':' + sym));
  const side = (s: Swap) => (s.side === 'buy' ? 'Buy' : 'Sell');
</script>

<div class="price" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0 && h > 0}
    <svg class="chart" width={w} height={h} viewBox="0 0 {w} {h}" role="group" aria-label="Your {sym} trades at the price each got">
      {#each Y.list as v (v)}
        <line class={v === 0 ? 'zero' : 'grid-line'} x1={box.x} x2={box.x + box.w} y1={px(y(v))} y2={px(y(v))} />
        <text x={box.x - 10} y={y(v) + 4} text-anchor="end">{yl(v)}</text>
      {/each}
      <!-- the dots are each trade's price against the first in view, so the title says so (copy's token:Price says SOL) -->
      <text class="ax-unit" x={12} y={box.y - 22} text-anchor="start">{AXIS}</text>
      {#each xticks.filter((k) => !(sel && selIn && Math.abs(x(k.t) - x(+new Date(sel.at))) < 60)) as k (k.t)}<text x={x(k.t)} y={box.y + box.h + 20} text-anchor="middle">{k.l}</text>{/each}
      {#if line.length > 1}
        <!-- the price hour by hour; a gap of more than 3 hours with no candle breaks the line -->
        <path class="pc-line" d={line.map((p, i) => `${i && +new Date(p.at) - +new Date(line[i - 1].at) <= 3 * 36e5 ? 'L' : 'M'}${x(+new Date(p.at)).toFixed(1)},${y(rel(p.price_sol)).toFixed(1)}`).join('')} />
      {/if}
      {#if !shown.length}
        <text class="lbl-m" x={box.x + 10} y={box.y + 16}>{swaps.length ? 'No trade in this view. Try a longer one.' : `No ${sym} trades yet.`}</text>
      {/if}
      {#if sel && selIn}
        {@const cx = x(+new Date(sel.at))}
        <line class="xh-line" x1={px(cx)} x2={px(cx)} y1={box.y} y2={box.y + box.h} />
        <g class="xflag"><rect x={cx - 48} y={box.y + box.h + 6} width="96" height="20" rx="6" /><text x={cx} y={box.y + box.h + 20} text-anchor="middle">{clock(sel.at)}</text></g>
      {/if}
      {#each shown as s, i (s.signature)}
        {@const out = s.status !== 'priced'}
        <circle class={out ? 'tk-out' : s.side === 'buy' ? 'tk-buy' : 'tk-sell'} class:ink style:animation-delay={ink ? `${Math.min(400, i * 12)}ms` : undefined}
          cx={x(+new Date(s.at))} cy={y(rel(s.swap_price!))} r="4.5" role="button" tabindex="-1"
          aria-label="{clock(s.at)}, {s.side} {num(s.size_sol, 2)} SOL{s.cost_bps != null && !out ? `, cost ${pct(s.cost_bps)}` : ''}"
          onclick={() => onpick(picked === s.signature ? null : s.signature)} onkeydown={(e) => { if (e.key === 'Enter') onpick(s.signature); }}>
          <title>{clock(s.at)}, {s.side} {num(s.size_sol, 2)} SOL{s.cost_bps != null && !out ? `, cost ${pct(s.cost_bps)}` : ''}</title>
        </circle>
      {/each}
      {#if sel && selIn}
        {@const cx = x(+new Date(sel.at))}
        {@const cy = y(rel(sel.swap_price!))}
        <circle class="dot-ring" {cx} {cy} r="10" />
        <circle class="tk-on" {cx} {cy} r="6" />
        {#if !hand && sel.status === 'priced' && sel.cost_bps != null}
          {@const left = cx > box.x + box.w * 0.7}
          <text class="lbl tk-lab" x={cx + (left ? -16 : 16)} y={cy + 4} text-anchor={left ? 'end' : 'start'}>{side(sel)}, cost {pct(sel.cost_bps)}</text>
        {/if}
      {:else if sel}
        <text class="lbl-m" x={box.x + 10} y={box.y + 16}>The picked trade is outside this view: {clock(sel.at)}</text>
      {/if}
    </svg>
    <ChartMark label={AXIS} x={12} y={box.y - 22} anchor="start" />
  {/if}
</div>

<style>
  .price { position: absolute; inset: 0; }
  .pc-line { fill: none; stroke: var(--fg-muted); stroke-width: 1.25; stroke-linejoin: round; opacity: 0.7; }
  .zero { stroke: var(--border); stroke-width: 1; shape-rendering: crispEdges; }
  .tk-buy { fill: var(--fg); stroke: var(--bg-sunk); stroke-width: 1.5; cursor: pointer; }
  .tk-sell { fill: var(--bg-sunk); stroke: var(--fg); stroke-width: 2; cursor: pointer; }
  .tk-out { fill: var(--bg-sunk); stroke: var(--fg-faint); stroke-width: 1.5; stroke-dasharray: 2 2; cursor: pointer; }
  .tk-buy:hover, .tk-sell:hover { stroke-width: 3; }
  .tk-on { fill: var(--tare); stroke: var(--bg-card); stroke-width: 2; pointer-events: none; }
  .dot-ring { pointer-events: none; }
  .tk-lab { paint-order: stroke; stroke: var(--bg-sunk); stroke-width: 5px; stroke-linejoin: round; }
  .xflag rect { fill: var(--bg-card); stroke: var(--border-subtle); }
  .xflag text { fill: var(--fg); }
  circle { outline: none; }
  .ink { animation: ink-in 120ms ease-out both; }
  @keyframes ink-in { from { opacity: 0; } }
</style>
