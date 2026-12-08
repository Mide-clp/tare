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
  const gap = $derived(part ? f.total_sol - part.sol : 0);
</script>

<div class="pf">
  <p class="note pf-sum">
    Bought <b class="fig">{sol(f.bought_sol)}</b> · Sold <b class="fig">{sol(f.sold_sol)}</b>{#if f.received_sold_sol > 0.005}{' '}(+<span class="fig">{sol(f.received_sold_sol)}</span> whose cost Tare does not know, kept apart){/if} · Fees <b class="fig">{sol(f.fees_sol)}</b>{#if f.held_cost_sol != null} · Still held: cost <b class="fig">{sol(f.held_cost_sol)}</b>, worth <b class="fig">{sol(f.held_value_sol ?? 0)}</b> now{/if}
  </p>
  <p class="note pf-sum">
    Result: <span class="fig">{sgn(f.realised_sol)}</span> on sales {f.unrealised_sol < 0 ? MINUS : '+'} <span class="fig">{num(Math.abs(f.unrealised_sol), solD(f.unrealised_sol))}{THIN}SOL</span> on what is still held = <b class="fig">{sgn(f.total_sol)}</b>.
    {#if f.fallback_n}{' '}{f.fallback_n} held {f.fallback_n === 1 ? 'token has' : 'tokens have'} no reliable price; {f.fallback_n === 1 ? 'it is' : 'they are'} counted at <span class="fig">{sol(f.fallback_sol ?? 0)}</span>.{/if}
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
