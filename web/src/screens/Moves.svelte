<!--
  Unexpected moves (#/moves; tab=known|all, move=<signature>, reach=review). HANDOFF "Unexpected moves" and the
  prototype's js/screens/moves.js: things in the wallet that were not trades and may need a look (an approval, a send
  to a new address, an unknown program, tokens nobody asked for). The verdict, the card with how many need you, the
  dates as a strip with each move pinned to its day (tabs To look at, Known, All), the table and the detail panel.
  Shown on this page only: Tare sends no message about a move anywhere.
  Reads GET /api/wallets/{id}/moves (the report's dates; ?reach=review back to the first transaction read) and marks
  with POST /api/wallets/{id}/moves/{sig}/known (the server says when the reader may not: the sample wallet, a report
  they do not follow).
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import Stage, { type StageTool } from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import Strip from './moves/Strip.svelte';
  import MovePanel from './moves/MovePanel.svelte';
  import { ApiError } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { toast } from '../lib/toast.svelte';
  import { dateLong, dayMonth, num, plural, walletName, windowWords } from '../lib/format';
  import { periodRange } from './figures';
  import { clock, periodQuery, screenKey, stillReading, zoneName } from './wallet/data';
  import { getMoves, inTab, markMove, stateOf, type Move, type Moves, type Tab } from './moves/data';

  const q0 = router.route.query;
  let tab = $state<Tab>(q0.get('tab') === 'known' || q0.get('tab') === 'all' ? (q0.get('tab') as Tab) : 'look');
  let picked = $state<string | null>(q0.get('move'));
  let reach = $state(q0.get('reach') === 'review');
  let sheet = $state(false);
  $effect(() => { const q = { tab: tab === 'look' ? null : tab, move: picked, reach: reach ? 'review' : null }; untrack(() => router.setQuery(q)); });

  const wallet = $derived(session.wallet);
  // "you" for a wallet the person pasted or saved; "this wallet" on the sample and a share link (UI.who)
  const you = $derived(!!wallet?.yours && !wallet?.demo && !session.shared);
  const query = $derived([periodQuery(wallet, shell.period), reach ? 'reach=review' : ''].filter(Boolean).join('&'));

  let data = $state<Moves | null>(null);
  let err = $state<string | null>(null);
  let busy = $state(true);
  let reload = $state(0);
  $effect(() => {
    const w = session.wallet, q = query;
    void reload;
    if (!w) return;
    const ac = new AbortController();
    busy = true; err = null;
    getMoves(w.id, q, ac.signal).then((d) => { data = d; busy = false; })
      .catch((e) => { if ((e as Error).name === 'AbortError') return; busy = false; err = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.'; });
    return () => ac.abort();
  });
  const reading = $derived(stillReading(wallet));
  const view = $derived<'ready' | 'loading' | 'error'>(err && !data ? 'error' : reading || (busy && !data) ? 'loading' : 'ready');

  const all = $derived(data?.moves ?? []);
  const act = $derived(all.filter((m) => m.action && !m.known));
  const look = $derived(all.filter((m) => !m.known));
  const rows = $derived(all.filter((m) => inTab(m, tab)));
  const sel = $derived(all.find((m) => m.signature === picked) ?? null);
  const plainN = $derived((data?.days ?? []).reduce((a, d) => a + d.n, 0));
  /** the dates in view, as words */
  const dates = $derived(data ? windowWords(data.range.from, data.range.to) : wallet ? windowWords(wallet.window_from, wallet.window_to) : '');
  const when = $derived(dates ? (dates.includes(' to ') ? `from ${dates}` : `in ${dates}`) : '');
  const kicker = $derived([wallet ? walletName(wallet) : null, data && !reach ? periodRange(shell.period, data.range.from, data.range.to) : dates || null, 'Unexpected moves']);
  const yourWallet = $derived(you ? 'your wallet' : 'this wallet');

  // A link to one move (#/moves?move=…) opens its sheet on the phone once the moves are in (HANDOFF 5 Dec, item 19).
  let linked = false;
  $effect(() => {
    if (linked || !sel) return;
    linked = true;
    if (!matchMedia('(width >= 1024px)').matches) untrack(() => (sheet = true));
  });

  function pick(sig: string | null, via: 'pointer' | 'key' = 'pointer') {
    picked = sig;
    const m = all.find((x) => x.signature === sig);
    if (m && !inTab(m, tab)) tab = 'all';
    if (sig && via === 'pointer') sheet = true;
  }
  /** newest first, as the table lists them: step +1 goes to an older move */
  function step(d: number) {
    if (!rows.length) return;
    const i = sel ? rows.indexOf(sel) : d > 0 ? -1 : rows.length;
    pick(rows[Math.max(0, Math.min(rows.length - 1, i + d))].signature, 'key');
  }

  // ---- marking a move as known (M), and undoing the last mark (U) ---------------------------------------------
  let undo = $state<{ sig: string; was: boolean; title: string } | null>(null);
  let marking = $state(false);
  async function setKnown(m: Move, known: boolean, words: string) {
    const w = session.wallet;
    if (!w || !data?.can_mark || marking) return;
    marking = true;
    const before = data;
    data = { ...data, moves: data.moves.map((x) => (x.signature === m.signature ? { ...x, known } : x)) };
    try {
      data = await markMove(w.id, m.signature, known, query);
      toast(words);
    } catch (e) {
      data = before;
      toast(e instanceof ApiError ? e.message : 'Tare did not answer. Try again.');
    } finally {
      marking = false;
    }
  }
  function toggle(m: Move) {
    if (!data?.can_mark) { if (data?.read_only) toast(data.read_only); return; }
    undo = { sig: m.signature, was: m.known, title: m.title };
    setKnown(m, !m.known, `${m.known ? 'Back to look at' : 'Marked as known'}: ${m.title}. Press U to undo.`);
  }
  function undoLast() {
    const u = undo, m = u && all.find((x) => x.signature === u.sig);
    if (!u || !m) return;
    undo = null;
    setKnown(m, u.was, 'Undone.');
  }

  // ---- the card ----------------------------------------------------------------------------------------------
  const first = $derived(act[0] ?? look[0] ?? null);
  function lookFirst() {
    if (!first) return;
    if (tab === 'known') tab = 'look';
    pick(first.signature);
  }

  // ---- stage -------------------------------------------------------------------------------------------------
  const tabs = $derived([
    { key: 'look', label: 'To look at', n: look.length },
    { key: 'known', label: 'Known', n: all.length - look.length },
    { key: 'all', label: 'All', n: all.length },
  ]);
  const tools = $derived<StageTool[]>(view !== 'ready' ? [] : [
    { key: 'all', icon: 'eye', label: 'Show known moves too', keys: 'A', pressed: tab === 'all', onclick: () => (tab = tab === 'all' ? 'look' : 'all') },
  ]);

  // ---- table -------------------------------------------------------------------------------------------------
  const COLS = [
    { key: 'when', label: 'When', width: '116px', phoneWidth: '104px' },
    { key: 'what', label: 'What', width: '184px' },
    { key: 'words', label: 'What happened' },
    { key: 'state', label: 'State', width: '156px' },
  ];

  // ---- keys (in the tooltips, and in the keys sheet while this page is open) ----------------------------------
  $effect(() => addKeys('Unexpected moves', [
    { label: 'Next or previous move', keys: ['j', 'k'] },
    { label: 'Mark as known, or move back', keys: ['m'] },
    { label: 'Undo the last mark', keys: ['u'] },
    { label: 'All moves or to look at', keys: ['a'] },
    { label: 'To look at, known, all', keys: ['1'] },
    { label: 'Clear the move', keys: ['esc'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    if ((e.target as HTMLElement)?.closest('[role="grid"], table')) return; // the table moves its own cursor
    const k = e.key;
    if (k === 'j' || k === 'ArrowDown' || k === 'ArrowLeft') { step(1); e.preventDefault(); }
    else if (k === 'k' || k === 'ArrowUp' || k === 'ArrowRight') { step(-1); e.preventDefault(); }
    else if ((k === 'm' || k === 'M') && sel) toggle(sel);
    else if (k === 'u' || k === 'U') undoLast();
    else if (k === 'a' || k === 'A') tab = tab === 'all' ? 'look' : 'all';
    else if (k === '1') tab = 'look';
    else if (k === '2') tab = 'known';
    else if (k === '3') tab = 'all';
    else if (k === 'Escape') { picked = null; sheet = false; }
  }
</script>

<svelte:window onkeydown={onkey} />

{#snippet panel()}
  <DetailPanel kind={sel ? clock(sel.at) : dates || 'Moves'} bind:open={sheet} onclose={() => (sheet = false)}>
    <MovePanel {view} {data} {sel} error={err} {when} {you} busy={marking} onpick={(s) => pick(s)} ontoggle={toggle} onretry={() => (reload += 1)} />
  </DetailPanel>
{/snippet}

<Page aside={panel}>
  {#snippet lede()}
    <Lede {kicker} meta={`Moves are things in ${yourWallet} that were not trades. Tare shows them on this page only and sends no alerts.`}>
      {#if view === 'loading'}Reading the rest of {yourWallet}.{#if wallet && wallet.txs_total > 0}{' '}<Fig value={wallet.txs_read} d={0} /> of <Fig value={wallet.txs_total} d={0} /> transactions read.{/if}
      {:else if view === 'error'}{err}
      {:else if act.length === 1}<Fig>One thing</Fig> needs a look: {act[0].short}.
      {:else if act.length > 1 && act.length <= 3}<Fig>{act.length} things</Fig> need a look: {act.map((m, i) => (i ? (i === act.length - 1 ? ', and ' : ', ') : '') + m.short).join('')}.
      {:else if act.length > 3}<Fig>{num(act.length)} things</Fig> need a look. The newest: {act[0].short}, on {dayMonth(act[0].at)}.
      {:else if look.length}Nothing urgent. <Fig>{num(look.length)}</Fig> {look.length === 1 ? 'move is' : 'moves are'} probably harmless but worth knowing about.
      {:else if all.length}Nothing left to look at. Every move here is marked as known.
      {:else}Nothing unexpected {when}. Everything in {yourWallet} was a trade or something Tare can explain.{/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    <section class="card hero" aria-label="Moves to look at" aria-busy={view === 'loading'}>
      <div class="read">
        {#if view === 'loading'}
          <span class="fig-l"><span class="ring" role="img" aria-label="Still reading"></span></span>
          <p class="sub">Moves show once {yourWallet}’s transactions are read.</p>
        {:else if view === 'error'}
          <p class="sub">Tare could not list the moves. Nothing is called safe because it was not read.</p>
        {:else}
          <span class="fig-l"><span class="fig-v">{num(act.length)}</span><span class="fig-u">{act.length === 1 ? 'needs you' : 'need you'}</span></span>
          <p class="sub"><span>{num(look.length - act.length)} probably harmless</span><span>{num(all.length - look.length)} marked as known</span></p>
        {/if}
      </div>
      <div class="act">
        {#if view === 'error'}<Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button>
        {:else if view === 'ready' && first}<Button variant="primary" glyph="arrow-right" onclick={lookFirst}>{first.kind === 'approval' && !first.known ? 'Look at the open permission' : 'Look at it'}</Button>
        {:else}<Button variant={view === 'loading' ? 'neutral' : 'primary'} href="#/review">See the review</Button>{/if}
      </div>
      {#if view === 'ready' && data}
        <p class="meta">
          Tare looked at {plural(data.read.txs, 'transaction')}{data.read.from && data.read.to ? `, from ${dateLong(data.read.from)} to ${dateLong(data.read.to)},` : ''} and lists the moves {when}.
          {#if !reach && data.earlier > 0}<button class="lnk" type="button" onclick={() => (reach = true)}>Show {plural(data.earlier, 'earlier move')} too</button>
          {:else if reach}<button class="lnk" type="button" onclick={() => (reach = false)}>Show only the report’s dates</button>{/if}
        </p>
      {/if}
    </section>
  {/snippet}

  <Stage label="The dates, with flagged moves" {tabs} bind:tab={() => tab, (k) => (tab = k as Tab)} {tools}
    hint={view === 'ready' && rows.length && !picked ? 'Click a pin to see that move' : undefined}
    step={{ label: view !== 'ready' || !rows.length ? null : sel && rows.includes(sel) ? `Move ${rows.length - rows.indexOf(sel)} of ${rows.length}` : plural(rows.length, 'move'), noun: 'move', prev: () => step(1), next: () => step(-1) }}>
    {#snippet children()}
      {#if view === 'error'}
        <div class="pad"><div class="err"><p class="err-t"><Icon name="circle-alert" size={16} />Tare could not list the moves</p><p>{err}</p><Button variant="neutral" glyph="rotate-cw" onclick={() => (reload += 1)}>Try again</Button></div></div>
      {:else if view === 'loading' || !data}
        <p class="wait">Days fill in as {yourWallet}’s transactions are read.<span class="ring" role="img" aria-label="Still reading"></span></p>
      {:else}
        <Strip moves={rows} days={data.days} from={data.range.from} to={data.range.to} {picked} onpick={(s) => pick(s)}
          empty={tab === 'known' ? 'No move is marked as known yet.' : 'Nothing left to look at.'} />
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if view === 'loading'}Days fill in as the transactions are read.
      {:else if view === 'ready'}Grey bars: the <Fig value={plainN} d={0} /> transactions {when} that were not trades. Pins: the moves worth a look.{/if}
    {/snippet}
  </Stage>

  <Table title="Flagged moves" meta={view === 'ready' && rows.length ? `Newest first, times in your time zone (${zoneName()})` : undefined} label="Flagged moves" columns={COLS}
    rows={view === 'ready' ? rows : []} rowKey={(r) => r.signature} selected={picked} hideOnPhone={["words", "state"]} page={50} noun="move" fixed
    empty={view === 'loading' ? 'Moves show once the transactions are read.' : view === 'error' ? 'Tare could not list the moves.' : tab === 'known' ? 'No move is marked as known yet.' : `Nothing to look at ${when}.`}
    onselect={(r, via) => pick(r.signature, via)} onopen={(r) => pick(r.signature)}>
    {#snippet cell(c, r)}
      {#if c.key === 'when'}{clock(r.at)}
      {:else if c.key === 'what'}{r.title}
      {:else if c.key === 'words'}{r.words}
      {:else if c.key === 'state'}{@const st = stateOf(r)}<StateChip tone={st.tone} icon={st.icon}>{st.word}</StateChip>{/if}
    {/snippet}
    {#snippet foot()}{#if view === 'ready' && all.length}<span>Click a move to see what it was.</span> <span>Other addresses are shown as short codes.</span>{/if}{/snippet}
  </Table>
</Page>

<style>
  .hero { padding: 20px var(--space-card); display: grid; grid-template-columns: 1fr auto; grid-template-areas: "read act" "meta meta"; gap: 12px 24px; align-items: center; }
  .read { grid-area: read; min-width: 0; }
  .act { grid-area: act; }
  .meta { grid-area: meta; margin: 0; padding-top: 12px; border-top: 1px solid var(--border-subtle); font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); }
  .meta .lnk { font: inherit; background: none; padding: 0; cursor: pointer; margin-left: 4px; }
  .fig-l { display: inline-flex; align-items: baseline; gap: 8px; }
  .fig-v { font: 600 var(--text-hero) var(--font-sans); line-height: 1.1; letter-spacing: -0.025em; color: var(--tare-ink); font-variant-numeric: tabular-nums; }
  .fig-u { font-size: 18px; color: var(--fg-muted); }
  .sub { display: flex; flex-wrap: wrap; gap: 4px 16px; margin: 6px 0 0; font-size: var(--text-small); color: var(--fg-muted); }
  .wait { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; gap: 10px; margin: 0; padding: 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .pad { padding: 24px; }
  @media (width < 1024px) {
    .hero { padding: 16px; grid-template-columns: 1fr; grid-template-areas: "read" "act" "meta"; }
    .fig-v { font-size: 36px; }
    .act :global(.btn-wrap), .act :global(.btn) { width: 100%; }
  }
</style>
