<!--
  Table (HANDOFF section 4): a card with a title (16/22) and a meta line, then the platform's Sheet (sortable heads,
  J and K, Enter opens, a click picks) restyled to Tare: the head row on --bg-sunk, 36 px, 13 px muted; rows 44 px
  (52 on the phone) with 1 px rules; the picked row under --layer-cursor with a 3 px berry edge that glides 80 ms
  (jumps under reduced motion); a foot line, with "Data by CoinGecko API" when its figures come from CoinGecko.

  Props: title, meta, label, columns (SheetColumn[]: key, label, align, figure, mono, width, sortable, sortValue),
  rows, rowKey, cell (snippet(col, row) for rich cells: CostBar, StateChip, Fig), onselect(row) (click or Space),
  onopen(row) (double click or Enter), empty (the sentence when there are no rows), sort (bindable), onsort,
  maxHeight (the body scrolls, the head stays), foot (snippet), attribution (prints the CoinGecko line in the foot),
  hideOnPhone (column keys left out under 1024 px).
-->
<script lang="ts" generics="T extends Record<string, unknown>">
  import type { Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { CoinGeckoAttribution, Sheet, type SheetColumn } from '@platform/ui/components';
  import type { SortState } from '@platform/ui/table';

  let { title, meta, label, columns, rows, rowKey, cell, onselect, onopen, empty = 'Nothing here yet.', sort = $bindable(null), onsort, maxHeight, foot, attribution = false, hideOnPhone = [] }: {
    title?: string; meta?: string; label?: string; columns: SheetColumn<T>[]; rows: T[]; rowKey: (r: T) => string;
    cell?: Snippet<[SheetColumn<T>, T]>; onselect?: (r: T) => void; onopen?: (r: T) => void; empty?: string;
    sort?: SortState; onsort?: (s: SortState) => void; maxHeight?: string; foot?: Snippet; attribution?: boolean; hideOnPhone?: string[];
  } = $props();

  const phone = new MediaQuery('(width < 1024px)', false);
  const cols = $derived(phone.current && hideOnPhone.length ? columns.filter((c) => !hideOnPhone.includes(c.key)) : columns);

  // The cursor band: follows the Sheet's picked row (tr.cursor) and glides to it.
  let box = $state<HTMLElement | null>(null);
  let band = $state<{ y: number; h: number } | null>(null);
  let glide = $state(false);
  $effect(() => {
    if (!box) return;
    const place = () => {
      const tr = box!.querySelector<HTMLElement>('tbody tr.cursor');
      const wrap = box!.querySelector<HTMLElement>('[data-sheet]');
      if (!tr || !wrap) { band = null; return; }
      const y = tr.offsetTop - wrap.scrollTop + wrap.offsetTop;
      glide = band !== null;
      band = { y, h: tr.offsetHeight };
    };
    const mo = new MutationObserver(place);
    mo.observe(box, { subtree: true, attributes: true, attributeFilter: ['class'], childList: true });
    const wrap = box.querySelector<HTMLElement>('[data-sheet]');
    wrap?.addEventListener('scroll', place, { passive: true });
    return () => { mo.disconnect(); wrap?.removeEventListener('scroll', place); };
  });
</script>

<section class="tbl card" aria-label={label ?? title ?? 'Table'}>
  {#if title || meta}
    <div class="head">{#if title}<h2 class="t">{title}</h2>{/if}{#if meta}<p class="m">{meta}</p>{/if}</div>
  {/if}
  <div class="body" bind:this={box}>
    {#if band}<span class="band" class:glide style:transform="translateY({band.y}px)" style:height="{band.h}px" aria-hidden="true"></span>{/if}
    <Sheet columns={cols} {rows} {rowKey} {cell} onpeek={onselect} {onopen} {empty} label={label ?? title ?? 'Table'} bind:sort {onsort} {maxHeight} />
  </div>
  {#if foot || attribution}
    <div class="foot">
      <span>{#if foot}{@render foot()}{/if}</span>
      {#if attribution}<CoinGeckoAttribution variant="compact" />{/if}
    </div>
  {/if}
</section>

<style>
  .tbl { padding: 16px 0 0; overflow: hidden; }
  .head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; padding: 0 var(--space-card); margin-bottom: 12px; }
  .t { margin: 0; font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); }
  .m { margin: 0; font-size: var(--text-small); color: var(--fg-muted); }
  .body { position: relative; --row-action: var(--row-data); }
  .band { position: absolute; left: 0; right: 0; top: 0; background: var(--layer-cursor); box-shadow: inset 3px 0 0 var(--tare); pointer-events: none; z-index: 0; }
  .band.glide { transition: transform var(--motion-fast) var(--ease-in-place); }
  @media (prefers-reduced-motion: reduce) { .band.glide { transition: none; } }
  .body :global([data-sheet]) { position: relative; z-index: 1; }
  .body :global([data-sheet] th) { height: var(--row-head); padding: 0 var(--space-cell); background: var(--bg-sunk); color: var(--fg-muted); font: 500 var(--text-small)/1 var(--font-sans); border-block: 1px solid var(--border-subtle); }
  .body :global([data-sheet] th:first-child), .body :global([data-sheet] td:first-child) { padding-left: var(--space-card); }
  .body :global([data-sheet] th:last-child), .body :global([data-sheet] td:last-child) { padding-right: var(--space-card); }
  .body :global([data-sheet] td) { height: var(--row-data); padding: 0 var(--space-cell); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .body :global([data-sheet] td.mono) { font-family: var(--font-mono); font-size: var(--text-small); }
  .body :global([data-sheet] tbody tr + tr td) { border-top: 1px solid var(--border-subtle); }
  .body :global([data-sheet] tbody tr) { cursor: default; }
  .body :global([data-sheet] tbody tr.cursor td) { background: none; }
  @media (hover: hover) { .body :global([data-sheet] tbody tr:hover td) { background: var(--bg-hover); } .body :global([data-sheet] tbody tr.cursor:hover td) { background: none; } }
  .foot { display: flex; justify-content: space-between; align-items: center; gap: 16px; padding: 10px var(--space-card); font-size: var(--text-small); color: var(--fg-muted); border-top: 1px solid var(--border-subtle); }
  @media (width < 1024px) {
    .head { padding: 0 16px; }
    .body :global([data-sheet] th:first-child), .body :global([data-sheet] td:first-child) { padding-left: 16px; }
    .body :global([data-sheet] th:last-child), .body :global([data-sheet] td:last-child) { padding-right: 16px; }
    .foot { padding: 10px 16px; flex-wrap: wrap; }
  }
</style>
