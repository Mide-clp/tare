<!--
  The close look (close=1): the trades of other people in the same pool, five minutes each side of the picked trade.
  They show as a stepped line, in percent from the market price. The market price is dashed.
  The price range in the block of the trade is a soft band.
  The trade is in berry, with its cost drawn as the drop from the market price, in its parts.
  Reads the swap detail: series, band, fair_price, swap_price, arrival, split. The line traces once for each session.
-->
<script lang="ts">
  import { pct } from '../../lib/format';
  import { num, plural, MINUS } from '../../lib/format';
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import { lin, bpsStep, px, firstView, reduced } from './chart';
  import type { SwapDetail } from './data';

  let { detail }: { detail: SwapDetail } = $props();
  let w = $state(0), h = $state(0);
  const narrow = $derived(w < 600);
  const m = $derived(narrow ? { l: 52, r: 52, t: 30, b: 34 } : { l: 68, r: 60, t: 30, b: 36 });
  const box = $derived({ x: m.l, y: m.t, w: Math.max(10, w - m.l - m.r), h: Math.max(10, h - m.t - m.b) });

  const s = $derived(detail.swap);
  const fair = $derived(s.fair_price ?? 0);
  const t0 = $derived(+new Date(s.at));
  const bp = (p: number) => (fair ? (p / fair - 1) * 1e4 : 0);
  const ser = $derived(detail.series.map((p) => ({ dt: (+new Date(p.at) - t0) / 1000, v: bp(p.price), arrival: p.trade_id === detail.arrival?.trade_id })).filter((p) => Math.abs(p.dt) <= 300));
  const sv = $derived(s.swap_price != null ? bp(s.swap_price) : 0);
  const vals = $derived([...ser.map((p) => p.v), sv, 0, ...(detail.band ? [bp(detail.band.lo), bp(detail.band.hi)] : [])]);
  const step = $derived(bpsStep(Math.max(...vals) - Math.min(...vals) + 40, narrow ? 5 : 7));
  const lo = $derived(Math.floor((Math.min(...vals) - 15) / step) * step);
  const hi = $derived(Math.ceil((Math.max(...vals) + 15) / step) * step);
  const x = $derived(lin(-300, 300, box.x, box.x + box.w));
  const y = $derived(lin(lo, hi, box.y + box.h, box.y));
  const yTicks = $derived(Array.from({ length: Math.round((hi - lo) / step) + 1 }, (_, i) => lo + i * step));
  const xTicks = $derived(narrow ? [-300, -120, 0, 120, 300] : [-300, -240, -180, -120, -60, 0, 60, 120, 180, 240, 300]);
  const minLabel = (v: number) => (v === 0 ? 'your trade' : `${v > 0 ? '+' : MINUS}${Math.abs(v / 60)} min`);
  const signedPct = (v: number) => (Math.abs(v) < 0.5 ? '0' : `${v > 0 ? '+' : MINUS}${num(Math.abs(v) / 100, step < 100 ? 2 : 1)}%`);

  const path = $derived.by(() => {
    if (!ser.length) return '';
    let d = `M${x(ser[0].dt).toFixed(1)} ${y(ser[0].v).toFixed(1)}`;
    for (let i = 1; i < ser.length; i++) d += `H${x(ser[i].dt).toFixed(1)}V${y(ser[i].v).toFixed(1)}`;
    return d;
  });

  // The drop from the market price to the trade, in its parts. Only the parts that cost take length.
  // A part in favour of the trade takes no length.
  const drop = $derived.by(() => {
    const sp = detail.split;
    if (!sp) return [];
    const parts = sp.joined ? [['joined', sp.impact_bps ?? 0], ['fees', sp.fees_bps ?? 0]] : [['impact', sp.impact_bps ?? 0], ['timing', sp.timing_bps ?? 0], ['fees', sp.fees_bps ?? 0]];
    const pos = parts.map(([k, v]) => [k, Math.max(0, v as number)] as [string, number]);
    const tot = pos.reduce((a, [, v]) => a + v, 0) || 1;
    const fy = y(0), sy = y(sv), len = Math.abs(sy - fy), dir = sy > fy ? 1 : -1;
    let at = fy;
    return pos.map(([k, v]) => { const hh = (len * v) / tot; const r = { k, y: dir > 0 ? at : at - hh, h: hh }; at += dir * hh; return r; }).filter((r) => r.h > 0.5);
  });
  // The trade label: right of the dot when it fits, else left, else under it. Never cut it at the edge.
  // About 6.4 px for each character at 12 px.
  const tw = (t: string) => t.length * 6.4;
  const mine = $derived(s.cost_bps != null ? `Your ${s.side}: ${pct(s.cost_bps)} worse, with fees` : '');
  const mineAt = $derived.by(() => {
    const cx = x(0), cy = y(sv), below = cy < box.y + box.h / 2, ty = cy + (below ? 22 : -14);
    if (cx + 14 + tw(mine) <= w - 6) return { x: cx + 14, y: ty, anchor: 'start' as const, l: cx + 14, r: cx + 14 + tw(mine) };
    if (cx - 14 - tw(mine) >= 6) return { x: cx - 14, y: ty, anchor: 'end' as const, l: cx - 14 - tw(mine), r: cx - 14 };
    const l = Math.max(6, Math.min(w - 6 - tw(mine), cx - tw(mine) / 2));
    return { x: l, y: cy + (below ? 30 : -22), anchor: 'start' as const, l, r: l + tw(mine) };
  });
  // "Market price" is at the right end of its line, or at the left end when the trade label is in the way.
  const fairAtLeft = $derived(!!mine && Math.abs(mineAt.y - (y(0) - 7)) < 16 && mineAt.r > box.x + box.w - 8 - tw('Market price') - 30);
  const trace = firstView('costs-close-trace') && !reduced();
