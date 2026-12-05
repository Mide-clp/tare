<!--
  One token (#/token/{symbol or mint}; swap=<signature>, range=1|7|30). HANDOFF section 5 and the prototype's
  js/screens/token.js: one verdict (what your trades of the token cost, and how its market price moved over them),
  the cost card with its split and "Plan your next X trade", the stage (your trades at the price each got, one tab
  per token), the table of the token's trades and the detail panel.
  Reads GET /api/wallets/{id}/summary (pnl_by_token: the symbol to mint, and the tabs), GET /api/wallets/{id}/tokens/
  {mint}, GET /api/wallets/{id}/swaps?mint= and, for a picked trade, GET /api/wallets/{id}/swaps/{sig}.
-->
<script lang="ts">
  import { pct, solD, walletName } from '../lib/format';
  import { untrack } from 'svelte';
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import HelpMark from '../lib/components/HelpMark.svelte';
  import CostCard, { type CostPart } from '../lib/components/CostCard.svelte';
  import Stage, { type StageTool } from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import PriceChart from './token/PriceChart.svelte';
  import TokenPanel from './token/TokenPanel.svelte';
  import { ApiError, type Summary, type Swap, type SwapDetail, type TokenResult, type TokenView } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { dayMonth, num, plural, short, sure, windowWords } from '../lib/format';
  import { periodRange } from './figures';
  import { periodWords, appOf, DIRECT_HOVER } from './costs/data';
  import {
    clock, getSummary, getSwapDetail, getSwaps, getToken, periodQuery, screenKey, symOf, tokenHref, whenWords,
  } from './wallet/data';

  // ---- which token: the route's symbol or mint, resolved through the summary's tokens --------------------------
  let sum = $state<Summary | null>(null);
  let sumErr = $state<string | null>(null);
  const arg = $derived(router.route.params[0] ?? '');
  $effect(() => {
    const w = session.wallet, q = periodQuery(w, shell.period);
    if (!w) return;
    const ac = new AbortController();
    getSummary(w.id, q, ac.signal).then((s) => { sum = s; sumErr = null; })
      .catch((e) => { if ((e as Error).name !== 'AbortError') sumErr = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.'; });
    return () => ac.abort();
  });
  /** the wallet's tokens with trades in the period, the most traded first */
  const traded = $derived((sum?.pnl_by_token ?? []).filter((t): t is TokenResult & { mint: string } => !!t.mint && (t.bought_sol > 0 || t.sold_sol > 0))
    .sort((a, b) => (b.bought_sol + b.sold_sol) - (a.bought_sol + a.sold_sol)));
  const looksLikeMint = (s: string) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(s);
  const mint = $derived.by(() => {
    if (!arg) return traded[0]?.mint ?? null;
    const bySym = (sum?.pnl_by_token ?? []).filter((t) => t.mint && (t.symbol === arg || symOf(t) === arg));
    if (bySym.length) return bySym[0].mint;
    if (looksLikeMint(arg)) return arg;
    return sum ? '' : null; // '' = the summary has no such token
  });
  const row = $derived((sum?.pnl_by_token ?? []).find((t) => t.mint === mint) ?? null);

  // ---- its figures ---------------------------------------------------------------------------------------------
  let tok = $state<TokenView | null>(null);
  let swaps = $state<Swap[]>([]);
  let err = $state<string | null>(null);
  let none = $state(false);
  let busy = $state(true);
  let reload = $state(0);
  $effect(() => {
    const w = session.wallet, m = mint, q = periodQuery(w, shell.period);
    void reload;
    if (!w || m == null) return;
    if (m === '') { busy = false; none = true; tok = null; swaps = []; return; }
    const ac = new AbortController();
    busy = true; err = null; none = false;
    Promise.all([getToken(w.id, m, q, ac.signal), getSwaps(w.id, m, q, ac.signal)])
      .then(([t, s]) => { tok = t; swaps = s.rows; busy = false; })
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
  const sym = $derived(tok ? symOf(tok) : row ? symOf(row) : arg && !looksLikeMint(arg) ? arg : 'this token');
  const when = $derived(whenWords(sum?.range ?? null));
  const wallet = $derived(session.wallet);
  // "you" for a wallet the person pasted or saved; "this wallet" on the sample and a share link (UI.who, HANDOFF item 7)
  const you = $derived(!!wallet?.yours && !wallet?.demo && !session.shared);
  /** "Your trades" on your own wallet, "This wallet’s trades" on any other (UI.who) */
  const yw = (x: string) => (you ? x : x.replace(/^Your /, 'This wallet’s ').replace(/\byour\b/g, 'its'));
  const kicker = $derived([wallet ? walletName(wallet) : null, sum?.range ? periodRange(shell.period, sum.range.from, sum.range.to) : wallet ? windowWords(wallet.window_from, wallet.window_to) : null, sym]);
  const planHref = $derived(mint ? `#/planner?token=${encodeURIComponent(mint)}` : '#/planner');

  // ---- the picked trade, its range and its detail ---------------------------------------------------------------
  const q0 = router.route.query;
  let picked = $state<string | null>(q0.get('swap'));
  let rangeSet = $state<number | null>([1, 7, 30].includes(Number(q0.get('range'))) ? Number(q0.get('range')) : null);
  let sheet = $state(false);
  /** the shortest view that holds every trade of the token, unless one was chosen */
  const range = $derived.by(() => {
    if (rangeSet) return rangeSet;
    if (!tok) return 30;
    const span = +new Date(tok.last_at) - +new Date(tok.first_at);
    return span < 0.9 * 864e5 ? 1 : span < 6.5 * 864e5 ? 7 : 30;
  });
  const sel = $derived(swaps.find((s) => s.signature === picked) ?? null);
  // A link to one trade (#/token/X?swap=…) opens its sheet on the phone once the trades are in (HANDOFF 5 Dec, item 19).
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
  $effect(() => { const q = { swap: picked, range: rangeSet }; untrack(() => router.setQuery(q)); });
  // a new token clears the picked trade
  let lastMint: string | null | undefined = undefined;
  $effect(() => { const m = mint; untrack(() => { if (lastMint && m && m !== lastMint) { picked = null; rangeSet = null; } if (m) lastMint = m; }); });

  function pick(sig: string | null, via: 'pointer' | 'key' = 'pointer') { picked = sig; if (sig && via === 'pointer') sheet = true; }
  function moment() { if (sel && sel.status === 'priced') router.go(`#/costs?swap=${encodeURIComponent(sel.signature)}&close=1`); }
  /** newest first, as the table lists them: step +1 goes to an older trade */
  function step(d: number) {
    if (!swaps.length) return;
    const i = sel ? swaps.indexOf(sel) : d > 0 ? -1 : swaps.length;
    pick(swaps[Math.max(0, Math.min(swaps.length - 1, i + d))].signature, 'key');
  }

  // the range (1 d, 7 d, 30 d; [ and ]) and the moment of the picked trade, at the well's top right
  const RANGES = [[1, 'day', '['], [7, 'week', undefined], [30, 'month', ']']] as const;
  const tools = $derived<StageTool[]>(view !== 'ready' || !sum ? [] : [
    ...RANGES.map(([d, word, keys]): StageTool => ({ key: `r${d}`, text: `${d} d`, label: `Show the last ${word}`, keys, pressed: range === d, onclick: () => (rangeSet = d) })),
    { sep: true, key: 's1' },
    { key: 'moment', icon: 'zoom-in', label: 'See the moment of this trade', keys: 'C', disabled: !sel || sel.status !== 'priced', onclick: moment },
  ]);

  // ---- the verdict and the card --------------------------------------------------------------------------------
  const t = $derived(tok?.totals ?? null);
  const parts = $derived.by<CostPart[]>(() => {
    if (!t || view !== 'ready' || !t.priced) return [];
    // CostCard names the parts and prints them at the total's decimals ("under 0.01" for a trace).
    const part = (key: 'impact' | 'timing' | 'joined' | 'fees', value: number): CostPart => ({ key, value });
    if (t.impact_timing_joined_sol > 0)
      return [part('joined', t.impact_sol + t.timing_sol + t.impact_timing_joined_sol), part('fees', t.fees_sol)];
    return [part('impact', t.impact_sol), part('timing', t.timing_sol), part('fees', t.fees_sol)];
  });
  // the split under the figure (critique round 7): worse prices against fees and tips, the two adding to the figure
  const splitWords = $derived.by(() => {
    if (view !== 'ready' || !t || !t.priced || !(t.cost_sol > 0)) return '';
    const d = solD(t.cost_sol), f = 10 ** d;
    const fees = Math.round(t.fees_sol * f) / f, price = Math.round(t.cost_sol * f) / f - fees;
    if (price <= 0 || fees <= 0) return '';
    return `${num(price, d)} SOL because ${you ? 'you' : 'it'} got worse prices than other traders. ${num(fees, d)} SOL on fees and tips.`;
  });
  const cardSub = $derived(view === 'ready' && t ? [t.cost_bps == null ? 'Could not be checked' : `${pct(t.cost_bps)} of the SOL ${you ? 'you' : 'it'} traded`, plural(t.swaps, 'trade')]
    : view === 'empty' ? [`No ${sym} trades ${when}`] : view === 'loading' ? ['Still checking'] : ['Tare could not work this out']);

  // ---- tabs: the most traded tokens (1 to 8), and this one ------------------------------------------------------
  const tabs = $derived.by(() => {
    const top = traded.slice(0, 8);
    if (mint && !top.some((x) => x.mint === mint) && row) top.push(row as TokenResult & { mint: string });
    return top.map((x) => ({ key: x.mint, label: symOf(x) }));
  });
  function setTab(k: string) {
    const x = (sum?.pnl_by_token ?? []).find((y) => y.mint === k);
    if (x && k !== mint) router.go(tokenHref(x, sum!.pnl_by_token));
  }

  // ---- the table -----------------------------------------------------------------------------------------------
  const COLS = [
    { key: 'when', label: 'When', width: '116px' },
    { key: 'side', label: 'Trade', width: '64px' },
    { key: 'size', label: 'Size', align: 'right' as const, figure: true, width: '96px' },
    { key: 'app', label: 'Trading app', width: '136px' },
    { key: 'cost', label: 'Cost', align: 'right' as const, figure: true, width: '104px' },
    { key: 'pct', label: '% of trade', align: 'right' as const, figure: true, width: '92px' },
    { key: 'gap', label: '' },
    { key: 'sure', label: 'How sure', width: '128px' },
  ];
  const tone = (g: string | null) => (g === 'A' ? 'ok' : g === 'B' ? 'muted' : 'warning') as 'ok' | 'muted' | 'warning';

  // ---- keys (in the tooltips, and in the keys sheet while this page is open) ----------------------------------
  $effect(() => addKeys('Your trades in one token', [
    { label: 'Older or newer trade', keys: ['←', '→'] },
    { label: 'Shorter or longer view', keys: ['[', ']'] },
    { label: 'See the moment of the picked trade', keys: ['c', 'enter'] },
    { label: 'A token above the chart, by its place, 1 to 9', keys: ['1'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    const k = e.key;
    if (k === 'ArrowRight') { step(-1); e.preventDefault(); }
    else if (k === 'ArrowLeft') { step(1); e.preventDefault(); }
    else if (k === '[') rangeSet = range === 30 ? 7 : 1;
    else if (k === ']') rangeSet = range === 1 ? 7 : 30;
    else if (k === 'c' || k === 'C' || (k === 'Enter' && !(e.target as HTMLElement)?.closest('a, button, [role="button"], summary'))) moment();
    else if (k >= '1' && k <= '9' && tabs[+k - 1]) setTab(tabs[+k - 1].key);
    else if (k === 'Escape') { picked = null; sheet = false; }
  }
</script>

<svelte:window onkeydown={onkey} />

{#snippet splitFoot()}<span class="split-l">{splitWords}</span>{/snippet}

{#snippet panel()}
  <DetailPanel kind={sel ? `${clock(sel.at)} UTC` : yw(`Your ${sym} trades`)} bind:open={sheet} onclose={() => (sheet = false)}>
    <TokenPanel {view} {tok} {sym} {sel} {detail} {detailBusy} {when} error={err ?? sumErr} onretry={() => (reload += 1)} onmoment={moment} {you} />
  </DetailPanel>
{/snippet}

<Page aside={view === 'empty' ? undefined : panel}>
  {#snippet lede()}
    <Lede {kicker}>
      {#if view === 'loading'}{yw(`Checking your ${sym} trades.`)}{#if swaps.length}{' '}<span class="plain"><Fig value={swaps.length} d={0} /></span> are found; their costs are still being worked out.{/if}
      {:else if view === 'empty'}{you ? 'You' : 'This wallet'} made no {sym} trades {shell.period === 'month' ? when : periodWords(shell.period)}.
      {:else if view === 'error'}{err ?? sumErr}
      {:else if t}Trading {sym} cost {you ? 'you' : 'this wallet'} <Fig>{num(t.cost_sol, solD(t.cost_sol))} SOL</Fig> on {plural(t.swaps, 'trade')}{#if t.cost_bps != null}, {pct(t.cost_bps, true)} of the SOL {you ? 'you' : 'it'} traded{/if}.{#if tok?.price_move}{' '}{sym}’s price {tok.price_move.pct >= 0 ? 'rose' : 'fell'} {num(Math.abs(tok.price_move.pct), Math.abs(tok.price_move.pct) < 10 ? 1 : 0)}% {dayMonth(tok.price_move.from) === dayMonth(tok.price_move.to) ? `on ${dayMonth(tok.price_move.from)}` : `from ${dayMonth(tok.price_move.from)} to ${dayMonth(tok.price_move.to)}`}.{/if}
      {/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'empty'}
      <!-- nothing traded in the period: no figure and no chart, one action (product review 10) -->
      <section class="card card-pad none-card" aria-label="What to do next">
        {#if shell.period !== 'month'}<p>The last month may have {sym} trades to show.</p><Button variant="primary" onclick={() => (shell.period = 'month')}>See the last month</Button>
        {:else}<p>Pick another token, or see what this wallet made on the buys it has since sold.</p><Button variant="primary" glyph="arrow-right" href="#/review">See the review</Button>{/if}
      </section>
    {:else}
    <CostCard label="What these trades cost" value={view === 'ready' && t ? t.cost_sol : null} d={solD(t?.cost_sol)} sub={cardSub} {parts} its={!you} subject={mint} foot={splitWords ? splitFoot : undefined}>
      {#snippet action()}
        {#if view === 'ready'}<Button variant="primary" glyph="arrow-right" href={planHref}>Plan the next {sym} trade</Button>
        {:else if view === 'error'}<Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button>{/if}
      {/snippet}
    </CostCard>
    {/if}
  {/snippet}

  {#if view !== 'empty'}
  <Stage label={yw('Your trades of the token at the price each got')} tabs={tabs} bind:tab={() => mint ?? '', setTab} {tools}
    hint={view === 'ready' && !picked ? 'Click a dot to see that trade' : undefined}
    step={{ label: view !== 'ready' || !swaps.length ? null : sel ? `Trade ${swaps.length - swaps.indexOf(sel)} of ${swaps.length}` : plural(swaps.length, 'trade'), noun: 'trade', prev: () => step(1), next: () => step(-1) }}>
    {#snippet children()}
      {#if view === 'error'}
        <div class="pad"><div class="err"><p class="err-t"><Icon name="circle-alert" size={16} />Tare could not load these trades</p><p>{err ?? sumErr}</p><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div></div>
      {:else if view === 'loading'}
        <p class="wait">{yw('Your trades show here once they are checked.')}<span class="ring" role="img" aria-label="Still checking"></span></p>
      {:else if !sum}
        <p class="wait">When this wallet trades {sym}, each trade shows here at the moment it was made.</p>
      {:else}
        <PriceChart {swaps} from={sum.range.from} to={sum.range.to} {range} {picked} onpick={(s) => pick(s)} {sym} inkKey="token" />
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if view === 'error'}Nothing is shown rather than a guess. Try again.
      {:else if view === 'loading'}{yw('Your trades show on the chart once they are checked.')}
      {:else}<span class="lg"><i class="is-buy"></i>{you ? 'Your buys' : 'Its buys'}<HelpMark label="Your buys" kind="legend" /></span><span class="lg"><i class="is-sell"></i>{you ? 'Your sells' : 'Its sells'}<HelpMark label="Your sells" kind="legend" /></span><span class="no-hand">{yw('Each dot is one of your trades, at the price it got.')} 0% is the price of the first trade shown. </span><CoinGeckoAttribution variant="compact" />{/if}
    {/snippet}
  </Stage>

  <Table title={yw(`Your ${sym} trades`)} help="Your token trades" meta="Newest first" label={yw('Your trades of this token')} columns={COLS} rows={view === 'ready' ? swaps : []} rowKey={(r) => String(r.id)} selected={sel ? String(sel.id) : null}
    hideOnPhone={['size', 'cost', 'gap', 'sure']} attribution={view === 'ready'}
    empty={view === 'loading' ? 'Checking the trades.' : view === 'error' ? 'Tare could not load these trades.' : `No ${sym} trades ${when}.`}
    onselect={(r, via) => pick(r.signature, via)} onopen={(r) => { pick(r.signature); moment(); }}>
    {#snippet cell(c, r)}
      {#if c.key === 'when'}{clock(r.at)}
      {:else if c.key === 'side'}{r.side === 'buy' ? 'Buy' : 'Sell'}
      {:else if c.key === 'size'}{r.size_sol == null ? '' : `${num(r.size_sol, 2)} SOL`}
      {:else if c.key === 'app'}<span class:muted={!r.app} title={r.app ? undefined : DIRECT_HOVER}>{appOf(r)}</span>
      {:else if c.key === 'cost'}{#if r.status !== 'priced'}<span class="muted">Could not be checked</span>{:else}<span class="is-tare">{num(r.cost_sol, solD(r.cost_sol))} SOL</span>{/if}
      {:else if c.key === 'pct'}{r.status === 'priced' && r.cost_bps != null ? pct(r.cost_bps) : ''}
      {:else if c.key === 'sure'}{#if r.status === 'priced' && r.grade}<StateChip tone={tone(r.grade)}>{sure(r.grade)}</StateChip>{/if}{/if}
    {/snippet}
    {#snippet foot()}{view === 'ready' ? 'Click a row to see that trade.' : ''}{/snippet}
  </Table>
  {/if}

</Page>

<style>
  .plain :global(.fig) { color: var(--fg); }
  .wait { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; gap: 10px; margin: 0; padding: 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .pad { padding: 24px; }
  .none-card { display: flex; align-items: center; justify-content: space-between; gap: 12px 24px; flex-wrap: wrap; }
  .none-card p { margin: 0; }
  @media (width < 1024px) { .none-card :global(.btn-wrap), .none-card :global(.btn) { width: 100%; } }
  .lg { display: inline-flex; align-items: center; gap: 6px; margin-right: 14px; white-space: nowrap; }
  .lg i { display: inline-block; width: 10px; height: 10px; border-radius: 50%; }
  .lg .is-buy { background: var(--fg); }
  .lg .is-sell { box-shadow: inset 0 0 0 2px var(--fg); }
</style>
