<!--
  CostCard (HANDOFF section 4, was the weigh line): the page's one figure and the cost split, Tare's signature chart.
  A card, padding 20. The hero figure 44/52 (36/44 phone) with its unit at 18 muted; the sub line (dollars · percent);
  the legend (10 px swatch r3, the part's words, its value with unit); the split bar 16 px high, r8, the parts in
  --tare, --tare-2, --tare-3 with 2 px card-coloured gaps, filling the card's width. One primary action at the top
  right on desk; on the phone the order is always legend, bar, then the action full width (review finding 14). When
  `subject` changes the parts travel to their new widths and settle (420 ms, the spring); at their place under reduced
  motion. The parts always show in one order: size, waiting, size or waiting, then fees (an ink part first).
  Figures follow precision by size (lib/format): the hero by its size unless d is given; the parts at the hero's
  decimals, rounded so they add up to it as printed, a part too small to show reading "under 0.01".

  Props
    value, unit ('SOL'), d (decimals)      the hero figure; null while it loads (the spinning ring). d defaults to the
                                           SOL rule (2 from 1 SOL, 3 under it); 2 for another unit
    signed                                 print the hero with its sign, + or minus (a result: +8.84, −29.64)
    none                                   words in place of the hero when the figure is not known and is not coming
                                           ("Not known"): still, muted, no ring; the bar is left out
    sub: string[]                          e.g. [usd(cost_usd), pct(cost_bps) + ' of what you traded']
    parts: { key, label, value, unit?, d? }[]
                                           the split, labels in the user's words ("Your trade size moved the price").
                                           key: impact, timing, joined ("Size or waiting, can't tell which": size and
                                           waiting the API could not tell apart, striped in both hues), fees, or ink
                                           (a figure that is not a cost). A part's own d or unit prints it apart from
                                           the total's rounding. A part below zero (the price moved in the
                                           trade's favour) prints with its minus and "in your favour" in the legend
                                           and takes no width in the bar. No parts: no legend and no bar.
    ink                                    a figure that is not a cost (Your wallet's result): the impact part in ink
    subject                                what the card is about now (a trade's signature, a group); a change settles
    action                                 snippet: the one primary Button
    note                                   snippet: a quiet line at the right instead of an action
    foot                                   snippet: a quiet line under the bar, over a hairline ("At the fair price you
                                           would have got 2.73 SOL"); wrap figures in <span class="fig">
    label                                  the region's accessible name (default "What it cost")
    help                                   a help key (lib/copy/help.ts) for a mark (?) after the hero figure, when
                                           the page has a sentence for it (Your wallet: 'wallet:Made')
    parts[].help                           a part's key, when not the one its label finds (kind legend, on the page in
                                           view), or null for none; every legend entry with a sentence gets a mark
-->
<script lang="ts" module>
  import type { HelpKey } from '../copy/help';
  export type CostPart = { key: 'impact' | 'joined' | 'timing' | 'fees' | 'ink'; label: string; value: number | null; unit?: string; d?: number; help?: HelpKey | null };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { num, partsAt, partWords, signed as signedNum, solD, THIN } from '../format';
  import HelpMark from './HelpMark.svelte';

  let { value, unit = 'SOL', d, signed = false, none, sub = [], parts = [], ink = false, subject, action, note, foot, label = 'What it cost', help }: {
    value: number | null; unit?: string; d?: number; signed?: boolean; none?: string; sub?: string[]; parts?: CostPart[]; ink?: boolean;
    subject?: string | number | null; action?: Snippet; note?: Snippet; foot?: Snippet; label?: string; help?: HelpKey;
  } = $props();

  // One order everywhere (product review 1, finding 1): an ink part, then size, waiting, size or waiting, fees.
  const RANK: Record<CostPart['key'], number> = { ink: 0, impact: 1, timing: 2, joined: 3, fees: 4 };
  const list = $derived([...parts].sort((a, b) => RANK[a.key] - RANK[b.key]));
  const known = $derived(value != null && parts.every((p) => p.value != null));
  // The hero's decimals: given, else by size (lib/format).
  const hd = $derived(d ?? (unit === 'SOL' ? solD(value) : 2));
  // Each part's words. Parts in the hero's unit with no decimals of their own print at the hero's decimals; when they
  // add up to the hero (a cost split), they are rounded so the printed parts sum to the printed hero.
  const words = $derived.by(() => {
    const shared = list.map((p, i) => [p, i] as const).filter(([p]) => p.d == null && (p.unit ?? unit) === unit);
    const out = list.map((p) => partWords(p.value, p.d ?? hd));
    if (!known || ink || !shared.length) return out;
    const sum = shared.reduce((a, [p]) => a + (p.value ?? 0), 0);
    if (Math.abs(sum - (value ?? 0)) >= 10 ** -hd) return out;
    const r = partsAt(shared.map(([p]) => p.value), value, hd);
    shared.forEach(([, i], k) => { out[i] = r.parts[k]; });
    return out;
  });
  const total = $derived(list.reduce((a, p) => a + Math.max(0, p.value ?? 0), 0));
  const widths = $derived(list.map((p) => (total > 0 ? (Math.max(0, p.value ?? 0) / total) * 100 : 0)));
  // The first and last parts that take width get the bar's rounded ends.
  const ends = $derived.by(() => { const on = list.filter((_, i) => widths[i] > 0); return { first: on[0], last: on[on.length - 1] }; });
  // The bar: drawn when there are parts; while the figure loads, an empty track holds its place.
  const showBar = $derived(parts.length > 0 || (value == null && !none));
  // The settle runs only when the subject changes, never on first paint.
  let settling = $state(false);
  let last: unknown = undefined;
  $effect(() => {
    const s = subject;
    if (last !== undefined && s !== last) { settling = true; const t = setTimeout(() => (settling = false), 460); last = s; return () => clearTimeout(t); }
    last = s;
  });
  const fav = (p: CostPart) => p.value != null && p.value < 0 && p.key !== 'ink';
  const srSplit = $derived(list.map((p, i) => `${p.label} ${words[i]} ${p.unit ?? unit}${fav(p) ? ', in your favour' : ''}`).join(', '));
</script>

<section class="cost card" class:ink aria-label={label}>
  <div class="read">
    <span class="hero">
      {#if value == null && none}<span class="none">{none}</span>
      {:else if value == null}<span class="ring big" role="img" aria-label="Not known yet"></span>
      {:else}<span class="fig-v">{signed ? signedNum(value, hd) : num(value, hd)}</span><span class="fig-u">{THIN}{unit}</span>{/if}{#if help && value != null}<span class="hero-help"><HelpMark key={help} label={label} /></span>{/if}
    </span>
    {#if sub.length}<p class="sub">{#each sub as s, i (i)}<span>{s}</span>{/each}</p>{/if}
  </div>
  {#if action}<div class="act">{@render action()}</div>{:else if note}<div class="act note-r">{@render note()}</div>{/if}
  {#if parts.length && known}
    <ul class="legend">
      {#each list as p, i (p.key)}
        <li class:fav={fav(p)}>
          <span class="sw sw-{ink && p.key === 'impact' ? 'ink' : p.key}"></span><span class="pl">{p.label}{#if p.help !== null}<HelpMark label={p.label} kind="legend" key={p.help} />{/if}</span>
          {#if fav(p)}<span class="fav-w">in your favour</span>{/if}
          <span class="fig"><span class="fig-v">{words[i]}</span><span class="fig-u">{THIN}{p.unit ?? unit}</span></span>
        </li>
      {/each}
    </ul>
  {/if}
  {#if showBar}
    <div class="bar" class:settling role="img" aria-label={known && parts.length ? `Split: ${srSplit}` : 'Split not known yet'}>
      {#if known}
        {#each list as p, i (p.key)}<span class="part tp-{p.key}" class:none={widths[i] <= 0} class:first={ends.first === p} class:last={ends.last === p} style:width="{widths[i]}%"></span>{/each}
      {/if}
    </div>
  {/if}
  {#if foot}<div class="foot">{@render foot()}</div>{/if}
</section>

<style>
  .cost { padding: var(--space-card); display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "read act" "legend legend" "bar bar" "foot foot"; column-gap: 24px; }
  .read { grid-area: read; display: flex; align-items: center; gap: 16px; flex-wrap: wrap; }
  .hero { font: 600 var(--text-hero)/var(--text-hero-lh) var(--font-sans); letter-spacing: var(--tracking-hero); color: var(--fg); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .hero .fig-u { font-size: 18px; letter-spacing: 0; color: var(--fg-muted); font-weight: 500; margin-left: 2px; }
  .hero .none { color: var(--fg-muted); }
  /* The hero's mark sits on the figure's baseline side, at body size, and opens above, clear of the figure and the split. */
  .hero-help { display: inline-block; font: 400 var(--text-body)/1 var(--font-sans); letter-spacing: 0; vertical-align: middle; margin-left: 2px; }
  .ring.big { width: 24px; height: 24px; border-width: 3px; }
  .sub { display: flex; gap: 12px; margin: 6px 0 0; font-size: var(--text-small); color: var(--fg-muted); white-space: nowrap; flex-wrap: wrap; align-self: center; }
  .sub span + span::before { content: "·"; margin-right: 12px; color: var(--fg-faint); }
  .act { grid-area: act; align-self: center; }
  .note-r { font-size: var(--text-small); color: var(--fg-muted); text-align: right; }
  .legend { grid-area: legend; display: flex; gap: 8px 24px; flex-wrap: wrap; margin: 16px 0 0; padding: 0; list-style: none; }
  .legend li { display: inline-flex; align-items: center; gap: 8px; white-space: nowrap; }
  .pl { color: var(--fg-muted); }
  .legend .fig { font-weight: 500; }
  /* A part in the trade's favour takes no width, so its swatch is drawn open and the words say why. */
  .fav .sw { background: none; box-shadow: inset 0 0 0 1.5px var(--tare); }
  .fav .sw-timing, .fav .sw-joined { box-shadow: inset 0 0 0 1.5px var(--tare-2); } .fav .sw-fees { box-shadow: inset 0 0 0 1.5px var(--tare-3); }
  .fav-w { font-size: var(--text-caption); color: var(--fg-faint); margin-left: -2px; }
  .bar { grid-area: bar; display: flex; gap: 2px; height: 16px; margin: 20px 0 0; border-radius: 8px; overflow: hidden; background: var(--bg-sunk); }
  .part { display: block; height: 100%; min-width: 0; }
  .part.none { display: none; }
  .part.first { border-radius: 8px 0 0 8px; } .part.last { border-radius: 0 8px 8px 0; } .part.first.last { border-radius: 8px; }
  .tp-impact { background: var(--tare); } .tp-timing { background: var(--tare-2); } .tp-fees { background: var(--tare-3); } .tp-ink { background: var(--fg); }
  /* Size or waiting, can't tell which: both hues, striped (as the Start example draws it). */
  .tp-joined { background: repeating-linear-gradient(135deg, var(--tare) 0 3px, var(--tare-2) 3px 6px); }
  .ink .tp-impact { background: var(--fg); }
  .foot { grid-area: foot; display: flex; justify-content: space-between; gap: 8px 24px; flex-wrap: wrap; margin-top: 16px; padding-top: 14px; border-top: 1px solid var(--border-subtle); font-size: var(--text-small); color: var(--fg-muted); }
  .foot :global(.fig) { color: var(--fg); font-weight: 500; margin-left: 6px; }
  @media (prefers-reduced-motion: no-preference) { .settling .part { transition: width var(--motion-settle) var(--ease-spring); } }
  @media (width < 1024px) {
    .cost { grid-template-columns: minmax(0, 1fr); grid-template-areas: "read" "legend" "bar" "act" "foot"; }
    .read { display: block; }
    .sub { margin-top: 10px; }
    .legend { flex-direction: column; gap: 8px; }
    .act { margin: 16px 0 0; width: 100%; }
    .act :global(.btn-wrap), .act :global(.btn), .act :global([data-component="Button"]) { width: 100%; }
    .note-r { text-align: left; margin-top: 8px; }
    .bar { margin-top: 16px; }
  }
</style>
