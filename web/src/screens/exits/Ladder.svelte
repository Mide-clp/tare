<!--
  Your exits, the chart (exits.js drawLadder): one token's plan as lines at each target's price, and the wallet's
  own sells as dots at the price each got, on a time axis from the buy. The price is a multiple of the average buy
  price (1× is what was paid, a dashed line). A sell matched to a target is ink; one off the plan is a hollow ring.
  The picked target is drawn thicker and its sell ringed. Click a target's line to pick it.
-->
<script lang="ts">
  import ChartMark from '../../lib/components/ChartMark.svelte';
  import { clock, ticks } from '../wallet/data';
  import { share, times, type ExitToken } from './data';

  let { token, picked = null, onpick, sym, you = true }: {
    token: ExitToken; picked?: number | null; onpick: (n: number | null) => void; sym: string; you?: boolean;
  } = $props();

  let w = $state(0), h = $state(0);
  const AXIS = 'Price, × what was paid';
  const hand = $derived(w > 0 && w < 600);
  const m = $derived({ l: hand ? 44 : 56, r: hand ? 16 : 24, t: 40, b: 32 });
  const box = $derived({ x: m.l, y: m.t, w: Math.max(40, w - m.l - m.r), h: Math.max(40, h - m.t - m.b) });
  const mt = $derived(token.match);
  const steps = $derived(mt.steps);
  const sells = $derived(mt.sells);
  const t0 = $derived(mt.opened_at ? +new Date(mt.opened_at) : Date.now());
  const t1 = $derived.by(() => {
    const last = Math.max(t0, ...sells.map((s) => +new Date(s.at)), mt.last_at ? +new Date(mt.last_at) : t0);
    const span = Math.max(36e5, last - t0);
    return last + span * 0.06;
  });
  const top = $derived(Math.max(2, mt.last_multiple || 0, ...steps.map((s) => s.at_multiple), ...sells.map((s) => s.multiple)) * 1.08);
  const Y = $derived(ticks(0, top, hand ? 4 : 6));
  const x = (t: number) => box.x + ((t - t0) / Math.max(1, t1 - t0)) * box.w;
  const y = (v: number) => box.y + box.h - (v / Math.max(1e-9, Y.hi)) * box.h;
  const px = (v: number) => Math.round(v) + 0.5;
  const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const xticks = $derived.by(() => {
    const span = t1 - t0, out: { t: number; l: string }[] = [];
    if (span < 2 * 864e5) {
      const every = (span < 6 * 36e5 ? 1 : span < 864e5 ? 3 : 6) * 36e5;
      for (let t = Math.ceil(t0 / every) * every; t <= t1; t += every) out.push({ t, l: `${String(new Date(t).getHours()).padStart(2, '0')}:00` });
    } else {
      const days = span / 864e5, every = Math.max(1, Math.ceil(days / (hand ? 4 : 7))) * 864e5;
      for (let t = Math.ceil(t0 / 864e5) * 864e5; t <= t1; t += every) { const d = new Date(t); out.push({ t, l: `${d.getDate()} ${MON[d.getMonth()]}` }); }
    }
    return out.filter((k) => x(k.t) > box.x + 16 && x(k.t) < box.x + box.w - 16);
  });
  const stepWords = (n: number) => {
    const s = steps[n - 1];
    if (hand) return `${s.sell === 'stake' ? 'Stake back' : 'Sell'} at ${times(s.at_multiple)}`;
    return `Target ${n}: ${s.sell === 'stake' ? `take ${you ? 'your' : 'its'} stake back` : `sell ${share(s.share_pct ?? 0)}`} at ${times(s.at_multiple)}`;
  };
  const tone = (st: string) => (st === 'FILLED' ? 'is-on' : st === 'WAITING' ? 'is-wait' : 'is-off');
</script>

<div class="ladder" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0 && h > 0}
    <svg class="chart" width={w} height={h} viewBox="0 0 {w} {h}" role="group" aria-label="Exit plan for {sym} and where {you ? 'you' : 'it'} sold">
      {#each Y.list as v (v)}
        <line class="grid-line" x1={box.x} x2={box.x + box.w} y1={px(y(v))} y2={px(y(v))} />
        <text x={box.x - 10} y={y(v) + 4} text-anchor="end">{times(v, 1)}</text>
      {/each}
      <text class="ax-unit" x={12} y={box.y - 22} text-anchor="start">{AXIS}</text>
      {#each xticks as k (k.t)}<text x={x(k.t)} y={box.y + box.h + 20} text-anchor="middle">{k.l}</text>{/each}
      <line class="ln-ref" x1={box.x} x2={box.x + box.w} y1={px(y(1))} y2={px(y(1))} />
      <text class="lbl-m rung-lab" x={box.x + 8} y={y(1) - 6}>1× is what {you ? 'you' : 'it'} paid</text>
      {#each steps as s (s.n)}
        {@const ry = px(y(s.at_multiple))}
        <g class="rung {tone(s.status)}" class:on={picked === s.n}>
          <line x1={box.x} x2={box.x + box.w} y1={ry} y2={ry} />
          <text class="lbl rung-lab" x={box.x + 8} y={ry - 6}>{stepWords(s.n)}</text>
          <rect class="hit" x={box.x} y={ry - 10} width={box.w} height="20" role="button" tabindex="-1" aria-label={stepWords(s.n)}
            onclick={() => onpick(picked === s.n ? null : s.n)} onkeydown={(e) => { if (e.key === 'Enter') onpick(s.n); }} />
        </g>
      {/each}
      {#if !steps.length}
        <text class="lbl-m" x={box.x + box.w / 2} y={box.y + 20} text-anchor="middle">No targets yet. Write a plan to add them.</text>
      {/if}
      {#each sells as s (s.signature)}
        {@const cx = x(+new Date(s.at))}
        {@const cy = y(s.multiple)}
        {@const on = picked != null && s.step === picked}
        {#if on}<circle class="dot-ring" {cx} {cy} r="10" />{/if}
        <circle class={s.step ? 'sd-on' : 'sd-off'} {cx} {cy} r={on ? 6 : 5}>
          <title>{clock(s.at)}, sold at {times(s.multiple)} what {you ? 'you' : 'it'} paid{s.step ? `, target ${s.step}` : s.off === 'early' ? ', before any target' : ', after every target'}</title>
        </circle>
        {#if !hand || on}
          {@const left = cx > box.x + box.w * 0.6}
          <text class="lbl-m sd-lab" x={cx + (left ? -10 : 10)} y={cy + 16} text-anchor={left ? 'end' : 'start'}>Sold at {times(s.multiple)}</text>
        {/if}
      {/each}
    </svg>
    <ChartMark label={AXIS} key="exits:axis:Price" x={12} y={box.y - 22} anchor="start" />
  {/if}
</div>

<style>
  .ladder { position: absolute; inset: 0; }
  .rung line { stroke: var(--fg); stroke-width: 1.5; }
  .rung.is-wait line { stroke: var(--fg-faint); stroke-dasharray: 6 4; }
  .rung.is-off line { stroke: var(--warning); }
  .rung.on line { stroke-width: 3; }
  .rung-lab, .sd-lab { paint-order: stroke; stroke: var(--bg-sunk); stroke-width: 5px; stroke-linejoin: round; }
  .hit { fill: transparent; cursor: pointer; outline: none; }
  .sd-on { fill: var(--fg); stroke: var(--bg-sunk); stroke-width: 1.5; }
  .sd-off { fill: var(--bg-sunk); stroke: var(--fg); stroke-width: 2; }
  .dot-ring { pointer-events: none; }
</style>
