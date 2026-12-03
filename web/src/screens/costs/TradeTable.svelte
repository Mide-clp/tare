<!--
  Your trades: What it cost's local copy of the shared Table's look (lib/components/Table.svelte) with the picked row
  controlled from outside. The shared Table keeps its cursor inside the platform Sheet, so a dot picked on the chart,
  J and K at page level, or ?swap= in the address cannot move it, and J and K in the Sheet move the cursor without
  telling the page. Ask for a bindable `selected` key on Table (and Sheet), and for J and K to call onselect; then this
  file can go.
  Look: card, title 16/22 and a meta line, head row on --bg-sunk 36 px 13 px muted, rows 44 px (52 phone) with 1 px
  rules, the picked row under --layer-cursor with a 3 px berry edge that glides 80 ms (jumps under reduced motion or on
  key repeat), a foot line with "Data by CoinGecko API". Left-out trades are muted and say "Not counted".
  Shows 100 rows, then "Show more".
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { CoinGeckoAttribution } from '@platform/ui/components';
  import CostBar from '../../lib/components/CostBar.svelte';
  import { num, pct, plural } from '../../lib/format';
  import { exchangeOf, sideWord, symbolOf, when, type Swap } from './data';

  let { rows, selected = null, jump = false, title = 'Your trades', meta, empty, pendingSigs = null, onpick, onopen }: {
    rows: Swap[]; selected?: string | null; jump?: boolean; title?: string; meta: string; empty: string;
    pendingSigs?: Set<string> | null; onpick: (s: Swap) => void; onopen: (s: Swap) => void;
  } = $props();

  const PAGE = 100;
  let limit = $state(PAGE);
  const idx = $derived(selected ? rows.findIndex((r) => r.signature === selected) : -1);
  $effect(() => { if (idx >= limit) limit = Math.ceil((idx + 1) / PAGE) * PAGE; });
  const shown = $derived(rows.slice(0, limit));
  // The bars share one scale so they compare: the 95th percentile of costs, so one outlier does not flatten the rest.
  const maxBps = $derived.by(() => {
    const v = rows.map((r) => Math.max(0, r.impact_bps ?? 0) + Math.max(0, r.timing_bps ?? 0) + Math.max(0, r.fees_bps ?? 0)).filter((x) => x > 0).sort((a, b) => a - b);
    return v.length ? v[Math.min(v.length - 1, Math.floor(v.length * 0.95))] : 100;
  });

  let body = $state<HTMLElement | null>(null);
  let band = $state<{ y: number; h: number } | null>(null);
  let glide = $state(false);
  $effect(() => {
    void selected; void shown.length;
    if (!body) return;
    const tr = selected ? body.querySelector<HTMLElement>(`tr[data-key="${CSS.escape(selected)}"]`) : null;
    if (!tr) { band = null; return; }
    glide = untrack(() => band) !== null && !jump;
    band = { y: tr.offsetTop, h: tr.offsetHeight };
    const r = tr.getBoundingClientRect();
    if (jump && (r.top < 0 || r.bottom > window.innerHeight)) tr.scrollIntoView({ block: 'nearest' });
  });
</script>

