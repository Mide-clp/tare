<!--
  Your limits (#/limits?limit=<key>). Four limits a person sets
  for a wallet: Largest trade, Share of a pool, Daily loss and Price impact limit. The lede counts the trades over the
  report's dates that went over them; the card has one row per limit (what it guards, how far the wallet's own trades
  reached, with the dates, and minus and plus); changes wait for Save changes, Undo walks them back. The detail panel
  shows every limit, or the picked one with its trades over it and its earlier versions; the table lists every trade
  that went over a limit, with the limit, the trade's figure, the limit and the trading cost.
  Plan a trade weighs each size against the same limits. Limits never stop anything.
  A wallet the reader did not add shows its limits without the controls. The page asks CoinGecko for nothing.
  Reads GET /api/wallets/{id}/limits (from, to as the period switch); writes PUT /api/wallets/{id}/limits.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import LimitRow from './limits/LimitRow.svelte';
  import { ApiError } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { toast } from '../lib/toast.svelte';
  import { fromTo, dateLong, dayMonth, num, plural, sol, walletName } from '../lib/format';
  import { clock, periodQuery, screenKey, symOf } from './wallet/data';
  import {
    capWords, FIELD, getLimits, KEYS, NAME, nudge, putLimits, SAYS, UNIT, valWords,
    type Break, type Key, type LimitSet, type Limits,
  } from './limits/data';

  // ---- data ------------------------------------------------------------------------------------------------------
  const wallet = $derived(session.wallet);
  let data = $state<Limits | null>(null);
  let err = $state<string | null>(null);
  let reload = $state(0);
  const q = $derived(periodQuery(wallet, shell.period));
  let shownFor = '';
  $effect(() => {
    const w = session.wallet, qq = q, key = `${w?.id}:${shell.period}`;
    void reload;
    if (key !== shownFor) { data = null; shownFor = key; }
    err = null;
    if (!w) return;
    const ac = new AbortController();
    getLimits(w.id, qq, ac.signal).then((x) => { data = x; untrack(() => { reset(x); openBusiest(x); }); })
      .catch((e) => { if ((e as Error).name !== 'AbortError') err = 'Tare could not load them just now.'; });
    return () => ac.abort();
  });
  const view = $derived<'none' | 'loading' | 'error' | 'ready'>(session.loaded && !wallet ? 'none' : err ? 'error' : !data ? 'loading' : 'ready');
  // "you" on a wallet the reader added; "this wallet" on a share link
  const you = $derived(!!wallet?.yours && !session.shared);
  const your = $derived(you ? 'your' : 'its');
  const dates = $derived(data ? `from ${fromTo(data.range.from, data.range.to)}` : '');
  const canEdit = $derived(!!data?.can_edit);

  // ---- the draft: changes wait for Save; Undo walks them back -------------------------------------------------------
  const blank: LimitSet = { max_trade_sol: 0, max_pool_pct: 0, daily_loss_sol: 0, max_impact_pct: 0 };
  let saved = $state<LimitSet>({ ...blank });
  let draft = $state<LimitSet>({ ...blank });
  let undo = $state<[Key, number][]>([]);
  let dragFrom: number | null = null;
  function reset(x: Limits) {
    const s: LimitSet = { max_trade_sol: x.limits.max_trade_sol, max_pool_pct: x.limits.max_pool_pct, daily_loss_sol: x.limits.daily_loss_sol, max_impact_pct: x.limits.max_impact_pct };
    saved = { ...s }; draft = { ...s }; undo = [];
  }
  const changed = $derived(KEYS.some((k) => Math.abs(draft[FIELD[k]] - saved[FIELD[k]]) > 1e-9));
  // A changed limit is weighed again by the server a moment after it stops moving: the bars, the panel and the table
  // always read that one answer, so "Over" and "Trades over it" can never disagree.
  const draftKey = $derived(JSON.stringify(draft));
  $effect(() => {
    const w = session.wallet, qq = q, dk = draftKey;
    const was = untrack(() => data?.weighed);
    if (!w || !was) return;
    const set: LimitSet = JSON.parse(dk);
    if (KEYS.every((k) => Math.abs(set[FIELD[k]] - was[FIELD[k]]) < 1e-9)) return;
    const ac = new AbortController();
    const t = setTimeout(() => {
      getLimits(w.id, qq, ac.signal, set).then((x) => { data = x; })
        .catch((e) => { if ((e as Error).name !== 'AbortError') err = 'Tare could not weigh them just now.'; });
    }, 250);
    return () => { clearTimeout(t); ac.abort(); };
  });
  function set(k: Key, v: number, commit: boolean) {
    if (!canEdit) return;
    const f = FIELD[k];
    if (dragFrom == null) dragFrom = draft[f];
    draft[f] = v;
    if (commit) {
      if (Math.abs(dragFrom - v) > 1e-9) undo = [...undo, [k, dragFrom]];
      dragFrom = null;
    }
  }
  function doUndo() {
    const last = undo[undo.length - 1];
    if (!last) return;
    draft[FIELD[last[0]]] = last[1];
    undo = undo.slice(0, -1);
  }
  let busy = $state(false);
  let saveErr = $state<string | null>(null);
  async function save() {
    if (!wallet || !canEdit || busy || (!changed && data?.saved)) return;
    busy = true; saveErr = null;
    try {
      const x = await putLimits(wallet.id, { ...draft }, q);
      data = x; reset(x);
      toast('Saved. Plan a trade now checks every size against these.');
    } catch (e) {
      saveErr = e instanceof ApiError ? e.message : 'Tare could not save them just now. Nothing was changed. Try again.';
    } finally { busy = false; }
  }

  // ---- the readings against the draft ------------------------------------------------------------------------------
  const readingOf = (k: Key) => data?.readings.find((r) => r.key === k) ?? null;
  /** the limits the trades were weighed against: the ones on the page, saved or not */
  const weighed = $derived<LimitSet>(data?.weighed ?? draft);
  const overOf = (k: Key) => { const r = readingOf(k); return r?.value != null && r.value > weighed[FIELD[k]] * (1 + 1e-9); };
  /** the trades over a limit, as the server weighed them */
  const breaks = $derived(data?.breaks ?? []);
  const overTrades = $derived(new Set(breaks.map((b) => b.signature)).size);

  // ---- the picked limit: ?limit=<key> ------------------------------------------------------------------------------
  let sel = $state<Key | null>((KEYS as string[]).includes(router.route.query.get('limit') ?? '') ? (router.route.query.get('limit') as Key) : null);
  let sheet = $state(false);
  $effect(() => { const qq = { limit: sel }; untrack(() => router.setQuery(qq)); });
  function pick(k: Key | null, via: 'pointer' | 'key' = 'pointer') { sel = k; shown = PAGE; if (k && via === 'pointer' && phone()) sheet = true; }
  const phone = () => typeof window !== 'undefined' && window.matchMedia('(width < 1024px)').matches;
  /** On load with no limit asked for, the panel opens on the limit with the most trades over it (none over: none). */
  function openBusiest(x: Limits) {
    if (sel) return;
    let best: Key | null = null, most = 0;
    for (const k of KEYS) { const n = x.breaks.filter((b) => b.key === k).length; if (n > most) { most = n; best = k; } }
    if (best) sel = best;
  }
  function step(d: number) {
    const i = sel ? KEYS.indexOf(sel) : d > 0 ? -1 : KEYS.length;
    pick(KEYS[Math.max(0, Math.min(KEYS.length - 1, i + d))], 'key');
  }
  function nudgeSel(d: number) {
    if (!sel || !canEdit) return;
    set(sel, nudge(sel, draft[FIELD[sel]], d), true);
  }

  // ---- the lede ----------------------------------------------------------------------------------------------------
  const whose = $derived(changed ? 'these limits, not saved yet' : data && !data.saved ? 'Tare’s starting limits, not saved yet' : you ? 'your limits' : 'its limits');
  const kicker = $derived([
    wallet ? walletName(wallet) : null,
    !data ? null : data.saved && data.limits.created_at ? `Saved ${dateLong(data.limits.created_at)}` : 'Not saved yet',
    data ? `${fromTo(data.range.from, data.range.to)}` : null,
  ]);

  // ---- the table ---------------------------------------------------------------------------------------------------
  type Row = Break & { id: string };
  const PAGE = 50;
  let shown = $state(PAGE);
  const listed = $derived<Row[]>(breaks.filter((b) => !sel || b.key === sel).map((b) => ({ ...b, id: `${b.signature}|${b.key}` })));
  const tableRows = $derived(listed.slice(0, shown));
  const COLS = [
    { key: 'when', label: 'When', width: '128px' },
    { key: 'token', label: 'Token', width: '96px', phoneWidth: '76px' },
    { key: 'limit', label: 'Limit' },
    { key: 'value', label: 'The trade', align: 'right' as const, figure: true, width: '112px' },
    { key: 'cap', label: 'Set at', align: 'right' as const, figure: true, width: '88px' },
    { key: 'cost', label: 'Trading cost', align: 'right' as const, figure: true, width: '112px', phoneWidth: '88px' },
  ];
  const tradeWords = (b: Break) => (b.key === 'daily_loss' ? `${valWords(b.value, 'SOL')} lost` : valWords(b.value, b.unit));

  // ---- keys --------------------------------------------------------------------------------------------------------
  $effect(() => addKeys('Your limits', [
    { label: 'Next or previous limit', keys: ['j', 'k'] },
    ...(canEdit ? [{ label: 'Lower or raise it', keys: ['[', ']'] }, { label: 'Undo', keys: ['u'] }, { label: 'Save changes', keys: ['s'] }] : []),
    { label: 'Clear the pick', keys: ['esc'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    const t = e.target as HTMLElement | null;
    if (t?.getAttribute('role') === 'slider') return;
    const k = e.key;
    if (k === 'j' || k === 'ArrowDown') { step(1); e.preventDefault(); }
    else if (k === 'k' || k === 'ArrowUp') { step(-1); e.preventDefault(); }
    else if (k === '[') { nudgeSel(-1); e.preventDefault(); }
    else if (k === ']') { nudgeSel(1); e.preventDefault(); }
    else if (k === 'u' || k === 'U') doUndo();
    else if ((k === 's' || k === 'S') && changed) void save();
    else if (k === 'Escape') { sel = null; sheet = false; }
  }
</script>

<svelte:window onkeydown={onkey} />

{#snippet versionLine(v: LimitSet)}
  {capWords(v.max_trade_sol, 'SOL')} largest trade, {capWords(v.max_pool_pct, '%')} of a pool, {capWords(v.daily_loss_sol, 'SOL')} a day, {capWords(v.max_impact_pct, '%')} price impact
{/snippet}

{#snippet panel()}
  <DetailPanel kind={sel ? 'One limit' : 'All four limits'} bind:open={sheet} onclose={() => (sheet = false)}>
    {#if view === 'loading'}
      <p class="note">Weighing {your} trades against {your} limits.</p>
    {:else if view !== 'ready' || !data}
      <p class="note">{view === 'error' ? 'Nothing is shown rather than a guess.' : 'Pick a wallet to see its limits.'}</p>
    {:else if sel}
      {@const r = readingOf(sel)}
      {@const f = FIELD[sel]}
      {@const mine = breaks.filter((b) => b.key === sel)}
      <h3 class="pt">{NAME[sel]}</h3>
      <p class="note">{SAYS[sel]}</p>
      <dl class="rows">
        <div class="rows-r"><dt>{you ? 'Your limit' : 'The limit'}</dt><dd>{capWords(draft[f], UNIT[sel])}</dd></div>
        {#if Math.abs(draft[f] - saved[f]) > 1e-9}<div class="rows-r"><dt>Saved</dt><dd class="muted">{capWords(saved[f], UNIT[sel])}</dd></div>{/if}
        {#if r}
          <div class="rows-r"><dt>Most reached, {dates}</dt><dd class="nowrap">{sel === 'daily_loss' ? (r.value && r.value > 0 ? `${valWords(r.value, 'SOL')} lost` : 'none lost') : valWords(r.value, UNIT[sel])}{#if overOf(sel)}{' '}<StateChip tone="warning">Over</StateChip>{/if}</dd></div>
          {#if r.signature && r.symbol != null}<div class="rows-r"><dt>{sel === 'daily_loss' && r.day ? `On ${dayMonth(r.day + 'T00:00:00Z')}, last sell` : 'The trade'}</dt><dd>{symOf({ symbol: r.symbol, mint: r.mint })}, {clock(r.at!)}</dd></div>{/if}
        {/if}
      </dl>
      <p class="sub">Trades over it, {dates}: {num(mine.length)}{#if !data.saved && !changed}, with Tare’s starting limits, not saved yet{/if}</p>
      {#if mine.length}
        <ul class="brk">
          {#each mine.slice(0, 8) as b (b.signature)}
            <li><span>{clock(b.at)} {symOf(b)}</span><span class="fig">{tradeWords(b)}</span><a class="lnk" href="#/costs?swap={encodeURIComponent(b.signature)}">See this trade</a></li>
          {/each}
        </ul>
        {#if mine.length > 8}<p class="note">The table lists all {num(mine.length)}.</p>{/if}
      {:else}<p class="note">None {dates}.</p>{/if}
      {#if data.history.length > 1}
        <Disclosure summary="Earlier versions">
          <ol class="vers">{#each data.history as v (v.version)}<li><span class="v">{capWords(v[f], UNIT[sel])}</span><span class="note">{v.replaced_at ? `From ${dateLong(v.created_at)} to ${dateLong(v.replaced_at)}` : `In force since ${dateLong(v.created_at)}`}</span></li>{/each}</ol>
        </Disclosure>
      {/if}
    {:else}
      <h3 class="pt">{changed ? `${you ? 'Your limits' : 'These limits'}, not saved` : you ? 'Your limits' : 'Its limits'}</h3>
      <p class="note">{data.saved && data.limits.created_at ? `Saved ${dateLong(data.limits.created_at)}.` : 'Tare’s starting limits, not saved yet. The trades are weighed against them already; saving keeps them and turns on the warnings in Plan a trade.'} Pick a limit to see the trades that went over it.</p>
      <dl class="rows">
        {#each KEYS as k (k)}
          {@const r = readingOf(k)}
          <div class="rows-r"><dt>{NAME[k]}</dt><dd>{capWords(draft[FIELD[k]], UNIT[k])} {#if overOf(k)}<StateChip tone="warning">Over</StateChip>{:else if r?.value != null}<StateChip tone="ok">Ok</StateChip>{/if}</dd></div>
        {/each}
      </dl>
      {#if data.history.length}
        <Disclosure summary="Earlier versions">
          <ol class="vers">
            {#each data.history as v (v.version)}
              <li><span class="v">{@render versionLine(v)}</span><span class="note">{v.replaced_at ? `From ${dateLong(v.created_at)} to ${dateLong(v.replaced_at)}` : `In force since ${dateLong(v.created_at)}`}</span></li>
            {/each}
          </ol>
        </Disclosure>
      {/if}
      <Disclosure summary="Where they are used">
        <p class="note">Plan a trade weighs every size against them and says when one is over. They never stop {you ? 'you' : 'anyone'} trading, and never stop an estimate.</p>
      </Disclosure>
    {/if}
  </DetailPanel>
{/snippet}

<Page aside={view === 'ready' || view === 'loading' ? panel : undefined}>
  {#snippet lede()}
    <Lede {kicker} meta={view === 'ready' ? 'A limit only warns. It never stops a trade or an estimate.' : undefined}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to set its limits.
      {:else if view === 'loading'}Weighing {your} trades against {your} limits.
      {:else if view === 'error'}Tare could not load {your} limits just now.
      {:else if data && !data.trades}No trades {dates}, so none went over {whose}.
      {:else if data && !overTrades}None of {you ? 'your' : 'this wallet’s'} <Fig>{num(data.trades)}</Fig> trades {dates} went over {whose}.
      {:else if data}<Fig>{num(overTrades)}</Fig> of {you ? 'your' : 'this wallet’s'} {plural(data.trades, 'trade')} {dates} went over {whose}.
      {/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'error'}
      <div class="err" role="alert"><p class="err-t"><Icon name="circle-alert" size={16} />{you ? 'Your' : 'Its'} limits could not be loaded</p><p>Tare could not load them just now. Nothing was changed. Plan a trade checks no size against them until they load.</p><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div>
    {:else if view === 'none'}
      <div class="card card-pad"><Button variant="primary" href="#/review">Check a wallet</Button></div>
    {/if}
  {/snippet}

  {#if view === 'ready' || view === 'loading'}
    <section class="card lm-card" aria-label={you ? 'Your limits' : 'Its limits'}>
      {#if view === 'loading' || !data}
        <p class="wait">Weighing {your} trades against {your} limits.<span class="ring" role="img" aria-label="Still weighing"></span></p>
      {:else}
        <div role="list">
          {#each KEYS as k (k)}
            <LimitRow {k} reading={readingOf(k)} draft={draft[FIELD[k]]} saved={saved[FIELD[k]]} weighed={weighed[FIELD[k]]} editable={canEdit} selected={sel === k}
              {dates} {you} trades={data.trades} onpick={(o) => pick(k, o ? 'pointer' : 'key')} onset={(v, c) => set(k, v, c)} />
          {/each}
        </div>
        <div class="lm-foot" class:is-changed={changed}>
          {#if changed}
            <StateChip tone="warning">Not saved</StateChip>
            <span class="lm-foot-t">The trades are weighed against these already. Saving keeps them.</span>
            <Button variant="neutral" disabled={!undo.length} onclick={doUndo} aria-keyshortcuts="u">Undo</Button>
            <Button variant="primary" pending={busy} pendingLabel="Saving" onclick={save} aria-keyshortcuts="s">Save changes</Button>
          {:else if canEdit && !data.saved}
            <span class="lm-foot-t">These are Tare’s starting limits, not saved yet. Saving keeps them and turns on the warnings in Plan a trade.</span>
            <Button variant="primary" pending={busy} pendingLabel="Saving" onclick={save}>Save these limits</Button>
          {:else if canEdit}
            <span class="lm-foot-t">Plan a trade weighs every size against these.</span>
            <Button variant="primary" glyph="arrow-right" href="#/planner">Plan a trade</Button>
          {:else}
            <span class="lm-foot-t">{data.edit_words}</span>
          {/if}
          {#if saveErr}<p class="field-msg is-danger" role="alert">{saveErr}</p>{/if}
        </div>
      {/if}
    </section>

    <Table attribution solana="Trades from Solana" title="Trades over a limit" meta={sel ? `${NAME[sel]} only, ${dates}` : dates || undefined} label="Trades over a limit" columns={COLS}
      rows={view === 'ready' ? tableRows : []} rowKey={(r) => r.id} selected={null} hideOnPhone={['when', 'cap']}
      empty={view === 'loading' ? 'Weighing each trade.' : sel ? `No trade ${dates} went over the ${NAME[sel].toLowerCase()} limit.` : `No trade ${dates} went over a limit.`}
      onselect={(r, via) => pick(r.key, via === 'key' ? 'key' : 'pointer')}
      onopen={(r) => router.go(`#/costs?swap=${encodeURIComponent(r.signature)}`)}>
      {#snippet cell(c, r)}
        {#if c.key === 'when'}<span class="muted">{clock(r.at)}</span>
        {:else if c.key === 'token'}<b class="tok">{symOf(r)}</b>
        {:else if c.key === 'limit'}{NAME[r.key]}{#if r.day}<span class="muted">, {dayMonth(r.day + 'T00:00:00Z')}</span>{/if}
        {:else if c.key === 'value'}<span class="is-over">{tradeWords(r)}</span>
        {:else if c.key === 'cap'}{capWords(weighed[FIELD[r.key]], r.unit)}
        {:else if c.key === 'cost'}{#if r.cost_sol != null}<span class="is-tare">{sol(r.cost_sol)}</span>{:else}<span class="muted">Not checked</span>{/if}{/if}
      {/snippet}
      {#snippet foot()}
        {#if listed.length > tableRows.length}<Button variant="neutral" onclick={() => (shown = tableRows.length + PAGE)}>Show {Math.min(PAGE, listed.length - tableRows.length)} more</Button> <span class="muted">{num(tableRows.length)} of {num(listed.length)} shown.</span>{/if}
        Click a row to see its limit. Each trade is weighed against the limits shown above. A daily loss row is the sell that took the day past the limit.
      {/snippet}
    </Table>
  {/if}
</Page>

<style>
  .lm-card { padding: 0; overflow: hidden; }
  .lm-foot { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; padding: 14px 20px; border-top: 1px solid var(--border-subtle); background: var(--bg-sunk); }
  .lm-foot-t { flex: 1; min-width: 200px; font-size: var(--text-small); color: var(--fg-muted); }
  .lm-foot .field-msg { flex-basis: 100%; margin: 0; }
  .wait { display: flex; align-items: center; justify-content: center; gap: 10px; margin: 0; padding: 48px 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .pt { margin: 0 0 4px; font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); }
  .note { margin: 0 0 12px; font-size: var(--text-small); color: var(--fg-muted); }
  .sub { margin: 16px 0 6px; font-weight: 600; font-size: var(--text-small); }
  .brk { list-style: none; margin: 0 0 12px; padding: 0; display: flex; flex-direction: column; gap: 6px; font-size: var(--text-small); }
  .brk li { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: 10px; align-items: baseline; }
  .brk .fig { font-variant-numeric: tabular-nums; }
  .vers { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; font-size: var(--text-small); }
  .vers li { display: flex; flex-direction: column; gap: 2px; padding-bottom: 8px; border-bottom: 1px solid var(--border-subtle); }
  .vers .v { font-weight: 600; }
  .vers .note { margin: 0; }
  .muted { color: var(--fg-muted); }
  .tok { font-weight: 500; }
  .is-over { color: var(--danger); font-weight: 500; }
  .nowrap { white-space: nowrap; }
  .is-tare { color: var(--tare-ink, inherit); }
  .err { max-width: none; }
  @media (width < 1024px) {
    .lm-foot { padding: 12px 16px; }
    .lm-foot :global(.btn-wrap), .lm-foot :global(.btn) { width: 100%; }
  }
</style>
