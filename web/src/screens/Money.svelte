<!--
  Profit and loss (#/money; tab=run or a cut key; buy=its first signature). The Review's answer, gone into: the same sentence and card as Review,
  from the same source (GET /api/wallets/{id}/trips, reviewOf on the server); the running total buy by buy with its
  deepest fall shaded, or the buys split one way; the detail panel (one buy, one group, or how steady the whole is
  and its deepest fall); and every buy since sold, newest sale first.
-->
<script lang="ts">
  import { shell } from '../lib/shell/shell.svelte';
  import Credit from '../lib/components/Credit.svelte';
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import CostCard from '../lib/components/CostCard.svelte';
  import Stage from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import RunChart from './wallet/RunChart.svelte';
  import RowsChart, { type ChartRow } from './wallet/RowsChart.svelte';
  import Result from './wallet/Result.svelte';
  import { getWallet, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { MINUS, dayMonth, num, plural, signed, solD, THIN, walletName } from '../lib/format';
  import { getTrips, periodQuery, heldWords, localClock, resultSplit, screenKey, stillReading, zoneName, type Trip, type Trips } from './wallet/data';

  // ---- data: the review's own source ----------------------------------------------------------------------------
  let live = $state<Wallet | null>(null);
  const wallet = $derived(live && live.id === session.wallet?.id ? live : session.wallet);
  $effect(() => {
    const w = session.wallet;
    live = null;
    if (!w || !stillReading(w)) return;
    const t = setInterval(async () => {
      try { const now = await getWallet(w.id); live = now; if (!stillReading(now)) { clearInterval(t); void session.refresh(); } } catch { /* the next tick asks again */ }
    }, 3000);
    return () => clearInterval(t);
  });
  let trips = $state<Trips | null>(null);
  let failed = $state(false);
  let reload = $state(0);
  $effect(() => {
    // the buys of the period picked, with their sales
    const w = wallet, q = periodQuery(w, shell.period);
    void reload;
    trips = null; failed = false;
    if (!w || stillReading(w)) return;
    const ac = new AbortController();
    getTrips(w.id, q, ac.signal).then((t) => (trips = t)).catch((e) => { if ((e as Error).name !== 'AbortError') failed = true; });
    return () => ac.abort();
  });
  const view = $derived<'ready' | 'loading' | 'empty' | 'error' | 'none'>(
    session.loaded && !session.wallet ? 'none' : failed ? 'error' : !trips ? 'loading' : !trips.totals.closed ? 'empty' : 'ready');

  const you = $derived(!!wallet?.yours && !session.shared);
  const W = $derived(you ? { S: 'You', s: 'you', poss: 'Your', has: 'you have' } : { S: 'This wallet', s: 'it', poss: 'Its', has: 'it has' });
  const tt = $derived(trips?.totals ?? null);
  const money = $derived(trips?.money ?? null);
  const dates = $derived(trips ? `from ${dayMonth(trips.range.from)} to ${dayMonth(trips.range.to)}` : '');
  const d = $derived(tt ? Math.max(2, solD(tt.result_sol)) : 2);
  const split = $derived(tt ? resultSplit(tt, you, d) : null);
  const kicker = $derived([wallet ? walletName(wallet) : null, trips ? `${dayMonth(trips.range.from)} to ${dayMonth(trips.range.to)}` : null]);
  const wider = $derived(!!trips && !!wallet?.window_from && new Date(trips.range.from).getTime() < new Date(wallet.window_from).getTime() - 864e5);
  const costButton = $derived(!wallet?.swaps_found ? 'See what it cost'
    : wider ? `See what the ${num(wallet.swaps_found)} trades since ${dayMonth(wallet.window_from!)} cost` : `See what all ${num(wallet.swaps_found)} trades cost`);

  // ---- the buys since sold, in the order they were sold, with the running total after each -----------------------
  type Row = Trip & { key: string; n: number; run: number; label: string; mono: boolean };
  const rows = $derived.by<Row[]>(() => {
    const xs = (trips?.closed ?? []).slice().sort((a, b) => +new Date(a.closed_at) - +new Date(b.closed_at));
    let r = 0;
    return xs.map((x, i) => ({ ...x, key: x.signatures[0], n: i + 1, run: (r += x.result_sol), label: x.symbol || x.mint.slice(0, 4), mono: !x.symbol }));
  });
  const newest = $derived(rows.slice().reverse());

  // ---- the stage: the running total, or the buys split one way ---------------------------------------------------
  const CUT_TAB: Record<string, string> = { hold: 'By how long held', size: 'By size', hour: 'By time of day', age: 'By token age', app: 'By trading app' };
  const TABS = $derived([{ key: 'run', label: 'Buy by buy' }, ...(trips?.cuts ?? []).map((c) => ({ key: c.key, label: CUT_TAB[c.key] ?? c.label }))]);
  const q0 = router.route.query;
  let tab = $state(q0.get('tab') ?? 'run');
  let pick = $state<string | null>(q0.get('buy'));
  let cell = $state<string | null>(null);
  let sheet = $state(false);
  $effect(() => { const q = { tab: tab === 'run' ? null : tab, buy: pick }; untrack(() => router.setQuery(q)); });
  const picked = $derived(pick ? rows.findIndex((r) => r.key === pick) : -1);
  const pickedRow = $derived(picked >= 0 ? rows[picked] : null);
  const cut = $derived(trips?.cuts.find((c) => c.key === tab) ?? null);
  const pickedCell = $derived(cut?.cells.find((c) => c.key === cell) ?? null);

  function setTab(k: string) { if (k !== tab) { tab = k; cell = null; } }
  function pickBuy(i: number, via: 'pointer' | 'key' = 'pointer') {
    if (!rows.length) return;
    pick = rows[Math.max(0, Math.min(rows.length - 1, i))].key;
    if (via === 'pointer') sheet = true;
  }
  function pickCell(k: string | null, via: 'pointer' | 'key' = 'pointer') { cell = k; if (k && via === 'pointer') sheet = true; }
  function step(dd: number) {
    if (view !== 'ready') return;
    if (tab === 'run') return pickBuy(picked < 0 ? (dd > 0 ? 0 : rows.length - 1) : picked + dd, 'key');
    const l = (cut?.cells ?? []).map((c) => c.key), i = cell ? l.indexOf(cell) : dd > 0 ? -1 : l.length;
    if (l.length) pickCell(l[Math.max(0, Math.min(l.length - 1, i + dd))], 'key');
  }
  const stepLabel = $derived.by(() => {
    if (view !== 'ready') return null;
    if (tab === 'run') return picked >= 0 ? `Buy ${num(picked + 1)} of ${num(rows.length)}` : plural(rows.length, 'buy');
    const l = cut?.cells ?? [], i = cell ? l.findIndex((c) => c.key === cell) : -1;
    return i >= 0 ? `Group ${i + 1} of ${l.length}` : plural(l.length, 'group');
  });

  const cutRows = $derived<ChartRow[]>((cut?.cells ?? []).map((c) => ({
    key: c.key, label: c.label,
    bars: c.too_few ? [] : [{ a: 0, b: c.result_sol, cls: c.result_sol < 0 ? 'wl-lost' : 'wl-made' }],
    text: c.too_few ? undefined : signed(c.result_sol, 2), at: c.too_few ? undefined : c.result_sol,
    note: c.too_few ? `Too few to judge: ${plural(c.trades, 'buy')}` : undefined, noteShort: 'too few',
    colA: num(c.trades), colB: c.too_few ? '' : `${num(c.wins)} of ${num(c.trades)}`,
    title: c.too_few ? `${c.label}: ${plural(c.trades, 'buy')}, too few to judge` : `${c.label}: ${plural(c.trades, 'buy')}, ${c.result_sol < 0 ? 'lost' : 'made'} ${num(Math.abs(c.result_sol), 2)} SOL, ${num(c.wins)} made money`,
  })));
  const cutSpan = $derived.by(() => { const v = (cut?.cells ?? []).filter((c) => !c.too_few).map((c) => c.result_sol); return [Math.min(0, ...v), Math.max(0, ...v)]; });
  const tick = (v: number) => (v > 0 ? '+' : v < 0 ? MINUS : '') + num(Math.abs(v), Math.abs(v - Math.round(v)) < 1e-9 ? 0 : 1);
  const rowH = (n: number) => (n > 12 ? 26 : n > 8 ? 30 : 38);
  const wellH = $derived(tab !== 'run' && view === 'ready' ? `${Math.max(300, 46 + rowH(cutRows.length) * cutRows.length)}px` : undefined);

  // ---- the panel -------------------------------------------------------------------------------------------------
  const panelKind = $derived(view !== 'ready' ? 'Profit and loss' : tab === 'run' ? (pickedRow ? `Buy ${pickedRow.n} of ${rows.length}` : 'All buys since sold') : (pickedCell ? (CUT_TAB[tab] ?? 'Group') : 'All buys since sold'));
  const steadyWords = $derived.by(() => {
    if (!money || money.closed < 2) return '';
    const lo = money.typical_lo_sol, hi = money.typical_hi_sol, n = money.closed;
    return (lo <= 0 && hi >= 0 ? `The range runs both sides of zero, so these ${n} buys cannot be told from breaking even.`
      : lo > 0 ? `The whole range is above zero: over ${n} buys this made money.` : `The whole range is below zero: over ${n} buys this lost money.`)
      + (n < 30 ? ' Fewer than 30 buys, so read it loosely.' : ' The range holds the typical buy 95 times in 100.');
  });
  const sgn = (v: number, dd = 2) => `${v > 0 ? '+' : v < 0 ? MINUS : ''}${num(Math.abs(v), dd)}`;

  // ---- the table -------------------------------------------------------------------------------------------------
  const COLS = [
    { key: 'sold', label: 'Sold', width: '112px' },
    { key: 'label', label: 'Token', width: '96px', phoneWidth: '76px' },
    { key: 'held', label: 'Held for' },
    { key: 'size', label: 'Size, SOL', align: 'right' as const, figure: true, width: '84px' },
    { key: 'cost', label: 'Trading cost, SOL', align: 'right' as const, figure: true, width: '96px' },
    { key: 'result', label: 'Made or lost', align: 'right' as const, figure: true, width: '150px', phoneWidth: '132px' },
    { key: 'run', label: 'Running total, SOL', align: 'right' as const, figure: true, width: '104px' },
  ];
  const PAGE = 50;
  let shown = $state(PAGE);
  const tableRows = $derived.by(() => {
    const need = pickedRow ? newest.indexOf(pickedRow) + 1 : 0;
    return newest.slice(0, Math.max(shown, need));
  });

  $effect(() => addKeys('Profit and loss', [
    { label: 'Next or previous buy, or group', keys: ['→', '←'] },
    { label: 'Buy by buy, then each split', keys: ['1', '6'] },
    { label: 'Open the picked buy in What it cost', keys: ['enter'] },
    { label: 'Clear the pick', keys: ['esc'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    const k = e.key;
    if (k === 'ArrowRight') { step(1); e.preventDefault(); }
    else if (k === 'ArrowLeft') { step(-1); e.preventDefault(); }
    else if (k >= '1' && k <= String(TABS.length)) setTab(TABS[+k - 1].key);
    else if (k === 'Enter' && pickedRow && !(e.target as HTMLElement)?.closest('a, button, [role="button"], summary')) router.go(`#/costs?swap=${encodeURIComponent(pickedRow.key)}`);
    else if (k === 'Escape') { if (cell) cell = null; else pick = null; sheet = false; }
  }
</script>

<svelte:window onkeydown={onkey} />

{#snippet panel()}
  <DetailPanel kind={panelKind} bind:open={sheet} onclose={() => (sheet = false)}>
    {#if view !== 'ready' || !tt || !money}
      <p class="muted">{view === 'loading' ? 'Matching each sale to its buy.' : view === 'empty' ? 'A buy shows here once it is sold.' : view === 'error' ? 'Tare could not add up this wallet just now.' : 'No wallet is picked yet.'}</p>
    {:else if tab === 'run' && pickedRow}
      {@const r = pickedRow}
      <h3 class="p-t">Sold {r.label}</h3>
      <p class="muted p-s">{num(r.bought_sol, 2)}{THIN}SOL put in, held {heldWords(r.hold_s)}</p>
      <dl class="rows">
        <dt>Bought</dt><dd>{localClock(r.opened_at)} {zoneName()}</dd>
        <dt>Sold</dt><dd>{localClock(r.closed_at)} {zoneName()}</dd>
        {#if r.cost_sol != null}<dt>From the price change</dt><dd>{sgn(r.result_sol + r.cost_sol, 3)}{THIN}SOL</dd>
          <dt>Slippage, fees and tips</dt><dd class="is-tare">{sgn(-r.cost_sol, 3)}{THIN}SOL</dd>{/if}
        <dt class="tot">Made or lost on it</dt><dd class="tot"><Result value={r.result_sol} none="" /></dd>
        <dt>Running total after it</dt><dd>{sgn(r.run)}{THIN}SOL</dd>
      </dl>
      {#if r.cost_sol == null}<p class="note">Tare could not check this buy’s price against other trades, so its slippage is not known. What it made or lost is from the SOL in and out.</p>{/if}
      <div class="btns">
        <Button variant="primary" glyph="arrow-right" href={`#/costs?swap=${encodeURIComponent(r.key)}`}>See what this buy cost</Button>
        <Button variant="neutral" href={`#/token/${encodeURIComponent(r.mint)}`}>{r.label}</Button>
      </div>
    {:else if tab !== 'run' && pickedCell}
      {@const c = pickedCell}
      <h3 class="p-t">{c.label}</h3>
      <p class="muted p-s">{plural(c.trades, 'buy')} since sold</p>
      {#if c.too_few}<p>Too few to judge: Tare needs {trips?.min_trades} buys in a group before it says anything about it.</p>
      {:else}
        <dl class="rows">
          <dt class="tot">Made or lost</dt><dd class="tot"><Result value={c.result_sol} none="" /></dd>
          <dt>Made money</dt><dd>{num(c.wins)} of {num(c.trades)}</dd>
          <dt>A typical buy</dt><dd>{sgn(c.avg_sol, 3)}{THIN}SOL</dd>
          <dt>Trading costs, % of trade</dt><dd>{c.cost_share == null || c.cost_known < (trips?.min_trades ?? 10) ? (c.cost_known ? `${num(c.cost_known)} checked, too few` : 'none checked') : `${num(c.cost_share * 100, 1)}%, on ${num(c.cost_known)} checked`}</dd>
        </dl>
      {/if}
    {:else}
      <h3 class="p-t">Where it went</h3>
      <p class="muted p-s">{plural(money.closed, 'buy')} since sold, {dates}</p>
      <dl class="rows">
        {#if split}
          <dt>From the price change{split.rest ? `, ${num(tt.cost_known)} checked` : ''}</dt><dd>{sgn(split.before)}{THIN}SOL</dd>
          <dt>Slippage, fees and tips</dt><dd class="is-tare">{sgn(-tt.cost_sol)}{THIN}SOL</dd>
          {#if split.rest}<dt>{plural(split.rest, 'buy')} not checked</dt><dd>{sgn(split.restSol)}{THIN}SOL</dd>{/if}
        {/if}
        <dt class="tot">Made or lost</dt><dd class="tot"><Result value={money.net_sol} none="" /></dd>
      </dl>
      <p class="note">Pick a step on the line or a row in the list to see one buy.</p>
      {#if money.closed > 1}
        <Disclosure summary="How steady is this?">
          <dl class="rows">
            <dt>Buys that made money</dt><dd>{num(money.wins)} of {num(money.closed)}</dd>
            <dt>A typical buy</dt><dd>{sgn(money.typical_sol, 3)}{THIN}SOL</dd>
            <dt>Likely range of a typical buy</dt><dd>{sgn(money.typical_lo_sol, 3)} to {sgn(money.typical_hi_sol, 3)}{THIN}SOL</dd>
          </dl>
          <p class="note">{steadyWords}</p>
        </Disclosure>
      {/if}
      <Disclosure summary="Deepest fall">
        {#if money.fall_sol > 0}
          <dl class="rows">
            <dt>From a high to the low after it</dt><dd>{MINUS}{num(money.fall_sol, 2)}{THIN}SOL</dd>
            <dt>From</dt><dd>{money.fall_from_n ? `after buy ${money.fall_from_n}` : 'the start'}{money.fall_from_at ? `, ${dayMonth(money.fall_from_at)}` : ''}</dd>
            <dt>To</dt><dd>buy {money.fall_to_n}{money.fall_to_at ? `, ${dayMonth(money.fall_to_at)}` : ''}</dd>
          </dl>
          <p class="note">The shaded stretch on the line.</p>
        {:else}<p class="note">The running total never fell below a high it had reached.</p>{/if}
      </Disclosure>
      <div class="btns"><Button variant="neutral" href="#/rule">Against a simple rule</Button></div>
    {/if}
  </DetailPanel>
{/snippet}

<Page aside={view === 'ready' ? panel : undefined}>
  {#snippet lede()}
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to see what it made.
      {:else if view === 'loading'}Matching each sale to its buy.
      {:else if view === 'error'}Tare could not add up this wallet just now. Try again in a minute.
      {:else if view === 'empty'}No buy has been matched with a sale, {dates}, so there is nothing made or lost to show.
      {:else if tt}{W.S} {tt.result_sol < 0 ? 'lost' : 'made'} <Fig>{num(Math.abs(tt.result_sol), d)}{THIN}SOL</Fig> on the {plural(tt.closed, 'buy')} {W.has} since sold, {dates}.{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'ready' && tt && split}
      <CostCard label="Made or lost on the buys since sold" value={Math.abs(tt.result_sol)} {d} parts={split.parts} subject={wallet?.id} help="wallet:Made"
        sub={[`Tare checked ${num(tt.cost_known)} of the ${plural(tt.closed, 'buy')} ${W.has} since sold.`]}>
        {#snippet action()}<Button variant="primary" glyph="arrow-right" href="#/costs">{costButton}</Button>{/snippet}
      </CostCard>
    {:else if view === 'empty' || view === 'none'}
      <div class="card pad"><Button variant="primary" href="#/review">{view === 'none' ? 'Check a wallet' : 'See the review'}</Button></div>
    {:else if view === 'error'}
      <div class="card pad"><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div>
    {/if}
  {/snippet}

  {#if view === 'ready' || view === 'loading'}
  <Stage label="Profit and loss {dates}" tabs={TABS} bind:tab={() => tab, setTab} height={wellH}
    hint={tab === 'run' && view === 'ready' && picked < 0 ? 'Click a step to see that buy' : undefined}
    step={{ label: stepLabel, noun: tab === 'run' ? 'buy' : 'group', prev: () => step(-1), next: () => step(1) }}>
    {#snippet children({ tab: t })}
      {#if view === 'loading'}
        <p class="wait">The line grows as each sale is matched to its buy.<span class="ring" role="img" aria-label="Still adding up"></span></p>
      {:else if t === 'run'}
        <RunChart lines={[{ key: 'you', label: 'Made or lost', values: rows.map((r) => r.result_sol) },
          ...(split && !split.rest ? [{ key: 'gross', label: 'Price change alone', values: rows.map((r) => r.result_sol + (r.cost_sol ?? 0)), dashed: true }] : [])]} labels={rows.map((r) => `${r.label}, sold ${dayMonth(r.closed_at)}`)}
          picked={picked} onpick={(i) => pickBuy(i)} fall={money && money.fall_sol > 0 ? { from: money.fall_from_n, to: money.fall_to_n } : null}
          inkKey="money-run" aria="Running total of what was made or lost, buy by buy, in the order they were sold" />
      {:else}
        <RowsChart rows={cutRows} lo={cutSpan[0]} hi={cutSpan[1]} fmtTick={tick} head={cut?.label ?? ''} colA="Buys" colB="Made money" colBShort="Made money"
          picked={cell} onpick={(k) => pickCell(k)} label="Made or lost, {CUT_TAB[t]?.toLowerCase() ?? ''}" inkKey="money-{t}" rh={rowH(cutRows.length)} empty="No buys since sold." />
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if view === 'loading'}The line grows as each sale is matched to its buy.
      {:else if tab === 'run'}The running total, made or lost, one step per buy in the order it was sold, after slippage, fees and tips.{#if split && !split.rest}{" "}Dashed: the price change alone; the gap between the lines is what slippage, fees and tips took.{/if}{#if money && money.fall_sol > 0}{" "}Shaded: the deepest fall, <Fig>{MINUS}{num(money.fall_sol, 2)}{THIN}SOL</Fig>.{/if} <Credit />
      {:else}What each group of buys made or lost, in SOL. A group under {trips?.min_trades} buys shows its count only. Click a row to see it.{/if}
    {/snippet}
  </Stage>

  <Table title="{W.poss === 'Your' ? 'Your' : 'This wallet’s'} buys since sold" meta={view === 'ready' && tt ? `${num(tt.wins)} of ${plural(tt.closed, 'buy')} made money, newest sale first` : undefined}
    label="Buys since sold" columns={COLS} rows={view === 'ready' ? tableRows : []} rowKey={(r) => r.key} selected={tab === 'run' ? pick : null}
    hideOnPhone={['sold', 'held', 'size', 'cost', 'run']} solana="Trades from Solana" attribution={view === 'ready'}
    empty={view === 'loading' ? 'Buys show here as each sale is matched.' : 'No buy has been matched with a sale yet.'}
    onselect={(r, via) => { if (tab !== 'run') setTab('run'); pickBuy(r.n - 1, via === 'key' ? 'key' : 'pointer'); }}
    onopen={(r) => router.go(`#/costs?swap=${encodeURIComponent(r.key)}`)}>
    {#snippet cell(c, r)}
      {#if c.key === 'label'}<b class="tok" class:mono={r.mono}>{r.label}</b>
      {:else if c.key === 'sold'}<span class="muted">{localClock(r.closed_at)}</span>
      {:else if c.key === 'held'}{heldWords(r.hold_s)}
      {:else if c.key === 'size'}{num(r.bought_sol, 2)}
      {:else if c.key === 'result'}<Result value={r.result_sol} none="" />
      {:else if c.key === 'cost'}{#if r.cost_sol == null}<span class="muted">not known</span>{:else}<span class="is-tare">{num(r.cost_sol, 3)}</span>{/if}
      {:else if c.key === 'run'}{sgn(r.run)}{/if}
    {/snippet}
    {#snippet foot()}
      {#if newest.length > tableRows.length}<Button variant="neutral" onclick={() => (shown = tableRows.length + PAGE)}>Show {Math.min(PAGE, newest.length - tableRows.length)} more</Button> <span class="muted">{num(tableRows.length)} of {num(newest.length)} shown.</span>{/if}
      Click a row to see that buy. Times are in your time zone.{#if tt && tt.cost_known < tt.closed}{' '}{plural(tt.closed - tt.cost_known, 'buy')} {tt.closed - tt.cost_known === 1 ? 'has' : 'have'} a price Tare could not check; {tt.closed - tt.cost_known === 1 ? 'it counts' : 'they count'} in what was made or lost, from the SOL in and out.{/if}
    {/snippet}
  </Table>
  {/if}
</Page>

<style>
  .wait { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; gap: 10px; margin: 0; padding: 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .pad { padding: 20px 24px; }
  .p-t { margin: 0; font: 600 18px/1.3 var(--font-sans); }
  .p-s { margin: 2px 0 12px; font-size: var(--text-small); }
  .rows { display: grid; grid-template-columns: 1fr max-content; gap: 6px 0; margin: 0 0 12px; font-size: var(--text-small); }
  .rows dt { color: var(--fg-muted); }
  .rows dd { margin: 0; padding-left: 16px; text-align: right; font-variant-numeric: tabular-nums; }
  .rows .tot { color: var(--fg); font-weight: 600; border-top: 1px solid var(--border-subtle); padding-top: 6px; }
  .note { margin: 0 0 12px; font-size: var(--text-small); color: var(--fg-muted); }
  .btns { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
  .muted { color: var(--fg-muted); }
  .tok { font-weight: 500; }
  .tok.mono { font-weight: 400; }
  .is-tare { color: var(--tare-ink, inherit); }
</style>
