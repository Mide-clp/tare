<!--
  The period's one set of numbers (bought, sold, fees, result), the same on Overview, Profit and loss, What it cost and
  Review: every page reads them from the API's `figures` (core/internal/api/walletpnl.go, Figures). A page whose own
  figure counts less passes it as `part` with its words, and the line says what the rest is and how much.
-->
<script lang="ts">
  import type { Figures } from '../api';
  import { MINUS, num, solD, THIN } from '../format';
  let { f, you = true, part = null }: {
    f: Figures; you?: boolean;
    /** this page's own figure, a part of the result: its value and what it counts ("on buys sold in full") */
    part?: { sol: number; words: string; rest: string } | null;
  } = $props();
  const sgn = (v: number) => `${v > 0 ? '+' : v < 0 ? MINUS : ''}${num(Math.abs(v), solD(v))}${THIN}SOL`;
  const sol = (v: number) => `${num(v, 2)}${THIN}SOL`;
  const gap = $derived(part ? f.total_sol - part.sol : 0);
</script>

<p class="note pf">
  In all: {you ? 'you' : 'it'} bought <b class="fig">{sol(f.bought_sol)}</b>, sold <b class="fig">{sol(f.sold_sol)}</b> and paid <b class="fig">{num(f.fees_sol, solD(f.fees_sol))}{THIN}SOL</b> in fees over {f.trades === 1 ? '1 trade' : `${num(f.trades)} trades`}. The result is <b class="fig">{sgn(f.total_sol)}</b>: <span class="fig">{sgn(f.realised_sol)}</span> on sales, <span class="fig">{sgn(f.unrealised_sol)}</span> on what is still held.
  {#if part && Math.abs(gap) >= 0.0005}{' '}The figure above, <span class="fig">{sgn(part.sol)}</span>, counts only {part.words}; the other <span class="fig">{sgn(gap)}</span> is {part.rest}.{/if}
  <a class="lnk" href="#/money">See Profit and loss</a>
</p>

<style>
  .pf b { font-weight: 600; }
  .fig { font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
