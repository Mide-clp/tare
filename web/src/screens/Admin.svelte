<!-- copy-lint-ignore-file: operator-only page; "endpoint" and "this month" are the CoinGecko plan's own terms the operator reads on CoinGecko's dashboard -->
<!--
  Admin (#/admin?tab=calls&pick=), operator only; HANDOFF sections 3 and 5; prototype js/screens/admin.js; frame FR28.
  Is the service healthy, how much of the CoinGecko plan is used, who used it today, and one switch that pauses new
  reads for everyone. Credits, the node and the version live here and nowhere else. Users are never shown by address.
  Reads GET /api/admin/service and GET /api/admin/usage; writes POST /api/admin/stop, /api/admin/resume and
  /api/admin/block, all with the operator's token (kept for this tab only). Anyone else sees "This page is for the
  service operator." and a field for the operator's token. The design's jobs list (GET /api/admin/jobs) has no route
  yet, so it is left out.
  States: checking, not the operator, loading, running, paused for everyone, sample data, a source not answering,
  error. Keys: 1 and 2 the views, J and K the rows (in the table), Esc clears the pick.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Button, CoinGeckoAttribution, ConfirmDialog } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Stage from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import Bars, { type BarRow } from './admin/Bars.svelte';
  import { getService, getUsage, ownerOf, setBlocked, setPaused, sourceName, type Service, type Usage } from './admin/model';
  import { readAt } from './sources/model';
  import { admin, ApiError } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { toast } from '../lib/toast.svelte';
  import { num, short } from '../lib/format';
  import HelpMark from '../lib/components/HelpMark.svelte';

  const phone = new MediaQuery('(width < 1024px)', false);

  // ---- who is asking ------------------------------------------------------------------------------------------------
  let who = $state<'checking' | 'operator' | 'other'>(admin.hasToken() ? 'checking' : 'other');
  let svc = $state<Service | null>(null);
  let use = $state<Usage | null>(null);
  let loadErr = $state<string | null>(null);
  let n = $state(0);

  $effect(() => {
    void n;
    if (!admin.hasToken()) { untrack(() => { who = 'other'; }); return; }
    const ctl = new AbortController();
    Promise.all([getService(ctl.signal), getUsage(ctl.signal)])
      .then(([s, u]) => { svc = s; use = u; who = 'operator'; loadErr = null; })
      .catch((e) => {
        if ((e as Error).name === 'AbortError') return;
        if (e instanceof ApiError && e.status === 404) { who = 'other'; return; }
        loadErr = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.';
        if (untrack(() => who) === 'checking') who = 'operator';
      });
    return () => ctl.abort();
  });

  // The operator's token: checked against GET /api/admin/service, kept for this tab only.
  let token = $state('');
  let signing = $state(false);
  let signErr = $state<string | null>(null);
  async function signIn(e: SubmitEvent) {
    e.preventDefault();
    if (!token.trim()) return;
    signing = true; signErr = null;
    try { await admin.signIn(token.trim()); token = ''; await session.checkAdmin(); n++; }
    catch (err) { signErr = err instanceof ApiError && err.status === 404 ? 'That token does not open Admin.' : err instanceof ApiError ? err.message : 'Tare did not answer. Try again.'; }
    finally { signing = false; }
  }
  function signOut() { admin.signOut(); void session.checkAdmin(); who = 'other'; svc = null; use = null; toast('Signed out of Admin on this tab.'); }

  // ---- figures --------------------------------------------------------------------------------------------------------
  const cg = $derived(svc?.cg ?? null);
  const share = $derived(cg?.used != null && cg.monthly_limit ? cg.used / cg.monthly_limit : null);
  const sharePct = $derived(share == null ? '' : num(share * 100, share * 100 < 10 ? 1 : 0));
  const recorded = $derived(svc?.mode === 'replay');
  const down = $derived(svc?.sources.filter((s) => !s.ok) ?? []);
  const cgUse = $derived(svc?.sources.find((s) => s.kind === 'coingecko') ?? null);
  const rpcUse = $derived(svc?.sources.find((s) => s.kind === 'rpc') ?? null);

  // ---- views, rows and the pick ---------------------------------------------------------------------------------------
  let tab = $state(router.route.query.get('tab') === 'calls' ? 'calls' : 'usage');
  let pick = $state<string | null>(router.route.query.get('pick'));
  let sheet = $state(false);
  $effect(() => { const t = tab, p = pick; untrack(() => router.setQuery({ tab: t === 'usage' ? null : t, pick: p })); });

  type OwnerRow = { id: string; owner: string; kind: string; who: string; mono: boolean; calls: number; share: number };
  const owners = $derived<OwnerRow[]>((use?.top_owners_today ?? []).map((o) => {
    const w = ownerOf(o.owner);
    return { id: `o:${o.owner}`, owner: o.owner, kind: w.kind, who: w.id, mono: w.mono, calls: o.calls, share: use!.calls_today ? (o.calls / use!.calls_today) * 100 : 0 };
  }));
  type CallRow = { id: string; source: string; path: string; calls: number; errors: number; last: string | null };
  const calls = $derived<CallRow[]>((svc?.sources ?? []).flatMap((s) => s.endpoints.map((e) => ({ id: `e:${s.kind}:${e.path}`, source: sourceName(s.kind), path: e.path, calls: e.calls, errors: e.errors, last: e.last })))
    .sort((a, b) => b.calls - a.calls));
  // The stepper names what it steps: "User 2 of 5", "Endpoint 3 of 9"; with nothing picked, how many there are.
  const barStep = $derived.by(() => {
    const [one, many] = tab === 'usage' ? ['User', 'users'] : ['Endpoint', 'endpoints'];
    const i = pick ? bars.findIndex((b) => b.key === pick) : -1;
    return i >= 0 ? `${one} ${i + 1} of ${bars.length}` : `${bars.length} ${bars.length === 1 ? one.toLowerCase() : many}`;
  });
  const bars = $derived<BarRow[]>(tab === 'usage'
    ? owners.map((o) => ({ key: o.id, label: o.who, sub: o.kind, mono: o.mono, value: o.calls, words: `${num(o.calls)} calls today` }))
    : calls.map((c) => ({ key: c.id, label: c.path.replace(/^\/onchain\/(networks\/solana\/)?/, ''), sub: c.source, value: c.calls, part: c.errors, words: `${num(c.calls)} calls, ${num(c.errors)} errors` })));
  const pickedOwner = $derived(owners.find((o) => o.id === pick) ?? null);
  const pickedCall = $derived(calls.find((c) => c.id === pick) ?? null);
  function choose(k: string | null) { pick = pick === k ? null : k; if (pick && phone.current) sheet = true; }

  let gAt = 0;
  function onkey(e: KeyboardEvent) {
    if (who !== 'operator' || e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || ui.blocking > 0) return;
    const t = e.target as HTMLElement | null;
    if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable)) return;
    const k = e.key.toLowerCase();
    if (performance.now() - gAt < 1200) { gAt = 0; return; }
    if (k === 'g') { gAt = performance.now(); return; }
    if (k === '1') { tab = 'usage'; pick = null; e.preventDefault(); }
    else if (k === '2') { tab = 'calls'; pick = null; e.preventDefault(); }
    else if (e.key === 'Escape' && pick) { pick = null; sheet = false; }
  }

  // ---- the switch and blocking ------------------------------------------------------------------------------------------
  let pauseOpen = $state(false);
  let resumeOpen = $state(false);
  async function pause(on: boolean) {
    await setPaused(on);
    toast(on ? 'Paused for everyone.' : 'Reads are open again.');
    n++;
    void session.refreshMe();
  }
  let addr = $state('');
  let blockAs = $state<boolean | null>(null);
  let blockMsg = $state<string | null>(null);
  const addrOk = $derived(/^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(addr.trim()));
  function askBlock(b: boolean) { blockMsg = addrOk ? null : 'Paste the wallet address the user signed in with.'; if (addrOk) blockAs = b; }
  async function block() {
    const b = blockAs!;
    const r = await setBlocked(addr.trim(), b);
    blockMsg = r.changed ? (b ? 'Blocked. Their sessions ended; their reports stay open to them.' : 'Unblocked.') : 'No user has signed in with that address.';
    if (r.changed) { toast(b ? 'Blocked.' : 'Unblocked.'); addr = ''; }
  }
