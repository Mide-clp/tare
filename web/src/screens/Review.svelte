<!--
  Review (#/review), the home: the promise line
  and the paste box, then the answer for the wallet in view: the sentence "This wallet
  made 9.76 SOL on the buys it has since sold, from 1 Nov to 30 Nov.", the split sentence whose two numbers make the
  result, the bar, the count said once, What this counts, three actions; then Where it went, the exit block, the
  splits and Buys since sold (ReviewBlocks). #/start (the old Check a wallet) opens this page.
  #/start?report=<id> follows the report the user asked for (queued, reading,
  checking prices, ready, or failed); while it is read the field shows its address, locked. The field is off, and says
  why, when can_add_wallet is false or the service is paused; at a limit (GET /api/me allowances, or a 429 from
  POST /api/wallets) it says one short neutral line and offers Sign in or Your wallets.
  Reads: GET /api/status, GET /api/me, GET /api/wallets (session), POST /api/wallets, GET /api/wallets/{id}.
-->
<script lang="ts">
  import Credit from '../lib/components/Credit.svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import Page from '../lib/components/Page.svelte';
  import { api, ApiError, getWallet, seg, type Wallet } from '../lib/api';
  import { toast } from '../lib/toast.svelte';
  import { session } from '../lib/session.svelte';
  import { firstRead, partRead, partWords } from '../lib/period';
  import { headFig, madeLost, signedFig } from '../lib/headline';
  import { shell } from '../lib/shell/shell.svelte';
  import { router } from '../lib/router.svelte';
  import Hero from './start/Hero.svelte';
  import ReportProgress from './start/ReportProgress.svelte';
  import YourWallets from './start/YourWallets.svelte';
  import { working } from './start/reports';
  import { newWalletRefused } from '../lib/when';
  import { countParts, partlyWords, paused, restWhen } from '../lib/partial';
  import { etaWords } from '../lib/eta';
  import { Button } from '@platform/ui/components';
  import { untrack } from 'svelte';
  import Icon from '../lib/components/Icon.svelte';
  import CostCard, { type CostPart } from '../lib/components/CostCard.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import ShareDialog from '../lib/components/ShareDialog.svelte';
  import ReviewBlocks from './wallet/ReviewBlocks.svelte';
  import PeriodFigures from '../lib/components/PeriodFigures.svelte';
  import type { Figures } from '../lib/api';
  import { noSaleWords } from './wallet/nosale';
  import { getTrips, periodQuery, resultSplit, stillReading, type Trips } from './wallet/data';
  import { fromTo, dayMonth, num, plural, short, sol, solD, walletName } from '../lib/format';

  const desk = new MediaQuery('(width >= 1024px)', true);
  // #/review?paste=<address> (from Find a page): the address sits in the field, ready to check
  let value = $state(router.route.query.get('paste') ?? '');
  let error = $state<string | null>(null);
  // a refused new wallet: the line under the field links to the wallets this browser or account already checked
  let limited = $state(false);
  let errorLink = $state<{ href: string; label: string } | null>(null);
  /** A new wallet was refused at the day's limit: the wallets already checked move up under the field. */
  const refused = $derived(limited && !!error);
  /** The second address a visitor pasted: a card asks them to sign in, and the address is checked once they are in. */
  let ask = $state<string | null>(null);
  const keptWallet = $derived(session.wallets.find((w) => w.yours) ?? null);
  $effect(() => { if (session.signedIn && ask) { const a = ask; ask = null; void check(a); } });
  $effect(() => { if (ask && value.trim() !== ask) ask = null; });
  let busy = $state(false);
  let made = $state<Wallet | null>(null);
  let field = $state<HTMLInputElement | null>(null);

  const status = $derived(session.status);
  const reportId = $derived(router.route.query.get('report'));
  const mine = $derived(session.wallets.filter((w) => w.yours && w.id !== reportId));

  const closed = $derived(!!status && (!status.can_add_wallet || status.stopped));
  // A limit or a failed attempt never locks the field: the server answers each try, and a wallet already checked
  // still opens. The refusal is the one line under the field.
  const mode = $derived<'open' | 'closed' | 'capped'>(closed ? 'closed' : 'open');

  const closedWords = $derived.by(() => {
    if (!status) return '';
    return 'Not reading new wallets right now. Every report already made stays open.';
  });

  // The wallet being read: its address stays in the field, locked, until the report is ready.
  let current = $state<Wallet | null>(null);
  $effect(() => { void reportId; current = null; });
  const readingWallet = $derived.by(() => {
    if (!reportId) return null;
    const w = current?.id === reportId ? current : made?.id === reportId ? made : session.wallets.find((x) => x.id === reportId) ?? null;
    return w && working(w) ? w.address : null;
  });
  const reassure = $derived(session.signedIn
    ? 'Looking at a wallet does not save it to your account. Tare only reads trades that are already public, and never asks for your key.'
    : 'You don’t need to sign in. Tare only reads trades that are already public, and never asks for your key.');


  async function check(address: string) {
    busy = true; error = null; errorLink = null; ask = null;
    try {
      const w = await api.post<Wallet>('/api/wallets', { address, label: '' });
      made = w;
      value = '';
      router.setQuery({ report: w.id });
      void session.refresh();
    } catch (e) {
      const err = e instanceof ApiError ? e : null;
      if (err?.status === 429) { error = newWalletRefused(err.why, err.retryAfter, session.signedIn); limited = true; }
      else error = err ? err.message : 'That did not work. Try again.';
      // not signed in, and this browser already has its one wallet: a card asks, the field keeps the address
      if (err?.code === 'sign_in_for_more') { ask = address.trim(); error = null; }
      if (err?.code === 'is_token') errorLink = { href: `#/safety/${encodeURIComponent(address.trim())}`, label: 'Check this token' };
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
  // the review shows as soon as a trade is found; while the rest is read its numbers fill in where they are
  const blank = $derived(!!wallet && firstRead(wallet));
  const wid = $derived(wallet?.id ?? null);
  const q = $derived(periodQuery(wallet, shell.period));
  let shownFor = '';
  $effect(() => {
    // the buys of the period picked, with their sales
    const id = wid, qq = q, key = `${id}:${shell.period}`;
    if (key !== shownFor) { trips = null; shownFor = key; }
    tripsErr = false;
    if (!id || blank) return;
    const ac = new AbortController();
    getTrips(id, qq, ac.signal).then((t) => (trips = t)).catch((e) => { if ((e as Error).name !== 'AbortError') tripsErr = true; });
    return () => ac.abort();
  });
  // "You" for a wallet the person pasted or saved; "this wallet" on a share link.
  const you = $derived(!!wallet?.yours && !session.shared);
  const tt = $derived(trips?.totals ?? null);
  /** The headline: the period's one result, sold plus still held at today's prices, as on every page (figures). */
  const figs = $derived((trips as (Trips & { figures?: Figures | null }) | null)?.figures ?? null);
  /** Older trades still being read for this period: the headline says "so far" and how much is read. */
  const partly = $derived(wallet ? partRead(wallet, shell.period) : null);
  const dates = $derived(trips ? `from ${fromTo(trips.range.from, trips.range.to)}` : '');
  // Read from its latest transactions only: the sentence and a line under the bar say so.
  const readCapped = $derived(!!wallet && wallet.max_txs > 0 && wallet.txs_read >= wallet.max_txs);
  const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  const longDay = (iso: string) => { const x = new Date(iso); return `${x.getUTCDate()} ${MONTHS[x.getUTCMonth()]}`; };
  /** the split: the two numbers make the result */
  // The split is worked on the checked buys alone: their own result before costs, and their costs. Buys Tare could not
  // check (most of them bought before the report's window, too early to compare) are their own amount, never folded
  // into "the tokens fell".
  const d = $derived(tt ? Math.max(2, solD(tt.result_sol)) : 2);
  const split = $derived(tt ? resultSplit(tt, you, d) : { before: 0, rest: 0, restSol: 0, parts: [] as CostPart[] });
  const before = $derived(split.before), rest = $derived(split.rest), restSol = $derived(split.restSol), parts = $derived(split.parts);
  // What it cost covers the report's window; the review can reach further back (180 days), so the button names its dates then
  const wider = $derived(!!trips && !!wallet?.window_from && new Date(trips.range.from).getTime() < new Date(wallet.window_from).getTime() - 864e5);
  // What it cost follows the period too: the button counts the period's trades, as the headline does
  const costButton = $derived(figs?.trades ? `See what ${figs.trades === 1 ? 'this trade' : `these ${num(figs.trades)} trades`} cost` : !wallet?.swaps_found ? 'See what it cost'
    : wider ? `See what the ${num(wallet.swaps_found)} trades since ${dayMonth(wallet.window_from!)} cost` : `See what all ${num(wallet.swaps_found)} trades cost`);
  // the "too early" reason only when most of the unchecked buys really were bought before the cost window
  const earlyMost = $derived.by(() => {
    const from = wallet?.window_from ? +new Date(wallet.window_from) : null;
    const un = (trips?.closed ?? []).filter((x) => x.cost_sol == null);
    return from != null && un.length > 0 && un.filter((x) => +new Date(x.opened_at) < from).length * 2 > un.length;
  });
  /** Why the other buys since sold are not checked, said where their number is: "Of the other 226: 180 follow
   *  tomorrow, 30 were bought before 6 Nov, too early to compare, 16 were under 0.01 SOL." */
  const restWhy = $derived.by(() => {
    const u = trips?.totals.unchecked;
    if (!u || !wallet) return '';
    const n = (k: string) => u[k] ?? 0;
    const were = (c: number) => (c === 1 ? 'was' : 'were');
    const parts = [
      n('waiting') ? `${num(n('waiting'))} ${paused(wallet) ? `${n('waiting') === 1 ? 'follows' : 'follow'} ${restWhen(wallet)}` : `${n('waiting') === 1 ? 'is' : 'are'} still being checked`}` : '',
      n('later') ? `${num(n('later'))} ${n('later') === 1 ? 'is' : 'are'} still to check` : '',
      n('early') ? `${num(n('early'))} ${were(n('early'))} bought ${wallet.window_from ? `before ${dayMonth(wallet.window_from)}` : 'early'}, too early to compare with other trades` : '',
      n('too_small') ? `${num(n('too_small'))} ${were(n('too_small'))} under 0.01 SOL, too small to check` : '',
      n('no_compare') ? `${num(n('no_compare'))} had no other trade close enough in time to compare with` : '',
    ].filter(Boolean);
    const all = Object.values(u).reduce((a, b) => a + b, 0);
    if (!parts.length) return '';
    // one left: "The other one follows tomorrow.", never "The other one: 1 follow tomorrow."
    if (all === 1 && parts.length === 1) return `The other one ${parts[0].replace(/^1 /, '')}.`;
    // one reason for all of them: "The other 59 had no other trade…", never "Of the other 59: 59 had…"
    if (parts.length === 1 && parts[0].startsWith(`${num(all)} `)) return `The other ${parts[0]}.`;
    return `Of the other ${num(all)}: ${parts.join('; ')}.`;
  });
  const noBuy = $derived((trips?.unknown ?? []).filter((u) => u.reason === 'no_buy'));
  const held = $derived((trips?.open ?? []).map((o) => o.symbol || o.mint.slice(0, 4)));
  const listWords = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);
  let shareOpen = $state(false);
  // Keeping a wallet is a choice: a look only lists it under the wallets checked.
  let saving = $state(false);
  async function saveIt() {
    if (!wallet) return;
    saving = true;
    try { await api.put(`/api/wallets/${seg(wallet.id)}/saved`, { saved: true }); await session.refresh(); toast('Saved to your account.'); }
    catch (e) { toast(e instanceof ApiError ? e.message : 'That did not work. Try again.'); }
    finally { saving = false; }
  }
  let counts = $state(false);

  // A signed-in user is not limited by the visitor's count: forget a visitor's refusal after sign-in.
  $effect(() => { void session.signedIn; error = null; limited = false; });
  // The field takes the keys on a desk when there is something to type.
  $effect(() => { if (desk.current && mode === 'open' && !reportId && field) field.focus({ preventScroll: true }); });
  // With a wallet's review in view, the start (the big heading and the paste box) steps aside: the review
  // opens the page, and "Check another wallet" at its foot brings the paste box back. It stays while a check
  // runs, asks to sign in, or failed, so nothing the person typed or was told goes out of sight.
  let startOpen = $state(false);
  const reviewing = $derived(!reportId && !!wallet && (blank || !!tt) && !ask && !error && !busy && !startOpen);
  $effect(() => { if (reportId) untrack(() => (startOpen = false)); });
  function openStart() {
    startOpen = true;
    requestAnimationFrame(() => { window.scrollTo({ top: 0, behavior: 'smooth' }); field?.focus({ preventScroll: true }); });
  }

</script>

<Page>
  <div class="start" class:is-reviewing={reviewing}>
    {#if !reviewing}<Hero bind:value bind:error bind:field {errorLink} quiet={!!ask && !session.signedIn} limit={limited} {mode} reading={readingWallet} words={closedWords} {reassure} {busy} onsubmit={check} />{/if}
    {#if ask && !session.signedIn}
      <section class="card card-pad rv-ask" role="status" aria-labelledby="rv-ask-t">
        <h2 class="card-t" id="rv-ask-t">Sign in to check another wallet</h2>
        <p class="note">Without signing in, Tare keeps one wallet for you{keptWallet ? `: ${short(keptWallet.address)}` : ''}. Sign in and you can check more, and Tare saves them for you.</p>
        <div class="btn-row">
          <Button variant="primary" glyph="circle-user" onclick={() => (shell.signIn = true)}>Sign in with a Solana wallet</Button>
          {#if keptWallet}<Button variant="neutral" onclick={() => { const k = keptWallet; ask = null; value = ''; session.useWallet(k.id); router.setQuery({ report: null }); }}>Open {short(keptWallet.address)}</Button>{/if}
        </div>
        <p class="note rv-calm"><Icon name="shield-check" size={14} />You sign a message, not a transaction. No key, no fee. The wallet you pasted is checked as soon as you are in.</p>
      </section>
    {/if}
    {#if mine.length && (refused || (!reportId && !wallet))}<YourWallets wallets={mine} note={refused ? 'Every wallet already checked still opens.' : ''} />{/if}
    {#if reportId}
      <ReportProgress id={reportId} initial={made} onclose={another} onchange={(w) => (current = w)} />
    {:else if wallet && blank}
      <section class="card ans" aria-label="The review">
        <p class="ans-s">Tare is reading this wallet</p>
        <p class="muted">Reading {num(wallet.txs_read)}{wallet.txs_total ? ` of ${num(wallet.txs_total)}` : ''} transactions. {etaWords(wallet)} You can leave this page.</p>
        <dl class="rows">
          <dt>Transactions read</dt><dd>{num(wallet.txs_read)}{wallet.txs_total ? ` of ${num(wallet.txs_total)}` : ''}</dd>
          <dt>Trades found so far</dt><dd>{num(wallet.swaps_found)}</dd>
          <dt>Checked so far</dt><dd>{num(wallet.swaps_priced)}</dd>
        </dl>
      </section>
    {:else if wallet && tt}
      <section class="ans-wrap" aria-label="The review">
        <p class="ans-k"><span>{walletName(wallet)}</span>{#if dates}<span class="muted">{dates}</span>{/if}</p>
        {#if paused(wallet)}<p class="ans-part" role="status"><Icon name="clock" size={14} /><span>{partlyWords(wallet, you)} <span class="muted">{countParts(wallet).slice(1).join(' · ')}</span></span></p>{/if}
        {#if figs && figs.trades}
          <p class="ans-s">{you ? 'You' : 'This wallet'} {madeLost(figs.total_sol)} <Fig>{headFig(figs.total_sol)}</Fig> {dates}{partly ? ' so far' : ''}, on what {you ? 'you' : 'it'} sold and what {you ? 'you' : 'it'} still {you ? 'hold' : 'holds'} at today’s prices.</p>
          {#if partly}<p class="ans-part" role="status"><Icon name="clock" size={14} /><span>Older trades are still being read: {partWords(partly)}. These totals update here when they are in.</span></p>{/if}
        {/if}
        {#if !tt.closed}
          {@const ns = noSaleWords(trips, you, dates, wallet?.swaps_waiting ?? 0)}
          <div class="card ans">
            <p class="ans-s">{ns.head}</p>
            <p>{ns.body}</p>
            <Button variant="primary" glyph="arrow-right" href="#/costs">See what it cost</Button>
          </div>
        {:else}
          {#if figs && figs.trades}<p class="ans-of">Of which, buys {you ? 'you’ve' : 'it has'} since sold: <Fig>{signedFig(tt.result_sol)}</Fig></p>
          {:else}<p class="ans-s">{you ? 'You' : 'This wallet'} {tt.result_sol < 0 ? 'lost' : 'made'} <Fig>{num(Math.abs(tt.result_sol), d)} SOL</Fig> on the {plural(tt.closed, 'buy')} {you ? 'you have' : 'it has'} since sold, {dates}.</p>{/if}
          <p class="ans-split">{#if rest === 0}{#if tt.result_sol >= 0 && before > 0}<Fig>{num(before, d)} SOL</Fig> because the tokens rose in price, less <Fig>{num(tt.cost_sol, d)} SOL</Fig> on slippage, fees and tips.{:else if before > 0}The tokens rose <Fig>{num(before, d)} SOL</Fig> in price, but slippage, fees and tips took <Fig>{num(tt.cost_sol, d)} SOL</Fig>.{:else}<Fig>{num(-before, d)} SOL</Fig> because the tokens fell in price, and <Fig>{num(tt.cost_sol, d)} SOL</Fig> on slippage, fees and tips.{/if}
            {:else if !tt.cost_known}Tare could not check the slippage on {rest === 1 ? 'this buy' : `these ${num(rest)} buys`}{#if earlyMost && wallet.window_from}: {rest === 1 ? 'it was' : 'most were'} before {dayMonth(wallet.window_from)}, too early to compare with other trades{:else}: no other trade in their pools was close enough in time to compare with{/if}, so the result is not split into price and costs.
            {:else}On the {plural(tt.cost_known, 'buy')} Tare checked, the tokens {before > 0 ? 'rose' : 'fell'} <Fig>{num(Math.abs(before), d)} SOL</Fig> in price and slippage, fees and tips took <Fig>{num(tt.cost_sol, d)} SOL</Fig>. The other {rest === 1 ? 'buy' : plural(rest, 'buy')} {restSol < 0 ? 'lost' : 'made'} <Fig>{num(Math.abs(restSol), d)} SOL</Fig>, and Tare could not check {rest === 1 ? 'its' : 'their'} slippage{#if earlyMost && wallet.window_from}: {rest === 1 ? 'it was' : 'most were'} before {dayMonth(wallet.window_from)}, too early to compare with other trades{/if}.{/if}</p>
          <CostCard label="Made or lost on the buys since sold" value={figs && figs.trades ? tt.result_sol : Math.abs(tt.result_sol)} signed={!!figs?.trades} {d} {parts} subject={wallet.id} help="wallet:Made"
            sub={[...(figs && figs.trades ? [`The buys ${you ? 'you’ve' : 'it has'} since sold, a part of the result above.`] : []), tt.cost_known ? `Tare checked ${num(tt.cost_known)} of the ${plural(tt.closed, 'buy')} ${you ? 'you have' : 'this wallet has'} since sold.` : `${plural(tt.closed, 'buy')} ${you ? 'you have' : 'this wallet has'} since sold.`, ...(restWhy ? [restWhy] : [])]}>
            {#snippet action()}<Button variant="primary" glyph="arrow-right" href="#/costs">{costButton}</Button>{/snippet}
          </CostCard>
          {#if figs}<PeriodFigures f={figs} {you} />{/if}
          {#if readCapped && trips}<p class="muted cap">This review starts on {longDay(trips.range.from)}. Trades before that are not in it.</p>{/if}
          <p class="ans-acts">
            <Button variant="neutral" glyph="arrow-right" href="#/planner">Plan the next trade</Button>
            <Button variant="neutral" onclick={() => (shareOpen = true)}>Share this result</Button>
            {#if session.signedIn && wallet.yours && !session.shared}
              {#if wallet.saved}<span class="muted saved"><Icon name="check" size={14} /> Saved to your account</span>
              {:else}<Button variant="neutral" pending={saving} pendingLabel="Saving" onclick={saveIt}>Save this wallet</Button>{/if}
            {/if}
            <button type="button" class="lnk" aria-expanded={counts} onclick={() => (counts = !counts)}>What this counts</button>
            <Credit />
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
      {#if wallet}<ShareDialog walletId={wallet.id} range={periodQuery(wallet, shell.period)} bind:open={shareOpen} canShowAddress={!!wallet.yours} />{/if}
    {:else if tripsErr}
      <section class="card ans"><p>Tare could not add up this wallet just now. Try again in a minute.</p></section>
    {:else if !wallet && session.loaded}
      <!-- first visit: what Tare will show, with no figures, and when the first results come -->
      <section class="card ans will" aria-label="What Tare shows you">
        <h2 class="will-h">What Tare shows you</h2>
        <ul>
          <li><span class="will-i"><Icon name="scale" size={18} /></span><span>What you made or lost, and how much of it trading took</span></li>
          <li><span class="will-i"><Icon name="layers" size={18} /></span><span>Where it went: by hold time, size, hour, token age and trading app</span></li>
          <li><span class="will-i"><Icon name="git-compare" size={18} /></span><span>Which simple exit would have suited your selling</span></li>
        </ul>
        <p class="muted">Your first trades show in under a minute.</p>
      </section>
    {/if}
    {#if reviewing}
      <section class="card card-pad rv-more" aria-label="Check another wallet">
        <p class="note">Paste another Solana wallet address to see its trades the same way.</p>
        <Button variant="neutral" glyph="wallet" onclick={openStart}>Check another wallet</Button>
      </section>
    {/if}
    {#if mine.length && (reportId || wallet) && !refused}<YourWallets wallets={mine} />{/if}
  </div>
</Page>

<style>
  .ans-wrap { display: flex; flex-direction: column; gap: 12px; }
  .will-h { margin: 0 0 12px; font: 600 18px/1.3 var(--font-sans); }
  .will ul { margin: 0 0 12px; padding: 0; list-style: none; display: grid; gap: 10px; }
  .will li { display: flex; align-items: center; gap: 12px; }
  .will-i { width: 32px; height: 32px; border-radius: var(--radius-sm); background: var(--bg-sunk); display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .ans { padding: 20px 24px; }
  .ans p { margin: 0 0 12px; }
  .saved { display: inline-flex; gap: 6px; align-items: center; font-size: var(--text-small); }
  .ans-part { display: flex; gap: 8px; align-items: baseline; margin: 6px 0 0; color: var(--warning); }
  .ans-part .muted { display: block; }
  .ans-k { display: flex; gap: 12px; align-items: center; margin: 0; font-size: var(--text-small); }
  .ans-s { margin: 0; font: 600 22px/1.35 var(--font-sans); }
  .ans-split { margin: 0; }
  .ans-of { margin: 0; font-weight: 600; }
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
  .start.is-reviewing { padding-top: 0; }
  .rv-more { display: flex; align-items: center; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
  .rv-more .note { margin: 0; }
  @media (width < 1024px) { .start { padding-top: 8px; gap: 16px; } }
  .rv-ask { display: flex; flex-direction: column; gap: 10px; max-width: 720px; }
  .rv-ask .note { margin: 0; }
  .rv-calm { display: flex; align-items: flex-start; gap: 6px; }
</style>
