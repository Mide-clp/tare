<!--
  The one set of numbers for the period (bought, sold, fees, result). It is the same on all pages.
  Each page reads them from the API `figures` (core/internal/api/walletpnl.go, Figures).
  If the figure of a page counts less, the page passes it as `part` with its words.
  Then the line tells what the rest is, and how much.
-->
<script lang="ts">
  import type { Figures } from '../api';
  import { MINUS, num, solD, THIN } from '../format';
  let { f, you = true, part = null, link = true }: {
    f: Figures; you?: boolean; link?: boolean;
    /** the figure of this page, a part of the result: its value and what it counts ("on buys sold in full") */
    part?: { sol: number; words: string; rest: string } | null;
  } = $props();
  const sgn = (v: number) => `${v > 0 ? '+' : v < 0 ? MINUS : ''}${num(Math.abs(v), solD(v))}${THIN}SOL`;
  const sol = (v: number) => `${num(v, 2)}${THIN}SOL`;
  /** a figure of the sum, to 2 places, signed only when below zero */
  const d2 = (v: number) => `${v <= -0.005 ? MINUS : ''}${num(Math.abs(v), 2)}`;
  const gap = $derived(part ? f.total_sol - part.sol : 0);
</script>

<div class="pf">
  <p class="note pf-sum">
    Bought <b class="fig">{sol(f.bought_sol)}</b> · Sold <b class="fig">{sol(f.sold_sol)}</b>{#if f.received_sold_sol > 0.005}{' '}(+<span class="fig">{sol(f.received_sold_sol)}</span> whose cost Tare does not know, kept apart){/if} · Fees <b class="fig">{sol(f.fees_sol)}</b>{#if f.held_cost_sol != null}{' '}· Still held: cost <b class="fig">{sol(f.held_cost_sol)}</b>, worth <b class="fig">{sol(f.held_value_sol ?? 0)}</b> now{#if f.fallback_n}{' '}({f.fallback_n} of them valued at what {f.fallback_n === 1 ? 'it' : 'they'} could be sold for: <span class="fig">{sol(f.fallback_sol ?? 0)}</span>){/if}{/if}
  </p>
  <p class="note pf-sum">
    {#if f.held_cost_sol != null}Total = <span class="fig">{d2(f.realised_sol)}</span> + (<span class="fig">{d2(f.held_value_sol ?? 0)}</span> {MINUS} <span class="fig">{d2(f.held_cost_sol)}</span>) = <b class="fig">{d2(f.total_sol)}{THIN}SOL</b>.{:else}Total: <span class="fig">{sgn(f.realised_sol)}</span> on sales and <span class="fig">{sgn(f.unrealised_sol)}</span> on what is still held = <b class="fig">{sgn(f.total_sol)}</b>.{/if}
    {#if part && Math.abs(gap) >= 0.0005}{' '}The figure above, <span class="fig">{sgn(part.sol)}</span>, counts only {part.words}; the other <span class="fig">{sgn(gap)}</span> is {part.rest}.{/if}
    {#if link}<a class="lnk" href="#/money">See Profit and loss</a>{/if}
  </p>
</div>

<style>
  .pf { display: flex; flex-direction: column; gap: 4px; }
  .pf-sum { margin: 0; }
  .pf b { font-weight: 600; }
  .fig { font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
