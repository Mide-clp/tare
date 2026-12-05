<!--
  CostCard (HANDOFF section 4, was the weigh line): the page's one figure and the cost split, Tare's signature chart.
  A card, padding 20. The hero figure 44/52 (36/44 phone) with its unit at 18 muted; the sub line (dollars · percent);
  the legend (10 px swatch r3, the part's words, its value with unit); the split bar 16 px high, r8, the parts in
  --tare, --tare-2, --tare-4 (not sure which: the ramp greyed, no hatching), --tare-3 with 2 px card-coloured gaps,
  filling the card's width. One primary action at the top
  right on desk; on the phone the order is always legend, bar, then the action full width (review finding 14). When
  `subject` changes the parts travel to their new widths and settle (420 ms, the spring); at their place under reduced
  motion.
  The parts (HANDOFF section 4 and Changes since approval, product review 1 rows 1 to 7; the prototype's UI.cost):
  - One order everywhere, in legend, bar and screen-reader label: price impact, delay, not sure which, then fees and
    tips (an ink part first). Price impact, delay and not sure which make up slippage (cost terms deck, 5 Dec).
  - A part that is zero for the set is not listed.
  - A part below zero is never a row with a minus. A negative delay is said under the rows: "The price moved 0.002 SOL
    your way while your trade was waiting to land, so the slippage is that much lower." A negative price impact (the
    API folds these; one should not arrive) means the split failed: both go under not sure which.
  - The sums (costSums): the parts sum under the slippage parts ("7.15 + 4.20 + 3.83 = 15.18 SOL", only with more
    than one part) and "Slippage 15.18 + fees and tips 0.97 = 16.15 SOL" at the total, both from the shown numbers.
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
                                           the split. key: impact, timing, joined (price impact and delay the API
                                           could not split), fees, or ink (a figure that is not a cost; ink parts keep their
                                           sign and are never folded or dropped). label defaults to the part's name in
                                           `tense` (PART_NAMES). A part's own d or unit prints it apart from the
                                           total's rounding. No parts: no legend and no bar.
    tense ('past' | 'present')             the default part names: past for what a trade cost, present for Plan a
                                           trade; both read Price impact,
                                           Delay, Not sure which, and the part lines under them follow the tense
    ink                                    a figure that is not a cost (Your wallet's result): the impact part in ink
    subject                                what the card is about now (a trade's signature, a group); a change settles
    action                                 snippet: the one primary Button
    note                                   snippet: a quiet line at the right instead of an action
    foot                                   snippet: a quiet line under the bar, over a hairline ("At the market price you
                                           would have got 2.73 SOL"); wrap figures in <span class="fig">
    label                                  the region's accessible name (default "What it cost")
    help                                   a help key (lib/copy/help.ts) for a mark (?) after the hero figure, when
                                           the page has a sentence for it (Your wallet: 'wallet:Made')
    parts[].help                           a part's key, when not the one its label finds (kind legend, on the page in
                                           view), or null for none; every legend entry with a sentence gets a mark
-->
<script lang="ts" module>
  import type { HelpKey } from '../copy/help';
  import { partsAt, partWords } from '../format';
  export type CostKey = 'impact' | 'timing' | 'joined' | 'fees';
  export type CostPart = { key: CostKey | 'ink'; label?: string; value: number | null; unit?: string; d?: number; help?: HelpKey | null };
  /** One line of Fees and tips in the full cost: its name, value and where it was read. */
  export type CostLineIn = { key: string; label: string; value: number; source?: string; help?: HelpKey | null; none?: boolean };
  /** The parts' names from the term list (PRODUCT-VOICE section 7), in their one order. Fees and tips holds every fee
   *  of the full cost (decision 4); the pool's own fee stays in the price and its help says so. */
  export const PART_ORDER: CostKey[] = ['impact', 'timing', 'joined', 'fees'];
  const RANK: Record<CostPart['key'], number> = { ink: 0, impact: 1, timing: 2, joined: 3, fees: 4 };
  /** The parts to list: a negative price impact folded into not sure which, a negative delay taken out to be said in
   *  words, parts that are zero left out, then one order (an ink part first). */
  export function shapeParts(parts: CostPart[], ink = false): { list: CostPart[]; favour: CostPart | null } {
    let rows = parts.map((p) => ({ ...p }));
    let favour: CostPart | null = null;
    if (!ink) {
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
  }
  /** The sum of numbers as printed ("7.15", "4.20"), at the widest decimals among them; null when one is not a plain
   *  number ("under 0.01"). */
  export function sumShown(ws: string[]): string | null {
    if (!ws.length || ws.some((w) => !/^-?[\d,]*\.?\d+$/.test(w))) return null;
    const dec = Math.max(0, ...ws.map((w) => (w.split('.')[1] ?? '').length));
    const t = ws.reduce((a, w) => a + Number(w.replace(/,/g, '')), 0);
    return partWords(t, dec);
  }
  /** The cost block's two sums, from the numbers as shown (cost terms deck, "The sums"): slippage (its parts rounded
   *  as one set with the fees so everything adds up to the figure), fees and tips, and the total. One function, so a
   *  page's sentence and its card always print the same numbers. */
  export function costSums(parts: CostPart[], lines: CostLineIn[] | undefined, value: number, d: number) {
    const list = shapeParts(parts).list;
    const price = list.filter((p) => p.key !== 'fees' && p.key !== 'ink');
    const fees = lines?.length ? lines.filter((l) => l.value > 0 || l.none).map((l) => l.value) : list.filter((p) => p.key === 'fees').map((p) => p.value ?? 0);
    const r = partsAt([...price.map((p) => p.value ?? 0), ...fees], value, d);
    const pw = r.parts.slice(0, price.length), fw = r.parts.slice(price.length);
    // a fee line read "under 0.01" cannot be added: the fees as one figure, as the fees heading shows them
    const ps = sumShown(pw), fs = sumShown(fw) ?? (fees.length ? partWords(fees.reduce((a, v) => a + v, 0), d) : null);
    return {
      priceParts: pw, slippage: ps, fees: fs, total: ps != null && fs != null ? sumShown([ps, fs]) : null,
      partsLine: pw.length > 1 && ps != null ? `${pw.join(' + ')} = ${ps}` : null,
      totalLine: pw.length && fees.some((v) => v > 0) && ps != null && fs != null ? `Slippage ${ps} + fees and tips ${fs} = ${sumShown([ps, fs])}` : null,
    };
  }
  /** Cost terms deck (5 Dec): the trader's words, one name everywhere. Slippage is made of Price impact, Delay and Not
   *  sure which; Fees and tips stays outside it. Nouns have no tense: one set of names; the lines under them keep it. */
  const NAMES: Record<CostKey, string> = { impact: 'Price impact', timing: 'Delay', joined: 'Not sure which', fees: 'Fees and tips' };
  export const PART_NAMES: Record<'past' | 'present', Record<CostKey, string>> = { past: NAMES, present: NAMES };
  /** The line under each part's name, on the page (not only in the help mark). */
  export const PART_LINES: Record<'past' | 'present', Partial<Record<CostKey, string>>> = {
    past: {
      impact: 'Your trade’s own size moved the price. The same price impact Jupiter shows before you swap.',
      timing: 'The price moved while your trade was waiting to land.',
      joined: 'Price impact or delay. Too few other trades at that moment to split it.',
    },
    present: {
      impact: 'Your trade’s own size would move the price. The same price impact Jupiter shows before you swap.',
      timing: 'The price can move while your trade is waiting to land.',
      joined: 'Price impact or delay. Too few other trades at that moment to split it.',
    },
  };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { signed as signedNum, solD, THIN, whose } from '../format';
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
  /** The part names follow the report's subject (HANDOFF 5 Dec, UI.who): "Price impact" on a shared report
   *  data or a share link, "Your …" on a wallet the person pasted. The help is the same either way. */
  const nameOf = (p: CostPart) => (its ? whose(baseName(p)) : baseName(p));
  /** A part's help: its own key when given; else the term's key (Plan a trade's present tense has its own). */
  const helpOf = (p: CostPart): HelpKey | undefined => {
    if (p.help !== undefined) return p.help ?? undefined;
    if (p.key === 'ink' || p.label) return its ? (baseName(p) as HelpKey) : undefined;
    return (tense === 'present' && (p.key === 'impact' || p.key === 'timing') ? `planner:${NAMES[p.key]}` : NAMES[p.key]) as HelpKey;
  };
  /** The line under a part's name: "your" becomes "its" on a wallet that is not the reader's. */
  const lineOf = (p: CostPart) => { if (p.key === 'ink' || p.label) return ''; const l = PART_LINES[tense][p.key] ?? ''; return its ? l.replace(/\bYour trade’s\b/g, 'Its trade’s').replace(/\byour trade\b/g, 'its trade') : l; };

  const shaped = $derived(shapeParts(parts, ink));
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
    const w = its ? 'its' : 'your';
    return tense === 'present'
      ? `The price may move ${amount} ${w} way while ${w} trade is waiting to land, so the slippage would be that much lower.`
      : `The price moved ${amount} ${w} way while ${w} trade was waiting to land, so the slippage is that much lower.`;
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
    // The sums add the numbers as shown, so the reader's own sum always matches (cost terms deck, "The sums").
    const shownP = r.parts.slice(0, price.length), shownF = r.parts.slice(price.length);
    const ps = sumShown(shownP), fs = sumShown(shownF);
    return {
      price: price.map((p, i) => ({ p, w: r.parts[i] })),
      fees: feeLines.map((l, i) => ({ l, w: r.parts[price.length + i] })),
      priceSum: ps ?? partWords(priceSum, hd), feeSum: fs ?? partWords(feeSum, hd), hasPrice: priceSum > 0, hasFees: feeSum > 0,
      partsLine: price.length > 1 && ps != null ? `${shownP.join(' + ')} = ${ps}${THIN}${unit}` : null,
      // the fees as their heading shows them: a line read "under 0.01" cannot be added, the group's figure can
      totalLine: priceSum > 0 && feeSum > 0 && ps != null && sumShown([ps, fs ?? partWords(feeSum, hd)]) != null
        ? `Slippage ${ps} + fees and tips ${fs ?? partWords(feeSum, hd)} = ${sumShown([ps, fs ?? partWords(feeSum, hd)])}${THIN}${unit}` : null,
    };
  });
  // The same two sums for the legend form (Trades, Plan a trade): price parts, then fees.
  const legendSums = $derived.by(() => {
    if (!known || ink || full) return null;
    const pi = list.map((p, i) => [p, i] as const).filter(([p]) => p.key !== 'fees' && (p.unit ?? unit) === unit);
    const fi = list.map((p, i) => [p, i] as const).filter(([p]) => p.key === 'fees');
    const pw = pi.map(([, i]) => words[i]), fw = fi.map(([, i]) => words[i]);
    const ps = sumShown(pw), fs = sumShown(fw);
    return {
      partsLine: pw.length > 1 && ps != null ? `${pw.join(' + ')} = ${ps}${THIN}${unit}` : null,
      totalLine: pw.length && fw.length && ps != null && fs != null ? `Slippage ${ps} + fees and tips ${fs} = ${sumShown([ps, fs])}${THIN}${unit}` : null,
    };
  });
  /** "You paid 15.18 SOL more than the market price at the moment you traded." ("It paid", or "would pay" ahead). */
  const slipLine = (x: string) => {
    const who = its ? 'It' : 'You', w = its ? 'it' : 'you';
    return tense === 'present'
      ? `${who} would pay ${x}${THIN}${unit} more than the market price at the moment ${w} trade.`
      : `${who} paid ${x}${THIN}${unit} more than the market price at the moment ${w} traded.`;
  };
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
  const sumUnder = $derived(full ? (bd?.totalLine ?? null) : (legendSums?.totalLine ?? null));
  const srSplit = $derived(list.map((p, i) => `${nameOf(p).toLowerCase()} ${words[i]} ${p.unit ?? unit}`).join(', ') + (favourWords ? `. ${favourWords}` : ''));
</script>

<section class="cost card" class:ink aria-label={label}>
  <div class="read">
    <span class="hero">
      {#if value == null && none}<span class="none">{none}</span>
      {:else if value == null}<span class="ring big" role="img" aria-label="Not known yet"></span>
      {:else}<span class="fig-v">{signed ? signedNum(value, hd) : partWords(value, hd)}</span><span class="fig-u">{THIN}{unit}</span>{/if}{#if help && value != null}<span class="hero-help"><HelpMark key={help} label={label} /></span>{/if}
    </span>
    <!-- the second sum is the sentence under the figure (HANDOFF 5 Dec, cost terms) -->
    {#if value != null && sumUnder}<p class="total-sum">{sumUnder}</p>{/if}
    {#if sub.length}<p class="sub">{#each sub as s, i (i)}<span>{s}</span>{/each}</p>{/if}
  </div>
  {#if action}<div class="act">{@render action()}</div>{:else if note}<div class="act note-r">{@render note()}</div>{/if}
  {#if parts.length && known && !full}
    <ul class="legend">
      {#each list as p, i (p.key)}
        <li>
          <span class="sw sw-{ink && p.key === 'impact' ? 'ink' : p.key}"></span><span class="pl" title={lineOf(p) || undefined}>{nameOf(p)}{#if p.help !== null}<HelpMark label={nameOf(p)} kind="legend" key={helpOf(p)} />{/if}</span>
          <span class="fig"><span class="fig-v">{words[i]}</span><span class="fig-u">{THIN}{p.unit ?? unit}</span></span>
        </li>
      {/each}
    </ul>
    {#if favourWords}<p class="favour">{favourWords}</p>{/if}
    {#if legendSums?.partsLine}<p class="favour sums">{#if legendSums.partsLine}<span>{legendSums.partsLine}</span>{/if}</p>{/if}
  {/if}
  {#if showBar}
    <div class="bar" class:settling role="img" aria-label={known && parts.length ? `${ink ? 'Split' : 'Trading cost'}: ${srSplit}` : 'Split not known yet'}>
      {#if known}
        {#each segs as s, i (s.key)}<span class="part tp-{s.cls}" class:none={widths[i] <= 0} class:first={ends.first === s} class:last={ends.last === s} style:width="{widths[i]}%"></span>{/each}
      {/if}
    </div>
  {/if}
  {#if bd}
    <div class="bd">
      {#if bd.hasPrice}
        <section class="bd-g">
          <h3 class="bd-h"><span>Slippage<HelpMark label="Slippage" kind="figure" /></span><span class="fig"><span class="fig-v">{bd.priceSum}</span><span class="fig-u">{THIN}{unit}</span></span></h3>
          <p class="bd-l">{slipLine(bd.priceSum)}</p>
          <p class="bd-m">Made of:</p>
          <ul>
            {#each bd.price as { p, w } (p.key)}
              <li class="has-src"><span class="sw sw-{p.key}"></span><span class="pl">{nameOf(p)}{#if p.help !== null}<HelpMark label={nameOf(p)} kind="legend" key={helpOf(p)} />{/if}{#if lineOf(p)}<span class="src">{lineOf(p)}</span>{/if}</span><span class="fig"><span class="fig-v">{w}</span><span class="fig-u">{THIN}{unit}</span></span></li>
            {/each}
          </ul>
          {#if bd.partsLine}<p class="sum">{bd.partsLine}</p>{/if}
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
  .bd-l { margin: 6px 0 0; font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); }
  .bd-m { margin: 8px 0 0; font-size: 13px; color: var(--fg-muted); }
  .sum { margin: 8px 0 0; padding-top: 6px; border-top: 1px solid var(--border-subtle); font-size: var(--text-small); font-variant-numeric: tabular-nums; text-align: right; }
  .total-sum { flex-basis: 100%; margin: -10px 0 0; font: 500 14px/20px var(--font-sans); font-variant-numeric: tabular-nums; }
  .sums { display: flex; flex-direction: column; gap: 2px; font-variant-numeric: tabular-nums; }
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
  /* Not sure which: the berry ramp greyed, no hatching. */
  .tp-joined { background: var(--tare-4); }
  .ink .tp-impact { background: var(--fg); }
  .foot { grid-area: foot; display: flex; justify-content: space-between; gap: 8px 24px; flex-wrap: wrap; margin-top: 16px; padding-top: 14px; border-top: 1px solid var(--border-subtle); font-size: var(--text-small); color: var(--fg-muted); }
  .foot :global(.fig) { color: var(--fg); font-weight: 500; margin-left: 6px; }
  @media (prefers-reduced-motion: no-preference) { .settling .part { transition: width var(--motion-settle) var(--ease-spring); } }
  @media (width < 1024px) {
    .cost { grid-template-columns: minmax(0, 1fr); grid-template-areas: "read" "legend" "favour" "bar" "act" "bd" "foot"; }
    .bd { grid-template-columns: minmax(0, 1fr); }
    .read { display: block; }
    .total-sum { margin-top: 4px; }
    .sub { margin-top: 10px; }
    .legend { flex-direction: column; gap: 8px; }
    .act { margin: 16px 0 0; width: 100%; }
    .act :global(.btn-wrap), .act :global(.btn), .act :global([data-component="Button"]) { width: 100%; }
    .note-r { text-align: left; margin-top: 8px; }
    .bar { margin-top: 16px; }
  }
</style>
