<!--
  Your wallet's detail panel (wallet.js slip and tokenSlip): what is picked on the stage or in the table, else what
  the current view adds up to. Every figure comes from GET /api/wallets/{id}/summary (and the costs totals for the
  tip). The panel's first line (the DetailPanel kind) is set by the screen.
-->
<script lang="ts">
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import Tip from '../../lib/components/Tip.svelte';
  import Fig from '../../lib/components/Fig.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import Result from './Result.svelte';
  import { dateLong, num, plural, signed, sol, THIN, usd } from '../../lib/format';
  import type { Costs, Summary, Wallet } from '../../lib/api';
  import { clock, closedWords, dOf, feeWord, feesTogether, KIND_WORDS, sign, stateWord, type TokenRow } from './data';

  type Who = Summary['by_counterparty'][number];
  type Fee = Summary['fees'][number];
  let { view, sum, costs, wallet, tab, day = -1, token = null, fee = null, who = null, tokens = [], when, exportHref, error, onretry }: {
    view: 'ready' | 'loading' | 'empty' | 'error' | 'none'; sum: Summary | null; costs: Costs | null; wallet: Wallet | null; tab: string; day?: number;
    token?: TokenRow | null; fee?: Fee | null; who?: Who | null; tokens?: TokenRow[]; when: string; exportHref: string; error?: string | null; onretry?: () => void;
  } = $props();

  const closed = $derived(sum?.money.closed);
  const share = $derived.by(() => {
    const t = costs?.totals;
    if (!t || !t.cost_sol) return null;
    const s = t.impact_sol / t.cost_sol;
    return s > 0.55 ? 'More than half' : s > 0.4 ? 'Nearly half' : s > 0.25 ? 'About a third' : null;
  });
  const feeSum = $derived((sum?.fees ?? []).reduce((a, f) => a + f.sol, 0));
  const left = $derived(tokens.filter((t) => !t.counted));
  const heldUsd = (t: TokenRow) => {
    if (t.mark_usd == null || !t.qty || t.decimals == null) return null;
    const q = Number(t.qty) / 10 ** t.decimals;
    return q > 0 ? q * t.mark_usd : null;
  };
  const dayOf = (iso: string) => new Date(iso).toISOString().slice(0, 10);
</script>

