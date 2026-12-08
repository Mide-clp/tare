<!--
  One token (#/token/{symbol or mint}; swap=<signature>), from the top down:
  - the breadcrumb "Trades › X" (a back link on the phone)
  - the header: logo, symbol, name, short mint with copy, CoinGecko and GeckoTerminal links, Back to all tokens
  - the summary card, shown before any click: your trades, made or lost, trading cost.
    These are the same numbers as the token row on Profit and loss.
  - the price over the period, with the trades on it
  - all trades of the token, newest first. Each opens its panel.
  Backspace goes back to all tokens.
  Reads GET /api/wallets/{id}/summary (the symbol to mint), GET /api/wallets/{id}/pnl (the summary card),
  GET /api/wallets/{id}/tokens/{mint}, and GET /api/wallets/{id}/swaps?mint=.
  For a picked trade, reads GET /api/wallets/{id}/swaps/{sig}.
-->
<script lang="ts">
  import Credit from '../../lib/components/Credit.svelte';
  import ExactLine from '../../lib/components/ExactLine.svelte';
  import { MINUS, pct, solD, THIN, usd } from '../../lib/format';
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../../lib/components/Page.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import TokenLogo from '../../lib/components/TokenLogo.svelte';
  import { getPnl, notCounted, type Tok } from '../money/data';
  import Stage, { type StageTool } from '../../lib/components/Stage.svelte';
  import Table from '../../lib/components/Table.svelte';
  import DetailPanel from '../../lib/components/DetailPanel.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Icon from '../../lib/components/Icon.svelte';
  import PriceChart from './PriceChart.svelte';
  import TokenPanel from './TokenPanel.svelte';
  import { ApiError, type Summary, type Swap, type SwapDetail, type TokenResult, type TokenView } from '../../lib/api';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { router } from '../../lib/router.svelte';
  import { addKeys } from '../../lib/keys.svelte';
  import { num, plural, short, spanDates } from '../../lib/format';
  import { EXACT, exactOf } from '../costs/data';
  import {
    clock, getSummary, getSwapDetail, getSwaps, getToken, periodQuery, screenKey, symOf, whenWords, zoneName,
  } from '../wallet/data';

  // ---- which token: the symbol or mint in the route, resolved through the summary tokens ------------------------
  let sum = $state<Summary | null>(null);
  let sumErr = $state<string | null>(null);
  const arg = $derived(router.route.params[0] ?? '');
  // The page of a token shows the full history of the wallet with it, for any period on the other pages.
  // all=1 gives all stored trades, up to the last read of the report. During a read the counts change, so it asks again.
  function allQuery(w: typeof session.wallet): string {
    if (!w?.window_to) return '';
    const live = w.status !== 'ready' || w.extending;
    return `all=1&to=${encodeURIComponent(new Date(w.window_to).toISOString())}${live ? `&n=${w.swaps_found ?? 0}.${w.swaps_priced ?? 0}` : ''}`;
  }
  $effect(() => {
    const w = session.wallet, q = allQuery(w);
    if (!w) return;
    const ac = new AbortController();
    getSummary(w.id, q, ac.signal).then((s) => { sum = s; sumErr = null; })
      .catch((e) => { if ((e as Error).name !== 'AbortError') sumErr = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.'; });
    return () => ac.abort();
  });
  /** the wallet tokens with trades in the period, the most traded first */
  const traded = $derived((sum?.pnl_by_token ?? []).filter((t): t is TokenResult & { mint: string } => !!t.mint && (t.bought_sol > 0 || t.sold_sol > 0))
    .sort((a, b) => (b.bought_sol + b.sold_sol) - (a.bought_sol + a.sold_sol)));
  const looksLikeMint = (s: string) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(s);
  const mint = $derived.by(() => {
    // with no token asked for: the most traded one with a checked trade, so the page never opens on a wait
    if (!arg) return sum ? ((traded.find((t) => (t.priced ?? 0) > 0) ?? traded[0])?.mint ?? '') : null;
    const bySym = (sum?.pnl_by_token ?? []).filter((t) => t.mint && (t.symbol === arg || symOf(t) === arg));
    if (bySym.length) return bySym[0].mint;
    // a mint, or a symbol or name not in the summary: Tare finds it among the tokens of the report
    return arg;
  });
  const row = $derived((sum?.pnl_by_token ?? []).find((t) => t.mint === mint) ?? null);
  // the summary card: the token row of Profit and loss, with the same numbers
  let pnlRows = $state<Tok[] | null>(null);
  let solNow = $state(0);
  $effect(() => {
    const w = session.wallet, q = allQuery(w);
    if (!w) return;
    const ac = new AbortController();
    getPnl(w.id, q, ac.signal).then((x) => { pnlRows = x.tokens; solNow = x.sol_usd_now; }).catch(() => {});
    return () => ac.abort();
  });
  const pr = $derived(pnlRows?.find((x) => x.mint === (tok?.mint ?? mint)) ?? null);

  // ---- its figures ---------------------------------------------------------------------------------------------
  let tok = $state<TokenView | null>(null);
  let swaps = $state<Swap[]>([]);
  let err = $state<string | null>(null);
  let none = $state(false);
  let busy = $state(true);
  let reload = $state(0);
  $effect(() => {
    const w = session.wallet, m = mint, q = allQuery(w);
    void reload;
    if (!w || m == null) return;
    if (m === '') { busy = false; none = true; tok = null; swaps = []; return; }
    const ac = new AbortController();
    busy = true; err = null; none = false;
    getToken(w.id, m, q, ac.signal)
      .then(async (t) => {
        // the token as Tare found it (a symbol or name in the address gives its mint)
        const s = t.trades > 0 ? await getSwaps(w.id, t.mint, q, ac.signal) : { rows: [] as Swap[] };
        tok = t; swaps = s.rows; busy = false; none = t.trades === 0;
      })
      .catch((e) => {
        if ((e as Error).name === 'AbortError') return;
        busy = false; tok = null; swaps = [];
        if (e instanceof ApiError && e.status === 404) none = true;
        else err = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.';
      });
    return () => ac.abort();
  });

  const view = $derived<'ready' | 'loading' | 'empty' | 'error'>(
    err || (sumErr && !sum) ? 'error' : none ? 'empty' : busy || !tok ? 'loading' : 'ready');
  const named = $derived(!!tok || !!row || (!!arg && !looksLikeMint(arg)));
  /** the readable name of the token: its symbol, else its name, else "Unnamed token Gt9b…EeAp" (never empty) */
  const sym = $derived(tok?.label || (row?.symbol ? symOf(row) : '') || (arg && !looksLikeMint(arg) ? arg : arg ? `Unnamed token ${short(arg)}` : 'this token'));
  const unnamed = $derived(!!tok && !tok.symbol && !tok.name);
  /** all trades of the token, for any period. Shown when none is in the period. */
  const ever = $derived(tok?.ever ?? null);
  /** "JUP trades", or "trades of this token" before its name is known; "trades" when no token is asked for */
  const symTrades = $derived(named ? `${sym} trades` : arg ? 'trades of this token' : 'trades');
  const when = $derived(whenWords(sum?.range ?? null));
  const wallet = $derived(session.wallet);
  // "you" for a wallet the person pasted or saved; "this wallet" on a share link
  const you = $derived(!!wallet?.yours && !session.shared);
  /** "Your trades" on your own wallet, "This wallet’s trades" on any other (UI.who) */
  const yw = (x: string) => (you ? x : x.replace(/^Your /, 'This wallet’s ').replace(/\byour\b/g, 'its'));

  // ---- the picked trade, its range and its detail ---------------------------------------------------------------
  const q0 = router.route.query;
  let picked = $state<string | null>(q0.get('swap'));
  let sheet = $state(false);
  /** the chart span in days: the shortest span that holds all trades of the token, up to the full period */
  const range = 30;
  // the chart covers the full life of the token in this wallet: from a day before its first trade to the last read
  const chartFrom = $derived.by(() => {
    const first = swaps.length ? Math.min(...swaps.map((x) => +new Date(x.at))) : null;
    return first ? new Date(first - 864e5).toISOString() : (sum?.range.from ?? '');
  });
  const sel = $derived(swaps.find((s) => s.signature === picked) ?? null);
  // A link to one trade (#/token/X?swap=…) opens its sheet on the phone after the trades load.
  let linked = false;
  $effect(() => {
    if (linked || !sel) return;
    linked = true;
    if (!matchMedia('(width >= 1024px)').matches) untrack(() => (sheet = true));
  });
  let detail = $state<SwapDetail | null>(null);
  let detailBusy = $state(false);
  $effect(() => {
    const w = session.wallet, s = sel;
    detail = null;
    if (!w || !s) return;
    const ac = new AbortController();
    detailBusy = true;
    getSwapDetail(w.id, s.signature, ac.signal).then((d) => { detail = d; detailBusy = false; }).catch(() => { detailBusy = false; });
    return () => ac.abort();
  });
  $effect(() => { const q = { swap: picked, range: null }; untrack(() => router.setQuery(q)); });
  // a new token clears the picked trade
  let lastMint: string | null | undefined = undefined;
  $effect(() => { const m = mint; untrack(() => { if (lastMint && m && m !== lastMint) { picked = null; } if (m) lastMint = m; }); });

  function pick(sig: string | null, via: 'pointer' | 'key' = 'pointer') { picked = sig; if (sig && via === 'pointer') sheet = true; }
  function moment() { if (sel && sel.status === 'priced') router.go(`#/costs?swap=${encodeURIComponent(sel.signature)}&close=1`); }
  /** newest first, as in the table. Step +1 goes to an older trade. */
  function step(d: number) {
    if (!swaps.length) return;
    const i = sel ? swaps.indexOf(sel) : d > 0 ? -1 : swaps.length;
    pick(swaps[Math.max(0, Math.min(swaps.length - 1, i + d))].signature, 'key');
  }

  // the moment of the picked trade, at the top right of the well
  const tools = $derived<StageTool[]>(view !== 'ready' || !sum ? [] : [
    { key: 'moment', icon: 'zoom-in', label: 'See the moment of this trade', keys: 'C', disabled: !sel || sel.status !== 'priced', onclick: moment },
  ]);

  // ---- the summary ------------------------------------------------------------------------------------------
  const t = $derived(tok?.totals ?? null);
  const sgn = (v: number) => `${v > 0 ? '+' : v < 0 ? MINUS : ''}${num(Math.abs(v), solD(v))}`;
  const made = (v: number) => (v >= 0 ? 'made' : 'lost');
  const theMint = $derived(tok?.mint ?? (mint && looksLikeMint(mint) ? mint : ''));
  const gtHref = $derived(tok?.links.geckoterminal ?? (theMint ? `https://www.geckoterminal.com/solana/tokens/${theMint}` : ''));
  const cgHref = $derived(pr?.coin_id ? `https://www.coingecko.com/en/coins/${encodeURIComponent(pr.coin_id)}` : '');
  let copied = $state(false);
  function copyMint() { if (!theMint) return; void navigator.clipboard?.writeText(theMint).then(() => { copied = true; setTimeout(() => (copied = false), 1500); }); }

  // ---- the table -----------------------------------------------------------------------------------------------
  const COLS = [
    { key: 'when', label: 'When', width: '116px' },
    { key: 'side', label: 'Trade', width: '64px' },
    { key: 'size', label: 'Size', align: 'right' as const, figure: true, width: '96px' },
    { key: 'cost', label: 'Cost', align: 'right' as const, figure: true, width: '104px' },
    { key: 'pct', label: '% of trade', align: 'right' as const, figure: true, width: '92px' },
    { key: 'sure', label: 'How sure', width: '128px' },
    { key: 'after', label: '2 hours later', align: 'right' as const, figure: true, width: '104px' },
  ];
  // the market price move in the 2 hours after a trade. It goes from the market price of the trade (else its own price)
  // to the pool close in the hour that ends nearest to 2 hours later. null when that hour is not known yet.
  const hourly = $derived(new Map((tok?.series ?? []).map((p) => [+new Date(p.at), p.price_sol])));
  const H = 3600e3;
  function after2h(r: Swap): number | null {
    if (r.price_unit !== 'SOL') return null;
    const base = r.fair_price ?? r.swap_price;
    if (!base || base <= 0) return null;
    const t = +new Date(r.at) + 2 * H;
    if (t > Date.now()) return null;
    const h = Math.floor(t / H) * H;
    const end = hourly.get(t - h >= H / 2 ? h : h - H);
    return end && end > 0 ? (end - base) / base : null;
  }
  // a buy went well when the price rose after it; a sell went well when the price fell
  const yourWay = (r: Swap, m: number) => (r.side === 'buy' ? m > 0 : m < 0);

  // ---- keys (in the tooltips, and in the keys sheet while this page is open) ----------------------------------
  $effect(() => addKeys('Your trades in one token', [
    { label: 'Older or newer trade', keys: ['←', '→'] },
    { label: 'Back to all tokens', keys: ['backspace'] },
    { label: 'See the moment of the picked trade', keys: ['c', 'enter'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    const k = e.key;
    if (k === 'ArrowRight') { step(-1); e.preventDefault(); }
    else if (k === 'ArrowLeft') { step(1); e.preventDefault(); }
    else if (k === 'c' || k === 'C' || (k === 'Enter' && !(e.target as HTMLElement)?.closest('a, button, [role="button"], summary'))) moment();
    else if (k === 'Backspace') { router.go('#/token'); e.preventDefault(); }
    else if (k === 'Escape') { picked = null; sheet = false; }
  }
  /** The trades shown, counted by the exactness of their market price. */
  const exactCount = $derived.by(() => {
    const n: Partial<Record<'second' | 'minute' | 'hour' | 'day', number>> = {};
    for (const r of swaps) { const e = exactOf(r); if (e) n[e] = (n[e] ?? 0) + 1; }
    return n;
  });
  /** the move on the chart: the price of the last trade against the first, in the unit of most trades */
  const movePct = $derived.by(() => {
    const n = new Map<string, number>();
    for (const x of swaps) if (x.swap_price) n.set(x.price_unit, (n.get(x.price_unit) ?? 0) + 1);
    const unit = [...n.entries()].sort((a, b) => b[1] - a[1])[0]?.[0];
    const xs = swaps.filter((x) => x.swap_price && x.price_unit === unit).sort((a, b) => +new Date(a.at) - +new Date(b.at));
    if (xs.length < 2 || +new Date(xs[xs.length - 1].at) - +new Date(xs[0].at) < 5 * 60e3) return null;
    return (xs[xs.length - 1].swap_price! / xs[0].swap_price! - 1) * 100;
  });
</script>

<svelte:window onkeydown={onkey} />


{#snippet panel()}
  <DetailPanel kind={sel ? clock(sel.at) : yw(`Your ${symTrades}`)} bind:open={sheet} onclose={() => (sheet = false)}>
    <TokenPanel {view} {tok} {sym} {sel} {detail} {detailBusy} {when} error={err ?? sumErr} onretry={() => (reload += 1)} onmoment={moment} {you} />
  </DetailPanel>
{/snippet}

<Page aside={view === 'empty' ? undefined : panel}>
  {#snippet lede()}
    <nav class="crumb" aria-label="Breadcrumb">
      <a class="crumb-desk" href="#/token">Trades</a><span class="crumb-desk crumb-sep" aria-hidden="true">›</span><span class="crumb-desk" aria-current="page">{sym}</span>
      <a class="crumb-hand" href="#/token"><Icon name="chevron-left" size={16} />All tokens</a>
    </nav>
    {#if view !== 'empty' || tok}
      <header class="tk-head">
        <TokenLogo src={pr?.image_url} {sym} size={48} />
        <div class="tk-id">
          <h1 class="tk-name"><span class="tk-sym">{sym}</span>{#if tok?.name && tok.name !== sym}<span class="tk-full">{tok.name}</span>{/if}</h1>
          {#if theMint}
            <p class="tk-links">
              {#if !unnamed}<span class="mono" title={theMint}>{short(theMint)}</span>{/if}
              <button type="button" class="tk-copy" onclick={copyMint} aria-label="Copy the token address" title={copied ? 'Copied' : 'Copy the token address'}><Icon name={copied ? 'check' : 'link'} size={14} /></button>
              {#if cgHref}<a class="lnk" href={cgHref} target="_blank" rel="noopener noreferrer">CoinGecko ↗</a>{/if}
              <a class="lnk" href={gtHref} target="_blank" rel="noopener noreferrer">GeckoTerminal ↗</a>
            </p>
          {/if}
        </div>
        <div class="tk-back"><Button variant="neutral" href="#/token">Back to all tokens</Button></div>
      </header>
      <p class="tk-all"><Icon name="clock" size={14} />All {you ? 'your' : 'its'} trades of {sym}{#if ever?.first_at && ever.last_at}, {spanDates(ever.first_at, ever.last_at)}{/if}. The period on other pages does not apply here.</p>
      {#if tok?.reading_back}<p class="tk-all tk-reading" role="status"><span class="ring" aria-hidden="true"></span>Reading {you ? 'your' : 'its'} older trades of {sym}. The numbers fill in as they come.</p>{/if}
    {/if}
  {/snippet}

  {#snippet top()}
    {#if view === 'empty'}
      <section class="card card-pad none-card" aria-label="No trades">
        <p>{you ? 'You' : 'This wallet'} made no trades of {sym} that Tare has read.</p>
        <Button variant="primary" href="#/token">Back to all tokens</Button>
      </section>
    {:else if view === 'error'}
      <div class="card card-pad"><div class="err"><p class="err-t"><Icon name="circle-alert" size={16} />Tare could not load these trades</p><p>{err ?? sumErr}</p><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div></div>
    {:else}
      <section class="card tk-sum" aria-label="{sym} {when}">
        <div class="ts-col">
          <h2 class="ts-h">{you ? 'Your trades' : 'Its trades'}</h2>
          <p class="ts-big">{tok ? plural(tok.trades, 'trade') : ''}</p>
          <dl class="ts-rows">
            <div><dt>Bought</dt><dd>{pr ? `${num(pr.bought_sol, 2)}${THIN}SOL` : ''}</dd></div>
            <div><dt>Sold</dt><dd>{pr ? `${num(pr.sold_sol, 2)}${THIN}SOL` : ''}</dd></div>
            <div><dt>Still held, at the price now</dt><dd>{#if pr}{pr.held_qty > 0 ? (pr.held_value_sol == null ? 'No price now' : `${num(pr.held_value_sol, 2)}${THIN}SOL`) : 'None'}{/if}</dd></div>
          </dl>
        </div>
        <div class="ts-col">
          <h2 class="ts-h">Made or lost</h2>
          {#if pr && notCounted(pr)}
            <p class="ts-big">Not counted</p>
            <dl class="ts-rows"><div><dt>Why</dt><dd>Some arrived by transfer, so Tare knows no cost for them</dd></div></dl>
          {:else if pr}
            <p class="ts-big"><span class="res" class:up={pr.total_sol > 0} class:down={pr.total_sol < 0}><Icon name={pr.total_sol >= 0 ? 'trending-up' : 'trending-down'} size={18} />{sgn(pr.total_sol)}{THIN}SOL {made(pr.total_sol)}</span>{#if solNow > 0}<span class="ts-usd">{usd(Math.abs(pr.total_usd))}</span>{/if}</p>
            <dl class="ts-rows">
              <div><dt>On what {you ? 'you' : 'it'} sold</dt><dd>{sgn(pr.realised_sol)}{THIN}SOL</dd></div>
              <div><dt>On what {you ? 'you' : 'it'} still hold{you ? '' : 's'}</dt><dd>{pr.held_qty > 0 ? (pr.unrealised_sol == null ? 'No price now' : `${sgn(pr.unrealised_sol)}${THIN}SOL`) : 'Nothing held'}</dd></div>
            </dl>
          {:else}<p class="ts-big muted">Adding up</p>{/if}
        </div>
        <div class="ts-col">
          <h2 class="ts-h">Trading cost</h2>
          <p class="ts-big is-tare">{t ? `${num(t.cost_sol, solD(t.cost_sol))}${THIN}SOL` : ''}</p>
          <dl class="ts-rows">
            <div><dt>All trades together, as a share of the SOL</dt><dd>{t?.cost_bps == null ? 'Not checked' : pct(t.cost_bps)}</dd></div>
            {#if t && t.priced < t.swaps}<div><dt>Trades with a known cost</dt><dd>{num(t.priced)} of {num(t.swaps)}</dd></div>{/if}
            <div><dt>First trade</dt><dd>{tok ? clock(tok.first_at) : ''}</dd></div>
            <div><dt>Last trade</dt><dd>{tok ? clock(tok.last_at) : ''}</dd></div>
          </dl>
        </div>
      </section>
    {/if}
  {/snippet}

  {#if view !== 'empty' && view !== 'error'}
  <div class="st-h"><h2 class="st-t">{sym}’s price, with {you ? 'your' : 'its'} trades</h2><span class="st-m">Since {you ? 'your' : 'its'} first trade of it, hour by hour</span></div>
  <Stage label="{sym}’s price, with {you ? 'your' : 'its'} trades" {tools}
    hint={view === 'ready' && !picked ? 'Click a dot to see that trade' : undefined}
    step={{ label: view !== 'ready' || !swaps.length ? null : sel ? `Trade ${swaps.length - swaps.indexOf(sel)} of ${swaps.length}` : plural(swaps.length, 'trade'), noun: 'trade', prev: () => step(1), next: () => step(-1) }}>
    {#snippet children()}
      {#if view === 'loading'}
        <p class="wait">{yw('Your trades show here once they are checked.')}<span class="ring" role="img" aria-label="Still checking"></span></p>
      {:else if sum}
        <PriceChart {swaps} series={tok?.series ?? []} from={chartFrom} to={sum.range.to} {range} {picked} onpick={(s) => pick(s)} {sym} inkKey="token" />
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if view === 'loading'}{yw('Your trades show on the chart once they are checked.')}
      {:else}<span class="lg"><i class="is-buy"></i>{you ? 'Your buys' : 'Its buys'}<HelpMark label="Your buys" kind="legend" /></span><span class="lg"><i class="is-sell"></i>{you ? 'Your sells' : 'Its sells'}<HelpMark label="Your sells" kind="legend" /></span>{#if movePct != null}<span class="no-hand">From {you ? 'your' : 'its'} first trade to {you ? 'your' : 'its'} last, the price {you ? 'you' : 'it'} got {movePct >= 0 ? 'rose' : 'fell'} {num(Math.abs(movePct), Math.abs(movePct) < 10 ? 1 : 0)}%.</span>{/if}{' '}<Credit />{/if}
    {/snippet}
  </Stage>

  <ExactLine exact={exactCount} />
  <Table title="Every {sym} trade" help="Your token trades" meta={`Newest first, times in your time zone (${zoneName()})`} label="Every {sym} trade" columns={COLS} rows={view === 'ready' ? swaps : []} rowKey={(r) => String(r.id)} selected={sel ? String(sel.id) : null}
    hideOnPhone={['size', 'cost', 'sure', 'after']} solana="Trades from Solana" attribution={view === 'ready'}
    empty={view === 'loading' ? 'Checking the trades.' : `No ${symTrades} yet.`}
    onselect={(r, via) => pick(r.signature, via)} onopen={(r) => { pick(r.signature); moment(); }}>
    {#snippet cell(c, r)}
      {#if c.key === 'when'}{clock(r.at)}
      {:else if c.key === 'side'}{r.side === 'buy' ? 'Buy' : 'Sell'}
      {:else if c.key === 'size'}{r.size_sol == null ? '' : `${num(r.size_sol, 2)} SOL`}
      {:else if c.key === 'cost'}{#if r.status !== 'priced'}<span class="muted">Could not be checked</span>{:else}<span class="is-tare">{num(r.cost_sol, solD(r.cost_sol))} SOL</span>{/if}
      {:else if c.key === 'pct'}{r.status === 'priced' && r.cost_bps != null ? pct(r.cost_bps) : ''}
      {:else if c.key === 'sure'}{@const e = exactOf(r)}{#if e}<span title={EXACT[e].why}><StateChip tone={EXACT[e].tone} icon={EXACT[e].icon}>{EXACT[e].word}</StateChip></span>{/if}
      {:else if c.key === 'after'}{@const m = after2h(r)}{#if m == null}<span class="muted">Not known</span>{:else}<span class="aft" class:is-way={yourWay(r, m)}><Icon name={m >= 0 ? 'trending-up' : 'trending-down'} size={12} />{m >= 0 ? '+' : MINUS}{num(Math.abs(m) * 100, Math.abs(m) < 0.1 ? 1 : 0)}%</span>{/if}{/if}
    {/snippet}
    {#snippet foot()}{view === 'ready' ? 'Click a row to see that trade. 2 hours later is how the market price moved after it.' : ''}{/snippet}
  </Table>
  {/if}
</Page>

<style>
  .tk-reading { color: var(--fg); }

  .tk-all { display: flex; align-items: center; gap: 6px; margin: 8px 0 0; font-size: var(--text-small); color: var(--fg-muted); }

  .st-h { display: flex; align-items: baseline; justify-content: space-between; gap: 4px 16px; flex-wrap: wrap; margin-bottom: -8px; }
  .st-t { margin: 0; font: 600 var(--text-body)/1.3 var(--font-sans); }
  .st-m { font-size: var(--text-small); color: var(--fg-muted); }
  .aft { display: inline-flex; align-items: center; gap: 4px; }
  .aft :global(.ic) { color: var(--fg-muted); }
  .aft.is-way { color: var(--fg-ok, var(--ok)); }

  .crumb { display: flex; align-items: center; gap: 8px; margin: 0 0 12px; font-size: var(--text-small); color: var(--fg-muted); }
  .crumb a { color: inherit; }
  .crumb-hand { display: none; }
  .crumb-sep { color: var(--fg-faint, var(--fg-muted)); }
  .tk-head { display: flex; align-items: center; gap: 14px; margin: 0 0 4px; }
  .tk-id { min-width: 0; flex: 1; }
  .tk-name { display: flex; align-items: baseline; gap: 10px; margin: 0; flex-wrap: wrap; }
  .tk-sym { font: 600 28px/1.2 var(--font-sans); }
  .tk-full { font-size: 18px; font-weight: 400; color: var(--fg-muted); }
  .tk-links { display: flex; align-items: center; gap: 10px; margin: 4px 0 0; font-size: var(--text-small); color: var(--fg-muted); flex-wrap: wrap; }
  .tk-copy { display: inline-flex; padding: 4px; border: 0; background: none; color: inherit; cursor: pointer; border-radius: 4px; }
  .tk-copy:hover { background: var(--bg-sunk); }
  .tk-sum { display: grid; grid-template-columns: repeat(3, 1fr); padding: 0; }
  .ts-col { padding: 16px 20px; }
  .ts-col + .ts-col { border-left: 1px solid var(--border-subtle); }
  .ts-h { margin: 0 0 6px; font-size: var(--text-small); font-weight: 600; color: var(--fg-muted); }
  .ts-big { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; margin: 0 0 10px; font: 600 22px/1.25 var(--font-sans); font-variant-numeric: tabular-nums; }
  .ts-usd { font-size: var(--text-small); font-weight: 400; color: var(--fg-muted); }
  .ts-rows { display: grid; gap: 4px; margin: 0; font-size: var(--text-small); }
  .ts-rows div { display: flex; justify-content: space-between; gap: 12px; }
  .ts-rows dt { color: var(--fg-muted); }
  .ts-rows dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .res { display: inline-flex; align-items: center; gap: 6px; }
  .res.up { color: var(--fg-ok, var(--fg)); }
  .res.down { color: var(--fg-danger, var(--fg)); }
  .muted { color: var(--fg-muted); }
  @media (width < 900px) { .tk-sum { grid-template-columns: 1fr; } .ts-col + .ts-col { border-left: 0; border-top: 1px solid var(--border-subtle); } }
  @media (width < 1024px) {
    .crumb-desk { display: none; }
    .crumb-hand { display: inline-flex; align-items: center; gap: 4px; min-height: 44px; }
    .tk-back { display: none; }
    .tk-head :global(.tl) { width: 40px !important; height: 40px !important; }
  }
  .wait { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; gap: 10px; margin: 0; padding: 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .none-card { display: flex; align-items: center; justify-content: space-between; gap: 12px 24px; flex-wrap: wrap; }
  .none-card p { margin: 0; }
  @media (width < 1024px) { .none-card :global(.btn-wrap), .none-card :global(.btn) { width: 100%; } }
  .lg { display: inline-flex; align-items: center; gap: 6px; margin-right: 14px; white-space: nowrap; }
  .lg i { display: inline-block; width: 10px; height: 10px; border-radius: 50%; }
  .lg .is-buy { background: var(--fg); }
  .lg .is-sell { box-shadow: inset 0 0 0 2px var(--fg); }
</style>
