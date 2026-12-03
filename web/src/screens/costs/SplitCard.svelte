<!--
  SplitCard: What it cost's local copy of the shared CostCard (lib/components/CostCard.svelte), with two additions the
  real data needs. Ask for both in CostCard and delete this file once it has them:
    1. a 'joined' part: when the API could not tell size and waiting apart for a trade (impact_timing_joined), that
       share is its own part ("Size and waiting, not told apart"), drawn between the two in a tone between them;
    2. a part below zero (the price moved in the trade's favour) prints with its minus in the legend and takes no
       width in the bar, instead of being drawn as zero without a word;
    3. a `foot` snippet: the quiet line under the bar (the close look's "At the fair price you would have got").
  Everything else matches CostCard: hero 44/52 with the unit 18 muted, the sub line, the legend, the 16 px split bar
  with 2 px gaps, one action at the top right (desk) or between the legend and the bar (phone, as the prototype), and
  the settle (420 ms spring) when the subject changes; at its place under reduced motion.
-->
<script lang="ts" module>
  export type SplitPart = { key: 'impact' | 'joined' | 'timing' | 'fees'; label: string; value: number | null; unit?: string; d?: number };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { num, THIN } from '../../lib/format';

  let { value, unit = 'SOL', d = 2, sub = [], parts = [], subject, action, foot, label = 'What it cost', loadingNote }: {
    value: number | null; unit?: string; d?: number; sub?: string[]; parts?: SplitPart[]; subject?: string | number | null;
    action?: Snippet; foot?: Snippet; label?: string; loadingNote?: string;
  } = $props();

  const known = $derived(value != null && parts.every((p) => p.value != null));
  const total = $derived(parts.reduce((a, p) => a + Math.max(0, p.value ?? 0), 0));
  const widths = $derived(parts.map((p) => (total > 0 ? (Math.max(0, p.value ?? 0) / total) * 100 : 0)));
  const drawn = $derived(parts.map((p, i) => ({ p, w: widths[i] })).filter((x) => x.w > 0));
  let settling = $state(false);
  let last: unknown = undefined;
  $effect(() => {
    const s = subject;
    if (last !== undefined && s !== last) { settling = true; const t = setTimeout(() => (settling = false), 460); last = s; return () => clearTimeout(t); }
    last = s;
  });
  const srSplit = $derived(parts.map((p) => `${p.label} ${num(p.value, p.d ?? d)} ${p.unit ?? unit}`).join(', '));
</script>

<section class="cost card" aria-label={label}>
  <div class="read">
    <span class="hero">
      {#if value == null}<span class="ring big" role="img" aria-label="Not known yet"></span>
      {:else}<span class="fig-v">{num(value, d)}</span><span class="fig-u">{THIN}{unit}</span>{/if}
    </span>
    {#if sub.length}<p class="sub">{#each sub as s, i (i)}<span>{s}</span>{/each}</p>{/if}
  </div>
  {#if action}<div class="act">{@render action()}</div>{:else if loadingNote}<div class="act note-r">{loadingNote}</div>{/if}
  {#if parts.length && known}
    <ul class="legend">
      {#each parts as p (p.key)}
        <li><span class="sw sw-{p.key}"></span><span class="pl">{p.label}</span><span class="fig"><span class="fig-v">{num(p.value, p.d ?? d)}</span><span class="fig-u">{THIN}{p.unit ?? unit}</span></span></li>
      {/each}
    </ul>
  {/if}
  <div class="bar" class:settling role="img" aria-label={known && parts.length ? `Split: ${srSplit}` : 'Split not known yet'}>
    {#if known}
      {#each parts as p, i (p.key)}<span class="part tp-{p.key}" class:none={widths[i] <= 0} class:first={drawn[0]?.p === p} class:last={drawn[drawn.length - 1]?.p === p} style:width="{widths[i]}%"></span>{/each}
    {/if}
  </div>
  {#if foot}<div class="foot">{@render foot()}</div>{/if}
</section>

<style>
  .cost { padding: var(--space-card); display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "read act" "legend legend" "bar bar" "foot foot"; column-gap: 24px; }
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
  .part.none { display: none; }
  .part.first { border-radius: 8px 0 0 8px; } .part.last { border-radius: 0 8px 8px 0; } .part.first.last { border-radius: 8px; }
  .tp-impact { background: var(--tare); } .tp-timing { background: var(--tare-2); } .tp-fees { background: var(--tare-3); }
  .tp-joined, .sw-joined { background: color-mix(in oklch, var(--tare) 50%, var(--tare-2)); }
  .foot { grid-area: foot; display: flex; justify-content: space-between; gap: 8px 24px; flex-wrap: wrap; margin-top: 16px; padding-top: 14px; border-top: 1px solid var(--border-subtle); font-size: var(--text-small); color: var(--fg-muted); }
  .foot :global(.fig) { color: var(--fg); font-weight: 500; margin-left: 6px; }
  @media (prefers-reduced-motion: no-preference) { .settling .part { transition: width var(--motion-settle) var(--ease-spring); } }
  @media (width < 1024px) {
    .cost { grid-template-columns: minmax(0, 1fr); grid-template-areas: "read" "legend" "act" "bar" "foot"; }
    .read { display: block; }
    .sub { margin-top: 10px; }
    .legend { flex-direction: column; gap: 8px; }
    .act { margin: 16px 0 0; width: 100%; }
    .act :global(.btn-wrap), .act :global(.btn), .act :global([data-component="Button"]) { width: 100%; }
    .note-r { text-align: left; margin-top: 8px; }
    .bar { margin-top: 16px; }
  }
</style>
