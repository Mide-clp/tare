<!--
  What it cost (#/costs), the app's main screen.
  The verdict, the cost card (one figure, the split, one action), the stage (every trade against size, the close look
  at one trade, or the cost by token, exchange or hour), Your trades, and the detail panel (where the cost went, or the
  picked trade). Route params: swap=<signature>, close=1, tab=token|venue|hour, rider=<SOL>.
  States: loading (the first answer, or a wallet still being read, with its progress), empty (no trades in the
  period), error (the API did not answer: its words and Try again; or prices that did not arrive for some trades).
  Reads GET /api/wallets/{id}/costs (?group=), /swaps, /swaps/{sig}, /costs.csv, and /api/wallets/{id} while a
  wallet is being read. The wallet is session.wallet; the period is the top bar's switch (shell.period).
  Keys: J K or the arrows step through trades (or groups), Enter or C the moment of the trade, Esc back then clear,
  R the ruler, [ ] move it, + - 0 zoom, 1 to 4 the views.
-->
<script lang="ts">
  import Credit from '../lib/components/Credit.svelte';
  import ExactLine from '../lib/components/ExactLine.svelte';
  import { pct, solD, walletName } from '../lib/format';
  import { paused, restWhen } from '../lib/partial';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import { untrack } from 'svelte';
  import { fly, fade } from 'svelte/transition';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import Stage, { type StageTool } from '../lib/components/Stage.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import { ApiError, getWallet, type Wallet } from '../lib/api';
  import { zoneName } from './wallet/data';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { addCommands } from '../lib/commands.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { reducedMotion } from '../lib/theme.svelte';
  import { dayMonth, spanDates, num, plural, short, sol, THIN, usd, windowWords } from '../lib/format';
  import CostCard, { costSums, type CostLineIn, type CostPart } from '../lib/components/CostCard.svelte';
  import FieldChart, { type FieldPoint } from './costs/FieldChart.svelte';
  import CloseChart from './costs/CloseChart.svelte';
  import GroupsChart from './costs/GroupsChart.svelte';
  import Table, { type TableColumn } from '../lib/components/Table.svelte';
  import CostBar from '../lib/components/CostBar.svelte';
  import Summary from './costs/Summary.svelte';
  import { changeLine, knownLine, knownOf, type Known } from './costs/periods';
  import type { Period } from '../lib/period';
  import ShareDialog from '../lib/components/ShareDialog.svelte';
  import Trade from './costs/Trade.svelte';
  import NoTrades from './start/NoTrades.svelte';
  import {
    FEE_LINES, LINE_WORDS, PRICE_SOURCE, PART_ORDER, csvHref, dFor, getAllSwaps, getCosts, getSwap, hourOf, periodWords, rangeQuery, shareWords,
    sideWord, symbolOf, venueOf, when, exchangeOf, appOf, DIRECT_HOVER, price, unescape, type Costs, type Group, type Swap, type SwapDetail, type Tab,
  } from './costs/data';
  import './costs/costs.css';
  import { getPlanPick, pickHref, type PlanPick } from './planner/pick';

  let costs = $state<Costs | null>(null);
  let shareOpen = $state(false);
  let swaps = $state<Swap[]>([]);
  let loadErr = $state<string | null>(null);
  let loadStatus = $state(0);
  let busy = $state(true);
  let nonce = $state(0);
  let progress = $state<Wallet | null>(null);
  // The period the shown costs are for, and the last answer of another period for the same wallet: switching
  // period says what changed.
  let costsPeriod = $state<Period | null>(null);
  let seen: { id: string; period: Period; k: Known } | null = null;
  let changeFrom = $state<{ period: Period; k: Known } | null>(null);

  // ---- the route: the picked trade, the close look, the view ------------------------------------------------------
  const q = $derived(router.route.query);
  const selSig = $derived(q.get('swap'));
  const sel = $derived(selSig ? swaps.find((x) => x.signature === selSig) ?? null : null);
  const isPriced = (x: Swap | null) => !!x && x.status === 'priced' && x.cost_bps != null;
  const close = $derived(q.get('close') === '1' && isPriced(sel));
  const TABS = [{ key: 'all', label: 'Every trade' }, { key: 'token', label: 'By token' }, { key: 'venue', label: 'By exchange' }, { key: 'hour', label: 'By time of day' }];
  const tab = $derived<Tab>((['token', 'venue', 'hour'] as const).find((t) => t === q.get('tab')) ?? 'all');
  const riderQ = $derived(q.get('rider'));
  let riderOn = $state(false);
  let rider = $state(2);
  $effect(() => { if (riderQ != null && +riderQ > 0) { riderOn = true; rider = +riderQ; } });
  let zoom = $state(1);
  let group = $state<string | null>(null);
  let jump = $state(false);
  let sheet = $state(false);

  // ---- the wallet, the period and the data ------------------------------------------------------------------------
  const wallet = $derived(session.wallet);
  // "You" for a wallet the person pasted or saved; "this wallet" on a share link.
  const you = $derived(!!wallet?.yours && !session.shared);
  const wid = $derived(wallet?.id ?? null);
  const range = $derived(rangeQuery(wallet, shell.period));
  const reading = (w: Wallet | null) => !!w && (w.status === 'queued' || w.status === 'reading' || w.status === 'pricing');


  $effect(() => {
    const id = wid, r = range, p = shell.period;
    void nonce;
    if (!id) return;
    const ac = new AbortController();
    busy = true;
    Promise.all([getCosts(id, 'all', r, ac.signal), getAllSwaps(id, r, ac.signal)])
      .then(([c, s]) => {
        const k = knownOf(c);
        if (seen?.id !== id) changeFrom = null;
        else if (seen.period !== p) changeFrom = { period: seen.period, k: seen.k };
        seen = { id, period: p, k };
        costs = c; costsPeriod = p; swaps = s.rows; loadErr = null; busy = false;
      })
      .catch((e: unknown) => {
        if ((e as Error).name === 'AbortError') return;
        loadErr = e instanceof ApiError ? e.message : 'Tare did not answer. Check your connection, then try again.';
        loadStatus = e instanceof ApiError ? e.status : 0;
        busy = false;
      });
    return () => ac.abort();
  });
  // A wallet still being read: ask for its progress every few seconds and refresh the figures with it.
  $effect(() => {
    const id = wid;
    if (!id || !reading(progress ?? wallet)) return;
    const t = setInterval(() => {
      getWallet(id).then((w) => { progress = w; nonce++; }).catch(() => {});
    }, 4000);
    return () => clearInterval(t);
  });
  $effect(() => { void wid; progress = null; });
  const live = $derived(progress ?? wallet);

  // The groups for the current tab, fetched when a group tab opens.
  let groupData = $state<Record<string, Group[]>>({});
  let groupErr = $state<string | null>(null);
  $effect(() => {
    const id = wid, r = range, t = tab;
    void nonce;
    if (!id || t === 'all') return;
    const ac = new AbortController();
    getCosts(id, t, r, ac.signal)
      .then((c) => {
        // Hours read in clock order, in the reader's own time zone; the other groups most costly first.
        const g = (c.groups ?? []).slice().sort(t === 'hour' ? (a, b) => localMin(a.key) - localMin(b.key) : (a, b) => b.cost_sol - a.cost_sol);
        groupData = { ...groupData, [`${t}|${r}`]: g }; groupErr = null;
      })
      .catch((e: unknown) => { if ((e as Error).name !== 'AbortError') groupErr = e instanceof ApiError ? e.message : 'Tare did not answer. Check your connection, then try again.'; });
    return () => ac.abort();
  });
  const groups = $derived(tab === 'all' ? null : groupData[`${tab}|${range}`] ?? null);

  function setTab(t: string) {
    group = null;
    router.setQuery({ tab: t === 'all' ? null : t, close: null });
  }

  // The swap detail for the picked trade.
  let details = $state<Record<string, SwapDetail>>({});
  let detailErr = $state<string | null>(null);
  $effect(() => {
    const id = wid, s = selSig;
    if (!id || !s || details[s]) return;
    const ac = new AbortController();
    detailErr = null;
    getSwap(id, s, ac.signal)
      .then((d) => { details = { ...details, [s]: d }; })
      .catch((e: unknown) => { if ((e as Error).name !== 'AbortError') detailErr = e instanceof ApiError ? e.message : 'Tare did not answer. Check your connection, then try again.'; });
    return () => ac.abort();
  });
  const detail = $derived(selSig ? details[selSig] ?? null : null);

  // ---- derived states --------------------------------------------------------------------------------------------
  const t = $derived(costs?.totals ?? null);
  const first = $derived(!costs && !loadErr);                              // nothing yet: the first answer is on its way
  const isReading = $derived(reading(live));
  const empty = $derived(!!t && t.swaps === 0 && !isReading);
  // every trade under 0.01 SOL: the lede says so; no card or chart of nothing
  const allSmall = $derived(!!t && !t.priced && t.left_out > 0 && (costs?.left_out_by_reason.find((r) => r.reason === 'too_small')?.count ?? 0) === t.left_out && !isReading);
  // A fee line that is zero says it was looked for.
  const NONE_WORDS: Record<string, string> = { bot: 'No trading app was paid on these trades.', failed: 'No transaction failed in these dates.', tips: 'No tips were paid.', network: 'No network fees were paid.' };
  // The full cost's fee lines, in the term list's order, with where each was read.
  const feeLines = $derived<CostLineIn[]>((t?.lines ?? []).filter((l) => (FEE_LINES as readonly string[]).includes(l.key))
    .map((l): CostLineIn => (l.sol > 0 ? { key: l.key, label: LINE_WORDS[l.key], value: l.sol, source: l.source ? (you ? l.source.replace(/^A trading app/, 'Your trading app') : l.source) : undefined }
      : { key: l.key, label: LINE_WORDS[l.key], value: 0, none: true, source: NONE_WORDS[l.key] }))
    // Trading app fees always shows, and Failed transactions for the whole wallet, so a reader knows they were counted.
    .concat(t?.lines && !t.lines.some((l) => l.key === 'bot') ? [{ key: 'bot', label: LINE_WORDS.bot, value: 0, none: true, source: NONE_WORDS.bot }] : [])
    .concat(t?.lines && !t.lines.some((l) => l.key === 'failed') ? [{ key: 'failed', label: LINE_WORDS.failed, value: 0, none: true, source: NONE_WORDS.failed }] : [])
    .sort((a, b) => FEE_LINES.indexOf(a.key as never) - FEE_LINES.indexOf(b.key as never)));
  /** What the card adds under the number: the failed transactions (the trades' counts are under the headline). */
  function countParts(x: NonNullable<typeof t>): string[] {
    return x.failed_n ? [plural(x.failed_n, 'failed transaction')] : [];
  }
  const feesAll = $derived(feeLines.reduce((a, l) => a + l.value, 0));
  // Under the headline: how many trades the total has a known cost for, and what the last switch of period changed.
  const waitWords = $derived(paused(wallet) && wallet ? `follow ${restWhen(wallet)}` : 'still being checked');
  const known = $derived(costs ? knownOf(costs) : null);
  const knownWords = $derived(known ? knownLine(known, waitWords) : '');
  const changeWords = $derived(known && changeFrom && costsPeriod ? changeLine(changeFrom, { period: costsPeriod, k: known }, waitWords) : null);
  const noPrices = $derived(!!t && !isReading && t.pending > 0);           // a ready wallet whose prices did not arrive
  const failed = $derived(!!loadErr && !costs);
  const gone = $derived(loadStatus === 404 || loadStatus === 403);
  const pendingSet = $derived(isReading ? new Set(swaps.filter((x) => x.status === 'pending').map((x) => x.signature)) : null);
  const waiting = $derived(Math.max(swaps.filter((x) => x.status === 'pending').length, live ? live.swaps_found - live.swaps_priced - (t?.left_out ?? 0) : 0));

  const keyOf = (x: Swap) => (tab === 'token' ? (x.symbol || short(x.mint)) : tab === 'venue' ? venueOf(x) : hourOf(x));
  const rows = $derived(group && tab !== 'all' ? swaps.filter((x) => keyOf(x) === group) : swaps);
  // The API groups hours in UTC ("14:00"); the reader sees them in their own time zone.
  const offMin = -new Date().getTimezoneOffset();
  const localMin = (k: string) => ((((Number(k.slice(0, 2)) || 0) * 60 + offMin) % 1440) + 1440) % 1440;
  const hhmm = (m: number) => `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
  const zoneWords = zoneName();
  /** A group's name as shown: a token whose symbol is blank shows its short mint; an hour shows in local time. */
  function groupLabel(k: string): string {
    if (tab === 'hour') return /^\d\d:00$/.test(k) ? hhmm(localMin(k)) : k;
    if (tab === 'venue' && k === 'Unknown venue') return 'Exchange not known';
    if (tab === 'token' && !k.replace(/[\sㅤᅟᅠ​]/g, '')) { const x = swaps.find((s) => s.symbol === k); return x ? short(x.mint) : 'No name'; }
    return unescape(k);
  }
  const groupRow = $derived(group && groups ? groups.find((g) => g.key === group) ?? null : null);
  const pricedRows = $derived(swaps.filter(isPriced));
  const points = $derived<FieldPoint[]>(pricedRows.filter((x) => x.size_sol != null && x.size_sol > 0).map((x) => ({
    id: x.id, sig: x.signature, size: x.size_sol!, bps: x.cost_bps!, title: `${when(x.at)} ${sideWord(x)} ${symbolOf(x)}, ${num(x.size_sol, 2)} SOL, cost ${pct(x.cost_bps)}`,
  })));

  // ---- the table ---------------------------------------------------------------------------------------------------
  const TRADE_COLS: TableColumn<Swap>[] = [
    { key: 'when', label: 'When', width: '120px' },
    // the trading app is the trade's second line at every width (the column crushed Trade beside the panel at 1280)
    { key: 'trade', label: 'Trade', width: 'auto', phoneWidth: 'auto' },
    { key: 'size', label: 'Size', align: 'right', figure: true, width: '80px' },
    { key: 'bar', label: 'What caused it', width: '88px' },
    { key: 'cost', label: 'Cost', align: 'right', figure: true, width: '92px', phoneWidth: '84px' },
    { key: 'pct', label: '% of trade', align: 'right', figure: true, width: '84px', phoneWidth: '80px' },
  ];
  // The bars share one scale so they compare: the 95th percentile of costs, so one outlier does not flatten the rest.
  const maxBps = $derived.by(() => {
    const v = rows.map((r) => Math.max(0, r.impact_bps ?? 0) + Math.max(0, r.timing_bps ?? 0) + Math.max(0, r.fees_bps ?? 0)).filter((x) => x > 0).sort((a, b) => a - b);
    return v.length ? v[Math.min(v.length - 1, Math.floor(v.length * 0.95))] : 100;
  });

  // ---- the card ----------------------------------------------------------------------------------------------------
  /** A set of swaps' cost in SOL per part: each swap's cost split by its parts' share (they add up to its cost). */
  function partsOfSwaps(list: Swap[]) {
    const s = { impact: 0, joined: 0, timing: 0, fees: 0 };
    for (const x of list) {
      if (!isPriced(x) || x.cost_sol == null || !x.cost_bps) continue;
      const k = x.cost_sol / x.cost_bps;
      if (x.impact_timing_joined) s.joined += (x.impact_bps ?? 0) * k;
      else { s.impact += (x.impact_bps ?? 0) * k; s.timing += (x.timing_bps ?? 0) * k; }
      s.fees += (x.fees_bps ?? 0) * k;
    }
    return s;
  }
  /**
   * The card's parts in the term list's order. A delay in the trade's favour stays in: the card takes it out of the
   * legend and says it in words under the rows.
   */
  function splitParts(s: { impact: number; joined: number; timing: number; fees: number }, base: number): CostPart[] {
    return PART_ORDER.map((k) => [k, s[k]] as const)
      .filter(([k, v]) => k !== 'joined' || Math.abs(v) > 0)
      .map(([k, v]) => ({ key: k, value: v })); // CostCard names them and prints them at the hero's decimals
  }
  const card = $derived.by(() => {
    if (close && sel) {
      const sp = detail?.split;
      const s = sp
        ? (sp.joined ? { impact: 0, joined: sp.impact_sol + sp.timing_sol, timing: 0, fees: sp.fees_sol } : { impact: sp.impact_sol, joined: 0, timing: sp.timing_sol, fees: sp.fees_sol })
        : partsOfSwaps([sel]);
      const d = solD(sel.cost_sol);
      return { kind: 'swap' as const, subject: sel.signature, value: sel.cost_sol, d, sub: [usd(sel.cost_usd, 2), `${pct(sel.cost_bps)} of the trade`],
        parts: splitParts(s, d).filter((p) => p.key !== 'impact' || !sel.impact_timing_joined).filter((p) => p.key !== 'timing' || !sel.impact_timing_joined) };
    }
    if (groupRow) {
      const list = rows;
      const d = solD(groupRow.cost_sol);
      const s = partsOfSwaps(list);
      s.fees = Math.max(0, groupRow.cost_sol - s.impact - s.timing - s.joined);
      return { kind: 'group' as const, subject: `g:${groupRow.key}`, value: groupRow.cost_sol, d, sub: [groupLabel(groupRow.key), plural(groupRow.priced, 'trade'), ...(pctSane(groupRow.cost_bps) ? [`${pct(groupRow.cost_bps)} of the SOL ${you ? 'you' : 'it'} traded`] : [])], parts: splitParts(s, d) };
    }
    if (t) {
      // The full cost: the price parts on the trades Tare could measure, every fee on every trade read, and
      // failed transactions. The counts say what it rests on: trades, and failed transactions apart.
      const d = solD(t.cost_sol);
      return { kind: 'all' as const, subject: 'all', value: t.cost_sol, d, sub: [usd(t.cost_usd), ...(t.priced && pctSane(t.cost_bps) ? [`${pct(t.cost_bps)} of the SOL ${you ? 'you' : 'this wallet'} traded`] : []), ...countParts(t)],
        parts: splitParts({ impact: t.impact_sol, joined: t.impact_timing_joined_sol, timing: t.timing_sol, fees: feeLines.length ? feesAll : t.fees_sol }, d),
        lines: feeLines.length ? feeLines : undefined };
    }
    return null;
  });

  // ---- words -------------------------------------------------------------------------------------------------------
  /** The period in view: the month's window as words; a day or a week as its dates, so the kicker matches the switch. */
  const rangeWords = (from: string | null, to: string | null) => {
    if (!from || !to) return windowWords(from, to);
    return spanDates(from, to);
  };
  /** "from 3 Nov to 3 Dec", or "on 3 Dec" for one day */
  const ledeDates = (from: string, to: string) => { const s = spanDates(from, to); return s.includes(' to ') ? `from ${s}` : `on ${s}`; };
  const kicker = $derived([wallet ? walletName(wallet) : null, costs ? rangeWords(costs.range.from, costs.range.to) : wallet ? windowWords(wallet.window_from, wallet.window_to) : null]);
  const panelKind = $derived(sel ? `${when(sel.at)} ${zoneWords} · ${exchangeOf(sel)}` : costs && !empty && !isReading && t?.priced ? rangeWords(costs.range.from, costs.range.to) : 'Trade details');
  /** What Plan a trade reads as the token: the symbol when it has one, else the token's address. */
  const tokenParam = (x: Swap) => (x.symbol?.replace(/[\sㅤᅟᅠ​]/g, '') ? symbolOf(x) : x.mint);
  // Trades not priced for a reason the user can act on or should know
  const outOf = (reason: string) => costs?.left_out_by_reason.find((r) => r.reason === reason)?.count ?? 0;
  const unchecked = $derived(outOf('call_budget'));
  const tooSmall = $derived(outOf('too_small'));
  const signedIn = $derived(!!session.me?.signed_in);
  // a cost over the whole trade cannot be read as a percent (A2)
  const pctSane = (bps: number | null | undefined) => bps != null && Math.abs(bps) <= 10000;
  /** The lede's sum, from the card's own rounding: "16.15 SOL: 15.18 SOL slippage plus 0.97 SOL fees and tips". */
  const ledeSums = $derived(card?.kind === 'all' && t?.priced ? costSums(card.parts, card.lines, card.value, card.d) : null);
  const share = $derived(t && t.cost_bps ? (t.impact_bps ?? 0) / t.cost_bps : 0);
  // The lede names the largest part: size alone, the wait, or fees and tips (and the bot's share of those).
  const leadWords = $derived.by(() => {
    if (!t || !t.cost_sol) return '';
    const fees = feeLines.length ? feesAll : t.fees_sol;
    const parts = [['size', t.impact_sol], ['wait', t.timing_sol], ['joined', t.impact_timing_joined_sol], ['fees', fees]] as const;
    const [top, v] = parts.reduce((a, b) => (b[1] > a[1] ? b : a));
    if (top === 'size') return `${shareWords(t.impact_sol / t.cost_sol)} of it was price impact.`;
    const lead = v / t.cost_sol > 0.5 ? 'Most of it' : 'The largest part';
    // "not sure which" never leads the verdict: the share of what was traded does
    if (top === 'joined') return '';
    if (top === 'fees') {
      const bot = t.bot_sol ?? 0;
      // "About half of the fees and tips went to its trading app."
      return bot > 0 && fees > 0 ? `${shareWords(bot / fees)} of the fees and tips went to ${you ? 'your' : 'its'} trading app.` : '';
    }
    return `${lead} was delay.`;
  });

  // ---- behaviour ---------------------------------------------------------------------------------------------------
  const desk = () => matchMedia('(width >= 1024px)').matches;
  function pick(x: Swap | null, via: 'pointer' | 'row' | 'key' = 'pointer') {
    jump = via === 'key';
    if (!x) { router.setQuery({ swap: null, close: null }); return; }
    router.setQuery({ swap: x.signature, close: close && isPriced(x) ? 1 : null });
    if (via !== 'key' && !desk()) sheet = true;
  }
  // A link to one trade (#/costs?swap=…) opens its sheet on the phone once the trades are in (once per visit).
  let linked = false;
  $effect(() => {
    if (linked || !sel) return;
    linked = true;
    if (!desk()) untrack(() => (sheet = true));
  });
  $effect(() => { if (!selSig) linked = true; });
  function pickSig(sig: string) { const x = swaps.find((s) => s.signature === sig); if (x) pick(x, 'pointer'); }
  function setClose(on: boolean) {
    if (on && !isPriced(sel)) return;
    router.setQuery({ close: on ? 1 : null, tab: null });
    if (on) { group = null; sheet = false; }
  }
  function step(d: number) {
    if (tab !== 'all' && !group) return stepGroup(d);
    const list = rows;
    if (!list.length) return;
    const i = sel ? list.indexOf(sel) : d > 0 ? -1 : list.length;
    const n = Math.min(list.length - 1, Math.max(0, i + d));
    pick(list[n], 'key');
  }
  const arrow = (d: number) => (tab === 'all' ? step(d) : stepGroup(d));
  function stepGroup(d: number) {
    if (!groups?.length) return;
    const i = group ? groups.findIndex((g) => g.key === group) : d > 0 ? -1 : groups.length;
    group = groups[Math.min(groups.length - 1, Math.max(0, i + d))].key;
  }
  const SIZES = [0.1, 0.15, 0.25, 0.35, 0.5, 0.75, 1, 1.5, 2, 3, 4, 5, 6, 8, 10, 12, 16, 20, 25, 30, 40, 50];
  function moveRider(d: number) {
    riderOn = true;
    let i = SIZES.findIndex((v) => v >= rider);
    if (i < 0) i = SIZES.length - 1;
    rider = SIZES[Math.min(SIZES.length - 1, Math.max(0, i + d))];
    router.setQuery({ rider });
  }
  function toggleRider() { riderOn = !riderOn; router.setQuery({ rider: riderOn ? rider : null }); }
  const setZoom = (z: number) => (zoom = Math.min(8, Math.max(1, z)));
  function escape() {
    if (close) setClose(false);
    else if (group) group = null;
    else if (sel) { pick(null); sheet = false; }
  }
  function retry() { loadErr = null; nonce++; }

  let gAt = 0;
  function onkey(e: KeyboardEvent) {
    if (e.defaultPrevented) return;                                  // the table answered it
    const el = e.target as HTMLElement | null;
    if (e.metaKey || e.ctrlKey || e.altKey || ui.blocking > 0 || shell.signIn || shell.more || shell.search || shell.keys) return;
    if (el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable)) return;
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    if (k === 'g') { gAt = performance.now(); return; }
    if (performance.now() - gAt < 1200) { gAt = 0; return; }       // the shell's G chord owns the next letter
    if (el?.closest('[role="tablist"], [role="toolbar"], .grow')) { if (k === 'ArrowLeft' || k === 'ArrowRight' || k === 'Enter' || k === ' ') return; }
    const map: Record<string, () => void> = {
      j: () => step(1), k: () => step(-1), ArrowDown: () => arrow(1), ArrowUp: () => arrow(-1), ArrowRight: () => arrow(1), ArrowLeft: () => arrow(-1),
      Enter: () => setClose(true), c: () => setClose(!close), Escape: escape,
      r: () => { if (tab === 'all' && !close) toggleRider(); }, '[': () => moveRider(-1), ']': () => moveRider(1),
      '+': () => setZoom(zoom * 2), '=': () => setZoom(zoom * 2), '-': () => setZoom(zoom / 2), '0': () => setZoom(1),
      '1': () => setTab('all'), '2': () => setTab('token'), '3': () => setTab('venue'), '4': () => setTab('hour'),
    };
    if (k === 'Enter' && el?.closest('button, a, summary')) return;
    if (k === 'Escape' && !close && !group && !sel) return;
    const f = map[k];
    if (!f || first || failed) return;
    e.preventDefault();
    f();
  }

  // The same keys in the keys sheet (?), while this page is open.
  $effect(() => addKeys('What it cost', [
    { label: 'Next or previous trade', keys: ['j', 'k'] },
    { label: 'Step through the view', keys: ['↓', '↑'] },
    { label: 'See the moment of the picked trade', keys: ['enter', 'c'] },
    { label: 'See the usual cost at a size', keys: ['r'] },
    { label: 'Move the line', keys: ['[', ']'] },
    { label: 'Zoom in or out on small trades', keys: ['+', '-'] },
    { label: 'Reset the view', keys: ['0'] },
    { label: 'Every trade', keys: ['1'] },
    { label: 'By token', keys: ['2'] },
    { label: 'By exchange', keys: ['3'] },
    { label: 'By time of day', keys: ['4'] },
  ]));

  // Trades in the command bar while this page is open.
  $effect(() => {
    if (!swaps.length) return;
    const list = swaps.slice(0, 500);
    return untrack(() => addCommands('Trades', list.map((x) => ({
      value: `trade:${x.signature}`, trail: ['Trades', `${sideWord(x)} ${symbolOf(x)}, ${when(x.at)}`], keywords: [symbolOf(x), x.venue ?? '', x.signature],
      run: () => router.go(`#/costs?swap=${encodeURIComponent(x.signature)}`),
    }))));
  });

  // ---- the stage ---------------------------------------------------------------------------------------------------
  const tools = $derived<StageTool[]>(
    first || failed || empty ? [] :
    tab !== 'all' ? [] :
    close ? [{ key: 'back', icon: 'chevron-left', label: 'Back to every trade', keys: 'Esc', onclick: () => setClose(false) }] :
    [
      { key: 'in', icon: 'zoom-in', label: 'Zoom in on small trades', keys: '+', disabled: zoom >= 8, onclick: () => setZoom(zoom * 2) },
      { key: 'out', icon: 'zoom-out', label: 'Zoom out', keys: '-', disabled: zoom <= 1, onclick: () => setZoom(zoom / 2) },
      { key: 'reset', icon: 'rotate-ccw', label: 'Reset the view', keys: '0', onclick: () => setZoom(1) },
      { sep: true, key: 's1' },
      { key: 'rider', icon: 'ruler', label: 'See the usual cost at a size', keys: 'R', pressed: riderOn, onclick: toggleRider },
      { key: 'moment', icon: 'eye', label: 'See the moment of the picked trade', keys: 'C', disabled: !isPriced(sel), onclick: () => setClose(true) },
    ]);
  const bandAt = (s: number) => costs?.by_size.find((b) => s >= b.lo && s < (b.hi ?? Infinity) && b.n) ?? null;
  // The stepper names what it steps: "Trade 3 of 56", "Token 2 of 8"; with nothing picked, how many there are.
  const NOUN = { token: ['Token', 'tokens'], venue: ['Exchange', 'exchanges'], hour: ['Hour', 'hours'] } as const;
  const stepLabel = $derived.by(() => {
    if (tab !== 'all') {
      const [one, many] = NOUN[tab], n = groups?.length ?? 0, i = group && groups ? groups.findIndex((g) => g.key === group) : -1;
      return i >= 0 ? `${one} ${num(i + 1)} of ${num(n)}` : `${num(n)} ${n === 1 ? one.toLowerCase() : many}`;
    }
    const i = sel ? rows.indexOf(sel) : -1;
    if (i >= 0) return `Trade ${num(i + 1)} of ${num(rows.length)}`;
    // With nothing picked, how many of the trades are dots
    return !close && points.length < rows.length ? `${num(points.length)} of ${plural(rows.length, 'trade')} shown` : plural(rows.length, 'trade');
  });
  const stageHeight = $derived(tab !== 'all' && groups ? `${Math.max(340, groups.length * 34 + 90)}px` : undefined);
  /**
   * Plan a cheaper trade opens on the costliest trade Plan a trade can estimate (GET plan-pick), and is not shown when
   * none can. The per-trade button shows only for a token that can be planned.
   */
  let planPick = $state<PlanPick | null>(null);
  $effect(() => {
    const id = wallet?.id;
    const q = range;
    void costs;
    if (!id) { planPick = null; return; }
    const ctl = new AbortController();
    getPlanPick(id, q, ctl.signal).then((p) => { planPick = p; }).catch(() => { planPick = null; });
    return () => ctl.abort();
  });
  const planHref = $derived(planPick?.pick ? pickHref(planPick.pick, planPick.pick.symbol?.trim() ? planPick.pick.symbol : planPick.pick.mint) : null);
  const canPlan = (mint: string) => !!planPick?.tokens.find((x) => x.mint === mint)?.can_plan;
  const hint = $derived(!selSig && !riderOn && tab === 'all' && !first && !failed && !empty && points.length ? 'Click a dot to see that trade' : undefined);
  const turn = (node: Element) => (reducedMotion() ? fade(node, { duration: 120 }) : fly(node, { y: 0, x: 24, duration: 320, opacity: 0 }));
