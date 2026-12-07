<!--
  Your exits (#/exits, Plan your exits). One sentence over every token with a
  plan (how many planned sales went to plan, how many came early or never happened), the hero (that count, a bar of
  the four outcomes, the edit button), the chart (the plan's targets as lines and the wallet's sells as dots, one tab
  per token), the table of targets (planned price, price got, cost, how late) and the sells off the plan, and the
  detail panel (the plan, or the picked target, and every earlier version of the plan).
  A plan is up to 8 targets: a price as a multiple of the average buy price, and how much to sell. Tare never sells.
  Every price is the wallet's own (its trades' SOL over tokens): the page asks CoinGecko for nothing.
  A wallet the reader did not add shows its plans without the edit button.
  Reads GET /api/wallets/{id}/exits and GET /api/wallets/{id}/exits/{mint}; writes PUT /api/wallets/{id}/exits/{mint}.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import HelpMark from '../lib/components/HelpMark.svelte';
  import Stage, { type StageTool } from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import Ladder from './exits/Ladder.svelte';
  import PlanEditor from './exits/PlanEditor.svelte';
  import { ApiError } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { dateLong, num, pct, plural, walletName } from '../lib/format';
  import { shell } from '../lib/shell/shell.svelte';
  import { clock, periodQuery, screenKey, symOf } from './wallet/data';
  import {
    getExit, getExits, ICON, lateWords, priceSol, sellWords, share, times, TONE, WORD,
    type ExitList, type ExitOne, type ExitToken, type Plan, type Status, type StepResult,
  } from './exits/data';

  // ---- the wallet's tokens and their plans -----------------------------------------------------------------------
  const wallet = $derived(session.wallet);
  let list = $state<ExitList | null>(null);
  let err = $state<string | null>(null);
  let reload = $state(0);
  $effect(() => {
    const w = session.wallet;
    void reload;
    list = null; err = null;
    if (!w) return;
    const ac = new AbortController();
    getExits(w.id, periodQuery(w, shell.period), ac.signal).then((x) => (list = x))
      .catch((e) => { if ((e as Error).name !== 'AbortError') err = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.'; });
    return () => ac.abort();
  });
  const view = $derived<'loading' | 'error' | 'empty' | 'ready'>(err ? 'error' : !list ? 'loading' : !list.tokens.length ? 'empty' : 'ready');
  // "you" on a wallet the reader added; "this wallet" on a share link
  const you = $derived(!!wallet?.yours && !session.shared);
  const your = $derived(you ? 'your' : 'its');

  // ---- the token in view: ?token=<mint>, else the first ----------------------------------------------------------
  const asked = $derived(router.route.query.get('token'));
  const token = $derived<ExitToken | null>(list?.tokens.find((t) => t.mint === asked) ?? list?.tokens[0] ?? null);
  const sym = $derived(token ? symOf(token) : '');
  const tabs = $derived((list?.tokens ?? []).map((t) => ({ key: t.mint, label: symOf(t) })));
  function setTab(k: string) { picked = null; editing = false; router.setQuery({ token: k, step: null }); }

  // every version of the plan, for the panel
  let one = $state<ExitOne | null>(null);
  $effect(() => {
    const w = session.wallet, t = token;
    one = null;
    if (!w || !t) return;
    const ac = new AbortController();
    getExit(w.id, t.mint, ac.signal).then((x) => (one = x)).catch(() => {});
    return () => ac.abort();
  });
  const history = $derived<Plan[]>(one?.history ?? []);

  // ---- the counts over every token with a plan --------------------------------------------------------------------
  const c = $derived(list?.count ?? { FILLED: 0, 'SOLD EARLY': 0, MISSED: 0, WAITING: 0 });
  const settled = $derived(c.FILLED + c['SOLD EARLY'] + c.MISSED);
  const lates = $derived((list?.tokens ?? []).filter((t) => t.plan).flatMap((t) => t.match.steps).filter((s) => s.status === 'FILLED' && s.late_min != null).map((s) => s.late_min!));
  const lateAvg = $derived(lates.length ? lates.reduce((a, b) => a + b, 0) / lates.length : null);
  /** the lede: "2 of your 5 planned sales went to plan. The other 3 came early. 1 target is still waiting." */
  const head = $derived.by(() => {
    const all = c.FILLED === settled;
    let pre = all ? (settled === 1 ? `${your} ` : 'All ') : '', post = all ? (settled === 1 ? ' planned sale went to plan.' : ` of ${your} planned sales went to plan.`) : ` of ${your} ${plural(settled, 'planned sale')} went to plan.`;
    pre = pre.charAt(0).toUpperCase() + pre.slice(1);
    const off = c['SOLD EARLY'] + c.MISSED;
    if (c['SOLD EARLY'] && c.MISSED) post += ` ${num(off)} did not: ${num(c['SOLD EARLY'])} came early and ${num(c.MISSED)} never happened.`;
    else if (off) post += ` The other ${num(off)} ${c.MISSED ? 'never happened' : 'came early'}.`;
    if (c.WAITING) post += ` ${plural(c.WAITING, 'target')} ${c.WAITING === 1 ? 'is' : 'are'} still waiting.`;
    return { pre, post };
  });
  const ORDER: Status[] = ['FILLED', 'SOLD EARLY', 'MISSED', 'WAITING'];
  const SEG: Record<Status, string> = { FILLED: 'is-on', 'SOLD EARLY': 'is-early', MISSED: 'is-missed', WAITING: 'is-wait' };

  // ---- the picked target and the editor ---------------------------------------------------------------------------
  let picked = $state<number | null>(Number(router.route.query.get('step')) || null);
  let sheet = $state(false);
  let editing = $state(false);
  const steps = $derived<StepResult[]>(token?.match.steps ?? []);
  const sel = $derived(steps.find((s) => s.n === picked) ?? null);
  $effect(() => { const q = { step: picked }; untrack(() => router.setQuery(q)); });
  function pick(n: number | null, via: 'pointer' | 'key' = 'pointer') { picked = n; if (n && via === 'pointer') sheet = true; }
  const canEdit = $derived(!!list?.can_edit);
  function edit() { if (canEdit && token) { editing = true; sheet = false; } }
  function saved(x: ExitOne) {
    editing = false; one = x; picked = null;
    reload += 1; // the counts over every token change with it
  }

  const offPlan = $derived((token?.match.sells ?? []).filter((s) => !s.step));
  const heldPct = $derived(token && token.match.bought_tokens > 0 ? (100 * token.match.held_tokens) / token.match.bought_tokens : 0);
  const kicker = $derived([wallet ? walletName(wallet) : null, 'Exits', sym || null]);

  // ---- the table ---------------------------------------------------------------------------------------------------
  const COLS = [
    { key: 'n', label: 'Target', width: '76px' },
    { key: 'sell', label: 'Sell' },
    { key: 'at', label: 'At', align: 'right' as const, figure: true, width: '64px' },
    { key: 'went', label: 'How it went', width: '128px' },
    { key: 'planned', label: 'Planned price', align: 'right' as const, figure: true, width: '132px' },
    { key: 'got', label: 'Price got', align: 'right' as const, figure: true, width: '132px' },
    { key: 'late', label: 'Late', align: 'right' as const, width: '96px' },
    { key: 'cost', label: 'Trading cost, % of the sale', align: 'right' as const, figure: true, width: '96px', wrap: true, help: 'Trading cost' as const },
  ];
  const OFF_COLS = [
    { key: 'when', label: 'When', width: '128px' },
    { key: 'mult', label: 'Sold at', align: 'right' as const, figure: true, width: '80px' },
    { key: 'share', label: 'Share sold', align: 'right' as const, figure: true, width: '96px' },
    { key: 'why', label: 'Why' },
    { key: 'cost', label: 'Trading cost, % of the sale', align: 'right' as const, figure: true, width: '96px', wrap: true, help: 'Trading cost' as const },
  ];

  // ---- keys --------------------------------------------------------------------------------------------------------
  $effect(() => addKeys('Your exits', [
    { label: 'Next or previous target', keys: ['j', 'k'] },
    { label: 'A token above the chart, by its place, 1 to 9', keys: ['1'] },
    { label: 'Edit the plan', keys: ['e'] },
    { label: 'Clear the target', keys: ['esc'] },
  ]));
  function step(d: number) {
    if (!steps.length) return;
    const i = sel ? steps.indexOf(sel) : d > 0 ? -1 : steps.length;
    pick(steps[Math.max(0, Math.min(steps.length - 1, i + d))].n, 'key');
  }
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready' || editing) return;
    const k = e.key;
    if (k === 'j' || k === 'ArrowDown') { step(1); e.preventDefault(); }
    else if (k === 'k' || k === 'ArrowUp') { step(-1); e.preventDefault(); }
    else if (k === 'e' || k === 'E') edit();
    else if (k >= '1' && k <= '9' && tabs[+k - 1]) setTab(tabs[+k - 1].key);
    else if (k === 'Escape') { picked = null; sheet = false; }
  }
  const tools = $derived<StageTool[]>(canEdit && token && !editing ? [{ key: 'edit', icon: 'list-ordered', label: 'Edit the plan', keys: 'E', onclick: edit }] : []);
</script>

<svelte:window onkeydown={onkey} />

{#snippet chip(st: Status)}<StateChip tone={TONE[st]} icon={ICON[st]}>{WORD[st]}</StateChip>{/snippet}

{#snippet panel()}
  <DetailPanel kind={sel ? `${sym}, target ${sel.n}` : 'Exit plan'} bind:open={sheet} onclose={() => (sheet = false)}>
    {#if view === 'loading'}
      <p class="note">Matching {your} sales to {your} plans.</p>
    {:else if !token}
      <p class="note">{view === 'error' ? 'Nothing is shown rather than a guess.' : `When ${you ? 'you buy' : 'this wallet buys'} a token, its plan shows here.`}</p>
    {:else if sel}
      <h3 class="pt">Sell at {times(sel.at_multiple)} {@render chip(sel.status)}</h3>
      <p class="note">Sell {sellWords(sel, you)}.</p>
      <dl class="rows">
        <div class="rows-r"><dt>Planned price</dt><dd>{priceSol(sel.planned_price_sol)}</dd></div>
        <div class="rows-r"><dt>Sold at</dt><dd>{sel.sold ? `${times(sel.sold.multiple)} what ${you ? 'you' : 'it'} paid` : 'Not sold'}</dd></div>
        <div class="rows-r"><dt>Price got</dt><dd>{sel.sold ? priceSol(sel.sold.price_sol) : 'Not sold'}</dd></div>
        <div class="rows-r"><dt>When</dt><dd>{sel.sold ? clock(sel.sold.at) : 'Not sold'}</dd></div>
        <div class="rows-r"><dt>How late</dt><dd>{sel.late_min != null ? lateWords(sel.late_min) : sel.status === 'SOLD EARLY' ? 'Sold early' : 'Not sold'}</dd></div>
        {#if sel.sold}<div class="rows-r"><dt>Share sold</dt><dd>{share(sel.sold.share_pct)} of what {you ? 'you' : 'it'} bought</dd></div>{/if}
        <div class="rows-r"><dt>What the sell cost</dt><dd>{#if sel.sold?.cost_bps != null}<span class="is-tare">{pct(sel.sold.cost_bps)} of the sell</span>{:else if sel.sold}Could not be checked{:else}None{/if}</dd></div>
      </dl>
      {#if sel.late_min != null && sel.reached_at}<p class="note">Late counts from {clock(sel.reached_at)}, the first of {your} own trades at {times(sel.at_multiple)} or more.</p>{/if}
      <div class="btns">
        {#if canEdit}<Button variant="neutral" onclick={edit}>Edit the plan</Button>{/if}
        {#if sel.sold}<Button variant="neutral" glyph="arrow-right" href="#/token/{encodeURIComponent(token.mint)}?swap={encodeURIComponent(sel.sold.signature)}">See this sell</Button>{/if}
      </div>
    {:else}
      <h3 class="pt">{sym}</h3>
      <p class="note">{token.plan ? token.plan.sentence : 'No plan written for this token yet.'}</p>
      <dl class="rows">
        <div class="rows-r"><dt>Average buy price<HelpMark label="Average buy price" kind="figure" /></dt><dd>{priceSol(token.match.avg_price_sol)}</dd></div>
        <div class="rows-r"><dt>Last trade<HelpMark label="Last trade" kind="figure" /></dt><dd>{times(token.match.last_multiple)} what {you ? 'you' : 'it'} paid</dd></div>
        <div class="rows-r"><dt>Still held<HelpMark label="Still held" kind="figure" /></dt><dd>{token.match.sold_out_at ? 'None, all sold' : `${share(heldPct)} of what ${you ? 'you' : 'it'} bought`}</dd></div>
        {#if token.match.opened_at}<div class="rows-r"><dt>First bought</dt><dd>{clock(token.match.opened_at)}</dd></div>{/if}
      </dl>
      {#if steps.length}
        <p class="sub">Targets</p>
        <dl class="rows">{#each steps as s (s.n)}<div class="rows-r"><dt>{s.sell === 'stake' ? `Take ${your} stake back` : `Sell ${share(s.share_pct ?? 0)}`} at {times(s.at_multiple)}</dt><dd>{@render chip(s.status)}</dd></div>{/each}</dl>
      {/if}
      <div class="btns">
        {#if canEdit}<Button variant={token.plan ? 'neutral' : 'primary'} onclick={edit}>{token.plan ? 'Edit the plan' : 'Write a plan'}</Button>{/if}
        <Button variant="neutral" glyph="arrow-right" href="#/token/{encodeURIComponent(token.mint)}">See {your} {sym} trades</Button>
      </div>
      {#if history.length}
        <p class="sub">Plan versions<HelpMark label="Plan version" kind="figure" /></p>
        <ol class="vers">
          {#each history as p (p.version)}
            <li><span class="v">{p.sentence}</span><span class="note">{p.replaced_at ? `From ${dateLong(p.created_at)} to ${dateLong(p.replaced_at)}` : `In force since ${dateLong(p.created_at)}`}</span></li>
          {/each}
        </ol>
      {/if}
    {/if}
  </DetailPanel>
{/snippet}

<Page aside={view === 'empty' ? undefined : panel}>
  {#snippet lede()}
    <Lede {kicker} meta="An exit plan says at what price {you ? 'you will' : 'to'} sell, and how much. Tare never sells: it shows how each sale went against the plan.">
      {#if !wallet}Pick a wallet to see its exits.
      {:else if view === 'loading'}Matching {your} sales to {your} plans.
      {:else if view === 'error'}{err}
      {:else if view === 'empty'}{you ? 'You have' : 'This wallet has'} no buys Tare can match a plan to yet.
      {:else if list && !list.planned}{you ? 'You have' : 'This wallet has'} no exit plan yet. A plan written before the price moves is easier to follow.
      {:else if !settled}None of {your} planned sales has happened yet. {plural(c.WAITING, 'target')} {c.WAITING === 1 ? 'is' : 'are'} waiting.
      {:else}{head.pre}<Fig value={c.FILLED} d={0} />{head.post}
      {/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'empty'}
      <section class="card card-pad none-card" aria-label="What to do next">
        <p>An exit plan needs a token {you ? 'you bought' : 'this wallet bought'} with SOL. {you ? 'Your' : 'Its'} review shows every buy.</p>
        <Button variant="primary" glyph="arrow-right" href="#/review">See the review</Button>
      </section>
    {:else if view === 'error'}
      <div class="err"><p class="err-t"><Icon name="circle-alert" size={16} />Tare could not load {your} exits</p><p>{err}</p><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div>
    {:else if editing && token && wallet}
      <PlanEditor walletId={wallet.id} mint={token.mint} {sym} steps={token.plan?.steps ?? []} max={list?.max_steps ?? 8} onsaved={saved} oncancel={() => (editing = false)} />
    {:else if view === 'ready' && list && !list.planned}
      <section class="card card-pad hero" aria-label="Write a plan">
        <div class="read">
          <p class="first-t">{token ? `No plan yet for ${sym}.` : 'No plan yet.'}</p>
          <p class="note">A plan says when to sell, before the price moves. For example: take {you ? 'your' : 'the'} stake back at 1.5×, then sell a quarter at 3×. Tare then shows how each sale went against it.</p>
        </div>
        <div class="act">
          {#if canEdit && token}<Button variant="primary" onclick={edit}>{`Write a plan for ${sym}`}</Button>
          {:else if list && !list.can_edit}<p class="note">{list.edit_words}</p>{/if}
        </div>
      </section>
    {:else}
      <section class="card card-pad hero" aria-label="Planned sells">
        <div class="read">
          {#if view === 'ready' && !settled}
          <p class="big"><span class="fig-v">{num(c.WAITING)}</span></p>
          <p class="sub-l">{c.WAITING === 1 ? 'target waiting' : 'targets waiting'}: no planned sale has happened yet</p>
          {:else}
          <p class="big"><span class="fig-v">{view === 'loading' ? '' : num(c.FILLED)}</span><span class="fig-u">&nbsp;of {num(settled)}</span></p>
          <p class="sub-l">{view === 'loading' ? 'planned sales' : settled === 1 ? 'planned sell went to plan' : 'planned sales went to plan'}{#if lateAvg != null && view === 'ready'}<span class="muted">, {lateWords(lateAvg).replace('on time', 'on time on average').replace(/ late$/, ' late on average')}</span>{/if}</p>
          {/if}
        </div>
        <div class="act">
          {#if canEdit && token}<Button variant="primary" onclick={edit}>{token.plan ? `Edit the plan for ${sym}` : `Write a plan for ${sym}`}</Button>
          {:else if list && !list.can_edit}<p class="note">{list.edit_words}</p>{/if}
        </div>
        {#if view === 'ready' && settled + c.WAITING}
          <div class="segbar" role="img" aria-label={ORDER.filter((k) => c[k]).map((k) => `${WORD[k]}: ${c[k]}`).join(', ')}>
            {#each ORDER.filter((k) => c[k]) as k (k)}<span class="sp {SEG[k]}" style:flex-grow={c[k]}></span>{/each}
          </div>
          <ul class="key">
            {#each ORDER as k (k)}<li><span class="sw {SEG[k]}"></span><span>{WORD[k]}</span><span class="fig">{num(c[k])}</span></li>{/each}
          </ul>
        {/if}
      </section>
    {/if}
  {/snippet}

  {#if view !== 'empty' && view !== 'error'}
    <Stage label="{you ? 'Your' : 'Its'} plan and {your} sales" {tabs} bind:tab={() => token?.mint ?? '', setTab} {tools}
      hint={view === 'ready' && steps.length && !picked ? 'Click a target to see how it went' : undefined}
      step={{ label: view !== 'ready' ? null : sel ? `Target ${sel.n} of ${steps.length}` : steps.length ? plural(steps.length, 'target') : 'No plan', noun: 'target', prev: () => step(-1), next: () => step(1) }}>
      {#snippet children()}
        {#if view === 'loading' || !token}
          <p class="wait">Each sell is matched to its target as it is read.<span class="ring" role="img" aria-label="Still matching"></span></p>
        {:else}
          <Ladder {token} picked={picked} onpick={(n) => pick(n)} {sym} {you} />
        {/if}
      {/snippet}
      {#snippet caption()}
        {#if token && steps.length}<span class="lg"><i class="is-on"></i>Sold on a target</span><span class="lg"><i class="is-off"></i>Sold off the plan</span><span class="no-hand">Prices are {your} own trades’ prices, so nothing here comes from a market feed.</span>
        {:else if token}{sym} has no plan. Its last trade was at {times(token.match.last_multiple)} what {you ? 'you' : 'it'} paid.
        {:else}Each target in a plan is a line at its price. Each sell is a dot beside it.{/if}
      {/snippet}
    </Stage>

    <Table attribution solana="Trades from Solana" title="Targets in the plan" meta={token?.plan ? token.plan.sentence : undefined} label="Targets in the plan for {sym}" columns={COLS}
      rows={view === 'ready' ? steps : []} rowKey={(r) => String(r.n)} selected={sel ? String(sel.n) : null}
      hideOnPhone={['sell', 'planned', 'got', 'cost']}
      empty={view === 'loading' ? 'Matching the sales.' : 'No targets. Without a plan, nothing tells you when to sell.'}
      onselect={(r, via) => pick(r.n, via)}>
      {#snippet cell(col, r)}
        {#if col.key === 'n'}Target {r.n}
        {:else if col.key === 'sell'}{sellWords(r, you)}
        {:else if col.key === 'at'}{times(r.at_multiple)}
        {:else if col.key === 'went'}{@render chip(r.status)}
        {:else if col.key === 'planned'}{priceSol(r.planned_price_sol)}
        {:else if col.key === 'got'}{#if r.sold}{priceSol(r.sold.price_sol)}{/if}
        {:else if col.key === 'late'}{#if r.late_min != null}{lateWords(r.late_min)}{/if}
        {:else if col.key === 'cost'}{#if r.sold?.cost_bps != null}<span class="is-tare">{pct(r.sold.cost_bps)}</span>{:else if r.sold}<span class="muted">Not checked</span>{/if}{/if}
      {/snippet}
      {#snippet foot()}{view === 'ready' && steps.length ? 'Click a target to see how it went.' : ''}{/snippet}
    </Table>

    {#if offPlan.length}
      <Table attribution solana="Trades from Solana" title="Sales off the plan" meta="Sales that matched no target" label="Sales of {sym} that matched no target" columns={OFF_COLS}
        rows={offPlan} rowKey={(r) => r.signature} hideOnPhone={['share', 'cost']}>
        {#snippet cell(col, r)}
          {#if col.key === 'when'}{clock(r.at)}
          {:else if col.key === 'mult'}{times(r.multiple)}
          {:else if col.key === 'share'}{share(r.share_pct)}
          {:else if col.key === 'why'}{r.off === 'early' ? 'Below every target still open' : 'After every target was sold'}
          {:else if col.key === 'cost'}{#if r.cost_bps != null}<span class="is-tare">{pct(r.cost_bps)}</span>{:else}<span class="muted">Not checked</span>{/if}{/if}
        {/snippet}
      </Table>
    {/if}
  {/if}
</Page>

<style>
  .first-t { margin: 0 0 6px; font: 600 18px/1.3 var(--font-sans); }
  .hero { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 12px 24px; align-items: center; }
  .read { min-width: 0; }
  .big { margin: 0; font: 600 var(--text-hero)/var(--text-hero-lh) var(--font-sans); letter-spacing: var(--tracking-hero); font-variant-numeric: tabular-nums; }
  .big .fig-u { font-size: var(--text-h2); font-weight: 500; letter-spacing: 0; }
  .sub-l { margin: 4px 0 0; font-size: var(--text-small); }
  .act { display: flex; flex-direction: column; align-items: flex-end; gap: 8px; max-width: 320px; }
  .act .note { margin: 0; text-align: right; }
  .segbar { grid-column: 1 / -1; display: flex; gap: 2px; height: 10px; border-radius: var(--radius-pill); overflow: hidden; }
  .sp { display: block; min-width: 4px; }
  .key { grid-column: 1 / -1; display: flex; flex-wrap: wrap; gap: 6px 20px; margin: 0; padding: 0; list-style: none; font-size: var(--text-small); }
  .key li { display: inline-flex; align-items: center; gap: 6px; }
  .key .fig { color: var(--fg-muted); }
  .is-on { background: var(--fg); }
  .is-early { background: var(--warning); }
  .is-missed { background: var(--danger); }
  .is-wait { background: var(--border); }
  .wait { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; gap: 10px; margin: 0; padding: 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .lg { display: inline-flex; align-items: center; gap: 6px; margin-right: 14px; white-space: nowrap; }
  .lg i { display: inline-block; width: 10px; height: 10px; border-radius: 50%; }
  .lg i.is-on { background: var(--fg); }
  .lg i.is-off { background: none; box-shadow: inset 0 0 0 2px var(--fg); }
  .none-card { display: flex; align-items: center; justify-content: space-between; gap: 12px 24px; flex-wrap: wrap; }
  .none-card p { margin: 0; }
  .pt { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin: 0 0 4px; font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); }
  .sub { margin: 16px 0 4px; font-weight: 600; font-size: var(--text-small); display: flex; align-items: center; gap: 6px; }
  .btns { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
  .vers { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; font-size: var(--text-small); }
  .vers li { display: flex; flex-direction: column; gap: 2px; padding-bottom: 8px; border-bottom: 1px solid var(--border-subtle); }
  .vers .v { font-weight: 600; }
  .vers .note { margin: 0; }
  @media (width < 1024px) {
    .hero { grid-template-columns: 1fr; }
    .act { align-items: stretch; max-width: none; order: 1; }
    .act .note { text-align: left; }
  }
</style>
