<!--
  The cut table (PLAN-v3 T2; HANDOFF 4 Dec, redraw item 2, UI.cutTable): one component for every cut. A switch
  picks the cut (How long it was held, Size, Time of day); each row is one bucket of the closed trades with its
  count, result after costs (sign, glyph, SOL; never coloured), win rate, cost share and a small bar from zero.
  A row under `min` trades prints its count and result and says "too few to judge" in place of the rates, so
  nothing is read into it. Props: cuts (from GET /api/wallets/{id}/trips), min, who ("you" or "this wallet").
-->
<script lang="ts">
  import { num, pct, plural } from '../../lib/format';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import Result from './Result.svelte';
  import type { Cut } from './data';

  let { cuts, min = 10, foot = '' }: { cuts: Cut[]; min?: number; foot?: string } = $props();

  let key = $state('hold');
  const cut = $derived(cuts.find((c) => c.key === key) ?? cuts[0]);
  const span = $derived(Math.max(1e-9, ...(cut?.cells ?? []).map((c) => Math.abs(c.result_sol))));
  const anyNeg = $derived((cut?.cells ?? []).some((c) => c.result_sol < 0));
  const anyPos = $derived((cut?.cells ?? []).some((c) => c.result_sol > 0));
  const NAMES: Record<string, string> = { hold: 'How long it was held', size: 'Size', hour: 'Time of day' };
  /** the bar from zero: left of the zero line for a loss, right for a gain, on one scale per cut */
  const bar = (v: number) => {
    const w = (Math.abs(v) / span) * (anyNeg && anyPos ? 50 : 100);
    const zero = anyNeg && anyPos ? 50 : anyNeg ? 100 : 0;
    return v < 0 ? `left:${zero - w}%;width:${w}%` : `left:${zero}%;width:${w}%`;
  };
</script>

{#if cut}
  <section class="card cuts" aria-label="Your trades, cut different ways">
    <header class="cuts-h">
      <h2 class="cuts-t">Your trades, cut different ways<HelpMark label="Your trades, cut different ways" kind="figure" /></h2>
      <div class="seg" role="group" aria-label="Cut by">
        {#each cuts as c (c.key)}
          <button type="button" aria-pressed={c.key === cut.key} onclick={() => (key = c.key)}>{NAMES[c.key] ?? c.label}</button>
        {/each}
      </div>
    </header>
    <table class="ct">
      <thead>
        <tr>
          <th scope="col">{NAMES[cut.key] ?? cut.label}</th>
          <th scope="col" class="r">Trades</th>
          <th scope="col" class="r">Result after costs</th>
          <th scope="col" class="bar-h" aria-hidden="true"></th>
          <th scope="col" class="r ph">Made money</th>
          <th scope="col" class="r ph">Costs, of SOL put in</th>
        </tr>
      </thead>
      <tbody>
        {#each cut.cells as c (c.key)}
          <tr class:few={c.too_few}>
            <th scope="row">{c.label}</th>
            <td class="r fig">{num(c.trades)}</td>
            <td class="r">{#if c.trades}<Result value={c.result_sol} />{:else}<span class="muted">none</span>{/if}</td>
            <td class="bar-c" aria-hidden="true">{#if c.trades}<span class="zero" style:left={anyNeg && anyPos ? '50%' : anyNeg ? '100%' : '0'}></span><span class="b" class:neg={c.result_sol < 0} style={bar(c.result_sol)}></span>{/if}</td>
            {#if c.too_few}
              <td class="r ph muted" colspan="2">{c.trades ? 'too few to judge' : ''}</td>
            {:else}
              <td class="r ph fig">{pct((c.wins / c.trades) * 10000, 0)}</td>
              <td class="r ph fig">{c.cost_share == null ? 'not known' : pct(c.cost_share * 10000)}</td>
            {/if}
          </tr>
        {/each}
      </tbody>
    </table>
    <p class="note">Each row counts the trades bought and sold in full. A row with fewer than {plural(min, 'trade')} says too few to judge.{foot ? ` ${foot}` : ''}</p>
  </section>
{/if}

<style>
  .cuts { padding: 20px 24px; margin-top: 16px; }
  .cuts-h { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin-bottom: 12px; }
  .cuts-t { margin: 0; font: 600 var(--text-title, 18px)/1.3 var(--font-sans); }
  .ct { width: 100%; border-collapse: collapse; font-size: var(--text-small); }
  .ct th, .ct td { padding: 8px 6px; border-bottom: 1px solid var(--border-subtle); text-align: left; font-weight: 400; vertical-align: middle; }
  .ct thead th { color: var(--fg-muted); font-weight: 500; }
  .ct tbody th { font-weight: 500; }
  .r { text-align: right !important; white-space: nowrap; }
  .fig { font-variant-numeric: tabular-nums; }
  .muted { color: var(--fg-muted); }
  .few th, .few td { color: var(--fg-muted); }
  .bar-h { width: 22%; }
  .bar-c { position: relative; width: 22%; min-width: 80px; }
  .bar-c .b { position: absolute; top: 50%; height: 8px; margin-top: -4px; background: var(--fg); border-radius: 1px; }
  .bar-c .b.neg { background: var(--fg-muted); }
  .few .bar-c .b { opacity: 0.35; }
  .bar-c .zero { position: absolute; top: 4px; bottom: 4px; width: 1px; background: var(--border-strong); }
  .note { margin: 12px 0 0; font-size: var(--text-small); color: var(--fg-muted); }
  @media (width < 640px) { .ph { display: none; } .bar-c { min-width: 48px; } .cuts { padding: 16px; } }
</style>
