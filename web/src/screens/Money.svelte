<!--
  Profit and loss (#/money): the trading result of the wallet for the picked period, at average cost for each token.
  - The headline: on sales, on what is held, total, with fees and tips named.
  - A strip with the win rate and the biggest winner and loser.
  - The running result by day, and all tokens traded in the period.
  SOL or dollars. Tokens sent to the wallet are separate. The buys-since-sold cuts are on Review, under Where it went.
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
  import HelpMark from '../lib/components/HelpMark.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { untrack } from 'svelte';
  import { tokenHref } from './wallet/data';
  import { api, seg, getWallet, type Range, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { fromTo, MINUS, num, plural, short, solD, THIN, usd, walletName } from '../lib/format';
  import { periodQuery, stillReading } from './wallet/data';
  import { partRead, partWords } from '../lib/period';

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
    // the numbers of the picked period. During a read, they fill in.
    const id = wid, qq = q, key = `${id}:${shell.period}`;
    void again;
    if (key !== shownFor) { data = null; shownFor = key; }
    failed = false;
    if (!id) return;
    const ac = new AbortController();
    let t: ReturnType<typeof setTimeout> | undefined;
    api.get<PnL>(`/api/wallets/${seg(id)}/pnl${qq ? `?${qq}` : ''}`, { signal: ac.signal }).then((x) => {
      data = x;
      // the current prices of held tokens are in a refresh. Ask once more when they are done.
      if (x.pricing_now) t = setTimeout(() => again++, 6000);
    }).catch((e) => { if ((e as Error).name !== 'AbortError') failed = true; });
    return () => { ac.abort(); clearTimeout(t); };
  });
  const view = $derived<'ready' | 'loading' | 'empty' | 'error' | 'none'>(
    session.loaded && !session.wallet ? 'none' : failed ? 'error' : !data ? 'loading' : !data.tokens.length ? 'empty' : 'ready');
  const you = $derived(!!wallet?.yours && !session.shared);
  const t = $derived(data?.totals ?? null);
  /** older trades are still in a read for this period, so the headline says "so far" */
  const partly = $derived(wallet ? partRead(wallet, shell.period) : null);
  const dates = $derived(data ? fromTo(data.range.from, data.range.to) : '');
  const kicker = $derived([wallet ? walletName(wallet) : null, dates || null, 'Profit and loss']);

  // SOL or dollars. Dollars use the SOL price at each sale for sales, and the current price for held tokens.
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
  /** a figure of the sum without its unit, when the next one carries it ("99.48 → 18.12 SOL") */
  const bare = (solV: number) => inUsd && rate ? usd(solV * rate) : num(solV, solD(solV));
  const money = (solV: number | null | undefined, usdV: number | null | undefined, signed = false) => {
    const v = inUsd ? usdV : solV;
    if (v == null) return '';
    const sign = signed ? (v < -1e-9 ? MINUS : v > 1e-9 ? '+' : '') : v < 0 ? MINUS : '';
    const a = Math.abs(v);
    if (a < 1e-9) return inUsd ? '$0' : `0${THIN}SOL`;
    return inUsd ? `${sign}${usd(a)}` : a < 0.001 ? `${sign}under 0.001${THIN}SOL` : `${sign}${num(a, solD(a))}${THIN}SOL`;
  };
  const usdOf = (solV: number | null) => (solV == null || !data?.sol_usd_now ? null : solV * data.sol_usd_now);
  const name = (x: Tok) => x.symbol || `Unnamed token ${short(x.mint)}`;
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
  /** the trades of the period with a trading cost that could not be checked, by reason. They still count in the result. */
  const notChecked = $derived.by(() => {
    const xs = (data?.counted?.not_checked ?? []).filter((x) => x.count > 0);
    if (!xs.length) return '';
    const n = xs.reduce((a, x) => a + x.count, 0);
    return `Of them, ${num(n)} could not have ${n === 1 ? 'its' : 'their'} trading cost checked, and ${n === 1 ? 'it still counts' : 'they still count'}. What it cost says why.`;
  });
  /** a held token with no reliable price now counts at the best price there is; the page says which */
  const VALUED = { jupiter: 'Jupiter’s price, capped by its pool', last_trade: 'Its last trade, capped by its pool', no_pool: 'No pool with money: counted at 0' } as const;
  const heldWords = $derived.by(() => {
    const xs = (data?.tokens ?? []).filter((x) => x.no_price && x.held_qty > 1e-12);
    if (!xs.length) return '';
    const n = (k: string) => xs.filter((x) => x.valued_by === k).length;
    const parts = [
      n('jupiter') ? `${num(n('jupiter'))} at Jupiter’s price` : '',
      n('last_trade') ? `${num(n('last_trade'))} at ${n('last_trade') === 1 ? 'its' : 'their'} last trade in a pool` : '',
      n('no_pool') ? `${num(n('no_pool'))} at zero, with no money left in ${n('no_pool') === 1 ? 'its pool' : 'their pools'}` : '',
    ].filter(Boolean);
    const out = xs.length - n('jupiter') - n('last_trade') - n('no_pool');
    const head = `${plural(xs.length, 'token')} still held ${xs.length === 1 ? 'has' : 'have'} no reliable market price now.`;
    return `${head}${parts.length ? ` They count in the total: ${parts.join(', ')}. None counts for more than ${xs.length === 1 ? 'its pool' : 'their pools'} could pay now.` : ''}${out ? ` ${num(out)} ${out === 1 ? 'is' : 'are'} still being valued and left out until then.` : ''}`;
  });
  /** "kept apart below" moves to the list of tokens of unknown cost; the address keeps its page */
  const keptHref = '#/money';
  function toKept(e: MouseEvent) {
    e.preventDefault();
    const el = document.getElementById('kept-apart');
    el?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    el?.focus({ preventScroll: true });
  }
  /** where a token of unknown cost came from, in words */
  function cameWords(c: NonNullable<Tok['came_from']>): string {
    const parts: string[] = [];
    if (c.sent) parts.push(`Sent to ${you ? 'you' : 'it'} ${c.sent === 1 ? 'once' : `${num(c.sent)} times`}${c.sender ? ` by ${c.sender}${c.senders > 1 ? ` and ${plural(c.senders - 1, 'other address', 'other addresses')}` : ''}` : ''}`);
    if (c.for_token) parts.push(`got for another token in ${plural(c.for_token, 'trade')}`);
    if (c.before) parts.push(`some came before the history Tare read${data?.history_from ? `, which starts ${fromTo(data.history_from, data.history_from).split(' to ')[0]}` : ''}`);
    if (!parts.length) return '';
    const s = parts.join('; ');
    return s[0].toUpperCase() + s.slice(1) + '.';
  }
  const received = $derived((data?.tokens ?? []).filter((x) => x.received_sold_sol > 1e-9 || (x.received_value_sol ?? 0) > 1e-9));
