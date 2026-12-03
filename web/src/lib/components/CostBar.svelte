<!--
  CostBar (HANDOFF section 4): the small cost split for table rows and the detail panel. 8 px high, r4, on a
  --bg-sunk track. Values are bps from the API (impact, timing, fees); `max` is the bps the full track stands for,
  shared by every bar in one list so they compare. A total past max ends in a small chevron. The screen reader hears
  the parts in the term list's words and order, at precision by size (lib/format): "Cost split: your trade size moved
  the price 1.1%, the price moved before your trade landed 2.0%, network fees and tips 0.21%".
  <CostBar impact={s.impact_bps} timing={s.timing_bps} fees={s.fees_bps} max={maxBps} />
  joined: impact and timing are one figure (size or waiting, can't tell which); pass it as impact.
-->
<script lang="ts">
  import { pct } from '../format';
  let { impact, timing = 0, fees, max, joined = false, width = 120 }:
    { impact: number | null; timing?: number | null; fees: number | null; max: number; joined?: boolean; width?: number | string } = $props();

  const known = $derived(impact != null && fees != null);
  const parts = $derived(known ? (joined ? [['joined', Math.max(0, impact!)], ['fees', Math.max(0, fees!)]] : [['impact', Math.max(0, impact!)], ['timing', Math.max(0, timing ?? 0)], ['fees', Math.max(0, fees!)]]) as [string, number][] : []);
  const total = $derived(parts.reduce((a, [, v]) => a + v, 0));
  const over = $derived(max > 0 && total > max);
  const scale = $derived(max > 0 ? Math.max(max, 0.0001) : Math.max(total, 0.0001));
  const label = $derived(!known ? 'Cost split not known' : joined
    ? `Cost split: size or waiting, can't tell which ${pct(impact)}, network fees and tips ${pct(fees)}`
    : `Cost split: your trade size moved the price ${pct(impact)}, the price moved before your trade landed ${pct(timing ?? 0)}, network fees and tips ${pct(fees)}`);
</script>

<span class="cbar" role="img" aria-label={label} style:width={typeof width === 'number' ? `${width}px` : width}>
  <span class="track">
    {#each parts as [k, v] (k)}<span class="p tp-{k}" style:width="{Math.min(100, (v / scale) * 100)}%"></span>{/each}
  </span>
  {#if over}<svg class="over" viewBox="0 0 6 8" width="6" height="8" aria-hidden="true"><path d="M1 0.5L5 4L1 7.5" /></svg>{/if}
</span>

<style>
  .cbar { display: inline-flex; align-items: center; gap: 2px; vertical-align: middle; max-width: 100%; }
  .track { flex: 1; display: flex; height: 8px; border-radius: 4px; overflow: hidden; background: var(--bg-sunk); }
  .p { display: block; height: 100%; flex: none; }
  .tp-impact { background: var(--tare); } .tp-timing { background: var(--tare-2); } .tp-fees { background: var(--tare-3); }
  /* Size or waiting, can't tell which: both hues, striped, as on the cost card. */
  .tp-joined { background: repeating-linear-gradient(135deg, var(--tare) 0 3px, var(--tare-2) 3px 6px); }
  .over { flex: none; fill: none; stroke: var(--tare); stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
</style>
