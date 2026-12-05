<!--
  Plan a trade's top card: the one figure (what the trade would cost), its sub line (percent of the trade, the likely
  range, in one trade or in 3), one primary action (Split into 3 trades / Back to one trade), then the two ways to do
  it on one scale: one trade against the same size in 3 smaller ones, and what splitting saves. It keeps CostCard's
  look (hero 44/52, unit 18 muted, 16 px bars on the sunk track, berry for cost). The API's estimate has no split
  into size, waiting and fees, so the card compares the two ways instead of splitting one figure. When the subject
  (token, side, size, one or split) changes the bars settle to their new widths (420 ms spring; at once under
  reduced motion). A null value prints the "not settled" ring.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { num, THIN } from '../../lib/format';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';

  type Way = { label: string; value: number | null; on: boolean };
  let { value, none, d = 3, fmt, sub = [], ways = [], saves, action, notes, subject, warn = null }: {
    value: number | null;
    /** Over a limit, beside the figure: "Over your limit: largest trade" (Your limits). */
    warn?: string | null; none?: string; d?: number; fmt?: (v: number) => string; sub?: string[]; ways?: Way[]; saves?: { label: string; value: number } | null;
    action?: Snippet; notes?: Snippet; subject?: string;
  } = $props();
  /** A figure without its unit: the screen's precision rule when given, else d decimals. */
  const f = (v: number) => (fmt ? fmt(v) : num(v, d));

  const max = $derived(Math.max(...ways.map((w) => w.value ?? 0), 1e-12));
  let settling = $state(false);
  let last: string | undefined;
  $effect(() => {
    const s = subject;
    if (last !== undefined && s !== last) { settling = true; const t = setTimeout(() => (settling = false), 460); last = s; return () => clearTimeout(t); }
    last = s;
  });
</script>

<section class="pc card" aria-label="What this trade would cost">
  <div class="read">
    <span class="hero">
      {#if none}<span class="none">{none}</span>
      {:else if value == null}<span class="ring big" role="img" aria-label="Not known yet"></span>
      {:else}<span class="fig-v">{f(value)}</span><span class="fig-u">{THIN}SOL</span>{/if}
    </span>
    {#if warn}<span class="warn"><StateChip tone="warning">{warn}</StateChip></span>{/if}
    {#if sub.length}<p class="sub">{#each sub as s, i (i)}<span>{s}</span>{/each}</p>{/if}
  </div>
  {#if action}<div class="act">{@render action()}</div>{/if}
  {#if ways.length}
    <ul class="ways" class:settling>
      {#each ways as w (w.label)}
        <li class:on={w.on}>
          <span class="wl">{w.label}<HelpMark label={w.label} kind="legend" /></span>
          <span class="track" role="img" aria-label="{w.label}: {w.value == null ? 'not known' : `${f(w.value)} SOL`}">
            {#if w.value != null}<span class="bar" style:width="{Math.max(1.5, (Math.max(0, w.value) / max) * 100)}%"></span>{/if}
          </span>
          <span class="fig wv">{#if w.value == null}<span class="ring" role="img" aria-label="Not known yet"></span>{:else}<span class="fig-v">{f(w.value)}</span><span class="fig-u">{THIN}SOL</span>{/if}</span>
        </li>
      {/each}
      {#if saves}
        <li class="total"><span class="wl">{saves.label}<HelpMark label={saves.label} kind="legend" /></span><span></span><span class="fig wv"><span class="fig-v">{f(saves.value)}</span><span class="fig-u">{THIN}SOL</span></span></li>
      {/if}
    </ul>
  {/if}
  {#if notes}<div class="notes">{@render notes()}</div>{/if}
</section>

<style>
  .pc { padding: var(--space-card); display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "read act" "ways ways" "notes notes"; column-gap: 24px; }
  .pc .hero .fig-u { margin-left: 4px; }
  .read { grid-area: read; display: flex; align-items: center; gap: 16px; flex-wrap: wrap; }
  .hero { font: 600 var(--text-hero)/var(--text-hero-lh) var(--font-sans); letter-spacing: var(--tracking-hero); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .hero .fig-u { font-size: 18px; letter-spacing: 0; color: var(--fg-muted); font-weight: 500; margin-left: 2px; }
  .none { color: var(--fg-muted); }
  .warn { display: inline-flex; align-items: center; }
  .ring.big { width: 24px; height: 24px; border-width: 3px; }
  .sub { display: flex; gap: 12px; margin: 6px 0 0; font-size: var(--text-small); color: var(--fg-muted); white-space: nowrap; flex-wrap: wrap; }
  .sub span + span::before { content: "·"; margin-right: 12px; color: var(--fg-faint); }
  .act { grid-area: act; align-self: center; }
  .ways { grid-area: ways; list-style: none; margin: 16px 0 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
  .ways li { display: grid; grid-template-columns: minmax(150px, 220px) minmax(0, 1fr) 112px; gap: 16px; align-items: center; }
  .wl { color: var(--fg-muted); font-size: var(--text-small); }
  .on .wl { color: var(--fg); font-weight: 500; }
  .track { position: relative; height: 16px; border-radius: 8px; background: var(--bg-sunk); overflow: hidden; }
  .bar { position: absolute; inset: 0 auto 0 0; border-radius: 8px; background: var(--tare-3); }
  .on .bar { background: var(--tare); }
  .wv { text-align: right; font-weight: 500; }
  .total { padding-top: 10px; border-top: 1px solid var(--border-subtle); }
  .total .wl { color: var(--fg); font-weight: 600; }
  .notes { grid-area: notes; display: flex; flex-direction: column; gap: 6px; margin-top: 14px; }
  @media (prefers-reduced-motion: no-preference) { .settling .bar { transition: width var(--motion-settle) var(--ease-spring), background-color var(--motion-settle) linear; } }
  @media (width < 1024px) {
    .pc { grid-template-columns: minmax(0, 1fr); grid-template-areas: "read" "ways" "act" "notes"; }
    .read { display: block; }
    .sub { margin-top: 10px; flex-direction: column; gap: 2px; }
    .sub span + span::before { content: none; }
    .ways li { grid-template-columns: minmax(0, 1fr) 96px; grid-template-areas: "l v" "t t"; gap: 6px 12px; }
    .ways li .wl { grid-area: l; } .ways li .track { grid-area: t; } .ways li .wv { grid-area: v; }
    .total { grid-template-areas: "l v" !important; }
    .act { margin: 16px 0 0; width: 100%; }
    .act :global(.btn-wrap), .act :global(.btn) { width: 100%; }
  }
</style>
