<!--
  Trades (#/token, order=trades|result): all tokens the wallet traded in the period, as one table.
  Each row links to the page of that token.
  It has no chart, logo header, side panel or summary card, so it never looks like the page of a token.
  The numbers are the rows of Profit and loss (GET /api/wallets/{id}/pnl). Keys: J and K move, Enter opens.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import Page from '../../lib/components/Page.svelte';
  import Lede from '../../lib/components/Lede.svelte';
  import Table from '../../lib/components/Table.svelte';
  import TokenLogo from '../../lib/components/TokenLogo.svelte';
  import Icon from '../../lib/components/Icon.svelte';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { router } from '../../lib/router.svelte';
  import { dayMonth, fromTo, MINUS, num, plural, short, solD, THIN, walletName } from '../../lib/format';
  import { periodQuery, tokenHref } from '../wallet/data';
  import { partRead } from '../../lib/period';
  import { headFig, madeLost } from '../../lib/headline';
  import { getPnl, notCounted, type PnL, type Tok } from '../money/data';

  let data = $state<PnL | null>(null);
  let failed = $state(false);
  let reload = $state(0);
  const wallet = $derived(session.wallet);
  const q = $derived(periodQuery(wallet, shell.period));
  const partly = $derived(wallet ? partRead(wallet, shell.period) : null);
  let shownFor = '';
  $effect(() => {
    const id = wallet?.id, qq = q, key = `${id}:${shell.period}`;
    void reload;
    if (key !== shownFor) { data = null; shownFor = key; }
    failed = false;
    if (!id) return;
    const ac = new AbortController();
    getPnl(id, qq, ac.signal).then((x) => (data = x)).catch((e) => { if ((e as Error).name !== 'AbortError') failed = true; });
    return () => ac.abort();
  });

  type Order = 'last' | 'trades' | 'result';
  const ORDERS: { id: Order; label: string; meta: string }[] = [
    { id: 'last', label: 'Last traded', meta: 'last traded first' },
    { id: 'trades', label: 'Most trades', meta: 'most trades first' },
    { id: 'result', label: 'Result', meta: 'most made first' },
  ];
  const q0 = router.route.query.get('order');
  let order = $state<Order>(q0 === 'trades' || q0 === 'result' ? q0 : 'last');
  $effect(() => { const o = order; untrack(() => router.setQuery({ order: o === 'last' ? null : o })); });

  const you = $derived(!!wallet?.yours && !session.shared);
  const traded = $derived((data?.tokens ?? []).filter((t) => t.trades > 0));
  const rows = $derived.by(() => {
    const xs = traded.slice();
    if (order === 'trades') xs.sort((a, b) => b.trades - a.trades);
    else if (order === 'result') xs.sort((a, b) => b.total_sol - a.total_sol);
    else xs.sort((a, b) => +new Date(b.last_at ?? 0) - +new Date(a.last_at ?? 0));
    return xs;
  });
  const held = $derived(traded.filter((t) => t.held_qty > 0).length);
  const dates = $derived(data ? fromTo(data.range.from, data.range.to) : '');
  const view = $derived<'ready' | 'loading' | 'empty' | 'error' | 'none'>(
    session.loaded && !wallet ? 'none' : failed ? 'error' : !data ? 'loading' : !traded.length ? 'empty' : 'ready');
  const kicker = $derived([wallet ? walletName(wallet) : null, dates || null]);
  const sym = (t: Tok) => t.symbol || short(t.mint);
  const href = (t: Tok) => tokenHref(t, data?.tokens ?? []);
  const sgn = (v: number) => `${v > 0 ? '+' : v < 0 ? MINUS : ''}${num(Math.abs(v), solD(v))}`;

  const COLS = [
    { key: 'tok', label: 'Token', phoneWidth: '50%' },
    { key: 'trades', label: 'Trades', align: 'right' as const, figure: true, width: '72px' },
    { key: 'bought', label: 'Bought, SOL', align: 'right' as const, figure: true, width: '104px' },
    { key: 'sold', label: 'Sold, SOL', align: 'right' as const, figure: true, width: '96px' },
    { key: 'held', label: 'Still held', align: 'right' as const, figure: true, width: '112px' },
    { key: 'res', label: 'Made or lost', align: 'right' as const, figure: true, width: '136px' },
    { key: 'cost', label: 'Trading cost', align: 'right' as const, figure: true, width: '112px' },
    { key: 'last', label: 'Last trade', width: '96px' },
    { key: 'go', label: '', width: '32px' },
  ];
</script>

<Page>
  {#snippet lede()}
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to see the tokens it traded.
      {:else if view === 'loading'}Adding up the tokens traded.
      {:else if view === 'error'}Tare could not add up this wallet just now. Try again in a minute.
      {:else if view === 'empty'}{you ? 'You' : 'This wallet'} traded no tokens from {dates}.
      {:else if data}{you ? 'You' : 'This wallet'} traded {plural(traded.length, 'token')} from {dates}, in {plural(data.totals.trades, 'trade')}, and {madeLost(data.totals.total_sol)} {headFig(data.totals.total_sol)}{partly ? ' so far' : ''} on what {you ? 'you' : 'it'} sold and still {you ? 'hold' : 'holds'}.{#if held}{' '}{you ? 'You still hold' : 'It still holds'} {num(held)} of them.{/if}{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'ready'}
      <div class="ord">
        <span class="muted">Order</span>
        <div class="seg" role="group" aria-label="Order">
          {#each ORDERS as o (o.id)}<button type="button" aria-pressed={order === o.id} onclick={() => (order = o.id)}>{o.label}</button>{/each}
        </div>
      </div>
    {:else if view === 'error'}
      <div class="card card-pad"><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div>
    {:else if view === 'none'}
      <div class="card card-pad"><Button variant="primary" href="#/review">Check a wallet</Button></div>
    {/if}
  {/snippet}

  {#if view === 'ready' || view === 'loading'}
    <Table title="Every token {you ? 'you' : 'it'} traded" meta={view === 'ready' ? `${plural(rows.length, 'token')}, ${ORDERS.find((o) => o.id === order)?.meta}` : undefined}
      label="Every token {you ? 'you' : 'it'} traded" columns={COLS} rows={view === 'ready' ? rows : []} rowKey={(t) => t.mint}
      hideOnPhone={['trades', 'bought', 'sold', 'held', 'cost', 'last']} solana="Trades from Solana" attribution={view === 'ready'}
      empty="Adding up the tokens traded."
      onselect={(t, via) => { if (via === 'pointer') router.go(href(t)); }} onopen={(t) => router.go(href(t))}>
      {#snippet cell(c, t)}
        {#if c.key === 'tok'}<a class="tok" href={href(t)} tabindex="-1"><TokenLogo src={t.image_url} sym={sym(t)} size={28} /><span class="tok-w"><b class:mono={!t.symbol}>{sym(t)}</b>{#if t.name && t.name !== t.symbol}<span class="muted tok-n">{t.name}</span>{/if}</span></a>
        {:else if c.key === 'trades'}{num(t.trades)}
        {:else if c.key === 'bought'}{num(t.bought_sol, 2)}
        {:else if c.key === 'sold'}{num(t.sold_sol, 2)}
        {:else if c.key === 'held'}{#if t.held_qty > 0}{t.held_value_sol == null ? 'No price now' : `${num(t.held_value_sol, 2)}${THIN}SOL`}{:else}<span class="muted">None</span>{/if}
        {:else if c.key === 'res'}{#if notCounted(t)}<span class="muted" title="Some arrived by transfer, so Tare knows no cost for them">Not counted</span>{:else}<span class="res" class:up={t.total_sol > 0} class:down={t.total_sol < 0}><Icon name={t.total_sol >= 0 ? 'trending-up' : 'trending-down'} size={14} />{sgn(t.total_sol)}{THIN}SOL</span>{/if}
        {:else if c.key === 'cost'}{#if t.priced}<span class="is-tare">{num(t.cost_sol ?? 0, solD(t.cost_sol ?? 0))}</span>{:else}<span class="muted">Not checked</span>{/if}
        {:else if c.key === 'last'}<span class="muted">{t.last_at ? dayMonth(t.last_at) : ''}</span>
        {:else if c.key === 'go'}<Icon name="chevron-right" size={16} />{/if}
      {/snippet}
      {#snippet foot()}Click a token to see its trades. Made or lost: on sales, plus what is still held at the price now, after fees and tips. Trading cost: slippage, fees and tips of the checked trades.{/snippet}
    </Table>
  {/if}
</Page>

<style>
  .ord { display: flex; align-items: center; gap: 12px; font-size: var(--text-small); }
  .tok { display: inline-flex; align-items: center; gap: 10px; color: inherit; text-decoration: none; min-width: 0; }
  .tok-w { display: flex; flex-direction: column; min-width: 0; line-height: 1.25; }
  .tok-w b { font-weight: 600; }
  .tok-w b.mono { font-weight: 400; }
  .tok-n { font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .res { display: inline-flex; align-items: center; gap: 4px; font-variant-numeric: tabular-nums; }
  .res.up { color: var(--fg-ok, var(--fg)); }
  .res.down { color: var(--fg-danger, var(--fg)); }
  .muted { color: var(--fg-muted); }
</style>
