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
  import { api, seg, getWallet, type Range, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { fromTo, MINUS, num, plural, short, solD, THIN, usd, walletName } from '../lib/format';
  import { periodQuery, stillReading } from './wallet/data';

  type Tok = {
    mint: string; symbol: string | null; name: string | null; bought_sol: number; sold_sol: number; fees_sol: number; trades: number;
    held_qty: number; held_cost_sol: number; held_value_sol: number | null; realised_sol: number; unrealised_sol: number | null; total_sol: number;
    return_pct: number | null; realised_usd: number; unrealised_usd: number | null; total_usd: number; no_price: boolean;
    received_sold_sol: number; received_qty: number; received_value_sol: number | null; swapped: number;
  };
  type PnL = {
    wallet: Wallet; range: Range;
    totals: { realised_sol: number; unrealised_sol: number; total_sol: number; realised_usd: number; unrealised_usd: number; total_usd: number;
      fees_sol: number; bought_sol: number; sold_sol: number; trades: number; tokens: number; wins: number; losses: number; win_rate_pct: number | null;
      no_price: number; received_sold_sol: number };
    tokens: Tok[]; by_day: { day: string; realised_sol: number; total_sol: number }[]; priced_at: string | null; sol_usd_now: number; words: string; pricing_now?: boolean;
  };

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
  let inUsd = $state(false);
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

  const best = $derived(data?.tokens.length ? data.tokens[0] : null);
  const worst = $derived(data?.tokens.length ? data.tokens[data.tokens.length - 1] : null);

  const COLS: TableColumn<Tok>[] = [
    { key: 'token', label: 'Token', width: '120px' },
    { key: 'bought', label: 'Bought', align: 'right', figure: true, sortable: true, sortValue: (r) => r.bought_sol },
    { key: 'sold', label: 'Sold', align: 'right', figure: true, sortable: true, sortValue: (r) => r.sold_sol },
    { key: 'held', label: 'Still held, value now', align: 'right', figure: true, sortable: true, sortValue: (r) => r.held_value_sol ?? -1 },
    { key: 'real', label: 'On sales', align: 'right', figure: true, sortable: true, sortValue: (r) => r.realised_sol },
    { key: 'unreal', label: 'On what is held', align: 'right', figure: true, sortable: true, sortValue: (r) => r.unrealised_sol ?? 0 },
    { key: 'total', label: 'Total', align: 'right', figure: true, sortable: true, sortValue: (r) => r.total_sol },
    { key: 'ret', label: 'Return', align: 'right', figure: true, sortable: true, sortValue: (r) => r.return_pct ?? 0 },
    { key: 'n', label: 'Trades', align: 'right', figure: true, sortable: true, sortValue: (r) => r.trades },
  ];
  const received = $derived((data?.tokens ?? []).filter((x) => x.received_sold_sol > 1e-9 || (x.received_value_sol ?? 0) > 1e-9));
</script>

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
      <section class="card card-pad sum" aria-label="Made or lost on sales, on what is still held, and in total">
        <div class="seg unit" role="group" aria-label="Show in">
          <button type="button" aria-pressed={!inUsd} onclick={() => (inUsd = false)}>SOL</button>
          <button type="button" aria-pressed={inUsd} onclick={() => (inUsd = true)}>USD</button>
        </div>
        <dl class="three">
          <div><dt>On what {you ? 'you' : 'it'} sold</dt><dd class="fig">{money(t.realised_sol, t.realised_usd, true)}</dd><p class="note">Made or lost on sales</p></div>
          <div><dt>On what {you ? 'you' : 'it'} still {you ? 'hold' : 'holds'}</dt><dd class="fig">{money(t.unrealised_sol, t.unrealised_usd, true)}</dd><p class="note">At the price now, against what it cost</p></div>
          <div class="tot"><dt>Total</dt><dd class="fig">{money(t.total_sol, t.total_usd, true)}</dd><p class="note">{plural(t.tokens, 'token')}, {plural(t.trades, 'trade')}</p></div>
        </dl>
        <p class="note">Fees and tips are included: <span class="fig">{money(t.fees_sol, usdOf(t.fees_sol))}</span> on these trades, in the cost of each buy and taken from each sale.
          {#if t.no_price}{' '}{plural(t.no_price, 'token')} {t.no_price === 1 ? 'you hold has' : 'held have'} no price now, so {t.no_price === 1 ? 'it counts' : 'they count'} at what {you ? 'you' : 'it'} paid.{/if}</p>
      </section>

      <section class="strip" aria-label="Wins and losses">
        <div class="card card-pad"><p class="k">Win rate</p><p class="fig big">{t.win_rate_pct == null ? 'None yet' : `${num(t.win_rate_pct, 0)}%`}</p><p class="note">{num(t.wins)} of {plural(t.wins + t.losses, 'token')} ahead</p></div>
        {#if best && best.total_sol >= 0.0005}<div class="card card-pad"><p class="k">Biggest winner</p><p class="fig big">{money(best.total_sol, best.total_usd, true)}</p><p class="note">{name(best)}</p></div>{/if}
        {#if worst && worst.total_sol <= -0.0005}<div class="card card-pad"><p class="k">Biggest loser</p><p class="fig big">{money(worst.total_sol, worst.total_usd, true)}</p><p class="note">{name(worst)}</p></div>{/if}
      </section>

      <section class="card card-pad" aria-label="Running profit and loss">
        <h2 class="card-t">Day by day</h2>
        <PnlLine days={data.by_day} {rate} />
      </section>

      <Table title="By token" label="Profit and loss by token" meta="Largest total first. Average cost per token." columns={COLS} rows={data.tokens} rowKey={(r) => r.mint}
        hideOnPhone={['bought', 'sold', 'held', 'ret', 'n']} solana="Trades from Solana" attribution>
        {#snippet cell(c, r)}
          {#if c.key === 'token'}<span class:mono={!r.symbol}>{name(r)}</span>
          {:else if c.key === 'bought'}{money(r.bought_sol, usdOf(r.bought_sol))}
          {:else if c.key === 'sold'}{money(r.sold_sol, usdOf(r.sold_sol))}
          {:else if c.key === 'held'}{#if r.held_qty > 1e-12}{#if r.no_price}<StateChip tone="muted">No price now</StateChip>{:else}{money(r.held_value_sol, usdOf(r.held_value_sol))}{/if}<span class="sub">{num(r.held_qty, r.held_qty >= 100 ? 0 : 2)} tokens</span>{:else}<span class="muted">None</span>{/if}
          {:else if c.key === 'real'}{money(r.realised_sol, r.realised_usd, true)}
          {:else if c.key === 'unreal'}{#if r.unrealised_sol != null}{money(r.unrealised_sol, r.unrealised_usd, true)}{/if}
          {:else if c.key === 'total'}<b>{money(r.total_sol, r.total_usd, true)}</b>
          {:else if c.key === 'ret'}{r.return_pct == null ? '' : `${r.return_pct < 0 ? MINUS : '+'}${num(Math.abs(r.return_pct), Math.abs(r.return_pct) >= 100 ? 0 : 1)}%`}
          {:else if c.key === 'n'}{num(r.trades)}{/if}
        {/snippet}
        {#snippet foot()}Sales plus what is held make each token's total, and the token totals add up to the headline.{/snippet}
      </Table>

      {#if received.length || t.received_sold_sol > 1e-9}
        <section class="card card-pad" aria-label="Not counted as trading profit">
          <h2 class="card-t">Not counted as trading profit</h2>
          <p class="note">Tare knows no cost in SOL for these tokens. Some arrived by transfer or airdrop, or in a trade for another token. Some were bought with dollars on a day with no SOL price. Some never arrived in the history Tare read: they were bought before it, or sent straight to the wallet's token account. What they sold for, and what is still held, is kept out of the numbers above.</p>
          <ul class="recv">
            {#each received as r (r.mint)}<li><span class:mono={!r.symbol}>{name(r)}</span>: {#if r.received_sold_sol > 1e-9}sold for {money(r.received_sold_sol, usdOf(r.received_sold_sol))}{/if}{#if r.received_sold_sol > 1e-9 && (r.received_value_sol ?? 0) > 1e-9}, {/if}{#if (r.received_value_sol ?? 0) > 1e-9}{num(r.received_qty, r.received_qty >= 100 ? 0 : 2)} still held, worth {money(r.received_value_sol, usdOf(r.received_value_sol))} now{/if}</li>{/each}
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
  @media (max-width: 720px) { .three, .strip { grid-template-columns: 1fr; } .unit { position: static; align-self: flex-start; } }
</style>
