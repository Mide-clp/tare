<!--
  Profit and loss (#/money): the wallet's trading result for the period picked, at average cost per token. The
  headline (on sales, on what is held, total, with fees and tips named), a strip of win rate and the biggest winner and
  loser, the running result by day, and every token traded in the period. SOL or dollars. Tokens sent to the wallet
  are apart. The buys-since-sold cuts are on Review, under Where it went.
  Reads GET /api/wallets/{id}/pnl.
-->
<script lang="ts">
  import { shell } from '../lib/shell/shell.svelte';
  import Credit from '../lib/components/Credit.svelte';
  import { Button } from '@platform/ui/components';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import Table, { type TableColumn } from '../lib/components/Table.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import PnlLine from './money/PnlLine.svelte';
  import TokenLogo from '../lib/components/TokenLogo.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { untrack } from 'svelte';
  import { tokenHref } from './wallet/data';
  import { api, seg, getWallet, type Range, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { fromTo, MINUS, num, plural, short, solD, THIN, usd, walletName } from '../lib/format';
  import { periodQuery, stillReading } from './wallet/data';

  import { type PnL, type Tok } from './money/data';

  let live = $state<Wallet | null>(null);
  const wallet = $derived(live && live.id === session.wallet?.id ? live : session.wallet);
  $effect(() => {
    const w = session.wallet;
    live = null;
    if (!w || !stillReading(w)) return;
    const t = setInterval(async () => {
      try { const now = await getWallet(w.id); live = now; if (!stillReading(now)) { clearInterval(t); void session.refresh(); } } catch { /* the next tick asks again */ }
    }, 4000);
    return () => clearInterval(t);
  });
  let data = $state<PnL | null>(null);
  let failed = $state(false);
  const wid = $derived(wallet?.id ?? null);
  const q = $derived(periodQuery(wallet, shell.period));
  let shownFor = '', again = $state(0);
  $effect(() => {
    // the numbers of the period picked; while the wallet is read they fill in where they are
    const id = wid, qq = q, key = `${id}:${shell.period}`;
    void again;
    if (key !== shownFor) { data = null; shownFor = key; }
    failed = false;
    if (!id) return;
    const ac = new AbortController();
    let t: ReturnType<typeof setTimeout> | undefined;
    api.get<PnL>(`/api/wallets/${seg(id)}/pnl${qq ? `?${qq}` : ''}`, { signal: ac.signal }).then((x) => {
      data = x;
      // the prices now of what is held are being refreshed: asked once more when they are in
      if (x.pricing_now) t = setTimeout(() => again++, 6000);
    }).catch((e) => { if ((e as Error).name !== 'AbortError') failed = true; });
    return () => { ac.abort(); clearTimeout(t); };
  });
  const view = $derived<'ready' | 'loading' | 'empty' | 'error' | 'none'>(
    session.loaded && !session.wallet ? 'none' : failed ? 'error' : !data ? 'loading' : !data.tokens.length ? 'empty' : 'ready');
  const you = $derived(!!wallet?.yours && !session.shared);
  const t = $derived(data?.totals ?? null);
  const dates = $derived(data ? fromTo(data.range.from, data.range.to) : '');
  const kicker = $derived([wallet ? walletName(wallet) : null, dates || null, 'Profit and loss']);

  // SOL or dollars; dollars use SOL's price at each sale for sales and now for what is held
  let inUsd = $state(router.route.query.get('unit') === 'usd');
  $effect(() => { const u = inUsd; untrack(() => router.setQuery({ unit: u ? 'usd' : null })); });
  $effect(() => addKeys('Profit and loss', [{ label: 'SOL or dollars', keys: ['u'] }]));
  function onkey(e: KeyboardEvent) {
    const el = e.target as HTMLElement | null;
    if (e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented || (el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.isContentEditable))) return;
    if (e.key === 'u' || e.key === 'U') { inUsd = !inUsd; e.preventDefault(); }
  }
  const hrefOf = (x: Tok) => tokenHref(x, data?.tokens ?? []);
  const rate = $derived(inUsd && t && t.total_sol ? t.total_usd / t.total_sol : inUsd ? data?.sol_usd_now ?? null : null);
  const money = (solV: number | null | undefined, usdV: number | null | undefined, signed = false) => {
    const v = inUsd ? usdV : solV;
    if (v == null) return '';
    const sign = signed ? (v < -1e-9 ? MINUS : v > 1e-9 ? '+' : '') : v < 0 ? MINUS : '';
    const a = Math.abs(v);
    if (a < 1e-9) return inUsd ? '$0' : `0${THIN}SOL`;
    return inUsd ? `${sign}${usd(a)}` : a < 0.001 ? `${sign}under 0.001${THIN}SOL` : `${sign}${num(a, solD(a))}${THIN}SOL`;
  };
  const usdOf = (solV: number | null) => (solV == null || !data?.sol_usd_now ? null : solV * data.sol_usd_now);
  const name = (x: Tok) => x.symbol || short(x.mint);
  const made = (v: number) => (v < 0 ? 'lost' : 'made');

  const best = $derived(data?.tokens.length && data.tokens[0].total_sol >= 0.0005 ? data.tokens[0] : null);
  const worst = $derived(data?.tokens.length && data.tokens[data.tokens.length - 1].total_sol <= -0.0005 ? data.tokens[data.tokens.length - 1] : null);

  const COLS: TableColumn<Tok>[] = [
    { key: 'token', label: 'Token', width: '140px' },
    { key: 'bought', label: 'Bought', align: 'right', figure: true, sortable: true, sortValue: (r) => r.bought_sol },
    { key: 'sold', label: 'Sold', align: 'right', figure: true, sortable: true, sortValue: (r) => r.sold_sol },
    { key: 'held', label: 'Still held, value now', align: 'right', figure: true, width: '148px', sortable: true, sortValue: (r) => r.held_value_sol ?? -1 },
    { key: 'real', label: 'On sales', align: 'right', figure: true, sortable: true, sortValue: (r) => r.realised_sol },
    { key: 'unreal', label: 'On what is held', align: 'right', figure: true, width: '120px', sortable: true, sortValue: (r) => r.unrealised_sol ?? 0 },
    { key: 'total', label: 'Total', align: 'right', figure: true, sortable: true, sortValue: (r) => r.total_sol },
    { key: 'ret', label: 'Return', align: 'right', figure: true, sortable: true, sortValue: (r) => r.return_pct ?? 0 },
    { key: 'n', label: 'Trades', align: 'right', figure: true, sortable: true, sortValue: (r) => r.trades },
    { key: 'go', label: '', width: '32px' },
  ];
  /** the period's trades whose trading cost could not be checked, by reason: they still count in the result */
  const notChecked = $derived.by(() => {
    const xs = (data?.counted?.not_checked ?? []).filter((x) => x.count > 0);
    if (!xs.length) return '';
    const n = xs.reduce((a, x) => a + x.count, 0);
    return `Of them, ${num(n)} could not have ${n === 1 ? 'its' : 'their'} trading cost checked (${xs.map((x) => `${num(x.count)}: ${x.words}`).join('; ')}), and ${n === 1 ? 'it still counts' : 'they still count'}.`;
  });
  const received = $derived((data?.tokens ?? []).filter((x) => x.received_sold_sol > 1e-9 || (x.received_value_sol ?? 0) > 1e-9));
</script>

<svelte:window onkeydown={onkey} />

{#snippet res(solV: number | null | undefined, usdV: number | null | undefined, word = true)}
  {#if solV != null}<span class="res" class:up={solV > 1e-9} class:down={solV < -1e-9}><Icon name={solV < 0 ? 'trending-down' : 'trending-up'} size={word ? 16 : 14} />{money(solV, usdV, true)}{#if word}<span class="res-w">{made(solV)}</span>{/if}</span>{/if}
{/snippet}

{#snippet tokLink(x: Tok)}
  <a class="tl-a" href={hrefOf(x)}><TokenLogo src={x.image_url} sym={name(x)} size={22} /><span class:mono={!x.symbol}>{name(x)}</span><Icon name="chevron-right" size={14} /></a>
{/snippet}

<Page>
  <div class="money">
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to see what it made or lost.
      {:else if view === 'error'}Tare could not work out this wallet's profit and loss. Try again in a moment.
      {:else if view === 'loading'}Working out {you ? 'your' : "this wallet's"} profit and loss.
      {:else if view === 'empty'}{you ? 'You' : 'This wallet'} made no trades of a token for SOL from {dates}.
      {:else if t}{you ? 'You' : 'This wallet'} {made(t.total_sol)} <Fig>{money(Math.abs(t.total_sol), Math.abs(t.total_usd))}</Fig>{#if !inUsd && t.total_usd}{' '}({usd(Math.abs(t.total_usd))}){/if} trading from {dates}.{#if t.received_sold_sol >= 0.001}{' '}{you ? 'You' : 'It'} also sold <Fig>{money(t.received_sold_sol, usdOf(t.received_sold_sol))}</Fig> of tokens whose cost Tare does not know, kept apart below.{/if}{/if}
    </Lede>

    {#if view === 'none' || view === 'empty'}
      <div class="card card-pad"><Button variant="primary" href="#/review">{view === 'none' ? 'Check a wallet' : 'See the review'}</Button></div>
    {:else if view === 'ready' && t && data}
      {#if wallet && stillReading(wallet)}<p class="note">Tare is still checking some of {you ? 'your' : 'its'} trades. These numbers grow as it does.</p>{/if}
      <section class="card card-pad sum" aria-label="The result for the period">
        <h2 class="card-t">The result for the period</h2>
        <div class="seg unit" role="group" aria-label="Show in">
          <button type="button" aria-pressed={!inUsd} onclick={() => (inUsd = false)}>SOL</button>
          <button type="button" aria-pressed={inUsd} onclick={() => (inUsd = true)}>USD</button>
        </div>
        <dl class="three">
          <div><dt>On what {you ? 'you' : 'it'} sold</dt><dd class="fig">{@render res(t.realised_sol, t.realised_usd)}</dd><p class="note">Made or lost on sales</p></div>
          <div><dt>On what {you ? 'you' : 'it'} still {you ? 'hold' : 'holds'}</dt><dd class="fig">{@render res(t.unrealised_sol, t.unrealised_usd)}</dd><p class="note">At the price now, against what it cost</p></div>
          <div class="tot"><dt>Total</dt><dd class="fig">{@render res(t.total_sol, t.total_usd)}</dd><p class="note">{plural(t.tokens, 'token')}, {plural(t.trades, 'trade')}</p></div>
        </dl>
        <p class="note">Fees and tips are included: <span class="fig">{money(t.fees_sol, usdOf(t.fees_sol))}</span> on these trades, in the cost of each buy and taken from each sale.
          {#if t.no_price}{' '}{plural(t.no_price, 'token')} still held {t.no_price === 1 ? 'has' : 'have'} no reliable price now: no price, or one from pools with too little money in them. What {t.no_price === 1 ? 'it is' : 'they are'} worth is left out of the total.{/if}</p>
        {#if data.counted}<p class="note">Every trade of the period counts here: {plural(data.counted.trades, 'trade')}.{#if notChecked}{' '}{notChecked}{/if}{#if (t.swapped ?? 0) + (t.unsplit ?? 0) > 0}{' '}{plural((t.swapped ?? 0) + (t.unsplit ?? 0), 'trade')} had no SOL value of {(t.swapped ?? 0) + (t.unsplit ?? 0) === 1 ? 'its' : 'their'} own (a token for a token, or one SOL amount for several tokens), so those tokens are kept apart below.{/if}</p>{/if}
      </section>

      <section class="strip" aria-label="Wins and losses">
        <div class="card card-pad"><p class="k">Win rate</p><p class="fig big">{t.win_rate_pct == null ? 'None yet' : `${num(t.win_rate_pct, 0)}%`}</p><p class="note">{num(t.wins)} of {plural(t.wins + t.losses, 'token')} ahead</p></div>
        <div class="card card-pad"><p class="k">Biggest winner</p>{#if best}<p class="fig big">{@render res(best.total_sol, best.total_usd)}</p><p class="note">{@render tokLink(best)}</p>{:else}<p class="fig big">None</p><p class="note">No token {you ? 'you' : 'it'} traded is ahead</p>{/if}</div>
        <div class="card card-pad"><p class="k">Biggest loser</p>{#if worst}<p class="fig big">{@render res(worst.total_sol, worst.total_usd)}</p><p class="note">{@render tokLink(worst)}</p>{:else}<p class="fig big">None</p><p class="note">Every token {you ? 'you' : 'it'} traded is ahead</p>{/if}</div>
      </section>

      <section class="card card-pad" aria-label="Running profit and loss">
        <h2 class="card-t">Day by day</h2>
        <PnlLine days={data.by_day} {rate} />
      </section>

      <Table title="By token" label="Profit and loss by token" meta="Largest total first. Average cost per token." columns={COLS} rows={data.tokens} rowKey={(r) => r.mint}
        hideOnPhone={['bought', 'sold', 'held', 'ret', 'n']} solana="Trades from Solana" attribution
        onselect={(r, via) => { if (via === 'pointer') router.go(hrefOf(r)); }} onopen={(r) => router.go(hrefOf(r))}>
        {#snippet cell(c, r)}
          {#if c.key === 'token'}<a class="tl-a" href={hrefOf(r)} tabindex="-1"><TokenLogo src={r.image_url} sym={name(r)} size={22} /><span class:mono={!r.symbol}>{name(r)}</span></a>
          {:else if c.key === 'bought'}{money(r.bought_sol, usdOf(r.bought_sol))}
          {:else if c.key === 'sold'}{money(r.sold_sol, usdOf(r.sold_sol))}
          {:else if c.key === 'held'}{#if r.held_qty > 1e-12}{#if r.no_price}<StateChip tone="muted">{r.no_price_why === 'none' ? 'No price now' : 'No reliable price'}</StateChip>{:else}{money(r.held_value_sol, usdOf(r.held_value_sol))}{/if}<span class="sub">{num(r.held_qty, r.held_qty >= 100 ? 0 : 2)} tokens</span>{:else}<span class="muted">None</span>{/if}
          {:else if c.key === 'real'}{@render res(r.realised_sol, r.realised_usd, false)}
          {:else if c.key === 'unreal'}{#if r.unrealised_sol != null}{@render res(r.unrealised_sol, r.unrealised_usd, false)}{/if}
          {:else if c.key === 'total'}<b>{@render res(r.total_sol, r.total_usd, false)}</b>
          {:else if c.key === 'ret'}{r.return_pct == null ? '' : `${r.return_pct < 0 ? MINUS : '+'}${num(Math.abs(r.return_pct), Math.abs(r.return_pct) >= 100 ? 0 : 1)}%`}
          {:else if c.key === 'n'}{num(r.trades)}
          {:else if c.key === 'go'}<Icon name="chevron-right" size={16} />{/if}
        {/snippet}
        {#snippet foot()}Click a token to see its trades. Sales plus what is held make each token's total, and the token totals add up to the headline.{/snippet}
      </Table>

      {#if received.length || t.received_sold_sol > 1e-9}
        <section class="card card-pad" aria-label="Tokens sent to {you ? 'you' : 'it'}">
          <h2 class="card-t">Tokens sent to {you ? 'you' : 'it'} <span class="card-m">Not counted as trading profit</span></h2>
          <p class="note">Tare knows no cost in SOL for these tokens. Some arrived by transfer or airdrop, or in a trade for another token. Some were bought with dollars on a day with no SOL price. Some never arrived in the history Tare read: they were bought before it, or sent straight to the wallet's token account. What they sold for, and what is still held, is kept out of the numbers above.</p>
          <ul class="recv">
            {#each received as r (r.mint)}<li>{@render tokLink(r)} {#if r.received_sold_sol > 1e-9}Sold for {money(r.received_sold_sol, usdOf(r.received_sold_sol))}{/if}{#if r.received_sold_sol > 1e-9 && (r.received_value_sol ?? 0) > 1e-9}, {/if}{#if (r.received_value_sol ?? 0) > 1e-9}{num(r.received_qty, r.received_qty >= 100 ? 0 : 2)} still held, worth {money(r.received_value_sol, usdOf(r.received_value_sol))} now{/if}</li>{/each}
          </ul>
        </section>
      {/if}

      <Disclosure summary="How this is worked out">
        <p class="note">Each token's cost is the average of what was paid for it, with the fees and tips of its buys. A sale takes that average cost for the tokens sold, and the difference is made or lost on the sale. Tokens bought before {data.range.from ? fromTo(data.range.from, data.range.from).split(' to ')[0] : 'the period'} carry their cost in. What is still held is valued at CoinGecko's price now, less what it cost. The day-by-day line values what is held at {you ? 'your' : 'the wallet'}'s last trade price that day, and ends at the price now. Dollars are the SOL amounts at SOL's price now.</p>
      </Disclosure>
      <p class="note">By hold time, size, hour of day and trading app: see <a class="lnk" href="#/review">Where it went on Review</a>.</p>
      <p class="note"><Credit /></p>
    {/if}
  </div>
</Page>

<style>
  .money { display: flex; flex-direction: column; gap: var(--space-gap, 16px); }
  .sum { position: relative; display: flex; flex-direction: column; gap: 12px; }
  .unit { position: absolute; top: 12px; right: 12px; }
  .three { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; margin: 0; }
  .three dt { font-size: var(--text-small); color: var(--fg-muted); }
  .three dd { margin: 2px 0 0; font-size: 1.5rem; font-weight: 600; }
  .three .note { margin: 2px 0 0; }
  .tot dd { color: var(--fg); }
  .strip { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-gap, 16px); }
  .strip .k { margin: 0; font-size: var(--text-small); color: var(--fg-muted); }
  .strip .big { margin: 2px 0; font-size: 1.25rem; font-weight: 600; }
  .strip .note { margin: 0; }
  .sub { display: block; font-size: var(--text-caption); color: var(--fg-muted); }
  .recv { margin: 8px 0 0; padding-left: 18px; font-size: var(--text-small); }
  .note { margin: 0; }
  .res { display: inline-flex; align-items: center; gap: 6px; font-variant-numeric: tabular-nums; }
  .res.up { color: var(--fg-ok, var(--fg)); }
  .res.down { color: var(--fg-danger, var(--fg)); }
  .res-w { font-size: var(--text-small); font-weight: 500; color: var(--fg-muted); }
  .tl-a { display: inline-flex; align-items: center; gap: 8px; color: inherit; text-decoration: none; }
  .tl-a:hover span { text-decoration: underline; }
  .card-m { margin-left: 8px; font-size: var(--text-small); font-weight: 400; color: var(--fg-muted); }
  .recv { list-style: none; padding-left: 0; display: grid; gap: 6px; }
  .tot dd { font-size: 30px; }
  @media (max-width: 720px) { .three, .strip { grid-template-columns: 1fr; } .unit { position: static; align-self: flex-start; } }
</style>
