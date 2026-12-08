<!--
  The blocks of the review: Where it went (three findings, or why there are none).
  Then the exit block: the exit sentence, then two bars on one scale (what was done, and the best exit).
  Then the buys split five ways, and Buys since sold.
  Props: trips (GET /api/wallets/{id}/trips), you (the "you" form), when (the period in words).
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Fig from '../../lib/components/Fig.svelte';
  import Table from '../../lib/components/Table.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import Result from './Result.svelte';
  import CutTable from './CutTable.svelte';
  import { bestOf, exitSentence, exitTotal, MIN_EXIT_BUYS, tooFewWords } from './exitwords';
  import Icon from '../../lib/components/Icon.svelte';
  import AppsBlock from './AppsBlock.svelte';
  import { router } from '../../lib/router.svelte';
  import { fromTo, partWords } from '../../lib/format';
  import { noSaleWords } from './nosale';
  import { dayMonth, num, plural, short, signed, THIN } from '../../lib/format';
  import { heldWords, localClock, type Trips } from './data';

  let { trips, you = false, when = '' }: { trips: Trips; you?: boolean; when?: string } = $props();
  const W = $derived(you ? { S: 'You', s: 'you', poss: 'Your', have: 'have' } : { S: 'This wallet', s: 'it', poss: 'Its', have: 'has' });

  // ---- buys since sold (each buy matched to its sale) --------------------------------------------------------------------------------
  const TRIP_COLS = [
    { key: 'label', label: 'Token', width: '96px', phoneWidth: '76px' },
    { key: 'opened', label: 'Bought', width: '112px' },
    { key: 'held', label: 'Held for' },
    { key: 'size', label: 'Put in, SOL', align: 'right' as const, figure: true, width: '84px' },
    { key: 'result', label: 'Made or lost on it', align: 'right' as const, figure: true, width: '176px', phoneWidth: '132px' },
    { key: 'cost', label: 'Trading costs on it, SOL', align: 'right' as const, figure: true, width: '96px' },
  ];
  const tripRows = $derived((trips?.closed ?? []).map((x) => ({ ...x, key: x.signatures[0], label: x.symbol || short(x.mint), mono: !x.symbol })).reverse());
  const tripMeta = $derived.by(() => {
    const tt = trips?.totals;
    if (!tt || !tt.closed) return undefined;
    return `${num(tt.wins)} of ${plural(tt.closed, 'buy')} made money`;
  });
  /** One clock per page, named once. */
  const tzWords = $derived.by(() => {
    const m = trips?.tz_min ?? 0, h = Math.floor(Math.abs(m) / 60), mm = Math.abs(m) % 60;
    return `Times are in your time zone (UTC${m === 0 ? '' : `${m < 0 ? '−' : '+'}${h}${mm ? `:${String(mm).padStart(2, '0')}` : ''}`}).`;
  });
  /** What the list leaves out, said once under it, with a count. */
  const tripFoot = $derived.by(() => {
    const tt = trips?.totals;
    if (!tt) return '';
    const w: string[] = [];
    if (tt.open) w.push(`${W.S} still ${you ? 'hold' : 'holds'} ${tt.open === 1 ? '1 token' : `${num(tt.open)} tokens`}, so ${tt.open === 1 ? 'it is' : 'they are'} not in this list.`);
    if (tt.unknown) w.push(`Tare left out ${plural(tt.unknown, 'token')} (${plural(tt.unknown_trades, 'trade')}) it could not follow. Each was sold with no buy in these dates, sold past what was bought, or traded for another token.`);
    if (tt.closed && tt.cost_known < tt.closed) w.push(`${plural(tt.closed - tt.cost_known, 'buy')} ${tt.closed - tt.cost_known === 1 ? 'has' : 'have'} a price Tare could not check, so ${tt.closed - tt.cost_known === 1 ? 'its' : 'their'} trading costs are not known.`);
    return w.join(' ');
  });
</script>