<section class="tbl card" aria-label={title}>
  <div class="head"><h2 class="t">{title}</h2><p class="m">{meta}</p></div>
  <div class="body" bind:this={body}>
    {#if band}<span class="band" class:glide style:transform="translateY({band.y}px)" style:height="{band.h}px" aria-hidden="true"></span>{/if}
    <table>
      <thead>
        <tr>
          <th class="c-when">When</th><th class="c-trade">Trade</th><th class="r c-size no-hand">Size</th><th class="c-ex no-hand">Exchange</th>
          <th class="c-bar no-hand">Where the cost went</th><th class="r c-cost">Cost</th><th class="r c-pct">% of trade</th>
        </tr>
      </thead>
      <tbody>
        {#if !rows.length}<tr class="none"><td colspan="7">{empty}</td></tr>{/if}
        {#each shown as r (r.id)}
          {@const out = r.status !== 'priced' || r.cost_bps == null}
          {@const wait = pendingSigs?.has(r.signature) || r.status === 'pending'}
          <tr data-key={r.signature} class:out class:cursor={r.signature === selected} aria-selected={r.signature === selected}
            onclick={() => onpick(r)} ondblclick={() => onopen(r)}>
            <td class="c-when">{when(r.at)}</td>
            <td class="c-trade"><button class="pick" type="button" tabindex={r.signature === selected || (!selected && r === shown[0]) ? 0 : -1}
              onclick={(e) => { e.stopPropagation(); onpick(r); }} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); onopen(r); } }}>{sideWord(r)} {symbolOf(r)}</button></td>
            <td class="r c-size no-hand">{r.size_sol == null ? '' : `${num(r.size_sol, 2)} SOL`}</td>
            <td class="c-ex no-hand"><span class="ex" title={exchangeOf(r)}>{exchangeOf(r)}</span></td>
            <td class="c-bar no-hand">
              {#if wait}<span class="muted">Being checked</span>
              {:else if out}<span class="muted">Not counted</span>
              {:else}<CostBar impact={r.impact_bps} timing={r.timing_bps} fees={r.fees_bps} joined={r.impact_timing_joined} max={maxBps} width="100%" />{/if}
            </td>
            <td class="r c-cost">{#if wait}<span class="ring" role="img" aria-label="Being checked"></span>{:else if !out}<span class="is-tare">{num(r.cost_sol, 3)} SOL</span>{/if}</td>
            <td class="r c-pct">{#if !out && !wait}{pct(r.cost_bps)}{/if}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if rows.length > limit}
    <div class="more"><button class="lnk" type="button" onclick={() => (limit += PAGE)}>Show {num(Math.min(PAGE, rows.length - limit))} more of {plural(rows.length - limit, 'trade')}</button></div>
  {/if}
  {#if rows.length}
    <div class="foot"><span>Click a row to see that trade.</span><CoinGeckoAttribution variant="compact" /></div>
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
  table { width: 100%; border-collapse: collapse; table-layout: fixed; position: relative; z-index: 1; }
  th { height: var(--row-head); padding: 0 var(--space-cell); background: var(--bg-sunk); color: var(--fg-muted); font: 500 var(--text-small)/1 var(--font-sans); border-block: 1px solid var(--border-subtle); text-align: left; white-space: nowrap; }
  td { height: var(--row-data); padding: 0 var(--space-cell); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-variant-numeric: tabular-nums; }
  th:first-child, td:first-child { padding-left: var(--space-card); }
  th:last-child, td:last-child { padding-right: var(--space-card); }
  .r { text-align: right; }
  tbody tr + tr td { border-top: 1px solid var(--border-subtle); }
  tbody tr { cursor: pointer; }
  @media (hover: hover) { tbody tr:not(.cursor):not(.none):hover td { background: var(--bg-hover); } }
  tr.out { color: var(--fg-muted); }
  tr.none td { color: var(--fg-muted); cursor: default; }
  .c-when { width: 104px; } .c-trade { width: 18%; } .c-size { width: 92px; } .c-ex { width: auto; } .c-bar { width: 100px; } .c-cost { width: 88px; } .c-pct { width: 86px; }
  .ex { display: block; overflow: hidden; text-overflow: ellipsis; }
  .pick { all: unset; cursor: pointer; border-radius: var(--radius-xs); }
  .pick:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .more { padding: 12px var(--space-card); border-top: 1px solid var(--border-subtle); font-size: var(--text-small); }
  .foot { display: flex; justify-content: space-between; align-items: center; gap: 16px; padding: 10px var(--space-card); font-size: var(--text-small); color: var(--fg-muted); border-top: 1px solid var(--border-subtle); }
  @media (width < 1024px) {
    .head { padding: 0 16px; }
    th:first-child, td:first-child { padding-left: 16px; }
    th:last-child, td:last-child { padding-right: 16px; }
    .c-when { width: 104px; font-size: var(--text-small); } .c-trade { width: auto; } .c-cost { width: 84px; } .c-pct { width: 80px; }
    th.c-when { font-size: var(--text-small); }
    th, td { padding: 0 8px; }
    .foot { padding: 10px 16px; flex-wrap: wrap; }
    .more { padding: 12px 16px; }
  }
</style>
