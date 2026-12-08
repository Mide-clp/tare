<!--
  Check a token (#/safety/{symbol or mint}; check=<id>, tab=bad).
  First the verdict (Avoid, Be careful, No problems found; never "safe") and the reasons in plain words.
  Then the checks as squares, grouped by the question a person asks, and the table of all checks.
  The detail panel shows the picked check, or the token with the picker when nothing is picked.
  Reads GET /api/token-check/{mint} (core/internal/api/tokencheck.go).
  For the picker, and to read a symbol in the address, reads GET /api/wallets/{id}/summary (pnl_by_token)
  of the wallet in view. A pasted token address also works.
  States: checking, the answer, Tare could not check it (try again), a limit, and an address that is no token.
-->
<script lang="ts">
  import Credit from '../lib/components/Credit.svelte';
  import PlanTabs from '../lib/components/PlanTabs.svelte';
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Stage, { type StageTool } from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import VerdictCard from './safety/VerdictCard.svelte';
  import CheckStrip from './safety/CheckStrip.svelte';
  import CheckPanel from './safety/CheckPanel.svelte';
  import FirstCheck from './safety/FirstCheck.svelte';
  import { addressKind } from '../lib/api';
  import { api, seg } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { addKeys } from '../lib/keys.svelte';
  import { short } from '../lib/format';
  import { screenKey, symOf } from './wallet/data';
  import { GLYPH, TONE, checkedWords, getCheck, looksLikeMint, troubleOf, type Check, type Reply, type Trouble } from './safety/model';

  // ---- the wallet tokens, for the picker and to read a symbol in the address -----------------------------------
  type PnlToken = { mint: string | null; symbol: string | null; bought_sol: number; sold_sol: number };
  let tokens = $state<{ mint: string; label: string }[]>([]);
  let tokensDone = $state(false);
  $effect(() => {
    const id = session.wallet?.id;
    if (!id) { if (session.loaded && !session.wallets.length) tokensDone = true; return; }
    const ac = new AbortController();
    api.get<{ pnl_by_token: PnlToken[] | null }>(`/api/wallets/${seg(id)}/summary`, { signal: ac.signal })
      .then((s) => {
        tokens = (s.pnl_by_token ?? []).filter((t): t is PnlToken & { mint: string } => !!t.mint)
          .sort((a, b) => (b.bought_sol + b.sold_sol) - (a.bought_sol + a.sold_sol))
          .map((t) => ({ mint: t.mint, label: symOf(t) }));
        tokensDone = true;
      })
      .catch((e) => { if ((e as Error).name !== 'AbortError') { tokens = []; tokensDone = true; } });
    return () => ac.abort();
  });

  // ---- which token: the symbol or mint in the address; else the most traded token of the wallet -----------------
  const arg = $derived(decodeURIComponent(router.route.params[0] ?? '').trim());
  const mint = $derived.by<string | null | ''>(() => {
    if (arg && looksLikeMint(arg)) return arg;
    if (!tokensDone) return null; // the wallet tokens are still loading
    if (!arg) return tokens[0]?.mint ?? '';
    const bySym = tokens.filter((t) => t.label.toLowerCase() === arg.toLowerCase());
    return bySym[0]?.mint ?? '';
  });

  // ---- the check ------------------------------------------------------------------------------------------------
  let reply = $state<Reply | null>(null);
  let trouble = $state<Trouble | null>(null);
  let busy = $state(false);
  let reload = $state(0);
  $effect(() => {
    const m = mint;
    void reload;
    if (m == null || m === '') { reply = null; trouble = null; busy = false; return; }
    const ac = new AbortController();
    busy = true; trouble = null;
    untrack(() => { if (reply && reply.report.mint !== m) reply = null; });
    getCheck(m, ac.signal)
      .then((r) => { reply = r; busy = false; })
      .catch((e) => { if ((e as Error).name === 'AbortError') return; reply = null; busy = false; trouble = troubleOf(e); });
    return () => ac.abort();
  });
  const rep = $derived(reply?.report ?? null);
  const view = $derived<'loading' | 'ready' | 'trouble' | 'pick' | 'nosuch'>(
    rep && !busy ? 'ready' : busy || mint == null ? 'loading' : trouble ? 'trouble' : mint === '' && arg ? 'nosuch' : mint === '' ? 'pick' : 'loading');
  const sym = $derived(rep ? rep.symbol : tokens.find((t) => t.mint === mint)?.label ?? (arg && !looksLikeMint(arg) ? arg : mint ? short(mint) : 'this token'));

  // a wallet address in place of a token address: say so, with a link, and check nothing
  let asWallet = $state<string | null>(null);
  $effect(() => {
    const a = arg;
    asWallet = null;
    if (!a || !looksLikeMint(a)) return;
    let live = true;
    void addressKind(a).then((k) => { if (live && k === 'wallet') asWallet = a; });
    return () => { live = false; };
  });

  // ---- picking a token, a check and a tab ---------------------------------------------------------------------
  function pickToken(m: string) {
    const lb = tokens.find((t) => t.mint === m)?.label;
    const one = lb && !lb.includes('…') && tokens.filter((t) => t.label === lb).length === 1;
    picked = null;
    router.go(`#/safety/${encodeURIComponent(one ? lb! : m)}`);
  }
  const q0 = router.route.query;
  let picked = $state<string | null>(q0.get('check'));
  let tab = $state<string>(q0.get('tab') === 'bad' ? 'bad' : 'all');
  let sheet = $state(false);
  let pasteInput = $state<HTMLInputElement | null>(null);
  $effect(() => { const q = { check: picked, tab: tab === 'bad' ? 'bad' : null }; untrack(() => router.setQuery(q)); });

  const checks = $derived(rep?.checks ?? []);
  const problems = $derived(checks.filter((c) => c.result === 'failed' || c.result === 'warning'));
  const rows = $derived(tab === 'bad' ? problems : checks);
  const sel = $derived(checks.find((c) => c.id === picked) ?? null);
  const only = $derived(tab === 'bad' ? new Set(problems.map((c) => c.id)) : null);
  function pick(id: string | null, via: 'pointer' | 'key' = 'pointer') { picked = id; if (id && via === 'pointer') sheet = true; }
  function step(d: number) {
    if (!rows.length) return;
    const i = sel ? rows.indexOf(sel) : d > 0 ? -1 : rows.length;
    pick(rows[Math.max(0, Math.min(rows.length - 1, i + d))].id, 'key');
  }
  function another() { picked = null; sheet = true; queueMicrotask(() => pasteInput?.focus()); }

  const tabs = $derived(rep ? [{ key: 'all', label: 'All', n: checks.length }, { key: 'bad', label: 'Problems', n: problems.length }] : []);
  const tools = $derived<StageTool[]>(view === 'ready' ? [{ key: 'again', icon: 'refresh-cw', label: 'Check again', keys: 'R', onclick: () => (reload += 1) }] : []);
  const groupName = (k: string) => rep?.groups.find((g) => g.key === k)?.name ?? '';
  const COLS = [
    { key: 'name', label: 'Check', width: 'minmax(200px, 1.1fr)', help: null },
    { key: 'result', label: 'Result', width: '128px' },
    { key: 'found', label: 'What was found', width: 'minmax(200px, 1.6fr)' },
    { key: 'group', label: 'Question', width: '156px', help: null },
  ];

  // ---- keys ------------------------------------------------------------------------------------------------------
  $effect(() => addKeys('Check a token', [
    { label: 'Next or previous check', keys: ['←', '→'] },
    { label: 'All checks, or the problems', keys: ['1', '2'] },
    { label: 'Check again', keys: ['r'] },
    { label: 'Clear the picked check', keys: ['esc'] },
  ]));
  function onkey(e: KeyboardEvent) {
    if (!screenKey(e, ui.blocking) || view !== 'ready') return;
    const k = e.key;
    if (k === 'ArrowRight' || k === 'ArrowDown') { step(1); e.preventDefault(); }
    else if (k === 'ArrowLeft' || k === 'ArrowUp') { step(-1); e.preventDefault(); }
    else if (k === '1') tab = 'all';
    else if (k === '2') tab = 'bad';
    else if (k === 'r' || k === 'R') reload += 1;
    else if (k === 'Escape') { picked = null; sheet = false; }
  }
  const kicker = $derived([sym, rep ? `Checked ${checkedWords(rep.checked_at)}` : view === 'loading' ? 'Checking now' : null]);
</script>

<svelte:window onkeydown={onkey} />

{#if view === 'pick' || asWallet}
<!-- first visit, or a wallet address in place of a token: one field, and what Tare checks -->
<Page>
  {#snippet lede()}
    <PlanTabs here="check" mint={null} />
    <Lede kicker={['Check a token']}>
      {#if asWallet}This is a wallet, not a token. <a class="lnk" href="#/review?paste={encodeURIComponent(asWallet)}">Check this wallet</a>
      {:else}Check a token before you buy it.{/if}
    </Lede>
  {/snippet}
  <FirstCheck {tokens} onpick={pickToken} />
</Page>
{:else}
<Page>
  {#snippet lede()}
    <PlanTabs here="check" mint={mint || null} />
    <Lede {kicker}>
      {#if view === 'ready' && rep}{rep.sentence}
      {:else if view === 'loading'}Checking {sym} now: its record on Solana and its pools on GeckoTerminal.
      {:else if view === 'trouble' && trouble}{trouble.message}
      {:else if view === 'nosuch'}{`This wallet has no token called ${arg}. Paste the token's address to check it.`}
      {:else}Paste a token address to see what Tare can check about it before you buy.
      {/if}
    </Lede>
  {/snippet}

  {#snippet top()}
    <VerdictCard rep={view === 'ready' ? rep : null} busy={view === 'loading'} hint={trouble?.kind === 'limit' ? 'Tokens already checked still open.' : !mint ? 'Pick or paste a token to check it.' : null}>
      {#snippet action()}
        {#if view === 'trouble' && trouble?.kind === 'error'}<Button variant="primary" glyph="rotate-cw" onclick={() => (reload += 1)}>Check {sym} again</Button>
        {:else if view !== 'loading' && mint}<Button variant="primary" glyph="search" onclick={another}>Check another token</Button>{/if}
      {/snippet}
    </VerdictCard>
  {/snippet}

  <Stage label="The checks" {tabs} bind:tab {tools}
    hint={view === 'ready' && !picked ? 'Click a square to see that check' : undefined}
    step={view === 'ready' ? { label: sel ? `Check ${checks.indexOf(sel) + 1} of ${checks.length}` : `${checks.length} checks`, prev: () => step(-1), next: () => step(1) } : undefined}>
    {#snippet children()}
      {#if view === 'ready' && rep}
        <CheckStrip groups={rep.groups} {checks} {picked} {only} onpick={(id) => pick(id)} />
      {:else if view === 'loading'}
        <CheckStrip groups={[{ key: 'sell', name: 'Can you sell it?' }, { key: 'holders', name: 'Who holds it?' }, { key: 'market', name: 'How does it trade?' }]} checks={null} picked={null} only={null} onpick={() => {}} />
      {:else}
        <p class="wait">{view === 'trouble' ? 'Tare could not read this token, so no check is shown as passed. Try again.' : 'Each check shows here as a square once a token is checked.'}</p>
      {/if}
    {/snippet}
    {#snippet caption()}
      {#if view === 'ready'}<span class="lg"><i class="sq is-pass"></i>Passed</span><span class="lg"><i class="sq is-warn"></i>Warning</span><span class="lg"><i class="sq is-fail"></i>Failed</span>{#if rep?.counts.not_known}<span class="lg"><i class="sq is-nr"></i>Not known</span>{/if}<Credit />
      {:else if view === 'loading'}A ring is a check still waiting for its answer.
      {:else}Green passed, amber is a warning, red failed. What Tare could not check is never counted as passed.{/if}
    {/snippet}
  </Stage>

  <Table title="Every check" meta={rep ? `${rep.ran} of ${rep.total} checked` : undefined} label="Every check on this token" columns={COLS} rows={view === 'ready' ? rows : []}
    rowKey={(r) => r.id} selected={picked} hideOnPhone={['found', 'group']} attribution={view === 'ready'} solana="Token record from Solana"
    empty={view === 'loading' ? 'The checks appear as they answer.' : tab === 'bad' && rep ? 'No check found a problem.' : `Tare has not checked ${sym}.`}
    onselect={(r, via) => pick(r.id, via)}>
    {#snippet cell(c, r)}
      {#if c.key === 'name'}{r.name}
      {:else if c.key === 'result'}<StateChip tone={TONE[r.result]} icon={GLYPH[r.result]}>{r.word}</StateChip>
      {:else if c.key === 'found'}<span class="muted">{r.found}</span>
      {:else if c.key === 'group'}{groupName(r.group)}{/if}
    {/snippet}
    {#snippet foot()}{view === 'ready' ? 'Click a row to see that check.' : ''}{/snippet}
  </Table>

  {#snippet aside()}
    <DetailPanel kind={sel ? 'The check' : 'The token'} bind:open={sheet} onclose={() => (sheet = false)}>
      <CheckPanel rep={view === 'ready' ? rep : null} {sel} {sym} busy={view === 'loading'}
        {tokens} mint={mint || null} onpick={pickToken} bind:input={pasteInput} />
    </DetailPanel>
  {/snippet}
</Page>
{/if}

<style>
  .wait { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; margin: 0; padding: 24px; text-align: center; font-size: var(--text-small); color: var(--fg-muted); }
  .lg { display: inline-flex; align-items: center; gap: 6px; margin-right: 14px; white-space: nowrap; }
  .sq { display: inline-block; width: 10px; height: 10px; border-radius: 3px; }
  .sq.is-pass { background: var(--ok-soft); box-shadow: inset 0 0 0 1px var(--ok); }
  .sq.is-warn { background: var(--warning-soft); box-shadow: inset 0 0 0 1px var(--warning); }
  .sq.is-fail { background: var(--danger-soft); box-shadow: inset 0 0 0 1px var(--danger); }
  .sq.is-nr { background: var(--bg-card); border: 1px dashed var(--border); }
  .muted { color: var(--fg-muted); }
</style>
