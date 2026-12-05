<!--
  Review (#/review), the home (PLAN-v3 T7; HANDOFF redraw items 1, 7 and 8, 5 Dec in plain words): the promise line
  and the paste box, then the answer for the wallet in view (the sample before any paste): the sentence "This wallet
  made 9.76 SOL on the buys it has since sold, from 1 Nov to 30 Nov.", the split sentence whose two numbers make the
  result, the bar, the count said once, What this counts, three actions; then Where it went, the simple rule, the
  splits and Buys since sold (ReviewBlocks). #/start (the old Check a wallet) opens this page.
  Was Check a wallet: the promise line, the address
  field and one finished example answer. #/start?report=<id> follows the report the user asked for (queued, reading,
  checking prices, ready, or failed); while it is read the field shows its address, locked. On sample data only
  (replay, can_add_wallet false) there is no field: one button, Open the sample wallet. The field is off, and says
  why, when can_add_wallet is false otherwise or the service is paused; when the user's own allowance is used up
  (GET /api/me allowances, or a 429 from POST /api/wallets) it says so and offers Sign in or Your wallets.
  Reads: GET /api/status, GET /api/me, GET /api/wallets (session), POST /api/wallets, GET /api/wallets/{id},
  GET /api/wallets/{sample}/costs.
-->
<script lang="ts">
  import { MediaQuery } from 'svelte/reactivity';
  import Page from '../lib/components/Page.svelte';
  import { api, ApiError, getWallet, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { router } from '../lib/router.svelte';
  import Hero from './start/Hero.svelte';
  import ExampleAnswer from './start/ExampleAnswer.svelte';
  import ReportProgress from './start/ReportProgress.svelte';
  import YourWallets from './start/YourWallets.svelte';
  import { allowanceWords, cappedBy, working } from './start/reports';
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import CostCard, { type CostPart } from '../lib/components/CostCard.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import ShareDialog from '../lib/components/ShareDialog.svelte';
  import ReviewBlocks from './wallet/ReviewBlocks.svelte';
  import { getTrips, periodQuery, stillReading, type Trips } from './wallet/data';
  import { dayMonth, num, plural, sol, solD, walletName } from '../lib/format';

  const desk = new MediaQuery('(width >= 1024px)', true);
  let value = $state('');
  let error = $state<string | null>(null);
  let refused = $state<string | null>(null);
  let busy = $state(false);
  let made = $state<Wallet | null>(null);
  let field = $state<HTMLInputElement | null>(null);

  const status = $derived(session.status);
  const reportId = $derived(router.route.query.get('report'));
  const capped = $derived(cappedBy(session.me));
  const sample = $derived(session.wallets.find((w) => w.demo) ?? null);
  const mine = $derived(session.wallets.filter((w) => w.yours && !w.demo && w.id !== reportId));

  // Sample data only: no address field at all, one button to the sample wallet (product review finding 8).
  const sampleOnly = $derived(!!status && status.mode === 'replay' && !status.can_add_wallet);
  const closed = $derived(!!status && (!status.can_add_wallet || status.stopped));
  const mode = $derived<'open' | 'sample' | 'closed' | 'capped'>(sampleOnly ? 'sample' : closed ? 'closed' : capped || refused ? 'capped' : 'open');

  const closedWords = $derived.by(() => {
    if (!status) return '';
    if (sampleOnly) return 'Tare is running on sample data here, so it cannot check a wallet. The sample wallet below shows what Tare would tell you.';
    if (status.stopped) return 'New wallets cannot be read for now. Reports already made stay open.';
    return 'Tare is not taking new wallets right now. Wallets already checked still open.';
  });

  // The wallet being read: its address stays in the field, locked, until the report is ready.
  let current = $state<Wallet | null>(null);
  $effect(() => { void reportId; current = null; });
  const readingWallet = $derived.by(() => {
    if (!reportId) return null;
    const w = current?.id === reportId ? current : made?.id === reportId ? made : session.wallets.find((x) => x.id === reportId) ?? null;
    return w && working(w) ? w.address : null;
  });
  const cappedWords = $derived.by(() => {
    if (refused) return refused;
    if (!capped) return '';
    const hour = capped.kind === 'report_hour';
    return session.signedIn
      ? `You have checked ${capped.limit} wallets ${hour ? 'this hour' : 'today'}. You can check more ${hour ? 'within the hour' : 'tomorrow'}; everything already read stays open.`
      : `You have checked ${capped.limit} wallets ${hour ? 'this hour' : 'today'}, the most without signing in. Sign in to check more, or come back ${hour ? 'within the hour' : 'tomorrow'}.`;
  });
  const reassure = $derived(session.signedIn
    ? 'Tare saves this wallet to your account. It only reads trades that are already public, and never asks for your key.'
    : `You don't need to sign in. Tare only reads trades that are already public, and never asks for your key.${allowanceWords(session.me) ? ` Without signing in you can check ${allowanceWords(session.me).replace(/^(\d+) /, '$1 wallets ').replace(' and ', ', ')}.` : ''}`);

  // On sample data only the sample is right below: no button (HANDOFF 5 Dec, item 16)
  const action = $derived(mode === 'sample' ? undefined
    : mode === 'closed'
    ? (sample && session.wallet?.id !== sample.id ? { label: 'See the sample wallet', run: openSample } : undefined)
    : mode === 'capped'
      ? (session.signedIn ? { label: 'Your wallets', run: () => router.go('#/account') } : { label: 'Sign in', run: () => (shell.signIn = true) })
      : undefined);

  function openSample() {
    if (!sample) return;
    session.useWallet(sample.id);
  }

  async function check(address: string) {
    busy = true; error = null;
    try {
      const w = await api.post<Wallet>('/api/wallets', { address, label: '' });
      made = w;
      value = '';
      router.setQuery({ report: w.id });
      void session.refresh();
    } catch (e) {
      const err = e instanceof ApiError ? e : null;
      if (err?.status === 429) refused = err.message;
      else if (err?.code === 'replay') { error = err.message; void session.refreshMe(); }
      else error = err ? err.message : 'That did not work. Try again.';
    } finally { busy = false; }
  }

  function another() {
    made = null;
    router.setQuery({ report: null });
    queueMicrotask(() => field?.focus());
  }

  // ---- the answer for the wallet in view -----------------------------------------------------------------------
  // A report pasted here and now ready becomes the wallet in view, and the page shows its review.
  $effect(() => {
    if (reportId && current && current.id === reportId && !working(current) && current.status !== 'error') {
      session.useWallet(current.id, current);
      router.setQuery({ report: null });
    }
  });
  // the wallet in view, with its progress while it is read (asked every 3 s; the review loads when it is done)
  let live = $state<Wallet | null>(null);
  const wallet = $derived(live && live.id === session.wallet?.id ? live : session.wallet);
  $effect(() => {
    const w = session.wallet;
    live = null;
    if (!w || !stillReading(w)) return;
    const t = setInterval(async () => {
      try {
        const now = await getWallet(w.id);
        live = now;
        if (!stillReading(now)) { clearInterval(t); void session.refresh(); }
      } catch { /* the next tick asks again */ }
    }, 3000);
    return () => clearInterval(t);
  });
  let trips = $state<Trips | null>(null);
  let tripsErr = $state(false);
  $effect(() => {
    const w = wallet, q = periodQuery(w, shell.period);
    trips = null; tripsErr = false;
    if (!w || stillReading(w)) return;
    const ac = new AbortController();
    getTrips(w.id, q, ac.signal).then((t) => (trips = t)).catch((e) => { if ((e as Error).name !== 'AbortError') tripsErr = true; });
    return () => ac.abort();
  });
  // "You" for a wallet the person pasted or saved; "this wallet" on the sample and on a share link (PRODUCT-VOICE).
  const you = $derived(!!wallet?.yours && !wallet?.demo && !session.shared);
  const tt = $derived(trips?.totals ?? null);
  const dates = $derived(trips ? `from ${dayMonth(trips.range.from)} to ${dayMonth(trips.range.to)}` : '');
  // Read from its latest transactions only (product review 5, E7): the sentence and a line under the bar say so.
  const readCapped = $derived(!!wallet && wallet.max_txs > 0 && wallet.txs_read >= wallet.max_txs);
  const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  const longDay = (iso: string) => { const x = new Date(iso); return `${x.getUTCDate()} ${MONTHS[x.getUTCMonth()]}`; };
  /** the split: the two numbers make the result (HANDOFF 5 Dec, Review) */
  // The split is worked on the checked buys alone: their own result before costs, and their costs. Buys Tare could not
  // check (most of them bought before the report's window, too early to compare) are their own amount, never folded
  // into "the tokens fell" (coordinator 5 Dec, the 180-day review).
  const before = $derived(tt ? tt.result_known + tt.cost_sol : 0);
  const rest = $derived(tt ? tt.closed - tt.cost_known : 0);
  const restSol = $derived(tt ? tt.result_sol - tt.result_known : 0);
  // What it cost covers the report's window; the review can reach further back (180 days), so the button names its dates then
  const wider = $derived(!!trips && !!wallet?.window_from && new Date(trips.range.from).getTime() < new Date(wallet.window_from).getTime() - 864e5);
  const costButton = $derived(!wallet?.swaps_found ? 'See what it cost'
    : wider ? `See what the ${num(wallet.swaps_found)} trades since ${dayMonth(wallet.window_from!)} cost` : `See what all ${num(wallet.swaps_found)} trades cost`);
  const d = $derived(tt ? Math.max(2, solD(tt.result_sol)) : 2);
  const parts = $derived.by<CostPart[]>(() => {
    if (!tt || !tt.closed) return [];
    const c: CostPart = { key: 'impact', label: 'Slippage, fees and tips', value: tt.cost_sol, d };
    if (rest > 0) {
      // three parts only when all three point the same way as the result, so the bar adds up; else the sentences say it
      const u: CostPart = { key: 'joined', label: `${plural(rest, 'buy')} not checked`, value: Math.abs(restSol), d, help: null };
      const loss = tt.result_sol < 0;
      if (loss && before <= 0 && restSol <= 0) return [{ key: 'ink', label: 'Tokens fell in price', value: -before, d }, c, u];
      return [];
    }
    if (tt.result_sol >= 0) return [{ key: 'ink', label: you ? 'You kept' : 'This wallet kept', value: tt.result_sol, d }, c];
    if (before > 0) return [{ key: 'ink', label: 'Tokens rose in price', value: before, d }, c];
    return [{ key: 'ink', label: 'Tokens fell in price', value: -before, d }, c];
  });
  const noBuy = $derived((trips?.unknown ?? []).filter((u) => u.reason === 'no_buy'));
  const held = $derived((trips?.open ?? []).map((o) => o.symbol || o.mint.slice(0, 4)));
  const listWords = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);
  let shareOpen = $state(false);
  let counts = $state(false);

  // A signed-in user is not capped by the visitor's count: forget a visitor's 429 after sign-in.
  $effect(() => { void session.signedIn; refused = null; });
  // The field takes the keys on a desk when there is something to type.
  $effect(() => { if (desk.current && mode === 'open' && !reportId && field) field.focus({ preventScroll: true }); });
