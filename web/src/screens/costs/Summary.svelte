<!--
  The detail panel when no trade is picked: where the cost of the period went (the parts, the total, the amount traded).
  Then one tip from the largest part, the certainty of the numbers (in a disclosure), and Download and Share.
  Reads costs.totals, grades, left_out_by_reason and priced_back_to.
-->
<script lang="ts">
  import PeriodFigures from '../../lib/components/PeriodFigures.svelte';
  import Credit from '../../lib/components/Credit.svelte';
  import { listD, partsAt, partWords, solD, solIn, THIN } from '../../lib/format';
  import { zoneName } from '../wallet/data';
  import { Button } from '@platform/ui/components';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Tip from '../../lib/components/Tip.svelte';
  import Fig from '../../lib/components/Fig.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { num, plural, sol, usd, whose } from '../../lib/format';
  import { api, seg } from '../../lib/api';
  import type { FailedTx } from '../../lib/types';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { PART_HELP, PART_ORDER, PART_WORDS, EXACT, EXACTS, dFor, dayMon, leftOutWords, when, type Costs } from './data';

  let { costs, csv, range = '', onshare, you = true }: { costs: Costs; csv: string; range?: string; onshare?: () => void; you?: boolean } = $props();
  const W = (x: string) => (you ? x : whose(x));
  const t = $derived(costs.totals);
  // The full cost: Fees and tips is all cost that is not the price, with failed transactions.
  const vals = $derived({ impact: t.impact_sol, timing: t.timing_sol, joined: t.impact_timing_joined_sol, fees: Math.max(0, t.cost_sol - t.impact_sol - t.timing_sol - t.impact_timing_joined_sol) });
  const outOf = (reason: string) => costs.left_out_by_reason.find((r) => r.reason === reason)?.count ?? 0;
  const tooSmall = $derived(outOf('too_small'));
  const unchecked = $derived(outOf('call_budget'));
  const notPriced = $derived(Math.max(0, t.left_out - tooSmall - unchecked));
  // The failed transactions of the period, if any.
  let failedRows = $state<FailedTx[] | null>(null);
  $effect(() => {
    const id = costs.wallet.id, n = t.failed_n ?? 0, q = range;
    if (!n) { failedRows = null; return; }
    const ac = new AbortController();
    api.get<{ rows: FailedTx[] }>(`/api/wallets/${seg(id)}/failed${q ? `?${q}` : ''}`, { signal: ac.signal }).then((r) => { failedRows = r.rows; }).catch(() => {});
    return () => ac.abort();
  });
  // The order of the term list. A price move in favour of the trades is said in words, not as a bare negative row.
  const parts = $derived(PART_ORDER.map((k) => [k, vals[k]] as const).filter(([k, v]) => (k !== 'joined' || v !== 0) && !(k === 'timing' && v < 0)));
  const yourWay = $derived(t.timing_sol < 0 ? -t.timing_sol : 0);
  // The card rule: the parts use the decimals of the total. CostCard prints them the same way.
  const d = $derived(solD(t.cost_sol));
  /** Parts at the decimals of the total, rounded to add up to it when possible. A trace reads "under 0.01". */
  const partsWords = (vs: number[], total: number, d: number) =>
    Math.abs(vs.reduce((a, v) => a + v, 0) - total) < 10 ** -d ? partsAt(vs, total, d).parts : vs.map((v) => partWords(v, d));
  const pw = $derived(partsWords(parts.map(([, v]) => v), t.cost_sol, d));
  const biggest = $derived([...parts].sort((a, b) => b[1] - a[1])[0]?.[0]);
  // Say "Most of it" only when that part is over half the cost. Else say it is the largest part.
  const lead = $derived(t.cost_sol > 0 && (parts.find(([k]) => k === biggest)?.[1] ?? 0) / t.cost_sol > 0.5 ? 'Most of it' : 'The largest part');
  const tip = $derived(
    biggest === 'impact' ? `${lead} was price impact. Smaller trades, or bigger pools, would have cost less.`
    : biggest === 'timing' ? `${lead} was delay. A lower max slippage or a faster send would have cost less.`
    : biggest === 'fees' && (t.bot_sol ?? 0) >= vals.fees / 2 ? `${lead} was fees and tips, most of those to a trading app. A cheaper app, or none, would have cost less.`
    : biggest === 'fees' ? `${lead} was fees and tips. A lower priority fee or tip would have cost less.`
    : null);
  /** Checked trades by the exactness of their market price.
   *  An older report with no stored exactness uses the compare method of each trade. */
  const exact = $derived((costs.exact && Object.keys(costs.exact).length ? costs.exact : { second: costs.grades.A + costs.grades.B, minute: costs.grades.C }) as Partial<Record<(typeof EXACTS)[number], number>>);
</script>

