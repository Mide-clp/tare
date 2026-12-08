<!--
  Plan a trade (#/planner?token=&size=&side=&split=1).
  What a trade of a given size would cost, before it is sent. Nothing is ever sent.
  Reads POST /api/plan/estimate (planner/model.ts) for the token, side and size.
  Reads GET /api/wallets/{id}/summary (pnl_by_token: mint, symbol) for the tokens of the wallet in view.
  A pasted token address also works. `token` in the address is a symbol of a wallet token, or a token address.
  States: loading; ready (with the split, past the recent trades of the pool, a busy pool partly read); too few trades;
  no SOL pool (404); too many plans (429, with when to try again); the source does not answer; no token yet.
  Keys: [ and ] (or the slider arrows) step the size, B buy or sell, X split, 1 to 7 tokens.
-->
<script lang="ts">
  import Credit from '../lib/components/Credit.svelte';
  import PlanTabs from '../lib/components/PlanTabs.svelte';
  import { pct, solD as solDec } from '../lib/format';
  import { untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import HelpMark from '../lib/components/HelpMark.svelte';
  import Stage, { type StageTool } from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import Tip from '../lib/components/Tip.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import { toast } from '../lib/toast.svelte';
  import PlanCard from './planner/PlanCard.svelte';
  import PlanControls from './planner/PlanControls.svelte';
  import CostCurve from './planner/CostCurve.svelte';
  import { anyKept, estimate, largestUnder, largestWords, looksLikeMint, planError, poolImpact, read, route, sizeWords, STEPS, unescape, type Plan, type PlanError, type Route, type Side, type TokenOption } from './planner/model';
  import { api, seg } from '../lib/api';
  import { getPlanPick, type PlanPick } from './planner/pick';
  import { checkSize, checkWords, laneLimits, overWords } from './planner/limits';
  import { getLimits, type Limits } from './limits/data';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { addCommands } from '../lib/commands.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { dayMonth, num, plural, short } from '../lib/format';
  import { afterSeconds, askAgain, atWords } from '../lib/when';

  const phone = new MediaQuery('(width < 1024px)', false);

  // ---- the tokens of the wallet --------------------------------------------------------------------------------------
  type PnlToken = { mint: string; symbol: string | null; bought_sol: number; sold_sol: number };
  let tokens = $state<TokenOption[]>([]);
  let tokensDone = $state(false);
  let badSize = $state(false);
  $effect(() => {
    const id = session.wallet?.id;
    if (!id) { if (session.loaded) tokensDone = true; return; }
    const ctl = new AbortController();
    api.get<{ pnl_by_token: PnlToken[] | null }>(`/api/wallets/${seg(id)}/summary`, { signal: ctl.signal })
      .then((s) => {
        // One for each token the wallet traded, most traded first, by its symbol.
        // A token with no symbol reads "Unnamed token Gt9b…EeAp", the same name as on its own page.
        // The catch-all row of the summary (no mint) is not a token.
        tokens = (s.pnl_by_token ?? [])
          .filter((t) => !!t.mint)
          .map((t) => { const sym = t.symbol ? unescape(t.symbol).replace(/[\sㅤᅟᅠ​]+/g, ' ').trim() : ''; return { mint: t.mint, label: sym || `${NONAME} ${short(t.mint)}`, mono: false, traded: (t.bought_sol ?? 0) + (t.sold_sol ?? 0) }; })
          .sort((a, b) => b.traded - a.traded);
        tokensDone = true;
      })
      .catch((e) => { if ((e as Error).name !== 'AbortError') { tokens = []; tokensDone = true; } });
    return () => ctl.abort();
  });
  const NONAME = 'Unnamed token';
  /** With no wallet the page opens on JUP, a token with a deep pool. */
  const JUP = 'JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN';

  // Which tokens of the wallet can be estimated, and the costliest trade that can. This spends no plan.
  let picks = $state<PlanPick | null>(null);
  let picksDone = $state(false);
  $effect(() => {
    const id = session.wallet?.id;
    if (!id) { if (session.loaded) picksDone = true; return; }
    const ctl = new AbortController();
    getPlanPick(id, '', ctl.signal)
      .then((p) => { picks = p; picksDone = true; })
      .catch((e) => { if ((e as Error).name !== 'AbortError') picksDone = true; });
    return () => ctl.abort();
  });
  // Your limits: the saved limits of the wallet. Starting limits that nobody saved have no effect here.
  // Reading them spends no plan and makes no CoinGecko call.
  let lim = $state<Limits | null>(null);
  $effect(() => {
    const id = session.wallet?.id;
    lim = null;
    if (!id) return;
    const ctl = new AbortController();
    getLimits(id, '', ctl.signal).then((x) => (lim = x)).catch(() => {});
    return () => ctl.abort();
  });
  const limActive = $derived(!!lim && lim.saved);
  const mine = $derived(!!session.wallet?.yours && !session.shared);

  /** A token that the planner can estimate, other than the one in view. Offer it when the one in view cannot be. */
  const otherToken = $derived.by(() => {
    if (!picks) return null;
    const can = new Set(picks.tokens.filter((t) => t.can_plan).map((t) => t.mint));
    return tokens.find((t) => t.mint !== mint && can.has(t.mint)) ?? null;
  });
  // A token shows by its symbol from the list of the wallet. Else it shows the name Tare learned for it
  // (from a plan answer, or the costliest trade of the wallet). Only a token with no known name shows its short address, in mono.
  let names = $state<Record<string, string>>({});
  const labelOf = (m: string | null) => (m ? tokens.find((t) => t.mint === m)?.label ?? names[m] ?? short(m) : '');
  const monoOf = (m: string | null) => !!m && !tokens.some((t) => t.mint === m) && !names[m];
  const learn = (m: string | null | undefined, s: string | null | undefined) => { const v = s ? unescape(s).trim() : ''; if (m && v && names[m] !== v) names[m] = v; };
  $effect(() => { learn(plan?.mint, plan?.symbol); learn(picks?.pick?.mint, picks?.pick?.symbol); });

  // ---- what is being planned ----------------------------------------------------------------------------------------
  const q0 = router.route.query;
  let wanted = $state(q0.get('token') ?? '');
  let mint = $state<string | null>(null);
  let side = $state<Side>(q0.get('side') === 'sell' ? 'sell' : 'buy');
  let size = $state(Math.min(100000, Math.max(0.01, Number(q0.get('size')) || 1)));
  let split = $state(q0.get('split') === '1');

  let plan = $state<Plan | null>(null);
  let err = $state<PlanError | null>(null);
  let loading = $state(false);
  let ctl: AbortController | null = null;

  // Resolve ?token= (a symbol of a wallet token, or an address) after the tokens load.
  // With no token asked for, the page opens with an answer: the most traded wallet token with a live pool,
  // at its usual buy (else 1 SOL). With no wallet: JUP at 1 SOL.
  $effect(() => {
    if (!tokensDone || mint) return;
    const w = wanted.trim();
    if (!w && !picksDone) return;
    const bySym = w ? tokens.filter((t) => t.label.toLowerCase() === w.toLowerCase()) : [];
    auto = !w;
    const m = looksLikeMint(w) ? w : bySym.length === 1 ? bySym[0].mint : w ? null : order()[0] ?? (tokens.length ? null : JUP);
    if (!w && !router.route.query.get('size') && picks?.median_buy_sol) untrack(() => { size = Math.min(100000, Math.max(0.01, picks!.median_buy_sol)); });
    if (m) untrack(() => pick(m, !w));
  });
  /** The wallet tokens in the order the page tries them: tokens with a live pool first, then by amount traded. */
  function order(): string[] {
    const can = new Set((picks?.tokens ?? []).filter((t) => t.can_plan).map((t) => t.mint));
    return tokens.map((t) => t.mint).sort((a, b) => Number(can.has(b)) - Number(can.has(a)));
  }

  // A new address for this page (the command bar, a link from another screen) starts again from that address.
  let wrote = '';
  $effect(() => {
    const r = router.route;
    if (r.id !== 'planner' || r.hash === wrote) return;
    untrack(() => {
      const q = r.query, t = q.get('token');
      const s = Number(q.get('size')), sd: Side = q.get('side') === 'sell' ? 'sell' : 'buy';
      if (s > 0) size = Math.min(100000, s);
      split = q.get('split') === '1';
      if (t && t !== mint && t !== labelOf(mint)) { wanted = t; mint = null; return; }
      if (sd !== side) { side = sd; void load(); }
    });
  });

  function sync() {
    const lb = labelOf(mint);
    const t = mint && !lb.startsWith(NONAME) && tokens.filter((x) => x.label === lb).length === 1 && !monoOf(mint) ? lb : mint;
    router.setQuery({ token: t, size: sizeWords(size).replace(/,/g, ''), side, split: split ? 1 : null });
    wrote = router.route.hash;
  }

  async function load(force = false) {
    if (!mint) return;
    const kept = force ? null : anyKept(mint, side);
    if (kept) { plan = kept; err = null; afterSize(); sync(); return; }
    ctl?.abort();
    const c = (ctl = new AbortController());
    loading = true; err = null;
    if (plan && (plan.mint !== mint || plan.side !== side)) plan = null;
    try {
      const p = await estimate(mint, side, size, c.signal);
      if (c.signal.aborted) return;
      plan = p;
    } catch (e) {
      if ((e as Error).name === 'AbortError') return;
      plan = null; err = planError(e);
    } finally {
      if (ctl === c) loading = false;
    }
    sync();
  }

  /** Past the recent trades of the pool, the API gives words for the figure. If they are missing, ask once for that size. */
  function afterSize() {
    const r = plan ? read(plan, size) : null;
    if (r && r.est.beyond_data && !plan!.beyond_words && mint) {
      const kb = anyKept(mint, side, true);
      if (kb) { plan = kb; return; }
      void estimate(mint, side, size).then((p) => { if (p.mint === mint && p.side === side) plan = p; }).catch(() => {});
    }
  }

  // Opened on a token that Tare chose: if that token has no estimate, go to the next chip (3 tries at most).
  // Then say so plainly. A refusal for the day (rate_limited) stops at once, because the next token gets the same.
  let auto = $state(false);
  let gaveUp = $state(false);
  const tried = new Set<string>();
  $effect(() => {
    if (!auto || loading || !mint || !(tooFew || (err && err.code !== 'rate_limited'))) return;
    untrack(() => {
      tried.add(mint!);
      const next = order().filter((m) => !tried.has(m))[0];
      if (tried.size >= 3 || !next) { auto = false; gaveUp = true; return; }
      pick(next, true);
    });
  });
  function pick(m: string, chosen = false) {
    if (!chosen) { auto = false; gaveUp = false; }
    if (m === mint) return;
    mint = m; wanted = '';
    void load();
  }
  function setSide(s: Side) { if (s === side) return; side = s; void load(); }
  function flip() { setSide(side === 'buy' ? 'sell' : 'buy'); }
  let live = $state<number | null>(null);
  function commit(v: number) { live = null; if (!(v > 0)) return; size = v; afterSize(); sync(); }
  function nudge(d: number) {
    const v = d > 0 ? STEPS.find((s) => s > size * 1.0001) : STEPS.slice().reverse().find((s) => s < size * 0.9999);
    if (v != null) commit(v);
  }
  function toggleSplit() { if (!splitHelps) return; split = !split; sync(); }

  // ---- what the screen shows ----------------------------------------------------------------------------------------
  const shownSize = $derived(live ?? size);
  const reading = $derived(plan && plan.mint === mint && plan.side === side ? read(plan, shownSize) : null);
  const tooFew = $derived(!!plan && plan.mint === mint && plan.side === side && !plan.enough);
  const sym = $derived(labelOf(mint));
  const verb = $derived(side === 'buy' ? 'Buying' : 'Selling');
  const beyondWords = $derived(reading?.est.beyond_data ? plan?.beyond_words ?? null : null);
  /** All sizes in the table are past the largest recent trade of the pool: one sentence, no figure and no table. */
  const allBeyond = $derived(!!reading && reading.sizes.length > 0 && reading.sizes.every((e) => e.beyond_data));
  const allBeyondLine = $derived(plan?.all_beyond_words ?? 'This pool had too few recent trades to estimate any size.');
  const window24 = $derived(plan?.window_to ? dayMonth(plan.window_to) : null);
  /** A request is in flight: the wallet tokens, its picks or a plan. Only then does a spinner show. */
  const inFlight = $derived(loading || (!!session.wallet?.id && (!tokensDone || !picksDone)) || (!session.loaded));
  // The pool size gives an answer for any size: the impact at the size on screen.
  // When that is over 5%, it gives the largest sizes under 1% and 5%, not "no estimate".
  const reserve = $derived(plan && plan.mint === mint ? plan.pool_estimate?.reserve_sol ?? 0 : 0);
  const impact = $derived(poolImpact(reserve, shownSize));
  // The chart line goes a little past the relevant sizes (the size, the recent trades, the largest size under 5%).
  // It does not go out to 100,000 SOL. The edge marks where the recent trades end.
  const chart = $derived.by(() => {
    const bs = plan?.bands ?? [];
    const tradeEnd = plan?.pool_from_sol ? plan.pool_from_sol / 1.5 : plan?.pool_words ? 0 : plan?.max_sol ?? 0;
    const cap = Math.max(size, tradeEnd, plan?.pool_estimate?.under_5pct_sol ?? 0) * 1.5;
    const i = bs.findIndex((b) => b.size_sol >= cap);
    return { bands: i < 0 ? bs : bs.slice(0, i + 1), max: tradeEnd, past: plan?.pool_from_sol ? "From the pool's size" : 'Bigger than any recent trade' };
  });
  /** True when the line at the size on screen comes from the pool size: all sizes with too few trades, else past pool_from_sol. */
  const fromPool = (s: number) => !!plan?.pool_words && (plan.pool_from_sol == null || s > plan.pool_from_sol);

  // The Jupiter route for the size on screen. Use the route of the plan if the plan was for this size.
  // Else ask for it alone after the size settles. This spends no plan.
  let jr = $state<(Route & { key: string }) | null>(null);
  const jkey = $derived(mint ? `${mint}|${side}|${size}` : '');
  $effect(() => {
    const k = jkey, p = plan;
    if (!k || !p || p.mint !== mint || p.side !== side) return;
    if (Math.abs(p.size_sol - size) < 1e-9) { jr = { key: k, jupiter: p.jupiter, jupiter_words: p.jupiter_words, gap_words: p.gap_words }; return; }
    const c = new AbortController();
    const own = untrack(() => read(p, size));
    const t = setTimeout(() => {
      route(mint!, side, size, own ? own.est.cost_bps / 100 : null, p.pool, c.signal).then((r) => (jr = { key: k, ...r }))
        .catch((e) => { if ((e as Error).name !== 'AbortError') jr = { key: k, jupiter_words: 'Jupiter did not answer just now, so this estimate is from the largest single pool alone.' }; });
    }, 400);
    return () => { clearTimeout(t); c.abort(); };
  });
  const jup = $derived(jr && jr.key === jkey && live == null ? jr : null);

  // ---- the headline: the Jupiter quote across all pools; the largest single pool only when Jupiter has none ----
  type Head = { from: 'jupiter' | 'pool'; cost: number; bps: number; split: { trades: number; size_sol_each: number; cost_sol: number; bps: number; saves_sol: number } | null };
  /** Jupiter could not quote this size (no route, or no answer). The pool leads alone, with a label. */
  const jFail = $derived(!!jup && !jup.jupiter);
  const jNoWay = $derived(!!jup?.jupiter_words?.startsWith('Jupiter found no way'));
  const head = $derived.by<Head | null>(() => {
    const j = jup?.jupiter;
    if (j) return { from: 'jupiter', cost: j.cost_sol, bps: j.impact_pct * 100,
      split: j.split ? { trades: j.split.trades, size_sol_each: j.split.size_sol_each, cost_sol: j.split.cost_sol, bps: j.split.impact_pct * 100, saves_sol: j.split.saves_sol } : null };
    if (jFail && reading && !allBeyond) return { from: 'pool', cost: reading.cost_sol, bps: reading.est.cost_bps,
      split: { trades: reading.split.trades, size_sol_each: reading.split.size_sol_each, cost_sol: reading.split.cost_sol, bps: reading.split.cost_bps, saves_sol: reading.split.saves_sol } };
    return null;
  });
  /** Waiting for the Jupiter quote of the size on screen (during a drag, or before the answer). */
  const jWait = $derived(!!mint && !!plan && plan.mint === mint && !err && !jup);
  const fromJup = $derived(head?.from === 'jupiter');
  /** Offer a split only when it saves at least 1% of the cost. Else say "Splitting would not make this cheaper." */
  const splitHelps = $derived(!!head?.split && head.split.trades > 1 && head.cost > 0 && head.split.saves_sol >= head.cost * 0.01);
  const useSplit = $derived(split && splitHelps);
  const largest = $derived(plan && plan.mint === mint && plan.side === side ? plan.jupiter_largest ?? null : null);
  const largestLine = $derived(largest
    ? `The largest trade under 1% price impact is ${largestWords(largest.under_1pct_sol, largest.below_1pct_sol, largest.more_1pct)}, under 5% ${largestWords(largest.under_5pct_sol, largest.below_5pct_sol, largest.more_5pct)}.`
    : null);
  // Over 5%: the Jupiter sizes when Jupiter leads; the sizes of the largest pool, with a label, when it leads.
  const tooBig = $derived(head && head.bps > 500
    ? fromJup
      ? `Too big for one trade: about ${pct(head.bps)} price impact, even across all pools.${largestLine ? ` ${largestLine}` : ''}`
      : reserve > 0 && impact > 5
        ? `Too big for the largest single pool: about ${pct(impact * 100)} price impact. The largest trade under 1% is ${sizeWords(largestUnder(reserve, 1))} SOL, under 5% ${sizeWords(largestUnder(reserve, 5))} SOL.`
        : null
    : null);
  /** The largest single pool alone, as a second line under the Jupiter quote. */
  const poolLine = $derived(fromJup
    ? reading && !allBeyond ? `In the largest single pool: ${pct(reading.est.cost_bps)}.` : plan?.pool_empty_words ? `In the largest single pool: nothing, it is nearly empty.` : null
    : null);
  const gapLine = $derived(fromJup && poolLine && reading ? jup?.gap_words ?? null : null);
  const fromLine = $derived(head ? head.from === 'jupiter' ? `Jupiter's quote across all pools${jup?.jupiter?.venues?.length ? `, through ${jup.jupiter.venues.slice(0, 3).join(', ')}` : ''}.` : jup?.jupiter_words ?? null : null);

  let sheet = $state(false);
  let stageTab = $state('');
  $effect(() => { if (mint) stageTab = mint; });
  $effect(() => { const t = stageTab; if (t && t !== untrack(() => mint)) untrack(() => pick(t)); });
  const tabs = $derived.by(() => {
    const top = tokens.slice(0, 6);
    if (mint && !top.some((t) => t.mint === mint)) top.push({ mint, label: labelOf(mint), mono: monoOf(mint), traded: 0 });
    return top.map((t) => ({ key: t.mint, label: t.label, title: t.label.startsWith(NONAME) ? t.mint : undefined }));
  });

  const tools = $derived<StageTool[]>([
    { key: 'side', label: side === 'buy' ? 'Buying now. Switch to selling' : 'Selling now. Switch to buying', icon: 'git-compare', keys: 'B', onclick: flip },
    { key: 'split', label: useSplit ? 'Back to one trade' : splitHelps ? 'Split the trade in 3' : 'Splitting would not make this cheaper', icon: 'list-ordered', keys: 'X', pressed: useSplit, disabled: !splitHelps, onclick: toggleSplit },
  ]);

  // ---- the size against Your limits: each trade as placed (one, or each of the smaller ones) ----------------------
  const checks = $derived(limActive && lim && reading && !allBeyond
    ? checkSize(lim.limits, useSplit ? reading.split.size_sol_each : shownSize, head ? (useSplit && head.split ? head.split.bps : head.bps) : useSplit ? reading.split.cost_bps : reading.est.cost_bps, plan?.pool_reserve_sol)
    : []);
  const overLine = $derived(overWords(checks, mine));
  const lane = $derived(limActive && lim && plan?.bands ? laneLimits(lim.limits, plan.bands, plan.max_sol ?? 0, plan.pool_reserve_sol) : []);
  const laneWho = $derived(mine ? ['Your limits', 'Your limit'] : ['Its limits', 'Its limit']);

  type SizeRow = { id: string; size: number; cost: number; bps: number; low: number; high: number; beyond: boolean; at: boolean };
  const rows = $derived<SizeRow[]>((reading?.sizes ?? []).map((e) => ({
    id: String(e.size_sol), size: e.size_sol, cost: (e.size_sol * e.cost_bps) / 1e4, bps: e.cost_bps, low: e.low_bps, high: e.high_bps,
    beyond: e.beyond_data, at: Math.abs(e.size_sol - shownSize) < 1e-9,
  })));

  // ---- keys and search ----------------------------------------------------------------------------------------------
  let gAt = 0;
  function onkey(e: KeyboardEvent) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || ui.blocking > 0) return;
    const t = e.target as HTMLElement | null;
    if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable || t.getAttribute('role') === 'slider')) return;
    const k = e.key.toLowerCase();
    if (performance.now() - gAt < 1200) { gAt = 0; return; }
    if (k === 'g') { gAt = performance.now(); return; }
    if (k === '[') { nudge(-1); e.preventDefault(); }
    else if (k === ']') { nudge(1); e.preventDefault(); }
    else if (k === 'b') { flip(); e.preventDefault(); }
    else if (k === 'x') { toggleSplit(); e.preventDefault(); }
    else if (/^[1-7]$/.test(k) && tabs[Number(k) - 1]) { pick(tabs[Number(k) - 1].key); e.preventDefault(); }
  }
  $effect(() => addKeys('Plan a trade', [
    { label: 'A smaller or bigger size', keys: ['[', ']'] },
    { label: 'Buying or selling', keys: ['b'] },
    { label: 'Split the trade in 3, or back to one', keys: ['x'] },
    { label: 'A token above the chart, by its place, 1 to 7', keys: ['1'] },
  ]));
  // addCommands reads the command list it changes. Run it untracked, or the effect runs again on its own write.
  $effect(() => {
    const items = tokens.map((t) => ({
      value: `plan:${t.mint}`, label: `Plan a trade of ${t.label}`, trail: ['Plan a trade', t.label], keywords: [t.label, t.mint],
      run: () => router.go(`#/planner?token=${encodeURIComponent(t.mint)}`),
    }));
    return untrack(() => addCommands('Plan a trade', items));
  });

  /** A cost as a figure with no unit, at the size rule (3 decimals under 1 SOL).
   *  An estimate at or below the fair price is no cost: 0, and the sentence says so. */
  const fig = (v: number) => (v <= 0 ? '0' : v < 0.001 ? 'under 0.001' : num(v, solDec(v)));
  const solFig = (v: number) => `${fig(v)} SOL`;
  /** The likely range of a cost, never negative: "up to 1.5%" when the low end is at or below the market price. */
  const range = (lo: number, hi: number) => (hi <= 0 ? 'at the market price or better' : pct(hi).startsWith('under') ? pct(hi) : lo <= 0 ? `up to ${pct(hi)}` : `${pct(lo)} to ${pct(hi)}`);
  const beyondLine = $derived(plan?.beyond_words ?? 'Bigger than any recent trade in this pool, so the real cost is likely higher than this.');
  const splitLine = 'Leave a few minutes between the trades so the price can recover.';
  const what = $derived(side === 'buy' ? `Buy ${sym || 'a token'} with ${sizeWords(shownSize)} SOL` : `Sell ${sizeWords(shownSize)} SOL of ${sym || 'a token'}`);

  // After too many plans, Try again waits for the time from the API.
  let waiting = $state(false);
  $effect(() => {
    const at = err?.retryAt;
    if (!at || at <= Date.now()) { waiting = false; return; }
    waiting = true;
    const t = setTimeout(() => (waiting = false), at - Date.now());
    return () => clearTimeout(t);
  });
