<!--
  The review's blocks (PLAN-v3 T2, T4, T5; HANDOFF 5 Dec): Where it went (three findings, or why there are none),
  Against a simple rule, the buys split five ways, and Buys since sold. Moved from Your wallet to Review (T7).
  Props: trips (GET /api/wallets/{id}/trips), you (the "you" form), when (the period in words).
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Fig from '../../lib/components/Fig.svelte';
  import Table from '../../lib/components/Table.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import Result from './Result.svelte';
  import CutTable from './CutTable.svelte';
  import { router } from '../../lib/router.svelte';
  import { partWords } from '../../lib/format';
  import { dayMonth, num, plural, short, signed, THIN } from '../../lib/format';
  import { heldWords, localClock, type Trips } from './data';

  let { trips, you = false, when = '' }: { trips: Trips; you?: boolean; when?: string } = $props();
  const W = $derived(you ? { S: 'You', s: 'you', poss: 'Your', have: 'have' } : { S: 'This wallet', s: 'it', poss: 'Its', have: 'has' });

  // ---- buys since sold (T1, each buy matched to its sale; HANDOFF 5 Dec) ----------------------------------------------------------------------------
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
  /** One clock per page, named once (review 5, E5). */
  const tzWords = $derived.by(() => {
    const m = trips?.tz_min ?? 0, h = Math.floor(Math.abs(m) / 60), mm = Math.abs(m) % 60;
    return `Times are in your time zone (UTC${m === 0 ? '' : `${m < 0 ? '−' : '+'}${h}${mm ? `:${String(mm).padStart(2, '0')}` : ''}`}).`;
  });
  /** What the list leaves out, said once under it (review 5, E7; plan 3f: a count on the page). */
  const tripFoot = $derived.by(() => {
    const tt = trips?.totals;
    if (!tt) return '';
    const w: string[] = [];
    if (tt.open) w.push(`${W.S} still ${tt.open === 1 ? 'holds 1 token' : `holds ${num(tt.open)} tokens`}, so ${tt.open === 1 ? 'it is' : 'they are'} not in this list.`);
    if (tt.unknown) w.push(`Tare left out ${plural(tt.unknown, 'token')} (${plural(tt.unknown_trades, 'trade')}) it could not follow. Each was sold with no buy in these dates, sold past what was bought, or traded for another token.`);
    if (tt.closed && tt.cost_known < tt.closed) w.push(`${plural(tt.closed - tt.cost_known, 'buy')} ${tt.closed - tt.cost_known === 1 ? 'has' : 'have'} a price Tare could not check, so ${tt.closed - tt.cost_known === 1 ? 'its' : 'their'} trading costs are not known.`);
    return w.join(' ');
  });
</script>