</script>

<Page>
  <div class="start">
    <Hero bind:value bind:error bind:field {mode} reading={readingWallet} words={mode === 'sample' || mode === 'closed' ? closedWords : cappedWords} {reassure} {busy} {action} onsubmit={check} />
    {#if reportId}
      <ReportProgress id={reportId} initial={made} onclose={another} onchange={(w) => (current = w)} />
    {:else if wallet && stillReading(wallet)}
      <section class="card ans" aria-label="The review">
        <p class="ans-s">Tare is reading this wallet</p>
        <p class="muted">Reading {num(wallet.txs_read)}{wallet.txs_total ? ` of ${num(wallet.txs_total)}` : ''} transactions. This takes about a minute. You can leave this page.</p>
        <dl class="rows">
          <dt>Transactions read</dt><dd>{num(wallet.txs_read)}{wallet.txs_total ? ` of ${num(wallet.txs_total)}` : ''}</dd>
          <dt>Trades found so far</dt><dd>{num(wallet.swaps_found)}</dd>
          <dt>Checked so far</dt><dd>{num(wallet.swaps_priced)}</dd>
        </dl>
      </section>
    {:else if wallet && tt}
      <section class="ans-wrap" aria-label="The review">
        <p class="ans-k">{#if wallet.demo}<span class="chip">Sample data</span>{/if}<span>{walletName(wallet)}</span>{#if dates}<span class="muted">{dates}</span>{/if}</p>
        {#if !tt.closed}
          {@const nb = (trips?.open ?? []).reduce((a, o) => a + o.buys, 0)}
          <div class="card ans">
            <p class="ans-s">Nothing sold yet, {dates}.</p>
            <p>{you ? 'You' : 'This wallet'} bought {nb === 1 ? 'once' : `${num(nb)} times`} and {you ? 'have' : 'has'} not sold any of it yet, so there is nothing made or lost to show. What those buys cost is ready now.</p>
            <Button variant="primary" glyph="arrow-right" href="#/costs">See what it cost</Button>
          </div>
        {:else}
          <p class="ans-s">{you ? 'You' : 'This wallet'} {tt.result_sol < 0 ? 'lost' : 'made'} <Fig>{num(Math.abs(tt.result_sol), d)} SOL</Fig> on the {plural(tt.closed, 'buy')} {you ? 'you have' : 'it has'} since sold, {#if readCapped && trips}in {you ? 'your' : 'its'} latest {num(wallet.max_txs)} transactions, {dayMonth(trips.range.from)} to {dayMonth(trips.range.to)}{:else}{dates}{/if}.</p>
          <p class="ans-split">{#if rest === 0}{#if tt.result_sol >= 0 && before > 0}<Fig>{num(before, d)} SOL</Fig> because the tokens rose in price, less <Fig>{num(tt.cost_sol, d)} SOL</Fig> on slippage, fees and tips.{:else if before > 0}The tokens rose <Fig>{num(before, d)} SOL</Fig> in price, but slippage, fees and tips took <Fig>{num(tt.cost_sol, d)} SOL</Fig>.{:else}<Fig>{num(-before, d)} SOL</Fig> because the tokens fell in price, and <Fig>{num(tt.cost_sol, d)} SOL</Fig> on slippage, fees and tips.{/if}
            {:else}On the {plural(tt.cost_known, 'buy')} Tare checked, the tokens {before > 0 ? 'rose' : 'fell'} <Fig>{num(Math.abs(before), d)} SOL</Fig> in price and slippage, fees and tips took <Fig>{num(tt.cost_sol, d)} SOL</Fig>. The other {plural(rest, 'buy')} {restSol < 0 ? 'lost' : 'made'} <Fig>{num(Math.abs(restSol), d)} SOL</Fig>, and Tare could not check their slippage{#if wider && wallet.window_from}: most were before {dayMonth(wallet.window_from)}, too early to compare with other trades{/if}.{/if}</p>
          <CostCard label="Made or lost on the buys since sold" value={Math.abs(tt.result_sol)} {d} {parts} subject={wallet.id} help="wallet:Made"
            sub={[`Tare checked ${num(tt.cost_known)} of the ${plural(tt.closed, 'buy')} ${you ? 'you have' : 'this wallet has'} since sold.`]}>
            {#snippet action()}<Button variant="primary" glyph="arrow-right" href="#/costs">{costButton}</Button>{/snippet}
          </CostCard>
          {#if readCapped && trips}<p class="muted cap">Tare reads up to {num(wallet.max_txs)} transactions for each wallet. {you ? 'Your' : 'Its'} latest {num(wallet.max_txs)} go back to {longDay(trips.range.from)}, so trades before that are not in this review.</p>{/if}
          <p class="ans-acts">
            <Button variant="neutral" glyph="arrow-right" href="#/planner">Plan the next trade</Button>
            <Button variant="neutral" onclick={() => (shareOpen = true)}>Share this result</Button>
            <button type="button" class="lnk" aria-expanded={counts} onclick={() => (counts = !counts)}>What this counts</button>
            <CoinGeckoAttribution variant="compact" />
          </p>
          {#if counts}
            <div class="card counts">
              <dl>
                <dt>Buys since sold, {dates}</dt><dd>{num(tt.closed)}</dd>
                <dt>Checked</dt><dd>{num(tt.cost_known)}</dd>
                <dt>Could not be checked</dt><dd>{num(tt.closed - tt.cost_known)}</dd>
                {#if noBuy.length}<dt>Sent to this wallet, not bought</dt><dd>{num(noBuy.length)}</dd>{/if}
              </dl>
              <p class="muted">{#if noBuy.length}A token sent to this wallet has no price paid, so Tare cannot say what was made on it. {/if}{#if held.length}{listWords(held.slice(0, 5))}{held.length > 5 ? ` and ${plural(held.length - 5, 'other')}` : ''} {held.length === 1 ? 'is' : 'are'} still held, so {held.length === 1 ? 'it is' : 'they are'} not in this until sold.{/if} A buy that could not be checked counts in what was made, not in slippage, fees and tips.</p>
            </div>
          {/if}
          <ReviewBlocks trips={trips!} {you} />
        {/if}
      </section>
      {#if wallet}<ShareDialog walletId={wallet.id} bind:open={shareOpen} demo={!!wallet.demo} canShowAddress={!!wallet.yours} />{/if}
    {:else if tripsErr}
      <section class="card ans"><p>Tare could not add up this wallet just now. Try again in a minute.</p></section>
    {:else if !wallet}
      <ExampleAnswer link={mode !== 'sample' && mode !== 'closed'} />
    {/if}
    {#if mine.length && !sampleOnly}<YourWallets wallets={mine} />{/if}
  </div>
</Page>

<style>
  .ans-wrap { display: flex; flex-direction: column; gap: 12px; }
  .ans { padding: 20px 24px; }
  .ans p { margin: 0 0 12px; }
  .ans-k { display: flex; gap: 12px; align-items: center; margin: 0; font-size: var(--text-small); }
  .chip { padding: 2px 8px; border-radius: 999px; background: var(--bg-sunk); }
  .ans-s { margin: 0; font: 600 22px/1.35 var(--font-sans); }
  .ans-split { margin: 0; }
  .cap { margin: 0; font-size: var(--text-small); }
  .rows { display: grid; grid-template-columns: 1fr max-content; gap: 4px 16px; margin: 0; font-size: var(--text-small); }
  .rows dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .ans-acts { display: flex; flex-wrap: wrap; gap: 8px 12px; align-items: center; margin: 0; }
  .lnk { background: none; border: 0; padding: 0; color: var(--fg); text-decoration: underline; cursor: pointer; font: inherit; }
  .counts { padding: 16px 20px; }
  .counts dl { display: grid; grid-template-columns: 1fr max-content; gap: 4px 16px; margin: 0 0 8px; }
  .counts dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .counts p { margin: 0; font-size: var(--text-small); }
  .muted { color: var(--fg-muted); }
  .start { max-width: 960px; width: 100%; margin: 0 auto; padding-top: 48px; display: flex; flex-direction: column; gap: 20px; }
  @media (width < 1024px) { .start { padding-top: 8px; gap: 16px; } }
</style>