{#if trips}
  <section class="card where" id="where-it-went" aria-label="Where it went">
    <h2 class="where-t">Where it went<HelpMark label="Where it went" kind="figure" /></h2>
    <!-- the review goes back up to 180 days, so it gives the dates it covers -->
    <p class="muted cover">Buys from {fromTo(trips.range.from, trips.range.to)}, with their sales.</p>
    {#if trips.where?.length}
      <ul class="where-l">{#each trips.where as f (f.cut + f.cell)}<li><b>{f.lead}</b>{f.sentence.slice(f.lead.length)} <span class="muted">{f.compare}</span></li>{/each}</ul>
    {:else if !trips.totals.closed}
      <p>{noSaleWords(trips, you).body}</p>
      <Button variant="neutral" glyph="arrow-right" href="#/costs">See what it cost</Button>
    {:else}
      <p>Too few buys to find a pattern: {num(trips.totals.closed)}. Tare needs {trips.min_trades} in a group before it says anything about it.</p>
    {/if}
  </section>
  {#if trips.totals.closed}
    {@const er = trips.exit_report}
    <section class="card where" aria-label="What exit would have suited {you ? 'you' : 'it'}">
      <h2 class="where-t">What exit would have suited {you ? 'you' : 'it'}</h2>
      {#if er && er.buys >= MIN_EXIT_BUYS}
        {@const b = bestOf(er)}
        <p>{exitSentence(er, you)}</p>
        {#if b}
          {@const two = [{ k: 'done', l: you ? 'What you did' : 'What it did', v: er.actual_sol }, { k: 'best', l: b.label.split(', ')[0], v: exitTotal(er, b) }]}
          {@const top = Math.max(1e-9, ...two.map((x) => Math.abs(x.v)))}
          <div class="xb" role="img" aria-label="{two.map((x) => `${x.l}: ${signed(x.v, 2)} SOL`).join('; ')}">
            {#each two as x (x.k)}
              <span class="xb-l" class:is-done={x.k === 'done'}>{x.l}</span>
              <span class="xb-t"><i class="xb-b" class:is-done={x.k === 'done'} class:neg={x.v < 0} style:width="{(Math.abs(x.v) / top) * 100}%"></i></span>
              <span class="xb-v"><Icon name={x.v >= 0 ? 'trending-up' : 'trending-down'} size={14} />{signed(x.v, Math.abs(x.v) >= 10 ? 1 : 2)}{THIN}SOL</span>
            {/each}
          </div>
          <p class="note">Both are the same {plural(er.buys, 'sold buy')}, with the same slippage, fees and tips.</p>
        {/if}
        <p class="note"><a class="lnk" href="#/exits">Every exit, and {you ? 'your' : 'its'} habits →</a></p>
      {:else if er}
        <p>{tooFewWords(er, you)}</p>
      {/if}
    </section>
  {/if}
  <!-- the fees of the trading apps are under the exits -->
  {#if trips.apps && trips.totals.closed}<AppsBlock apps={trips.apps} {you} />{/if}
  <!-- do not show a cut table when all rows have too few trades to judge -->
  {#if trips.cuts.some((c) => c.cells.some((x) => !x.too_few))}<CutTable cuts={trips.cuts} min={trips.min_trades} tz={tzWords} total={trips.totals.closed} whose={you ? 'Your' : 'This wallet’s'} />{/if}
{/if}
{#if trips}
  <Table title="Buys since sold" meta={tripMeta} label="Buys since sold" columns={TRIP_COLS}
    rows={tripRows} rowKey={(r) => r.key} hideOnPhone={['opened', 'size', 'cost']}
    empty={`Nothing bought ${when} has been sold yet.`}
    onopen={(r) => router.go(`#/token/${encodeURIComponent(r.mint)}`)}>
    {#snippet cell(c, r)}
      {#if c.key === 'label'}<b class="tok" class:mono={r.mono}>{r.label}</b>
      {:else if c.key === 'opened'}<span class="muted">{localClock(r.opened_at)}</span>
      {:else if c.key === 'held'}{heldWords(r.hold_s)}
      {:else if c.key === 'size'}{num(r.bought_sol, 2)}
      {:else if c.key === 'result'}<Result value={r.result_sol} none="" />
      {:else if c.key === 'cost'}{#if r.cost_sol == null}<span class="muted">not known</span>{:else}<span class="is-tare">{partWords(r.cost_sol, 2)}</span>{/if}{/if}
    {/snippet}
    {#snippet foot()}{`Each row is one buy, until the last of it was sold. ${tzWords}${tripFoot ? ` ${tripFoot}` : ''}`}{/snippet}
  </Table>
{/if}

<style>
  .where { padding: 20px 24px; margin-top: 16px; }
  .where-t { margin: 0 0 8px; font: 600 18px/1.3 var(--font-sans); }
  /* the two bars of the exit block, on one scale from zero */
  .xb { display: grid; grid-template-columns: max-content 1fr max-content; align-items: center; gap: 8px 12px; margin: 12px 0 8px; max-width: 640px; font-size: var(--text-small); }
  .xb-l.is-done { font-weight: 600; }
  .xb-t { position: relative; height: 10px; }
  .xb-b { position: absolute; left: 0; top: 0; bottom: 0; border-radius: 2px; background: var(--fg-muted); opacity: .6; }
  .xb-b.is-done { background: var(--fg); opacity: 1; }
  .xb-b.neg { background: repeating-linear-gradient(135deg, var(--fg-muted) 0 1px, transparent 1px 5px); border: 1px solid var(--fg-muted); opacity: 1; }
  .xb-v { display: inline-flex; align-items: center; gap: 4px; justify-content: flex-end; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .xb-v :global(.ic) { color: var(--fg-muted); }
  .where p { margin: 0 0 12px; }
  .where .cover { margin-top: -4px; font-size: var(--text-small); }
  .where-l { margin: 0; padding-left: 20px; display: grid; gap: 6px; }
  .tok.mono { font-weight: 400; }
</style>