{#if trips}
  <section class="card where" aria-label="Where it went">
    <h2 class="where-t">Where it went<HelpMark label="Where it went" kind="figure" /></h2>
    <!-- the review reaches back up to 180 days; it says the dates it covers (coordinator, 5 Dec) -->
    <p class="muted cover">Buys from {dayMonth(trips.range.from)} to {dayMonth(trips.range.to)}, with their sales.</p>
    {#if trips.where?.length}
      <ul class="where-l">{#each trips.where as f (f.cut + f.cell)}<li><b>{f.lead}</b>{f.sentence.slice(f.lead.length)} <span class="muted">{f.compare}</span></li>{/each}</ul>
    {:else if !trips.totals.closed}
      {@const nb = (trips.open ?? []).reduce((a, o) => a + o.buys, 0)}
      <p>{W.S} bought {nb === 1 ? 'once' : `${num(nb)} times`} and {you ? 'have' : 'has'} not sold any of it yet, so there is nothing made or lost to show. What those buys cost is ready now.</p>
      <Button variant="neutral" glyph="arrow-right" href="#/costs">See what it cost</Button>
    {:else}
      <p>Too few buys to find a pattern: {num(trips.totals.closed)}. Tare needs {trips.min_trades} in a group before it says anything about it.</p>
    {/if}
  </section>
  {#if trips.totals.closed}
    <section class="card where" aria-label="Against a simple rule">
      <h2 class="where-t">Against a simple rule<HelpMark label="Against a simple rule" kind="figure" /></h2>
      {#if trips.rule.trades}
        {@const r = trips.rule}
        {@const unsure = r.lo_sol <= 0 && r.hi_sol >= 0}
        <p>If {you ? 'you' : 'this wallet'} had sold {r.left_out ? `each of the ${r.trades} buys Tare could price` : 'every buy'} {trips.rule_hold_h} hours after making it, {you ? 'you' : 'it'} would have {r.rule_sol < 0 ? 'lost' : 'made'} <Fig>{num(Math.abs(r.rule_sol), 2)}{THIN}SOL</Fig>.
          {#if unsure}<b>Too close to call:</b> {r.diff_sol >= 0 ? (you ? 'your own selling' : 'its own selling') : 'the rule'} came out <Fig>{num(Math.abs(r.diff_sol), 2)}{THIN}SOL</Fig> ahead, inside what Tare cannot be sure of.
          {:else}<b>{r.diff_sol >= 0 ? (you ? 'Your own selling did better' : 'Its own selling did better') : 'The rule did better'}</b>, by <Fig>{num(Math.abs(r.diff_sol), 2)}{THIN}SOL</Fig>.{/if}</p>
        <div class="rule-bars" aria-hidden="true">
          {#each [[you ? 'You' : 'This wallet', r.actual_sol, 'ink'], ['The rule', r.rule_sol, 'faint']] as [w, v, k] (w)}
            {@const m = Math.max(1e-9, Math.abs(r.actual_sol), Math.abs(r.rule_sol))}
            <span class="rb-l">{w}</span><span class="rb-t"><i class="rb-b rb-{k}" class:neg={+v < 0} style:width="{(Math.abs(+v) / m) * 50}%"></i></span><span class="rb-v">{signed(+v, 2)}{THIN}SOL</span>
          {/each}
        </div>
        <p class="note">On the same {plural(r.trades, 'buy')}, with the same slippage, fees and tips. {#if r.lo_sol > 0}The gap is likely between {num(r.lo_sol, 2)} and {num(r.hi_sol, 2)} SOL.{:else if r.hi_sol < 0}The gap is likely between {num(-r.hi_sol, 2)} and {num(-r.lo_sol, 2)} SOL.{:else}The gap is likely between {num(-r.lo_sol, 2)} SOL in the rule’s favour and {num(r.hi_sol, 2)} SOL in {you ? 'yours' : 'this wallet’s'}, so Tare cannot say which is better.{/if}{#if r.left_out}{' '}{plural(r.left_out, 'buy')} {r.left_out === 1 ? 'is' : 'are'} left out: Tare has no price 2 hours after {r.left_out === 1 ? 'it' : 'them'}.{/if}</p>
      {:else}
        <p>Tare has no prices 2 hours after these buys yet, so it cannot compare them with the rule.</p>
      {/if}
    </section>
  {/if}
  <!-- a cut table with every row too few to judge is not shown (review 5, E3) -->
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
  .where p { margin: 0 0 12px; }
  .where .cover { margin-top: -4px; font-size: var(--text-small); }
  .rule-bars { display: grid; grid-template-columns: max-content 1fr max-content; gap: 6px 12px; align-items: center; margin: 4px 0 12px; font-size: var(--text-small); }
  .rb-t { position: relative; height: 10px; }
  .rb-t::before { content: ''; position: absolute; left: 50%; top: -3px; bottom: -3px; width: 1px; background: var(--border-strong); }
  .rb-b { position: absolute; top: 0; bottom: 0; left: 50%; }
  .rb-b.neg { left: auto; right: 50%; }
  .rb-ink { background: var(--fg); }
  .rb-faint { background: var(--fg-muted); opacity: 0.5; }
  .rb-v { font-variant-numeric: tabular-nums; text-align: right; }
  .where-l { margin: 0; padding-left: 20px; display: grid; gap: 6px; }
  .tok.mono { font-weight: 400; }
</style>