</script>

<svelte:window onkeydown={onkey} />

{#snippet res(solV: number | null | undefined, usdV: number | null | undefined, word = true)}
  {#if solV != null}{@const z = Math.abs(solV) < 0.0005}<span class="res" class:up={!z && solV > 0} class:down={!z && solV < 0}>{#if !z}<Icon name={solV < 0 ? 'trending-down' : 'trending-up'} size={word ? 18 : 12} />{/if}{money(solV, usdV, true)}{#if word && !z}<span class="res-w">{made(solV)}</span>{/if}</span>{/if}
{/snippet}

{#snippet tokLink(x: Tok)}
  <a class="tl-a" href={hrefOf(x)}><TokenLogo src={x.image_url} sym={name(x)} size={22} /><b>{@render tokName(x)}</b></a>
{/snippet}

<!-- one name for a token on all pages: its symbol, else "Unnamed token Gt9b…EeAp" -->
{#snippet tokName(x: Tok)}{#if x.symbol}{x.symbol}{:else}Unnamed token <span class="mono">{short(x.mint)}</span>{/if}{/snippet}

{#snippet tile(k: string, x: Tok | null, none: string)}
  {#if x}
    <a class="card card-pad tile is-link" href={hrefOf(x)}><p class="k">{k}</p><p class="fig big">{@render res(x.total_sol, x.total_usd)}</p><p class="note tile-tok"><TokenLogo src={x.image_url} sym={name(x)} size={20} /><span>{@render tokName(x)}</span><Icon name="chevron-right" size={14} /></p></a>
  {:else}
    <div class="card card-pad tile"><p class="k">{k}</p><p class="big none">None</p><p class="note">{none}</p></div>
  {/if}
{/snippet}

<Page>
  <div class="money">
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to see what it made or lost.
      {:else if view === 'error'}Tare could not work out this wallet's profit and loss. Try again in a moment.
      {:else if view === 'loading'}Working out {you ? 'your' : "this wallet's"} profit and loss.
      {:else if view === 'empty'}{you ? 'You' : 'This wallet'} made no trades of a token for SOL from {dates}.
      {:else if t}{you ? 'You' : 'This wallet'} {made(t.total_sol)} <Fig>{money(Math.abs(t.total_sol), Math.abs(t.total_usd))}</Fig>{#if !inUsd && t.total_usd}{' '}({usd(Math.abs(t.total_usd))}){/if} trading from {dates}{partly ? ' so far' : ''}.{#if partly}{' '}Older trades are still being read: {partWords(partly)}. These totals update here when they are in.{/if}{#if t.received_sold_sol >= 0.001}{' '}{you ? 'You' : 'It'} also sold <Fig>{money(t.received_sold_sol, usdOf(t.received_sold_sol))}</Fig> of tokens whose cost Tare does not know, <a class="lnk" href={keptHref} onclick={toKept}>kept apart below</a>.{/if}{/if}
    </Lede>

    {#if view === 'none' || view === 'empty'}
      <div class="card card-pad"><Button variant="primary" href="#/review">{view === 'none' ? 'Check a wallet' : 'See the review'}</Button></div>
    {:else if view === 'ready' && t && data}
      {#if wallet && stillReading(wallet)}<p class="note">Tare is still checking some of {you ? 'your' : 'its'} trades. These numbers grow as it does.</p>{/if}
      <section class="card card-pad sum" aria-label="The result for the period">
        <h2 class="card-t">The result for the period<HelpMark label="The result for the period" kind="heading" /></h2>
        <div class="seg unit" role="group" aria-label="Show in">
          <button type="button" aria-pressed={!inUsd} onclick={() => (inUsd = false)}>SOL</button>
          <button type="button" aria-pressed={inUsd} onclick={() => (inUsd = true)}>USD</button>
        </div>
        <!-- the whole sum, as figures anyone can check: bought, sold, fees, and what is still held -->
        <dl class="three four" aria-label="The sum">
          <div><dt>Bought</dt><dd class="fig">{money(t.bought_sol, usdOf(t.bought_sol))}</dd><p class="note">{plural(t.trades, 'trade')}</p></div>
          <div><dt>Sold</dt><dd class="fig">{money(t.sold_sol, usdOf(t.sold_sol))}</dd>{#if t.received_sold_sol > 0.005}<p class="note">+<span class="fig">{money(t.received_sold_sol, usdOf(t.received_sold_sol))}</span> cost unknown, kept apart</p>{/if}</div>
          <div><dt>Fees</dt><dd class="fig">{money(t.fees_sol, usdOf(t.fees_sol))}</dd><p class="note">With tips, in each trade</p></div>
          {#if t.held_cost_sol != null}<div><dt>Still held: cost → worth</dt><dd class="fig">{bare(t.held_cost_sol)} → {money(t.held_value_sol ?? 0, usdOf(t.held_value_sol ?? 0))}</dd>{#if t.fallback_n}<p class="note">{t.fallback_n} of them at what {t.fallback_n === 1 ? 'it' : 'they'} could be sold for: <span class="fig">{money(t.fallback_sol ?? 0, usdOf(t.fallback_sol ?? 0))}</span></p>{/if}</div>{/if}
        </dl>
        {#if t.held_cost_sol != null}<p class="note sumrow">Total = <span class="fig">{money(t.realised_sol, usdOf(t.realised_sol))}</span> + (<span class="fig">{money(t.held_value_sol ?? 0, usdOf(t.held_value_sol ?? 0))}</span> {MINUS} <span class="fig">{money(t.held_cost_sol, usdOf(t.held_cost_sol))}</span>) = <b class="fig">{money(t.total_sol, usdOf(t.total_sol))}</b>, the headline above.</p>{/if}
        <dl class="three">
          <div><dt>On what {you ? 'you' : 'it'} sold<HelpMark label="On what {you ? 'you' : 'it'} sold" key="money:On sales" /></dt><dd class="fig">{@render res(t.realised_sol, t.realised_usd)}</dd><p class="note">Made or lost on sales</p></div>
          <div><dt>On what {you ? 'you' : 'it'} still {you ? 'hold' : 'holds'}<HelpMark label="On what {you ? 'you' : 'it'} still {you ? 'hold' : 'holds'}" key="money:On what is held" /></dt><dd class="fig">{@render res(t.unrealised_sol, t.unrealised_usd)}</dd><p class="note">At the price now, against what it cost{#if t.fallback_n}. {t.fallback_n} of them {t.fallback_n === 1 ? 'has' : 'have'} no reliable price; {t.fallback_n === 1 ? 'it is' : 'they are'} counted at <span class="fig">{money(t.fallback_sol ?? 0, usdOf(t.fallback_sol ?? 0))}</span>{/if}</p></div>
          <div class="tot"><dt>Total<HelpMark label="Total" /></dt><dd class="fig">{@render res(t.total_sol, t.total_usd)}</dd><p class="note">{plural(t.tokens, 'token')}, {plural(t.trades, 'trade')}</p></div>
        </dl>
        <p class="note fees">Fees and tips are included: <span class="fig">{money(t.fees_sol, usdOf(t.fees_sol))}</span> on these trades, in the cost of each buy and taken from each sale.
          {#if t.no_price}{' '}{heldWords}{/if}</p>
        {#if data.counted}<p class="note">Every trade of the period counts here: {plural(data.counted.trades, 'trade')}.{#if notChecked}{' '}{notChecked}{/if}{#if (t.swapped ?? 0) + (t.unsplit ?? 0) > 0}{' '}{plural((t.swapped ?? 0) + (t.unsplit ?? 0), 'trade')} had no SOL value of {(t.swapped ?? 0) + (t.unsplit ?? 0) === 1 ? 'its' : 'their'} own: a token for a token, or one SOL amount for several tokens. Those tokens are kept apart below.{/if}</p>{/if}
      </section>

      <section class="strip" aria-label="Wins and losses">
        <div class="card card-pad tile"><p class="k">Win rate<HelpMark label="Win rate" /></p><p class="fig big">{t.win_rate_pct == null ? 'None yet' : `${num(t.win_rate_pct, 0)}%`}</p><p class="note">{num(t.wins)} of {plural(t.wins + t.losses, 'token')} ahead</p></div>
        {@render tile('Biggest winner', best, `No token ${you ? 'you' : 'it'} traded is ahead`)}
        {@render tile('Biggest loser', worst, `Every token ${you ? 'you' : 'it'} traded is ahead`)}
      </section>

      <section class="card card-pad" aria-label="Running profit and loss">
        <div class="card-h"><h2 class="card-t">Day by day<HelpMark label="Day by day" kind="heading" /></h2><span class="card-m">Running total</span></div>
        <PnlLine days={data.by_day} {rate} who={you ? 'you' : 'it'} />
      </section>

      <Table title="By token" label="Profit and loss by token" meta="Largest total first. Average cost per token." columns={COLS} rows={data.tokens} rowKey={(r) => r.mint}
        hideOnPhone={['bought', 'sold', 'held', 'ret', 'n']} solana="Trades from Solana" attribution
        onselect={(r, via) => { if (via === 'pointer') router.go(hrefOf(r)); }} onopen={(r) => router.go(hrefOf(r))}>
        {#snippet cell(c, r)}
          {#if c.key === 'token'}<a class="tl-a" href={hrefOf(r)} tabindex="-1"><TokenLogo src={r.image_url} sym={name(r)} size={22} /><b>{@render tokName(r)}</b></a>
          {:else if c.key === 'bought'}{money(r.bought_sol, usdOf(r.bought_sol))}
          {:else if c.key === 'sold'}{money(r.sold_sol, usdOf(r.sold_sol))}
          {:else if c.key === 'held'}{#if r.held_qty > 1e-12}{#if r.no_price && !r.valued_by}<StateChip tone="muted">{r.no_price_why === 'none' ? 'No price now' : 'No reliable price'}</StateChip>{:else}{money(r.held_value_sol, usdOf(r.held_value_sol))}{#if r.valued_by}<span class="sub">{VALUED[r.valued_by]}</span>{/if}{/if}<span class="sub">{num(r.held_qty, r.held_qty >= 100 ? 0 : 2)} tokens</span>{:else}<span class="muted">None</span>{/if}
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
        <section class="card card-pad" id="kept-apart" tabindex="-1" aria-label="Tokens sent to {you ? 'you' : 'it'}">
          <div class="card-h"><h2 class="card-t">Tokens sent to {you ? 'you' : 'it'}</h2><span class="card-m">Not counted as trading profit</span></div>
          <p class="note sent-w">Tare knows no cost in SOL for these tokens. Some arrived by transfer or airdrop, or in a trade for another token. Some were bought with dollars on a day with no SOL price. Some never arrived in the history Tare read: they were bought before it, or sent straight to the wallet's token account. What they sold for, and what is still held, is kept out of the numbers above.</p>
          <ul class="recv">
            {#each received as r (r.mint)}<li>{@render tokLink(r)}<span class="fig">{#if r.received_sold_sol > 1e-9}Sold for {money(r.received_sold_sol, usdOf(r.received_sold_sol))}{/if}{#if r.received_sold_sol > 1e-9 && (r.received_value_sol ?? 0) > 1e-9}, {/if}{#if (r.received_value_sol ?? 0) > 1e-9}{num(r.received_qty, r.received_qty >= 100 ? 0 : 2)} still held, worth {money(r.received_value_sol, usdOf(r.received_value_sol))} now{/if}</span>{#if r.came_from}<span class="note came">{cameWords(r.came_from)}</span>{/if}</li>{/each}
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
  .three { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); margin: 4px 0 0; }
  .three > div { padding: 4px 20px 4px 0; min-width: 0; }
  .three > div + div { padding-left: 20px; border-left: 1px solid var(--border-subtle); }
  .three dt { font-size: var(--text-small); color: var(--fg-muted); }
  .three dd { margin: 4px 0; font-size: 24px; font-weight: 600; white-space: nowrap; }
  .three .note { margin: 0; }
  .tot dt { color: var(--fg); font-weight: 600; }
  .tot dd { color: var(--fg); font-size: 30px; }
  .sumrow { margin: 8px 0 var(--s-3, 12px); }
  .came { display: block; flex-basis: 100%; }
  #kept-apart:focus { outline: none; }
  .four { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .fees { padding-top: 12px; border-top: 1px solid var(--border-subtle); }
  .strip { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-gap, 16px); }
  .tile { display: block; color: inherit; text-decoration: none; }
  .tile.is-link:hover { border-color: var(--border); }
  .tile .k { margin: 0 0 4px; font-size: var(--text-small); color: var(--fg-muted); }
  .tile .big { margin: 0; min-height: 28px; display: flex; align-items: center; font-size: 20px; font-weight: 600; }
  .tile .big.none { font-size: var(--text-body); font-weight: 500; color: var(--fg-muted); }
  .tile .note { margin: 4px 0 0; }
  .tile-tok { display: flex; align-items: center; gap: 6px; }
  .tile-tok :global(svg:last-child) { margin-left: auto; color: var(--fg-faint, var(--fg-muted)); }
  .tile.is-link:hover .tile-tok :global(svg:last-child) { color: var(--fg); }
  .sub { display: block; font-size: var(--text-caption); color: var(--fg-muted); }
  .note { margin: 0; }
  .res { display: inline-flex; align-items: center; gap: 4px; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .three .res, .tile .res { gap: 6px; }
  .res.up { color: var(--fg-ok, var(--fg)); }
  .res.down { color: var(--fg-danger, var(--fg)); }
  .res-w { font-size: var(--text-small); font-weight: 400; color: var(--fg-muted); }
  .tl-a { display: inline-flex; align-items: center; gap: 8px; color: inherit; text-decoration: none; }
  .tl-a:hover b { text-decoration: underline; }
  .card-h { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
  .card-h .card-t { margin: 0; }
  .card-m { font-size: var(--text-small); font-weight: 400; color: var(--fg-muted); }
  .sent-w { max-width: 72ch; margin-top: 4px; }
  .recv { list-style: none; margin: 8px 0 0; padding: 0; display: grid; }
  .recv li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 0; font-size: var(--text-small); }
  .recv li + li { border-top: 1px solid var(--border-subtle); }
  .recv .fig { font-weight: 600; text-align: right; }
  @media (max-width: 900px) {
    .three { grid-template-columns: 1fr; gap: 12px; }
    .three > div + div { padding-left: 0; border-left: 0; border-top: 1px solid var(--border-subtle); padding-top: 12px; }
    .four { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px 20px; }
    .four > div, .four > div + div { padding: 0; border: 0; }
    .four dd { white-space: normal; }
    .strip { grid-template-columns: 1fr 1fr; }
  }
  @media (max-width: 720px) { .unit { position: static; align-self: flex-start; } }
  @media (max-width: 600px) { .strip { grid-template-columns: 1fr; gap: 10px; } }
</style>
