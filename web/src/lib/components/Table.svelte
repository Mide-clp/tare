<!--
  Table: a card with a title (16/22) and a meta line, then the table.
  - Sortable heads. The head row is on --bg-sunk, 36 px, 13 px muted.
  - Rows are 44 px (52 on the phone), with 1 px rules.
  - The picked row is under --layer-cursor, with a 3 px berry edge that glides in 80 ms.
    It jumps under reduced motion and on key repeat.
  - A foot line, with "Data by CoinGecko API" when its figures come from CoinGecko.

  The picked row is `selected` (a row key, bindable). A pick made elsewhere moves the cursor here:
  a chart dot, ?swap= in the address, or the keys of the page. A pick made here goes to the page through onselect.
  Keys, with the table focused (one tab stop): J or Down, K or Up move the cursor and call onselect(row, 'key').
  Enter calls onopen. Space calls onselect. A click picks (onselect(row, 'pointer')).
  A double click also opens. No screen names this shortcut.
  A row picked with these keys scrolls into view when off screen. A pick from the page does too when `jump` is set
  (the keys of the page made it). It also jumps, and does not glide. A pick on a chart never scrolls the page.

  Help: the label of each head is a dotted word that opens its sentence from lib/copy/help.ts.
  The lookup uses the label, kind column, on the page in view. The `help` of a column names another key, or null for none.
  Thus a head costs no width. A sortable head with a sentence has its arrows in a small sort button after the
  dotted label ("Sort by <label>"). A head with no sentence uses the full label as the sort button.
  The title gets a mark (?). Status chips in the rows are not tab stops, because the column head explains them.

  Props: title, help (the key of the title, when not the one it finds), meta, label, columns (key, label, align, figure, mono, width, phoneWidth, sortable, sortValue, help), rows,
  rowKey, cell (snippet(col, row) for rich cells: CostBar, StateChip, Fig), selected (bindable row key), jump,
  onselect(row, via), onopen(row), rowClass(row) (e.g. "out": a muted row), empty (the sentence when there are no
  rows), sort (bindable), onsort (the page sorts; rows shown as given), maxHeight (the body scrolls, the head stays),
  page (show this many rows, then "Show n more"), noun (what a row is, for that line: "trade"), fixed (fixed layout:
  the widths hold, long text ends in an ellipsis), foot (snippet), attribution (the data credit in the foot; solana adds what was read from Solana, e.g. "Trades from Solana"),
  hideOnPhone (column keys left out under 1024 px).
  No cell clips without an ellipsis. On the phone a text cell wraps whole, and the row grows.
  Figures (figure: true) never wrap. Addresses (mono) stay on one line and end in an ellipsis.
-->
<script lang="ts" module>
  import type { SheetColumn } from '@platform/ui/components';
  import type { HelpKey } from '../copy/help';
  /** help: the sentence of the head, when not the one its label finds (a key in lib/copy/help.ts), or null for none. */
  export type TableColumn<T = Record<string, unknown>> = Omit<SheetColumn<T>, 'help'> & { phoneWidth?: string; help?: HelpKey | null;
    /** a long head may take two lines, so it is no wider than its column */
    wrap?: boolean };
</script>

