<!--
  The one set of numbers for the period, as the bridge from what was sold to the result. It is the same on all pages.
  Each page reads them from the API `figures` (core/internal/api/walletpnl.go, Figures).
  If the figure of a page counts less, the page passes it as `part` with its words.
  Then the line tells what the rest is, and how much.
-->
<script lang="ts">
  import type { Figures } from '../api';
  import type { BridgeKey } from '../types';
  import { MINUS, num, solD, THIN } from '../format';
  let { f, you = true, part = null, link = true }: {
    f: Figures; you?: boolean; link?: boolean;
    /** the figure of this page, a part of the result: its value and what it counts ("on buys sold in full") */
    part?: { sol: number; words: string; rest: string } | null;
  } = $props();
  const sgn = (v: number) => `${v > 0 ? '+' : v < 0 ? MINUS : ''}${num(Math.abs(v), solD(v))}${THIN}SOL`;
  const sol = (v: number) => `${num(v, 2)}${THIN}SOL`;
  const gap = $derived(part ? f.total_sol - part.sol : 0);
  /** hundredths as printed, "863.90", with a true minus below zero */
  const c2 = (c: number) => `${c < 0 ? MINUS : ''}${num(Math.abs(c) / 100, 2)}`;
  const totalCents = $derived((f.bridge ?? []).reduce((a, s) => a + s.cents, 0));
  const WORDS: Record<BridgeKey, string> = {
    sold: 'sold', unknown: 'sales of unknown cost', bought: 'paid for buys', fees: 'fees and tips',
    earlier: 'cost of earlier buys', away: 'cost of tokens sent away', unvalued: 'cost of held tokens with no price', held: 'still held, worth now',
  };
</script>

<div class="pf">
  {#if f.bridge?.length}
    <!-- the bridge in one line, as on Profit and loss: the printed parts add up to the printed result -->
    <p class="note pf-sum">
      <b class="fig">{c2(totalCents)}{THIN}SOL</b> = {#each f.bridge as s, i (s.key)}{#if i}{' '}{s.cents < 0 ? MINUS : '+'}{' '}{/if}{WORDS[s.key]}{' '}<b class="fig">{c2(Math.abs(s.cents))}</b>{#if s.key === 'held' && f.held_cost_sol != null}{' '}(cost <span class="fig">{sol(f.held_cost_sol)}</span>){/if}{/each}.
      {#if f.received_sold_sol > 0.005}{' '}Tare does not know what the tokens of the {c2(Math.round(f.received_sold_sol * 100))}{THIN}SOL line cost, so they are not in the result.{/if}
    </p>
  {:else}
    <p class="note pf-sum">
      Bought <b class="fig">{sol(f.bought_sol)}</b> · Sold <b class="fig">{sol(f.sold_sol)}</b> · Fees <b class="fig">{sol(f.fees_sol)}</b> · Total <b class="fig">{sgn(f.total_sol)}</b>.
    </p>
  {/if}
  <p class="note pf-sum">
    {#if part && Math.abs(gap) >= 0.0005}The number above, <span class="fig">{sgn(part.sol)}</span>, counts only {part.words}; the other <span class="fig">{sgn(gap)}</span> is {part.rest}.{' '}{/if}
    {#if link}<a class="lnk" href="#/money">See how it adds up on Profit and loss</a>{/if}
  </p>
</div>

<style>
  .pf { display: flex; flex-direction: column; gap: 4px; }
  .pf-sum { margin: 0; }
  .pf b { font-weight: 600; }
  .fig { font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
