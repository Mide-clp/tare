<!--
  The field (Every trade): one dot for each priced trade, cost (percent of the trade) against size (SOL, log axis).
  A stepped line shows the typical cost in each size band (by_size medians).
  The picked trade is in berry, with its ring and crosshair flags.
  The ruler reads the typical cost at a size. Drag it, or use [ and ] on the keyboard.
  First view, once for each session: the line traces in 400 ms, and the dots ink in (120 ms each, staggered, 400 ms total).
  Under reduced motion, the dots only fade and the line shows at once.
-->
<script lang="ts">
  import { pct as pctFig } from '../../lib/format';
  import { num } from '../../lib/format';
  import { pct } from '../../lib/format';
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import { lin, log, logTicks, ladderBelow, ladderAbove, bpsStep, px, firstView, reduced } from './chart';
  import type { SizeBand } from './data';

  export type FieldPoint = { id: number; sig: string; size: number; bps: number; title: string };
  let { points, bands, selected = null, zoom = 1, rider = null, pendingNote = null, showLine = true, hint, onpick, onrider }: {
    points: FieldPoint[]; bands: SizeBand[]; selected?: string | null; zoom?: number; rider?: number | null;
    pendingNote?: string | null; showLine?: boolean; hint?: string; onpick: (sig: string) => void; onrider: (size: number, done: boolean) => void;
  } = $props();

  let w = $state(0), h = $state(0);
  const narrow = $derived(w < 600);
  // The top margin holds the hint ("Click a dot to see that trade") above the plot, clear of the ticks and tools.
  const m = $derived(narrow ? { l: 44, r: 52, t: hint ? 52 : 24, b: 44 } : { l: 60, r: 64, t: hint ? 40 : 24, b: 46 });
  const box = $derived({ x: m.l, y: m.t, w: Math.max(10, w - m.l - m.r), h: Math.max(10, h - m.t - m.b) });

  const sizes = $derived(points.map((p) => p.size));
  const xLo = $derived(sizes.length ? ladderBelow(Math.min(...sizes) * 0.8) : 0.1);
  const xFull = $derived(sizes.length ? ladderAbove(Math.max(...sizes) * 1.25) : 20);
  // Zoom shortens the axis from the right, towards the small trades.
  const xHi = $derived(xLo * (xFull / xLo) ** (1 / zoom));
  const x = $derived(log(xLo, xHi, box.x, box.x + box.w));

  const bpsAll = $derived(points.map((p) => p.bps));
  const step = $derived(bpsStep(Math.max(400, ...bpsAll) - Math.min(0, ...bpsAll)));
  const yHi = $derived(Math.max(points.length ? step * 2 : 400, Math.ceil(Math.max(0, ...bpsAll) / step) * step));
  const yLo = $derived(Math.min(...bpsAll, 0) < -step * 0.25 ? Math.floor(Math.min(...bpsAll) / step) * step : 0);
  const y = $derived(lin(yLo, yHi, box.y + box.h, box.y));
  const yTicks = $derived(Array.from({ length: Math.round((yHi - yLo) / step) + 1 }, (_, i) => yLo + i * step));
  const xTicks = $derived(logTicks(xLo, xHi));
  const yDec = $derived(step < 100 ? 1 : 0);

  const shown = $derived(points.filter((p) => p.size <= xHi * 1.02));
  const line = $derived.by(() => {
    const bs = bands.filter((b) => b.n && b.median_bps != null && (b.hi ?? Infinity) > xLo && b.lo < xHi);
    let d = '';
    bs.forEach((b, i) => {
      const x0 = Math.max(x(Math.max(b.lo, xLo)), box.x), x1 = Math.min(x(b.hi ?? xHi * 10), box.x + box.w), yy = y(b.median_bps!).toFixed(1);
      d += (i ? `V${yy}` : `M${x0.toFixed(1)} ${yy}`) + `H${x1.toFixed(1)}`;
    });
    return { d, first: bs[0] ? { x: Math.max(x(Math.max(bs[0].lo, xLo)), box.x), y: y(bs[0].median_bps!) } : null };
  });
  const sel = $derived(points.find((p) => p.sig === selected) ?? null);
  const bandAt = (s: number) => bands.find((b) => s >= b.lo && s < (b.hi ?? Infinity) && b.n) ?? null;

  // First view motions, once for each session.
  const trace = firstView('costs-trace') && !reduced();
  const ink = firstView('costs-ink');
  const inkStep = $derived(Math.min(12, 280 / Math.max(1, points.length)));

  let svg = $state<SVGSVGElement | null>(null);
  function drag(e: PointerEvent) {
    const t = e.currentTarget as Element;
    t.setPointerCapture(e.pointerId);
    const move = (ev: PointerEvent, done: boolean) => {
      const r = svg!.getBoundingClientRect();
      const v = Math.min(xHi, Math.max(xLo, x.inv(ev.clientX - r.left)));
      onrider(+v.toPrecision(2), done);
    };
    const mv = (ev: PointerEvent) => move(ev, false);
    const up = (ev: PointerEvent) => { move(ev, true); t.removeEventListener('pointermove', mv as EventListener); t.removeEventListener('pointerup', up as EventListener); };
    t.addEventListener('pointermove', mv as EventListener);
    t.addEventListener('pointerup', up as EventListener);
  }
  const flagW = (s: string) => s.length * 6.6 + 14;
  // Each step of the size axis is about double the last. The title says so where it fits.
  // That is about 6.2 px for each character at 12 px, plus 24 px for the mark before it.
  const LONG = 'Trade size, SOL (each step is about twice the last)';
  const sizeTitle = $derived(box.w >= LONG.length * 6.2 + 32 ? LONG : 'Trade size, SOL');