</script>

<svelte:window onkeydown={onkey} />

{#snippet controls(idp: string)}
  <PlanControls {tokens} {mint} name={mint ? names[mint] ?? '' : ''} {size} {side} {idp} ontoken={pick} onsize={commit} onside={setSide} onbad={(b) => (badSize = b)} />
{/snippet}

{#snippet problem()}
  {#if err && err.code !== 'rate_limited'}
    <div class="err" role="alert">
      {#if err.code !== 'no_pool'}
        <p class="err-t"><Icon name="circle-alert" size={16} />{err.code === 'rate_limited' ? askAgain(err.retryAt ? Math.max(0, (err.retryAt - Date.now()) / 1000) : null, 'plans') : err.code === 'source' || err.status === 0 ? 'Tare could not get prices just now.' : 'Tare has no estimate for this yet'}</p>
        <p>{err.words}</p>
      {/if}
      {#if err.code === 'no_pool'}
        {#if otherToken}<Button variant="neutral" onclick={() => pick(otherToken.mint)}>Plan {otherToken.label} instead</Button>{/if}
      {:else if err.code !== 'bad_mint'}
        <Button variant="neutral" glyph="rotate-cw" unavailable={waiting ? 'Wait until the time above, then try again.' : undefined} onclick={() => load(true)}>Try again</Button>
      {/if}
    </div>
  {/if}
{/snippet}

<Page>
  {#snippet lede()}
    <PlanTabs here="plan" mint={mint} />
    <Lede kicker={[mint ? `${verb} ${sym} ${side === 'buy' ? 'with' : 'for'} SOL` : 'Plan a trade', fromJup ? "From Jupiter's quote across all pools" : "Based on the largest pool's trades in the last 24 hours"]}
      meta={head ? 'An estimate only. Nothing is sent.' : undefined}>
      {#if gaveUp && !head}Tare could not estimate the first {plural(tried.size, 'token')} it tried. Pick another token above, or paste a token address.
      {:else if !mint && !inFlight}Pick a token to see what a trade of it would cost.
      {:else if badSize}Enter a size to see what this trade would cost.
      {:else if err && err.code === 'no_pool'}{err.words}
      {:else if err && err.code === 'rate_limited'}{@const at = err.retryAt ? atWords(afterSeconds(Math.max(0, (err.retryAt - Date.now()) / 1000))) : 'later'}{err.why === 'busy' ? `Tare has reached today’s limit for prices. Plans work again ${at}.` : askAgain(err.retryAt ? Math.max(0, (err.retryAt - Date.now()) / 1000) : null, 'plans')}
      {:else if err}There is no estimate for <span class:mono={monoOf(mint)}>{sym}</span> yet.
      {:else if head && tooBig}
        {tooBig}
      {:else if head && head.cost <= 0}
        {verb} <Fig>{sizeWords(shownSize)} SOL</Fig> of <span class:mono={monoOf(mint)}>{sym}</span> now would cost you almost nothing{fromJup ? ': Jupiter quotes it at the market price.' : '. Recent trades this size got the market price or better.'}
      {:else if head}
        {verb} <Fig>{sizeWords(shownSize)} SOL</Fig> of <span class:mono={monoOf(mint)}>{sym}</span> now would cost you {head.cost < 0.001 ? '' : 'about '}<Fig>{solFig(head.cost)}</Fig> in price impact{fromJup ? ', quoted by Jupiter across all pools' : ', in the largest single pool alone'}.
        {#if head.cost < 0.001}A trade this small costs the same in one go or in parts.{:else if splitHelps && head.split}Split into {head.split.trades} smaller trades, it would cost {head.split.cost_sol < 0.001 ? '' : 'about '}<Fig>{solFig(head.split.cost_sol)}</Fig>.{:else}Splitting would not make this cheaper.{/if}
      {:else if jWait && !jFail}Asking Jupiter what <Fig>{sizeWords(shownSize)} SOL</Fig> of {sym || 'this token'} would cost.
      {:else if jFail && (tooFew || plan?.pool_empty_words) && !reading}{jNoWay ? 'Jupiter found no way to make this trade' : 'Jupiter did not answer just now'}, and the largest pool that trades <span class:mono={monoOf(mint)}>{sym}</span> against SOL {plan?.pool_empty_words ? 'is nearly empty' : 'had too few recent trades'}. Tare cannot say what this trade would cost.
      {:else if tooFew && plan && plan.trades_read === 0}The <span class:mono={monoOf(mint)}>{sym}</span> pool had no recent trades, so Tare cannot say what a trade would cost.
      {:else if tooFew && plan}The <span class:mono={monoOf(mint)}>{sym}</span> pool had only <Fig>{num(plan.trades || plan.trades_read)}</Fig> recent {(plan.trades || plan.trades_read) === 1 ? 'trade' : 'trades'}, too few to say what a trade would cost.
      {:else if allBeyond}{allBeyondLine}
      {:else if inFlight}Working out what <Fig>{sizeWords(size)} SOL</Fig> of {sym || 'this token'} would cost.
      {:else}Pick a token to see what a trade of it would cost.{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if err}
      {@render problem()}
    {:else}
      {@const idle = !mint && !inFlight}
      {@const none = !head && !jWait}
      <PlanCard value={head ? (useSplit && head.split ? head.split.cost_sol : head.cost) : null} none={none ? idle ? 'No token picked' : 'No estimate' : undefined} fmt={fig}
        subject={`${mint}|${side}|${shownSize}|${useSplit}`} warn={overLine}
        sub={head
          ? [...((useSplit && head.split ? head.split.bps : head.bps) > 0 ? [`${pct(useSplit && head.split ? head.split.bps : head.bps)} price impact`] : []),
            ...(head.from === 'pool' && reading ? [`likely ${range(reading.est.low_bps, reading.est.high_bps)}`] : []),
            useSplit && head.split ? `in ${head.split.trades} trades of ${sizeWords(head.split.size_sol_each)} SOL` : 'in one trade']
          : none && tooFew && plan ? [plan.words ?? ''] : []}
        ways={head && head.split ? [
          { label: 'In one trade', value: head.cost, on: !useSplit },
          { label: `In ${head.split.trades} trades of ${sizeWords(head.split.size_sol_each)} SOL`, value: head.split.cost_sol, on: useSplit },
        ] : jWait ? [{ label: 'In one trade', value: null, on: true }, { label: 'In 3 smaller trades', value: null, on: false }] : []}
        saves={head?.split && splitHelps ? { label: 'Splitting saves', value: Math.max(0, head.split.saves_sol) } : null}>
        {#snippet action()}
          {#if head?.split && splitHelps}
            <Button variant={useSplit ? 'neutral' : 'primary'} glyph={useSplit ? undefined : 'columns-2'} onclick={toggleSplit} aria-keyshortcuts="x">
              {useSplit ? 'Back to one trade' : `Split into ${head.split.trades} trades`}
            </Button>
          {/if}
        {/snippet}
        {#snippet notes()}
          {#if fromLine && mint}<p class="pl-note"><StateChip tone="muted" icon={fromJup ? 'git-compare' : 'layers'}>{fromJup ? 'Jupiter' : 'Largest single pool'}</StateChip><span>{fromLine}</span></p>{/if}
          {#if head && !splitHelps && head.cost > 0}<p class="pl-note"><span>Splitting would not make this cheaper.</span></p>{/if}
          {#if largestLine && fromJup && !tooBig}<p class="pl-note"><span>{largestLine}</span></p>{/if}
          {#if poolLine}<p class="pl-note"><span>{poolLine}{gapLine ? ` ${gapLine}` : ''}</span></p>{/if}
          {#if !fromJup && reading?.est.beyond_data && !allBeyond && !fromPool(shownSize)}<p class="pl-note"><StateChip tone="warning">Bigger than any recent trade</StateChip><span>{beyondLine}</span></p>{/if}
          {#if !fromJup && reading && fromPool(shownSize)}<p class="pl-note"><StateChip tone="muted" icon="layers">From the pool's size</StateChip><span>{plan?.pool_words}</span></p>{/if}
          {#if !fromJup && plan?.partial && plan.partial_words}<p class="pl-note"><StateChip tone="warning">Busy pool</StateChip><span>{plan.partial_words}</span></p>{/if}
        {/snippet}
      </PlanCard>
    {/if}
  {/snippet}

  {#if phone.current}<section class="card card-pad">{@render controls('pl-hand')}</section>{/if}

  <Stage label="What each size of {sym || 'this token'} would cost in the largest single pool" {tabs} bind:tab={stageTab} {tools}
    hint={reading && !router.route.query.get('size') ? 'Drag the weight to try another size' : undefined}
    step={{ label: `Size ${sizeWords(shownSize)} SOL`, prev: () => nudge(-1), next: () => nudge(1) }}>
    {#snippet children()}
      {#if reading && plan?.bands && !allBeyond}
        <CostCurve bands={chart.bands} max={chart.max} pastLabel={chart.past} size={shownSize} split={reading.split} showSplit={useSplit} hand={phone.current}
          limits={lane} lanePrefix={laneWho[0]} laneOne={laneWho[1]}
          label="What each size of {sym} would cost in the largest single pool, as a share of the trade. {sizeWords(shownSize)} SOL would cost {pct(reading.est.cost_bps)} there."
          onsize={(v) => (live = v)} oncommit={commit} />
      {:else}
        <p class="pl-empty">{loading ? 'Working out the cost line.' : tooFew || allBeyond ? (plan?.words ?? 'Too few people traded this pool lately to estimate a cost.') : err ? (err.code === 'source' || err.status === 0 ? 'Tare could not reach GeckoTerminal just now.' : 'Tare has no estimate to draw yet.') : inFlight ? 'Working out the cost line.' : 'Pick a token to draw its cost line.'}</p>
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if reading && !allBeyond}The line is what each size would cost in the largest single pool alone; the shaded band is how far it may be off. {/if}<Credit />
    {/snippet}
  </Stage>

  <!-- With no estimate (no pool, too few trades, all sizes past the recent trades of the pool), the sentence above
       says so once. There is no empty table. -->
  {#if !allBeyond && !tooFew && !err}
  <Table title="In the largest single pool, by size" meta={mint ? `${sym}, ${side}` : undefined} label="What each size would cost in the largest single pool"
    rows={rows} rowKey={(r) => r.id} selected={rows.find((r) => r.at)?.id ?? null} attribution hideOnPhone={['range', 'data']}
    empty={loading || inFlight ? 'Working out each size.' : tooFew ? 'No sizes: the pool has too few trades to estimate a cost.' : 'No sizes to show yet.'}
    columns={[
      { key: 'size', label: 'Size', align: 'right', width: '96px' },
      { key: 'cost', label: 'Cost', align: 'right', width: '112px' },
      { key: 'pct', label: '% of trade', align: 'right', width: '104px' },
      { key: 'range', label: 'Likely range', align: 'right' },
      { key: 'data', label: 'How this size compares', width: '220px' },
    ]}
    onselect={(r, via) => { commit(r.size); if (phone.current && via === 'pointer') sheet = true; }}>
    {#snippet cell(c, r)}
      {#if c.key === 'size'}<span class="fig" class:is-at={r.at}>{sizeWords(r.size)} SOL</span>
      {:else if c.key === 'cost'}<span class="fig is-tare">{solFig(r.cost)}</span>
      {:else if c.key === 'pct'}<span class="fig">{r.bps > 0 ? pct(r.bps) : '0%'}</span>
      {:else if c.key === 'range'}<span class="fig muted">{range(r.low, r.high)}</span>
      {:else if c.key === 'data'}{#if fromPool(r.size)}<StateChip tone="muted" icon="layers">From the pool's size</StateChip>{:else if r.beyond}<StateChip tone="warning">Bigger than any recent trade</StateChip>{:else}<StateChip tone="ok">A usual size for this pool</StateChip>{/if}{/if}
    {/snippet}
    {#snippet foot()}Click a row to try that size.{/snippet}
  </Table>
  {/if}

  {#snippet aside()}
    <DetailPanel kind="This trade" bind:open={sheet}>
      <h2 class="slip-t">{verb} {sizeWords(shownSize)} SOL of <span class:mono={monoOf(mint)}>{sym || 'a token'}</span></h2>
      {#if !phone.current}<div class="blk">{@render controls('pl-desk')}</div>{/if}
      {#if allBeyond}
        <p class="note blk">{allBeyondLine}</p>
      {:else if head}
        <dl class="rows blk">
          <div class="rows-r"><dt>In one trade<HelpMark label="In one trade" kind="figure" /></dt><dd>{#if head.bps > 0}<span class="muted">{pct(head.bps)}</span>{/if}<span class="fig is-tare">{solFig(head.cost)}</span></dd></div>
          {#if head.split}<div class="rows-r"><dt>In {head.split.trades} trades of {sizeWords(head.split.size_sol_each)} SOL</dt><dd>{#if head.split.bps > 0}<span class="muted">{pct(head.split.bps)}</span>{/if}<span class="fig is-tare">{solFig(head.split.cost_sol)}</span></dd></div>{/if}
          {#if splitHelps && head.split}<div class="rows-r is-total"><dt>Splitting saves<HelpMark label="Splitting saves" kind="figure" /></dt><dd><span class="fig">{solFig(head.split.saves_sol)}</span></dd></div>{/if}
          {#if fromJup && reading}<div class="rows-r"><dt>In the largest single pool</dt><dd><span class="muted">{pct(reading.est.cost_bps)}</span><span class="fig">{solFig(reading.cost_sol)}</span></dd></div>{/if}
        </dl>
        <p class="note blk">{fromLine}</p>
        {#if splitHelps}<div class="blk"><Tip>{splitLine}</Tip></div>{:else if head.cost > 0}<p class="note blk">Splitting would not make this cheaper.</p>{/if}
      {:else if tooFew && plan && plan.trades_read > 0}
        <p class="note blk">{plan.words} Tare based this on {num(plan.trades)} of the pool's last {plural(plan.trades_read, 'trade')}.</p>
      {/if}
      {#if plan && !err}
        <Disclosure summary="About the largest single pool">
          <p class="note">{plan.note}</p>
          <dl class="rows">
            {#if reading && !allBeyond}<div class="rows-r"><dt>Likely range<HelpMark label="Likely range" kind="figure" /></dt><dd><span class="fig">{range(reading.est.low_bps, reading.est.high_bps)}</span></dd></div>{/if}
            <div class="rows-r"><dt>Recent trades this is based on<HelpMark label="Trades used" kind="figure" /></dt><dd><span class="fig">{num(plan.trades)} of {num(plan.trades_read)}</span></dd></div>
            <div class="rows-r"><dt>{side === 'buy' ? 'Buys' : 'Sells'} among them<HelpMark label="{side === 'buy' ? 'Buys' : 'Sells'} among them" kind="figure" /></dt><dd><span class="fig">{num(plan.side_trades)}</span></dd></div>
            {#if plan.pool}<div class="rows-r"><dt>Pool<HelpMark label="Pool" kind="figure" /></dt><dd><span class="mono" title={plan.pool}>{short(plan.pool)}</span></dd></div>{/if}
          </dl>
          {#if plan.partial_words}<p class="note">{plan.partial_words}</p>{/if}
        </Disclosure>
      {/if}
      {#if checks.length}
        <p class="lim-t">Inside {mine ? 'your' : 'the'} limits<HelpMark label="Inside your limits" kind="heading" /></p>
        <dl class="rows blk">
          {#each checks as c (c.key)}
            <div class="rows-r"><dt>{c.label}</dt><dd><span class="muted">{checkWords(c, mine)}</span>{#if c.over}<StateChip tone="warning">Over</StateChip>{:else if c.value != null}<StateChip tone="ok">Ok</StateChip>{/if}</dd></div>
          {/each}
        </dl>
        <p class="note blk">{useSplit ? 'Each of the smaller trades is weighed. ' : ''}Over a limit never stops an estimate. <a class="lnk" href="#/limits">{mine ? 'See your limits' : 'See these limits'}</a></p>
      {/if}
      {#if mint && !err}
        <!-- Do not show actions that are not available. Show one plain line, not the place block. -->
        <p class="note blk">Tare cannot place trades yet. To make this trade, use your own wallet or trading app with the size above.</p>
      {/if}
      <p class="note attr"><Credit /></p>
    </DetailPanel>
  {/snippet}
</Page>

<style>
  .slip-t { font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); margin: 0 0 14px; padding-bottom: 12px; border-bottom: 1px solid var(--border-subtle); }
  .blk { margin: 0 0 16px; }
  .pl-note { display: flex; align-items: center; gap: 10px; margin: 0; font-size: var(--text-small); color: var(--fg-muted); flex-wrap: wrap; }
  .pl-empty { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; margin: 0; color: var(--fg-muted); font-size: var(--text-small); }
  .is-at { font-weight: 600; color: var(--tare-ink); }
  .attr { margin: 12px 0 0; }
  .lim-t { display: flex; align-items: center; gap: 4px; margin: 16px 0 6px; font-weight: 600; font-size: var(--text-small); }
  .muted { color: var(--fg-muted); }
  .err { max-width: none; }
  .err p:last-of-type { margin-bottom: 12px; }
</style>