</script>

<svelte:window onkeydown={onkey} />

{#if who !== 'operator'}
  <Page>
    {#snippet lede()}
      <Lede kicker={['Admin']}>{who === 'checking' ? 'Checking your operator access.' : 'This page is for the service operator.'}</Lede>
    {/snippet}
    {#if who === 'other'}
      <section class="card card-pad lone">
        <p class="note">Your own controls are on <a class="lnk" href="#/account">Account</a>.</p>
        <Disclosure summary="Operator sign-in">
          <form class="tok" onsubmit={signIn}>
            <label class="sr" for="ad-token">Operator token</label>
            <div class="field"><input id="ad-token" type="password" autocomplete="off" placeholder="Operator token" bind:value={token} aria-describedby={signErr ? 'ad-token-msg' : undefined} /></div>
            <Button variant="neutral" type="submit" pending={signing} pendingLabel="Checking">Open Admin</Button>
          </form>
          {#if signErr}<p class="field-msg is-danger" id="ad-token-msg" role="alert">{signErr}</p>{/if}
          <p class="note">The token is kept for this browser tab only, never in the address or on this device.</p>
        </Disclosure>
      </section>
    {/if}
  </Page>
{:else}
  <Page>
    {#snippet lede()}
      <Lede kicker={['The service', svc ? `Version ${svc.version}` : null]}>
        {#if loadErr && !svc}Admin could not read the service just now. Users' pages are not affected.
        {:else if !svc}Reading the service.
        {:else if svc.stopped}New reads are paused for everyone. Reports already made stay open.
        {:else if down.length}Tare is running, but {sourceName(down[0].kind)} is not answering. Its last error is in the panel.
        {:else if recorded}Tare is showing sample data: no CoinGecko or Solana calls are made.
        {:else}Tare is running. CoinGecko and the Solana node are answering{use?.working ? `, and ${use.working === 1 ? '1 read is' : `${num(use.working)} reads are`} in progress` : ''}.{/if}
      </Lede>
    {/snippet}

    {#snippet top()}
      {#if loadErr && !svc}
        <div class="err" role="alert">
          <p class="err-t"><Icon name="circle-alert" size={16} />The service could not be read</p>
          <p>{loadErr} Nothing was paused or changed.</p>
          <Button variant="neutral" glyph="rotate-cw" onclick={() => n++}>Try again</Button>
        </div>
      {:else}
        <section class="ad-card card" aria-label="Usage and the pause switch">
          <div class="ad-fig">
            <span class="ad-k">CoinGecko plan used this month</span>
            {#if !svc}<span class="hero"><span class="ring big" role="img" aria-label="Not known yet"></span></span>
            {:else if share == null}<span class="hero none">Not known yet</span>
            {:else}<span class="hero"><span class="fig-v">{sharePct}%</span><span class="fig-u">{num(cg!.used)} of {num(cg!.monthly_limit)} credits</span></span>{/if}
          </div>
          <div class="ad-act">
            {#if svc?.stopped}<Button variant="primary" glyph="play" allowWhilePaused onclick={() => (resumeOpen = true)}>Resume for everyone</Button>
            {:else if svc}<Button variant="destructive" glyph="pause" onclick={() => (pauseOpen = true)}>Pause for everyone</Button>{/if}
          </div>
          <div class="ad-meter" role="img" aria-label={share == null ? 'Plan use not known' : `${sharePct}% of the plan used`}><div class="ad-meter-bar" style:width="{Math.min(100, (share ?? 0) * 100)}%"></div></div>
          <ul class="ad-facts">
            <li><span class="muted">Today</span><b>{cg ? `${num(cg.credits_today)} credits` : ''}</b></li>
            <li><span class="muted">Solana node</span>{#if svc}{#if svc.rpc_ok}<StateChip tone="ok">Answering</StateChip>{:else}<StateChip tone="danger">Not answering</StateChip>{/if}{/if}</li>
            <li><span class="muted">New reads</span>{#if svc}{#if svc.stopped}<StateChip tone="warning" icon="pause">Paused</StateChip>{:else}<StateChip tone="ok">Open</StateChip>{/if}{/if}</li>
            <li><span class="muted">Reads in progress</span><b>{use ? num(use.working) : ''}</b></li>
            {#if recorded}<li><StateChip tone="muted" icon="box">Sample data</StateChip></li>{/if}
          </ul>
        </section>
      {/if}
    {/snippet}

    <Stage label="The service" tabs={[{ key: 'usage', label: 'Usage today', n: owners.length }, { key: 'calls', label: 'Calls by endpoint', n: calls.length }]} bind:tab
      step={{ label: barStep, noun: tab === 'usage' ? 'user' : 'endpoint', prev: () => { const i = bars.findIndex((b) => b.key === pick); if (bars.length) pick = bars[Math.max(0, i - 1)].key; }, next: () => { const i = bars.findIndex((b) => b.key === pick); if (bars.length) pick = bars[Math.min(bars.length - 1, i + 1)].key; } }}>
      {#snippet children({ tab: t })}
        <Bars rows={bars} picked={pick} onpick={choose} label={t === 'usage' ? 'Calls today by user' : 'Calls by endpoint'}
          empty={!svc ? 'Reading the service.' : t === 'usage' ? 'Nobody has used the service today.' : 'No calls yet.'} />
      {/snippet}
      {#snippet caption()}
        {tab === 'usage' ? "Each user's calls today, most first. Users are never shown by address: a number, or a hash for a visitor." : 'Calls to each CoinGecko and Solana endpoint since the start, most first; errors in amber.'}
        <CoinGeckoAttribution variant="compact" />
      {/snippet}
    </Stage>

    {#if tab === 'usage'}
      <Table title="Usage today" meta={use ? `${num(use.calls_today)} calls today` : undefined} rows={owners} rowKey={(r) => r.id} hideOnPhone={['kind', 'share']}
        empty="Nobody has used the service today."
        columns={[{ key: 'who', label: 'User' }, { key: 'kind', label: 'Kind', width: '120px' }, { key: 'calls', label: 'Calls today', align: 'right', width: '120px', figure: true }, { key: 'share', label: 'Share of today', align: 'right', width: '128px', figure: true }]}
        onselect={(r) => choose(r.id)}>
        {#snippet cell(c, r)}
          {#if c.key === 'who'}<span class:mono={r.mono}>{r.who}</span>
          {:else if c.key === 'kind'}{r.kind}
          {:else if c.key === 'calls'}{num(r.calls)}
          {:else if c.key === 'share'}{num(r.share, 1)}%{/if}
        {/snippet}
        {#snippet foot()}Pick a row to see it in the panel. Users are never shown by address.{/snippet}
      </Table>
    {:else}
      <Table title="Calls by endpoint" meta={svc ? `${num(svc.cg.calls_today)} CoinGecko calls today` : undefined} rows={calls} rowKey={(r) => r.id} hideOnPhone={['source', 'last']}
        columns={[{ key: 'path', label: 'Endpoint' }, { key: 'source', label: 'Source', width: '120px' }, { key: 'calls', label: 'Calls', align: 'right', width: '88px', figure: true }, { key: 'errors', label: 'Errors', align: 'right', width: '88px', figure: true }, { key: 'last', label: 'Last call', width: '120px' }]}
        onselect={(r) => choose(r.id)}>
        {#snippet cell(c, r)}
          {#if c.key === 'path'}<span class="path">{r.path}</span>
          {:else if c.key === 'source'}{r.source}
          {:else if c.key === 'calls'}{num(r.calls)}
          {:else if c.key === 'errors'}{#if r.errors}<span class="warn">{num(r.errors)}</span>{:else}0{/if}
          {:else if c.key === 'last'}<span class="muted">{readAt(r.last)}</span>{/if}
        {/snippet}
        {#snippet foot()}Counted since the service started.{/snippet}
      </Table>
    {/if}

    {#snippet aside()}
      <DetailPanel kind={pickedOwner ? pickedOwner.kind : pickedCall ? pickedCall.source : 'The service'} bind:open={sheet}>
        {#if pickedOwner}
          <h2 class="slip-t"><span class:mono={pickedOwner.mono}>{pickedOwner.who}</span></h2>
          <dl class="rows">
            <div class="rows-r"><dt>Kind<HelpMark label="Kind" kind="figure" /></dt><dd>{pickedOwner.kind}</dd></div>
            <div class="rows-r"><dt>Calls today<HelpMark label="Calls today" kind="figure" /></dt><dd class="fig">{num(pickedOwner.calls)}</dd></div>
            <div class="rows-r"><dt>Share of all calls today<HelpMark label="Share of all calls today" kind="figure" /></dt><dd class="fig">{num(pickedOwner.share, 1)}%</dd></div>
          </dl>
          <p class="note">To block someone, use their wallet address in Block a user below: the usage list never holds addresses.</p>
        {:else if pickedCall}
          <h2 class="slip-t path">{pickedCall.path}</h2>
          <dl class="rows">
            <div class="rows-r"><dt>Source<HelpMark label="Source" kind="figure" /></dt><dd>{pickedCall.source}</dd></div>
            <div class="rows-r"><dt>Calls<HelpMark label="Calls" kind="figure" /></dt><dd class="fig">{num(pickedCall.calls)}</dd></div>
            <div class="rows-r"><dt>Errors<HelpMark label="Errors" kind="figure" /></dt><dd class="fig">{#if pickedCall.errors}<StateChip tone="warning">{num(pickedCall.errors)}</StateChip>{:else}0{/if}</dd></div>
            <div class="rows-r"><dt>Last call<HelpMark label="Last call" kind="figure" /></dt><dd>{readAt(pickedCall.last)}</dd></div>
          </dl>
        {:else if svc}
          <h2 class="slip-t">Tare {svc.version}</h2>
          <p class="note sub">{recorded ? 'Showing sample data. Nothing is called.' : 'Shared by every user of this service.'}</p>
          {#if use}
            <dl class="rows">
              <div class="rows-r"><dt>Users<HelpMark label="Users" kind="figure" /></dt><dd class="fig">{num(use.users)}</dd></div>
              <div class="rows-r"><dt>Signed in now<HelpMark label="Signed in now" kind="figure" /></dt><dd class="fig">{num(use.sessions)}</dd></div>
              <div class="rows-r"><dt>Reports<HelpMark label="Reports" kind="figure" /></dt><dd class="fig">{num(use.reports)}</dd></div>
              <div class="rows-r"><dt>Reads in progress<HelpMark label="Reads in progress" kind="figure" /></dt><dd class="fig">{num(use.working)}</dd></div>
              <div class="rows-r"><dt>Calls today, all sources<HelpMark label="Calls today, all sources" kind="figure" /></dt><dd class="fig">{num(use.calls_today)}</dd></div>
            </dl>
          {/if}
        {/if}
        {#if svc}
          <Disclosure summary="CoinGecko">
            <dl class="rows">
              <div class="rows-r"><dt>Plan<HelpMark label="Plan" kind="figure" /></dt><dd>{svc.cg.plan ?? 'Not known'}</dd></div>
              <div class="rows-r"><dt>This month<HelpMark label="This month" kind="figure" /></dt><dd class="fig">{svc.cg.used == null ? 'Not known' : `${num(svc.cg.used)} of ${num(svc.cg.monthly_limit)}`}</dd></div>
              <div class="rows-r"><dt>Left this month<HelpMark label="Left this month" kind="figure" /></dt><dd class="fig">{svc.cg.remaining == null ? 'Not known' : num(svc.cg.remaining)}</dd></div>
              <div class="rows-r"><dt>Today<HelpMark label="Today" kind="figure" /></dt><dd class="fig">{num(svc.cg.credits_today)} credits</dd></div>
              <div class="rows-r"><dt>Pool trade history<HelpMark label="Pool trade history" kind="figure" /></dt><dd>{#if svc.cg.analyst}<StateChip tone="ok">In the plan</StateChip>{:else}<StateChip tone="warning">Not in the plan</StateChip>{/if}</dd></div>
              {#if cgUse?.last_error}<div class="rows-r"><dt>Last error<HelpMark label="Last error" kind="figure" /></dt><dd>{cgUse.last_error}</dd></div>{/if}
            </dl>
            <p class="note"><CoinGeckoAttribution variant="compact" /></p>
          </Disclosure>
          <Disclosure summary="Solana node">
            <dl class="rows">
              <div class="rows-r"><dt>Node<HelpMark label="Node" kind="figure" /></dt><dd>{svc.rpc_host}</dd></div>
              <div class="rows-r"><dt>State<HelpMark label="State" kind="figure" /></dt><dd>{#if svc.rpc_ok}<StateChip tone="ok">Answering</StateChip>{:else}<StateChip tone="danger">Not answering</StateChip>{/if}</dd></div>
              {#if rpcUse}<div class="rows-r"><dt>Calls today<HelpMark label="Calls today" kind="figure" /></dt><dd class="fig">{num(rpcUse.calls_today)}, {rpcUse.errors_today === 1 ? '1 error' : `${num(rpcUse.errors_today)} errors`}</dd></div>{/if}
              {#if rpcUse?.last_error}<div class="rows-r"><dt>Last error<HelpMark label="Last error" kind="figure" /></dt><dd>{rpcUse.last_error}</dd></div>{/if}
            </dl>
          </Disclosure>
          <Disclosure summary="Saved answers ({svc.snapshots.length})">
            <ul class="snaps">
              {#each svc.snapshots.slice(0, 8) as s (s.hash)}<li><span class="path">{s.url}</span><span class="muted">{readAt(s.fetched_at)}, {s.source}, <span class="mono">{short(s.hash)}</span></span></li>{/each}
            </ul>
          </Disclosure>
          <Disclosure summary="Block a user">
            <label class="sr" for="ad-addr">The user's wallet address</label>
            <div class="field"><input id="ad-addr" autocomplete="off" spellcheck="false" placeholder="The user's wallet address" bind:value={addr} aria-describedby={blockMsg ? 'ad-addr-msg' : undefined} /></div>
            {#if blockMsg}<p class="field-msg" class:is-danger={!blockMsg.startsWith('Blocked') && !blockMsg.startsWith('Unblocked')} id="ad-addr-msg" role="status">{blockMsg}</p>{/if}
            <div class="btns">
              <Button variant="destructive" glyph="ban" onclick={() => askBlock(true)}>Block</Button>
              <Button variant="neutral" onclick={() => askBlock(false)}>Unblock</Button>
            </div>
            <p class="note">Their reads stop at once and their sessions end. Their reports stay open to them.</p>
          </Disclosure>
          <p class="note out"><button type="button" class="lnk" onclick={signOut}>Sign out of Admin on this tab</button></p>
        {/if}
      </DetailPanel>
    {/snippet}
  </Page>

  <ConfirmDialog bind:open={pauseOpen} key="pause-all" kind="Everyone" title="Pause new reads for everyone?"
    body="No new wallet is read or priced until you resume. Reports already made stay open. Every user sees: Paused for everyone."
    rows={use ? [{ label: 'Users', value: num(use.users) }, { label: 'Reads in progress', value: num(use.working) }] : []}
    backOut="Keep reads open" confirm="Pause for everyone" variant="destructive-solid" pendingLabel="Pausing"
    onconfirm={() => pause(true)} />
  <ConfirmDialog bind:open={resumeOpen} key="resume-all" kind="Everyone" title="Resume reads for everyone?"
    body="Queued reads start again at once, one per user at a time."
    backOut="Stay paused" confirm="Resume for everyone" variant="primary" pendingLabel="Resuming"
    onconfirm={() => pause(false)} />
  <ConfirmDialog open={blockAs != null} key="block" kind="One user" title={blockAs ? 'Block this user?' : 'Unblock this user?'}
    body={blockAs ? 'Reads from this account stop at once and its sessions end. Its reports stay open to it. No other user is affected.' : 'This account can sign in and read wallets again.'}
    rows={[{ label: 'Address', value: short(addr.trim()) }]}
    backOut="Cancel" confirm={blockAs ? 'Block' : 'Unblock'} variant={blockAs ? 'destructive-solid' : 'primary'} pendingLabel={blockAs ? 'Blocking' : 'Unblocking'}
    onconfirm={async () => { await block(); blockAs = null; }} />
{/if}

<style>
  .lone { max-width: 560px; display: flex; flex-direction: column; gap: 8px; }
  .lone .note { margin: 0; }
  .tok { display: flex; gap: 8px; }
  .tok .field { flex: 1; min-width: 0; }
  .ad-card { padding: 20px var(--space-card) 16px; display: grid; grid-template-columns: 1fr auto; grid-template-areas: "fig act" "meter meter" "facts facts"; gap: 12px 16px; align-items: end; }
  .ad-fig { grid-area: fig; display: flex; flex-direction: column; gap: 4px; }
  .ad-k { font-size: var(--text-small); color: var(--fg-muted); }
  .hero { font: 600 var(--text-hero)/var(--text-hero-lh) var(--font-sans); letter-spacing: var(--tracking-hero); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .hero .fig-u { font-size: 16px; font-weight: 400; letter-spacing: 0; margin-left: 10px; }
  .hero.none { color: var(--fg-muted); font-size: var(--text-title); line-height: var(--text-title-lh); }
  .ring.big { width: 24px; height: 24px; border-width: 3px; }
  .ad-act { grid-area: act; }
  .ad-meter { grid-area: meter; height: 10px; border-radius: 5px; background: var(--bg-sunk); box-shadow: inset 0 0 0 1px var(--border-subtle); overflow: hidden; }
  .ad-meter-bar { height: 100%; min-width: 4px; border-radius: 5px; background: var(--fg); }
  .ad-facts { grid-area: facts; list-style: none; margin: 0; display: flex; flex-wrap: wrap; gap: 8px 32px; padding: 12px 0 0; border-top: 1px solid var(--border-subtle); font-size: var(--text-small); }
  .ad-facts li { display: inline-flex; align-items: center; gap: 8px; min-height: 24px; }
  .ad-facts b { font-weight: 500; font-variant-numeric: tabular-nums; }
  .slip-t { font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); margin: 0 0 12px; padding-bottom: 12px; border-bottom: 1px solid var(--border-subtle); overflow-wrap: anywhere; }
  .slip-t.path { font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  .sub { margin: -4px 0 8px; }
  .path { overflow-wrap: anywhere; font-size: var(--text-small); }
  .warn { color: var(--warning); font-weight: 500; }
  .snaps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .snaps li { display: flex; flex-direction: column; gap: 2px; font-size: var(--text-small); }
  .btns { display: flex; gap: 8px; margin-top: 4px; }
  .out { margin: 12px 0 0; }
  .out .lnk { background: none; border: 0; padding: 0; font: inherit; color: var(--fg-muted); }
  @media (width < 1024px) {
    .ad-card { padding: 16px; grid-template-columns: 1fr; grid-template-areas: "fig" "meter" "facts" "act"; }
    .hero .fig-u { display: block; margin: 0; }
    .ad-act :global(.btn-wrap), .ad-act :global(.btn) { width: 100%; }
    .ad-facts { gap: 8px 20px; }
  }
</style>
