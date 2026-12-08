<!--
  Exits (#/exits; #/rule opens it too; exit=an exit's key, token= and step= for the plan). Two parts on one page.
  At the top, what exit would have suited you, worked out by itself: the wallet's sold buys in the period, replayed against
  simple exits (sell after 15 minutes, 1, 2, 6 or 24 hours; +50%; −30%; +50% or −30%), with the same costs, from the
  pool's prices over the 24 hours after each buy (GET /api/wallets/{id}/trips, exit_report; review.ExitsOf). Leads with
  what the wallet did, then the best exit and its difference, and how sure in words; then the wallet's own habits; a
  small chart of each exit against what was done; and the table of exits. A wallet with too few priced buys says so,
  with the count. Buys are priced pool by pool and show as they come: a buy priced only to the hour counts for every
  exit but the 15-minute and 1-hour ones, which are compared on the buys they could be priced on (the others as sold).
  How far the pricing has come is the one status line above the page (lib/readstate).
  Below, optional: Plan your next sells (exits/PlanSection) for the tokens still held, a new plan starting from the exit
  that suited the wallet best (planFrom), and each plan against the sales once it exists.
-->
<script lang="ts">
  import { shell } from '../lib/shell/shell.svelte';
  import Credit from '../lib/components/Credit.svelte';
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Table from '../lib/components/Table.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import HelpMark from '../lib/components/HelpMark.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import { getWallet, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { firstRead, partRead } from '../lib/period';
  import { signedFig } from '../lib/headline';
  import type { Figures } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import { fromTo, MINUS, num, pct, plural, THIN, walletName } from '../lib/format';
  import { getTrips, periodQuery, stillReading, type ExitResult, type Trips } from './wallet/data';
  import { bestOf, exitSentence, exitTotal, holdWords, MIN_EXIT_BUYS, partWords, planFrom, solWords, rangeWords, noPricesWords, soFarWords, toDayWords, toHourWords, tooFewWords } from './wallet/exitwords';
  import PlanSection from './exits/PlanSection.svelte';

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
    const id = wid, qq = q, key = `${id}:${shell.period}`;
    void reload;
    if (key !== shownFor) { trips = null; shownFor = key; }
    failed = false;
    if (!id || blank) return;
    const ac = new AbortController();
    getTrips(id, qq, ac.signal).then((t) => (trips = t)).catch((e) => { if ((e as Error).name !== 'AbortError') failed = true; });
    return () => ac.abort();
  });
  // buys still waiting are priced in the background, pool by pool: look again every few seconds while that runs,
  // every minute otherwise, and not at all once the day's limit stopped it
  const pricing = $derived(!!session.wallet?.buy_prices?.running);
  $effect(() => {
    const r = trips?.exit_report;
    if (!r?.waiting || session.wallet?.resume_at) return;
    const t = setTimeout(() => (reload += 1), pricing ? 8000 : 60000);
    return () => clearTimeout(t);
  });

  const r = $derived(trips?.exit_report ?? null);
  /** the period's one result (sold plus still held, today's prices), as on Review and Profit and loss: Exits' own
   *  figure is only the sold buys it could price, and says so beside it */
  const figs = $derived((trips as (Trips & { figures?: Figures | null }) | null)?.figures ?? null);
  const partly = $derived(wallet ? partRead(wallet, shell.period) : null);
  // how far the buys' prices have come, and when the rest arrive: the pace seen on this page since it opened
  let first = $state<{ t: number; n: number } | null>(null);
  $effect(() => {
    const n = r?.buys;
    if (n == null) return;
    untrack(() => { if (!first || n < first.n) first = { t: Date.now(), n }; });
  });
  const resume = $derived(session.wallet?.resume_at ? new Date(session.wallet.resume_at) : null);
  const eta = $derived.by(() => {
    if (!r?.waiting || !first || r.buys <= first.n) return null;
    const rate = (r.buys - first.n) / (Date.now() - first.t);
    return rate > 0 ? new Date(Date.now() + r.waiting / rate) : null;
  });
  const view = $derived<'ready' | 'loading' | 'few' | 'error' | 'none'>(
    session.loaded && !session.wallet ? 'none' : failed ? 'error' : !trips ? 'loading' : !r || r.buys < MIN_EXIT_BUYS ? 'few' : 'ready');
  const you = $derived(!!wallet?.yours && !session.shared);
  const YOU = $derived(you ? 'You' : 'This wallet');
  const dates = $derived(trips ? `from ${fromTo(trips.range.from, trips.range.to)}` : '');
  const kicker = $derived([wallet ? walletName(wallet) : null, trips ? fromTo(trips.range.from, trips.range.to) : null]);
  const best = $derived(r ? bestOf(r) : null);
  // a new plan for a held token starts from the exit that suited the wallet best
  const plan = $derived(planFrom(r, you));
  const sgn = (v: number) => `${v > 0 ? '+' : v < 0 ? MINUS : ''}${num(Math.abs(v), Math.abs(v) >= 10 ? 1 : 2)}`;

  // ---- the chart: each exit against what was done ---------------------------------------------------------------
  type Bar = { key: string; label: string; sub: string; v: number; done?: boolean; none?: boolean };
  // "Sell at +50%, or after 24 hours": the name, then its condition in the quiet colour
  const split = (l: string) => { const i = l.indexOf(', '); return i < 0 ? [l, ''] : [l.slice(0, i), l.slice(i + 2)]; };
  // an exit priced on fewer buys counts the rest as sold, so every bar is over the same buys
  const bars = $derived<Bar[]>(r ? [{ key: 'done', label: you ? 'What you did' : 'What it did', sub: '', v: r.actual_sol, done: true },
    ...r.exits.map((e) => { const [l, sub] = split(e.label); return { key: e.key, label: l, sub, v: exitTotal(r, e), none: !e.buys }; })] : []);
  // bars grow from zero; with a loss among them zero moves right so both sides fit
  const lo = $derived(Math.min(0, ...bars.filter((b) => !b.none).map((b) => b.v)));
  const hi = $derived(Math.max(1e-9, ...bars.filter((b) => !b.none).map((b) => b.v)));
  const at = (v: number) => ((v - lo) / (hi - lo || 1)) * 100;

  // ---- the picked exit ------------------------------------------------------------------------------------------
  let pick = $state<string | null>(router.route.query.get('exit'));
  $effect(() => { const qx = { exit: pick }; untrack(() => router.setQuery(qx)); });
  const picked = $derived<ExitResult | null>(r?.exits.find((e) => e.key === pick && e.buys > 0) ?? best);
  function choose(k: string) {
    pick = k;
    // on a narrow screen the exit's panel sits under the bars: bring it into view
    if (matchMedia('(width < 1100px)').matches) requestAnimationFrame(() => document.getElementById('one-exit')?.scrollIntoView({ behavior: 'smooth', block: 'nearest' }));
  }
  const toPlan = () => document.getElementById('plan-h')?.scrollIntoView({ behavior: 'smooth' });

  const COLS = [
    { key: 'label', label: 'Exit' },
    { key: 'res', label: 'Result', align: 'right' as const, figure: true, width: '120px' },
    { key: 'diff', label: 'Against what you did', width: '176px' },
    { key: 'sure', label: 'How sure', width: '144px' },
  ];
