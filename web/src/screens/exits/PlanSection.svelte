<!--
  Plan your next sells: the lower part of Exits, optional. The tokens the wallet still holds, and any token that has
  a plan, one tab each. A token with no plan offers one, prefilled from the exit that suited the wallet best (prefill);
  a token with a plan shows the plan against what was sold: the chart (targets as lines, sells as dots), how many
  planned sales went to plan, the targets and the sales off the plan. A plan is up to 8 targets: a price as a multiple
  of the average buy price, and how much to sell. Tare never sells. Every price is the wallet's own trades' price.
  A wallet the reader did not add shows its plans without the edit button.
  Reads GET /api/wallets/{id}/exits and .../exits/{mint}; writes PUT /api/wallets/{id}/exits/{mint}.
  Props: prefill (the steps a new plan starts from), prefillWords (why, in one sentence), you.
-->
<script lang="ts">
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import Stage, { type StageTool } from '../../lib/components/Stage.svelte';
  import Table from '../../lib/components/Table.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import Ladder from './Ladder.svelte';
  import PlanEditor from './PlanEditor.svelte';
  import { ApiError } from '../../lib/api';
  import { session } from '../../lib/session.svelte';
  import { router } from '../../lib/router.svelte';
  import { dateLong, num, pct, plural } from '../../lib/format';
  import { shell } from '../../lib/shell/shell.svelte';
  import { clock, periodQuery, symOf } from '../wallet/data';
  import {
    getExit, getExits, ICON, lateWords, priceSol, sellWords, share, times, TONE, WORD,
    type ExitList, type ExitOne, type ExitToken, type Plan, type Status, type Step, type StepResult,
  } from './data';

  let { prefill, prefillWords = '', startWords = '', you = true }: { prefill: Step[]; prefillWords?: string; startWords?: string; you?: boolean } = $props();
  const your = $derived(you ? 'your' : 'its');

  // ---- the wallet's tokens and their plans -----------------------------------------------------------------------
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
  // held tokens, and any with a plan
  const shown = $derived((list?.tokens ?? []).filter((t) => t.held || t.plan));
  const view = $derived<'loading' | 'error' | 'empty' | 'ready'>(err ? 'error' : !list ? 'loading' : !shown.length ? 'empty' : 'ready');

  // ---- the token in view: ?token=<mint>, else the first ----------------------------------------------------------
  const asked = $derived(router.route.query.get('token'));
  const token = $derived<ExitToken | null>(shown.find((t) => t.mint === asked) ?? shown[0] ?? null);
  const sym = $derived(token ? symOf(token) : '');
  const tabs = $derived(shown.map((t) => ({ key: t.mint, label: symOf(t) })));
  function setTab(k: string) { picked = null; editing = false; router.setQuery({ token: k, step: null }); }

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

  // ---- this token's targets ---------------------------------------------------------------------------------------
  const steps = $derived<StepResult[]>(token?.match.steps ?? []);
  const c = $derived(token?.match.count ?? { FILLED: 0, 'SOLD EARLY': 0, MISSED: 0, WAITING: 0 });
  const settled = $derived(c.FILLED + c['SOLD EARLY'] + c.MISSED);
  let picked = $state<number | null>(Number(router.route.query.get('step')) || null);
  $effect(() => { const q = { step: picked }; untrack(() => router.setQuery(q)); });
  const sel = $derived(steps.find((s) => s.n === picked) ?? null);
  let editing = $state(false);
  const canEdit = $derived(!!list?.can_edit);
  function edit() { if (canEdit && token) editing = true; }
  function saved(x: ExitOne) { editing = false; one = x; picked = null; reload += 1; }
  const offPlan = $derived((token?.match.sells ?? []).filter((s) => !s.step));
  const tools = $derived<StageTool[]>(canEdit && token?.plan && !editing ? [{ key: 'edit', icon: 'list-ordered', label: 'Edit the plan', keys: 'E', onclick: edit }] : []);
  const ORDER: Status[] = ['FILLED', 'SOLD EARLY', 'MISSED', 'WAITING'];

  /** "2 of 3 planned sales went to plan; 1 came early. 1 target is waiting." for this token */
  const went = $derived.by(() => {
    if (!token?.plan) return '';
    if (!settled) return `None of the planned sales has happened yet: ${plural(c.WAITING, 'target')} waiting.`;
    let s = `${num(c.FILLED)} of ${plural(settled, 'planned sale')} went to plan.`;
    if (c['SOLD EARLY']) s += ` ${num(c['SOLD EARLY'])} came early.`;
    if (c.MISSED) s += ` ${num(c.MISSED)} never happened.`;
    if (c.WAITING) s += ` ${plural(c.WAITING, 'target')} ${c.WAITING === 1 ? 'is' : 'are'} waiting.`;
    return s;
  });

  const COLS = [
    { key: 'n', label: 'Target', width: '76px' },
    { key: 'sell', label: 'Sell' },
    { key: 'at', label: 'At', align: 'right' as const, figure: true, width: '64px' },
    { key: 'went', label: 'How it went', width: '128px' },
    { key: 'planned', label: 'Planned price', align: 'right' as const, figure: true, width: '132px' },
    { key: 'got', label: 'Price got', align: 'right' as const, figure: true, width: '132px' },
    { key: 'late', label: 'Late', align: 'right' as const, width: '96px' },
    { key: 'cost', label: 'Trading cost, % of the sale', align: 'right' as const, figure: true, width: '96px', wrap: true, help: 'Trading cost, % of the sale' as const },
  ];
  const OFF_COLS = [
    { key: 'when', label: 'When', width: '128px' },
    { key: 'mult', label: 'Sold at', align: 'right' as const, figure: true, width: '80px' },
    { key: 'share', label: 'Share sold', align: 'right' as const, figure: true, width: '96px' },
    { key: 'why', label: 'Why' },
    { key: 'cost', label: 'Trading cost, % of the sale', align: 'right' as const, figure: true, width: '96px', wrap: true, help: 'Trading cost, % of the sale' as const },
  ];
