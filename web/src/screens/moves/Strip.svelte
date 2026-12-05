<!--
  Unexpected moves' chart (moves.js drawStrip): the dates as a strip, a grey bar per day for the transactions that
  were not trades, and each flagged move pinned above its day on one of three lanes. A pin that needs a look is
  amber, a probably harmless one grey, a known one hollow; the picked one is ringed (the ring breathes when idle).
  Desk pins carry "Approval, 27 Nov"; phone pins carry the date (HANDOFF 3 Dec), the picked one its name. With more
  than eight pins only the picked one is labelled, so labels never pile up.
-->
<script lang="ts">
  import { dayMonth } from '../../lib/format';
  import type { Move } from './data';

  let { moves, days, from, to, picked = null, onpick, empty }: {
    moves: Move[]; days: { day: string; n: number }[]; from: string; to: string; picked?: string | null;
    onpick: (sig: string) => void; empty: string;
  } = $props();

  let w = $state(0), h = $state(0);
  const hand = $derived(w > 0 && w < 600);
  const m = $derived({ l: 16, r: hand ? 16 : 24, t: 16, b: 34 });
  const box = $derived({ x: m.l, y: m.t, w: Math.max(40, w - m.l - m.r), h: Math.max(40, h - m.t - m.b) });
  const DAY = 864e5;
  const t0 = $derived(Math.floor(+new Date(from) / DAY) * DAY);
  const t1 = $derived(Math.max(t0 + DAY, Math.ceil(+new Date(to) / DAY) * DAY));
  const nDays = $derived(Math.round((t1 - t0) / DAY));
  const x = (t: number) => box.x + ((t - t0) / (t1 - t0)) * box.w;
  const base = $derived(box.y + box.h);
  const barH = $derived(Math.min(64, box.h * 0.28));
  const most = $derived(Math.max(1, ...days.map((d) => d.n)));
  const bw = $derived(Math.max(1.5, box.w / nDays - (nDays > 60 ? 1 : 4)));
  const list = $derived([...moves].sort((a, b) => +new Date(a.at) - +new Date(b.at)));
  const lanes = 3;
  const laneTop = $derived(box.y + 18);
  const laneGap = $derived((base - barH - 24 - laneTop) / (lanes - 1));
  const labelAll = $derived(list.length <= 8);
  const px = (v: number) => Math.round(v) + 0.5;
  const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  /** day ticks: every 5 days over a month (10 on the phone), the 1st of each month over longer dates */
  const ticks = $derived.by(() => {
    const out: { t: number; l: string }[] = [];
    for (let t = t0; t <= t1; t += DAY) {
      const d = new Date(t), dd = d.getUTCDate();
      const show = nDays > 45 ? dd === 1 : dd === 1 || dd % (hand ? 10 : 5) === 0;
      if (show) out.push({ t, l: nDays > 45 || dd === 1 ? `${dd} ${MON[d.getUTCMonth()]}` : String(dd) });
    }
    const kept: { t: number; l: string }[] = [];
    for (const k of out.filter((k) => x(k.t) > box.x + 12 && x(k.t) < box.x + box.w - 12)) {
      // a month's first day wins over a tick too close before it ("30" beside "1 Dec")
      const prev = kept[kept.length - 1];
      if (prev && x(k.t) - x(prev.t) < 36) { if (k.l.includes(' ')) kept[kept.length - 1] = k; continue; }
      kept.push(k);
    }
    return kept;
  });
  function chip(mv: Move, on: boolean): string | null {
    if (hand) return on ? mv.title : labelAll ? dayMonth(mv.at) : null;
    return on || labelAll ? `${mv.title}, ${dayMonth(mv.at)}` : null;
  }
  const tone = (mv: Move) => (mv.known ? 'is-known' : mv.action ? '' : 'is-calm');
  const chipW = (s: string) => s.length * 6.2 + 16;
</script>

<div class="strip" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0 && h > 0}
    <svg class="chart" width={w} height={h} viewBox="0 0 {w} {h}" role="group" aria-label="Transactions that were not trades, with flagged moves pinned to their day">
      <line class="ax-line" x1={box.x} x2={box.x + box.w} y1={px(base)} y2={px(base)} />
      {#each ticks as k (k.t)}<text x={x(k.t + DAY / 2)} y={base + 20} text-anchor="middle">{k.l}</text>{/each}
      {#each days as d (d.day)}
        {@const t = +new Date(d.day + 'T00:00:00Z')}
        {#if t >= t0 && t < t1}
          {@const hgt = Math.max(2, (barH * d.n) / most)}
          <rect class="b-day" x={x(t + DAY / 2) - bw / 2} y={base - hgt} width={bw} height={hgt} rx={Math.min(3, bw / 2)}><title>{dayMonth(d.day)}: {d.n} {d.n === 1 ? 'transaction' : 'transactions'} that were not trades</title></rect>
        {/if}
      {/each}
      {#each list as mv, i (mv.signature)}
        {@const cx = x(+new Date(mv.at))}
        {@const cy = laneTop + (i % lanes) * laneGap}
        {@const on = mv.signature === picked}
        {@const words = chip(mv, on)}
        {@const end = cx > box.x + box.w * 0.6}
        <line class="b-join" class:is-on={on} x1={cx} x2={cx} y1={cy} y2={base - 2} />
        {#if on}<circle class="dot-ring" {cx} {cy} r="12" />{/if}
        <circle class="b-flag {tone(mv)}" {cx} {cy} r={on ? 8 : 7} />
        {#if words}
          {@const cw = chipW(words)}
          <g class="b-chip" class:is-warning={mv.action && !mv.known}>
            <rect x={end ? cx - 14 - cw : cx + 14} y={cy - 11} width={cw} height="22" rx="6" />
            <text x={end ? cx - 14 - cw / 2 : cx + 14 + cw / 2} y={cy + 4} text-anchor="middle">{words}</text>
          </g>
        {/if}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <rect class="hit" role="button" tabindex="-1" aria-label="{mv.title}, {dayMonth(mv.at)}" x={cx - 14} y={cy - 14} width="28" height={base - cy + 14} onclick={() => onpick(mv.signature)}><title>{mv.title}, {dayMonth(mv.at)}</title></rect>
      {/each}
      {#if !list.length}
        <text class="lbl-m" x={box.x + box.w / 2} y={box.y + box.h / 2 - 30} text-anchor="middle">{empty}</text>
      {/if}
    </svg>
  {/if}
</div>

<style>
  .strip { position: absolute; inset: 0; }
  .b-day { fill: var(--border); opacity: .75; }
  .b-join { stroke: var(--border); stroke-width: 1.5; stroke-linecap: round; }
  .b-join.is-on { stroke: var(--fg); }
  .b-flag { fill: var(--warning); stroke: var(--bg-card); stroke-width: 2; pointer-events: none; }
  .b-flag.is-calm { fill: var(--fg-muted); }
  .b-flag.is-known { fill: var(--bg-card); stroke: var(--fg-faint); stroke-width: 1.5; }
  .b-chip { pointer-events: none; }
  .b-chip rect { fill: var(--bg-card); stroke: var(--border-subtle); }
  .chart .b-chip text { fill: var(--fg); font-weight: 500; }
  .b-chip.is-warning rect { fill: var(--warning-soft); stroke: none; }
  .chart .b-chip.is-warning text { fill: var(--warning); }
  .hit { fill: transparent; cursor: pointer; outline: none; }
  .dot-ring { pointer-events: none; }
</style>
