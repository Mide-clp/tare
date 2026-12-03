<!--
  CostCard (HANDOFF section 4, was the weigh line): the page's one figure and the cost split, Tare's signature chart.
  A card, padding 20. The hero figure 44/52 (36/44 phone) with its unit at 18 muted; the sub line (dollars · percent);
  the legend (10 px swatch r3, the part's words, its value with unit); the split bar 16 px high, r8, three parts in
  --tare, --tare-2, --tare-3 with 2 px card-coloured gaps, filling the card's width. One primary action at the top
  right on desk, full width under the legend on the phone. When `subject` changes the parts travel to their new widths
  and settle (420 ms, the spring); at their place under reduced motion. A null value prints the "not settled" ring.

  Props
    value, unit ('SOL'), d (decimals)      the hero figure
    sub: string[]                          e.g. [usd(cost_usd), pct(cost_bps) + ' of what you traded']
    parts: { key: 'impact' | 'timing' | 'fees', label, value, unit?, d? }[]
                                           the split; labels in the user's words ("Your size moved the price")
    ink                                    a figure that is not a cost (Your wallet's result): the bar in ink
    subject                                what the card is about now (a trade's signature, a group); a change settles
    action                                 snippet: the one primary Button
    note                                   snippet: a quiet line at the right instead of an action
    phoneAction ('below' | 'above')        on the phone the action sits full width under the bar (HANDOFF, Your wallet);
                                           'above' puts it between the legend and the bar (the Costs prototype)
    label                                  the region's accessible name (default "What it cost")
-->
<script lang="ts" module>
  export type CostPart = { key: 'impact' | 'timing' | 'fees' | 'ink'; label: string; value: number | null; unit?: string; d?: number };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { num, THIN } from '../format';

  let { value, unit = 'SOL', d = 2, sub = [], parts = [], ink = false, subject, action, note, label = 'What it cost', phoneAction = 'below' }: {
    value: number | null; unit?: string; d?: number; sub?: string[]; parts?: CostPart[]; ink?: boolean; subject?: string | number | null;
    action?: Snippet; note?: Snippet; label?: string; phoneAction?: 'below' | 'above';
  } = $props();

  const known = $derived(value != null && parts.every((p) => p.value != null));
  const total = $derived(parts.reduce((a, p) => a + Math.max(0, p.value ?? 0), 0));
  const widths = $derived(parts.map((p) => (total > 0 ? (Math.max(0, p.value ?? 0) / total) * 100 : 0)));
  // The settle runs only when the subject changes, never on first paint.
  let settling = $state(false);
  let last: unknown = undefined;
  $effect(() => {
    const s = subject;
    if (last !== undefined && s !== last) { settling = true; const t = setTimeout(() => (settling = false), 460); last = s; return () => clearTimeout(t); }
    last = s;
  });
  const srSplit = $derived(parts.map((p) => `${p.label} ${num(p.value, p.d ?? d)} ${p.unit ?? unit}`).join(', '));
</script>

<section class="cost card" class:ink class:act-above={phoneAction === 'above'} aria-label={label}>
  <div class="read">
    <span class="hero">
      {#if value == null}<span class="ring big" role="img" aria-label="Not known yet"></span>
      {:else}<span class="fig-v">{num(value, d)}</span><span class="fig-u">{THIN}{unit}</span>{/if}
    </span>
    {#if sub.length}<p class="sub">{#each sub as s, i (i)}<span>{s}</span>{/each}</p>{/if}
  </div>
  {#if action}<div class="act">{@render action()}</div>{:else if note}<div class="act note-r">{@render note()}</div>{/if}
  {#if parts.length && known}
    <ul class="legend">
      {#each parts as p (p.key)}
        <li><span class="sw sw-{ink && p.key === 'impact' ? 'ink' : p.key}"></span><span class="pl">{p.label}</span><span class="fig"><span class="fig-v">{num(p.value, p.d ?? d)}</span><span class="fig-u">{THIN}{p.unit ?? unit}</span></span></li>
      {/each}
    </ul>
  {/if}
  <div class="bar" class:settling role="img" aria-label={known && parts.length ? `Split: ${srSplit}` : 'Split not known yet'}>
    {#if known}
      {#each parts as p, i (p.key)}<span class="part tp-{p.key}" style:width="{widths[i]}%"></span>{/each}
    {/if}
  </div>
</section>

<style>
  .cost { padding: var(--space-card); display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "read act" "legend legend" "bar bar"; column-gap: 24px; }
  .read { grid-area: read; display: flex; align-items: center; gap: 16px; flex-wrap: wrap; }
  .hero { font: 600 var(--text-hero)/var(--text-hero-lh) var(--font-sans); letter-spacing: var(--tracking-hero); color: var(--fg); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .hero .fig-u { font-size: 18px; letter-spacing: 0; color: var(--fg-muted); font-weight: 500; margin-left: 2px; }
  .ring.big { width: 24px; height: 24px; border-width: 3px; }
  .sub { display: flex; gap: 12px; margin: 6px 0 0; font-size: var(--text-small); color: var(--fg-muted); white-space: nowrap; flex-wrap: wrap; align-self: center; }
  .sub span + span::before { content: "·"; margin-right: 12px; color: var(--fg-faint); }
  .act { grid-area: act; align-self: center; }
  .note-r { font-size: var(--text-small); color: var(--fg-muted); text-align: right; }
  .legend { grid-area: legend; display: flex; gap: 8px 24px; flex-wrap: wrap; margin: 16px 0 0; padding: 0; list-style: none; }
  .legend li { display: inline-flex; align-items: center; gap: 8px; white-space: nowrap; }
  .pl { color: var(--fg-muted); }
  .legend .fig { font-weight: 500; }
  .bar { grid-area: bar; display: flex; gap: 2px; height: 16px; margin: 20px 0 0; border-radius: 8px; overflow: hidden; background: var(--bg-sunk); }
  .part { display: block; height: 100%; min-width: 0; }
  .part:first-child { border-radius: 8px 0 0 8px; } .part:last-child { border-radius: 0 8px 8px 0; } .part:only-child { border-radius: 8px; }
  .tp-impact { background: var(--tare); } .tp-timing { background: var(--tare-2); } .tp-fees { background: var(--tare-3); } .tp-ink { background: var(--fg); }
  .ink .tp-impact { background: var(--fg); }
  @media (prefers-reduced-motion: no-preference) { .settling .part { transition: width var(--motion-settle) var(--ease-spring); } }
  @media (width < 1024px) {
    .cost { grid-template-columns: minmax(0, 1fr); grid-template-areas: "read" "legend" "bar" "act"; }
    .cost.act-above { grid-template-areas: "read" "legend" "act" "bar"; }
    .read { display: block; }
    .sub { margin-top: 10px; }
    .legend { flex-direction: column; gap: 8px; }
    .act { margin: 16px 0 0; width: 100%; }
    .act :global(.btn-wrap), .act :global(.btn) { width: 100%; }
    .note-r { text-align: left; margin-top: 8px; }
    .bar { margin-top: 16px; }
  }
</style>