</script>

<div class="fill" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0}
    <svg class="chart" width={w} height={h} role="img" aria-label="Other trades in the same pool, five minutes either side of yours, against the market price. Your {s.side} came out {pct(s.cost_bps)} worse, with fees.">
      {#each yTicks as v (v)}
        <line class="grid-line" x1={box.x} x2={box.x + box.w} y1={px(y(v))} y2={px(y(v))} />
        <text x={box.x - 10} y={y(v) + 4} text-anchor="end">{signedPct(v)}</text>
      {/each}
      <text class="ax-unit" x={box.x + box.w} y={box.y - 14} text-anchor="end">From the market price</text>
      {#each xTicks as t (t)}<text x={x(t)} y={box.y + box.h + 22} text-anchor="middle">{minLabel(t)}</text>{/each}

      {#if detail.band && Math.abs(y(bp(detail.band.lo)) - y(bp(detail.band.hi))) >= 0}
        {@const b0 = y(bp(detail.band.hi))}
        {@const b1 = y(bp(detail.band.lo))}
        <rect class="range" x={box.x} y={Math.min(b0, b1)} width={box.w} height={Math.max(3, Math.abs(b1 - b0))} />
        <text class="lbl-m halo" x={box.x + 8} y={Math.max(b0, b1) + 15}>Where {plural(detail.comparables.length, 'other trade')} of about your size landed</text>
      {/if}

      {#if path}<path class="ln" class:trace d={path} pathLength="1" />{/if}
      {#each ser as q, i (i)}
        {#if q.arrival}<rect class="mk-fill" x={Math.round(x(q.dt)) - 2.5} y={Math.round(y(q.v)) - 2.5} width="5" height="5" />
        {:else}<rect class="mk-open" x={Math.round(x(q.dt)) - 1.5} y={Math.round(y(q.v)) - 1.5} width="3" height="3" />{/if}
      {/each}

      <line class="ln-ref" x1={box.x} x2={box.x + box.w} y1={px(y(0))} y2={px(y(0))} />
      <text class="lbl halo" x={fairAtLeft ? box.x + 8 : box.x + box.w - 8} y={y(0) - 7} text-anchor={fairAtLeft ? 'start' : 'end'}>Market price</text>

      <line class="xh-line" x1={px(x(0))} x2={px(x(0))} y1={box.y} y2={box.y + box.h} />
      {#each drop as r (r.k)}<rect class="tp-{r.k}" x={px(x(0)) - 4.5} y={r.y} width="8" height={Math.max(0.5, r.h)} />{/each}
      <circle class="dot-ring" cx={x(0)} cy={y(sv)} r="10" />
      <circle class="dot is-cost" cx={x(0)} cy={y(sv)} r="5" />
      {#if mine}<text class="lbl halo" x={mineAt.x} y={mineAt.y} text-anchor={mineAt.anchor}>{mine}</text>{/if}
    </svg>
    <ChartMark label="From the market price" x={box.x + box.w} y={box.y - 14} before />
    {#if fairAtLeft}<ChartMark label="Market price" kind="legend" x={box.x + 8} y={y(0) - 7} anchor="start" />
    {:else}<ChartMark label="Market price" kind="legend" x={box.x + box.w - 8} y={y(0) - 7} before />{/if}
    {#if detail.band}<ChartMark label="Prices at the moment of your trade" key="costs:Prices in your trade's block" kind="legend" x={box.x + 8} y={Math.max(y(bp(detail.band.hi)), y(bp(detail.band.lo))) + 15} anchor="start" />{/if}
  {/if}
</div>

<style>
  .fill { position: absolute; inset: 0; }
  .halo { paint-order: stroke; stroke: var(--bg-sunk); stroke-width: 4px; stroke-linejoin: round; }
  .mk-fill { fill: var(--fg); }
  .mk-open { fill: var(--bg-card); stroke: var(--fg); stroke-width: 1.2; }
  .tp-joined { fill: color-mix(in oklch, var(--tare) 50%, var(--tare-2)); }
  .trace { stroke-dasharray: 1; stroke-dashoffset: 1; animation: close-trace 400ms var(--ease-enter, cubic-bezier(.2, 0, 0, 1)) forwards; }
  @keyframes close-trace { to { stroke-dashoffset: 0; } }
  @media (prefers-reduced-motion: reduce) { .trace { animation: none; stroke-dashoffset: 0; } }
</style>
