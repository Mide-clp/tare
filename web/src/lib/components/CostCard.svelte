<!--
  CostCard (HANDOFF section 4, was the weigh line): the page's one figure and the cost split, Tare's signature chart.
  A card, padding 20. The hero figure 44/52 (36/44 phone) with its unit at 18 muted; the sub line (dollars · percent);
  the legend (10 px swatch r3, the part's words, its value with unit); the split bar 16 px high, r8, the parts in
  --tare, --tare-2, --tare-4 (size or waiting: the ramp greyed, no hatching), --tare-3 with 2 px card-coloured gaps,
  filling the card's width. One primary action at the top
  right on desk; on the phone the order is always legend, bar, then the action full width (review finding 14). When
  `subject` changes the parts travel to their new widths and settle (420 ms, the spring); at their place under reduced
  motion.
  The parts (HANDOFF section 4 and Changes since approval, product review 1 rows 1 to 7; the prototype's UI.cost):
  - One order everywhere, in legend, bar and screen-reader label: size, waiting, size or waiting, then fees (an ink
    part first).
  - A part that is zero for the set is not listed.
  - A part below zero is never a row with a minus. A negative waiting part is said under the rows: "The price moved
    0.002 SOL your way before your trade landed, so the cost is that much lower." A negative size part (the API folds
    these; one should not arrive) means the split failed: size and waiting together go under size or waiting,
    can't tell which.
  - Figures follow precision by size (lib/format): the hero by its size unless d is given; the parts at the hero's
    decimals, rounded as one set so they add up as printed, a part too small to show reading "under 0.01".

  Props
    value, unit ('SOL'), d (decimals)      the hero figure; null while it loads (the spinning ring). d defaults to the
                                           SOL rule (2 from 1 SOL, 3 under it); 2 for another unit
    signed                                 print the hero with its sign, + or minus (a result: +8.84, −29.64)
    none                                   words in place of the hero when the figure is not known and is not coming
                                           ("Not known"): still, muted, no ring; the bar is left out
    sub: string[]                          e.g. [usd(cost_usd), pct(cost_bps) + ' of what you traded']
    parts: { key, label?, value, unit?, d? }[]
                                           the split. key: impact, timing, joined (size and waiting the API could not
                                           tell apart), fees, or ink (a figure that is not a cost; ink parts keep their
                                           sign and are never folded or dropped). label defaults to the part's name in
                                           `tense` (PART_NAMES). A part's own d or unit prints it apart from the
                                           total's rounding. No parts: no legend and no bar.
    tense ('past' | 'present')             the default part names: past for what a trade cost ("Your trade size moved
                                           the price"), present for Plan a trade ("Your trade size moves the price")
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
  export type CostKey = 'impact' | 'timing' | 'joined' | 'fees';
  export type CostPart = { key: CostKey | 'ink'; label?: string; value: number | null; unit?: string; d?: number; help?: HelpKey | null };
  /** One line of Fees and tips in the full cost: its name, value and where it was read. */
  export type CostLineIn = { key: string; label: string; value: number; source?: string; help?: HelpKey | null; none?: boolean };
  /** The parts' names from the term list (PRODUCT-VOICE section 7), in their one order. Fees and tips holds every fee
   *  of the full cost (decision 4); the pool's own fee stays in the price and its help says so. */
  export const PART_ORDER: CostKey[] = ['impact', 'timing', 'joined', 'fees'];
  export const PART_NAMES: Record<'past' | 'present', Record<CostKey, string>> = {
    past: { impact: 'Your trade size moved the price', timing: 'The price moved before your trade landed', joined: "Trade size or price move, can't tell which", fees: 'Fees and tips' },
    present: { impact: 'Your trade size moves the price', timing: 'The price moves before your trade lands', joined: "Trade size or price move, can't tell which", fees: 'Fees and tips' },
  };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { partsAt, partWords, signed as signedNum, solD, THIN, whose } from '../format';
  import HelpMark from './HelpMark.svelte';

  let { value, unit = 'SOL', d, signed = false, none, sub = [], parts = [], lines, priceSource, ink = false, tense = 'past', its = false, subject, action, note, foot, label = 'What it cost', help }: {
    value: number | null; unit?: string; d?: number; signed?: boolean; none?: string; sub?: string[]; parts?: CostPart[]; lines?: CostLineIn[]; priceSource?: string;
    ink?: boolean; tense?: 'past' | 'present'; its?: boolean;
    subject?: string | number | null; action?: Snippet; note?: Snippet; foot?: Snippet; label?: string; help?: HelpKey;
  } = $props();

  const known = $derived(value != null && parts.every((p) => p.value != null));
  // The hero's decimals: given, else by size (lib/format).
  const hd = $derived(d ?? (unit === 'SOL' ? solD(value) : 2));
  const baseName = (p: CostPart) => p.label ?? (p.key === 'ink' ? '' : PART_NAMES[tense][p.key]);
  /** The part names follow the report's subject (HANDOFF 5 Dec, UI.who): "Its trade size moved the price" on sample
   *  data or a share link, "Your …" on a wallet the person pasted. The help is the same either way. */
  const nameOf = (p: CostPart) => (its ? whose(baseName(p)) : baseName(p));
  const helpOf = (p: CostPart): HelpKey | undefined => (p.help === undefined && its ? (baseName(p) as HelpKey) : p.help ?? undefined);

  // The parts to list: a negative size part folded into size or waiting, a negative waiting part taken out to be
  // said in words, parts that are zero left out, then one order (an ink part first).
  const RANK: Record<CostPart['key'], number> = { ink: 0, impact: 1, timing: 2, joined: 3, fees: 4 };
  const shaped = $derived.by(() => {
    let rows = parts.map((p) => ({ ...p }));
    let favour: CostPart | null = null;
    if (!ink) {
      // A size part below zero: the split failed, so size and waiting go together under size or waiting.
      const size = rows.find((p) => p.key === 'impact');
      if (size?.value != null && size.value < 0) {
        const wait = rows.find((p) => p.key === 'timing');
        const moved = size.value + (wait?.value ?? 0);
        const both = rows.find((p) => p.key === 'joined');
        if (both) both.value = (both.value ?? 0) + moved;
        else rows.push({ key: 'joined', value: moved, unit: size.unit, d: size.d });
        rows = rows.filter((p) => p !== size && p !== wait);
      }
      const wait = rows.find((p) => p.key === 'timing');
      if (wait?.value != null && wait.value < 0) { favour = wait; rows = rows.filter((p) => p !== wait); }
      rows = rows.filter((p) => p.key === 'ink' || p.value == null || p.value > 0);
    }
    return { list: rows.sort((a, b) => RANK[a.key] - RANK[b.key]), favour };
  });
  const list = $derived(shaped.list);
  // Each part's words. Cost parts in the hero's unit with no decimals of their own print at the hero's decimals,
  // rounded as one set so the printed parts add up as printed (lib/format partsAt).
  const words = $derived.by(() => {
    const out = list.map((p) => partWords(p.value, p.d ?? hd));
    if (!known || ink) return out;
    const shared = list.map((p, i) => [p, i] as const).filter(([p]) => p.d == null && (p.unit ?? unit) === unit);
    if (!shared.length) return out;
    const r = partsAt(shared.map(([p]) => p.value), undefined, hd);
    shared.forEach(([, i], k) => { out[i] = r.parts[k]; });
    return out;
  });
  // A waiting part that went the trade's way, in words under the rows.
  const favourWords = $derived.by(() => {
    const f = shaped.favour;
    if (!known || !f || f.value == null) return null;
    const amount = `${partWords(-f.value, f.d ?? hd)}${THIN}${f.unit ?? unit}`;
    return tense === 'present'
      ? `The price may move ${amount} your way before your trade lands, so the cost would be that much lower.`
      : `The price moved ${amount} your way before your trade landed, so the cost is that much lower.`;
  });
  // The full cost (HANDOFF section 4, CostCard): Fees and tips line by line under the bar, each its own segment.
  // a line counted and found to be nothing stays, reading "none found" (HANDOFF, cross-check 3)
  const feeLines = $derived((lines ?? []).filter((l) => l.value > 0 || l.none));
  const full = $derived(!!lines && known && !ink && unit === 'SOL');
  // Every figure of the breakdown at the hero's decimals, rounded as one set so they add up to the hero as printed.
  const bd = $derived.by(() => {
    if (!full) return null;
    const price = list.filter((p) => p.key !== 'fees');
    const vals = [...price.map((p) => p.value ?? 0), ...feeLines.map((l) => l.value)];
    const r = partsAt(vals, value, hd);
    const priceSum = price.reduce((a, p) => a + (p.value ?? 0), 0), feeSum = feeLines.reduce((a, l) => a + l.value, 0);
    return {
      price: price.map((p, i) => ({ p, w: r.parts[i] })),
      fees: feeLines.map((l, i) => ({ l, w: r.parts[price.length + i] })),
      priceSum: partWords(priceSum, hd), feeSum: partWords(feeSum, hd), hasPrice: priceSum > 0, hasFees: feeSum > 0,
    };
  });
  type Seg = { key: string; cls: string; value: number };
  const segs = $derived<Seg[]>(full
    ? [...list.filter((p) => p.key !== 'fees').map((p) => ({ key: p.key, cls: p.key, value: Math.max(0, p.value ?? 0) })), ...feeLines.map((l) => ({ key: `f-${l.key}`, cls: 'fees', value: l.value }))]
    : list.map((p) => ({ key: p.key, cls: p.key, value: Math.max(0, p.value ?? 0) })));
  const total = $derived(segs.reduce((a, s) => a + s.value, 0));
  const widths = $derived(segs.map((s) => (total > 0 ? (s.value / total) * 100 : 0)));
  // The first and last parts that take width get the bar's rounded ends.
  const ends = $derived.by(() => { const on = segs.filter((_, i) => widths[i] > 0); return { first: on[0], last: on[on.length - 1] }; });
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
  const srSplit = $derived(list.map((p, i) => `${nameOf(p)} ${words[i]} ${p.unit ?? unit}`).join(', ') + (favourWords ? `. ${favourWords}` : ''));
</script>

<section class="cost card" class:ink aria-label={label}>
  <div class="read">
    <span class="hero">
      {#if value == null && none}<span class="none">{none}</span>
      {:else if value == null}<span class="ring big" role="img" aria-label="Not known yet"></span>
      {:else}<span class="fig-v">{signed ? signedNum(value, hd) : partWords(value, hd)}</span><span class="fig-u">{THIN}{unit}</span>{/if}{#if help && value != null}<span class="hero-help"><HelpMark key={help} label={label} /></span>{/if}
    </span>
    {#if sub.length}<p class="sub">{#each sub as s, i (i)}<span>{s}</span>{/each}</p>{/if}
  </div>
  {#if action}<div class="act">{@render action()}</div>{:else if note}<div class="act note-r">{@render note()}</div>{/if}
  {#if parts.length && known && !full}
    <ul class="legend">
      {#each list as p, i (p.key)}
        <li>
          <span class="sw sw-{ink && p.key === 'impact' ? 'ink' : p.key}"></span><span class="pl">{nameOf(p)}{#if p.help !== null}<HelpMark label={nameOf(p)} kind="legend" key={helpOf(p)} />{/if}</span>
          <span class="fig"><span class="fig-v">{words[i]}</span><span class="fig-u">{THIN}{p.unit ?? unit}</span></span>
        </li>
      {/each}
    </ul>
    {#if favourWords}<p class="favour">{favourWords}</p>{/if}
  {/if}
  {#if showBar}
    <div class="bar" class:settling role="img" aria-label={known && parts.length ? `Split: ${srSplit}` : 'Split not known yet'}>
      {#if known}
        {#each segs as s, i (s.key)}<span class="part tp-{s.cls}" class:none={widths[i] <= 0} class:first={ends.first === s} class:last={ends.last === s} style:width="{widths[i]}%"></span>{/each}
      {/if}
    </div>
  {/if}
  {#if bd}
    <div class="bd">
      {#if bd.hasPrice}
        <section class="bd-g">
          <h3 class="bd-h"><span>Worse prices than other traders got<HelpMark label="Worse prices than other traders got" kind="figure" /></span><span class="fig"><span class="fig-v">{bd.priceSum}</span><span class="fig-u">{THIN}{unit}</span></span></h3>
          <ul>
            {#each bd.price as { p, w } (p.key)}
              <li><span class="sw sw-{p.key}"></span><span class="pl">{nameOf(p)}{#if p.help !== null}<HelpMark label={nameOf(p)} kind="legend" key={helpOf(p)} />{/if}</span><span class="fig"><span class="fig-v">{w}</span><span class="fig-u">{THIN}{unit}</span></span></li>
            {/each}
          </ul>
          {#if favourWords}<p class="favour">{favourWords}</p>{/if}
          {#if priceSource}<p class="src">{priceSource} Data by CoinGecko API</p>{/if}
        </section>
      {/if}
      {#if bd.hasFees}
        <section class="bd-g">
          <h3 class="bd-h"><span>Fees and tips<HelpMark label="Fees and tips" kind="figure" /></span><span class="fig"><span class="fig-v">{bd.feeSum}</span><span class="fig-u">{THIN}{unit}</span></span></h3>
          <ul>
            {#each bd.fees as { l, w } (l.key)}
              <li class="has-src"><span class="sw sw-fees"></span><span class="pl">{l.label}{#if l.help !== null && !l.source}<HelpMark label={l.label} kind="legend" key={l.help} />{/if}{#if l.source}<span class="src">{l.source}</span>{/if}</span>{#if l.value > 0}<span class="fig"><span class="fig-v">{w}</span><span class="fig-u">{THIN}{unit}</span></span>{:else}<span class="muted">none found</span>{/if}</li>
            {/each}
          </ul>
          <p class="src">Fees and tips are read from Solana.</p>
        </section>
      {/if}
    </div>
  {/if}
  {#if foot}<div class="foot">{@render foot()}</div>{/if}
</section>

<style>
  .cost { padding: var(--space-card); display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "read act" "legend legend" "favour favour" "bar bar" "bd bd" "foot foot"; column-gap: 24px; }
  /* The full cost under the bar: two groups, two columns on desk, one on the phone. */
  .bd { grid-area: bd; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px 32px; margin-top: 20px; }
  .bd-g ul { list-style: none; margin: 8px 0 0; padding: 0; display: grid; gap: 8px; }
  .bd-g li { display: grid; grid-template-columns: 10px minmax(0, 1fr) auto; gap: 8px; align-items: baseline; }
  .bd-g li .sw { align-self: center; }
  .bd-g li.has-src .sw { align-self: start; margin-top: 5px; }
  .bd-h { display: flex; justify-content: space-between; gap: 12px; margin: 0; font: 600 14px/20px var(--font-sans); }
  .bd .fig { font-weight: 500; white-space: nowrap; }
  .bd .src { display: block; font-size: 13px; line-height: 18px; color: var(--fg-muted); margin-top: 2px; }
  .bd-g > .src { margin-top: 8px; }
  .bd-g .favour { margin-top: 8px; }
  .favour { grid-area: favour; margin: 10px 0 0; font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); }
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
  .bar { grid-area: bar; display: flex; gap: 2px; height: 16px; margin: 20px 0 0; border-radius: 8px; overflow: hidden; background: var(--bg-sunk); }
  .part { display: block; height: 100%; min-width: 0; }
  .part.none { display: none; }
  .part.first { border-radius: 8px 0 0 8px; } .part.last { border-radius: 0 8px 8px 0; } .part.first.last { border-radius: 8px; }
  .tp-impact { background: var(--tare); } .tp-timing { background: var(--tare-2); } .tp-fees { background: var(--tare-3); } .tp-ink { background: var(--fg); }
  /* Size or waiting, can't tell which: the berry ramp greyed, no hatching. */
  .tp-joined { background: var(--tare-4); }
  .ink .tp-impact { background: var(--fg); }
  .foot { grid-area: foot; display: flex; justify-content: space-between; gap: 8px 24px; flex-wrap: wrap; margin-top: 16px; padding-top: 14px; border-top: 1px solid var(--border-subtle); font-size: var(--text-small); color: var(--fg-muted); }
  .foot :global(.fig) { color: var(--fg); font-weight: 500; margin-left: 6px; }
  @media (prefers-reduced-motion: no-preference) { .settling .part { transition: width var(--motion-settle) var(--ease-spring); } }
  @media (width < 1024px) {
    .cost { grid-template-columns: minmax(0, 1fr); grid-template-areas: "read" "legend" "favour" "bar" "act" "bd" "foot"; }
    .bd { grid-template-columns: minmax(0, 1fr); }
    .read { display: block; }
    .sub { margin-top: 10px; }
    .legend { flex-direction: column; gap: 8px; }
    .act { margin: 16px 0 0; width: 100%; }
    .act :global(.btn-wrap), .act :global(.btn), .act :global([data-component="Button"]) { width: 100%; }
    .note-r { text-align: left; margin-top: 8px; }
    .bar { margin-top: 16px; }
  }
</style>
