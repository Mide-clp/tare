<!--
  Exits (#/exits; #/rule opens it too; exit=an exit's key, token= and step= for the plan). Two parts on one page.
  At the top, what exit would have suited you, worked out by itself: the wallet's sold buys in the period, replayed against
  simple exits (sell after 15 minutes, 1, 2, 6 or 24 hours; +50%; -30%; +50% or -30%), with the same costs, from the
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
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import { getWallet, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { firstRead } from '../lib/period';
  import { router } from '../lib/router.svelte';
  import { fromTo, MINUS, num, pct, plural, THIN, walletName } from '../lib/format';
  import { getTrips, periodQuery, stillReading, type ExitResult, type Trips } from './wallet/data';
  import { bestOf, exitSentence, exitTotal, holdWords, MIN_EXIT_BUYS, partWords, planFrom, solWords, sureWords, toHourWords, tooFewWords } from './wallet/exitwords';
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
  type Bar = { key: string; label: string; v: number; done?: boolean };
  // an exit priced on fewer buys counts the rest as sold, so every bar is over the same buys
  const bars = $derived<Bar[]>(r ? [{ key: 'done', label: you ? 'What you did' : 'What it did', v: r.actual_sol, done: true }, ...r.exits.map((e) => ({ key: e.key, label: e.label, v: exitTotal(r, e) }))] : []);
  const span = $derived(Math.max(1e-9, ...bars.map((b) => Math.abs(b.v))));

  // ---- the picked exit ------------------------------------------------------------------------------------------
  let pick = $state<string | null>(router.route.query.get('exit'));
  let sheet = $state(false);
  $effect(() => { const qx = { exit: pick }; untrack(() => router.setQuery(qx)); });
  const picked = $derived<ExitResult | null>(r?.exits.find((e) => e.key === pick) ?? best);
  function choose(k: string) { pick = k; sheet = true; }

  const COLS = [
    { key: 'label', label: 'Exit' },
    { key: 'res', label: 'Result, SOL', align: 'right' as const, figure: true, width: '112px' },
    { key: 'diff', label: 'Against what was done', align: 'right' as const, figure: true, width: '168px' },
    { key: 'sure', label: 'How sure', width: '220px' },
  ];
</script>

{#snippet how()}
  <Disclosure summary="How the exits are worked out">
    <p class="note">Each exit sells the same tokens at that pool’s price at the exit. It pays the slippage, fees and tips of the real sale. A price exit sells at its price the first time the pool reached it, else after 24 hours. When one step reached both +50% and -30%, the stop is taken. Only buys with prices for the 24 hours after them count.</p>
    <p class="note">Prices are the pool’s hourly prices, and its 5-minute prices for the first hour where CoinGecko still has them. A buy with prices only to the hour counts for every exit but the 15-minute and 1-hour ones. There, it counts as sold. Prices from CoinGecko.</p>
  </Disclosure>
{/snippet}

{#snippet panel()}
  <DetailPanel kind="One exit" bind:open={sheet} onclose={() => (sheet = false)}>
    {#if view === 'ready' && r && picked}
      <h3 class="p-t">{picked.label}</h3>
      <dl class="rows">
        <dt>{YOU} {r.actual_sol >= 0 ? 'made' : 'lost'}</dt><dd>{sgn(r.actual_sol)}{THIN}SOL</dd>
        <dt>This exit would have {exitTotal(r, picked) >= 0 ? 'made' : 'lost'}</dt><dd>{sgn(exitTotal(r, picked))}{THIN}SOL</dd>
        <dt class="tot">{picked.diff_sol >= 0 ? 'Better by' : 'Worse by'}</dt><dd class="tot">{num(Math.abs(picked.diff_sol), 2)}{THIN}SOL</dd>
      </dl>
      <p class="note">{sureWords(picked)} On {plural(r.buys, 'sold buy')} {dates}.{#if picked.buys < r.buys}{' '}It covers {num(picked.buys)} of them, the ones with prices to 5 minutes; the rest count as sold.{/if}</p>
      {@render how()}
      <div class="btns"><Button variant="primary" glyph="arrow-down" onclick={() => { sheet = false; document.getElementById('plan-h')?.scrollIntoView({ behavior: 'smooth' }); }}>Plan {you ? 'your' : 'its'} next sells</Button></div>
    {:else}
      <p class="muted">{view === 'loading' ? 'Comparing the buys with each exit.' : 'No exits to compare yet.'}</p>
      {@render how()}
    {/if}
  </DetailPanel>
{/snippet}

<Page aside={view === 'ready' ? panel : undefined}>
  {#snippet lede()}
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to see which exit would have suited it.
      {:else if view === 'loading'}Comparing the buys with simple exits.
      {:else if view === 'error'}Tare could not add up this wallet just now. Try again in a minute.
      {:else if view === 'few' && r}{!trips?.totals.closed ? `Nothing sold yet, ${dates}. Each buy is compared once it is sold.` : tooFewWords(r, you)}
      {:else if r}{exitSentence(r, you)}{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'ready' || view === 'few'}<h2 class="sec-h">What exit would have suited {you ? 'you' : 'this wallet'}</h2>{/if}
    {#if view === 'ready' && r}
      <section class="card fit" aria-label="Each exit against what was done">
        <div class="bars">
          {#each bars as b (b.key)}
            <button type="button" class="bar-r" class:is-done={b.done} class:is-best={b.key === r.best} class:is-pick={!b.done && picked?.key === b.key}
              disabled={b.done} onclick={() => choose(b.key)} aria-label="{b.label}: {b.v >= 0 ? 'made' : 'lost'} {solWords(b.v)}">
              <span class="bl">{b.label}{#if b.key === r.best && best && best.diff_sol > 0}<span class="best-t">best</span>{/if}</span>
              <span class="bt"><i class="bb" class:neg={b.v < 0} style:width="{(Math.abs(b.v) / span) * 50}%"></i></span>
              <span class="bv">{sgn(b.v)}{THIN}SOL</span>
            </button>
          {/each}
        </div>
        <p class="note">The result of {plural(r.buys, 'sold buy')} {dates}, after slippage, fees and tips.{#if toHourWords(r)}{' '}{toHourWords(r)} There, they count as sold.{/if} <Credit /></p>
      </section>
      <section class="card habits" aria-label="{you ? 'Your' : 'Its'} habits">
        <h2 class="h-t">{you ? 'Your' : 'Its'} habits, from {you ? 'your' : 'its'} own trades</h2>
        <dl class="hab">
          <div><dt>Held a winner</dt><dd>{r.habits.wins ? holdWords(r.habits.win_hold_s) : 'no winners'}</dd><p class="note">typical, against {r.habits.losses ? holdWords(r.habits.loss_hold_s) : 'no losses'} for a loser</p></div>
          <div><dt>Up, then sold at a loss</dt><dd>{num(r.habits.up_then_loss)} of {num(r.habits.up_of)}</dd><p class="note">buys up, after fees, tips and price moves, at some point in their first 24 hours, then sold at a loss</p></div>
          <div><dt>Gains given back</dt><dd>{r.habits.given_back == null ? 'none to give back' : pct(r.habits.given_back * 1e4, 0)}</dd><p class="note">of the gain at each buy’s peak, in its first 24 hours before the sale</p></div>
        </dl>
      </section>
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
        {#if c.key === 'label'}{e.label}{#if partWords(r, e)}<span class="muted part"> {partWords(r, e)}</span>{/if}
        {:else if c.key === 'res'}{sgn(exitTotal(r, e))}
        {:else if c.key === 'diff'}{e.diff_sol >= 0 ? `${solWords(e.diff_sol)} better` : `${solWords(e.diff_sol)} worse`}
        {:else if c.key === 'sure'}<span class="muted">{e.sure === 'likely' ? 'likely' : `can't tell yet`}</span>{/if}
      {/snippet}
      {#snippet foot()}Click an exit to see it beside what was done.{#if r.waiting}{' '}{plural(r.waiting, 'more sold buy')} {r.waiting === 1 ? 'is' : 'are'} not counted yet: {r.waiting === 1 ? 'its' : 'their'} prices are still to come.{/if}{#if toHourWords(r)}{' '}{toHourWords(r)}{/if}{/snippet}
    </Table>
  {/if}
  {#if view !== 'none'}
    <PlanSection prefill={plan.steps} prefillWords={plan.words} {you} />
  {/if}
</Page>

<style>
  .pad { padding: 20px 24px; }
  .sec-h { margin: 0; font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); }
  .pad-p { margin: 0 0 12px; max-width: 60ch; }
  .fit { padding: 16px 24px; }
  .bars { display: grid; grid-template-columns: minmax(200px, max-content) 1fr max-content; gap: 2px 12px; }
  .bar-r { display: contents; font: inherit; color: inherit; text-align: left; cursor: pointer; }
  .bar-r > span { padding: 6px 0; font-size: var(--text-small); }
  .bar-r:disabled { cursor: default; }
  .bar-r:hover:not(:disabled) > span, .bar-r.is-pick > span { background: var(--bg-sunk); }
  .bl { display: flex; align-items: center; gap: 8px; padding-left: 6px !important; border-radius: 4px 0 0 4px; }
  .best-t { font-size: 11px; padding: 0 6px; border-radius: 8px; background: var(--tare-ink); color: var(--bg); }
  .is-done .bl { font-weight: 600; }
  .bt { position: relative; }
  .bt::before { content: ''; position: absolute; left: 50%; top: 2px; bottom: 2px; width: 1px; background: var(--border-strong); }
  .bb { position: absolute; top: 9px; bottom: 9px; left: 50%; border-radius: 3px; background: var(--fg-muted); opacity: 0.55; }
  .bb.neg { left: auto; right: 50%; }
  .is-done .bb { background: var(--fg); opacity: 1; }
  .is-best .bb { background: var(--tare-ink); opacity: 1; }
  .bv { text-align: right; font-variant-numeric: tabular-nums; padding-right: 6px !important; border-radius: 0 4px 4px 0; }
  .habits { padding: 16px 24px; }
  .h-t { margin: 0 0 12px; font: 600 var(--text-body)/1.3 var(--font-sans); }
  .hab { display: grid; grid-template-columns: repeat(3, 1fr); gap: 16px 24px; margin: 0; }
  .hab dt { font-size: var(--text-small); color: var(--fg-muted); }
  .hab dd { margin: 4px 0; font: 600 22px/1.2 var(--font-sans); font-variant-numeric: tabular-nums; }
  @media (width < 720px) { .hab { grid-template-columns: 1fr; } .bars { grid-template-columns: max-content 1fr max-content; } }
  .p-t { margin: 0 0 12px; font: 600 18px/1.3 var(--font-sans); }
  .rows { display: grid; grid-template-columns: 1fr max-content; gap: 6px 0; margin: 0 0 12px; font-size: var(--text-small); }
  .rows dt { color: var(--fg-muted); }
  .rows dd { margin: 0; padding-left: 16px; text-align: right; font-variant-numeric: tabular-nums; }
  .rows .tot { color: var(--fg); font-weight: 600; border-top: 1px solid var(--border-subtle); padding-top: 6px; }
  .note { margin: 0 0 12px; font-size: var(--text-small); color: var(--fg-muted); }
  .hab .note { margin: 0; }
  .btns { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
  .muted { color: var(--fg-muted); }
  .part { font-size: 12px; }
</style>
