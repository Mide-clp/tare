<!--
  Ready for bigger trades? (#/ready?size=10&check=<key>).
  - A plain verdict from the record of the wallet ("Not ready for 10 SOL trades yet: 4 of 8 things are in place.").
  - The card: the count, eight steps, what is still to do, Plan a cheaper size.
  - The track of checks: two groups, In place and Not yet, in rows of four blocks (two on the phone).
    Each block has its short name, what the wallet has, and ✓ or ○.
  - The table of all eight.
  - The detail panel: all checks, or the picked one with what it needs and the page that helps.
  Minus and plus ask about a smaller or bigger size. It advises and blocks nothing.
  Tare cannot place trades, and the person signs each trade in their own wallet.
  It always uses the dates of the report, because the checks are about the whole record.
  Reads GET /api/wallets/{id}/ready?size=. The server works out each check from the stored data and writes its words.
-->
<script lang="ts">
  import { shell } from '../lib/shell/shell.svelte';
  import { periodQuery } from '../lib/period';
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
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { fromTo, dayMonth, num, walletName } from '../lib/format';
  import { screenKey } from './wallet/data';
  import FirstOn from '../lib/components/FirstOn.svelte';
  import { getReady, HELP_OF, type Check, type CheckKey, type Ready } from './ready/data';

  // ---- data ------------------------------------------------------------------------------------------------------
  const SIZES = [0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 50];
  const asked = Number(router.route.query.get('size'));
  // no size asked for: the server starts one step above the largest trade of the wallet
  let size = $state<number | null>(SIZES.includes(asked) ? asked : null);
  const wallet = $derived(session.wallet);
  let data = $state<Ready | null>(null);
  let err = $state<string | null>(null);
  let reload = $state(0);
  $effect(() => {
    const w = session.wallet, s = size;
    void reload;
    err = null;
    if (!w) { data = null; return; }
    const ac = new AbortController();
    getReady(w.id, s, periodQuery(w, shell.period), ac.signal).then((x) => { data = x; })
      .catch((e) => { if ((e as Error).name !== 'AbortError') { data = null; err = 'Tare could not check the record just now.'; } });
    return () => ac.abort();
  });
  // a new size keeps the last answer visible until the next one comes, so the blocks do not blink
  const view = $derived<'none' | 'loading' | 'error' | 'ready'>(session.loaded && !wallet ? 'none' : err ? 'error' : !data ? 'loading' : 'ready');
  // "you" on a wallet the reader added; "this wallet" on a share link
  const you = $derived(data ? data.you : !!wallet?.yours && !session.shared);
  const yours = $derived(you ? 'your' : 'this wallet’s');
  const checks = $derived<Check[]>(data?.checks ?? []);
  const shown = $derived(data?.size_sol ?? size ?? 1);
  const left = $derived(checks.filter((c) => !c.met));
  // under a month of trading: the answer has a date
  const young = $derived.by(() => {
    const h = checks.find((c) => c.key === 'history');
    if (!data || !h || h.met || !h.known || h.value == null) return null;
    const days = h.value, to = new Date(data.range.to);
    const on = new Date(to.getTime() + (30 - days) * 864e5).toISOString();
    const since = new Date(to.getTime() - (days - 1) * 864e5).toISOString();
    return { days, on, since };
  });
  const dates = $derived(data ? `${fromTo(data.range.from, data.range.to)}` : '');
  const cheaper = $derived([...SIZES].reverse().find((s) => s < shown) ?? SIZES[0]);

  // ---- the picked check: ?check=<key> ------------------------------------------------------------------------------
  let sel = $state<CheckKey | null>((router.route.query.get('check') as CheckKey | null) || null);
  let sheet = $state(false);
  const picked = $derived(checks.find((c) => c.key === sel) ?? null);
  $effect(() => { const qq = { check: sel, size: size == null ? null : size }; untrack(() => router.setQuery(qq)); });
  const phone = () => typeof window !== 'undefined' && window.matchMedia('(width < 1024px)').matches;
  function pick(k: CheckKey | null, via: 'pointer' | 'key' = 'pointer') { sel = k; if (k && via === 'pointer' && phone()) sheet = true; }
  function step(d: number) {
    if (!checks.length) return;
    const i = picked ? checks.indexOf(picked) : d > 0 ? -1 : checks.length;
    pick(checks[Math.max(0, Math.min(checks.length - 1, i + d))].key, 'key');
  }
  function resize(d: number) {
    const i = SIZES.indexOf(size ?? data?.size_sol ?? 1);
    size = SIZES[Math.max(0, Math.min(SIZES.length - 1, i + d))];
  }

  // ---- the lede ----------------------------------------------------------------------------------------------------
  const kicker = $derived([
    wallet ? walletName(wallet) : null,
    `For ${shown} SOL trades`,
    dates || null,
  ]);

  // ---- the stage ---------------------------------------------------------------------------------------------------
  const tools = $derived<StageTool[]>(view !== 'ready' ? [] : [
    { key: 'less', icon: 'minus', label: 'Ask about a smaller size', keys: '[', disabled: shown === SIZES[0], onclick: () => resize(-1) },
    { key: 'more', icon: 'plus', label: 'Ask about a bigger size', keys: ']', disabled: shown === SIZES[SIZES.length - 1], onclick: () => resize(1) },
  ]);
  const groups = $derived<[string, Check[]][]>(
    ([['In place', checks.filter((c) => c.met)], ['Not yet', left]] as [string, Check[]][]).filter((g) => g[1].length),
  );

  // the well grows to hold all blocks, so none hides behind a scroll (rows of four, two on the phone)
  const phoneQ = new MediaQuery('(width < 1024px)', false);
  const wellHeight = $derived.by(() => {
    if (!groups.length) return undefined;
    const per = phoneQ.current ? 2 : 4, blk = phoneQ.current ? 92 : 80, gap = phoneQ.current ? 8 : 10;
    const h = groups.reduce((a, [, list]) => { const r = Math.ceil(list.length / per); return a + 28 + r * blk + (r - 1) * gap + 18; }, 0);
    return `${Math.max(phoneQ.current ? 280 : 300, h + 24)}px`;
  });

  // ---- the table ---------------------------------------------------------------------------------------------------
  type Row = Check & { id: string };
  const rows = $derived<Row[]>(checks.map((c) => ({ ...c, id: c.key })));
  const COLS = $derived([
    { key: 'what', label: 'What it takes' },
    { key: 'has', label: you ? 'You have' : 'It has', width: '200px' },
    { key: 'state', label: 'State', width: '112px', phoneWidth: '104px' },
    { key: 'go', label: '', width: '176px' },
  ]);

  // ---- keys --------------------------------------------------------------------------------------------------------
  $effect(() => addKeys('Ready for bigger trades?', [
    { label: 'Next or previous check', keys: ['j', 'k'] },
    { label: 'Ask about a smaller or bigger size', keys: ['[', ']'] },
    { label: 'Clear the pick', keys: ['esc'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    const k = e.key;
    if (k === 'j' || k === 'ArrowDown') { step(1); e.preventDefault(); }
    else if (k === 'k' || k === 'ArrowUp') { step(-1); e.preventDefault(); }
    else if (k === '[') { resize(-1); e.preventDefault(); }
    else if (k === ']') { resize(1); e.preventDefault(); }
    else if (k === 'Escape') { sel = null; sheet = false; }
  }
</script>

<svelte:window onkeydown={onkey} />

{#snippet state(c: Check)}
  {#if c.met}<StateChip tone="ok">In place</StateChip>{:else}<StateChip tone="muted">Not yet</StateChip>{/if}
{/snippet}

{#snippet panel()}
  <DetailPanel kind={picked ? `Check ${picked.n} of ${checks.length}` : `For ${shown} SOL trades`} bind:open={sheet} onclose={() => (sheet = false)}>
    {#if view === 'loading'}
      <p class="note">Checking {yours} record.</p>
    {:else if view !== 'ready' || !data}
      <p class="note">{view === 'error' ? 'Nothing is shown rather than a guess.' : 'Pick a wallet to check its record.'}</p>
    {:else if picked}
      <h3 class="pt">{picked.name}<HelpMark key={HELP_OF[picked.key]} label={picked.name} /></h3>
      <div class="pst">{@render state(picked)}</div>
      <dl class="rows">
        <div class="rows-r"><dt>Needs</dt><dd>{picked.needs}</dd></div>
        <div class="rows-r"><dt>{you ? 'You have' : 'It has'}</dt><dd>{picked.has}</dd></div>
      </dl>
      <p class="why">{picked.reason}</p>
      <Button variant={picked.met ? 'neutral' : 'primary'} glyph="arrow-right" href={picked.href}>{picked.action}</Button>
    {:else}
      <h3 class="pt">{data.met} of {data.total} in place<HelpMark label="All eight" kind="heading" /></h3>
      <p class="note">Pick a check to see what it needs.</p>
      <dl class="rows">
        {#each checks as c (c.key)}
          <div class="rows-r"><dt>{c.short}</dt><dd>{@render state(c)}</dd></div>
        {/each}
      </dl>
      <Disclosure summary="What this is">
        <p class="note">Advice from {yours} own record. It blocks nothing: Tare cannot place trades, and every trade is signed in your own wallet.</p>
      </Disclosure>
      <Disclosure summary="What it is worked out from">
        <p class="note">{you ? 'Your' : 'This wallet’s'} trades from {dates}, with the prices Tare checked, and what is saved on Your limits, Exits and Unexpected moves. Tare asks no other service for these checks.</p>
      </Disclosure>
    {/if}
  </DetailPanel>
{/snippet}

<Page aside={view === 'ready' || view === 'loading' ? panel : undefined}>
  {#snippet lede()}
    <Lede {kicker} meta={view === 'ready' ? `Worked out from ${yours} own record, ${dates}. Tare asks no other service.` : undefined}>
      {#if view === 'none'}No wallet is picked yet. Check a wallet on Review to see if it is ready for bigger trades.
      {:else if view === 'loading'}Checking {yours} record{#if size}{' '}for <Fig>{size} SOL</Fig> trades{/if}.
      {:else if view === 'error'}Tare could not check {yours} record just now.
      {:else if data?.ready}Ready for <Fig>{data.size_sol} SOL</Fig> trades: all <Fig>{data.total}</Fig> things are in place.
      {:else if data}Not ready for <Fig>{data.size_sol} SOL</Fig> trades yet: <Fig>{data.met} of {data.total}</Fig> things {data.met === 1 ? 'is' : 'are'} in place.
      {/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if view === 'error'}
      <div class="err" role="alert"><p class="err-t"><Icon name="circle-alert" size={16} />The record could not be checked</p><p>One of the pages these checks read did not answer, so none is counted.</p><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div>
    {:else if view === 'none'}
      <div class="card card-pad"><Button variant="primary" href="#/review">Check a wallet</Button></div>
    {:else if young && data}
      <FirstOn when={`on ${dayMonth(young.on)}`} soFar={[young.days, 30, `${young.days} of 30 days`]}
        why={`Tare has read ${yours} trades since ${dayMonth(young.since)}, ${young.days === 1 ? '1 day' : `${young.days} days`} so far. The checks need 30 days of trading, so the answer comes on ${dayMonth(young.on)}.${wallet && wallet.max_txs > 0 && wallet.txs_read >= wallet.max_txs ? ` Tare reads a wallet's latest ${num(wallet.max_txs)} transactions, so older trading is not counted.` : ''} The other checks below already count.`}>
        <Button variant="primary" glyph="arrow-right" href="#/planner">Plan a trade meanwhile</Button>
      </FirstOn>
    {:else}
      <section class="card rd-card" aria-label={you ? 'How ready you are' : 'How ready this wallet is'}>
        <div class="rd-fig">
          {#if !data}<span class="fig-v"><span class="ring" role="img" aria-label="Still checking"></span></span>
          {:else}
            <span class="fig-v">{data.met}</span><span class="fig-u">of {data.total} in place</span>
            {#if data.ready}<StateChip tone="ok">Ready</StateChip>{:else}<StateChip tone="warning" icon="minus">Not yet</StateChip>{/if}
          {/if}
        </div>
        <div class="rd-act">
          {#if data?.ready}<Button variant="primary" glyph="arrow-right" href={`#/planner?size=${data.size_sol}`}>Plan a {data.size_sol} SOL trade</Button>
          {:else if data}<Button variant="primary" glyph="arrow-right" href={`#/planner?size=${cheaper}`}>Plan a cheaper size</Button>{/if}
        </div>
        <ol class="rd-steps" aria-hidden="true">
          {#each data ? checks : Array.from({ length: 8 }, () => null) as c, i (i)}<li class:is-met={c?.met} class:is-unknown={!c}></li>{/each}
        </ol>
        {#if left.length}
          <div class="rd-left">
            <p class="rd-left-t">Still to do<HelpMark label="Still to do" kind="heading" /></p>
            <ul>
              {#each left.slice(0, 4) as c (c.key)}
                <li><a class="rd-todo" href={c.href}><span class="rd-dot" aria-hidden="true"></span><span class="rd-todo-n">{c.name}</span><span class="muted rd-have">{c.has}</span><Icon name="chevron-right" size={14} /></a></li>
              {/each}
            </ul>
          </div>
        {/if}
        <p class="rd-foot"><Icon name="info" size={14} /><span>It blocks nothing: Tare cannot place trades, and every trade is signed in your own wallet.</span></p>
      </section>
    {/if}
  {/snippet}

  {#if view === 'ready' || view === 'loading'}
    <Stage label={you ? 'Your record against the size' : 'This wallet’s record against the size'} {tools} height={wellHeight}
      hint={view === 'ready' && !picked ? 'Click a block to see what it needs' : undefined}
      step={{ label: view !== 'ready' ? null : picked ? `Check ${picked.n} of ${checks.length}` : `All ${checks.length}`, noun: 'check', prev: () => step(-1), next: () => step(1) }}
      caption={view !== 'ready' ? 'A filled block is a check in place; an open one is not yet.' : `Each block is one check on ${yours} record, for ${shown} SOL trades. A filled block is in place; ready is all ${checks.length} filled.`}>
      {#snippet children()}
        {#if !data}
          <p class="wait">Checking {yours} record.<span class="ring" role="img" aria-label="Still checking"></span></p>
        {:else}
          <div class="track" role="group" aria-label={`${data.met} of ${data.total} things in place for ${data.size_sol} SOL trades`}>
            {#each groups as [name, list] (name)}
              <p class="grp">{name}, {list.length}</p>
              <div class="blks">
                {#each list as c (c.key)}
                  <button type="button" class="blk" class:is-met={c.met} class:is-unknown={!c.met && !c.known} class:is-on={sel === c.key}
                    aria-pressed={sel === c.key} title={`${c.n}. ${c.name}: ${c.met ? 'in place' : 'not yet'}`} onclick={() => pick(c.key)}>
                    <span class="blk-n">{c.short}</span>
                    <span class="blk-h">{c.has}</span>
                    <span class="blk-w" aria-hidden="true">{c.met ? '✓' : '○'}</span>
                    <span class="sr-only">{c.met ? 'In place' : 'Not yet'}</span>
                  </button>
                {/each}
              </div>
            {/each}
          </div>
        {/if}
      {/snippet}
    </Stage>

    <Table attribution solana="Trades from Solana" title="All eight" meta={data ? `${data.met} of ${data.total} in place` : undefined} label="All eight checks" columns={COLS}
      rows={view === 'ready' ? rows : []} rowKey={(r) => r.id} selected={sel} hideOnPhone={['has', 'go']}
      rowClass={(r) => (r.met ? undefined : 'out')}
      empty={view === 'loading' ? 'They appear as each page answers.' : 'Not known: the record could not be checked.'}
      onselect={(r, via) => pick(r.key, via === 'key' ? 'key' : 'pointer')}
      onopen={(r) => router.go(r.href)}>
      {#snippet cell(c, r)}
        {#if c.key === 'what'}{r.name}
        {:else if c.key === 'has'}<span class="muted">{r.has}</span>
        {:else if c.key === 'state'}{@render state(r)}
        {:else if c.key === 'go'}<a class="lnk" href={r.href}>{r.action}</a>{/if}
      {/snippet}
      {#snippet foot()}Click a row for detail; Enter opens the page that helps. Advice only: nothing is blocked.{/snippet}
    </Table>
  {/if}
</Page>

<style>
  .rd-card { padding: 20px var(--space-card) 16px; display: grid; grid-template-columns: 1fr auto; grid-template-areas: "fig act" "steps steps" "left left" "foot foot"; gap: 14px 16px; align-items: center; }
  .rd-fig { grid-area: fig; display: flex; align-items: baseline; gap: 6px 10px; flex-wrap: wrap; }
  .fig-v { font: 600 var(--text-display, 40px)/1 var(--font-sans); color: var(--tare-ink); font-variant-numeric: tabular-nums; }
  .fig-u { font-size: 18px; font-weight: 500; color: var(--fg-muted); margin-right: 4px; }
  .rd-act { grid-area: act; }
  .rd-steps { grid-area: steps; display: grid; grid-template-columns: repeat(8, 1fr); gap: 4px; margin: 0; padding: 0; list-style: none; }
  .rd-steps li { height: 10px; border-radius: 5px; background: var(--bg-sunk); box-shadow: inset 0 0 0 1px var(--border-subtle); }
  .rd-steps li.is-met { background: var(--ok); box-shadow: none; }
  .rd-steps li.is-unknown { background: none; box-shadow: inset 0 0 0 1px var(--border); }
  .rd-left { grid-area: left; }
  .rd-left-t { margin: 0 0 4px; font-size: var(--text-small); color: var(--fg-muted); display: inline-flex; align-items: center; gap: 4px; }
  .rd-left ul { display: grid; grid-template-columns: 1fr 1fr; gap: 0 24px; margin: 0; padding: 0; list-style: none; }
  .rd-todo { display: flex; align-items: center; gap: 10px; min-height: 40px; border-bottom: 1px solid var(--border-subtle); text-decoration: none; color: var(--fg); }
  .rd-todo:hover .rd-todo-n { text-decoration: underline; text-decoration-color: var(--border); text-underline-offset: 3px; }
  .rd-todo :global(.ic) { color: var(--fg-faint); flex: none; }
  .rd-todo-n { min-width: 0; }
  .rd-dot { width: 8px; height: 8px; border-radius: 50%; box-shadow: inset 0 0 0 1.5px var(--fg-muted); flex: none; }
  .rd-have { margin-left: auto; font-size: var(--text-small); white-space: nowrap; }
  .rd-foot { grid-area: foot; display: flex; gap: 8px; align-items: center; margin: 0; font-size: var(--text-small); color: var(--fg-muted); }

  .track { position: absolute; inset: 0; overflow-y: auto; padding: 16px 64px 16px 24px; }
  .grp { margin: 0 0 8px 2px; font-size: var(--text-small); font-weight: 500; color: var(--fg-muted); }
  .blks { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; margin-bottom: 18px; }
  .blk { position: relative; display: flex; flex-direction: column; align-items: flex-start; gap: 6px; min-height: 80px; padding: 10px 30px 10px 12px; text-align: left;
    background: var(--bg-card); border: 1.5px dashed var(--border); border-radius: 10px; cursor: pointer; font: inherit; color: inherit; }
  .blk.is-met { background: var(--ok-soft); border: 1.5px solid var(--ok); }
  .blk.is-unknown { background: var(--bg-sunk); border-color: var(--border-subtle); }
  .blk.is-on { box-shadow: 0 0 0 3px var(--bg-sunk), 0 0 0 5px var(--fg); }
  .blk:hover { border-color: var(--fg-muted); }
  .blk.is-met:hover { border-color: var(--ok); }
  .blk-n { font: 600 13px/1.25 var(--font-sans); color: var(--fg-muted); font-variant-numeric: tabular-nums; }
  .blk.is-met .blk-n { color: var(--fg); }
  .blk-h { font-size: var(--text-caption, 12px); line-height: 1.3; color: var(--fg-muted); font-variant-numeric: tabular-nums; }
  .blk-w { position: absolute; right: 12px; bottom: 9px; font: 600 14px/1 var(--font-sans); color: var(--fg-faint); }
  .blk.is-met .blk-w { color: var(--ok); }

  .wait { display: flex; align-items: center; justify-content: center; gap: 10px; height: 100%; margin: 0; padding: 24px; font-size: var(--text-small); color: var(--fg-muted); }
  .pt { margin: 0 0 8px; font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); }
  .pst { margin: 0 0 8px; }
  .note { margin: 0 0 12px; font-size: var(--text-small); color: var(--fg-muted); }
  .why { margin: 12px 0 14px; font-size: var(--text-small); line-height: var(--text-small-lh); }
  .sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .err { max-width: none; }
  @media (width < 1024px) {
    .rd-card { grid-template-columns: 1fr; grid-template-areas: "fig" "steps" "left" "act" "foot"; padding: 16px; }
    .rd-act :global(.btn-wrap), .rd-act :global(.btn) { width: 100%; }
    .rd-left ul { grid-template-columns: 1fr; }
    .track { padding: 12px 52px 12px 12px; }
    .blks { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; margin-bottom: 14px; }
    .blk { min-height: 92px; }
  }
</style>