</script>

<div class="fill" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0}
    <svg bind:this={svg} class="chart" width={w} height={h} role="img" aria-label="Cost against size, one dot per trade. {shown.length} trades shown.">
      <defs><clipPath id="costs-field-clip"><rect x={box.x - 6} y={box.y - 8} width={box.w + 12} height={box.h + 16} /></clipPath></defs>
      {#each yTicks as v (v)}
        <line class="grid-line" x1={box.x} x2={box.x + box.w} y1={px(y(v))} y2={px(y(v))} />
        <text x={box.x - 10} y={y(v) + 4} text-anchor="end">{pct(v, yDec)}</text>
      {/each}
      {#each xTicks as t (t)}<text x={x(t)} y={box.y + box.h + 20} text-anchor="middle">{num(t, t < 1 ? (t < 0.1 ? 2 : 1) : 0)}</text>{/each}
      <text class="ax-unit" x={box.x + box.w} y={h - 4} text-anchor="end">{sizeTitle}</text>
      <text class="ax-unit" x={box.x - 10} y={box.y - 10} text-anchor="end">Cost</text>

      <g clip-path="url(#costs-field-clip)">
        {#if showLine && line.d}
          <path class="ln" class:trace d={line.d} pathLength="1" />
        {/if}
        {#each shown as p, i (p.id)}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <circle class="dot" class:ink class:is-cost={p.sig === selected} cx={x(p.size)} cy={y(p.bps)} r="4" style:animation-delay="{i * inkStep}ms" onclick={() => onpick(p.sig)}><title>{p.title}</title></circle>
        {/each}
      </g>
      {#if showLine && line.first}<text class="lbl halo" x={line.first.x + 8} y={line.first.y - 10}>Your typical cost</text>{/if}

      {#if rider != null}
        {@const rx = px(x(Math.min(xHi, Math.max(xLo, rider))))}
        {@const b = bandAt(rider)}
        {@const sl = `${num(rider, rider < 1 ? 2 : 1)} SOL`}
        <g class="rider">
          <line class="ln-ref" x1={rx} x2={rx} y1={box.y} y2={box.y + box.h} />
          <path class="head" d="M{rx - 5} {box.y + box.h + 1}H{rx + 5}L{rx} {box.y + box.h - 7}Z" />
          <g class="flag"><rect x={rx - flagW(sl) / 2} y={box.y + box.h + 6} width={flagW(sl)} height="20" rx="4" /><text x={rx} y={box.y + box.h + 20} text-anchor="middle">{sl}</text></g>
          {#if b?.median_bps != null}
            {@const pl = pctFig(b.median_bps)}
            {@const fx = Math.max(2, box.x - 6 - flagW(pl))}
            <line class="ln-ref" x1={box.x} x2={rx} y1={px(y(b.median_bps))} y2={px(y(b.median_bps))} />
            <g class="flag"><rect x={fx} y={y(b.median_bps) - 10} width={flagW(pl)} height="20" rx="4" /><text x={fx + flagW(pl) / 2} y={y(b.median_bps) + 4} text-anchor="middle">{pl}</text></g>
          {/if}
          <rect class="grab" x={rx - 10} y={box.y} width="20" height={box.h + 24} onpointerdown={drag} role="presentation" />
        </g>
      {/if}

      {#if sel && sel.size <= xHi * 1.02}
        {@const sx = x(sel.size)}
        {@const sy = y(sel.bps)}
        {@const yl = pctFig(sel.bps)}
        {@const xl = `${num(sel.size, 2)} SOL`}
        <line class="xh-line" x1={px(sx)} x2={px(sx)} y1={box.y} y2={box.y + box.h} />
        <line class="xh-line" x1={box.x} x2={box.x + box.w} y1={px(sy)} y2={px(sy)} />
        {@const fx = Math.max(2, box.x - 6 - flagW(yl))}
        <g class="flag"><rect x={fx} y={sy - 10} width={flagW(yl)} height="20" rx="4" /><text x={fx + flagW(yl) / 2} y={sy + 4} text-anchor="middle">{yl}</text></g>
        {#if rider == null}<g class="flag"><rect x={sx - flagW(xl) / 2} y={box.y + box.h + 6} width={flagW(xl)} height="20" rx="4" /><text x={sx} y={box.y + box.h + 20} text-anchor="middle">{xl}</text></g>{/if}
        <circle class="dot-ring" cx={sx} cy={sy} r="9" />
        <circle class="dot is-cost" cx={sx} cy={sy} r="5" />
      {/if}
      {#if hint && !sel}<text class="lbl-m hint" x={narrow ? box.x : box.x + box.w / 2} y={narrow ? 20 : 22} text-anchor={narrow ? 'start' : 'middle'}>{hint}</text>{/if}
      {#if pendingNote}<text class="lbl-m" x={box.x + box.w - 8} y={box.y + 18} text-anchor="end">{pendingNote}</text>{/if}
    </svg>
    <ChartMark label={sizeTitle} key="Trade size, SOL" x={box.x + box.w} y={h - 4} before side="bottom" />
    <ChartMark label="Cost" x={box.x - 10} y={box.y - 10} />
    {#if showLine && line.first}<ChartMark label="Your typical cost" kind="legend" x={line.first.x + 8} y={line.first.y - 10} anchor="start" />{/if}
  {/if}
</div>

<style>
  .fill { position: absolute; inset: 0; }
  .halo { paint-order: stroke; stroke: var(--bg-sunk); stroke-width: 4px; stroke-linejoin: round; }
  .flag rect { fill: var(--fg); }
  .chart .flag text { fill: var(--bg-card); font-weight: 500; }
  .head { fill: var(--fg); }
  .grab { fill: transparent; cursor: ew-resize; touch-action: none; }
  .trace { stroke-dasharray: 1; stroke-dashoffset: 1; animation: costs-trace 400ms var(--ease-enter, cubic-bezier(.2, 0, 0, 1)) forwards; }
  @keyframes costs-trace { to { stroke-dashoffset: 0; } }
  .dot.ink { animation: costs-ink 120ms ease-out both; transform-box: fill-box; transform-origin: center; }
  @keyframes costs-ink { from { opacity: 0; transform: scale(.4); } }
  @keyframes costs-ink-fade { from { opacity: 0; } }
  @media (prefers-reduced-motion: reduce) {
    .trace { animation: none; stroke-dashoffset: 0; }
    .dot.ink { animation-name: costs-ink-fade; }
  }
</style>
