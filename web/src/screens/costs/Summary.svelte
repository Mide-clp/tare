<!--
  The detail panel when no trade is picked: where the period's cost went (the parts, the total, what was traded), one
  tip from the largest part, how sure the numbers are (behind a disclosure), and Download and Share.
  Reads costs.totals, grades, left_out_by_reason and priced_back_to.
-->
<script lang="ts">
  import { partsAt, partWords, solD, THIN } from '../../lib/format';
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Tip from '../../lib/components/Tip.svelte';
  import Fig from '../../lib/components/Fig.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { num, sol } from '../../lib/format';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { PART_HELP, PART_ORDER, PART_WORDS, SURE, dFor, dayMon, leftOutWords, type Costs } from './data';

  let { costs, csv }: { costs: Costs; csv: string } = $props();
  const t = $derived(costs.totals);
  const vals = $derived({ impact: t.impact_sol, timing: t.timing_sol, joined: t.impact_timing_joined_sol, fees: t.fees_sol });
  // The term list's order; a price move in the trades' favour is said in words, not as a bare negative row.
  const parts = $derived(PART_ORDER.map((k) => [k, vals[k]] as const).filter(([k, v]) => (k !== 'joined' || v !== 0) && !(k === 'timing' && v < 0)));
  const yourWay = $derived(t.timing_sol < 0 ? -t.timing_sol : 0);
  // The card's rule: the total's decimals, the parts at the same (CostCard prints them the same way).
  const d = $derived(solD(t.cost_sol));
  /** Parts at the total's decimals, rounded to add up to it as printed when they do; a trace reads "under 0.01". */
  const partsWords = (vs: number[], total: number, d: number) =>
    Math.abs(vs.reduce((a, v) => a + v, 0) - total) < 10 ** -d ? partsAt(vs, total, d).parts : vs.map((v) => partWords(v, d));
  const pw = $derived(partsWords(parts.map(([, v]) => v), t.cost_sol, d));
  const biggest = $derived([...parts].sort((a, b) => b[1] - a[1])[0]?.[0]);
  // "Most of it" only when that part is over half the cost; otherwise it is the largest part.
  const lead = $derived(t.cost_sol > 0 && (parts.find(([k]) => k === biggest)?.[1] ?? 0) / t.cost_sol > 0.5 ? 'Most of it' : 'The largest part');
  const tip = $derived(
    biggest === 'impact' ? `${lead} came from trade size. Smaller trades, or bigger pools, would have cost less.`
    : biggest === 'timing' ? `${lead} came from the price moving before your trades landed. A tighter slippage limit or a faster send would have cost less.`
    : biggest === 'fees' ? `${lead} was network fees and tips. A lower priority fee or tip would have cost less.`
    : null);
</script>

<div class="rise">
  <header class="slip-head">
    <h2 class="slip-t">Where the {sol(t.cost_sol, d)} went<HelpMark label="Where the costs went" key="Where the costs went" /></h2>
  </header>
  <dl class="rows">
    {#each parts as [k], i (k)}
      <div class="rows-r"><dt><span class="sw sw-{k}"></span>{PART_WORDS[k]}<HelpMark label={PART_WORDS[k]} kind="figure" key={PART_HELP[k]} /></dt><dd><span class="fig"><span class="fig-v">{pw[i]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
    {/each}
    {#if yourWay > 0}<p class="note">The price moved {sol(yourWay, d)} your way before some trades landed, so the cost is that much lower.</p>{/if}
    <div class="rows-r is-total"><dt>Total cost<HelpMark label="Total cost" kind="figure" /></dt><dd class="is-tare"><Fig value={t.cost_sol} {d} unit="SOL" /></dd></div>
  </dl>
  <div class="gtn">
    <div class="gtn-r"><span class="gtn-l">You traded<HelpMark label="You traded" kind="figure" /></span><Fig value={t.priced_volume_sol} d={solD(t.priced_volume_sol)} unit="SOL" /></div>
    <div class="gtn-r gtn-t"><span class="gtn-l">Lost to costs<HelpMark label="Lost to costs" kind="figure" /></span><Fig value={t.cost_sol} {d} unit="SOL" /></div>
    <div class="gtn-r gtn-n"><span class="gtn-l">Trades priced<HelpMark label="Trades priced" kind="figure" /></span><span class="fig">{num(t.priced)} of {num(t.swaps)}</span></div>
  </div>
  {#if tip}<div class="tipw"><Tip>{tip}</Tip></div>{/if}
  <p class="note">Pick a dot or a row to see one trade.</p>
  <Disclosure summary="How sure are these numbers?">
    <p class="note">{num(t.priced)} of {num(t.swaps)} trades were compared with other people's trades in the same pool at the same moment.{#if costs.priced_back_to}{" "}Prices go back to {dayMon(costs.priced_back_to)}.{/if}</p>
    <dl class="rows">
      {#each ['A', 'B', 'C'] as const as g (g)}
        <div class="rows-r"><dt><span title={SURE[g].why}><StateChip tone={SURE[g].tone} icon={SURE[g].icon}>{SURE[g].word}</StateChip></span></dt><dd>{num(costs.grades[g])}</dd></div>
      {/each}
      <div class="rows-r"><dt>Could not be priced<HelpMark label="Could not be priced" kind="figure" key="Left out, no fair price" /></dt><dd>{num(t.left_out)}</dd></div>
      {#if t.pending}<div class="rows-r"><dt>Waiting for prices<HelpMark label="Waiting for prices" kind="figure" /></dt><dd>{num(t.pending)}</dd></div>{/if}
    </dl>
    {#each costs.left_out_by_reason as r (r.reason)}
      <p class="note">{leftOutWords(r)}</p>
    {/each}
    <p><a class="lnk" href="#/guide">How Tare checks a price</a></p>
    <CoinGeckoAttribution variant="compact" />
  </Disclosure>
  <div class="btn-row">
    <Button glyph="arrow-down" href={csv}>Download as CSV</Button>
    {#if session.signedIn}
      <Button href="#/account?tab=shares">Share</Button>
    {:else}
      <Button onclick={() => (shell.signIn = true)}>Sign in to share</Button>
    {/if}
  </div>
</div>

<style>
  .tipw { margin: 16px 0 12px; }
  .btn-row { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
  p { margin: 0; }
  .note { margin: 0 0 4px; }
</style>