{#snippet title(t: string, sub?: string | null)}
  <h2 class="slip-t">{t}</h2>
  {#if sub}<p class="slip-s">{sub}</p>{/if}
{/snippet}

{#snippet tokenSlip(t: TokenRow)}
  {@const held = heldUsd(t)}
  {@render title(t.name && t.name !== t.label ? `${t.label}, ${t.name}` : t.label, t.counted ? null : t.why_not_counted)}
  <dl class="rows blk">
    <div class="rows-r"><dt>You paid<HelpMark label="You paid" kind="figure" /></dt><dd>{#if t.in_money !== false}<Fig value={t.bought_sol + (t.fees_sol ?? 0)} unit="SOL" />{:else}<span class="muted">not known</span>{/if}</dd></div>
    <div class="rows-r"><dt>You sold for<HelpMark label="You sold for" kind="figure" /></dt><dd><Fig value={t.sold_sol} unit="SOL" /></dd></div>
    {#if held != null && t.state === 'open'}<div class="rows-r"><dt>Still held, at today’s price<HelpMark label="Still held, at today’s price" kind="figure" /></dt><dd><Fig>{usd(held, held < 10 ? 2 : 0)}</Fig></dd></div>{/if}
    <div class="rows-r is-total"><dt>Made or lost<HelpMark label="Made or lost" kind="figure" /></dt><dd><Result value={t.counted ? t.result_sol : null} none={t.held ? 'not sold yet' : 'not counted'} /></dd></div>
  </dl>
  <dl class="rows blk">
    <div class="rows-r"><dt><span class="sw sw-impact"></span>Trading costs on this token<HelpMark label="Trading costs on this token" kind="figure" /></dt><dd class="is-tare"><Fig value={t.cost_sol ?? null} d={3} unit="SOL" /></dd></div>
  </dl>
  <div class="acts"><Button variant="primary" glyph="arrow-right" href={t.href} title="Open the token (Enter)">Open {t.label}</Button></div>
  {#if held != null && t.state === 'open' && t.marked_at}
    <Disclosure summary="About today’s price"><p class="note">Price from {clock(t.marked_at)} UTC. <CoinGeckoAttribution variant="compact" /></p></Disclosure>
  {/if}
{/snippet}

{#if view === 'none'}
  {@render title('No wallet yet', 'Check a wallet to see what it made.')}
  <div class="acts"><Button variant="primary" href="#/start">Check a wallet</Button></div>
{:else if view === 'empty'}
  {@render title(`No trades ${when}`, null)}
  <p class="note">Check that the address was copied whole, or look at the sample wallet to see what Tare shows.</p>
  <div class="acts"><Button variant="primary" href="#/start">Check another wallet</Button></div>
{:else if view === 'loading'}
  {@render title(wallet?.label ?? 'This wallet', wallet && wallet.status !== 'ready' ? 'This takes about a minute.' : null)}
  <dl class="rows blk">
    <div class="rows-r"><dt>Transactions read<HelpMark label="Transactions read" kind="figure" /></dt><dd>{#if wallet && wallet.txs_total}<Fig value={wallet.txs_read} d={0} /><span class="muted">of {num(wallet.txs_total)}</span>{:else}<Fig value={null} />{/if}</dd></div>
    <div class="rows-r"><dt>Trades found<HelpMark label="Trades found" kind="figure" /></dt><dd><Fig value={wallet && wallet.status !== 'ready' ? wallet.swaps_found : null} d={0} /></dd></div>
    <div class="rows-r"><dt>Prices checked<HelpMark label="Prices checked" kind="figure" /></dt><dd><Fig value={null} /></dd></div>
    <div class="rows-r"><dt>What costs took<HelpMark label="What costs took" kind="figure" /></dt><dd><Fig value={null} /></dd></div>
  </dl>
  <p class="note">You can open any page now. A spinning circle means Tare is still working that number out. It is not zero.</p>
{:else if view === 'error'}
  {@render title('Tare could not work this wallet out', error ?? null)}
  <p class="note">Nothing is shown rather than a guess. Try again.</p>
  {#if onretry}<div class="acts"><Button variant="neutral" glyph="rotate-cw" onclick={onretry}>Try again</Button></div>{/if}
{:else if sum}
  {#if tab === 'flow'}
    {#if day < 0 || !sum.by_day[day]}
      {@render title('Money in and out', 'Pick a day to see it.')}
      <dl class="rows blk">
        <div class="rows-r"><dt>Came in<HelpMark label="Came in" kind="figure" /></dt><dd><Fig value={sum.totals.sol_in} unit="SOL" /></dd></div>
        <div class="rows-r"><dt>Went out<HelpMark label="Went out" kind="figure" /></dt><dd><Fig value={sum.totals.sol_out} unit="SOL" /></dd></div>
        <div class="rows-r"><dt>Network fees and tips<HelpMark label="Network fees and tips" kind="figure" /></dt><dd><Fig>{sol(sum.totals.fees_sol + sum.totals.tips_sol)}</Fig></dd></div>
        {#if sum.balance.length}<div class="rows-r is-total"><dt>Balance on {dateLong(sum.balance[sum.balance.length - 1].day + 'T00:00:00Z').replace(/ \d{4}$/, '')}</dt><dd><Fig value={sum.balance[sum.balance.length - 1].sol} unit="SOL" /></dd></div>{/if}
      </dl>
      {#if sum.largest.length}
        <Disclosure summary="Biggest moves">
          <dl class="rows">{#each sum.largest as l (l.signature)}<div class="rows-r"><dt>{clock(l.at)}, {KIND_WORDS[l.kind] ?? l.kind}{l.symbol ? ` ${l.symbol}` : ''}</dt><dd><Fig>{signed(l.sol, 2)}{THIN}<span class="fig-u">SOL</span></Fig></dd></div>{/each}</dl>
        </Disclosure>
      {/if}
      <div class="acts"><a class="lnk" href={exportHref} download>Download transactions</a></div>
    {:else}
      {@const d = sum.by_day[day]}
      {@const bal = [...sum.balance].reverse().find((b) => b.day <= d.day)}
      {@const moves = sum.largest.filter((l) => dayOf(l.at) === d.day)}
      {@render title(dateLong(d.day + 'T00:00:00Z'), plural(d.txs, 'transaction'))}
      <dl class="rows blk">
        <div class="rows-r"><dt>Came in<HelpMark label="Came in" kind="figure" /></dt><dd><Fig value={d.sol_in} d={dOf(d.sol_in)} unit="SOL" /></dd></div>
        <div class="rows-r"><dt>Went out<HelpMark label="Went out" kind="figure" /></dt><dd><Fig value={d.sol_out} d={dOf(d.sol_out)} unit="SOL" /></dd></div>
        {#if bal}<div class="rows-r is-total"><dt>Balance at the end of the day<HelpMark label="Balance at the end of the day" kind="figure" /></dt><dd><Fig value={bal.sol} unit="SOL" /></dd></div>{/if}
      </dl>
      {#if moves.length}
        <Disclosure summary="Biggest moves that day">
          <dl class="rows">{#each moves as l (l.signature)}<div class="rows-r"><dt>{clock(l.at).slice(-5)}, {KIND_WORDS[l.kind] ?? l.kind}{l.symbol ? ` ${l.symbol}` : ''}</dt><dd><Fig>{signed(l.sol, 2)}{THIN}<span class="fig-u">SOL</span></Fig></dd></div>{/each}</dl>
        </Disclosure>
      {/if}
      <div class="acts"><Button variant="neutral" glyph="arrow-right" href="#/costs">See what these trades cost</Button></div>
    {/if}
  {:else if tab === 'fees'}
    {#if fee}
      {@const fw = feeWord(fee.kind)}
      {@render title(fw.name, `${plural(fee.count, 'time')} ${when}`)}
      <dl class="rows blk">
        <div class="rows-r"><dt>Paid<HelpMark label="Paid" kind="figure" /></dt><dd class="is-tare"><Fig>{sol(fee.sol)}</Fig></dd></div>
        {#if fee.count}<div class="rows-r"><dt>Each time, on average<HelpMark label="Each time, on average" kind="figure" /></dt><dd><Fig>{sol(fee.sol / fee.count)}</Fig></dd></div>{/if}
        {#if feeSum > 0}<div class="rows-r"><dt>Share of all fees and tips<HelpMark label="Share of all fees and tips" kind="figure" /></dt><dd><Fig>{num((fee.sol / feeSum) * 100, 1)}%</Fig></dd></div>{/if}
      </dl>
      <p class="note">{fw.about}</p>
    {:else}
      {@render title(feesTogether(sum, costs), `Paid ${when}, all kinds together.`)}
      <p class="note">You pay network fees and tips on every transaction, trade or not. A pool's own fee is inside the price you got, so it is not in this list.</p>
      <p class="note">Pick a row to see one kind.</p>
    {/if}
  {:else if tab === 'who'}
    {#if who}
      <h2 class="slip-t"><span class="mono">{who.counterparty}</span></h2>
      <p class="slip-s">{who.label ?? 'Tare does not know what this wallet is.'}</p>
      <dl class="rows blk">
        <div class="rows-r"><dt>Times<HelpMark label="Times" kind="figure" /></dt><dd><Fig value={who.count} d={0} /></dd></div>
        <div class="rows-r"><dt>Got from it<HelpMark label="Got from it" kind="figure" /></dt><dd><Fig value={who.sol_in} d={dOf(who.sol_in)} unit="SOL" /></dd></div>
        <div class="rows-r"><dt>Sent to it<HelpMark label="Sent to it" kind="figure" /></dt><dd><Fig value={who.sol_out} d={dOf(who.sol_out)} unit="SOL" /></dd></div>
      </dl>
      <p class="note">The address itself is never kept or shown, only this code.</p>
    {:else}
      {@render title(plural(sum.by_counterparty.length, 'wallet'), 'Outside of trades on an exchange.')}
      <p class="note">Each is shown as a short scrambled code, so the address itself is never kept or shown.</p>
      <p class="note">Pick a row to see one.</p>
    {/if}
  {:else if token}
    {@render tokenSlip(token)}
  {:else if closed && !closed.trades}
    <!-- nothing was closed in the period: no 0.000 figures for what did not happen -->
    {@render title('Nothing sold in full yet', `No token was sold in full ${when}.`)}
    <p class="note pick">Pick a token to see how it did.</p>
    <div class="acts"><a class="lnk" href={exportHref} download>Download transactions</a></div>
  {:else if closed}
    {@const cw = closedWords(closed)}
    {@render title(`You ${closed.net_sol < 0 ? 'lost' : 'made'} ${cw.net} SOL`, `On the ${plural(closed.tokens, 'token')} bought and sold in full, ${when}.`)}
    <dl class="rows blk">
      <div class="rows-r"><dt>{closed.before_costs_sol > 0 ? 'Tokens rose in price' : 'Tokens fell in price'}<HelpMark label={closed.before_costs_sol > 0 ? 'Tokens rose in price' : 'Tokens fell in price'} kind="figure" /></dt><dd><Fig>{sign(closed.before_costs_sol)}{cw.before}{THIN}<span class="fig-u">SOL</span></Fig></dd></div>
      <div class="rows-r"><dt><span class="sw sw-impact"></span>Fees, tips and price moves<HelpMark label="Fees, tips and price moves" kind="figure" /></dt><dd class="is-tare"><Fig>{sign(-closed.cost_sol)}{cw.cost}{THIN}<span class="fig-u">SOL</span></Fig></dd></div>
      <div class="rows-r is-total"><dt>{closed.net_sol < 0 ? 'You lost' : 'You kept'}<HelpMark label={closed.net_sol < 0 ? 'You lost' : 'You kept'} kind="figure" /></dt><dd><Fig>{sign(closed.net_sol)}{cw.net}{THIN}<span class="fig-u">SOL</span></Fig></dd></div>
    </dl>
    {#if share}<div class="blk"><Tip>{share} of the trading costs came from trades that were too big for their pool. Smaller trades would have cost less.</Tip></div>{/if}
    <p class="note pick">Pick a token to see how it did.</p>
    <Disclosure summary="How this is worked out">
      <p class="note">For each token, Tare takes the SOL from selling it. It subtracts the SOL paid for it and the fees on those trades. A token still held has no result until it is sold in full.</p>
      <p class="note">The big number counts only tokens sold in full: {plural(closed.tokens, 'token')}, {plural(closed.trades, 'trade')}.</p>
      {#if left.length}<p class="note">{left.length === 1 ? '1 token was' : `${plural(left.length, 'token')} were`} sent to this wallet, not bought here. Tare does not know what {left.length === 1 ? 'it' : 'they'} cost, so {left.length === 1 ? 'it is' : 'they are'} left out.</p>{/if}
      {#each sum.missing as line, i (i)}<p class="note">{line}</p>{/each}
      <p class="note">Today’s prices: <CoinGeckoAttribution variant="compact" /></p>
    </Disclosure>
    <div class="acts"><a class="lnk" href={exportHref} download>Download transactions</a></div>
  {/if}
{/if}

<style>
  .slip-t { font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); margin: 0; overflow-wrap: anywhere; }
  .slip-t .mono { font-size: 0.8em; }
  .slip-s { margin: 4px 0 0; font-size: var(--text-small); color: var(--fg-muted); }
  .blk { margin-top: 16px; }
  .blk:first-of-type { padding-top: 12px; border-top: 1px solid var(--border-subtle); }
  .acts { display: flex; gap: 8px; flex-wrap: wrap; margin: 16px 0 4px; }
  .note { margin: 12px 0 0; }
  .pick { padding-bottom: 8px; }
</style>
