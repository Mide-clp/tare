<!--
  You against a simple rule (#/rule; buy=its first signature). Review's rule block, gone into: the same sentence as Review (RuleWords), from the same source
  (GET /api/wallets/{id}/trips, reviewOf on the server); the comparison card; the two running totals, this wallet in ink
  and the rule dashed; the panel (one buy, or the rule and how sure it is); and every buy compared, newest first.
-->
<script lang="ts">
  import { shell } from '../lib/shell/shell.svelte';
  import Credit from '../lib/components/Credit.svelte';
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Stage from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import RunChart from './wallet/RunChart.svelte';
  import FirstOn from '../lib/components/FirstOn.svelte';
  import RuleWords from './wallet/RuleWords.svelte';
  import Result from './wallet/Result.svelte';
  import { getWallet, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { firstRead } from '../lib/period';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { fromTo, MINUS, dayMonth, num, plural, THIN, walletName } from '../lib/format';
  import { restWhen } from '../lib/partial';
  import { getTrips, periodQuery, heldWords, localClock, screenKey, stillReading, zoneName, type Trip, type Trips } from './wallet/data';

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
  const blank = $derived(!!wallet && firstRead(wallet));
  const wid = $derived(wallet?.id ?? null);
  const q = $derived(periodQuery(wallet, shell.period));
  let shownFor = '';
  $effect(() => {
    // the buys of the period picked, with their sales; while the rest is read they fill in where they are
    const id = wid, qq = q, key = `${id}:${shell.period}`;
    void reload;
    if (key !== shownFor) { trips = null; shownFor = key; }
    failed = false;
    if (!id || blank) return;
    const ac = new AbortController();
    getTrips(id, qq, ac.signal).then((t) => (trips = t)).catch((e) => { if ((e as Error).name !== 'AbortError') failed = true; });
    return () => ac.abort();
  });
  const r = $derived(trips?.rule ?? null);
  // a buy too recent to compare yet: the rule's first result comes when the newest sold buy turns `hold` hours old
  const firstFrom = $derived.by(() => {
    const h = (trips?.rule_hold_h ?? 2) * 36e5;
    const xs = (trips?.closed ?? []).filter((x) => x.rule_sol == null).map((x) => +new Date(x.opened_at)).filter((t) => t + h > Date.now());
    return xs.length ? Math.min(...xs) : null;
  });
  const clockOf = (ms: number) => new Date(ms).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
  const firstAt = $derived.by(() => {
    if (firstFrom == null) return null;
    const at = firstFrom + (trips?.rule_hold_h ?? 2) * 36e5;
    const today = new Date().toDateString() === new Date(at).toDateString();
    return today ? `at ${clockOf(at)} today` : `at ${clockOf(at)} tomorrow`;
  });
  const view = $derived<'ready' | 'loading' | 'empty' | 'error' | 'none'>(
    session.loaded && !session.wallet ? 'none' : failed ? 'error' : !trips ? 'loading' : !trips.rule.trades ? 'empty' : 'ready');

  const you = $derived(!!wallet?.yours && !session.shared);
  const YOU = $derived(you ? 'You' : 'This wallet');
  const hold = $derived(trips?.rule_hold_h ?? 2);
  const dates = $derived(trips ? `from ${fromTo(trips.range.from, trips.range.to)}` : '');
  const kicker = $derived([wallet ? walletName(wallet) : null, trips ? `${fromTo(trips.range.from, trips.range.to)}` : null]);
  const unsure = $derived(!!r && r.lo_sol <= 0 && r.hi_sol >= 0);
  const ahead = $derived(!!r && r.diff_sol >= 0);

  // ---- the buys compared, in the order they were made ------------------------------------------------------------
  type Row = Trip & { key: string; n: number; rule: number; diff: number; label: string; mono: boolean };
  const rows = $derived.by<Row[]>(() => (trips?.closed ?? []).filter((x) => x.rule_sol != null)
    .sort((a, b) => +new Date(a.opened_at) - +new Date(b.opened_at))
    .map((x, i) => ({ ...x, key: x.signatures[0], n: i + 1, rule: x.rule_sol!, diff: x.result_sol - x.rule_sol!, label: x.symbol || x.mint.slice(0, 4), mono: !x.symbol })));
  const newest = $derived(rows.slice().reverse());

  const q0 = router.route.query;
  let pick = $state<string | null>(q0.get('buy'));
  let sheet = $state(false);
  $effect(() => { const q = { buy: pick }; untrack(() => router.setQuery(q)); });
  const picked = $derived(pick ? rows.findIndex((x) => x.key === pick) : -1);
  const pickedRow = $derived(picked >= 0 ? rows[picked] : null);
  function pickBuy(i: number, via: 'pointer' | 'key' = 'pointer') {
    if (!rows.length) return;
    pick = rows[Math.max(0, Math.min(rows.length - 1, i))].key;
    if (via === 'pointer') sheet = true;
  }
  const step = (d: number) => { if (view === 'ready') pickBuy(picked < 0 ? (d > 0 ? 0 : rows.length - 1) : picked + d, 'key'); };
  const sgn = (v: number, d = 2) => `${v > 0 ? '+' : v < 0 ? MINUS : ''}${num(Math.abs(v), d)}`;
  const hoursWords = (s: number) => (s < 86400 ? `${num(s / 3600, 1)} hours` : `${num(s / 86400, 1)} days`);

  const COLS = [
    { key: 'label', label: 'Token', width: '96px', phoneWidth: '76px' },
    { key: 'when', label: 'Bought', width: '112px' },
    { key: 'held', label: 'Held for' },
    { key: 'size', label: 'Put in, SOL', align: 'right' as const, figure: true, width: '84px' },
    { key: 'you', label: 'Made or lost', align: 'right' as const, figure: true, width: '150px' },
    { key: 'rule', label: 'The rule, SOL', align: 'right' as const, figure: true, width: '104px' },
    { key: 'diff', label: 'Difference, SOL', align: 'right' as const, figure: true, width: '112px', phoneWidth: '104px' },
  ];

  $effect(() => addKeys('You against a simple rule', [
    { label: 'Next or previous buy', keys: ['→', '←'] },
    { label: 'Open the picked buy in What it cost', keys: ['enter'] },
    { label: 'Clear the pick', keys: ['esc'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    if (e.key === 'ArrowRight') { step(1); e.preventDefault(); }
    else if (e.key === 'ArrowLeft') { step(-1); e.preventDefault(); }
    else if (e.key === 'Enter' && pickedRow && !(e.target as HTMLElement)?.closest('a, button, [role="button"], summary')) router.go(`#/costs?swap=${encodeURIComponent(pickedRow.key)}`);
    else if (e.key === 'Escape') { pick = null; sheet = false; }
  }
</script>

<svelte:window onkeydown={onkey} />

{#snippet how()}
  <Disclosure summary="How the rule is worked out">
    <p class="note">For each buy, the rule sells the same tokens {hold} hours later at that pool’s price. It keeps the slippage, fees and tips of the real sale. A buy is left out when the pool had no trades then. Prices from CoinGecko.</p>
  </Disclosure>
{/snippet}

{#snippet panel()}
  <DetailPanel kind={pickedRow ? `Buy ${pickedRow.n} of ${rows.length}` : 'The rule'} bind:open={sheet} onclose={() => (sheet = false)}>
    {#if view !== 'ready' || !r}
      <p class="muted">{view === 'loading' ? 'Comparing the buys with the rule.' : 'No buys to compare yet.'}</p>
      {@render how()}
    {:else if pickedRow}
      {@const x = pickedRow}
      <h3 class="p-t">Buy of {x.label}</h3>
      <p class="muted p-s">{localClock(x.opened_at)} {zoneName()}, {num(x.bought_sol, 2)}{THIN}SOL. {you ? 'You' : 'It'} held it {heldWords(x.hold_s)}.</p>
      <dl class="rows">
        <dt>{YOU} made or lost</dt><dd><Result value={x.result_sol} none="" /></dd>
        <dt>Selling at {hold} hours would have</dt><dd><Result value={x.rule} none="" /></dd>
        <dt class="tot">Difference</dt><dd class="tot">{sgn(x.diff, 3)}{THIN}SOL</dd>
      </dl>
      <p class="note">{x.diff >= 0 ? `Holding ${hoursWords(x.hold_s)} did better than selling at ${hold}.` : `Selling at ${hold} hours would have done better than holding ${hoursWords(x.hold_s)}.`}</p>
      <div class="btns">
        <Button variant="primary" glyph="arrow-right" href={`#/costs?swap=${encodeURIComponent(x.key)}`}>See what this buy cost</Button>
        <Button variant="neutral" href={`#/token/${encodeURIComponent(x.mint)}`}>{x.label}</Button>
      </div>
    {:else}
      <h3 class="p-t">Sell {hold} hours after each buy</h3>
      <dl class="rows">
        <dt>{YOU} made or lost</dt><dd><Result value={r.actual_sol} none="" /></dd>
        <dt>The rule would have</dt><dd><Result value={r.rule_sol} none="" /></dd>
        <dt class="tot">{unsure ? 'Apart by' : ahead ? (you ? 'You did better by' : 'It did better by') : 'The rule did better by'}</dt><dd class="tot">{num(Math.abs(r.diff_sol), 2)}{THIN}SOL</dd>
      </dl>
      <p class="note">{unsure ? 'Neither way of selling clearly did better. A written exit plan makes the selling a choice, not a reaction.' : ahead ? `Holding past ${hold} hours paid off more often than not. A written exit plan keeps that habit when prices move fast.` : `Selling sooner would have done better. A written exit plan can do that for ${you ? 'you' : 'the wallet'}.`}</p>
      <Disclosure summary="How sure is this?">
        <dl class="rows">
          <dt>Buys compared</dt><dd>{num(r.trades)}</dd>
          <dt>Buys with no price {hold} hours later</dt><dd>{num(r.left_out)}</dd>
          <dt>Likely range of the difference</dt><dd>{sgn(r.lo_sol)} to {sgn(r.hi_sol)}{THIN}SOL</dd>
        </dl>
        <p class="note">{r.lo_sol > 0 ? `The whole range is above zero, so ${you ? 'you' : 'it'} likely did better.` : r.hi_sol < 0 ? 'The whole range is below zero, so the rule likely did better.' : 'The range runs both sides of zero, so it could go either way.'}{r.trades < 30 ? ` Tare wants 30 buys before it calls it; ${you ? 'you have' : 'this wallet has'} ${r.trades}.` : ''}</p>
      </Disclosure>
      {@render how()}
      <p class="note">Pick a buy on the chart or in the list to compare it.</p>
    {/if}
  </DetailPanel>
{/snippet}

<Page aside={view === 'ready' ? panel : undefined}>
  {#snippet lede()}
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to compare it with the rule.
      {:else if view === 'loading'}Comparing the buys with the rule.
      {:else if view === 'error'}Tare could not add up this wallet just now. Try again in a minute.
      {:else if view === 'empty'}{!trips?.totals.closed ? `Nothing sold yet, ${dates}. Each buy is compared with the rule once it is sold.` : firstAt ? `The rule's first result comes ${firstAt}.` : `The simple rule sells every buy ${hold} hours after it. ${wallet?.resume_at ? `Tare has not looked up those prices yet; they follow ${restWhen(wallet)}.` : `Tare found no price ${hold} hours after ${you ? 'your' : 'these'} buys: their pools had no trades close to then.`}`}
      {:else if r}<RuleWords {r} {hold} {you} part="sentence" />{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'ready' && r}
      <section class="card cmp" aria-label="{YOU} against the rule">
        <div class="cmp-read">
          <p class="cmp-fig"><span class="fig-v">{num(Math.abs(r.diff_sol), 2)}</span><span class="fig-u">{THIN}SOL</span></p>
          <p class="muted cmp-w">{unsure ? 'apart from the rule; no clear winner' : ahead ? 'better than the rule' : 'worse than the rule'}, on {plural(r.trades, 'buy')}</p>
          {#if r.trades < 30}<p class="small-s" title="Tare wants 30 buys before it calls it.">Only {r.trades} buys</p>{/if}
          <Button variant="primary" glyph="arrow-right" href="#/exits">Plan when to sell</Button>
        </div>
        <div class="rule-bars">
          {#each [[YOU, r.actual_sol, 'ink'], ['The rule', r.rule_sol, 'faint']] as [w, v, k] (w)}
            {@const m = Math.max(1e-9, Math.abs(r.actual_sol), Math.abs(r.rule_sol))}
            <span class="rb-l">{w}</span><span class="rb-t"><i class="rb-b rb-{k}" class:neg={+v < 0} style:width="{(Math.abs(+v) / m) * 50}%"></i></span><span class="rb-v">{sgn(+v)}{THIN}SOL</span>
          {/each}
        </div>
        <p class="note cmp-n"><RuleWords {r} {hold} {you} part="note" total={trips?.totals.closed ?? 0} /></p>
      </section>
    {:else if view === 'empty' && firstAt}
      <FirstOn when={firstAt} why={`${you ? 'Your' : 'Its'} first buy still waiting was at ${clockOf(firstFrom!)}, so its price ${hold} hours later is not known yet. The rule's first result comes then, and one more for each buy as it turns ${hold} hours old.`}>
        <Button variant="primary" glyph="arrow-right" href="#/costs">See what {you ? 'your' : 'its'} trades cost</Button>
      </FirstOn>
    {:else if view === 'empty' && trips?.totals.closed}
      <div class="card pad"><p class="pad-p">Buys from now on are compared as each turns {hold} hours old, when their pool has trades then. Meanwhile, What it cost shows what each trade cost.</p><Button variant="primary" glyph="arrow-right" href="#/costs">See what {you ? 'your' : 'its'} trades cost</Button></div>
    {:else if view !== 'loading'}
      <div class="card pad">{#if view === 'error'}<Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button>{:else}<Button variant="primary" href="#/review">See the review</Button>{/if}</div>
    {/if}
  {/snippet}

  {#if view === 'ready' || view === 'loading'}
  <Stage label="{YOU} against the rule {dates}" tabs={[{ key: 'run', label: 'Running total' }]}
    hint={view === 'ready' && picked < 0 ? 'Click a step to compare that buy' : undefined}
    step={{ label: view === 'ready' ? (picked >= 0 ? `Buy ${num(picked + 1)} of ${num(rows.length)}` : plural(rows.length, 'buy')) : null, noun: 'buy', prev: () => step(-1), next: () => step(1) }}>
    {#snippet children()}
      {#if view === 'loading'}
        <p class="wait">Each buy is compared once the price {hold} hours later is known.<span class="ring" role="img" aria-label="Still comparing"></span></p>
      {:else}
        <RunChart lines={[{ key: 'you', label: YOU, values: rows.map((x) => x.result_sol) }, { key: 'rule', label: 'The rule', values: rows.map((x) => x.rule), dashed: true }]}
          labels={rows.map((x) => `${x.label}, bought ${dayMonth(x.opened_at)}`)} picked={picked} onpick={(i) => pickBuy(i)}
          inkKey="rule-run" aria="Running totals, {YOU.toLowerCase()} against selling each buy {hold} hours later" />
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if view === 'loading'}Each buy is compared once the price {hold} hours later is known.
      {:else}<span class="lg"><i class="sw ink"></i>{YOU}</span><span class="lg"><i class="sw dash"></i>The rule: sell {hold} hours after each buy</span> Both added up buy by buy, after slippage, fees and tips. <Credit />{/if}
    {/snippet}
  </Stage>

  <Table title="Buys compared" meta={view === 'ready' ? `${plural(rows.length, 'buy')}, newest first` : undefined} label="Buys compared" columns={COLS}
    rows={view === 'ready' ? newest : []} rowKey={(x) => x.key} selected={pick} hideOnPhone={['when', 'held', 'size', 'rule']} solana="Trades from Solana" attribution={view === 'ready'}
    empty="Buys show here once each is compared."
    onselect={(x, via) => pickBuy(x.n - 1, via === 'key' ? 'key' : 'pointer')}
    onopen={(x) => router.go(`#/costs?swap=${encodeURIComponent(x.key)}`)}>
    {#snippet cell(c, x)}
      {#if c.key === 'label'}<b class="tok" class:mono={x.mono}>{x.label}</b>
      {:else if c.key === 'when'}<span class="muted">{localClock(x.opened_at)}</span>
      {:else if c.key === 'held'}{heldWords(x.hold_s)}
      {:else if c.key === 'size'}{num(x.bought_sol, 2)}
      {:else if c.key === 'you'}<Result value={x.result_sol} none="" />
      {:else if c.key === 'rule'}{sgn(x.rule, 3)}
      {:else if c.key === 'diff'}{sgn(x.diff, 3)}{/if}
    {/snippet}
    {#snippet foot()}Click a row to compare one buy. Difference: what {you ? 'you' : 'this wallet'} made less what the rule would have. Times are in your time zone.{#if r?.left_out}{' '}{plural(r.left_out, 'buy')} with no price {hold} hours later {r.left_out === 1 ? 'is' : 'are'} not listed.{/if}{/snippet}
  </Table>
  {/if}
</Page>

<style>
  .wait { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; gap: 10px; margin: 0; padding: 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .pad { padding: 20px 24px; }
  .pad-p { margin: 0 0 12px; max-width: 60ch; }
  .cmp { padding: 20px 24px; display: grid; grid-template-columns: minmax(220px, max-content) 1fr; gap: 12px 32px; align-items: center; }
  .cmp-read p { margin: 0 0 6px; }
  .cmp-fig { font: 600 44px/1 var(--font-sans); font-variant-numeric: tabular-nums; }
  .fig-u { font-size: 18px; font-weight: 500; color: var(--fg-muted); }
  .cmp-w { font-size: var(--text-small); }
  .small-s { font-size: var(--text-small); color: var(--fg-warning, var(--fg-muted)); }
  .cmp-n { grid-column: 1 / -1; }
  .rule-bars { display: grid; grid-template-columns: max-content 1fr max-content; gap: 10px 12px; align-items: center; font-size: var(--text-small); }
  .rb-t { position: relative; height: 12px; }
  .rb-t::before { content: ''; position: absolute; left: 50%; top: -4px; bottom: -4px; width: 1px; background: var(--border-strong); }
  .rb-b { position: absolute; top: 0; bottom: 0; left: 50%; border-radius: 3px; }
  .rb-b.neg { left: auto; right: 50%; }
  .rb-ink { background: var(--fg); }
  .rb-faint { background: var(--fg-muted); opacity: 0.5; }
  .rb-v { font-variant-numeric: tabular-nums; text-align: right; }
  @media (width < 720px) { .cmp { grid-template-columns: 1fr; } }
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
  .lg { display: inline-flex; align-items: center; gap: 6px; margin-right: 14px; white-space: nowrap; }
  .sw { display: inline-block; width: 18px; height: 0; border-top: 2px solid var(--fg); }
  .sw.dash { border-top: 1.5px dashed var(--fg-muted); }
</style>