<div class="rise">
  <header class="slip-head">
    <h2 class="slip-t">Where {you ? 'your' : 'this wallet’s'} {sol(t.cost_sol, d)} went<HelpMark label="Where the costs went" key="Where the costs went" /></h2>
  </header>
  <dl class="rows">
    {#each parts as [k], i (k)}
      <div class="rows-r"><dt><span class="sw sw-{k}"></span>{W(PART_WORDS[k])}<HelpMark label={W(PART_WORDS[k])} kind="figure" key={PART_HELP[k]} /></dt><dd><span class="fig"><span class="fig-v">{pw[i]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
    {/each}
    {#if yourWay > 0}<p class="note">The price moved {sol(yourWay, d)} your way while some trades were waiting to land, so the slippage is that much lower.</p>{/if}
    <div class="rows-r is-total"><dt>Trading cost<HelpMark label="Trading cost" kind="figure" /></dt><dd class="is-tare"><Fig value={t.cost_sol} {d} unit="SOL" /></dd></div>
  </dl>
  <div class="gtn">
    <div class="gtn-r"><span class="gtn-l">{costs.wallet.yours ? 'You traded, in all' : 'Traded, in all'}<HelpMark label="You traded" kind="figure" /></span><Fig value={t.volume_sol} d={solD(t.volume_sol)} unit="SOL" /></div>
    <div class="gtn-r gtn-t"><span class="gtn-l">Trading cost<HelpMark label="Trading cost" kind="figure" /></span><Fig value={t.cost_sol} {d} unit="SOL" /></div>
    <div class="gtn-r gtn-n"><span class="gtn-l">Trades checked<HelpMark label="Trades checked" kind="figure" /></span><span class="fig">{num(t.priced)} of {num(t.swaps)}</span></div>
  </div>
  {#if costs.figures}<PeriodFigures f={costs.figures} you={!!costs.wallet.yours} />{/if}
  {#if tip}<div class="tipw"><Tip>{tip}</Tip></div>{/if}
  <p class="note">Pick a dot or a row to see one trade.</p>
  <Disclosure summary="How sure are these numbers?">
    <p class="note">Tare compared {num(t.priced)} of these {plural(t.swaps, 'trade')} with other people's trades in the same pool at the same moment.{#if costs.priced_back_to}{" "}It has prices back to {dayMon(costs.priced_back_to)}.{/if}</p>
    <dl class="rows">
      {#each EXACTS as g (g)}
        {#if exact[g]}<div class="rows-r"><dt><span title={EXACT[g].why}><StateChip tone={EXACT[g].tone} icon={EXACT[g].icon}>{EXACT[g].word}</StateChip></span></dt><dd>{num(exact[g])}</dd></div>{/if}
      {/each}
      {#if notPriced}<div class="rows-r"><dt>Could not be checked<HelpMark label="Could not be checked" kind="figure" /></dt><dd>{num(notPriced)}</dd></div>{/if}
      {#if tooSmall}<div class="rows-r"><dt>Too small to check<HelpMark label="Too small to check" kind="figure" /></dt><dd>{num(tooSmall)}</dd></div>{/if}
      {#if unchecked}<div class="rows-r"><dt>Still to check</dt><dd>{num(unchecked)}</dd></div>{/if}
      {#if t.pending}<div class="rows-r"><dt>Still being checked<HelpMark label="Still being checked" kind="figure" /></dt><dd>{num(t.pending)}</dd></div>{/if}
    </dl>
    {#each costs.left_out_by_reason as r (r.reason)}
      <p class="note">{r.reason === 'too_small' ? `${r.count === 1 ? '1 trade is' : `${num(r.count)} trades are`} under 0.01 SOL, too small to check.` : r.reason === 'call_budget' ? `${r.count === 1 ? '1 trade is' : `${num(r.count)} trades are`} still to check. Check this wallet again and Tare checks ${r.count === 1 ? 'it' : 'them'}.` : leftOutWords(r)}</p>
    {/each}
    <p><a class="lnk" href="#/guide">How Tare checks a price</a></p>
    <Credit />
  </Disclosure>
  {#if failedRows?.length}
    <Disclosure summary={`The ${failedRows.length === 1 ? 'failed transaction' : `${num(failedRows.length)} failed transactions`}`}>
      <dl class="rows">
        {#each failedRows as f (f.signature)}
          <div class="rows-r"><dt>{when(f.at)} {zoneName()}<span class="src">{f.tried}. {f.why}</span></dt><dd><Fig>{solIn(f.fee_sol, listD(failedRows.map((x) => x.fee_sol)))}</Fig>{#if f.fee_usd != null}<span class="muted">, {usd(f.fee_usd)}</span>{/if}</dd></div>
        {/each}
      </dl>
      <p class="note">No trade happened, but each paid its fees. Read from Solana.</p>
    </Disclosure>
  {/if}
  <div class="btn-row">
    <Button glyph="arrow-down" href={csv}>Download as CSV</Button>
    {#if onshare}<Button onclick={onshare}>Share</Button>{/if}
  </div>
</div>

<style>
  .tipw { margin: 16px 0 12px; }
  .btn-row { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
  p { margin: 0; }
  .note { margin: 0 0 4px; }
  .src { display: block; font-size: 13px; line-height: 18px; color: var(--fg-muted); font-weight: 400; }
</style>
