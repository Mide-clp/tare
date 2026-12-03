<!--
  Plan a trade (#/planner?token=&size=&side=&split=1), HANDOFF section 5; prototype js/screens/planner.js; frames FR19,
  FR20. What a trade of a given size would cost before it is sent (nothing is ever sent).
  Reads POST /api/plan/estimate (planner/model.ts) for the token, side and size, and GET /api/wallets/{id}/summary
  (pnl_by_token: mint, symbol) for the tokens of the wallet in view; a pasted token address works too. `token` in the
  address is a symbol of the wallet's tokens or a token address.
  States: loading, ready (with the split, beyond the pool's recent trades, a busy pool read in part), too few trades,
  not in the recording (409), no SOL pool (404), too many plans (429, with when to try again), the source not
  answering, no token yet. Keys: [ and ] (or the slider's arrows) step the size, B buy or sell, X split, 1 to 7 tokens.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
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
  import PlanCard from './planner/PlanCard.svelte';
  import PlanControls from './planner/PlanControls.svelte';
  import CostCurve from './planner/CostCurve.svelte';
  import { anyKept, estimate, looksLikeMint, planError, read, sizeWords, solD, STEPS, unescape, type Plan, type PlanError, type Side, type TokenOption } from './planner/model';
  import { api, seg } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { addCommands } from '../lib/commands.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { dayMonth, num, plural, short } from '../lib/format';
  import { pct, pctRange } from './figures';

  const phone = new MediaQuery('(width < 1024px)', false);

  // ---- the wallet's tokens ------------------------------------------------------------------------------------------
  type PnlToken = { mint: string; symbol: string | null; bought_sol: number; sold_sol: number };
  let tokens = $state<TokenOption[]>([]);
  let tokensDone = $state(false);
  $effect(() => {
    const id = session.wallet?.id;
    if (!id) { if (session.loaded) tokensDone = true; return; }
    const ctl = new AbortController();
    api.get<{ pnl_by_token: PnlToken[] | null }>(`/api/wallets/${seg(id)}/summary`, { signal: ctl.signal })
      .then((s) => {
        tokens = (s.pnl_by_token ?? [])
          .map((t) => ({ mint: t.mint, label: t.symbol ? unescape(t.symbol) : short(t.mint), mono: !t.symbol, traded: (t.bought_sol ?? 0) + (t.sold_sol ?? 0) }))
          .sort((a, b) => b.traded - a.traded);
        tokensDone = true;
      })
      .catch((e) => { if ((e as Error).name !== 'AbortError') { tokens = []; tokensDone = true; } });
    return () => ctl.abort();
  });
  const labelOf = (m: string | null) => (m ? tokens.find((t) => t.mint === m)?.label ?? short(m) : '');
  const monoOf = (m: string | null) => !!m && (tokens.find((t) => t.mint === m)?.mono ?? true);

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

  // Resolve ?token= (a symbol of the wallet's tokens, or an address) once the tokens are in.
  $effect(() => {
    if (!tokensDone || mint) return;
    const w = wanted.trim();
    const bySym = w ? tokens.filter((t) => t.label.toLowerCase() === w.toLowerCase()) : [];
    const m = looksLikeMint(w) ? w : bySym.length === 1 ? bySym[0].mint : tokens.find((t) => t.traded > 0)?.mint ?? tokens[0]?.mint ?? null;
    if (m) untrack(() => pick(m));
  });

  // Another address for this page (the command bar, a link from another screen) starts over from it.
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
    const t = mint && tokens.filter((x) => x.label === labelOf(mint)).length === 1 && !monoOf(mint) ? labelOf(mint) : mint;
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

  /** Past the pool's recent trades the API words what the figure means; ask once for that size if they are missing. */
  function afterSize() {
    const r = plan ? read(plan, size) : null;
    if (r && r.est.beyond_data && !plan!.beyond_words && mint) {
      const kb = anyKept(mint, side, true);
      if (kb) { plan = kb; return; }
      void estimate(mint, side, size).then((p) => { if (p.mint === mint && p.side === side) plan = p; }).catch(() => {});
    }
  }

  function pick(m: string) {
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
  function toggleSplit() { if (!reading || reading.split.trades < 2) return; split = !split; sync(); }

  // ---- what the screen shows ----------------------------------------------------------------------------------------
  const shownSize = $derived(live ?? size);
  const reading = $derived(plan && plan.mint === mint && plan.side === side ? read(plan, shownSize) : null);
  const tooFew = $derived(!!plan && plan.mint === mint && plan.side === side && !plan.enough);
  const sym = $derived(labelOf(mint));
  const verb = $derived(side === 'buy' ? 'Buying' : 'Selling');
  const useSplit = $derived(split && !!reading && reading.split.trades > 1);
  const beyondWords = $derived(reading?.est.beyond_data ? plan?.beyond_words ?? null : null);
  const window24 = $derived(plan?.window_to ? dayMonth(plan.window_to) : null);

  let sheet = $state(false);
  let stageTab = $state('');
  $effect(() => { if (mint) stageTab = mint; });
  $effect(() => { const t = stageTab; if (t && t !== untrack(() => mint)) untrack(() => pick(t)); });
  const tabs = $derived.by(() => {
    const top = tokens.filter((t) => t.traded > 0).slice(0, 6);
    if (mint && !top.some((t) => t.mint === mint)) top.push({ mint, label: labelOf(mint), mono: monoOf(mint), traded: 0 });
    return top.map((t) => ({ key: t.mint, label: t.label }));
  });

  const tools = $derived<StageTool[]>([
    { key: 'side', label: side === 'buy' ? 'Buying now. Switch to selling' : 'Selling now. Switch to buying', icon: 'git-compare', keys: 'B', onclick: flip },
    { key: 'split', label: useSplit ? 'Back to one trade' : 'Split the trade in 3', icon: 'list-ordered', keys: 'X', pressed: useSplit, disabled: !reading || reading.split.trades < 2, onclick: toggleSplit },
  ]);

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
  // addCommands reads the command list it changes, so it runs untracked (else the effect would run on its own write).
  $effect(() => {
    const items = tokens.filter((t) => t.traded > 0).map((t) => ({
      value: `plan:${t.mint}`, label: `Plan a trade of ${t.label}`, trail: ['Plan a trade', t.label], keywords: [t.label, t.mint],
      run: () => router.go(`#/planner?token=${encodeURIComponent(t.mint)}`),
    }));
    return untrack(() => addCommands('Plan a trade', items));
  });

  const d = (v: number) => solD(v);

  // After too many plans, Try again waits for the time the API gave.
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
  <PlanControls {tokens} {mint} {size} {side} {idp} ontoken={pick} onsize={commit} onside={setSide} />
{/snippet}

{#snippet problem()}
  {#if err}
    <div class="err" role="alert">
      <p class="err-t"><Icon name="circle-alert" size={16} />{err.code === 'rate_limited' ? 'Too many plans for now' : err.code === 'replay' ? 'Not in the recorded data' : err.code === 'no_pool' ? 'No SOL pool for this token' : 'No estimate yet'}</p>
      <p>{err.words}</p>
      {#if err.code === 'replay' || err.code === 'no_pool'}
        {@const other = tokens.find((t) => t.traded > 0 && t.mint !== mint)}
        {#if other}<Button variant="neutral" onclick={() => pick(other.mint)}>Plan {other.label} instead</Button>{/if}
      {:else if err.code !== 'bad_mint'}
        <Button variant="neutral" glyph="rotate-cw" unavailable={waiting ? 'Wait until the time above, then try again.' : undefined} onclick={() => load(true)}>Try again</Button>
      {/if}
    </div>
  {/if}
{/snippet}

<Page>
  {#snippet lede()}
    <Lede kicker={[mint ? `${sym} with SOL` : 'Plan a trade', plan?.data_label && window24 ? `Recorded pool trades to ${window24}` : session.replay ? session.status?.data_label : 'Pool trades, last 24 hours']}
      meta={reading ? 'An estimate only. Nothing is sent.' : undefined}>
      {#if !mint && tokensDone}Pick a token to see what a trade of it would cost.
      {:else if err}There is no estimate for <span class:mono={monoOf(mint)}>{sym}</span> yet.
      {:else if tooFew && plan}The <span class:mono={monoOf(mint)}>{sym}</span> pool had only <Fig>{num(plan.trades)}</Fig> usable trades, too few to say what a trade would cost.
      {:else if reading}
        {verb} <Fig>{sizeWords(shownSize)} SOL</Fig> of <span class:mono={monoOf(mint)}>{sym}</span> now would cost about <Fig>{num(reading.cost_sol, d(reading.cost_sol))} SOL</Fig>.
        Split it in <Fig>{reading.split.trades}</Fig> and it costs about <Fig>{num(reading.split.cost_sol, d(reading.split.cost_sol))} SOL</Fig>.
      {:else}Working out what <Fig>{sizeWords(size)} SOL</Fig> of {sym || 'this token'} would cost.{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if err}
      {@render problem()}
    {:else}
      {@const one = reading?.cost_sol ?? null}
      {@const three = reading?.split.cost_sol ?? null}
      <PlanCard value={tooFew ? null : useSplit ? three : one} none={tooFew ? 'No estimate' : undefined} d={d(useSplit ? three ?? 0 : one ?? 0)}
        subject={`${mint}|${side}|${shownSize}|${useSplit}`}
        sub={tooFew && plan ? [plan.words ?? '', plural(plan.trades, 'trade')] : reading
          ? [`${pct(useSplit ? reading.split.cost_bps : reading.est.cost_bps)} of the trade`, `likely ${pct(reading.est.low_bps)} to ${pct(reading.est.high_bps)}`,
            useSplit ? `in ${reading.split.trades} trades of ${sizeWords(reading.split.size_sol_each)} SOL` : 'in one trade']
          : []}
        ways={reading ? [
          { label: 'In one trade', value: reading.cost_sol, on: !useSplit },
          { label: `In ${reading.split.trades} trades of ${sizeWords(reading.split.size_sol_each)} SOL`, value: reading.split.cost_sol, on: useSplit },
        ] : tooFew ? [] : [{ label: 'In one trade', value: null, on: true }, { label: 'In 3 smaller trades', value: null, on: false }]}
        saves={reading ? { label: 'Splitting saves', value: Math.max(0, reading.split.saves_sol) } : null}>
        {#snippet action()}
          {#if reading && reading.split.trades > 1}
            <Button variant={useSplit || reading.split.saves_sol <= 0 ? 'neutral' : 'primary'} glyph={useSplit ? undefined : 'columns-2'} onclick={toggleSplit} aria-keyshortcuts="x">
              {useSplit ? 'Back to one trade' : `Split into ${reading.split.trades} trades`}
            </Button>
          {/if}
        {/snippet}
        {#snippet notes()}
          {#if beyondWords}<p class="pl-note"><StateChip tone="warning">Beyond recent trades</StateChip><span>{beyondWords}</span></p>
          {:else if reading?.est.beyond_data}<p class="pl-note"><StateChip tone="warning">Beyond recent trades</StateChip></p>{/if}
          {#if plan?.partial && plan.partial_words}<p class="pl-note"><StateChip tone="warning">Busy pool</StateChip><span>{plan.partial_words}</span></p>{/if}
        {/snippet}
      </PlanCard>
    {/if}
  {/snippet}

  {#if phone.current}<section class="card card-pad">{@render controls('pl-hand')}</section>{/if}

  <Stage label="What each size of {sym || 'this token'} would cost" {tabs} bind:tab={stageTab} {tools}
    hint={reading && !router.route.query.get('size') ? 'Drag the weight to try another size' : undefined}
    step={{ label: `${sizeWords(shownSize)} SOL`, prev: () => nudge(-1), next: () => nudge(1) }}>
    {#snippet children()}
      {#if reading && plan?.bands}
        <CostCurve bands={plan.bands} size={shownSize} split={reading.split} showSplit={useSplit} hand={phone.current}
          label="What each size of {sym} would cost, as a share of the trade. {sizeWords(shownSize)} SOL would cost {pct(reading.est.cost_bps)}."
          onsize={(v) => (live = v)} oncommit={commit} />
      {:else}
        <p class="pl-empty">{loading ? 'Working out the cost line.' : tooFew ? 'No cost line: too few trades in the pool.' : err ? 'No cost line without an estimate.' : !mint ? 'Pick a token to draw its cost line.' : 'Working out the cost line.'}</p>
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if reading}The line is what each size would cost; the shaded band is how far it may be off. {/if}<CoinGeckoAttribution variant="compact" />
    {/snippet}
  </Stage>

  <Table title="What each size would cost" meta={mint ? `${sym}, ${side}` : undefined} label="What each size would cost"
    rows={rows} rowKey={(r) => r.id} selected={rows.find((r) => r.at)?.id ?? null} attribution hideOnPhone={['range', 'data']}
    empty={loading ? 'Working out each size.' : tooFew ? 'No sizes: the pool has too few trades to estimate a cost.' : 'No sizes to show yet.'}
    columns={[
      { key: 'size', label: 'Size', align: 'right', width: '96px' },
      { key: 'cost', label: 'Cost', align: 'right', width: '112px' },
      { key: 'pct', label: 'Of the trade', align: 'right', width: '104px' },
      { key: 'range', label: 'Likely range', align: 'right' },
      { key: 'data', label: 'From recent trades', width: '180px' },
    ]}
    onselect={(r, via) => { commit(r.size); if (phone.current && via === 'pointer') sheet = true; }}>
    {#snippet cell(c, r)}
      {#if c.key === 'size'}<span class="fig" class:is-at={r.at}>{sizeWords(r.size)} SOL</span>
      {:else if c.key === 'cost'}<span class="fig is-tare">{num(r.cost, d(r.cost))} SOL</span>
      {:else if c.key === 'pct'}<span class="fig">{pct(r.bps)}</span>
      {:else if c.key === 'range'}<span class="fig muted">{pct(r.low)} to {pct(r.high)}</span>
      {:else if c.key === 'data'}{#if r.beyond}<StateChip tone="warning">Larger than any</StateChip>{:else}<StateChip tone="ok">Within them</StateChip>{/if}{/if}
    {/snippet}
    {#snippet foot()}Click a row to try that size.{/snippet}
  </Table>

  {#snippet aside()}
    <DetailPanel kind="This trade" bind:open={sheet}>
      <h2 class="slip-t">{side === 'buy' ? 'Buy' : 'Sell'} <span class:mono={monoOf(mint)}>{sym || 'a token'}</span> with {sizeWords(shownSize)} SOL</h2>
      {#if !phone.current}<div class="blk">{@render controls('pl-desk')}</div>{/if}
      {#if reading}
        <dl class="rows blk">
          <div class="rows-r"><dt>In one trade<HelpMark label="In one trade" kind="figure" /></dt><dd><span class="muted">{pct(reading.est.cost_bps)}</span><span class="fig is-tare">{num(reading.cost_sol, d(reading.cost_sol))} SOL</span></dd></div>
          <div class="rows-r"><dt>In {reading.split.trades} trades of {sizeWords(reading.split.size_sol_each)} SOL</dt><dd><span class="muted">{pct(reading.split.cost_bps)}</span><span class="fig is-tare">{num(reading.split.cost_sol, d(reading.split.cost_sol))} SOL</span></dd></div>
          <div class="rows-r is-total"><dt>Splitting saves<HelpMark label="Splitting saves" kind="figure" /></dt><dd><span class="fig">{num(Math.max(0, reading.split.saves_sol), d(Math.max(0, reading.split.saves_sol)))} SOL</span></dd></div>
        </dl>
        {#if reading.split.saves_sol > 0}<div class="blk"><Tip>{reading.split.note}</Tip></div>{/if}
      {:else if tooFew && plan}
        <p class="note blk">{plan.words} {plural(plan.trades, 'trade')} could be used, from {plural(plan.trades_read, 'trade')} read in the pool.</p>
      {/if}
      {#if plan && !err}
        <Disclosure summary="How sure is this?">
          <p class="note">{plan.note}</p>
          <dl class="rows">
            {#if reading}<div class="rows-r"><dt>Likely range<HelpMark label="Likely range" kind="figure" /></dt><dd><span class="fig">{pct(reading.est.low_bps)} to {pct(reading.est.high_bps)}</span></dd></div>{/if}
            <div class="rows-r"><dt>Trades used<HelpMark label="Trades used" kind="figure" /></dt><dd><span class="fig">{num(plan.trades)} of {num(plan.trades_read)}</span></dd></div>
            <div class="rows-r"><dt>{side === 'buy' ? 'Buys' : 'Sells'} among them<HelpMark label="{side === 'buy' ? 'Buys' : 'Sells'} among them" kind="figure" /></dt><dd><span class="fig">{num(plan.side_trades)}</span></dd></div>
            {#if plan.pool}<div class="rows-r"><dt>Pool<HelpMark label="Pool" kind="figure" /></dt><dd><span class="mono" title={plan.pool}>{short(plan.pool)}</span></dd></div>{/if}
          </dl>
          {#if plan.recorded_words}<p class="note">{plan.recorded_words}</p>{/if}
          {#if plan.partial_words}<p class="note">{plan.partial_words}</p>{/if}
        </Disclosure>
      {/if}
      <p class="note attr"><CoinGeckoAttribution variant="compact" /></p>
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
  .err { max-width: none; }
  .err p:last-of-type { margin-bottom: 12px; }
</style>
