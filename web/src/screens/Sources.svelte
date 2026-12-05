<!--
  Where the data comes from (#/sources?tab=checks&pick=), HANDOFF sections 3 and 5; prototype js/screens/sources.js;
  frame FR24. Every price comes from CoinGecko, every trade from the wallet's own record on Solana, and the report in
  view is checked against CoinGecko's own records. Users never see call counts, credits, hosts or versions here.
  Reads GET /api/sources (sources[] name, kind, provides, last_read, ok; cross_check, pnl_check; data_label) and, for
  the report in view, GET /api/wallets/{id}/cross-check and GET /api/wallets/{id}/pnl-check.
  States: loading, ready, a source not answering, a check not run (pending, not in the recording, unavailable), no
  report in view, error. Keys: 1 and 2 the views, J and K the next or previous part, Esc clears the pick.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import Stage from '../lib/components/Stage.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import Tip from '../lib/components/Tip.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import HelpMark from '../lib/components/HelpMark.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import CheckScale from './sources/CheckScale.svelte';
  import { kindOf, plainName, readAt, type Cross, type PnlCheck, type Sources } from './sources/model';
  import { api, ApiError, seg } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { dayMonth, num, plural, short, usd } from '../lib/format';

  const phone = new MediaQuery('(width < 1024px)', false);

  let src = $state<Sources | null>(null);
  let srcErr = $state<string | null>(null);
  let cross = $state<Cross | null>(null);
  let pnl = $state<PnlCheck | null>(null);
  let checksErr = $state<string | null>(null);
  let n = $state(0); // bumps on Try again

  $effect(() => {
    void n;
    const ctl = new AbortController();
    srcErr = null;
    api.get<Sources>('/api/sources', { signal: ctl.signal })
      .then((s) => { src = s; })
      .catch((e) => { if ((e as Error).name !== 'AbortError') srcErr = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.'; });
    return () => ctl.abort();
  });
  const walletId = $derived(session.wallet?.id ?? null);
  $effect(() => {
    void n;
    const id = walletId;
    cross = null; pnl = null; checksErr = null;
    if (!id) return;
    const ctl = new AbortController();
    Promise.all([
      api.get<Cross>(`/api/wallets/${seg(id)}/cross-check`, { signal: ctl.signal }),
      api.get<PnlCheck>(`/api/wallets/${seg(id)}/pnl-check`, { signal: ctl.signal }),
    ]).then(([c, p]) => { cross = c; pnl = p; })
      .catch((e) => { if ((e as Error).name !== 'AbortError') checksErr = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.'; });
    return () => ctl.abort();
  });

  const cg = $derived(src?.sources.find((s) => s.kind === 'coingecko') ?? null);
  const rpc = $derived(src?.sources.find((s) => s.kind === 'rpc') ?? null);
  const down = $derived(src?.sources.filter((s) => !s.ok) ?? []);
  const crossDone = $derived(cross?.status === 'done');
  const pnlDone = $derived(pnl?.status === 'done');
  const crossTone = $derived(!crossDone ? 'muted' : (cross!.agree_pct ?? 0) >= 95 ? 'ok' : 'warning');
  const pnlTone = $derived(!pnlDone ? 'muted' : (pnl!.totals?.marked ?? 0) === 0 && (pnl!.totals?.tokens ?? 0) > 0 ? 'ok' : 'warning');
  const toneWord = (t: string) => (t === 'ok' ? 'Close match' : t === 'warning' ? 'Worth a look' : 'Not checked');

  // ---- views and the pick ---------------------------------------------------------------------------------------------
  type Part = { key: string; tab: 'sources' | 'checks' };
  const parts = $derived<Part[]>([
    ...(src?.sources ?? []).map((s) => ({ key: `src:${s.kind}`, tab: 'sources' as const })),
    { key: 'check:trades', tab: 'checks' }, { key: 'check:profit', tab: 'checks' },
  ]);
  let tab = $state(router.route.query.get('tab') === 'checks' ? 'checks' : 'sources');
  // The stepper names what it steps: the picked source or check and its place, or how many there are.
  const partName = (k: string) => (k === 'check:trades' ? 'Trades check' : k === 'check:profit' ? 'Profit check' : plainName(src?.sources.find((s) => `src:${s.kind}` === k)?.name ?? 'Source'));
  const stepLabel = $derived.by(() => {
    const i = pick ? parts.findIndex((p) => p.key === pick) : -1;
    return i >= 0 ? `${partName(parts[i].key)}, ${i + 1} of ${parts.length}` : (() => { const c = parts.filter((p) => p.key.startsWith('check:')).length, s = parts.length - c; return `${plural(s, 'source')}, ${plural(c, 'cross-check')}`; })();
  });
  let pick = $state<string | null>(router.route.query.get('pick'));
  let sheet = $state(false);
  $effect(() => { const t = tab, p = pick; untrack(() => router.setQuery({ tab: t === 'sources' ? null : t, pick: p })); });
  function choose(k: string | null, open = false) {
    pick = k;
    const p = parts.find((x) => x.key === k);
    if (p && p.tab !== tab) tab = p.tab;
    if (open && phone.current && k) sheet = true;
  }
  function move(d: number) {
    const i = pick ? parts.findIndex((p) => p.key === pick) : d > 0 ? -1 : parts.length;
    const j = Math.min(parts.length - 1, Math.max(0, i + d));
    if (parts[j]) choose(parts[j].key);
  }
  const picked = $derived(pick?.startsWith('src:') ? src?.sources.find((s) => `src:${s.kind}` === pick) ?? null : null);

  let gAt = 0;
  function onkey(e: KeyboardEvent) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || ui.blocking > 0) return;
    const t = e.target as HTMLElement | null;
    if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable)) return;
    const k = e.key.toLowerCase();
    if (performance.now() - gAt < 1200) { gAt = 0; return; }
    if (k === 'g') { gAt = performance.now(); return; }
    if (k === 'j') { move(1); e.preventDefault(); }
    else if (k === 'k') { move(-1); e.preventDefault(); }
    else if (k === '1') { tab = 'sources'; e.preventDefault(); }
    else if (k === '2') { tab = 'checks'; e.preventDefault(); }
    else if (e.key === 'Escape' && pick) { pick = null; sheet = false; }
  }
  const signed = (v: number | null | undefined) => (v == null ? '' : `${v < 0 ? '' : '+'}${usd(v, 2)}`);
</script>

<svelte:window onkeydown={onkey} />

<Page>
  {#snippet lede()}
    <Lede kicker={[session.wallet?.label ?? (session.wallet ? short(session.wallet.address) : null), 'Where the data comes from']}
      meta={src?.data_label ? (session.replay ? `Sample data, ${src.data_label.charAt(0).toLowerCase()}${src.data_label.slice(1)}.` : `${src.data_label}.`) : cg?.last_read ? `Last read ${readAt(cg.last_read)}.` : undefined}>
      {#if srcErr}Tare could not say where its data comes from just now.
      {:else if !src}Checking where your numbers come from.
      {:else if down.length}{plainName(down[0].name)} is not answering right now. Numbers already shown stay; new ones wait for it.
      {:else}
        {#if cg}Every price comes from {plainName(cg.name)}.{/if}
        {#if rpc}Every trade comes from your wallet's own record on {plainName(rpc.name)}.{/if}
      {/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    {#if srcErr}
      <div class="err" role="alert">
        <p class="err-t"><Icon name="circle-alert" size={16} />No answer about the sources</p>
        <p>{srcErr}</p>
        <Button variant="neutral" glyph="rotate-cw" onclick={() => n++}>Try again</Button>
      </div>
    {:else}
      <section class="hero card" aria-label="How well Tare and CoinGecko agree">
        <div class="hero-read">
          {#if crossDone && cross}
            {@const more = cross.only_coingecko_count ?? 0}
            <span class="hero-fig"><span class="fig-v">{num(cross.both)}</span></span>
            <span class="hero-sub">Tare found {plural(cross.found_by_tare ?? 0, 'trade')} in this wallet. CoinGecko lists {cross.both === (cross.found_by_tare ?? 0) ? `all ${num(cross.both)}` : `${num(cross.both)} of them`}{more > 0 ? `, and ${num(more)} more that Tare did not find` : ''}.</span>
            <span class="hero-cg"><CoinGeckoAttribution variant="compact" /></span>
          {:else if cross}
            <span class="hero-fig none">Not checked</span>
            <span class="hero-sub">{cross.words}</span>
          {:else if !walletId && session.loaded}
            <span class="hero-fig none">No report</span>
            <span class="hero-sub">Check a wallet to compare its trades with CoinGecko's records.</span>
          {:else if checksErr}
            <span class="hero-fig none">Not known</span><span class="hero-sub">{checksErr}</span>
          {:else}
            <span class="hero-fig"><span class="ring big" role="img" aria-label="Not known yet"></span></span>
            <span class="hero-sub">trades to check</span>
          {/if}
        </div>
        <div class="hero-act"><Button variant="primary" glyph="arrow-right" href="#/guide">How Tare checks a price</Button></div>
      </section>
    {/if}
  {/snippet}

  <Stage label="Where the data comes from" tabs={[{ key: 'sources', label: 'Where each number comes from' }, { key: 'checks', label: 'Checked against CoinGecko' }]}
    bind:tab height={phone.current ? (tab === 'sources' ? '470px' : '640px') : '330px'}
    tools={[{ key: 'x', label: tab === 'sources' ? 'Show the checks' : 'Show the sources', icon: 'git-compare', keys: '1 2', onclick: () => (tab = tab === 'sources' ? 'checks' : 'sources') }]}
    step={{ label: stepLabel, noun: 'source or check', prev: () => move(-1), next: () => move(1) }}>
    {#snippet children({ tab: t })}
      <div class="sv">
        {#if t === 'sources'}
          {#if !src}<p class="sv-empty">{srcErr ? 'Nothing to show until Tare answers.' : 'Reading the sources.'}</p>{/if}
          {#each src?.sources ?? [] as s (s.kind)}
            {@const k = kindOf(s.kind)}
            <button type="button" class="blk-card" class:on={pick === `src:${s.kind}`} aria-pressed={pick === `src:${s.kind}`} onclick={() => choose(pick === `src:${s.kind}` ? null : `src:${s.kind}`, true)}>
              <span class="bc-h"><span class="bc-ic"><Icon name={k.icon} size={18} /></span><span class="bc-t">{k.what}, from {plainName(s.name)}</span></span>
              <span class="bc-s">{s.provides}</span>
              <span class="bc-f">
                {#if s.ok}<StateChip tone="ok" help="Answering">Working</StateChip>{:else}<StateChip tone="danger">Not working</StateChip>{/if}
                <span class="muted">Last read {readAt(s.last_read)}</span>
              </span>
              {#if s.kind === 'coingecko'}<span class="bc-cg">Data by CoinGecko API</span>{/if}
            </button>
          {/each}
        {:else}
          <button type="button" class="blk-card" class:on={pick === 'check:trades'} aria-pressed={pick === 'check:trades'} onclick={() => choose(pick === 'check:trades' ? null : 'check:trades', true)}>
            <span class="bc-q">Does CoinGecko see the same trades? <StateChip tone={crossTone}>{toneWord(crossTone)}</StateChip></span>
            {#if crossDone && cross}
              <span class="bc-big">{num(cross.both)} of {num(cross.found_by_tare)} trades</span>
              <CheckScale tare={cross.found_by_tare ?? 0} coingecko={cross.found_by_coingecko ?? 0} label="Trades found" />
            {:else}
              <span class="bc-s">{cross?.words ?? (walletId ? 'Reading the check.' : 'No report in view.')}</span>
            {/if}
          </button>
          <button type="button" class="blk-card" class:on={pick === 'check:profit'} aria-pressed={pick === 'check:profit'} onclick={() => choose(pick === 'check:profit' ? null : 'check:profit', true)}>
            <span class="bc-q">Does CoinGecko get the same profit? <StateChip tone={pnlTone}>{toneWord(pnlTone)}</StateChip></span>
            {#if pnlDone && pnl?.totals}
              <span class="bc-big">{pnl.totals.gap_pct == null ? 'Not comparable' : `${num(pnl.totals.gap_pct, 1)}% apart`}</span>
              <span class="bc-s">{pnl.words}</span>
              {#if pnl.totals.tokens > 0}<CheckScale tare={pnl.totals.tare_realised_usd} coingecko={pnl.totals.coingecko_realised_usd} d={0} label="Made on what was sold, in dollars" />{/if}
            {:else}
              <span class="bc-s">{pnl?.words ?? (walletId ? 'Reading the check.' : 'No report in view.')}</span>
            {/if}
          </button>
        {/if}
      </div>
    {/snippet}
    {#snippet caption()}
      {tab === 'sources' ? 'Pick a source to see what it gives and when it was last read. ' : "Tare's numbers for this wallet next to CoinGecko's own. "}<CoinGeckoAttribution variant="compact" />
    {/snippet}
  </Stage>

  {#snippet aside()}
    <DetailPanel kind={picked ? kindOf(picked.kind).what : pick?.startsWith('check:') ? 'Checked against CoinGecko' : 'Sources'} bind:open={sheet}>
      {#if picked}
        <h2 class="slip-t">{plainName(picked.name)}</h2>
        <p class="ink">{picked.provides}</p>
        <dl class="rows">
          <div class="rows-r"><dt>State<HelpMark label="State" kind="figure" /></dt><dd>{#if picked.ok}<StateChip tone="ok" help="Answering">Working</StateChip>{:else}<StateChip tone="danger">Not working</StateChip>{/if}</dd></div>
          <div class="rows-r"><dt>Last read<HelpMark label="Last read" kind="figure" /></dt><dd>{readAt(picked.last_read)}</dd></div>
          {#if src?.data_label}<div class="rows-r"><dt>Data<HelpMark label="Data" kind="figure" /></dt><dd>{src.data_label}</dd></div>{/if}
        </dl>
        {#if picked.kind === 'coingecko'}<p class="note">{src?.cross_check.reason} {src?.pnl_check.reason}</p>{/if}
      {:else if pick === 'check:trades'}
        <h2 class="slip-t">Does CoinGecko see the same trades?<HelpMark label="Does CoinGecko see the same trades?" kind="heading" /></h2>
        {#if cross}
          <p class="ink">{cross.words}</p>
          {#if crossDone}
            <dl class="rows">
              <div class="rows-r"><dt>Found by Tare<HelpMark label="Found by Tare" kind="figure" /></dt><dd class="fig">{num(cross.found_by_tare)}</dd></div>
              <div class="rows-r"><dt>Found by CoinGecko<HelpMark label="Found by CoinGecko" kind="figure" /></dt><dd class="fig">{num(cross.found_by_coingecko)}</dd></div>
              <div class="rows-r"><dt>In both<HelpMark label="In both" kind="figure" /></dt><dd class="fig">{num(cross.both)}</dd></div>
              <div class="rows-r is-total"><dt>Agree<HelpMark label="Agree" kind="figure" /></dt><dd class="fig">{num(cross.agree_pct, 1)}%</dd></div>
            </dl>
            {#if cross.only_tare?.length}
              <Disclosure summary="The {plural(cross.only_tare.length, 'trade')} only Tare found">
                <ul class="sigs">{#each cross.only_tare as r (r.signature)}<li><a class="mono lnk" href="#/costs?swap={encodeURIComponent(r.signature)}">{short(r.signature)}</a><span class="muted">{dayMonth(r.at)}, {r.detail}</span></li>{/each}</ul>
              </Disclosure>
            {/if}
            {#if cross.only_coingecko?.length}
              <Disclosure summary="The {plural(cross.only_coingecko.length, 'trade')} only CoinGecko lists">
                <ul class="sigs">{#each cross.only_coingecko as r (r.signature)}<li><span class="mono" title={r.signature}>{short(r.signature)}</span><span class="muted">{dayMonth(r.at)}, {r.detail}</span></li>{/each}</ul>
              </Disclosure>
            {/if}
          {/if}
          <p class="note">{cross.note}{cross.checked_at ? ` Checked ${readAt(cross.checked_at)}.` : ''}</p>
        {/if}
      {:else if pick === 'check:profit'}
        <h2 class="slip-t">Does CoinGecko get the same profit?<HelpMark label="Does CoinGecko get the same profit?" kind="heading" /></h2>
        {#if pnl}
          <p class="ink">{pnl.words}</p>
          {#if pnlDone && pnl.totals}
            <dl class="rows">
              <div class="rows-r"><dt>Tokens compared<HelpMark label="Tokens compared" kind="figure" /></dt><dd class="fig">{num(pnl.totals.tokens)}</dd></div>
              <div class="rows-r"><dt>Tare's number<HelpMark label="Tare's number" kind="figure" /></dt><dd class="fig">{signed(pnl.totals.tare_realised_usd)}</dd></div>
              <div class="rows-r"><dt>CoinGecko's number<HelpMark label="CoinGecko's number" kind="figure" /></dt><dd class="fig">{signed(pnl.totals.coingecko_realised_usd)}</dd></div>
              <div class="rows-r is-total"><dt>Tokens worth a look<HelpMark label="Tokens worth a look" kind="figure" /></dt><dd class="fig">{num(pnl.totals.marked)}</dd></div>
            </dl>
            {#if pnl.tokens?.length}
              <Disclosure summary="Each token ({pnl.tokens.length})">
                <ul class="toks">
                  {#each pnl.tokens as t (t.mint)}
                    <li>
                      <span class="tk-h"><span class:mono={!t.symbol}>{t.symbol ?? short(t.mint)}</span>
                        {#if t.comparable}{#if t.marked}<StateChip tone="warning">Worth a look</StateChip>{:else}<StateChip tone="ok">Close match</StateChip>{/if}{:else}<StateChip tone="muted">Not compared</StateChip>{/if}</span>
                      {#if t.comparable}<span class="muted">Tare {signed(t.tare_realised_usd)}, CoinGecko {signed(t.coingecko_realised_usd)}</span>{:else}<span class="muted">{t.why}</span>{/if}
                    </li>
                  {/each}
                </ul>
              </Disclosure>
            {/if}
          {/if}
          <p class="note">{pnl.note}</p>
        {/if}
      {:else}
        <h2 class="slip-t">Where your numbers come from<HelpMark label="Where your numbers come from" kind="heading" /></h2>
        {#each src?.sources ?? [] as s (s.kind)}
          <div class="blk"><p class="lab"><b>{kindOf(s.kind).what}</b><span class="muted">{plainName(s.name)}</span></p><p class="ink">{s.provides}</p></div>
        {/each}
        <div class="blk"><Tip>Tare reads what is already public. Tare never holds your key. Trades you choose to place are approved in your own wallet.</Tip></div>
        <Disclosure summary="How fresh is it?">
          <dl class="rows">
            {#each src?.sources ?? [] as s (s.kind)}<div class="rows-r"><dt>{kindOf(s.kind).what}, last read<HelpMark label="{kindOf(s.kind).what}, last read" kind="figure" /></dt><dd>{readAt(s.last_read)}</dd></div>{/each}
            {#if src?.data_label}<div class="rows-r"><dt>Data<HelpMark label="Data" kind="figure" /></dt><dd>{src.data_label}</dd></div>{/if}
          </dl>
        </Disclosure>
      {/if}
      <p class="note attr"><CoinGeckoAttribution variant="compact" /></p>
    </DetailPanel>
  {/snippet}
</Page>

<style>
  .hero { padding: var(--space-card); display: flex; align-items: center; gap: 16px; }
  .hero-read { display: flex; align-items: baseline; gap: 8px 16px; flex-wrap: wrap; flex: 1; min-width: 0; }
  .hero-fig { font: 600 var(--text-hero)/var(--text-hero-lh) var(--font-sans); letter-spacing: var(--tracking-hero); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .hero-fig.none { color: var(--fg-muted); font-size: var(--text-title); line-height: var(--text-title-lh); }
  .ring.big { width: 24px; height: 24px; border-width: 3px; }
  .hero-sub { font-size: var(--text-small); color: var(--fg-muted); }
  .hero-cg { font-size: var(--text-small); }
  .hero-act { flex: none; }
  .sv { position: absolute; inset: 0; display: grid; grid-template-columns: 1fr 1fr; gap: 16px; padding: 16px 64px 16px 16px; overflow: auto; align-content: start; }
  .sv-empty { grid-column: 1 / -1; color: var(--fg-muted); font-size: var(--text-small); margin: 40px auto; }
  .blk-card { display: flex; flex-direction: column; gap: 10px; min-width: 0; text-align: left; padding: 16px; border-radius: var(--radius-md); background: var(--bg-card); border: 1px solid var(--border-subtle); color: var(--fg); cursor: pointer; font: inherit; }
  .blk-card:hover { border-color: var(--border); }
  .blk-card.on { box-shadow: inset 3px 0 0 var(--tare), 0 0 0 1px var(--border); }
  .bc-h { display: flex; align-items: center; gap: 10px; }
  .bc-ic { width: 36px; height: 36px; border-radius: var(--radius-sm); background: var(--bg-sunk); display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .bc-t { font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); }
  .bc-q { font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; }
  .bc-big { font: 600 var(--text-title)/var(--text-title-lh) var(--font-sans); font-variant-numeric: tabular-nums; }
  .bc-s { font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); }
  .bc-f { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; font-size: var(--text-small); padding-top: 10px; border-top: 1px solid var(--border-subtle); }
  .bc-cg { font-size: var(--text-caption); color: var(--fg-muted); }
  .slip-t { font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); margin: 0 0 12px; padding-bottom: 12px; border-bottom: 1px solid var(--border-subtle); }
  .ink { margin: 0 0 12px; }
  .blk { margin: 0 0 14px; }
  .lab { display: flex; justify-content: space-between; margin: 0 0 4px; font-size: var(--text-small); }
  .attr { margin: 12px 0 0; }
  .sigs, .toks { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; font-size: var(--text-small); }
  .sigs li, .toks li { display: flex; flex-direction: column; gap: 2px; }
  .tk-h { display: flex; justify-content: space-between; align-items: center; gap: 8px; font-weight: 500; }
  @media (width < 1024px) {
    .hero { flex-direction: column; align-items: stretch; }
    .hero-read { flex-direction: column; align-items: flex-start; gap: 4px; }
    .hero-act :global(.btn-wrap), .hero-act :global(.btn) { width: 100%; }
    .sv { grid-template-columns: 1fr; padding: 12px 56px 12px 12px; }
  }
</style>