</script>

{#snippet how()}
  <Disclosure summary="How the exits are worked out">
    <p class="note">Each exit sells the same tokens at that pool’s price at the exit. It pays the slippage, fees and tips of the real sale. A price exit sells at its price the first time the pool reached it, else after 24 hours. When one step reached both +50% and −30%, the stop is taken. Only buys with prices for the 24 hours after them count.</p>
    <p class="note">Prices are the pool’s hourly prices, and its 5-minute prices for the first hour where CoinGecko still has them. A buy with prices only to the hour counts for every exit but the 15-minute and 1-hour ones. There, it counts as sold. Where a pool has no hourly prices, its daily ones are used, to the day, for the price exits only. Prices from CoinGecko.</p>
  </Disclosure>
{/snippet}

{#snippet res(v: number)}<span class="res"><Icon name={v >= 0 ? 'trending-up' : 'trending-down'} size={14} />{sgn(v)}{THIN}SOL</span>{/snippet}
{#snippet against(e: ExitResult)}<StateChip tone={e.diff_sol >= 0 ? 'ok' : 'muted'} icon={e.diff_sol >= 0 ? 'trending-up' : 'trending-down'}>{solWords(e.diff_sol)} {e.diff_sol >= 0 ? 'better' : 'worse'}</StateChip>{/snippet}
{#snippet sure(e: ExitResult)}<StateChip tone={e.sure === 'likely' ? 'ok' : 'muted'}>{e.sure === 'likely' ? 'Likely' : 'Can’t tell yet'}</StateChip>{/snippet}

<Page>
  {#snippet lede()}
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to see which exit would have suited it.
      {:else if view === 'loading'}Comparing the buys with simple exits.
      {:else if view === 'error'}Tare could not add up this wallet just now. Try again in a minute.
      {:else if view === 'few' && r}{!trips?.totals.closed ? `Nothing sold yet, ${dates}. Each buy is compared once it is sold.` : r.waiting ? soFarWords(r, you, resume, eta) : tooFewWords(r, you)}
      {:else if r}{exitSentence(r, you)}{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if r?.waiting && (view === 'ready' || view === 'few')}
      <section class="card sofar" aria-label="Prices so far" role="status" aria-live="polite">
        {#if view === 'ready'}<p class="sofar-h"><b>{soFarWords(r, you, resume, eta)}</b></p>{/if}
        <div class="sofar-m" role="progressbar" aria-label="Sold buys with prices" aria-valuemin={0} aria-valuemax={r.buys + r.waiting} aria-valuenow={r.buys}><span style:width="{Math.max(2, (r.buys / (r.buys + r.waiting)) * 100)}%"></span></div>
        {#if r.buys < MIN_EXIT_BUYS}<p class="note sofar-p">The exits show once {MIN_EXIT_BUYS} sold buys have prices for the 24 hours after them.</p>{/if}
      </section>
    {/if}
    {#if view === 'ready' || view === 'few'}<h2 class="sec-h">What exit would have suited {you ? 'you' : 'this wallet'}<HelpMark label="What exit would have suited {you ? 'you' : 'this wallet'}" kind="heading" /></h2>{/if}
    {#if view === 'ready' && r}
      <section class="card fit" aria-label="Each exit against what was done">
        <div class="fit-bars">
          <div class="bars" style:--done="{at(r.actual_sol)}%">
            {#each bars as b (b.key)}
              <button type="button" class="bar-r" class:is-done={b.done} class:is-best={b.key === r.best && best && best.diff_sol > 0} aria-pressed={b.done ? undefined : picked?.key === b.key}
                disabled={b.done || b.none} onclick={() => choose(b.key)} aria-label="{b.label}{b.sub ? `, ${b.sub}` : ''}: {b.v >= 0 ? 'made' : 'lost'} {solWords(b.v)}">
                <span class="bl"><span class="bl-t"><b class="bl-n">{b.label}</b>{#if b.sub}{' '}<span class="muted bl-s">{b.sub}</span>{/if}{#if b.key === r.best && best && best.diff_sol > 0}<StateChip tone="ok" help={null}>Best</StateChip>{/if}</span>{#if !b.done && r.exits.find((e) => e.key === b.key) && partWords(r, r.exits.find((e) => e.key === b.key)!)}<span class="muted part">{partWords(r, r.exits.find((e) => e.key === b.key)!)}</span>{/if}</span>
                <span class="bt">{#if !b.none}<i class="bb" class:neg={b.v < 0} style:left="{Math.min(at(0), at(b.v))}%" style:width="{Math.abs(at(b.v) - at(0))}%"></i>{/if}{#if !b.done}<i class="bd" aria-hidden="true"></i>{/if}</span>
                <span class="bv">{#if b.none}<span class="muted">No prices yet</span>{:else}{@render res(b.v)}{/if}</span>
              </button>
            {/each}
          </div>
          <p class="note key"><span class="key-k"><span class="key-d" aria-hidden="true"></span>{you ? 'What you did' : 'What it did'}</span>{' '}On the {plural(r.buys, 'sold buy')} Tare could price {dates}: <b class="fig">{signedFig(r.actual_sol)}</b>, after slippage, fees and tips. Click an exit to see it beside what {you ? 'you' : 'it'} did.{#if toHourWords(r)}{' '}{toHourWords(r)} There, they count as sold.{/if}{#if toDayWords(r)}{' '}{toDayWords(r)}{/if}{#if noPricesWords(r)}{' '}{noPricesWords(r)}{/if} <Credit /></p>
          {#if figs && figs.trades}<p class="note one-res">{you ? 'Your' : 'Its'} result {dates}{partly ? ' so far' : ''}, sold and still held: <b class="fig">{signedFig(figs.total_sol)}</b>. <a class="lnk" href="#/money">See Profit and loss</a></p>{/if}
        </div>
        {#if picked}
          <aside class="one" id="one-exit" aria-label="One exit">
            <p class="one-k">One exit</p>
            <h3 class="p-t">{split(picked.label)[0]}{#if split(picked.label)[1]}<span class="muted p-s">, {split(picked.label)[1]}</span>{/if}</h3>
            <dl class="rows">
              <dt>{YOU} {r.actual_sol >= 0 ? 'made' : 'lost'}</dt><dd>{@render res(r.actual_sol)}</dd>
              <dt>This exit would have {exitTotal(r, picked) >= 0 ? 'made' : 'lost'}</dt><dd>{@render res(exitTotal(r, picked))}</dd>
              <dt class="tot">{picked.diff_sol >= 0 ? 'Better by' : 'Worse by'}</dt><dd class="tot">{num(Math.abs(picked.diff_sol), 2)}{THIN}SOL</dd>
            </dl>
            <p class="note sure-l">{@render sure(picked)} {rangeWords(picked)}{#if picked.to_hour}{' '}Most of these buys were held under an hour, and their prices are known only to the hour, so Tare can’t call it likely.{/if}{#if picked.buys < r.buys}{' '}It covers {num(picked.buys)} of {num(r.buys)} buys, the ones with prices to 5 minutes; the rest count as sold.{/if}</p>
            <Button variant="primary" glyph="arrow-down" onclick={toPlan}>Plan {you ? 'your' : 'its'} next sells</Button>
          </aside>
        {/if}
      </section>
      <h2 class="sec-h2">{you ? 'Your' : 'Its'} habits, from {you ? 'your' : 'its'} own trades<HelpMark label="{you ? 'Your' : 'Its'} habits, from {you ? 'your' : 'its'} own trades" kind="heading" /></h2>
      <div class="hab">
        <div class="card tile"><p class="t-k">Held a winner</p><p class="t-v">{r.habits.wins ? holdWords(r.habits.win_hold_s) : 'No winners'}</p><p class="note">typical, against {r.habits.losses ? holdWords(r.habits.loss_hold_s) : 'no losses'} for a loser</p></div>
        <div class="card tile"><p class="t-k">Up, then sold at a loss</p><p class="t-v">{num(r.habits.up_then_loss)} of {num(r.habits.up_of)}</p><p class="note">buys up, after fees, tips and price moves, at some point in their first 24 hours, then sold at a loss</p></div>
        <div class="card tile"><p class="t-k">Gains given back</p><p class="t-v">{r.habits.given_back == null ? 'None to give back' : pct(r.habits.given_back * 1e4, 0)}</p><p class="note">of the gain at each buy’s peak, in its first 24 hours, before the sale</p></div>
      </div>
    {:else if view === 'few'}
      <div class="card pad"><p class="pad-p">{!r?.waiting ? 'Each buy is compared once it is sold and its 24 hours have passed.' : session.wallet?.resume_at ? 'The prices for the rest come once the day’s limit resets, as the status above says.' : 'Prices come in pool by pool. This page fills in as they arrive.'}</p><Button variant="primary" glyph="arrow-right" href="#/costs">See what {you ? 'your' : 'its'} trades cost</Button></div>
    {:else if view === 'error'}
      <div class="card pad"><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div>
    {:else if view === 'none'}
      <div class="card pad"><Button variant="primary" href="#/review">See the review</Button></div>
    {/if}
  {/snippet}

  {#if view === 'ready' && r}
    <Table title="Each exit" meta="{plural(r.buys, 'sold buy')} {dates}" label="Each exit" columns={COLS}
      rows={r.exits} rowKey={(e) => e.key} selected={picked?.key ?? null} hideOnPhone={['sure']} attribution
      onselect={(e) => choose(e.key)}>
      {#snippet cell(c, e)}
        {#if c.key === 'label'}{split(e.label)[0]}{#if split(e.label)[1]}{' '}<span class="muted part">{split(e.label)[1]}</span>{/if}{#if partWords(r, e)}{' '}<span class="muted part">{partWords(r, e)}</span>{/if}
        {:else if c.key === 'res'}{#if e.buys}{@render res(exitTotal(r, e))}{:else}<span class="muted">No prices yet</span>{/if}
        {:else if c.key === 'diff'}{#if e.buys}{@render against(e)}{/if}
        {:else if c.key === 'sure'}{#if e.buys}{@render sure(e)}{/if}{/if}
      {/snippet}
      {#snippet foot()}Likely: the whole range is on one side of what {you ? 'you' : 'it'} did. Click an exit to see it beside what {you ? 'you' : 'it'} did.{#if r.waiting}{' '}{plural(r.waiting, 'more sold buy')} {r.waiting === 1 ? 'is' : 'are'} not counted yet: {r.waiting === 1 ? 'its' : 'their'} prices are still to come.{/if}{#if toHourWords(r)}{' '}{toHourWords(r)}{/if}{/snippet}
    </Table>
    {@render how()}
  {/if}
  {#if view !== 'none'}
    <PlanSection prefill={plan.steps} prefillWords={plan.words} startWords={plan.start} {you} />
  {/if}
</Page>

<style>
  .pad { padding: 20px 24px; }
  .sofar { padding: 12px 16px; display: flex; flex-direction: column; gap: 6px; margin-bottom: 12px; }
  .sofar-h { margin: 0; font-variant-numeric: tabular-nums; }
  .sofar-m { height: 6px; border-radius: 3px; overflow: hidden; background: var(--bg-sunk); }
  .sofar-m span { display: block; height: 100%; background: var(--fg); transition: width 400ms ease; }
  .sofar-p { margin: 0; }
  .sec-h { margin: 0; display: flex; align-items: center; gap: 4px; font: 600 var(--text-body)/1.3 var(--font-sans); }
  .pad-p { margin: 0 0 12px; max-width: 60ch; }
  .sec-h2 { margin: 8px 0 0; display: flex; align-items: center; gap: 4px; font: 600 var(--text-body)/1.3 var(--font-sans); }
  /* the bars and the one exit beside them, a hairline apart; under 1100 px the exit drops below */
  .fit { display: grid; grid-template-columns: 1fr 300px; padding: 0; }
  .fit-bars { padding: 16px 20px; min-width: 0; }
  .one { padding: 16px 20px; border-left: 1px solid var(--border-subtle); }
  @media (width < 1100px) { .fit { grid-template-columns: 1fr; } .one { border-left: 0; border-top: 1px solid var(--border-subtle); } }
  .bars { display: grid; grid-template-columns: minmax(200px, max-content) 1fr max-content; }
  .bar-r { display: contents; font: inherit; color: inherit; text-align: left; cursor: pointer; }
  .bar-r > span { padding: 8px 0; font-size: var(--text-small); border-bottom: 1px solid var(--border-subtle); }
  .bar-r:last-child > span { border-bottom: 0; }
  .bar-r:disabled { cursor: default; }
  .bar-r:hover:not(:disabled) > span, .bar-r[aria-pressed="true"] > span { background: var(--bg-sunk); }
  .bar-r[aria-pressed="true"] .bl { box-shadow: inset 3px 0 0 var(--tare); }
  .bar-r:focus-visible { outline: none; }
  .bar-r:focus-visible .bl { outline: 2px solid var(--focus, var(--tare-ink)); outline-offset: -2px; }
  .bl { display: flex; flex-direction: column; justify-content: center; gap: 2px; padding-left: 10px !important; padding-right: 12px !important; }
  .bl-t { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 6px; }
  .bl-n { font-weight: 400; }
  .is-done .bl-n { font-weight: 600; }
  .bl-s { font-size: 12px; }
  .bt { position: relative; min-width: 80px; box-shadow: inset -12px 0 0 var(--bg-card); }
  .bar-r[aria-pressed="true"] .bt, .bar-r:hover:not(:disabled) .bt { box-shadow: none; }
  .bb { position: absolute; top: calc(50% - 4px); height: 8px; border-radius: 2px; background: var(--fg-muted); opacity: .6; }
  /* a loss: an outlined, hatched bar */
  .bb.neg { background: repeating-linear-gradient(135deg, var(--fg-muted) 0 1px, transparent 1px 5px); border: 1px solid var(--fg-muted); opacity: 1; }
  .is-done .bb, .is-best .bb { background: var(--fg); opacity: 1; }
  /* the dashed ink line at what was done runs through every row */
  .bd { position: absolute; top: -1px; bottom: -1px; left: var(--done); border-left: 2px dashed var(--fg); }
  .bv { display: flex; align-items: center; justify-content: flex-end; white-space: nowrap; padding-right: 8px !important; }
  .res { display: inline-flex; align-items: center; gap: 4px; font-variant-numeric: tabular-nums; }
  .res :global(.ic) { color: var(--fg-muted); }
  .key { margin: 12px 0 0; }
  .one-res { margin: 6px 0 0; }
  .key-k { display: inline-flex; align-items: center; gap: 6px; margin-right: 10px; color: var(--fg); }
  .key-d { width: 0; height: 14px; border-left: 2px dashed var(--fg); }
  .one-k { margin: 0 0 4px; font-size: var(--text-small); color: var(--fg-muted); }
  .p-s { font-weight: 400; font-size: var(--text-small); }
  .sure-l { display: block; }
  .hab { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
  .tile { padding: 14px 16px; }
  .t-k { margin: 0; font-size: var(--text-small); color: var(--fg-muted); }
  .t-v { margin: 4px 0; font: 600 22px/1.2 var(--font-sans); font-variant-numeric: tabular-nums; }
  @media (width < 720px) {
    .hab { grid-template-columns: 1fr; }
    /* on the phone each row is its label and value */
    .bars { grid-template-columns: 1fr max-content; }
    .bt { display: none; }
  }
  .p-t { margin: 0 0 12px; font: 600 18px/1.3 var(--font-sans); }
  .rows { display: grid; grid-template-columns: 1fr max-content; gap: 8px 0; margin: 0 0 12px; font-size: var(--text-small); }
  .rows dt { color: var(--fg-muted); }
  .rows dd { margin: 0; padding-left: 16px; text-align: right; font-variant-numeric: tabular-nums; }
  .rows .tot { color: var(--fg); font-weight: 600; border-top: 1px solid var(--border-subtle); padding-top: 8px; }
  .note { margin: 0 0 12px; font-size: var(--text-small); color: var(--fg-muted); }
  .tile .note { margin: 0; }
  .muted { color: var(--fg-muted); }
  .part { font-size: 12px; margin-left: 6px; }
  .bl .part { margin-left: 0; }
</style>