<script lang="ts" generics="T extends Record<string, unknown>">
  import Credit from './Credit.svelte';
  import { setContext, untrack, type Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { nextSort, sortRows, type SortState, type SortValue } from '@platform/ui/table';
  import { num, plural } from '../format';
  import HelpMark from './HelpMark.svelte';
  import HelpTerm from './HelpTerm.svelte';
  import { helpKey } from '../copy/help';
  import { router } from '../router.svelte';

  let { title, help, meta, label, columns, rows, rowKey, cell, selected = $bindable(null), jump = false, onselect, onopen, rowClass, empty = 'Nothing here yet.',
    sort = $bindable(null), onsort, maxHeight, page, noun = 'row', fixed = false, foot, attribution = false, solana = '', hideOnPhone = [] }: {
    title?: string; help?: HelpKey; meta?: string; label?: string; columns: TableColumn<T>[]; rows: T[]; rowKey: (r: T) => string;
    cell?: Snippet<[TableColumn<T>, T]>; selected?: string | null; jump?: boolean; onselect?: (r: T, via: 'pointer' | 'key') => void; onopen?: (r: T) => void;
    rowClass?: (r: T) => string | undefined; empty?: string; sort?: SortState; onsort?: (s: SortState) => void; maxHeight?: string;
    page?: number; noun?: string; fixed?: boolean; foot?: Snippet; attribution?: boolean; solana?: string; hideOnPhone?: string[];
  } = $props();

  // StateChips in the cells of this table leave their help to the column head.
  setContext('tare-in-table', true);
  const phone = new MediaQuery('(width < 1024px)', false);
  const cols = $derived(phone.current && hideOnPhone.length ? columns.filter((c) => !hideOnPhone.includes(c.key)) : columns);
  const name = $derived(label ?? title ?? 'Table');

  // ---- order and paging ------------------------------------------------------------------------------------------
  const sorted = $derived.by(() => {
    if (!sort || onsort) return rows;
    const col = columns.find((c) => c.key === sort!.key);
    if (!col) return rows;
    return sortRows(rows, col.sortValue ?? ((r: T) => r[col.key] as SortValue), sort.dir);
  });
  /** The sentence of a head: its own key, or the key its label finds as a column on the page in view. */
  const headKey = (c: TableColumn<T>) => (c.help === null ? undefined : (c.help ?? helpKey(c.label, router.route.id, 'column')));
  function press(c: TableColumn<T>) { sort = nextSort(sort, c.key, c.figure); onsort?.(sort); }
  const ariaSort = (c: TableColumn<T>) => (!c.sortable ? undefined : sort?.key === c.key ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none');

  let limit = $state(untrack(() => page) ?? Infinity);
  const idx = $derived(selected == null ? -1 : sorted.findIndex((r) => rowKey(r) === selected));
  // A row picked after the shown page makes its page show.
  $effect(() => { if (page && idx >= limit) limit = Math.ceil((idx + 1) / page) * page; });
  const shown = $derived(page ? sorted.slice(0, limit) : sorted);
  const left = $derived(sorted.length - shown.length);

  // ---- the cursor -------------------------------------------------------------------------------------------------
  let box = $state<HTMLElement | null>(null);
  let wrap = $state<HTMLElement | null>(null);
  let band = $state<{ y: number; h: number } | null>(null);
  let glide = $state(false);
  let repeat = false;
  let ownKey = false;
  function place(scroll: boolean) {
    if (!box || !wrap) return;
    const tr = selected == null ? null : wrap.querySelector<HTMLElement>(`tbody tr[data-key="${CSS.escape(selected)}"]`);
    if (!tr) { band = null; return; }
    glide = untrack(() => band) !== null && !repeat && !(scroll && jump && !ownKey);
    band = { y: tr.offsetTop - wrap.scrollTop + wrap.offsetTop, h: tr.offsetHeight };
    if (!scroll) return;
    if (maxHeight) {
      if (tr.offsetTop < wrap.scrollTop + tr.offsetHeight) wrap.scrollTop = Math.max(0, tr.offsetTop - tr.offsetHeight);
      else if (tr.offsetTop + tr.offsetHeight > wrap.scrollTop + wrap.clientHeight) wrap.scrollTop = tr.offsetTop + tr.offsetHeight - wrap.clientHeight;
    } else {
      const r = tr.getBoundingClientRect();
      if (r.top < 0 || r.bottom > window.innerHeight) tr.scrollIntoView({ block: 'nearest' });
    }
  }
  // Follow the pick (from here or from the page), and the rows and widths that move under it.
  let seen: string | null | undefined = undefined;
  $effect(() => {
    void selected; void shown.length; void cols.length;
    const moved = seen !== undefined && seen !== selected;
    seen = selected;
    untrack(() => { place(moved && (ownKey || jump)); ownKey = false; });
  });
  $effect(() => {
    if (!box || !wrap) return;
    const ro = new ResizeObserver(() => place(false));
    ro.observe(box);
    const w = wrap, onScroll = () => place(false);
    w.addEventListener('scroll', onScroll, { passive: true });
    return () => { ro.disconnect(); w.removeEventListener('scroll', onScroll); };
  });

  function pick(r: T, via: 'pointer' | 'key') { ownKey = via === 'key'; selected = rowKey(r); onselect?.(r, via); }
  function key(e: KeyboardEvent) {
    if (!shown.length || (e.target as HTMLElement).closest('th, a, button, input, select, textarea')) return;
    const k = e.key;
    repeat = e.repeat;
    const i = idx;
    if (k === 'j' || k === 'J' || k === 'ArrowDown') { pick(sorted[Math.min(sorted.length - 1, i + 1)], 'key'); e.preventDefault(); }
    else if (k === 'k' || k === 'K' || k === 'ArrowUp') { pick(sorted[Math.max(0, i < 0 ? 0 : i - 1)], 'key'); e.preventDefault(); }
    else if (k === 'Enter' && i >= 0) { onopen?.(sorted[i]); e.preventDefault(); }
    else if (k === ' ' && i >= 0) { onselect?.(sorted[i], 'key'); e.preventDefault(); }
  }
  function click(r: T) { repeat = false; pick(r, 'pointer'); wrap?.focus({ preventScroll: true }); }
</script>

<section class="tbl card" aria-label={name}>
  {#if title || meta}
    <div class="head">{#if title}<h2 class="t">{title}<HelpMark label={title} kind="heading" key={help} /></h2>{/if}{#if meta}<p class="m">{meta}</p>{/if}</div>
  {/if}
  <div class="body" bind:this={box}>
    {#if band}<span class="band" class:glide style:transform="translateY({band.y}px)" style:height="{band.h}px" aria-hidden="true"></span>{/if}
    <!-- The scroll box takes J, K and the arrows. The table keeps its native table semantics. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <div class="tbl-wrap" class:scroll={!!maxHeight} style:max-height={maxHeight} data-sheet tabindex="0" role="region" aria-label={name}
      bind:this={wrap} onkeydown={key}>
      <table class:fixed>
        <thead><tr>
          {#each cols as c (c.key)}
            <th class:wrap={c.wrap} style:text-align={c.align ?? 'left'} style:--w={c.width} style:--pw={c.phoneWidth ?? c.width} aria-sort={ariaSort(c)}>
              {#if c.sortable && headKey(c)}
                <span class="hd" class:end={c.align === 'right'}><HelpTerm label={c.label} key={headKey(c)}>{c.label}</HelpTerm><button type="button" class="sort sort-only" aria-label="Sort by {c.label}" onclick={() => press(c)}>
                  <svg viewBox="0 0 16 16" aria-hidden="true" data-dir={sort?.key === c.key ? sort.dir : 'none'}><path class="arr-asc" d="M5 6.5 8 3.5l3 3" /><path class="arr-desc" d="M5 9.5l3 3 3-3" /></svg>
                </button></span>
              {:else if c.sortable}
                <button type="button" class="sort" class:end={c.align === 'right'} onclick={() => press(c)}>
                  <span>{c.label}</span>
                  <svg viewBox="0 0 16 16" aria-hidden="true" data-dir={sort?.key === c.key ? sort.dir : 'none'}><path class="arr-asc" d="M5 6.5 8 3.5l3 3" /><path class="arr-desc" d="M5 9.5l3 3 3-3" /></svg>
                </button>
              {:else if headKey(c)}<HelpTerm label={c.label} key={headKey(c)}>{c.label}</HelpTerm>{:else}{c.label}{/if}
            </th>
          {/each}
        </tr></thead>
        <tbody>
          {#if !rows.length}<tr class="none"><td colspan={cols.length}>{empty}</td></tr>{/if}
          {#each shown as r (rowKey(r))}
            {@const k = rowKey(r)}
            <tr data-key={k} class="{rowClass?.(r) ?? ''}" class:cursor={k === selected} aria-current={k === selected ? 'true' : undefined}
              onclick={() => click(r)} ondblclick={() => onopen?.(r)}>
              {#each cols as c (c.key)}
                <td class:mono={c.mono} class:num={c.figure} style:text-align={c.align ?? 'left'}><div class="cv">{#if cell}{@render cell(c, r)}{:else}{r[c.key] ?? ''}{/if}</div></td>
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>
  {#if page && left > 0}
    <div class="more"><button class="lnk" type="button" onclick={() => (limit += page!)}>Show {num(Math.min(page, left))} more of {plural(left, noun)}</button></div>
  {/if}
  {#if foot || attribution}
    <div class="foot">
      <span>{#if foot}{@render foot()}{/if}</span>
      {#if attribution}<span><Credit {solana} /></span>{/if}
    </div>
  {/if}
</section>

<style>
  .tbl { padding: 16px 0 0; overflow: hidden; }
  .head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; padding: 0 var(--space-card); margin-bottom: 12px; }
  .t { margin: 0; font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); }
  .m { margin: 0; font-size: var(--text-small); color: var(--fg-muted); }
  .body { position: relative; }
  .band { position: absolute; left: 0; right: 0; top: 0; background: var(--layer-cursor); box-shadow: inset 3px 0 0 var(--tare); pointer-events: none; z-index: 0; }
  .band.glide { transition: transform var(--motion-fast) var(--ease-in-place); }
  @media (prefers-reduced-motion: reduce) { .band.glide { transition: none; } }
  .tbl-wrap { position: relative; z-index: 1; overflow-x: auto; outline: none; container-type: inline-size; }
  .tbl-wrap:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; border-radius: var(--radius-xs); }
  .tbl-wrap.scroll { overflow-y: auto; }
  .tbl-wrap.scroll th { position: sticky; top: 0; z-index: 1; }
  table { width: 100%; border-collapse: collapse; }
  th.wrap { white-space: normal; height: auto; min-height: var(--row-head); padding-block: 6px; line-height: 16px; }
  table.fixed { table-layout: fixed; }
  th { width: var(--w); height: var(--row-head); padding: 0 var(--space-cell); background: var(--bg-sunk); color: var(--fg-muted); font: 500 var(--text-small)/1 var(--font-sans); border-block: 1px solid var(--border-subtle); white-space: nowrap; }
  td { height: var(--row-data); padding: 0 var(--space-cell); white-space: nowrap; font-variant-numeric: tabular-nums; }
  /* No cell clips without an ellipsis. The content of a cell is in .cv.
     When the layout holds the widths (fixed), text ends in an ellipsis. A figure never wraps or clips. */
  .cv { min-width: 0; }
  .fixed .cv { overflow: hidden; text-overflow: ellipsis; }
  .fixed td.num .cv { overflow: visible; }
  td.num { font-size: var(--text-body); line-height: var(--text-body-lh); }
  td.mono { font-family: var(--font-mono); font-size: var(--text-small); }
  th:first-child, td:first-child { padding-left: var(--space-card); }
  th:last-child, td:last-child { padding-right: var(--space-card); }
  tbody tr + tr td { border-top: 1px solid var(--border-subtle); }
  tbody tr { cursor: pointer; }
  tbody tr.none, tbody tr.none td { cursor: default; color: var(--fg-muted); }
  tbody tr.out { color: var(--fg-muted); }
  @media (hover: hover) { tbody tr:not(.cursor):not(.none):hover td { background: var(--bg-hover); } }
  .sort { display: inline-flex; align-items: center; gap: 4px; margin: 0 -4px; padding: 2px 4px; border: 0; border-radius: var(--radius-xs); background: none; color: inherit; font: inherit; cursor: pointer; }
  .sort.end { flex-direction: row-reverse; }
  /* A head with a sentence: the dotted label, then the arrows in their own small button. */
  .hd { display: inline-flex; align-items: center; gap: 2px; }
  .hd.end { flex-direction: row-reverse; }
  .sort-only { margin: 0; padding: 2px; }
  th[aria-sort='ascending'] .hd, th[aria-sort='descending'] .hd { color: var(--fg); }
  @media (hover: hover) { .sort:hover { color: var(--fg); background: var(--bg-hover); } }
  .sort:focus-visible { outline: 2px solid var(--ring); outline-offset: 0; }
  th[aria-sort='ascending'] .sort, th[aria-sort='descending'] .sort { color: var(--fg); }
  .sort svg { width: 12px; height: 12px; flex: none; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
  .sort svg path { opacity: 0.35; }
  .sort svg[data-dir='asc'] .arr-asc, .sort svg[data-dir='desc'] .arr-desc { opacity: 1; }
  .sort svg[data-dir='asc'] .arr-desc, .sort svg[data-dir='desc'] .arr-asc { opacity: 0; }
  .more { padding: 12px var(--space-card); border-top: 1px solid var(--border-subtle); font-size: var(--text-small); }
  .more .lnk { background: none; padding: 0; font: inherit; font-weight: 500; cursor: pointer; }
  .foot { display: flex; justify-content: space-between; align-items: center; gap: 16px; padding: 10px var(--space-card); font-size: var(--text-small); color: var(--fg-muted); border-top: 1px solid var(--border-subtle); }
  /* A narrow card on desk (beside the detail panel at 1280 px): the columns size from the card.
     Text cells and heads wrap, and the rows grow. The set widths give way. Figures stay on one line, as on the phone. */
  @container (width < 760px) {
    th { width: auto; white-space: normal; height: auto; line-height: var(--text-small-lh); padding: 6px 8px; }
    td { height: auto; padding: 8px; }
    td:not(.num) { white-space: normal; }
    td:not(.num) .cv { display: block; overflow: visible; overflow-wrap: anywhere; }
    td.mono .cv { display: block; white-space: nowrap; text-overflow: ellipsis; }
  }
  @media (width < 1024px) {
    .head { padding: 0 16px; }
    th { width: var(--pw); white-space: normal; line-height: var(--text-small-lh); padding-block: 6px; }
    /* On the phone no cell clips: a text cell wraps and the row grows to fit.
       Figures stay on one line. */
    td { padding-block: 8px; }
    td:not(.num) { white-space: normal; }
    td:not(.num) .cv { display: block; overflow: visible; overflow-wrap: anywhere; }
    td.mono .cv { display: block; white-space: nowrap; text-overflow: ellipsis; }
    th:first-child, td:first-child { padding-left: 16px; }
    th:last-child, td:last-child { padding-right: 16px; }
    .foot { padding: 10px 16px; flex-wrap: wrap; }
    .more { padding: 12px 16px; }
  }
</style>