</script>

<svelte:window onkeydown={onkey} />

{#snippet weighFoot()}
  {#if close && sel && sel.fair_price != null}
    <span>Market price<span class="fig">{price(sel.fair_price)} {sel.price_unit}</span></span>
    <span>Your price<span class="fig">{price(sel.swap_price)} {sel.price_unit}</span></span>
  {/if}
{/snippet}

{#snippet ledeMeta()}{knownWords}{#if changeWords}<span class="period-change" role="status">{changeWords}</span>{/if}{/snippet}

<Page aside={empty ? undefined : panel}>
  {#snippet lede()}
    <Lede {kicker} meta={knownWords && t && !empty && !failed && !first && !(close && sel) ? ledeMeta : undefined}>
      {#if failed && gone}This report is not available in this browser.
      {:else if failed}Tare could not add up this wallet's costs.
      {:else if wallet?.status === 'error' && t && !t.priced}{wallet.status_note || 'Tare could not get prices for this wallet just now.'}
      {:else if first || (isReading && !t?.priced)}{#if live && reading(live)}Reading this wallet. <Fig>{num(live.swaps_priced)}</Fig> of <Fig>{num(live.swaps_found)}</Fig> trades are checked so far.{:else}Adding up what this wallet's trades cost.{/if}
      {:else if isReading && live && t}Tare is still reading {you ? 'your' : 'this'} wallet. It has checked <Fig>{num(t.priced)}</Fig> of {you ? 'your' : 'its'} <Fig>{num(t.swaps)}</Fig> trades so far.{#if live.extending && t.priced && t.cost_sol != null}{' '}On those {num(t.priced)}, trading cost {you ? 'you' : 'this wallet'} <Fig>{sol(t.cost_sol, card?.d)}</Fig>.{/if}
      {:else if empty}No trades {periodWords(shell.period)}.
      {:else if close && sel}This {sel.side} of {symbolOf(sel)} cost you <Fig>{sol(sel.cost_sol, solD(sel.cost_sol))}</Fig>, {pct(sel.cost_bps, true)} of the trade.
      {:else if noPrices && t && paused(wallet) && wallet}Tare checked <Fig>{num(t.priced)}</Fig> of {you ? 'your' : "this wallet's"} <Fig>{num(t.swaps)}</Fig> trades so far; {num(t.pending)} more {t.pending === 1 ? 'follows' : 'follow'} {restWhen(wallet)}. On those {num(t.priced)}, trading cost {you ? 'you' : 'this wallet'} <Fig>{sol(t.cost_sol, card?.d)}</Fig>.
      {:else if noPrices && t}Tare could not get prices for <Fig>{num(t.pending)}</Fig> trades just now. The <Fig>{num(t.priced)}</Fig> it checked are below. Try again in a few minutes.
      {:else if t && !t.priced && tooSmall && tooSmall === t.left_out}{you ? 'Your' : 'This wallet\'s'} {plural(tooSmall, 'trade')} {tooSmall === 1 ? 'is' : 'are all'} under 0.01 SOL, too small to check prices on.{#if t.cost_sol > 0}{' '}{you ? 'You' : 'It'} paid <Fig>{sol(t.cost_sol)}</Fig> in fees and tips.{/if}
      {:else if t && ledeSums?.slippage && ledeSums.fees && ledeSums.totalLine}Trading cost {you ? 'you' : 'this wallet'} <Fig>{sol(t.cost_sol, card?.d)}</Fig> on {plural(t.swaps, 'trade')}{#if t.failed_n}{` and ${plural(t.failed_n, 'failed transaction')}`}{/if}{#if costs}, {ledeDates(costs.range.from, costs.range.to)}{/if}: <Fig>{ledeSums.slippage}{THIN}SOL</Fig> slippage plus <Fig>{ledeSums.fees}{THIN}SOL</Fig> fees and tips.{#if leadWords && pctSane(t.cost_bps)}{' '}{leadWords}{/if}
      {:else if t}Trading cost {you ? 'you' : 'this wallet'} <Fig>{sol(t.cost_sol, card?.d)}</Fig> on {plural(t.swaps, 'trade')}{#if !pctSane(t.cost_bps)}. The trades are too small for a percent to mean anything.{:else if leadWords}.{' '}{leadWords}{:else if t.cost_bps != null}, {pct(t.cost_bps, true)} of the SOL {you ? 'you' : 'it'} traded.{:else}.{/if}{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if unchecked && !signedIn && !isReading && !close}
      <p class="unchecked"><span>Tare checked {you ? 'your' : 'its'} first {plural(t?.priced ?? 0, 'trade')}. Sign in and it checks the other {num(unchecked)}.</span>
        <Button variant="neutral" glyph="circle-user" onclick={() => (shell.signIn = true)}>Sign in with a Solana wallet</Button></p>
    {/if}
    {#if failed && gone}
      <section class="card card-pad">
        <p>{loadErr}</p>
        <Button glyph="arrow-right" href="#/review">Check a wallet</Button>
      </section>
    {:else if failed}
      <section class="card card-pad">
        <div class="err" role="alert">
          <p class="err-t"><Icon name="triangle-alert" size={16} />Tare could not load {you ? 'your' : 'these'} costs</p>
          <p>{loadErr}</p>
          <Button glyph="rotate-cw" onclick={retry}>Try again</Button>
        </div>
      </section>
    {:else if first || (isReading && !t?.priced)}
      <CostCard value={null} parts={[]} label="What it cost, still being read">
        {#snippet note()}{live && reading(live) ? `${num(live.swaps_priced)} of ${num(live.swaps_found)} checked` : 'Adding up'}{/snippet}
      </CostCard>
    {:else if empty}
      <NoTrades dates={costs ? rangeWords(costs.range.from, costs.range.to) : ''} />
    {:else if card}
      <CostCard its={!you} value={card.value} d={card.d} sub={card.sub} parts={card.parts} subject={card.subject} lines={card.kind === 'all' ? card.lines : undefined} priceSource={PRICE_SOURCE}
        label={card.kind === 'swap' ? 'What this trade cost' : 'What it cost'} foot={card.kind === 'swap' && sel?.fair_price != null ? weighFoot : undefined}>
        {#snippet action()}
          {#if card.kind === 'swap' && sel}
            {#if canPlan(sel.mint)}<Button variant="primary" glyph="arrow-right" href="#/planner?token={encodeURIComponent(tokenParam(sel))}&size={sel.size_sol == null ? '' : +sel.size_sol.toPrecision(3)}&side={sel.side}">Plan a trade this size</Button>{/if}
          {:else}
            <!-- A report opened through a share link: read-only, and the main action is the reader's own wallet. -->
            {#if session.shared}<Button variant="primary" glyph="arrow-right" href="#/review">Check your own wallet</Button>
            {:else if planHref}<Button variant="primary" glyph="arrow-right" href={planHref}>Plan a cheaper trade</Button>{/if}
            {#if card.kind === 'all' && !session.shared}<Button onclick={() => (shareOpen = true)}>Share</Button>{/if}
          {/if}
        {/snippet}
      </CostCard>
    {/if}
  {/snippet}

  {#if !empty && !allSmall}
  {#if costs}<ExactLine exact={costs.exact} />{/if}
  <!-- The hint is drawn by the field chart above the plot, clear of the size ticks (Stage's pill sits on them). -->
  <Stage label="Cost against size" tabs={TABS} bind:tab={() => tab, setTab} {tools} height={stageHeight}
    step={first || failed ? undefined : { label: stepLabel, prev: () => step(-1), next: () => step(1) }}>
    {#snippet children({ tab: view })}
      {#if view === 'all'}
        {#if noPrices && !close && t && paused(wallet) && wallet}
          <div class="well-msg">
            <p class="note" role="status"><Icon name="clock" size={14} /> {plural(t.pending, 'trade')} {t.pending === 1 ? 'follows' : 'follow'} {restWhen(wallet)}. Tare goes on by itself and nothing is guessed in their place. The {num(t.priced)} already checked are in the total.</p>
          </div>
        {:else if noPrices && !close && t}
          <div class="well-msg">
            <div class="err" role="alert">
              <p class="err-t"><Icon name="triangle-alert" size={16} />Tare could not get prices just now</p>
              <p>{plural(t.pending, 'trade')} {t.pending === 1 ? 'is' : 'are'} waiting for prices from CoinGecko. Nothing is guessed in their place. The {num(t.priced)} already checked are in the total.</p>
              <Button glyph="rotate-cw" onclick={retry}>Try again</Button>
            </div>
          </div>
        {:else if close && sel}
          {#key sel.signature}
            <div class="fill" in:turn>
              {#if detail}<CloseChart {detail} />
              {:else if detailErr}<div class="well-msg"><p class="note">{detailErr}</p></div>
              {:else}<div class="well-msg center"><span class="ring" role="img" aria-label="Loading the moment of this trade"></span></div>{/if}
            </div>
          {/key}
        {:else}
          <FieldChart {points} bands={costs?.by_size ?? []} selected={isPriced(sel) ? selSig : null} {zoom} showLine={!isReading && !first}
            rider={riderOn ? rider : null} onpick={pickSig} {hint}
            onrider={(v, done) => { rider = v; if (done) router.setQuery({ rider: v }); }}
            pendingNote={isReading && waiting > 0 ? `${plural(waiting, 'trade')} still being checked` : null} />
        {/if}
      {:else if groups}
        <GroupsChart rows={groups} picked={group} label={groupLabel} typical={t?.median_bps ?? null} whose={you ? 'Your' : 'This wallet’s'} onpick={(k) => (group = k)} />
      {:else if groupErr}
        <div class="well-msg"><div class="err" role="alert"><p class="err-t"><Icon name="triangle-alert" size={16} />Tare could not load this view</p><p>{groupErr}</p><Button glyph="rotate-cw" onclick={retry}>Try again</Button></div></div>
      {:else}
        <div class="well-msg center"><span class="ring" role="img" aria-label="Loading"></span></div>
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if first}Dots appear as each trade is checked.
      {:else if tab === 'hour'}Hours are in your time zone ({zoneWords}), in clock order. Each dot is what a typical trade in that hour cost. The dashed line is the typical trade overall. <Credit />
      {:else if tab !== 'all'}Most costly first. Each dot is what a typical trade in that group cost. The dashed line is the typical trade overall. Click a row to see its trades. <Credit />
      {:else if close && sel}Other people's trades in the same pool, 5 minutes either side. The dashed line is the market price{#if detail?.arrival?.gap_s != null}, from a trade <Fig value={detail.arrival.gap_s} d={0} unit={detail.arrival.gap_s === 1 ? 'second' : 'seconds'} /> before yours{/if}. <Credit />
      {:else if isReading}Dots appear as each trade is checked.
      {:else if riderOn}
        {@const b = bandAt(rider)}
        {#if b?.median_bps != null}Trades of about <Fig value={rider} d={rider < 1 ? 2 : 1} unit="SOL" /> usually cost <b>{pct(b.median_bps)}</b>. That is from {plural(b.n, 'trade')}. Drag the line to try another size.
        {:else}You have no trades near <Fig value={rider} d={1} unit="SOL" />. Plan a trade estimates sizes you have not traded.{/if}
      {:else}Each dot is one trade. The line is what a trade of that size usually cost. Further right is bigger, and the scale gives small trades more room. <Credit />{/if}
    {/snippet}
  </Stage>
  {/if}

  {#if !failed && !empty}
    <div class="trades">
      <Table title="Your trades" label="Your trades" columns={TRADE_COLS} rows={first ? [] : rows} rowKey={(r) => String(r.id)} selected={sel ? String(sel.id) : null} {jump}
        meta={first ? 'Reading' : empty ? 'None' : groupRow ? `${plural(rows.length, 'trade')} in ${groupLabel(groupRow.key)}, newest first, times in your time zone (${zoneWords})` : `${plural(rows.length, 'trade')}, newest first, times in your time zone (${zoneWords})`}
        empty={first ? 'Trades appear here as they are read.' : `No trades ${periodWords(shell.period)}.`}
        page={100} noun="trade" fixed hideOnPhone={['size', 'ex', 'bar']} rowClass={(r) => (isPriced(r) ? undefined : 'out')}
        solana="Trades from Solana" attribution={rows.length > 0 && !first} onselect={(x, via) => pick(x, via === 'key' ? 'key' : 'row')} onopen={(x) => { pick(x, 'row'); setClose(true); }}>
        {#snippet cell(c, r)}
          {@const wait = pendingSet?.has(r.signature) || r.status === 'pending'}
          {@const out = !isPriced(r)}
          {#if c.key === 'when'}{when(r.at)}
          {:else if c.key === 'trade'}{sideWord(r)} {symbolOf(r)}<span class="app-ph" class:muted={!r.app} title={r.app ? undefined : DIRECT_HOVER}>{appOf(r)}</span>
          {:else if c.key === 'size'}{r.size_sol == null ? '' : r.size_sol < 0.01 ? 'under 0.01 SOL' : `${num(r.size_sol, 2)} SOL`}
          {:else if c.key === 'bar'}
            {#if wait}<span class="muted">Being checked</span>
            {:else if out}<span class="muted">{r.left_out_reason === 'call_budget' ? 'Still to check' : r.left_out_reason === 'too_small' ? 'Too small to check' : 'Could not be checked'}</span>
            {:else}<CostBar impact={r.impact_bps} timing={r.timing_bps} fees={r.fees_bps} joined={r.impact_timing_joined} max={maxBps} width="100%" />{/if}
          {:else if c.key === 'cost'}{#if wait}<span class="ring" role="img" aria-label="Being checked"></span>{:else if !out}<span class="is-tare">{sol(r.cost_sol)}</span>{:else}<span class="muted ph">{r.left_out_reason === 'call_budget' ? 'To check' : r.left_out_reason === 'too_small' ? 'Too small' : 'Not checked'}</span>{/if}
          {:else if c.key === 'pct'}{#if !out && !wait}{pct(r.cost_bps)}{/if}{/if}
        {/snippet}
        {#snippet foot()}{rows.length && !first ? 'Click a row to see that trade.' : ''}{/snippet}
      </Table>
    </div>
  {/if}

</Page>

{#snippet panel()}
    <DetailPanel kind={panelKind} bind:open={sheet} onclose={() => (sheet = false)}>
      <div class="cp">
        {#if sel}
          {#key sel.signature}<Trade swap={sel} {detail} error={detailErr} onclose={() => setClose(true)} canPlan={canPlan(sel.mint)} />{/key}
        {:else if costs && !empty && !isReading && t?.priced}
          <Summary {you} {costs} csv={csvHref(costs.wallet.id, range)} {range} onshare={session.shared ? undefined : () => (shareOpen = true)} />
        {:else}
          <div class="rise">
            <header class="slip-head">
              <h2 class="slip-t">{failed ? 'Nothing to show yet' : 'No trade picked'}</h2>
            </header>
            {#if failed}<p class="note">The trades show here once the costs load.</p>
            {:else}<p class="note">Click a dot or a row to see what that trade cost.</p>{/if}
          </div>
        {/if}
      </div>
    </DetailPanel>
{/snippet}

{#if wallet}<ShareDialog walletId={wallet.id} {range} bind:open={shareOpen} canShowAddress={!!wallet.yours} />{/if}

<style>
  /* the switch of period, said on its own line under the count */
  .period-change { display: block; margin-top: 4px; color: var(--fg); }
  .fill { position: absolute; inset: 0; }
  .well-msg { position: absolute; inset: 0; padding: 24px 60px 0 44px; }
  .well-msg.center { display: grid; place-items: center; padding: 0; }
  .well-msg .err { max-width: 64ch; }
  .err p { margin: 4px 0 10px; }
  .err-t { margin: 0; }
  .trades :global(.ex) { display: block; overflow: hidden; text-overflow: ellipsis; }
  @media (width < 1024px) {
    .well-msg { padding: 16px 56px 0 16px; }
    .trades :global(th), .trades :global(td) { padding: 0 8px; }
    .trades :global(td:first-child) { font-size: var(--text-small); }
  }
  /* On the phone the status word sits in the Cost cell; on desk it is in Where the cost went */
  .trades :global(.ph) { display: none; }
  /* On the phone the trading app is a small second line under the trade's name, which may wrap */
  .trades :global(.app-ph) { display: block; font-size: var(--text-small); color: var(--fg-muted); white-space: normal; }
  @media (width < 1024px) { .trades :global(.ph) { display: inline; } }
  .unchecked { display: flex; align-items: center; justify-content: space-between; gap: 16px; margin: 0 0 var(--space-gap, 16px); padding: 12px 16px; border-radius: 12px; background: var(--bg-sunk); }
  @media (max-width: 720px) { .unchecked { flex-direction: column; align-items: flex-start; } }
</style>
