<!--
  The detail panel when no trade is picked: where the period's cost went (the parts, the total, what was traded), one
  tip from the largest part, how sure the numbers are (behind a disclosure), and Download and Share.
  Reads costs.totals, grades, left_out_by_reason and priced_back_to.
-->
<script lang="ts">
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Tip from '../../lib/components/Tip.svelte';
  import Fig from '../../lib/components/Fig.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { num, sol } from '../../lib/format';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { PART_WORDS, SURE, dFor, dayMon, type Costs } from './data';

  let { costs, csv }: { costs: Costs; csv: string } = $props();
  const t = $derived(costs.totals);
  const parts = $derived(([
    ['impact', t.impact_sol], ['joined', t.impact_timing_joined_sol], ['timing', t.timing_sol], ['fees', t.fees_sol],
  ] as const).filter(([k, v]) => k !== 'joined' || v !== 0));
  const biggest = $derived([...parts].sort((a, b) => b[1] - a[1])[0]?.[0]);
  const tip = $derived(
    biggest === 'impact' ? 'Most of it came from size. Splitting your bigger trades into smaller ones would have cost less.'
    : biggest === 'timing' ? 'Most of it came from the price moving while your trades waited. A tighter slippage limit or a faster send would have cost less.'
    : biggest === 'fees' ? 'Most of it was fees and tips. A lower priority fee or tip would have cost less.'
    : null);
</script>

<div class="rise">
  <header class="slip-head">
    <h2 class="slip-t">Where the {sol(t.cost_sol)} went<HelpMark label="Where the costs went" key="Where the costs went" /></h2>
  </header>
  <dl class="rows">
    {#each parts as [k, v] (k)}
      <div class="rows-r"><dt><span class="sw sw-{k}"></span>{PART_WORDS[k]}<HelpMark label={PART_WORDS[k]} kind="figure" /></dt><dd><Fig value={v} d={dFor(v)} unit="SOL" /></dd></div>
    {/each}
    <div class="rows-r is-total"><dt>Total cost<HelpMark label="Total cost" kind="figure" /></dt><dd class="is-tare"><Fig value={t.cost_sol} d={2} unit="SOL" /></dd></div>
  </dl>
  <div class="gtn">
    <div class="gtn-r"><span class="gtn-l">You traded<HelpMark label="You traded" kind="figure" /></span><Fig value={t.volume_sol} d={2} unit="SOL" /></div>
    <div class="gtn-r gtn-t"><span class="gtn-l">Lost to costs<HelpMark label="Lost to costs" kind="figure" /></span><Fig value={t.cost_sol} d={2} unit="SOL" /></div>
    <div class="gtn-r gtn-n"><span class="gtn-l">Trades priced<HelpMark label="Trades priced" kind="figure" /></span><span class="fig">{num(t.priced)} of {num(t.swaps)}</span></div>
  </div>
  {#if tip}<div class="tipw"><Tip>{tip}</Tip></div>{/if}
  <p class="note">Pick a dot or a row to see one trade.</p>
  <Disclosure summary="How sure are these numbers?">
    <p class="note">{num(t.priced)} of {num(t.swaps)} trades were checked against other people's trades in the same pool at the same moment.{#if costs.priced_back_to} Prices go back to {dayMon(costs.priced_back_to)}.{/if}</p>
    <dl class="rows">
      {#each ['A', 'B', 'C'] as const as g (g)}
        <div class="rows-r"><dt><span title={SURE[g].why}><StateChip tone={SURE[g].tone} icon={SURE[g].icon}>{SURE[g].word}</StateChip></span></dt><dd>{num(costs.grades[g])}</dd></div>
      {/each}
      <div class="rows-r"><dt>Left out, no fair price<HelpMark label="Left out, no fair price" kind="figure" /></dt><dd>{num(t.left_out)}</dd></div>
      {#if t.pending}<div class="rows-r"><dt>Waiting for prices<HelpMark label="Waiting for prices" kind="figure" /></dt><dd>{num(t.pending)}</dd></div>{/if}
    </dl>
    {#each costs.left_out_by_reason as r (r.reason)}
      <p class="note">{num(r.count)} left out: {r.words}.</p>
    {/each}
    <p><a class="lnk" href="#/guide">How Tare checks a price</a></p>
    <CoinGeckoAttribution variant="compact" />
  </Disclosure>
  <div class="btn-row">
    <Button glyph="arrow-down" href={csv}>Download</Button>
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