</script>

{#snippet chip(st: Status)}<StateChip tone={TONE[st]} icon={ICON[st]}>{WORD[st]}</StateChip>{/snippet}

<section class="plan" aria-labelledby="plan-h">
  <h2 class="plan-h" id="plan-h">Plan {your} next sells<HelpMark label="Plan {your} next sells" kind="heading" /></h2>
  <p class="note plan-p">Optional. For the tokens {you ? 'you' : 'it'} still {you ? 'hold' : 'holds'}.{#if startWords}{' '}A new plan starts from the exit that suited {you ? 'you' : 'it'} best: <b>{startWords}</b>.{/if} Tare never sells; it shows each sale against the plan.</p>

  {#if view === 'loading'}
    <p class="note">Reading the tokens {you ? 'you hold' : 'it holds'}.</p>
  {:else if view === 'error'}
    <div class="card card-pad"><p class="note">{err}</p><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div>
  {:else if view === 'empty'}
    <div class="card card-pad"><p class="note">{you ? 'You hold' : 'This wallet holds'} no token bought with SOL, so there is nothing to plan.</p></div>
  {:else if token}
    {#if editing && session.wallet}
      <PlanEditor walletId={session.wallet.id} mint={token.mint} {sym} steps={token.plan?.steps ?? prefill} fresh={!token.plan} max={list?.max_steps ?? 8} onsaved={saved} oncancel={() => (editing = false)} />
    {:else if !token.plan}
      <section class="card card-pad hero" aria-label="Write a plan for {sym}">
        <div class="read">
          <p class="first-t">No plan yet for {sym}.</p>
          {#if prefillWords}<p class="note">{prefillWords}</p>{/if}
        </div>
        <div class="act">
          {#if canEdit}<Button variant="primary" onclick={edit}>Write a plan for {sym}</Button>
          {:else if list}<p class="note">{list.edit_words}</p>{/if}
        </div>
      </section>
    {:else}
      <section class="card card-pad hero" aria-label="The plan for {sym}">
        <div class="read">
          <p class="first-t">{token.plan.sentence}</p>
          <p class="note">{went}</p>
        </div>
        <div class="act">{#if canEdit}<Button variant="neutral" onclick={edit}>Edit the plan for {sym}</Button>{/if}</div>
        {#if settled + c.WAITING}
          <ul class="key">{#each ORDER.filter((k) => c[k]) as k (k)}<li>{@render chip(k)}<span class="fig">{num(c[k])}</span></li>{/each}</ul>
        {/if}
      </section>
    {/if}

    <Stage label="{you ? 'Your' : 'Its'} plan and {your} sales" {tabs} bind:tab={() => token?.mint ?? '', setTab} {tools}
      hint={steps.length && !picked ? 'Click a target to see how it went' : undefined}>
      {#snippet children()}<Ladder {token} {picked} onpick={(n) => (picked = n)} {sym} {you} />{/snippet}
      {#snippet caption()}
        {#if steps.length}<span class="lg"><i class="is-on"></i>Sold on a target</span><span class="lg"><i class="is-off"></i>Sold off the plan</span><span class="no-hand">Prices are {your} own trades’ prices.</span>
        {:else}{sym} has no plan. Its last trade was at {times(token.match.last_multiple)} what {you ? 'you' : 'it'} paid.{/if}
      {/snippet}
    </Stage>

    {#if steps.length}
      <Table attribution solana="Trades from Solana" title="Targets in the plan" meta={token.plan?.sentence} label="Targets in the plan for {sym}" columns={COLS}
        rows={steps} rowKey={(r) => String(r.n)} selected={sel ? String(sel.n) : null} hideOnPhone={['sell', 'planned', 'got', 'cost']}
        onselect={(r) => (picked = r.n)}>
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
        {#snippet foot()}{#if sel?.sold}{sel.status === 'FILLED' ? 'Sold on plan' : WORD[sel.status]} on {clock(sel.sold.at)}, {share(sel.sold.share_pct)} of what {you ? 'you' : 'it'} bought.{' '}<a class="lnk" href="#/token/{encodeURIComponent(token.mint)}?swap={encodeURIComponent(sel.sold.signature)}">See this sell</a>{:else}Click a target to see how it went.{/if}{/snippet}
      </Table>
    {/if}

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

    {#if history.length > 1}
      <Disclosure summary="Earlier versions of the plan ({history.length - 1})">
        <ol class="vers">
          {#each history as p (p.version)}
            <li><span class="v">{p.sentence}</span><span class="note">{p.replaced_at ? `From ${dateLong(p.created_at)} to ${dateLong(p.replaced_at)}` : `In force since ${dateLong(p.created_at)}`}</span></li>
          {/each}
        </ol>
      </Disclosure>
    {/if}
  {/if}
</section>

<style>
  .plan { display: flex; flex-direction: column; gap: 20px; margin-top: 12px; padding-top: 20px; border-top: 1px solid var(--border-subtle); }
  .plan-h { margin: 0; display: flex; align-items: center; gap: 4px; font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); }
  .plan-p { margin: -14px 0 0; max-width: 72ch; }
  .first-t { margin: 0 0 6px; font: 600 18px/1.3 var(--font-sans); }
  .hero { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 12px 24px; align-items: center; }
  .read { min-width: 0; }
  .act { display: flex; flex-direction: column; align-items: flex-end; gap: 8px; max-width: 320px; }
  .act .note { margin: 0; text-align: right; }
  .key { grid-column: 1 / -1; display: flex; flex-wrap: wrap; gap: 6px 20px; margin: 0; padding: 0; list-style: none; font-size: var(--text-small); }
  .key li { display: inline-flex; align-items: center; gap: 6px; }
  .key .fig { color: var(--fg-muted); font-variant-numeric: tabular-nums; }
  .note { margin: 0; font-size: var(--text-small); color: var(--fg-muted); }
  .muted { color: var(--fg-muted); }
  .lg { display: inline-flex; align-items: center; gap: 6px; margin-right: 14px; white-space: nowrap; }
  .lg i { display: inline-block; width: 10px; height: 10px; border-radius: 50%; }
  .lg i.is-on { background: var(--fg); }
  .lg i.is-off { background: none; box-shadow: inset 0 0 0 2px var(--fg); }
  .vers { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; font-size: var(--text-small); }
  .vers li { display: flex; flex-direction: column; gap: 2px; padding-bottom: 8px; border-bottom: 1px solid var(--border-subtle); }
  .vers .v { font-weight: 600; }
  @media (width < 1024px) {
    .hero { grid-template-columns: 1fr; }
    .act { align-items: stretch; max-width: none; order: 1; }
    .act .note { text-align: left; }
  }
</style>
