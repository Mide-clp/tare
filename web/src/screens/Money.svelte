<!--
  Profit and loss (#/money): the trading result of the wallet for the picked period, at average cost for each token.
  - The headline: on sales, on what is held, total, with fees and tips named.
  - A strip with the win rate and the biggest winner and loser.
  - The running result by day, and all tokens traded in the period.
  SOL or dollars. Tokens sent to the wallet are separate. The buys-since-sold cuts are on Review, under Where it went.
  Reads GET /api/wallets/{id}/pnl.
-->
<script lang="ts">
  import { shell } from '../lib/shell/shell.svelte';
  import Credit from '../lib/components/Credit.svelte';
  import { Button } from '@platform/ui/components';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import Table, { type TableColumn } from '../lib/components/Table.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import PnlLine from './money/PnlLine.svelte';
  import TokenLogo from '../lib/components/TokenLogo.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import HelpMark from '../lib/components/HelpMark.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { untrack } from 'svelte';
  import { atWords } from '../lib/when';
  import { tokenHref } from './wallet/data';
  import { api, seg, getWallet, type Range, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { fromTo, MINUS, num, plural, short, solD, THIN, usd, walletName } from '../lib/format';
  import { periodQuery, stillReading } from './wallet/data';
  import { partRead, partWords } from '../lib/period';

  import { type PnL, type Tok } from './money/data';
  import { lines, lineWords } from './money/bridge';

  let live = $state<Wallet | null>(null);
  const wallet = $derived(live && live.id === session.wallet?.id ? live : session.wallet);
  $effect(() => {
    const w = session.wallet;
    live = null;
    if (!w || !stillReading(w)) return;
    const t = setInterval(async () => {
      try { const now = await getWallet(w.id); live = now; if (!stillReading(now)) { clearInterval(t); void session.refresh(); } } catch { /* the next tick asks again */ }
    }, 4000);
    return () => clearInterval(t);
  });
  let data = $state<PnL | null>(null);
  let failed = $state(false);
  const wid = $derived(wallet?.id ?? null);
  const q = $derived(periodQuery(wallet, shell.period));
  let shownFor = '', again = $state(0);
  $effect(() => {
    // the numbers of the picked period. During a read, they fill in.
    const id = wid, qq = q, key = `${id}:${shell.period}`;
    void again;
    if (key !== shownFor) { data = null; shownFor = key; }
    failed = false;
    if (!id) return;
    const ac = new AbortController();
    let t: ReturnType<typeof setTimeout> | undefined;
    api.get<PnL>(`/api/wallets/${seg(id)}/pnl${qq ? `?${qq}` : ''}`, { signal: ac.signal }).then((x) => {
      data = x;
      // the current prices of held tokens are in a refresh. Ask once more when they are done.
      if (x.pricing_now) t = setTimeout(() => again++, 6000);
    }).catch((e) => { if ((e as Error).name !== 'AbortError') failed = true; });
    return () => { ac.abort(); clearTimeout(t); };
  });
  const view = $derived<'ready' | 'loading' | 'empty' | 'error' | 'none'>(
    session.loaded && !session.wallet ? 'none' : failed ? 'error' : !data ? 'loading' : !data.tokens.length ? 'empty' : 'ready');
  const you = $derived(!!wallet?.yours && !session.shared);
  const t = $derived(data?.totals ?? null);
  /** older trades are still in a read for this period, so the headline says "so far" */
  const partly = $derived(wallet ? partRead(wallet, shell.period) : null);
  const dates = $derived(data ? fromTo(data.range.from, data.range.to) : '');
  const kicker = $derived([wallet ? walletName(wallet) : null, dates || null, 'Profit and loss']);

  // SOL or dollars. Dollars use the SOL price at each sale for sales, and the current price for held tokens.
  let inUsd = $state(router.route.query.get('unit') === 'usd');
  $effect(() => { const u = inUsd; untrack(() => router.setQuery({ unit: u ? 'usd' : null })); });
  $effect(() => addKeys('Profit and loss', [{ label: 'SOL or dollars', keys: ['u'] }]));
  function onkey(e: KeyboardEvent) {
    const el = e.target as HTMLElement | null;
    if (e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented || (el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.isContentEditable))) return;
    if (e.key === 'u' || e.key === 'U') { inUsd = !inUsd; e.preventDefault(); }
  }
  const hrefOf = (x: Tok) => tokenHref(x, data?.tokens ?? []);
  const rate = $derived(inUsd && t && t.total_sol ? t.total_usd / t.total_sol : inUsd ? data?.sol_usd_now ?? null : null);
  /** a figure of the sum without its unit, when the next one carries it ("99.48 → 18.12 SOL") */
  const bare = (solV: number) => inUsd && rate ? usd(solV * rate) : num(solV, solD(solV));
  const money = (solV: number | null | undefined, usdV: number | null | undefined, signed = false) => {
    const v = inUsd ? usdV : solV;
    if (v == null) return '';
    const sign = signed ? (v < -1e-9 ? MINUS : v > 1e-9 ? '+' : '') : v < 0 ? MINUS : '';
    const a = Math.abs(v);
    if (a < 1e-9) return inUsd ? '$0' : `0${THIN}SOL`;
    return inUsd ? `${sign}${usd(a)}` : a < 0.001 ? `${sign}under 0.001${THIN}SOL` : `${sign}${num(a, solD(a))}${THIN}SOL`;
  };
  const usdOf = (solV: number | null) => (solV == null || !data?.sol_usd_now ? null : solV * data.sol_usd_now);
  const name = (x: Tok) => x.symbol || `Unnamed token ${short(x.mint)}`;
  const made = (v: number) => (v < 0 ? 'lost' : 'made');

  const best = $derived(data?.tokens.length && data.tokens[0].total_sol >= 0.0005 ? data.tokens[0] : null);
  const worst = $derived(data?.tokens.length && data.tokens[data.tokens.length - 1].total_sol <= -0.0005 ? data.tokens[data.tokens.length - 1] : null);

  const COLS: TableColumn<Tok>[] = [
    { key: 'token', label: 'Token', width: '140px' },
    { key: 'bought', label: 'Bought', align: 'right', figure: true, sortable: true, sortValue: (r) => r.bought_sol },
    { key: 'sold', label: 'Sold', align: 'right', figure: true, sortable: true, sortValue: (r) => r.sold_sol },
    { key: 'held', label: 'Still held, value now', align: 'right', figure: true, width: '148px', sortable: true, sortValue: (r) => r.held_value_sol ?? -1 },
    { key: 'real', label: 'On sales', align: 'right', figure: true, sortable: true, sortValue: (r) => r.realised_sol },
    { key: 'unreal', label: 'On what is held', align: 'right', figure: true, width: '120px', sortable: true, sortValue: (r) => r.unrealised_sol ?? 0 },
    { key: 'total', label: 'Total', align: 'right', figure: true, sortable: true, sortValue: (r) => r.total_sol },
    { key: 'ret', label: 'Return', align: 'right', figure: true, sortable: true, sortValue: (r) => r.return_pct ?? 0 },
    { key: 'n', label: 'Trades', align: 'right', figure: true, sortable: true, sortValue: (r) => r.trades },
    { key: 'go', label: '', width: '32px' },
  ];
  /** the trades of the period with a trading cost that could not be checked, by reason. They still count in the result. */
  const notChecked = $derived.by(() => {
    const xs = (data?.counted?.not_checked ?? []).filter((x) => x.count > 0);
    if (!xs.length) return '';
    const n = xs.reduce((a, x) => a + x.count, 0);
    return `Of them, ${num(n)} could not have ${n === 1 ? 'its' : 'their'} trading cost checked, and ${n === 1 ? 'it still counts' : 'they still count'}. What it cost says why.`;
  });
  /** a held token with no reliable price now counts at the best price there is; the page says which */
  const VALUED = { jupiter: 'Jupiter’s price, capped by its pool', last_trade: 'Its last trade, capped by its pool', no_pool: 'No pool with money: counted at 0', none: 'No price yet: counted at 0' } as const;
  const heldWords = $derived.by(() => {
    const xs = (data?.tokens ?? []).filter((x) => x.no_price && x.held_qty > 1e-12);
    if (!xs.length) return '';
    const n = (k: string) => xs.filter((x) => x.valued_by === k).length;
    const parts = [
      n('jupiter') ? `${num(n('jupiter'))} at Jupiter’s price` : '',
      n('last_trade') ? `${num(n('last_trade'))} at ${n('last_trade') === 1 ? 'its' : 'their'} last trade in a pool` : '',
      n('no_pool') ? `${num(n('no_pool'))} at zero, with no money left in ${n('no_pool') === 1 ? 'its pool' : 'their pools'}` : '',
      n('none') ? `${num(n('none'))} at zero until Tare finds a price` : '',
    ].filter(Boolean);
    const head = `${plural(xs.length, 'token')} still held ${xs.length === 1 ? 'has' : 'have'} no reliable market price now.`;
    return `${head}${parts.length ? ` They count in the total: ${parts.join(', ')}. None counts for more than ${xs.length === 1 ? 'its pool' : 'their pools'} could pay now.` : ''}`;
  });
  /** "kept apart below" moves to the list of tokens of unknown cost; the address keeps its page */
  const keptHref = '#/money';
  function toKept(e: MouseEvent) {
    e.preventDefault();
    const el = document.getElementById('kept-apart');
    el?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    el?.focus({ preventScroll: true });
  }
  /** where a token of unknown cost came from, in words */
  function cameWords(c: NonNullable<Tok['came_from']>): string {
    const parts: string[] = [];
    if (c.airdrop) parts.push('an airdrop, sent to many wallets at once');
    if (c.sent) parts.push(`sent to ${you ? 'you' : 'it'} ${c.sent === 1 ? 'once' : `${num(c.sent)} times`}${c.sender ? ` by ${c.sender}${c.senders > 1 ? ` and ${plural(c.senders - 1, 'other address', 'other addresses')}` : ''}` : ''}`);
    if (c.for_token) parts.push(`got for another token in ${plural(c.for_token, 'trade')}`);
    if (c.before) parts.push(`some came before the history Tare read${startDay ? `, which starts ${startDay}` : ''}`);
    if (!parts.length) return '';
    const s = parts.join('; ');
    return s[0].toUpperCase() + s.slice(1) + '.';
  }
  // under 0.0005 SOL either way prints as 0.000: dust, not a row
  const received = $derived((data?.tokens ?? []).filter((x) => x.received_sold_sol >= 5e-4 || (x.received_value_sol ?? 0) >= 5e-4));

  // the bridge from what was sold to the result (Option A): one line each, the bars running from the first to the last
  const f = $derived(data?.figures ?? null);
  const older = $derived(data?.older_buys ?? null);
  /** a day with its year, "8 Dec 2025" */
  const dayYear = (iso: string) => new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });
  const fromDay = $derived(data?.range.from ? dayYear(data.range.from) : 'these dates');
  const rows = $derived.by(() => {
    if (!f?.bridge?.length) return [];
    let run = 0;
    return lines(f, inUsd ? rate : null).map((l) => {
      const a = l.key === 'sold' ? 0 : run;
      run = l.key === 'sold' ? l.v : run + l.v;
      return { ...l, ...lineWords(l.key, f, you, fromDay), a, b: run };
    });
  });
  /** the result as the lines add it up: the headline, rounded as they are */
  const sumV = $derived(rows.length ? Math.round(rows.reduce((x, r) => x + r.v, 0) * 100) / 100 : 0);
  const span = $derived.by(() => {
    const xs = rows.flatMap((r) => [r.a, r.b]).concat(0, sumV);
    const lo = Math.min(...xs), hi = Math.max(...xs);
    return { lo, w: hi - lo || 1 };
  });
  const pos = (v: number) => ((v - span.lo) / span.w) * 100;
  const amt = (v: number) => (inUsd ? usd(Math.abs(v)) : num(Math.abs(v), 2));
  /** why the result is what it is, in a few short sentences */
  const why = $derived.by(() => {
    if (!t) return '';
    const Y = you ? 'You' : 'It', y = you ? 'you' : 'it';
    const out: string[] = [];
    const more = t.sold_sol > t.bought_sol + 0.005 && t.total_sol < 0;
    if (more) out.push(`${Y} sold more than ${y} paid.`);
    if (t.received_sold_sol >= 0.005) out.push(`${more ? 'But ' : ''}${money(t.received_sold_sol, usdOf(t.received_sold_sol))} of ${more ? 'those' : 'the'} sales were tokens whose cost Tare does not know.`);
    if ((t.cost_in_sol ?? 0) >= 0.005) out.push(`Tokens held on ${fromDay} were worth ${money(t.cost_in_sol, usdOf(t.cost_in_sol ?? 0))} then.`);
    const H = t.held_cost_sol ?? 0, V = t.held_value_sol ?? 0;
    if (Math.abs(H - V) >= 0.005) out.push(`What ${y} still ${you ? 'hold' : 'holds'} ${V < H ? 'fell' : 'rose'} from ${bare(H)} to ${money(V, usdOf(V))}.`);
    return out.join(' ');
  });
  /** under the headline: the result with the tokens held at the start counted at what they first cost, when that differs by 0.01 SOL or more */
  const firstWords = $derived.by(() => {
    const o = t?.first_total_sol;
    if (!t || o == null || Math.abs(o - t.total_sol) < 0.01) return '';
    return `Counted at what they first cost, the result is ${money(o, t.first_total_usd ?? usdOf(o), true)}, because tokens bought before these dates had already ${o < t.total_sol ? 'fallen' : 'risen'}.`;
  });
  const opening = $derived(data?.opening ?? null);
  /** the held tokens that fell most, at most 3 */
  const falls = $derived((data?.tokens ?? []).filter((x) => x.held_value_sol != null && x.held_cost_sol - (x.held_value_sol ?? 0) >= 0.005)
    .sort((a, b) => (a.held_value_sol! - a.held_cost_sol) - (b.held_value_sol! - b.held_cost_sol)).slice(0, 3));
  /** where the tokens of unknown cost came from, in groups */
  type Kind = 'before' | 'airdrop' | 'sent' | 'swap' | 'other';
  const kindOf = (x: Tok): Kind => {
    const c = x.came_from;
    return !c ? 'other' : c.airdrop ? 'airdrop' : c.sent ? 'sent' : c.for_token ? 'swap' : c.before ? 'before' : 'other';
  };
  const startDay = $derived(data?.history_from ? dayYear(data.history_from) : '');
  const groups = $derived.by(() => {
    const words: Record<Kind, string> = {
      before: `Bought before ${startDay || 'the history Tare read'}${startDay ? ', the start of the history Tare read' : ''}`,
      airdrop: 'Airdrops: sent to many wallets at once',
      sent: 'Sent from another wallet',
      swap: 'Got for another token',
      other: 'Where they came from is not known',
    };
    return (['before', 'airdrop', 'sent', 'swap', 'other'] as Kind[]).map((k) => {
      const list = received.filter((x) => kindOf(x) === k);
      return { kind: k, words: words[k], list, sold: list.reduce((a, x) => a + x.received_sold_sol, 0) };
    }).filter((g) => g.list.length);
  });
  /** the airdrops, and what counting them as free would add: what they sold for and what is still held is worth */
  const air = $derived.by(() => {
    const list = received.filter((x) => kindOf(x) === 'airdrop');
    return list.length ? { list, free: list.reduce((a, x) => a + x.received_sold_sol + (x.received_value_sol ?? 0), 0) } : null;
  });
  let freeAir = $state(false);
