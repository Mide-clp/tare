<!--
  Your wallet (#/wallet; tab=token, flow, fees, who; day=YYYY-MM-DD). HANDOFF section 5 and the prototype's
  js/screens/wallet.js: one verdict (what the wallet traded and made, and what costs on closed trades took), the card
  that counts closed trades (made after costs against costs on closed trades), the stage (by token, day by day, fees
  and tips, who it traded with), the table of tokens and the detail panel.
  Reads GET /api/wallets/{id}/summary (money, totals, by_day, balance, pnl_by_token, fees, by_counterparty, largest,
  missing) and GET /api/wallets/{id}/costs?group=token (trades per token, the traded volume, the share of costs from
  size). While the report is still being read it polls GET /api/wallets/{id} for its progress.
-->
<script lang="ts">
  import { solD, partWords, sol, walletName } from '../lib/format';
  import { untrack } from 'svelte';
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import CostCard, { type CostPart } from '../lib/components/CostCard.svelte';
  import Stage, { type StageTool } from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import RowsChart, { type ChartRow } from './wallet/RowsChart.svelte';
  import NoTrades from './start/NoTrades.svelte';
  import { periodWords } from './costs/data';
  import { periodRange } from './figures';
  import DayChart from './wallet/DayChart.svelte';
  import WalletPanel from './wallet/WalletPanel.svelte';
  import Result from './wallet/Result.svelte';
  import CutTable from './wallet/CutTable.svelte';
  import { ApiError, getWallet, seg, withShare, type Costs, type Summary, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { router } from '../lib/router.svelte';
  import { addCommands } from '../lib/commands.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import HelpMark from '../lib/components/HelpMark.svelte';
  import { MINUS, dayMonth, num, plural, signed, short, THIN, windowWords } from '../lib/format';
  import {
    closedWords, dOf, feeWord, feesTogether, walletFees, getCosts, getSummary, groupKey, periodQuery, screenKey, stateWord, stillReading, symIsMint, symOf, tokenHref,
    whenWords, type TokenRow, getTrips, heldWords, localClock, type Trips,
  } from './wallet/data';

  // ---- data ------------------------------------------------------------------------------------------------------
  let sum = $state<Summary | null>(null);
  let costs = $state<Costs | null>(null);
  let trips = $state<Trips | null>(null);
  let err = $state<string | null>(null);
  let busy = $state(true);
  let reload = $state(0);
  /** the report's own progress while it is read (GET /api/wallets/{id}) */
  let live = $state<Wallet | null>(null);

  const wallet = $derived(live ?? session.wallet);
  const reading = $derived(stillReading(wallet));

  $effect(() => {
    const w = session.wallet, q = periodQuery(w, shell.period);
    void reload;
    if (!w) { busy = !session.loaded; return; }
    const ac = new AbortController();
    busy = true; err = null;
    Promise.all([getSummary(w.id, q, ac.signal), getCosts(w.id, q, 'group=token', ac.signal), getTrips(w.id, q, ac.signal).catch(() => null)])
      .then(([s, c, tr]) => { sum = s; costs = c; trips = tr; busy = false; })
      .catch((e) => { if ((e as Error).name === 'AbortError') return; err = e instanceof ApiError ? e.message : 'Tare could not add up this wallet. Try again.'; busy = false; });
    return () => ac.abort();
  });
  // While Tare is still reading the report, ask how far it got every 3 s; when it is done, add up again.
  $effect(() => {
    const w = session.wallet;
    if (!w || !stillReading(untrack(() => live) ?? w)) return;
    const t = setInterval(async () => {
      try {
        const now = await getWallet(w.id);
        live = now;
        if (!stillReading(now)) { clearInterval(t); live = null; void session.refresh(); reload += 1; }
      } catch { /* the next tick asks again */ }
    }, 3000);
    return () => clearInterval(t);
  });

  /** what the page shows: the answer, or one of its states */
  const view = $derived<'ready' | 'loading' | 'empty' | 'error' | 'none'>(
    session.loaded && !session.wallet && !session.asking ? 'none'
      : reading || (busy && !sum) ? 'loading'
      : err && !sum ? 'error'
      : sum && sum.totals.swaps === 0 ? 'empty'
      : sum ? 'ready' : 'loading');
  /** the report stopped part way (wallet status error): what was read is shown, and the sentence says so */
  const partial = $derived(view === 'ready' && wallet?.status === 'error');

  /** The period on screen in words: "in the last day", "in the last week"; for the month, its dates ("from 3 Nov to
   *  3 Dec"), never a calendar month the period only touches. */
  const when = $derived(shell.period !== 'month' ? periodWords(shell.period)
    : whenWords(sum?.range ?? (wallet?.window_from && wallet?.window_to ? { from: wallet.window_from, to: wallet.window_to } : null)) || periodWords('month'));
  const kicker = $derived([wallet ? walletName(wallet) : null, sum?.range ? periodRange(shell.period, sum.range.from, sum.range.to) : wallet ? windowWords(wallet.window_from, wallet.window_to) : null]);
  const exportHref = $derived(wallet ? withShare(`/api/wallets/${seg(wallet.id)}/export.csv`) : '#/wallet');

  // ---- tokens: one row each, the way the API counts them --------------------------------------------------------
  const tokens = $derived.by<TokenRow[]>(() => {
    if (!sum) return [];
    const n = new Map((costs?.groups ?? []).map((g) => [g.key, g.n]));
    const all = sum.pnl_by_token;
    return all
      // only the tokens traded in the period on screen
      .filter((t) => t.bought_sol > 0 || t.sold_sol > 0 || (n.get(groupKey(t)) ?? 0) > 0)
      .map((t) => ({
        ...t, key: t.mint ?? 'other', label: symOf(t), mono: symIsMint(t), trades: n.get(groupKey(t)) ?? null,
        // counted: sold in full, so it has a result; held: still holding some, nothing made or lost yet (deck bugs 1, 2)
        href: t.mint ? tokenHref(t, all) : '#/costs', counted: t.in_money !== false && t.result_sol != null,
        held: t.in_money !== false && t.result_sol == null,
      }))
      .sort((a, b) => (a.counted === b.counted ? (b.result_sol ?? 0) - (a.result_sol ?? 0) : a.counted ? -1 : 1));
  });
  $effect(() => {
    const items = tokens.filter((t) => t.mint).map((t) => ({
      value: 'token:' + t.mint, trail: ['Tokens', t.label], keywords: [t.name ?? '', t.mint ?? ''], run: () => router.go(t.href),
    }));
    return untrack(() => addCommands('Tokens', items));
  });

  // ---- the verdict ---------------------------------------------------------------------------------------------
  // One result on this page: the closed trades' (money.closed), in the sentence and on the card (product review 4).
  const closed = $derived(sum?.money.closed ?? null);
  const cw = $derived(closed ? closedWords(closed) : null);
  // "You" for a wallet the person pasted or saved; "this wallet" on the sample and on a share link (PRODUCT-VOICE).
  const you = $derived(!!wallet?.yours && !wallet?.demo && !session.shared);
  const W = $derived(you ? { S: 'You', s: 'you', poss: 'Your', have: 'have' } : { S: 'This wallet', s: 'it', poss: 'Its', have: 'has' });
  /** The empty sentence, one per period: "No trades in the last day." */
  const noneWords = $derived(`No trades ${when}.`);

  // ---- the card: closed trades, made after costs against costs on closed trades ---------------------------------
  const cardParts = $derived.by<CostPart[]>(() => {
    if (!closed || view !== 'ready' || !closed.trades) return [];
    // The same rounding as the sentence (closedWords): when the two parts add up to the figure they are rounded
    // together; otherwise each keeps the figure's decimals on its own.
    const d = cw?.adds ? undefined : cw?.d;
    const c: CostPart = { key: 'impact', label: 'Fees, tips and price moves', value: closed.cost_sol, d };
    if (closed.net_sol >= 0) return [{ key: 'ink', label: you ? 'You kept' : 'It kept', value: closed.net_sol, d, help: 'You kept' }, c];
    if (closed.before_costs_sol > 0) return [{ key: 'ink', label: 'Tokens rose in price', value: closed.before_costs_sol, d }, c];
    return [{ key: 'ink', label: 'Tokens fell in price', value: -closed.before_costs_sol }, c];
  });
  const cardSub = $derived(
    view === 'ready' && closed ? (closed.trades ? [`${closed.net_sol < 0 ? 'lost' : 'made'} on ${plural(closed.tokens, 'token')} ${W.s} bought and sold in full, in ${plural(closed.trades, 'trade')}`] : [])
      : view === 'loading' ? ["Still reading this wallet's trades"]
      : view === 'none' ? ['No wallet picked yet']
      : ['Tare could not work this out']);

  // ---- the stage -----------------------------------------------------------------------------------------------
  // Who it traded with is left out until Tare can name the other sides (product review 11).
  const TABS = [{ key: 'token', label: 'By token' }, { key: 'flow', label: 'Day by day' }, { key: 'fees', label: 'Fees and tips' }];
  const q0 = router.route.query;
  let tab = $state(TABS.some((t) => t.key === q0.get('tab')) ? q0.get('tab')! : q0.get('day') ? 'flow' : 'token');
  let pick = $state<string | null>(null);
  let dayKey = $state<string | null>(q0.get('day'));
  let showBal = $state(true);
  let sheet = $state(false);

  const days = $derived(sum?.by_day ?? []);
  const day = $derived(dayKey ? days.findIndex((d) => d.day === dayKey) : -1);
  const fees = $derived(sum ? walletFees(sum, costs) : []);
  const who = $derived(sum?.by_counterparty ?? []);
  const keysOf = $derived(tab === 'token' ? tokens.map((t) => t.key) : tab === 'fees' ? fees.map((f) => f.kind) : tab === 'who' ? who.map((c) => c.counterparty) : []);

  $effect(() => { const q = { tab: tab === 'token' ? null : tab, day: tab === 'flow' ? dayKey : null }; untrack(() => router.setQuery(q)); });

  function setTab(k: string) { if (k !== tab) { tab = k; pick = null; } }
  function setPick(k: string | null, via: 'pointer' | 'key' = 'pointer') { pick = k; if (k && via === 'pointer') sheet = true; }
  function setDay(i: number, via: 'pointer' | 'key' = 'pointer') {
    if (!days.length) return;
    dayKey = days[Math.max(0, Math.min(days.length - 1, i))].day;
    if (via === 'pointer') sheet = true;
  }
  function step(d: number) {
    if (view !== 'ready') return;
    if (tab === 'flow') return setDay(day < 0 ? (d > 0 ? 0 : days.length - 1) : day + d, 'key');
    const l = keysOf, i = pick ? l.indexOf(pick) : d > 0 ? -1 : l.length;
    if (l.length) setPick(l[Math.max(0, Math.min(l.length - 1, i + d))], 'key');
  }
  // The stepper names what it steps ("Token 2 of 15", "Day 3 of 30"), or how many there are; hidden with nothing to step.
  const stepNoun = $derived(tab === 'flow' ? ['Day', 'days'] : tab === 'fees' ? ['Kind', 'kinds'] : ['Token', 'tokens']);
  const stepLabel = $derived.by(() => {
    if (view !== 'ready') return null;
    const n = tab === 'flow' ? days.length : keysOf.length, i = tab === 'flow' ? day : pick ? keysOf.indexOf(pick) : -1;
    if (!n) return null;
    return i >= 0 ? `${stepNoun[0]} ${num(i + 1)} of ${num(n)}` : `${num(n)} ${n === 1 ? stepNoun[0].toLowerCase() : stepNoun[1]}`;
  });

  const tools = $derived<StageTool[]>(tab === 'flow' && view === 'ready'
    ? [{ key: 'bal', label: 'Show or hide the balance line', icon: 'chart-line', keys: 'b', pressed: showBal, onclick: () => (showBal = !showBal) }]
    : []);

  // the token rows on one scale (each token's result, in SOL)
  const tokenRows = $derived<ChartRow[]>(tokens.map((t) => ({
    key: t.key, label: t.label, mono: t.mono,
    bars: t.counted ? [{ a: 0, b: t.result_sol!, cls: t.result_sol! < 0 ? 'wl-lost' : 'wl-made' }] : [],
    text: t.counted ? signed(t.result_sol!, 2) : undefined, at: t.counted ? t.result_sol! : undefined,
    note: t.counted ? undefined : t.held ? 'Not sold yet' : 'Sent to you, not bought, so not counted', noteShort: t.held ? 'not sold yet' : 'not counted',
    colA: t.trades != null ? num(t.trades) : '', colB: t.cost_sol == null ? '' : partWords(t.cost_sol, 2), colBClass: 'cost',
    title: `${t.label}: ${t.counted ? `${t.result_sol! < 0 ? 'lost' : 'made'} ${num(Math.abs(t.result_sol!), 2)} SOL` : t.held ? 'not sold yet' : 'sent to you, not counted'}, trading costs ${num(t.cost_sol ?? 0, 2)} SOL`,
  })));
  const tokenSpan = $derived.by(() => { const v = tokens.filter((t) => t.counted).map((t) => t.result_sol!); return [Math.min(0, ...v), Math.max(0, ...v)]; });
  const feeRows = $derived<ChartRow[]>(fees.map((f) => ({
    key: f.kind, label: feeWord(f.kind).name, bars: f.sol ? [{ a: 0, b: f.sol, cls: 'tp-fees' }] : [], note: f.sol ? undefined : 'None in these dates', noteShort: 'none',
    colA: num(f.count), colB: f.sol ? feeFig(f.sol) : '', colBClass: 'cost',
    title: `${feeWord(f.kind).name}: ${sol(f.sol)}, ${plural(f.count, 'time')}`,
  })));
  const whoRows = $derived<ChartRow[]>(who.map((c) => ({
    key: c.counterparty, label: c.counterparty, mono: true,
    bars: [...(c.sol_in ? [{ a: 0, b: c.sol_in, cls: 'wl-made' }] : []), ...(c.sol_out ? [{ a: 0, b: -c.sol_out, cls: 'wl-lost' }] : [])],
    text: c.sol_in || c.sol_out ? num(c.sol_in || c.sol_out, dOf(c.sol_in || c.sol_out)) : undefined, at: c.sol_in ? c.sol_in : c.sol_out ? -c.sol_out : undefined,
    note: !c.sol_in && !c.sol_out ? 'Tokens only, no SOL' : undefined, noteShort: 'no SOL',
    colA: num(c.count), colB: c.label ?? 'Not known', colBClass: c.label ? '' : 'muted',
    title: `${c.counterparty}: ${plural(c.count, 'time')}, got ${num(c.sol_in, 2)} SOL, sent ${num(c.sol_out, 2)} SOL`,
  })));
  const whoSpan = $derived(Math.max(0.01, ...who.map((c) => Math.max(c.sol_in, c.sol_out))));
  const feeMax = $derived(Math.max(1e-9, ...fees.map((f) => f.sol)));
  /** A fee at the SOL size rule, without its unit (the column says SOL): "under 0.001" below a thousandth. */
  const feeFig = (v: number) => (v === 0 ? '0' : v < 0.001 ? 'under 0.001' : num(v, solD(v)));
  /** Gridline labels for the fees: none under 0.001 SOL, where every label would read the same. */
  const feeTick = (v: number) => (v === 0 ? '0' : v < 0.001 ? '' : num(v, solD(v)));
  const rowH = (n: number) => (n > 12 ? 26 : n > 8 ? 30 : 38);
  const wellH = $derived(tab === 'token' && view === 'ready' ? `${Math.max(340, 46 + rowH(tokenRows.length) * tokenRows.length)}px`
    : tab === 'who' && view === 'ready' ? `${Math.max(340, 46 + rowH(whoRows.length) * whoRows.length)}px` : undefined);
  // a whole tick prints whole, any other with one decimal, so steps of 0.2 do not read "1, 1, 1"
  const tick = (v: number) => (v > 0 ? '+' : v < 0 ? MINUS : '') + num(Math.abs(v), Math.abs(v - Math.round(v)) < 1e-9 ? 0 : 1);

  // ---- the panel -----------------------------------------------------------------------------------------------
  const pickedToken = $derived(tokens.find((t) => t.key === pick) ?? null);
  const panelKind = $derived(
    view === 'loading' ? 'Reading' : view !== 'ready' ? 'Your wallet'
      : tab === 'flow' ? (day >= 0 ? `Day ${day + 1} of ${days.length}` : when.replace(/^./, (c) => c.toUpperCase()))
      : tab === 'fees' ? 'Fees and tips' : tab === 'who' ? 'Who it traded with'
      : pickedToken ? `${stateWord(pickedToken.state)}${pickedToken.trades != null ? `, ${plural(pickedToken.trades, 'trade')}` : ''}` : 'Tokens you sold');

  // ---- the table -----------------------------------------------------------------------------------------------
  const COLS = [
    { key: 'label', label: 'Token', width: '96px' },
    { key: 'now', label: 'Still holding?' },
    { key: 'trades', label: 'Trades', align: 'right' as const, figure: true, width: '72px' },
    { key: 'paid', label: 'You paid', align: 'right' as const, figure: true, width: '84px' },
    { key: 'sold', label: 'You sold for', align: 'right' as const, figure: true, width: '84px' },
    { key: 'result', label: 'Made or lost', align: 'right' as const, figure: true, width: '176px' },
    { key: 'cost', label: 'Trading costs, SOL', align: 'right' as const, figure: true, width: '96px' },
  ];

  // ---- buys since sold (T1, each buy matched to its sale; HANDOFF 5 Dec) ----------------------------------------------------------------------------
  const TRIP_COLS = [
    { key: 'label', label: 'Token', width: '96px' },
    { key: 'opened', label: 'Bought', width: '112px' },
    { key: 'held', label: 'Held for' },
    { key: 'size', label: 'Put in, SOL', align: 'right' as const, figure: true, width: '84px' },
    { key: 'result', label: 'Made or lost on it', align: 'right' as const, figure: true, width: '176px' },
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

  // ---- keys (in the tooltips, and in the keys sheet while this page is open) ----------------------------------
  $effect(() => addKeys('Your wallet', [
    { label: 'Next or previous token, day or row', keys: ['→', '←'] },
    { label: 'By token', keys: ['1'] },
    { label: 'Day by day', keys: ['2'] },
    { label: 'Fees and tips', keys: ['3'] },
    { label: 'Show or hide the balance line (day by day)', keys: ['b'] },
    { label: 'Open the picked token', keys: ['enter'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    const k = e.key;
    if (k === 'ArrowRight') { step(1); e.preventDefault(); }
    else if (k === 'ArrowLeft') { step(-1); e.preventDefault(); }
    else if (k >= '1' && k <= String(TABS.length)) { setTab(TABS[+k - 1].key); }
    else if ((k === 'b' || k === 'B') && tab === 'flow') { showBal = !showBal; }
    else if (k === 'Enter' && !(e.target as HTMLElement)?.closest('a, button, [role="button"], summary')) {
      if (pickedToken) router.go(pickedToken.href); else router.go('#/costs');
    } else if (k === 'Escape') {
      if (pick) pick = null; else if (dayKey) dayKey = null;
      sheet = false;
    }
  }
</script>

{#snippet splitLine()}
  {#if closed && cw}
    <p class="split">{#if closed.net_sol < 0 && closed.before_costs_sol <= 0}<Fig>{cw.before} SOL</Fig> because the tokens were worth less when {W.s} sold than when {W.s} bought. <Fig>{cw.cost} SOL</Fig> went on fees, tips and the price moving against {you ? 'your' : 'its'} trades.{:else if closed.before_costs_sol > 0}The tokens rose <Fig>{cw.before} SOL</Fig> in price; <Fig>{cw.cost} SOL</Fig> of that went on fees, tips and price moves.{:else}<Fig>{cw.cost} SOL</Fig> went on fees, tips and price moves.{/if}</p>
  {/if}
{/snippet}

<svelte:window onkeydown={onkey} />

{#snippet panel()}
  <DetailPanel kind={panelKind} bind:open={sheet} onclose={() => (sheet = false)}>
    <WalletPanel {view} {sum} {costs} {wallet} {tab} {day} token={tab === 'token' ? pickedToken : null}
      fee={tab === 'fees' ? (fees.find((f) => f.kind === pick) ?? null) : null} who={null}
      {tokens} {when} {exportHref} error={err} onretry={() => (reload += 1)} />
  </DetailPanel>
{/snippet}

<Page aside={view === 'empty' ? undefined : panel}>
  {#snippet lede()}
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet to see what it made.
      {:else if view === 'loading'}
        {#if reading && wallet}Reading this wallet. <span class="plain"><Fig value={wallet.txs_read} d={0} /></span>{#if wallet.txs_total} of <span class="plain"><Fig value={wallet.txs_total} d={0} /></span>{/if} transactions so far, <span class="plain"><Fig value={wallet.swaps_found} d={0} /></span> trades found.
        {:else}Adding up this wallet’s trades.{/if}
      {:else if view === 'error'}{err}
      {:else if view === 'empty'}{noneWords}
      {:else if sum && closed}
        {#if partial}Tare stopped reading after <span class="plain"><Fig value={wallet?.txs_read ?? null} d={0} /></span> of <span class="plain"><Fig value={wallet?.txs_total ?? null} d={0} /></span> transactions. What was read is below.
        {:else if !closed.trades}{W.S} bought tokens {when} but {W.have} not sold any in full yet.{#if sum.totals.priced > 0}{' '}{W.poss} {plural(sum.totals.priced, 'trade')} cost <Fig>{sol(sum.money.all.cost_sol_all)}</Fig> in fees, tips and price moves.{/if}
        {:else}{W.S} {closed.net_sol < 0 ? 'lost' : 'made'} <span class="plain"><Fig>{cw?.net} SOL</Fig></span> on {plural(closed.tokens, 'token')} {W.s} bought and sold, {when}.{/if}
      {/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'empty'}<NoTrades sample={!!wallet?.demo} dates={sum?.range ? periodRange(shell.period, sum.range.from, sum.range.to) : ''} />{:else}
    <CostCard label="What you made or lost on tokens you sold" value={view === 'ready' && closed?.trades ? Math.abs(closed.net_sol) : null} d={solD(closed?.net_sol)}
      none={view === 'ready' && closed && !closed.trades ? 'Nothing sold in full yet' : undefined}
      sub={cardSub} parts={cardParts} subject={wallet?.id} help="wallet:Made" foot={view === 'ready' && closed?.trades && cw ? splitLine : undefined}>
      {#snippet action()}
        {#if view === 'ready'}<Button variant="primary" glyph="arrow-right" href="#/costs">See what each trade cost</Button>
        {:else if view === 'none'}<Button variant="primary" href="#/start">Check a wallet</Button>
        {:else if view === 'error'}<Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button>{/if}
      {/snippet}
    </CostCard>
    {/if}
  {/snippet}

  {#if view !== 'empty'}
  <Stage label="This wallet {when}" tabs={TABS} bind:tab={() => tab, setTab} {tools} height={wellH}
    hint={tab === 'flow' && view === 'ready' && day < 0 ? 'Click a day to see it' : undefined}
    step={{ label: stepLabel, noun: stepNoun[0].toLowerCase(), prev: () => step(-1), next: () => step(1) }}>
    {#snippet children({ tab: t })}
      {#if view === 'error'}
        <div class="pad"><div class="err"><p class="err-t"><Icon name="circle-alert" size={16} />Tare could not work this out</p><p>{err}</p><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div></div>
      {:else if view === 'loading'}
        <p class="wait">{t === 'flow' ? 'Days fill in as their transactions are read.' : 'Your tokens show here as Tare checks each one.'}<span class="ring" role="img" aria-label="Still reading"></span></p>
      {:else if view !== 'ready'}
        <p class="wait">{t === 'flow' ? 'When this wallet trades, each day shows here.' : 'When this wallet trades, each token shows here with what it made or lost.'}</p>
      {:else if t === 'flow'}
        <DayChart {days} balance={sum?.balance ?? []} {showBal} picked={day} onpick={(i) => setDay(i)} inkKey="wallet-flow" />
      {:else if t === 'token'}
        <RowsChart rows={tokenRows} lo={tokenSpan[0]} hi={tokenSpan[1]} fmtTick={tick} head="Token" colA="Trades" colB="Costs, SOL" colBShort="Costs, SOL"
          picked={pick} onpick={(k) => setPick(k)} label="What each token made or lost" inkKey="wallet-token" rh={rowH(tokenRows.length)} empty="No token was bought or sold." />
      {:else if t === 'fees'}
        <RowsChart rows={feeRows} lo={0} hi={feeMax} fmtTick={feeTick} head="Kind" colA="Times" colB="Paid, SOL" colBShort="SOL" zero={false}
          picked={pick} onpick={(k) => setPick(k)} label="Fees and tips by kind" inkKey="wallet-fees" rh={rowH(feeRows.length)} empty="No fees or tips were paid." />
      {:else}
        <RowsChart rows={whoRows} lo={-whoSpan} hi={whoSpan} fmtTick={(v) => num(Math.abs(v), whoSpan < 5 ? 1 : 0)} head="Wallet" colA="Times" colB="What it is"
          picked={pick} onpick={(k) => setPick(k)} label="Who this wallet traded with" inkKey="wallet-who" rh={rowH(whoRows.length)} empty="No SOL moved to or from another wallet outside of trades." />
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if view === 'loading'}Days fill in as their transactions are read.
      {:else if view === 'none'}When this wallet trades, each token shows here with what it made or lost.
      {:else if view === 'error'}Nothing is shown rather than a guess. Try again.
      {:else if tab === 'flow'}<span class="lg"><i class="sw" style:background="var(--border-strong)"></i>SOL in<HelpMark label="SOL in" kind="legend" /></span><span class="lg"><i class="sw" style:background="var(--border)"></i>SOL out<HelpMark label="SOL out" kind="legend" /></span>{#if showBal}<span class="lg"><i class="sw" style:background="var(--fg)"></i>Balance at the end of each day<HelpMark label="Balance at the end of each day" kind="legend" /></span>{/if}
      {:else if tab === 'token'}What {W.s} made or lost on each token sold in full, in SOL. Bars to the right made money. <CoinGeckoAttribution variant="compact" />
      {:else if tab === 'fees'}Every fee and tip {W.s} paid on trades, by kind. Together <Fig>{feesTogether(sum, costs)}</Fig>.
      {:else}SOL this wallet sent to the left, SOL it got to the right, outside of trades. Tare keeps a scrambled code for each, never the address.{/if}
    {/snippet}
  </Stage>

  <Table title="Your tokens" meta={view === 'ready' ? 'In SOL' : undefined} label="Your tokens" columns={COLS}
    rows={view === 'ready' ? tokens : []} rowKey={(r) => r.key} selected={tab === 'token' ? pick : null} hideOnPhone={['now', 'trades', 'paid', 'sold']} attribution={view === 'ready'}
    empty={view === 'loading' ? 'Your tokens show here as Tare checks each one.' : view === 'error' ? 'Tare could not work this out. Try again.' : `No token was bought or sold ${when}.`}
    onselect={(r, via) => { if (tab !== 'token') tab = 'token'; setPick(r.key, via); }} onopen={(r) => router.go(r.href)}>
    {#snippet cell(c, r)}
      {#if c.key === 'label'}<b class="tok" class:mono={r.mono}>{r.label}</b>
      {:else if c.key === 'now'}<span class="muted">{stateWord(r.state)}</span>
      {:else if c.key === 'trades'}{r.trades == null ? '' : num(r.trades)}
      {:else if c.key === 'paid'}{#if r.in_money !== false}{num(r.bought_sol + (r.fees_sol ?? 0), 2)}{:else}<span class="muted">not known</span>{/if}
      {:else if c.key === 'sold'}{num(r.sold_sol, 2)}
      {:else if c.key === 'result'}<span title={r.counted ? undefined : (r.why_not_counted ?? undefined)}><Result value={r.counted ? r.result_sol : null} none={r.held ? 'not sold yet' : 'not counted'} /></span>
      {:else if c.key === 'cost'}<span class="is-tare">{r.cost_sol == null ? '' : partWords(r.cost_sol, 2)}</span>{/if}
    {/snippet}
    {#snippet foot()}{view === 'ready' ? 'Click a row to see that token.' : ''}{/snippet}
  </Table>

  {#if view === 'ready' && trips}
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
          <p>If {you ? 'you' : 'this wallet'} had sold every buy {trips.rule_hold_h} hours after making it, {you ? 'you' : 'it'} would have {r.rule_sol < 0 ? 'lost' : 'made'} <Fig>{num(Math.abs(r.rule_sol), 2)}{THIN}SOL</Fig>. <b>{r.diff_sol >= 0 ? (you ? 'Your own selling did better' : 'Its own selling did better') : 'The rule did better'}</b>, by <Fig>{num(Math.abs(r.diff_sol), 2)}{THIN}SOL</Fig>.</p>
          <div class="rule-bars" aria-hidden="true">
            {#each [[you ? 'You' : 'This wallet', r.actual_sol, 'ink'], ['The rule', r.rule_sol, 'faint']] as [w, v, k] (w)}
              {@const m = Math.max(1e-9, Math.abs(r.actual_sol), Math.abs(r.rule_sol))}
              <span class="rb-l">{w}</span><span class="rb-t"><i class="rb-b rb-{k}" class:neg={+v < 0} style:width="{(Math.abs(+v) / m) * 50}%"></i></span><span class="rb-v">{signed(+v, 2)}{THIN}SOL</span>
            {/each}
          </div>
          <p class="note">On the same {plural(r.trades, 'buy')}, with the same fees, tips and price moves. {#if r.lo_sol > 0}The gap is likely between {num(r.lo_sol, 2)} and {num(r.hi_sol, 2)} SOL.{:else if r.hi_sol < 0}The gap is likely between {num(-r.hi_sol, 2)} and {num(-r.lo_sol, 2)} SOL.{:else}The gap is likely between {num(-r.lo_sol, 2)} SOL in the rule’s favour and {num(r.hi_sol, 2)} SOL in {you ? 'yours' : 'this wallet’s'}, so Tare cannot say which is better.{/if}{#if r.left_out}{' '}{plural(r.left_out, 'buy')} {r.left_out === 1 ? 'is' : 'are'} left out: Tare has no price 2 hours after {r.left_out === 1 ? 'it' : 'them'}.{/if}</p>
        {:else}
          <p>Tare has no prices 2 hours after these buys yet, so it cannot compare them with the rule.</p>
        {/if}
      </section>
    {/if}
    <!-- a cut table with every row too few to judge is not shown (review 5, E3) -->
    {#if trips.cuts.some((c) => c.cells.some((x) => !x.too_few))}<CutTable cuts={trips.cuts} min={trips.min_trades} tz={tzWords} total={trips.totals.closed} whose={you ? 'Your' : 'This wallet’s'} />{/if}
  {/if}
  {#if view === 'ready' && trips}
    <Table title="Buys since sold" meta={tripMeta} label="Buys since sold" columns={TRIP_COLS}
      rows={tripRows} rowKey={(r) => r.key} hideOnPhone={['opened', 'size']}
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
  {/if}

</Page>

<style>
  .plain :global(.fig) { color: var(--fg); }
  .wait { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; gap: 10px; margin: 0; padding: 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .pad { padding: 24px; }
  .lg { display: inline-flex; align-items: center; gap: 6px; margin-right: 14px; white-space: nowrap; }
  .tok { font-weight: 500; }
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
