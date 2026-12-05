<!--
  CostBar (HANDOFF section 4): the small cost split for table rows and the detail panel. 8 px high, r4, on a
  --bg-sunk track. Values are bps from the API (impact, timing, fees); `max` is the bps the full track stands for,
  shared by every bar in one list so they compare. A total past max ends in a small chevron. The screen reader hears
  the parts in the term list's words and order, at precision by size (lib/format): "Trading cost: price impact 1.1%,
  delay 2.0%, not sure which 0.4%, fees and tips 0.21%; the price moved 0.1% your way while your trade was waiting to
  land".
  <CostBar impact={s.impact_bps} timing={s.timing_bps} fees={s.fees_bps} max={maxBps} />
  joined: impact and timing are one figure (not sure which); pass it as impact. both: the bps of not sure which for a
  set that has all four parts. The parts run price impact, delay, not sure which (--tare-4, the ramp greyed), fees and
  tips; a part that is zero is not drawn or said; a negative price impact is folded into not sure which; a negative
  delay takes no width and is said as the price moving your way.
-->
<script lang="ts">
  import { pct } from '../format';
  let { impact, timing = 0, both = 0, fees, max, joined = false, width = 120 }:
    { impact: number | null; timing?: number | null; both?: number | null; fees: number | null; max: number; joined?: boolean; width?: number | string } = $props();

  const WORDS: Record<string, string> = { impact: 'price impact', timing: 'delay', joined: 'not sure which', fees: 'fees and tips' };
  const known = $derived(impact != null && fees != null);
  const split = $derived.by(() => {
    if (!known) return { parts: [] as [string, number][], favour: 0 };
    let size = joined ? 0 : impact!, wait = joined ? 0 : (timing ?? 0), unsure = (joined ? impact! : 0) + (both ?? 0);
    if (size < 0) { unsure += size + wait; size = 0; wait = 0; } // the split failed: both go under not sure which
    const favour = wait < 0 ? -wait : 0;
    if (wait < 0) wait = 0;
    const parts = ([['impact', size], ['timing', wait], ['joined', unsure], ['fees', fees!]] as [string, number][]).filter(([, v]) => v > 0);
    return { parts, favour };
  });
  const parts = $derived(split.parts);
  const total = $derived(parts.reduce((a, [, v]) => a + v, 0));
  const over = $derived(max > 0 && total > max);
  const scale = $derived(max > 0 ? Math.max(max, 0.0001) : Math.max(total, 0.0001));
  const label = $derived(!known ? 'Trading cost not known'
    : `Trading cost: ${parts.map(([k, v]) => `${WORDS[k]} ${pct(v)}`).join(', ') || 'no cost'}${split.favour ? `; the price moved ${pct(split.favour)} your way while your trade was waiting to land` : ''}`);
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
  /* Not sure which: the berry ramp greyed, as on the cost card. */
  .tp-joined { background: var(--tare-4); }
  .over { flex: none; fill: none; stroke: var(--tare); stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
</style>