</script>

<svelte:window onkeydown={onkey} />

{#snippet res(solV: number | null | undefined, usdV: number | null | undefined, word = true)}
  {#if solV != null}{@const z = Math.abs(solV) < 0.0005}<span class="res" class:up={!z && solV > 0} class:down={!z && solV < 0}>{#if !z}<Icon name={solV < 0 ? 'trending-down' : 'trending-up'} size={word ? 18 : 12} />{/if}{money(solV, usdV, true)}{#if word && !z}<span class="res-w">{made(solV)}</span>{/if}</span>{/if}
{/snippet}

{#snippet tokLink(x: Tok)}
  <a class="tl-a" href={hrefOf(x)}><TokenLogo src={x.image_url} sym={name(x)} size={22} /><b>{@render tokName(x)}</b></a>
{/snippet}

<!-- one name for a token on all pages: its symbol, else "Unnamed token Gt9b…EeAp" -->
{#snippet tokName(x: Tok)}{#if x.symbol}{x.symbol}{:else}Unnamed token <span class="mono">{short(x.mint)}</span>{/if}{/snippet}

{#snippet tile(k: string, x: Tok | null, none: string)}
  {#if x}
    <a class="card card-pad tile is-link" href={hrefOf(x)}><p class="k">{k}</p><p class="fig big">{@render res(x.total_sol, x.total_usd)}</p><p class="note tile-tok"><TokenLogo src={x.image_url} sym={name(x)} size={20} /><span>{@render tokName(x)}</span><Icon name="chevron-right" size={14} /></p></a>
  {:else}
    <div class="card card-pad tile"><p class="k">{k}</p><p class="big none">None</p><p class="note">{none}</p></div>
  {/if}
{/snippet}

<Page>
  <div class="money">
    <Lede {kicker}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to see what it made or lost.
      {:else if view === 'error'}Tare could not work out this wallet's profit and loss. Try again in a moment.
      {:else if view === 'loading'}Working out {you ? 'your' : "this wallet's"} profit and loss.
      {:else if view === 'empty'}{you ? 'You' : 'This wallet'} made no trades of a token for SOL from {dates}.
      {:else if t}{you ? 'You' : 'This wallet'} {made(t.total_sol)} <Fig>{money(Math.abs(t.total_sol), Math.abs(t.total_usd))}</Fig>{#if !inUsd && t.total_usd}{' '}({usd(Math.abs(t.total_usd))}){/if} trading from {dates}{partly ? ' so far' : ''}.{#if partly}{' '}Older trades are still being read: {partWords(partly)}. These totals update here when they are in.{/if}{/if}
    </Lede>
    {#if view === 'ready' && firstWords}<p class="why first">{firstWords}</p>{/if}

    {#if view === 'none' || view === 'empty'}
      <div class="card card-pad"><Button variant="primary" href="#/review">{view === 'none' ? 'Check a wallet' : 'See the review'}</Button></div>
    {:else if view === 'ready' && t && data}
      {#if why}<p class="why">{why}{#if t.received_sold_sol >= 0.001}{' '}<a class="lnk" href={keptHref} onclick={toKept}>Where those tokens came from</a>.{/if}</p>{/if}
      {#if wallet && stillReading(wallet)}<p class="note">Tare is still checking some of {you ? 'your' : 'its'} trades. These numbers grow as it does.</p>{/if}
      <section class="card card-pad sum" aria-label="How it adds up">
        <h2 class="card-t">How it adds up</h2>
        <div class="seg unit" role="group" aria-label="Show in">
          <button type="button" aria-pressed={!inUsd} onclick={() => (inUsd = false)}>SOL</button>
          <button type="button" aria-pressed={inUsd} onclick={() => (inUsd = true)}>USD</button>
        </div>
        {#if opening?.waiting}<p class="note reading" role="status">{opening.reading ? 'Finding' : 'Tare will find'} what {plural(opening.waiting, 'token')} held on {fromDay} {opening.waiting === 1 ? 'was' : 'were'} worth then.{opening.resume_at ? ` It goes on ${atWords(new Date(opening.resume_at))}.` : ''} Until then {opening.waiting === 1 ? 'it counts' : 'they count'} at what {opening.waiting === 1 ? 'it' : 'they'} first cost, and these numbers change.</p>{/if}
        {#if older?.reading}<p class="note reading" role="status">Reading older buys for {plural(older.tokens, 'token')}. Their sales get the cost of the real buy, and these numbers change as they come in.</p>
        {:else if older?.stopped}<p class="note reading" role="status">Reading older buys stopped with {plural(older.reading_n ?? 0, 'token')} left. {older.resume_at ? `Tare goes on ${atWords(new Date(older.resume_at))}.` : 'Tare goes on when the wallet is read again.'} Until then their sales are kept out of the result.</p>{/if}
        <!-- the bridge: from what was sold, line by line, to the result. The printed lines add up to the printed result -->
        {#if rows.length}
          <ol class="bridge" aria-label="From what {you ? 'you' : 'it'} sold to the result">
            {#each rows as r (r.key)}
              <li class="br" class:out={r.key === 'unknown'}>
                <span class="br-l"><span>{r.label}</span>{#if r.key === 'unknown'}<span class="sub"><a class="lnk" href={keptHref} onclick={toKept}>{r.sub}: where they came from</a></span>{:else if r.sub}<span class="sub">{r.sub}</span>{/if}</span>
                <span class="br-bar" aria-hidden="true"><i class:neg={r.v < 0} style="left: {pos(Math.min(r.a, r.b))}%; width: {Math.max(0.4, pos(Math.max(r.a, r.b)) - pos(Math.min(r.a, r.b)))}%"></i></span>
                <span class="br-v fig">{r.key === 'sold' ? '' : r.v < 0 ? MINUS : '+'}{amt(r.v)}</span>
              </li>
            {/each}
            <li class="br tot">
              <span class="br-l"><span>{you ? 'You' : 'It'} {made(sumV)}</span></span>
              <span class="br-bar" aria-hidden="true"><i class="res-bar" style="left: {pos(Math.min(0, sumV))}%; width: {Math.max(0.4, pos(Math.max(0, sumV)) - pos(Math.min(0, sumV)))}%"></i></span>
              <span class="br-v fig">{sumV < 0 ? MINUS : sumV > 0 ? '+' : ''}{amt(sumV)}{inUsd ? '' : `${THIN}SOL`}</span>
            </li>
          </ol>
        {/if}
        {#if falls.length}<p class="note">Biggest falls in what {you ? 'you' : 'it'} still {you ? 'hold' : 'holds'}: {#each falls as x, i (x.mint)}{i ? ', ' : ''}<a class="lnk" href={hrefOf(x)}>{name(x)}</a> <span class="fig">{bare(x.held_cost_sol)} → {money(x.held_value_sol ?? 0, usdOf(x.held_value_sol ?? 0))}</span>{/each}.</p>{/if}
        {#if t.no_price}<p class="note">{heldWords}</p>{/if}
        {#if data.counted}<p class="note">Every trade of the period counts here: {plural(data.counted.trades, 'trade')}.{#if notChecked}{' '}{notChecked}{/if}{#if (t.swapped ?? 0) + (t.unsplit ?? 0) > 0}{' '}{plural((t.swapped ?? 0) + (t.unsplit ?? 0), 'trade')} had no SOL value of {(t.swapped ?? 0) + (t.unsplit ?? 0) === 1 ? 'its' : 'their'} own: a token for a token, or one SOL amount for several tokens.{/if}</p>{/if}
      </section>

      <section class="strip" aria-label="Wins and losses">
        <div class="card card-pad tile"><p class="k">Win rate<HelpMark label="Win rate" /></p><p class="fig big">{t.win_rate_pct == null ? 'None yet' : `${num(t.win_rate_pct, 0)}%`}</p><p class="note">{num(t.wins)} of {plural(t.wins + t.losses, 'token')} ahead</p></div>
        {@render tile('Biggest winner', best, `No token ${you ? 'you' : 'it'} traded is ahead`)}
        {@render tile('Biggest loser', worst, `Every token ${you ? 'you' : 'it'} traded is ahead`)}
      </section>

      <section class="card card-pad" aria-label="Running profit and loss">
        <div class="card-h"><h2 class="card-t">Day by day<HelpMark label="Day by day" kind="heading" /></h2><span class="card-m">Running total</span></div>
        <PnlLine days={data.by_day} {rate} who={you ? 'you' : 'it'} />
      </section>

      <Table title="By token" label="Profit and loss by token" meta="Largest total first. Average cost per token." columns={COLS} rows={data.tokens} rowKey={(r) => r.mint}
        hideOnPhone={['bought', 'sold', 'held', 'ret', 'n']} solana="Trades from Solana" attribution
        onselect={(r, via) => { if (via === 'pointer') router.go(hrefOf(r)); }} onopen={(r) => router.go(hrefOf(r))}>
        {#snippet cell(c, r)}
          {#if c.key === 'token'}<a class="tl-a" href={hrefOf(r)} tabindex="-1"><TokenLogo src={r.image_url} sym={name(r)} size={22} /><b>{@render tokName(r)}</b></a>
          {:else if c.key === 'bought'}{money(r.bought_sol, usdOf(r.bought_sol))}
          {:else if c.key === 'sold'}{money(r.sold_sol, usdOf(r.sold_sol))}
          {:else if c.key === 'held'}{#if r.held_qty > 1e-12}{#if r.no_price && !r.valued_by}<StateChip tone="muted">{r.no_price_why === 'none' ? 'No price now' : 'No reliable price'}</StateChip>{:else}{money(r.held_value_sol, usdOf(r.held_value_sol))}{#if r.valued_by}<span class="sub">{VALUED[r.valued_by]}</span>{/if}{/if}<span class="sub">{num(r.held_qty, r.held_qty >= 100 ? 0 : 2)} tokens</span>{:else}<span class="muted">None</span>{/if}
          {:else if c.key === 'real'}{@render res(r.realised_sol, r.realised_usd, false)}
          {:else if c.key === 'unreal'}{#if r.unrealised_sol != null}{@render res(r.unrealised_sol, r.unrealised_usd, false)}{/if}
          {:else if c.key === 'total'}<b>{@render res(r.total_sol, r.total_usd, false)}</b>
          {:else if c.key === 'ret'}{r.return_pct == null ? '' : `${r.return_pct < 0 ? MINUS : '+'}${num(Math.abs(r.return_pct), Math.abs(r.return_pct) >= 100 ? 0 : 1)}%`}
          {:else if c.key === 'n'}{num(r.trades)}
          {:else if c.key === 'go'}<Icon name="chevron-right" size={16} />{/if}
        {/snippet}
        {#snippet foot()}Click a token to see its trades. Sales plus what is held make each token's total, and the token totals add up to the headline.{/snippet}
      </Table>

      {#if received.length || t.received_sold_sol > 1e-9}
        <section class="card card-pad" id="kept-apart" tabindex="-1" aria-label="Sold, cost not known">
          <div class="card-h"><h2 class="card-t">Sold, cost not known</h2><span class="card-m">{money(t.received_sold_sol, usdOf(t.received_sold_sol))}, kept out of the result</span></div>
          <p class="note sent-w">Tare knows no cost in SOL for these {plural(received.length, 'token')}, so what they sold for is not counted as made or lost. Here is where they came from.</p>
          {#if older?.reading}<p class="note" role="status">Tare is reading the older buys of {plural(older.tokens, 'token')} now. Each leaves this list when its buy is found.</p>{/if}
          <table class="groups">
            <tbody>
              {#each groups as g (g.kind)}<tr><td>{g.words}</td><td class="n">{plural(g.list.length, 'token')}</td><td class="n fig">{money(g.sold, usdOf(g.sold))}</td></tr>{/each}
            </tbody>
          </table>
          {#if air}
            <label class="free"><input type="checkbox" bind:checked={freeAir} /> Count the {plural(air.list.length, 'airdrop')} as free</label>
            {#if freeAir}<p class="note" role="status">With {air.list.length === 1 ? 'it' : 'them'} at no cost, {you ? 'you' : 'it'} would have {made(t.total_sol + air.free)} <span class="fig">{money(Math.abs(t.total_sol + air.free), usdOf(Math.abs(t.total_sol + air.free)))}</span>. Only airdrops count as free here: the other tokens cost something.</p>{/if}
          {/if}
          <ul class="recv">
            {#each received as r (r.mint)}<li>{@render tokLink(r)}<span class="fig">{#if r.received_sold_sol > 1e-9}Sold for {money(r.received_sold_sol, usdOf(r.received_sold_sol))}{/if}{#if r.received_sold_sol > 1e-9 && (r.received_value_sol ?? 0) > 1e-9}{', '}{/if}{#if (r.received_value_sol ?? 0) > 1e-9}{num(r.received_qty, r.received_qty >= 100 ? 0 : 2)} still held, worth {money(r.received_value_sol, usdOf(r.received_value_sol))} now{/if}</span>{#if r.came_from}<span class="note came">{cameWords(r.came_from)}</span>{/if}</li>{/each}
          </ul>
        </section>
      {/if}

      <Disclosure summary="How this is worked out">
        <p class="note">Each token's cost is the average of what was paid for it, with the fees and tips of its buys. A sale takes that average cost for the tokens sold, and the difference is made or lost on the sale. Tokens bought before {fromDay} carry their cost in. What is still held is valued at CoinGecko's price now, less what it cost. The day-by-day line values what is held at {you ? 'your' : 'the wallet'}'s last trade price that day, and ends at the price now. Dollars are the SOL amounts at SOL's price now.</p>
      </Disclosure>
      <p class="note">By hold time, size, hour of day and trading app: see <a class="lnk" href="#/review">Where it went on Review</a>.</p>
      <p class="note"><Credit /></p>
    {/if}
  </div>
</Page>

<style>
  .money { display: flex; flex-direction: column; gap: var(--space-gap, 16px); }
  .sum { position: relative; display: flex; flex-direction: column; gap: 12px; }
  .unit { position: absolute; top: 12px; right: 12px; }
  .came { display: block; flex-basis: 100%; }
  .why { margin: -4px 0 0; max-width: 72ch; font-size: var(--text-body); }
  .reading { padding: 8px 12px; border-radius: var(--radius-sm, 6px); background: var(--bg-subtle, var(--bg)); }
  .bridge { list-style: none; margin: 4px 0 0; padding: 0; display: grid; }
  .br { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr) auto; gap: 16px; align-items: center; padding: 8px 0; border-top: 1px solid var(--border-subtle); }
  .br:first-child { border-top: 0; }
  .br-l { display: flex; flex-direction: column; gap: 2px; font-size: var(--text-small); min-width: 0; }
  .br-bar { position: relative; height: 14px; }
  .br-bar i { position: absolute; top: 0; height: 100%; border-radius: 2px; background: var(--fg); }
  .br-bar i.neg { background: var(--fg-muted); }
  .br.out .br-bar i { background: repeating-linear-gradient(135deg, var(--fg-muted) 0 3px, transparent 3px 6px); border: 1px solid var(--fg-muted); }
  .br.out .br-l > span:first-child { color: var(--fg-muted); }
  .br-v { text-align: right; font-weight: 600; white-space: nowrap; min-width: 92px; }
  .br.tot { border-top: 2px solid var(--fg); font-weight: 600; }
  .br.tot .br-l { font-size: var(--text-body); }
  .br.tot .br-v { font-size: 20px; }
  .br-bar i.res-bar { background: var(--fg); }
  .groups { width: 100%; border-collapse: collapse; margin: 8px 0 0; font-size: var(--text-small); }
  .groups td { padding: 6px 0; border-bottom: 1px solid var(--border-subtle); }
  .groups td.n { text-align: right; white-space: nowrap; padding-left: 16px; }
  .free { display: flex; align-items: center; gap: 8px; margin-top: 12px; font-size: var(--text-small); cursor: pointer; }
  #kept-apart:focus { outline: none; }
  .strip { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-gap, 16px); }
  .tile { display: block; color: inherit; text-decoration: none; }
  .tile.is-link:hover { border-color: var(--border); }
  .tile .k { margin: 0 0 4px; font-size: var(--text-small); color: var(--fg-muted); }
  .tile .big { margin: 0; min-height: 28px; display: flex; align-items: center; font-size: 20px; font-weight: 600; }
  .tile .big.none { font-size: var(--text-body); font-weight: 500; color: var(--fg-muted); }
  .tile .note { margin: 4px 0 0; }
  .tile-tok { display: flex; align-items: center; gap: 6px; }
  .tile-tok :global(svg:last-child) { margin-left: auto; color: var(--fg-faint, var(--fg-muted)); }
  .tile.is-link:hover .tile-tok :global(svg:last-child) { color: var(--fg); }
  .sub { display: block; font-size: var(--text-caption); color: var(--fg-muted); }
  .note { margin: 0; }
  .res { display: inline-flex; align-items: center; gap: 4px; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .res.up { color: var(--fg-ok, var(--fg)); }
  .res.down { color: var(--fg-danger, var(--fg)); }
  .res-w { font-size: var(--text-small); font-weight: 400; color: var(--fg-muted); }
  .tl-a { display: inline-flex; align-items: center; gap: 8px; color: inherit; text-decoration: none; }
  .tl-a:hover b { text-decoration: underline; }
  .card-h { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
  .card-h .card-t { margin: 0; }
  .card-m { font-size: var(--text-small); font-weight: 400; color: var(--fg-muted); }
  .sent-w { max-width: 72ch; margin-top: 4px; }
  .recv { list-style: none; margin: 8px 0 0; padding: 0; display: grid; }
  .recv li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 0; font-size: var(--text-small); }
  .recv li + li { border-top: 1px solid var(--border-subtle); }
  .recv .fig { font-weight: 600; text-align: right; }
  @media (max-width: 900px) {
    .strip { grid-template-columns: 1fr 1fr; }
  }
  @media (max-width: 720px) { .unit { position: static; align-self: flex-start; } }
  @media (max-width: 600px) {
    .br { grid-template-columns: minmax(0, 1fr) auto; gap: 4px 12px; }
    .br-bar { grid-column: 1 / -1; grid-row: 2; height: 8px; }
  }
  @media (max-width: 600px) { .strip { grid-template-columns: 1fr; gap: 10px; } }
</style>
