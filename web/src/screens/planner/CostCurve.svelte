<!--
  The chart of Plan a trade: the cost of each size, as a share of the trade, over a size beam with a sliding weight.
  The line and its shaded band (the possible error) come from the API model.
  Past the largest recent trade the line is dashed, because the real cost is likely higher.
  The reading at the chosen size is on the line, with its value at the axis.
  With `split` on, the size of each smaller trade is on the same line.
  Pointer: press and drag anywhere in the well. The weight follows and settles at release
  (520 ms spring; at once under reduced motion).
  Keys: the weight is a slider. Left and Right, or [ and ], step through sizes. Home and End go to the ends.
  The line traces once for each session (400 ms). Under reduced motion it shows at once.
-->
<script lang="ts">
  import { pct } from '../../lib/format';
  import { untrack } from 'svelte';
  import { at, curve as curveOf, STEPS, sizeWords, type Band, type Split } from './model';
  import type { LaneLimit } from './limits';
  import { pct as pctTick, num } from '../../lib/format';
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import { reducedMotion } from '../../lib/theme.svelte';

  let { bands, max = 0, pastLabel = 'Bigger than any recent trade', size, split, showSplit = false, label, onsize, oncommit, hand = false, limits = [], lanePrefix = 'Your limits', laneOne = 'Your limit' }: {
    /** Your limits on the size line (planner/limits.ts laneLimits). With none, there is no lane. */
    limits?: LaneLimit[];
    /** the lead words of the lane, for several limits and for one: "Your limits", "Example limits" */
    lanePrefix?: string; laneOne?: string;
    bands: Band[];
    /** The largest recent trade (Plan.max_sol). A size past it is bigger than any recent trade. */
    max?: number;
    /** The words at the edge where the recent trades end. Past it, the line comes from the pool size when known. */
    pastLabel?: string;
    size: number; split: Split | null; showSplit?: boolean; label: string;
    /** The live size during a drag */
    onsize: (v: number) => void;
    /** The size at pointer release, or after a key step */
    oncommit: (v: number) => void;
    hand?: boolean;
  } = $props();

  let w = $state(0), h = $state(0);
  // Where the weight is drawn. It springs to `size` when the size changes from outside a drag.
  let shown = $state(untrack(() => size));
  let dragging = $state(false);
  let raf = 0;
  $effect(() => {
    const to = size;
    if (dragging || reducedMotion()) { shown = to; return; }
    if (Math.abs(Math.log(shown) - Math.log(to)) < 1e-9) return;
    cancelAnimationFrame(raf);
    const a = Math.log(shown), b = Math.log(to), t0 = performance.now(), dur = 520;
    const spring = (t: number) => { const c1 = 1.56, c3 = c1 + 1; return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2); };
    const step = (now: number) => {
      const t = Math.min(1, (now - t0) / dur);
      shown = Math.exp(a + (b - a) * spring(t));
      if (t < 1) raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  });

  // Where the recent trades of the pool end: the largest of them, or the size of the last band when that is unknown.
  const lastBand = $derived(max > 0 ? max : bands[bands.length - 1]?.size_sol ?? 1);
  // The beam goes from a quarter of the smaller of (the first band, the size) to four times the larger.
  const X0 = $derived(Math.max(0.001, Math.min(bands[0]?.size_sol ?? 0.1, size) / 2));
  const X1 = $derived(Math.max(Math.max(lastBand, size) * 4, bands[bands.length - 1]?.size_sol ?? 0));
  const mx = $derived({ l: hand ? 44 : 60, r: hand ? 16 : 24 });
  const lx0 = $derived(Math.log(X0)), lx1 = $derived(Math.log(X1));
  // the x of the size line. The limits lane needs it before the plot top is known.
  const hx = (v: number) => mx.l + ((Math.log(v) - lx0) / (lx1 - lx0)) * Math.max(10, w - mx.l - mx.r);

  // ---- the limits lane: each limit is a quiet line down to the beam.
  // Its words are in a pill in a lane over the plot, so no plot mark runs into them.
  // Limits with lines close together share one pill. A pill that would touch another goes to a second row.
  const lane = $derived.by(() => {
    const near = hand ? 90 : 120, right = w - mx.r;
    const groups: { ls: LaneLimit[]; lx: number[] }[] = [];
    for (const l of limits.filter((l) => l.size >= X0 && l.size <= X1)) {
      const lx = hx(l.size), last = groups[groups.length - 1];
      if (last && lx - last.lx[last.lx.length - 1] < near) { last.ls.push(l); last.lx.push(lx); } else groups.push({ ls: [l], lx: [lx] });
    }
    const rowsUsed: { a: number; b: number }[][] = [[], []];
    const pills = groups.map((g) => {
      const text = (hand ? '' : `${g.ls.length > 1 ? lanePrefix : laneOne}: `) + g.ls.map((l) => l.text).join(', ');
      const lw = tw(text), x0 = Math.min(Math.max(g.lx[0] - 14, 4), right - lw);
      let row = rowsUsed.findIndex((r) => r.every((o) => x0 > o.b + 6 || x0 + lw < o.a - 6));
      if (row < 0) row = 1;
      rowsUsed[row].push({ a: x0, b: x0 + lw });
      return { key: g.ls.map((l) => l.key).join('-'), text, lw, x0, row, lxs: g.lx };
    });
    return { pills, rows: rowsUsed[1].length ? 2 : rowsUsed[0].length ? 1 : 0 };
  });
  const m = $derived({ l: mx.l, r: mx.r, t: 52 + lane.rows * 28, b: 66 }); // 16 px more headroom so "Cost" is not clipped
  const box = $derived({ x: m.l, y: m.t, w: Math.max(10, w - m.l - m.r), h: Math.max(10, h - m.t - m.b) });
  const x = (v: number) => box.x + ((Math.log(v) - lx0) / (lx1 - lx0)) * box.w;
  const xInv = (px: number) => Math.exp(lx0 + ((px - box.x) / box.w) * (lx1 - lx0));

  const line = $derived(curveOf(bands, X1, 48, max).filter((e) => e.size_sol >= X0));
  const yTop = $derived.by(() => {
    const hi = Math.max(...line.map((e) => e.high_bps), at(bands, size).cost_bps, 1);
    const step = hi > 4000 ? 2000 : hi > 2000 ? 1000 : hi > 1200 ? 400 : hi > 600 ? 200 : hi > 200 ? 100 : hi > 80 ? 50 : 25;
    return Math.ceil((hi * 1.08) / step) * step;
  });
  const yBottom = $derived(Math.min(0, Math.floor(Math.min(...line.map((e) => e.low_bps), 0) / 25) * 25));
  const y = (bps: number) => box.y + box.h - ((bps - yBottom) / (yTop - yBottom)) * box.h;
  const yTicks = $derived.by(() => {
    const span = yTop - yBottom, step = span > 1200 ? 400 : span > 600 ? 200 : span > 200 ? 100 : span > 80 ? 50 : 25;
    const out: number[] = [];
    for (let v = Math.ceil(yBottom / step) * step; v <= yTop + 1e-9; v += step) out.push(v);
    return out;
  });
  const px = (v: number) => Math.round(v) + 0.5;
  const path = (pts: [number, number][]) => pts.map((p, i) => `${i ? 'L' : 'M'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join('');
  const known = $derived(line.filter((e) => e.size_sol <= lastBand * 1.0001));
  const past = $derived([at(bands, lastBand), ...line.filter((e) => e.size_sol > lastBand * 1.0001)]);
  const bandPath = $derived(path([...line.map((e) => [x(e.size_sol), y(e.high_bps)] as [number, number]), ...line.slice().reverse().map((e) => [x(e.size_sol), y(e.low_bps)] as [number, number])]) + 'Z');

  const reading = $derived(at(bands, shown));
  const pX = $derived(x(Math.min(Math.max(shown, X0), X1)));
  const pY = $derived(y(reading.cost_bps));
  const by = $derived(Math.round(box.y + box.h + 22));
  const xTicks = $derived.by(() => {
    const out: number[] = [];
    const mults = hand ? [1] : [1, 2, 5];
    for (let e = Math.floor(Math.log10(X0)); e <= Math.ceil(Math.log10(X1)); e++) for (const k of mults) { const v = k * 10 ** e; if (v >= X0 && v <= X1) out.push(v); }
    return out;
  });
  const tick = (v: number) => (v >= 1 ? num(v, 0) : v.toLocaleString('en-US', { maximumSignificantDigits: 1 }));
  const weightText = $derived(`${sizeWords(size)} SOL`);
  const ww = $derived(Math.ceil(weightText.length * 6.6) + 22);
  const tw = (t: string) => Math.ceil(t.length * 6.3) + 18;
  const readText = $derived(reading.cost_bps <= 0 ? 'No extra cost' : pct(reading.cost_bps));
  const readW = $derived(tw(readText) - 4);
  const splitX = $derived(split ? x(Math.max(split.size_sol_each, X0)) : 0);
  const splitY = $derived(split ? y(split.cost_bps) : 0);
  const splitText = $derived(split ? `Each of ${split.trades}: ${split.cost_bps <= 0 ? 'market price or better' : pct(split.cost_bps)}` : '');
  const splitW = $derived(tw(splitText));
  const wx = $derived(Math.min(Math.max(pX - ww / 2, 4), w - ww - 4));

  // The line traces once for each token in each session.
  let traced = $state(true);
  const traceKey = $derived(`tare.trace.planner.${bands.length}.${bands[0]?.size_sol}`);
  $effect(() => {
    let seen = true;
    try { seen = sessionStorage.getItem(traceKey) === '1'; sessionStorage.setItem(traceKey, '1'); } catch { /* not kept */ }
    traced = seen || reducedMotion();
  });

  let svg = $state<SVGSVGElement | null>(null);
  const snap = (v: number) => Math.min(X1, Math.max(X0, +v.toPrecision(2)));
  function fromPointer(e: PointerEvent) { const r = svg!.getBoundingClientRect(); return snap(xInv(e.clientX - r.left)); }
  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    dragging = true;
    onsize(fromPointer(e));
  }
  function move(e: PointerEvent) { if (dragging) onsize(fromPointer(e)); }
  function up(e: PointerEvent) { if (!dragging) return; dragging = false; oncommit(fromPointer(e)); }

  export function nudge(d: number) {
    const v = d > 0 ? STEPS.find((s) => s > size * 1.0001) : STEPS.slice().reverse().find((s) => s < size * 0.9999);
    if (v != null) oncommit(v);
  }
  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowRight' || e.key === 'ArrowUp' || e.key === ']') { nudge(1); e.preventDefault(); }
    else if (e.key === 'ArrowLeft' || e.key === 'ArrowDown' || e.key === '[') { nudge(-1); e.preventDefault(); }
    else if (e.key === 'Home') { oncommit(snap(X0)); e.preventDefault(); }
    else if (e.key === 'End') { oncommit(snap(X1)); e.preventDefault(); }
  }
</script>

<div class="cc" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0 && h > 0}
    <svg class="chart" bind:this={svg} width={w} height={h} role="img" aria-label={label}>
      <defs><clipPath id="cc-clip"><rect x={box.x} y={box.y - 2} width={box.w} height={box.h + 4} /></clipPath></defs>
      {#each yTicks as v (v)}
        <line class="grid-line" x1={box.x} x2={box.x + box.w} y1={px(y(v))} y2={px(y(v))} />
        {#if Math.abs(y(v) - pY) > 14}<text x={box.x - 10} y={y(v) + 4} text-anchor="end">{pctTick(v, 0)}</text>{/if}
      {/each}
      <text class="ax-unit" x={box.x - 10} y={box.y - 10} text-anchor="end">Cost</text>
      {#each lane.pills as p (p.key)}
        {@const ly = 8 + p.row * 28}
        {#each p.lxs as lx, i (i)}<line class="cc-limit" x1={px(lx)} x2={px(lx)} y1={ly + 22} y2={by - 4} />{/each}
        <g class="cc-lane" transform="translate({Math.round(p.x0)} {ly})"><rect width={p.lw} height="22" rx="11" /><text x={p.lw / 2} y="15" text-anchor="middle">{p.text}</text></g>
      {/each}
      <g clip-path="url(#cc-clip)">
        <path class="range-tare" d={bandPath} />
        <path class="ln-tare" class:trace={!traced} pathLength="1" d={path(known.map((e) => [x(e.size_sol), y(e.cost_bps)]))} />
        {#if past.length > 1}<path class="ln-tare beyond" d={path(past.map((e) => [x(e.size_sol), y(e.cost_bps)]))} />{/if}
      </g>
      {#if max > 0 && lastBand < X1 && x(lastBand) < box.x + box.w - 40}
        <line class="cc-edge" x1={px(x(lastBand))} x2={px(x(lastBand))} y1={box.y} y2={by - 10} />
        {#if !hand}{@const nearEnd = x(lastBand) > box.x + box.w - 180}<text class="lbl-m" x={x(lastBand) + (nearEnd ? -8 : 8)} y={box.y + 12} text-anchor={nearEnd ? 'end' : 'start'}>{pastLabel}</text>{/if}
      {/if}
      <!-- the reading: two soft guides to the point, its value at the axis -->
      <line class="cc-guide" x1={px(pX)} x2={px(pX)} y1={pY + 8} y2={by - 10} />
      <line class="cc-guide" x1={box.x} x2={pX - 8} y1={px(pY)} y2={px(pY)} />
      <g class="cc-read" transform="translate({Math.round(box.x - readW - 4)} {Math.round(pY - 11)})">
        <rect width={readW} height="22" rx="6" /><text x={readW / 2} y="15" text-anchor="middle">{readText}</text>
      </g>
      {#if showSplit && split && split.trades > 1}
        <circle class="cc-part" cx={splitX} cy={splitY} r="6" />
        <g class="cc-pill" transform="translate({Math.round(Math.min(Math.max(splitX - splitW / 2, box.x + 4), box.x + box.w - splitW - 4))} {Math.round(Math.max(box.y + 2, splitY - 34))})">
          <rect width={splitW} height="22" rx="11" /><text x={splitW / 2} y="15" text-anchor="middle">{splitText}</text>
        </g>
      {/if}
      <circle class="cc-point" cx={pX} cy={pY} r="6.5" />
      <!-- the beam: a rounded track. The weight hangs at the current size. -->
      <rect class="cc-track" x={box.x} y={by - 3} width={box.w} height="6" rx="3" />
      <rect class="cc-fill" x={box.x} y={by - 3} width={Math.max(6, pX - box.x)} height="6" rx="3" />
      {#each xTicks as v (v)}
        {#if Math.abs(x(v) - pX) > ww / 2 + 12}<text x={x(v)} y={by + 22} text-anchor="middle">{tick(v)}</text>{/if}
      {/each}
      <text class="ax-unit" x={box.x + box.w} y={by - 12} text-anchor="end">Trade size, SOL</text>
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <rect class="hit" x={box.x - 12} y={box.y} width={box.w + 24} height={h - box.y} onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up} />
      <g class="cc-poise" role="slider" tabindex="0" aria-label="Trade size" aria-valuemin={X0} aria-valuemax={X1} aria-valuenow={size}
        aria-valuetext="{weightText}, would cost {at(bands, size).cost_bps <= 0 ? 'nothing, the market price or better' : `${pct(at(bands, size).cost_bps)} of what you would trade`}" onkeydown={key}>
        <circle class="cc-knob" cx={pX} cy={by} r="8" />
        <line class="cc-hook" x1={px(pX)} x2={px(pX)} y1={by + 8} y2={by + 14} />
        <rect class="cc-weight" x={Math.round(wx)} y={by + 14} width={ww} height="26" rx="8" />
        <text class="cc-weight-t" x={Math.round(wx) + ww / 2} y={by + 31} text-anchor="middle">{weightText}</text>
      </g>
    </svg>
    <ChartMark label="Cost" x={box.x - 10} y={box.y - 10} />
    <ChartMark label="Trade size, SOL" x={box.x + box.w} y={by - 12} before />
  {/if}
</div>

<style>
  .cc { position: absolute; inset: 0; right: 52px; }
  .hit { fill: transparent; cursor: ew-resize; touch-action: none; }
  .beyond { stroke-dasharray: 5 5; opacity: .8; }
  .cc-edge { stroke: var(--border); stroke-dasharray: 3 3; }
  .cc-guide { stroke: var(--fg-faint); stroke-width: 1; stroke-dasharray: 3 3; }
  .cc-read rect { fill: var(--tare); }
  .chart .cc-read text { fill: var(--bg-card); font-weight: 500; }
  .cc-point { fill: var(--tare); stroke: var(--bg-sunk); stroke-width: 3; }
  .cc-part { fill: var(--bg-card); stroke: var(--tare); stroke-width: 2.5; }
  .cc-limit { stroke: var(--danger); stroke-width: 1; stroke-dasharray: 2 3; opacity: .7; }
  .cc-lane rect { fill: var(--bg-card); stroke: var(--border); }
  .chart .cc-lane text { fill: var(--fg); font-weight: 500; }
  .cc-pill rect { fill: var(--tare-soft); }
  .chart .cc-pill text { fill: var(--tare-ink); font-weight: 500; }
  .cc-track { fill: var(--border-subtle); }
  .cc-fill { fill: var(--border-strong); }
  .cc-knob { fill: var(--bg-card); stroke: var(--fg); stroke-width: 2; }
  .cc-hook { stroke: var(--fg); stroke-width: 1.5; }
  .cc-weight { fill: var(--primary); }
  .chart .cc-weight-t { fill: var(--on-primary); font-weight: 500; }
  .cc-poise { outline: none; cursor: grab; }
  .cc-poise:focus-visible .cc-knob { stroke: var(--ring); stroke-width: 3; }
  .cc-poise:focus-visible .cc-weight { stroke: var(--ring); stroke-width: 2; }
  .trace { stroke-dasharray: 1; stroke-dashoffset: 1; animation: cc-trace 400ms var(--ease-enter, ease-out) forwards; }
  @keyframes cc-trace { to { stroke-dashoffset: 0; } }
  @media (prefers-reduced-motion: reduce) { .trace { animation: none; stroke-dashoffset: 0; } }
  @media (width < 1024px) { .cc { right: 48px; } }
</style>
